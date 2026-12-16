package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepo "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	paymentmethodrepo "github.com/hishumi/backend/internal/commerce/paymentmethod/infrastructure/repository"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/logger"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/database"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/midtrans"
	"github.com/hishumi/backend/pkg/money"
	"go.uber.org/zap"
)

// PaymentDiscoverySyncer abstracts the on-demand single-payment discovery
// capability of PaymentDiscoveryWorker. Implemented by *worker.PaymentDiscoveryWorker.
type PaymentDiscoverySyncer interface {
	SyncPaymentByID(ctx context.Context, paymentID uuid.UUID) (midtrans.ProviderState, bool, error)
}

var _ PaymentDiscoverySyncer = (*worker.PaymentDiscoveryWorker)(nil)

// Canonical payment query/sync errors surfaced to the HTTP delivery layer.
var (
	ErrPaymentMethodListForbidden = errors.New("payment methods can only be viewed for own orders")
	ErrPaymentMethodsLoadFailed   = errors.New("failed to load payment methods")

	ErrPricingTokenNotFound     = errors.New("pricing token not found")
	ErrPricingTokenLoadFailed   = errors.New("failed to load pricing token")
	ErrPreOrderPricingForbidden = errors.New("pricing can only be viewed for own checkout")
	ErrPricingTokenUsed         = errors.New("pricing token has already been used")
	ErrPricingTokenExpired      = errors.New("pricing token has expired")

	ErrPaymentNotFound        = errors.New("payment not found")
	ErrPaymentAccessForbidden = errors.New("payment can only be viewed by its owner")
	ErrPaymentSyncUnavailable = errors.New("payment sync is not available")
	ErrPaymentSyncForbidden   = errors.New("payment can only be synced by its owner")
	ErrPaymentSyncFailed      = errors.New("failed to sync payment status")
	ErrPaymentReloadFailed    = errors.New("failed to reload payment status")
)

// PaymentMethodOption is one enabled payment method with the backend-computed
// buyer fee and the resulting final payable amount for a given cash base.
type PaymentMethodOption struct {
	MethodCode            string
	DisplayName           string
	BuyerPaymentFeeAmount int64
	FinalPayableAmount    int64
	QuoteVersion          string
	Disclosure            paymentmethodentity.PaymentFeeDisclosure
}

// PaymentMethodListResult is the canonical post-order payment method list.
type PaymentMethodListResult struct {
	OrderID    uuid.UUID
	BaseAmount int64
	Methods    []PaymentMethodOption
}

// PreOrderPaymentMethodListResult is the canonical pre-order disclosure.
type PreOrderPaymentMethodListResult struct {
	PricingToken uuid.UUID
	ExpiresAt    time.Time
	EscrowAmount int64
	CashAmount   int64
	Currency     string
	Methods      []PaymentMethodOption
}

// PaymentDetail is the canonical payment read projection.
type PaymentDetail struct {
	ID              uuid.UUID
	PaymentNumber   string
	UserID          uuid.UUID
	GrossAmount     int64
	Status          string
	MidtransOrderID string
	TransactionID   *string
	PaymentType     *string
	ReferenceType   string
	ReferenceID     *uuid.UUID
	CreatedAt       time.Time
	PaidAt          *time.Time
	ExpiredAt       time.Time
	PaymentURL      *string
	PriceSnapshotID *uuid.UUID
	UpdatedAt       time.Time
}

// PaymentSyncResult is the canonical on-demand sync status projection.
type PaymentSyncResult struct {
	PaymentID     uuid.UUID
	Status        string
	ProviderState string
	Settled       bool
	Mutated       bool
}

// PaymentQueryService owns payment method disclosures, payment reads, and
// on-demand payment status sync.
type PaymentQueryService struct {
	db                  *database.DB
	paymentRepo         *paymentrepo.PaymentRepository
	orderRepo           *orderrepo.OrderRepository
	paymentMethodRepo   *paymentmethodrepo.PaymentMethodRepository
	pricingTokenService PricingTokenSnapshotReader
	// paymentDiscoverySyncer reuses the REC-5 discovery pipeline for the
	// on-demand status check (POST /payments/:id/sync). One canonical
	// inquiry->settle->finalize authority; the scan loop and this endpoint
	// cannot diverge.
	paymentDiscoverySyncer PaymentDiscoverySyncer
	log                    *logger.Logger
}

