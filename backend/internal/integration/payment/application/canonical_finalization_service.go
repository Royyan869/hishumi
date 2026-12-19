package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	orderapp "github.com/hishumi/backend/internal/commerce/order/application"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	escrowApp "github.com/hishumi/backend/internal/core/escrow/application"
	financeApp "github.com/hishumi/backend/internal/finance/application"
	"github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// CanonicalFinalizationService owns the canonical order-payment finalization
// sequence after webhook ingestion has already authenticated and validated the
// incoming gateway notification.
//
// It contains only the business-finalization steps:
// payment settlement, finance settlement, escrow creation, order paid, and
// the outbox-emitting order transition.
type CanonicalFinalizationService struct {
	settlementService *repository.PaymentSettlementService
	financeService    *financeApp.FinanceService
	escrowService     *escrowApp.EscrowService
	orderService      *orderapp.OrderService
	orderRepo         *orderRepoImpl.OrderRepository
	log               *zap.Logger
}

// NewCanonicalFinalizationService creates the canonical finalization service
// using the canonical order, escrow, and finance services.
func NewCanonicalFinalizationService(
	financeService *financeApp.FinanceService,
	orderService *orderapp.OrderService,
	escrowService *escrowApp.EscrowService,
	log *zap.Logger,
) *CanonicalFinalizationService {
	return &CanonicalFinalizationService{
		settlementService: repository.NewPaymentSettlementService(),
		financeService:    financeService,
		escrowService:     escrowService,
		orderService:      orderService,
		orderRepo:         orderRepoImpl.NewOrderRepository(),
		log:               log,
	}
}

// SetAuditService wires the audit service into the internal settlement
// service so payment.settled audit behavior remains identical.
func (s *CanonicalFinalizationService) SetAuditService(auditService interface {
	PaymentSettled(ctx context.Context, tx db.Tx, paymentID uuid.UUID, amount int64) error
	PaymentFailed(ctx context.Context, tx db.Tx, paymentID uuid.UUID, reason string) error
	PaymentCreated(ctx context.Context, tx db.Tx, paymentID, userID uuid.UUID, amount int64) error
}) {
	s.settlementService.SetAuditService(auditService)
}

// FinalizeOrderPayment runs the canonical order-payment finalization chain.
// It assumes webhook ingestion has already validated signature, deduped the
// event, resolved the payment row, and validated the amount.
func (s *CanonicalFinalizationService) FinalizeOrderPayment(
	ctx context.Context,
	tx db.Tx,
	payment *repository.Payment,
	transactionID string,
	paymentType string,
) error {
	if payment == nil {
		return fmt.Errorf("payment cannot be nil")
	}
	if payment.ReferenceType != repository.ReferenceTypeOrder {
		return fmt.Errorf("canonical finalization only supports order payments: %s", payment.ReferenceType)
	}
	if payment.ReferenceID == nil || *payment.ReferenceID == uuid.Nil {
		return fmt.Errorf("payment has no valid reference_id")
	}

	if err := s.settlementService.SettlePaymentByID(ctx, tx, payment.ID, transactionID, paymentType); err != nil {
		return fmt.Errorf("failed to settle payment: %w", err)
	}

	if s.log != nil {
		s.log.Info("Payment settled successfully",
			zap.String("payment_id", payment.ID.String()),
		)
	}

	orderID := *payment.ReferenceID
	order, err := s.orderRepo.GetForUpdate(ctx, tx, orderID)
	if err != nil {
		return fmt.Errorf("failed to load order for escrow: %w", err)
	}

	// Canonical funding ledger. Fail closed if not wired.
	if s.financeService == nil {
		return fmt.Errorf("finance service not wired for settlement funding")
	}
	if err := s.financeService.RecordGatewayPaymentSettlement(
		ctx, tx, payment.ID, orderID, transactionID, payment.GrossAmount.Int64(),
	); err != nil {
		return fmt.Errorf("failed to record settlement funding: %w", err)
	}

	// PASS_18V: immediately carve the buyer payment method fee out of
	// GATEWAY_CLEARING into PLATFORM_REVENUE. Everything after this point
	// (escrow creation, release, refund) operates on the seller-side
	// escrow amount only — the fee never touches those paths.
	if err := s.financeService.RecordBuyerPaymentFeeRevenue(
		ctx, tx, payment.ID, orderID, payment.ServiceFeeAmount.Int64(),
	); err != nil {
		return fmt.Errorf("failed to record buyer payment fee revenue: %w", err)
	}

	// CANONICAL ESCROW AMOUNT: EscrowAmount = PD + S = buyer_funded_base_amount.
	// The buyer-funded escrow is the persisted, token-validated buyer base —
	// commission C is a seller/platform-side allocation and is NOT added to
	// buyer-funded cash. CalculateGrossEscrowFromSnapshot (P+S+C) is the
	// rejected model and must not fund the escrow row.
	escrowAmount := order.BuyerFundedBaseAmount
	if _, err := s.escrowService.CreateEscrowFromGatewaySettlement(ctx, tx, escrowApp.CreateEscrowFromGatewaySettlementInput{
		OrderID:   orderID,
		BuyerID:   order.BuyerID,
		SellerID:  order.SellerID,
		Amount:    escrowAmount.Int64(),
		PaymentID: payment.ID,
	}); err != nil {
		return fmt.Errorf("failed to create gateway escrow: %w", err)
	}

	if err := s.orderService.MarkPaid(ctx, tx, orderID); err != nil {
		return fmt.Errorf("failed to mark order as paid: %w", err)
	}

	if s.log != nil {
		s.log.Info("Order marked as paid",
			zap.String("payment_id", payment.ID.String()),
			zap.String("order_id", orderID.String()),
		)
	}

	return nil
}