// NewPaymentQueryService constructs the canonical payment query service.
func NewPaymentQueryService(
	db *database.DB,
	paymentRepo *paymentrepo.PaymentRepository,
	orderRepo *orderrepo.OrderRepository,
	paymentMethodRepo *paymentmethodrepo.PaymentMethodRepository,
	pricingTokenService PricingTokenSnapshotReader,
	paymentDiscoverySyncer PaymentDiscoverySyncer,
	log *logger.Logger,
) *PaymentQueryService {
	if log == nil {
		log = &logger.Logger{Logger: zap.NewNop()}
	}
	return &PaymentQueryService{
		db:                     db,
		paymentRepo:            paymentRepo,
		orderRepo:              orderRepo,
		paymentMethodRepo:      paymentMethodRepo,
		pricingTokenService:    pricingTokenService,
		paymentDiscoverySyncer: paymentDiscoverySyncer,
		log:                    log,
	}
}

// buildCanonicalPaymentMethodOptions computes, per enabled method, the canonical
// buyer fee F = paymentmethodentity.CalculateFee(cash, method) and the resulting
// final payable cash + F. Methods whose fee formula is invalid are skipped (the
// callback receives the code and cause) rather than failing the whole list,
// matching the canonical subscription/promotion disclosures.
//
// AUTHORITY: the fee is ALWAYS paymentmethodentity.CalculateFee and the base is
// ALWAYS the caller-supplied cash amount — never a client value.
func buildCanonicalPaymentMethodOptions(
	cash money.Money,
	methods []paymentmethodentity.Method,
	onInvalid func(code string, err error),
) []PaymentMethodOption {
	options := make([]PaymentMethodOption, 0, len(methods))
	for _, m := range methods {
		fee, err := paymentmethodentity.CalculateFee(cash, m)
		if err != nil {
			if onInvalid != nil {
				onInvalid(m.Code, err)
			}
			continue
		}
		options = append(options, PaymentMethodOption{
			MethodCode:            m.Code,
			DisplayName:           m.DisplayName,
			BuyerPaymentFeeAmount: fee.Int64(),
			FinalPayableAmount:    cash.Add(fee).Int64(),
			QuoteVersion:          m.ConfigVersion(),
			Disclosure:            paymentmethodentity.NewPaymentFeeDisclosure(cash, m),
		})
	}
	return options
}

// ListPaymentMethods returns the enabled canonical payment methods, each with
// the buyer payment fee and resulting total calculated for the given order's
// canonical buyer base (buyer_funded_base_amount = (P-D)+S; the payment fee
// is computed on that base).
//
// LIFECYCLE: this is the POST-ORDER disclosure — it is keyed by order_id.
// The PRE-ORDER equivalent is ListPreOrderPaymentMethods.
func (s *PaymentQueryService) ListPaymentMethods(
	ctx context.Context,
	userID uuid.UUID,
	orderID uuid.UUID,
) (*PaymentMethodListResult, error) {
	var order *orderentity.Order
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		order, err = s.orderRepo.GetByID(ctx, tx, orderID)
		return err
	})
	if err != nil {
		return nil, ErrOrderNotFound
	}
	if order.BuyerID != userID {
		return nil, ErrPaymentMethodListForbidden
	}

	var methods []paymentmethodentity.Method
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		methods, err = s.paymentMethodRepo.ListEnabled(ctx, tx)
		return err
	})
	if err != nil {
		s.log.Error("Failed to list payment methods", zap.Error(err))
		return nil, ErrPaymentMethodsLoadFailed
	}

	baseAmount := order.BuyerFundedBaseAmount
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		// Integrity check only (see loadOrderPricingTokenSnapshot).
		_, err := loadOrderPricingTokenSnapshot(ctx, tx, s.pricingTokenService, order)
		return err
	})
	if err != nil {
		s.log.Error("Failed to load order pricing token snapshot",
			zap.String("order_id", orderID.String()),
			zap.Error(err),
		)
		return nil, ErrPricingSnapshotLoadFailed
	}

	cashAmount := baseAmount

	options := buildCanonicalPaymentMethodOptions(cashAmount, methods, func(code string, err error) {
		s.log.Warn("Skipping payment method with invalid fee formula",
			zap.String("method_code", code), zap.Error(err))
	})
	return &PaymentMethodListResult{
		OrderID:    order.ID,
		BaseAmount: baseAmount.Int64(),
		Methods:    options,
	}, nil
}

// ListPreOrderPaymentMethods handles
// GET /api/v1/payments/pre-order-methods?pricing_token=<uuid>.
//
// CANONICAL PRE-ORDER PRICING CONTRACT (Phase 1): discloses the enabled payment
// methods with the backend-computed buyer fee and the FINAL payable amount for
// a valid, unconsumed, unexpired pricing token — BEFORE any durable order is
// created. This is what lets the buyer see the final total and choose a method
// before "Buat Pesanan".
//
// READ-ONLY: no order row is created, no payment row is created, no Midtrans
// call is made, and the pricing token is NOT consumed. The token remains
// single-use and is consumed only by POST /orders.
//
// AUTHORITY:
//   - base = pricing_tokens.escrow_amount ((P-D)+S), the immutable snapshot.
//   - F = paymentmethodentity.CalculateFee(base, method) — the SAME formula
//     POST /payments charges, so the disclosed final equals the charged final.
//   - final_payable_amount = base + F.
//
// SEMANTIC BOUNDARY: this surface emits `final_payable_amount` (after the
// payment fee). It deliberately does NOT emit `total_payable_amount`, which is
// the pre-fee preview amount on POST /pricing/preview — the two must never be
// confused.
//
// Rejections: missing/invalid token -> 400, unknown token -> 404, another
// buyer's token -> 403, already consumed -> 409, expired -> 410.
func (s *PaymentQueryService) ListPreOrderPaymentMethods(
	ctx context.Context,
	userID uuid.UUID,
	tokenID uuid.UUID,
) (*PreOrderPaymentMethodListResult, error) {
	// Load the immutable pricing snapshot WITHOUT consuming it.
	var token *pricingtokenentity.PricingToken
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var loadErr error
		token, loadErr = s.pricingTokenService.GetSnapshot(ctx, tx, tokenID)
		return loadErr
	})
	if err != nil {
		if errors.Is(err, pricingtokenentity.ErrTokenNotFound) {
			return nil, ErrPricingTokenNotFound
		}
		s.log.Error("Failed to load pricing token for pre-order methods",
			zap.String("pricing_token", tokenID.String()), zap.Error(err))
		return nil, ErrPricingTokenLoadFailed
	}
	if token.UserID != userID {
		return nil, ErrPreOrderPricingForbidden
	}
	if token.IsUsed {
		return nil, ErrPricingTokenUsed
	}
	if token.IsExpired() {
		return nil, ErrPricingTokenExpired
	}

	// Canonical buyer-funded base from the immutable snapshot.
	baseAmount := token.EscrowAmount
	cashAmount := baseAmount

	var methods []paymentmethodentity.Method
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		var listErr error
		methods, listErr = s.paymentMethodRepo.ListEnabled(ctx, tx)
		return listErr
	})
	if err != nil {
		s.log.Error("Failed to list payment methods for pre-order pricing", zap.Error(err))
		return nil, ErrPaymentMethodsLoadFailed
	}

	options := buildCanonicalPaymentMethodOptions(cashAmount, methods, func(code string, err error) {
		s.log.Warn("Skipping payment method with invalid fee formula",
			zap.String("method_code", code), zap.Error(err))
	})
	return &PreOrderPaymentMethodListResult{
		PricingToken: token.Token,
		ExpiresAt:    token.ExpiresAt,
		EscrowAmount: baseAmount.Int64(),
		CashAmount:   cashAmount.Int64(),
		Currency:     "IDR",
		Methods:      options,
	}, nil
}

// GetPayment returns the caller's payment read projection.
func (s *PaymentQueryService) GetPayment(
	ctx context.Context,
	userID uuid.UUID,
	paymentID uuid.UUID,
) (*PaymentDetail, error) {
	var payment *paymentrepo.Payment
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var fetchErr error
		payment, fetchErr = s.paymentRepo.GetByID(ctx, tx, paymentID)
		return fetchErr
	})
	if err != nil || payment == nil {
		s.log.Error("Failed to fetch payment",
			zap.String("payment_id", paymentID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		return nil, ErrPaymentNotFound
	}

	// Authorization check: ensure user owns the payment
	if payment.UserID != userID {
		s.log.Warn("Unauthorized payment access attempt",
			zap.String("payment_id", paymentID.String()),
			zap.String("user_id", userID.String()),
			zap.String("payment_owner_id", payment.UserID.String()),
		)
		return nil, ErrPaymentAccessForbidden
	}

	return &PaymentDetail{
		ID:              payment.ID,
		PaymentNumber:   payment.PaymentNumber,
		UserID:          payment.UserID,
		GrossAmount:     payment.GrossAmount.Int64(),
		Status:          paymentrepo.CanonicalWireStatus(payment.Status),
		MidtransOrderID: payment.MidtransOrderID,
		TransactionID:   payment.TransactionID,
		PaymentType:     payment.PaymentType,
		ReferenceType:   payment.ReferenceType,
		ReferenceID:     payment.ReferenceID,
		CreatedAt:       payment.CreatedAt,
		PaidAt:          payment.PaidAt,
		ExpiredAt:       payment.ExpiredAt,
		PaymentURL:      payment.PaymentURL,
		PriceSnapshotID: payment.PriceSnapshotID,
		UpdatedAt:       payment.UpdatedAt,
	}, nil
}

// SyncPayment handles POST /payments/:id/sync.
//
// On-demand payment status sync: runs the SAME canonical gateway-inquiry ->
// settle -> domain-finalization pipeline as the REC-5 discovery worker scan
// loop (single shared authority — no competing settle path), for the caller's
// own payment. It exists so a payer is never stranded waiting for a webhook
// that cannot reach a non-public backend, and so the mobile "Cek status
// pembayaran" flow actively asks the gateway instead of only re-reading the
// local row.
//
// Authorization: only the payment's owner may sync it. The response is a
// status projection, never the full payment row (GET /payments/:id remains
// the read authority).
func (s *PaymentQueryService) SyncPayment(
	ctx context.Context,
	userID uuid.UUID,
	paymentID uuid.UUID,
) (*PaymentSyncResult, error) {
	if s.paymentDiscoverySyncer == nil {
		s.log.Error("payment sync unavailable — discovery syncer not wired",
			zap.String("payment_id", paymentID.String()),
		)
		return nil, ErrPaymentSyncUnavailable
	}

	// Ownership must hold BEFORE any gateway interaction: sync is an
	// owner-scoped operation, not a public probe.
	var payment *paymentrepo.Payment
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var fetchErr error
		payment, fetchErr = s.paymentRepo.GetByID(ctx, tx, paymentID)
		return fetchErr
	})
	if err != nil || payment == nil {
		return nil, ErrPaymentNotFound
	}
	if payment.UserID != userID {
		s.log.Warn("Unauthorized payment sync attempt",
			zap.String("payment_id", paymentID.String()),
			zap.String("user_id", userID.String()),
			zap.String("payment_owner_id", payment.UserID.String()),
		)
		return nil, ErrPaymentSyncForbidden
	}

	providerState, mutated, err := s.paymentDiscoverySyncer.SyncPaymentByID(ctx, paymentID)
	if err != nil {
		if errors.Is(err, worker.ErrPaymentNotFound) {
			return nil, ErrPaymentNotFound
		}
		s.log.Error("Payment sync failed",
			zap.String("payment_id", paymentID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		return nil, ErrPaymentSyncFailed
	}

	// Re-read AFTER the sync so the projection reflects the row the canonical
	// pipeline may have just mutated. GET /payments/:id remains the full-row
	// read authority; this is a post-sync status projection.
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		var fetchErr error
		payment, fetchErr = s.paymentRepo.GetByID(ctx, tx, paymentID)
		return fetchErr
	})
	if err != nil || payment == nil {
		return nil, ErrPaymentReloadFailed
	}

	s.log.Info("Payment synced on demand",
		zap.String("payment_id", paymentID.String()),
		zap.String("user_id", userID.String()),
		zap.String("provider_state", string(providerState)),
		zap.Bool("mutated", mutated),
		zap.String("status", payment.Status),
	)

	return &PaymentSyncResult{
		PaymentID:     paymentID,
		Status:        paymentrepo.CanonicalWireStatus(payment.Status),
		ProviderState: string(providerState),
		Settled:       payment.IsSettled(),
		Mutated:       mutated,
	}, nil
}
