package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepo "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	paymentmethodrepo "github.com/hishumi/backend/internal/commerce/paymentmethod/infrastructure/repository"
	billingapp "github.com/hishumi/backend/internal/finance/billing/application"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/logger"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	"github.com/hishumi/backend/pkg/database"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/midtrans"
	"github.com/hishumi/backend/pkg/money"
	"go.uber.org/zap"
)

// PricingTokenSnapshotReader is the narrow consumer-side contract for loading
// an immutable pricing-token snapshot without consuming it.
type PricingTokenSnapshotReader interface {
	GetSnapshot(ctx context.Context, tx db.Tx, token uuid.UUID) (*pricingtokenentity.PricingToken, error)
}

// Canonical payment-initiation errors surfaced to the HTTP delivery layer.
var (
	ErrOrderNotFound = errors.New("order not found")

	ErrPaymentOrderForbidden = errors.New("payment can only be created for own orders")
	ErrPaymentWindowExpired  = errors.New("payment window has expired")

	ErrUnknownPaymentMethod        = errors.New("unknown payment method")
	ErrPaymentMethodLookupFailed   = errors.New("failed to load payment method")
	ErrPaymentMethodDisabled       = errors.New("payment method is disabled")
	ErrPricingSnapshotLoadFailed   = errors.New("failed to load pricing token snapshot")
	ErrPaymentMethodMismatch       = errors.New("payment method does not match the method selected at checkout")
	ErrPaymentFeeCalculationFailed = errors.New("failed to calculate payment fee")
	ErrGrossAmountNotPositive      = errors.New("gross amount must be positive")
	ErrOrderCommissionInvalid      = errors.New("invalid order configuration: base amount below commission")

	ErrActivePaymentUnderReview     = errors.New("active payment is under fraud review")
	ErrActivePaymentDifferentIntent = errors.New("active payment already exists with different intent")
	ErrCreatePaymentFailed          = errors.New("failed to create payment")

	ErrGatewayInitializationFailed     = errors.New("failed to initialize payment gateway")
	ErrPaymentInitializationInProgress = errors.New("payment initialization is already in progress")
	ErrPaymentURLPersistenceFailed     = errors.New("failed to persist payment URL")
)

// OrderNotPayableError carries the order status for the existing HTTP conflict
// contract ("Order is not payable. Current status: ...").
type OrderNotPayableError struct {
	Status string
}

func (e *OrderNotPayableError) Error() string {
	return fmt.Sprintf("order is not payable (status: %s)", e.Status)
}

// errOrderPaymentSnapshotInvalid means an order that already carries a bound
// payment method has a missing or inconsistent fee snapshot. There is no safe
// fallback to the current payment-method configuration: that would silently
// change the amount the buyer already agreed to.
var ErrOrderPaymentSnapshotInvalid = errors.New("order payment snapshot invalid")

// orderPaymentAmounts is the ONE resolved money triple for an order payment.
// Bound orders take all three values from the order snapshot; unbound orders
// (auction bid-win) compute F from the current canonical method config on the
// immutable buyer-funded base and then persist that snapshot atomically.
type orderPaymentAmounts struct {
	ServiceFee    money.Money
	GrossAmount   money.Money
	BoundSnapshot bool
}

// resolveOrderPaymentAmounts resolves the amount POST /payments must charge.
// The caller must already have validated the requested method identity against
// order.PaymentMethodCode; this function owns the fee-authority decision.
func resolveOrderPaymentAmounts(
	order *orderentity.Order,
	method paymentmethodentity.Method,
) (orderPaymentAmounts, error) {
	if order == nil {
		return orderPaymentAmounts{}, fmt.Errorf("%w: order is nil", ErrOrderPaymentSnapshotInvalid)
	}
	base := order.BuyerFundedBaseAmount
	if base.Int64() <= 0 {
		return orderPaymentAmounts{}, fmt.Errorf(
			"%w: buyer-funded base must be positive (got %d)",
			ErrOrderPaymentSnapshotInvalid, base.Int64(),
		)
	}

	if order.PaymentMethodCode != nil && *order.PaymentMethodCode != "" {
		// A non-null bound method is the snapshot-presence marker. Zero fee is
		// legitimate: a zero-fee method has fee=0 and total=base. Missing/corrupt
		// snapshots are caught by the base + fee == total invariant below.
		if order.ServiceFeeAmount.IsNegative() || order.TotalPayableAmount.IsNegative() {
			return orderPaymentAmounts{}, fmt.Errorf(
				"%w: bound fee/total is negative (fee=%d total=%d)",
				ErrOrderPaymentSnapshotInvalid,
				order.ServiceFeeAmount.Int64(),
				order.TotalPayableAmount.Int64(),
			)
		}
		expectedTotal := base.Add(order.ServiceFeeAmount)
		if !order.TotalPayableAmount.Equal(expectedTotal) {
			return orderPaymentAmounts{}, fmt.Errorf(
				"%w: total %d must equal base %d + fee %d",
				ErrOrderPaymentSnapshotInvalid,
				order.TotalPayableAmount.Int64(),
				base.Int64(),
				order.ServiceFeeAmount.Int64(),
			)
		}
		return orderPaymentAmounts{
			ServiceFee:    order.ServiceFeeAmount,
			GrossAmount:   order.TotalPayableAmount,
			BoundSnapshot: true,
		}, nil
	}

	fee, err := paymentmethodentity.CalculateFee(base, method)
	if err != nil {
		return orderPaymentAmounts{}, err
	}
	gross := base.Add(fee)
	if gross.Int64() <= 0 {
		return orderPaymentAmounts{}, fmt.Errorf("gross amount must be positive")
	}
	return orderPaymentAmounts{
		ServiceFee:  fee,
		GrossAmount: gross,
	}, nil
}

func loadOrderPricingTokenSnapshot(
	ctx context.Context,
	tx db.Tx,
	reader PricingTokenSnapshotReader,
	order *orderentity.Order,
) (*pricingtokenentity.PricingToken, error) {
	if order.PricingTokenID == nil || *order.PricingTokenID == uuid.Nil {
		return nil, fmt.Errorf("order is missing pricing token snapshot")
	}
	if reader == nil {
		return nil, fmt.Errorf("pricing token service not configured")
	}

	pricingToken, err := reader.GetSnapshot(ctx, tx, *order.PricingTokenID)
	if err != nil {
		return nil, err
	}
	if pricingToken == nil {
		return nil, fmt.Errorf("pricing token snapshot not found")
	}

	expectedBase := pricingToken.DiscountedProductAmount + pricingToken.ShippingTotal.Int64()
	if order.BuyerFundedBaseAmount.Int64() != expectedBase {
		return nil, fmt.Errorf("order pricing snapshot mismatch")
	}

	return pricingToken, nil
}

// CreateOrderPaymentInput carries the resolved HTTP request context for order
// payment initiation.
type CreateOrderPaymentInput struct {
	OrderID           uuid.UUID
	PaymentMethodCode string
	PriceSnapshotID   *uuid.UUID
	UserAgent         string
	IPAddress         string
}

// OrderPaymentResult is the canonical order payment-initiation outcome.
type OrderPaymentResult struct {
	PaymentID             uuid.UUID
	Status                string
	PaymentNumber         string
	PaymentURL            string
	PaymentMethodCode     string
	BuyerPaymentFeeAmount int64
	GrossAmount           int64
	ReferenceType         string
	ReferenceID           *uuid.UUID
	ExpiredAt             time.Time
}

func newOrderPaymentResult(payment *paymentrepo.Payment, paymentURL, methodCode string) *OrderPaymentResult {
	return &OrderPaymentResult{
		PaymentID:             payment.ID,
		Status:                paymentrepo.CanonicalWireStatus(payment.Status),
		PaymentNumber:         payment.PaymentNumber,
		PaymentURL:            paymentURL,
		PaymentMethodCode:     methodCode,
		BuyerPaymentFeeAmount: payment.ServiceFeeAmount.Int64(),
		GrossAmount:           payment.GrossAmount.Int64(),
		ReferenceType:         payment.ReferenceType,
		ReferenceID:           payment.ReferenceID,
		ExpiredAt:             payment.ExpiredAt,
	}
}

// PaymentInitiationService owns order payment initiation, payment-intent
// lifecycle, Midtrans Snap gateway orchestration, and billing gateway
// orchestration.
type PaymentInitiationService struct {
	db                       *database.DB
	paymentRepo              *paymentrepo.PaymentRepository
	paymentAttemptRepo       *paymentrepo.PaymentAttemptRepository
	billingPaymentInitiation *billingapp.BillingPaymentInitiationService
	orderRepo                *orderrepo.OrderRepository
	paymentMethodRepo        *paymentmethodrepo.PaymentMethodRepository
	pricingTokenService      PricingTokenSnapshotReader
	// snapService is the ONE canonical Midtrans Snap creation authority shared
	// by every incoming payment flow (order, billing, subscription).
	snapService *SnapService
	log         *logger.Logger
}

// NewPaymentInitiationService constructs the canonical payment-initiation
// application service.
func NewPaymentInitiationService(
	db *database.DB,
	paymentRepo *paymentrepo.PaymentRepository,
	paymentAttemptRepo *paymentrepo.PaymentAttemptRepository,
	billingPaymentInitiation *billingapp.BillingPaymentInitiationService,
	orderRepo *orderrepo.OrderRepository,
	paymentMethodRepo *paymentmethodrepo.PaymentMethodRepository,
	pricingTokenService PricingTokenSnapshotReader,
	snapService *SnapService,
	log *logger.Logger,
) *PaymentInitiationService {
	if log == nil {
		log = &logger.Logger{Logger: zap.NewNop()}
	}
	return &PaymentInitiationService{
		db:                       db,
		paymentRepo:              paymentRepo,
		paymentAttemptRepo:       paymentAttemptRepo,
		billingPaymentInitiation: billingPaymentInitiation,
		orderRepo:                orderRepo,
		pricingTokenService:      pricingTokenService,
		paymentMethodRepo:        paymentMethodRepo,
		snapService:              snapService,
		log:                      log,
	}
}

// CreatePayment creates a new payment for an order.
// PAYMENT BOUNDARY HARDENING V1: Payment amount is DERIVED from Order, not received from client.
func (s *PaymentInitiationService) CreatePayment(
	ctx context.Context,
	userID uuid.UUID,
	input CreateOrderPaymentInput,
) (*OrderPaymentResult, error) {
	// =============================================================================
	// PAYMENT BOUNDARY HARDENING V1: PHASE 1 - HARD VALIDATION
	// =============================================================================
	// RULE 1: CLIENT IS NOT SOURCE OF TRUTH - Fetch order to get EscrowAmount
	// RULE 2: ORDER = SINGLE SOURCE OF PAYMENT AMOUNT
	// RULE 3: NO SILENT CORRECTION - Reject if mismatch
	// =============================================================================

	var order *orderentity.Order
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		order, err = s.orderRepo.GetByID(ctx, tx, input.OrderID)
		return err
	})
	if err != nil {
		s.log.Error("Order not found for payment validation",
			zap.String("order_id", input.OrderID.String()),
			zap.Error(err),
		)
		return nil, ErrOrderNotFound
	}

	// Validate that the order belongs to the authenticated user (buyer check)
	if order.BuyerID != userID {
		s.log.Warn("Payment creation attempted by non-buyer",
			zap.String("order_id", input.OrderID.String()),
			zap.String("user_id", userID.String()),
			zap.String("buyer_id", order.BuyerID.String()),
		)
		return nil, ErrPaymentOrderForbidden
	}

	// =============================================================================
	// PAYMENT BOUNDARY HARDENING V2: ORDER PAYABILITY GUARD
	// =============================================================================
	// RULE: Payment row INSERT and Midtrans Snap call are ONLY allowed when the
	// order is still payable. An order is payable when:
	//   1. Status == pending_payment  (the only status that accepts a payment)
	//   2. PaymentExpiresAt > now     (the payment window has not closed)
	//
	// This guard runs AFTER ownership check and BEFORE any payment-side write,
	// so a cancelled/expired/paid/completed/refunded order can never reach
	// Midtrans or produce a dangling payment row.
	// =============================================================================
	if order.Status != orderentity.StatusPending {
		s.log.Warn("Payment creation rejected: order not in pending_payment status",
			zap.String("order_id", input.OrderID.String()),
			zap.String("order_status", string(order.Status)),
			zap.String("user_id", userID.String()),
		)
		return nil, &OrderNotPayableError{Status: string(order.Status)}
	}
	if time.Now().After(order.PaymentExpiresAt) {
		s.log.Warn("Payment creation rejected: payment window expired",
			zap.String("order_id", input.OrderID.String()),
			zap.Time("payment_expires_at", order.PaymentExpiresAt),
			zap.String("user_id", userID.String()),
		)
		return nil, ErrPaymentWindowExpired
	}

	// =============================================================================
	// PASS_18V: PAYMENT METHOD RESOLUTION + BUYER FEE CALCULATION
	// =============================================================================
	// The buyer selects a payment method code (see GET /payments/methods);
	// the backend is the sole authority for the fee. The client never
	// submits a fee or gross amount.
	// =============================================================================
	var method *paymentmethodentity.Method
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		method, err = s.paymentMethodRepo.GetByCode(ctx, tx, input.PaymentMethodCode)
		return err
	})
	if err != nil {
		if errors.Is(err, paymentmethodrepo.ErrMethodNotFound) {
			return nil, ErrUnknownPaymentMethod
		}
		s.log.Error("Failed to load payment method",
			zap.String("method_code", input.PaymentMethodCode),
			zap.Error(err),
		)
		return nil, ErrPaymentMethodLookupFailed
	}
	if !method.Enabled {
		return nil, ErrPaymentMethodDisabled
	}

	baseAmount := order.BuyerFundedBaseAmount
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		// Integrity check only: the loader fails closed when the order's
		// canonical buyer-funded base does not match the token's PD + S
		// decomposition. The snapshot itself carries no payment-time input.
		_, err := loadOrderPricingTokenSnapshot(ctx, tx, s.pricingTokenService, order)
		return err
	})
	if err != nil {
		s.log.Error("Failed to load order pricing token snapshot",
			zap.String("order_id", input.OrderID.String()),
			zap.Error(err),
		)
		return nil, ErrPricingSnapshotLoadFailed
	}

	// =============================================================================
	// PRE-ORDER PAYMENT METHOD BINDING (Phase 2 follow-up)
	// =============================================================================
	// The order carries the EXACT method the buyer selected before "Buat Pesanan"
	// (orders.payment_method_code). A payment requesting a DIFFERENT method is
	// rejected by IDENTITY - not merely by fee - so two methods with the same fee
	// (including two zero-fee methods) can never be substituted. An order with no
	// bound method (auction bid-win) binds the requested method at first payment.
	if order.PaymentMethodCode != nil && *order.PaymentMethodCode != "" {
		if input.PaymentMethodCode != *order.PaymentMethodCode {
			s.log.Warn("Payment rejected: method differs from the order's bound method",
				zap.String("order_id", input.OrderID.String()),
				zap.String("bound_method", *order.PaymentMethodCode),
				zap.String("requested_method", input.PaymentMethodCode),
			)
			return nil, ErrPaymentMethodMismatch
		}
	}

	// FEE SNAPSHOT AUTHORITY: a bound order already agreed on F when the order
	// was created. POST /payments must charge that exact F and total; a later
	// admin edit to payment_methods may only affect new, unbound orders. An
	// invalid/missing bound snapshot fails closed instead of repricing silently.
	amounts, err := resolveOrderPaymentAmounts(order, *method)
	if err != nil {
		if errors.Is(err, ErrOrderPaymentSnapshotInvalid) {
			s.log.Error("Payment rejected: invalid order payment snapshot",
				zap.String("order_id", input.OrderID.String()),
				zap.String("method_code", method.Code),
				zap.Error(err),
			)
			return nil, ErrOrderPaymentSnapshotInvalid
		}
		s.log.Error("Failed to calculate buyer payment fee",
			zap.String("order_id", input.OrderID.String()),
			zap.String("method_code", method.Code),
			zap.Error(err),
		)
		return nil, ErrPaymentFeeCalculationFailed
	}

	buyerPaymentFee := amounts.ServiceFee
	grossMoney := amounts.GrossAmount
	if grossMoney.Int64() <= 0 {
		return nil, ErrGrossAmountNotPositive
	}

	if baseAmount.LessThan(order.CommissionAmount) {
		s.log.Error("PAYMENT BOUNDARY VIOLATION: Order base amount < CommissionAmount",
			zap.String("order_id", input.OrderID.String()),
			zap.Int64("base_amount", baseAmount.Int64()),
			zap.Int64("commission_amount", order.CommissionAmount.Int64()),
		)
		return nil, ErrOrderCommissionInvalid
	}

	paymentNumber := fmt.Sprintf("PAY-%d", time.Now().UnixNano())
	midtransOrderID := fmt.Sprintf("LAB-%s", uuid.New().String())
	expiredAt := order.PaymentExpiresAt

	// Payment intent lifecycle (order payments):
	//
	//   INSERT/REUSE TX -> gateway (Snap) -> persist URL
	//
	// A pending row is ONLY returnable as a successful continuation when it
	// carries a usable URL. A pending row without a URL is an incomplete intent:
	// the next request drives it back through the gateway on the SAME row
	// (same midtrans_order_id), so a transient gateway failure is recoverable
	// without creating a second payable intent. Expired pending rows are
	// terminalized before a replacement is inserted.
	var payment *paymentrepo.Payment
	var paymentAttempt *paymentrepo.PaymentAttempt
	var reusedActivePayment bool
	var needsGatewaySession bool
	methodCode := method.Code
	now := time.Now()
	errPaymentInsertRace := errors.New("concurrent payment insert")

	// beginGatewayAttempt records one gateway-initialization attempt for the
	// row that will actually be driven through Snap (new or recovered).
	beginGatewayAttempt := func(tx db.Tx) error {
		if !needsGatewaySession || s.paymentAttemptRepo == nil {
			return nil
		}
		userAgent := input.UserAgent
		ipAddress := input.IPAddress
		attempt, attemptErr := s.paymentAttemptRepo.Create(ctx, tx, paymentrepo.CreatePaymentAttemptInput{
			OrderID:               input.OrderID,
			UserID:                userID,
			UserAgent:             &userAgent,
			IPAddress:             &ipAddress,
			PaymentMethodSelected: &methodCode,
		})
		if attemptErr != nil {
			s.log.Warn("Failed to create payment attempt (non-critical)",
				zap.String("order_id", input.OrderID.String()),
				zap.Error(attemptErr),
			)
			return nil
		}
		paymentAttempt = attempt
		return nil
	}

	// applyExisting inspects the one active payment that owns this order's
	// intent and decides whether it is reusable, needs the gateway, or must be
	// expired. It returns true when the row fully determines the outcome.
	applyExisting := func(tx db.Tx, existing *paymentrepo.Payment) (bool, error) {
		if existing == nil {
			return false, nil
		}

		decision := decidePaymentIntentReuse(existing, now)
		if decision == paymentIntentReuseUnderReview {
			// challenge is an ACTIVE intent under fraud review. It blocks any
			// replacement (unique index), but it is not a continuable intent and
			// there is no proven transition to terminalize it. Reject the attempt
			// with a clear state error instead of inserting a duplicate. The
			// method identity is irrelevant here: no payment action is offered.
			return false, ErrActivePaymentUnderReview
		}
		if existing.PaymentMethodCode == nil || *existing.PaymentMethodCode != methodCode {
			return false, ErrActivePaymentDifferentIntent
		}

		switch decision {
		case paymentIntentReuseSettled, paymentIntentReuseReady:
			payment = existing
			reusedActivePayment = true
			return true, nil

		case paymentIntentReuseNeedsGatewaySession:
			// The intent exists but never produced a payable page. Reuse the
			// SAME row and re-drive Snap; NEVER report this as success.
			payment = existing
			reusedActivePayment = true
			needsGatewaySession = true
			return true, nil

		case paymentIntentReuseExpired:
			// A pending row whose window closed cannot be continued and cannot
			// block a replacement: terminalize it as expire, then insert.
			if expireErr := s.paymentRepo.MarkAsFailed(ctx, tx, existing.ID, paymentrepo.PaymentStatusExpire); expireErr != nil {
				return false, fmt.Errorf("expire unusable pending payment: %w", expireErr)
			}
			return false, nil

		default:
			return false, nil
		}
	}

	insertPayment := func(tx db.Tx) (*paymentrepo.Payment, error) {
		createInput := paymentrepo.CreatePaymentInput{
			UserID:            userID,
			PaymentNumber:     paymentNumber,
			MidtransOrderID:   midtransOrderID,
			GrossAmount:       grossMoney,
			ServiceFeeAmount:  buyerPaymentFee,
			ReferenceType:     paymentrepo.ReferenceTypeOrder,
			ReferenceID:       &input.OrderID,
			PriceSnapshotID:   input.PriceSnapshotID,
			ExpiredAt:         expiredAt,
			PaymentMethodCode: &methodCode,
		}
		return s.paymentRepo.CreatePayment(ctx, tx, createInput)
	}

	// A unique-index race aborts the whole Postgres transaction, so the winner
	// must be re-read in a FRESH transaction. Two attempts are sufficient: the
	// conflicting insert only completes after the winner commits (or rolls
	// back), so the retry sees its row.
	const paymentInsertAttempts = 2
	for attempt := 0; attempt < paymentInsertAttempts; attempt++ {
		payment = nil
		paymentAttempt = nil
		reusedActivePayment = false
		needsGatewaySession = false

		err = s.db.WithTx(ctx, func(tx db.Tx) error {
			existingPayment, findErr := s.paymentRepo.FindExistingPaymentForOrderForUpdate(ctx, tx, input.OrderID)
			if findErr != nil && findErr.Error() != "no rows in result set" {
				return findErr
			}

			handled, applyErr := applyExisting(tx, existingPayment)
			if applyErr != nil {
				return applyErr
			}
			if handled {
				return beginGatewayAttempt(tx)
			}

			// No reusable active intent (none, or the expired one was just closed).
			p, insertErr := insertPayment(tx)
			if insertErr != nil {
				if errors.Is(insertErr, paymentrepo.ErrReferenceIDRequired) {
					return fmt.Errorf("payment reference_id is required")
				}
				if db.IsUniqueViolation(insertErr) || strings.Contains(strings.ToLower(insertErr.Error()), "duplicate key") {
					return errPaymentInsertRace
				}
				return insertErr
			}

			payment = p
			needsGatewaySession = true

			// Bound orders already own their agreed snapshot. Only the first
			// payment of an unbound order may persist the selected method and
			// its computed fee/total.
			if !amounts.BoundSnapshot {
				if err := s.orderRepo.UpdatePaymentSelectionTx(ctx, tx, input.OrderID, buyerPaymentFee, grossMoney, method.Code); err != nil {
					return fmt.Errorf("update order payment selection: %w", err)
				}
			}

			return beginGatewayAttempt(tx)
		})
		if !errors.Is(err, errPaymentInsertRace) {
			break
		}
	}
	if err != nil {
		if errors.Is(err, ErrActivePaymentUnderReview) {
			s.log.Warn("Payment creation rejected: active payment is under fraud review",
				zap.String("order_id", input.OrderID.String()),
			)
			return nil, ErrActivePaymentUnderReview
		}
		if errors.Is(err, ErrActivePaymentDifferentIntent) {
			return nil, ErrActivePaymentDifferentIntent
		}
		s.log.Error("Failed to create payment inside transaction",
			zap.String("order_id", input.OrderID.String()),
			zap.Error(err),
		)
		return nil, ErrCreatePaymentFailed
	}
	if payment == nil {
		return nil, ErrCreatePaymentFailed
	}

	// Only a row with a usable URL (or a settled/captured payment) may be
	// returned without touching the gateway.
	if reusedActivePayment && !needsGatewaySession {
		paymentURL := ""
		if payment.PaymentURL != nil {
			paymentURL = *payment.PaymentURL
		}
		return newOrderPaymentResult(payment, paymentURL, methodCode), nil
	}

	paymentURL, err := s.createMidtransTransaction(ctx, payment, order, paymentAttempt, method.MidtransChannels)
	if err != nil {
		if s.isDefinitiveMidtransSnapRefusal(err) {
			if compErr := s.compensateDefinitiveMidtransRefusal(ctx, payment.ID, paymentrepo.PaymentStatusDeny); compErr != nil {
				s.log.Error("Failed to compensate definitive Midtrans refusal",
					zap.String("payment_id", payment.ID.String()),
					zap.Error(compErr),
				)
				return nil, ErrGatewayInitializationFailed
			}
			return nil, ErrGatewayInitializationFailed
		}
		s.log.Error("Failed to create Midtrans transaction",
			zap.String("payment_id", payment.ID.String()),
			zap.Error(err),
		)

		// A duplicate/existing gateway transaction means another request may
		// have created (and be persisting) the session for this same intent.
		// Give that request a bounded window to publish the URL; otherwise fail
		// honestly. Never emit a success with an empty URL.
		if isSnapExistingTransactionPossible(err) {
			if persisted := s.waitForPersistedPayment(ctx, payment.ID); persisted != nil {
				// Respond with the freshly-read row: a concurrent webhook may
				// have settled it while the gateway call was in flight.
				payment = persisted
				return newOrderPaymentResult(persisted, *persisted.PaymentURL, methodCode), nil
			}
			return nil, ErrPaymentInitializationInProgress
		}

		return nil, ErrGatewayInitializationFailed
	}

	// The URL is part of the intent's integrity: if it cannot be persisted, the
	// request is NOT a success. The row stays pending without a URL, so a retry
	// re-drives the same gateway intent instead of reporting it as continuable.
	if persistErr := s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.paymentRepo.UpdatePendingPaymentURL(ctx, tx, payment.ID, paymentURL)
	}); persistErr != nil {
		s.log.Error("Failed to persist payment URL",
			zap.String("payment_id", payment.ID.String()),
			zap.Error(persistErr),
		)
		return nil, ErrPaymentURLPersistenceFailed
	}

	return newOrderPaymentResult(payment, paymentURL, methodCode), nil
}

// BillingPaymentResult holds the outcome of a billing payment initiation.
type BillingPaymentResult struct {
	PaymentID     uuid.UUID
	PaymentURL    string
	GrossAmount   int64
	ExpiredAt     time.Time
	ReferenceType string
	ReferenceID   *uuid.UUID
}

// IsPaymentNotPending reports whether err denotes that a payment left the
// pending state (the canonical payment repository sentinel, possibly wrapped).
func IsPaymentNotPending(err error) bool {
	return errors.Is(err, paymentrepo.ErrPaymentNotPending)
}

// InitiateBillingPayment creates a payment for a billing transaction and
// initiates the Midtrans Snap redirect. This is the canonical billing->payment
// engine reused by POST /payments/billing and the promotion funding obligation
// initiation endpoint.
//
// AUTHORITY: single canonical billing payment initiation. No second path.
//
// URL PERSISTENCE CONTRACT: a Snap redirect URL is returned ONLY after it has
// been durably attached to a still-pending payment row. A gateway success whose
// URL cannot be persisted is a FAILURE for the caller (no false success). A
// retry reuses the same payment intent/midtrans_order_id; if the gateway reports
// that a transaction may already exist, the handler waits briefly for a
// concurrently persisted URL and otherwise fails explicitly.
func (s *PaymentInitiationService) InitiateBillingPayment(
	ctx context.Context,
	userID uuid.UUID,
	billingID uuid.UUID,
	paymentMethodCode string,
) (*BillingPaymentResult, error) {
	// Load payment method
	var method *paymentmethodentity.Method
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		method, err = s.paymentMethodRepo.GetByCode(ctx, tx, paymentMethodCode)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("load payment method: %w", err)
	}
	if !method.Enabled {
		return nil, fmt.Errorf("payment method is disabled: %s", method.Code)
	}

	if s.billingPaymentInitiation == nil {
		return nil, fmt.Errorf("billing payment initiation service not configured")
	}
	claim, err := s.billingPaymentInitiation.ClaimBillingPaymentIntent(ctx, billingID, userID, method)
	if err != nil {
		return nil, err
	}
	if claim == nil || claim.Payment == nil {
		return nil, fmt.Errorf("failed to create billing payment")
	}
	payment := claim.Payment

	dbNow, err := s.billingPaymentInitiation.CurrentDBTime(ctx)
	if err != nil {
		return nil, err
	}
	var paymentURL string
	if payment.PaymentURL != nil && *payment.PaymentURL != "" &&
		payment.Status == paymentrepo.PaymentStatusPending &&
		payment.ExpiredAt.After(dbNow) {
		paymentURL = *payment.PaymentURL
	} else {
		// CANONICAL CHANNEL RESTRICTION: the selected method's MidtransChannels
		// restrict the Snap page exactly as the order path does. Billing must
		// never expose a broader channel set than the method the buyer chose.
		createdURL, snapErr := s.createMidtransTransaction(ctx, payment, nil, nil, method.MidtransChannels)
		if snapErr != nil {
			// A duplicate/existing gateway transaction means a session MAY
			// already exist for this midtrans_order_id. Another request (or an
			// earlier timed-out attempt) may be persisting its URL; wait briefly
			// for that durable URL. Never report an unpersisted session as
			// success and never create a second payment intent.
			if isSnapExistingTransactionPossible(snapErr) {
				persisted := s.waitForPersistedPayment(ctx, payment.ID)
				if persisted == nil {
					return nil, fmt.Errorf("billing payment initialization is already in progress; retry")
				}
				if !persisted.IsPending() {
					// The concurrently-read row is no longer a continuable
					// intent; never hand back its URL as if it were.
					return nil, fmt.Errorf("billing payment is no longer pending: %w", paymentrepo.ErrPaymentNotPending)
				}
				payment = persisted
				paymentURL = *persisted.PaymentURL
			} else {
				return nil, fmt.Errorf("create midtrans transaction: %w", snapErr)
			}
		} else {
			paymentURL = createdURL

			// The URL is part of the intent's integrity: persist it ONLY while
			// the payment is still pending. A persistence failure is NOT a
			// success — the caller must never receive a URL that is not durably
			// attached to a continuable intent.
			if persistErr := s.db.WithTx(ctx, func(tx db.Tx) error {
				return s.paymentRepo.UpdatePendingPaymentURL(ctx, tx, payment.ID, paymentURL)
			}); persistErr != nil {
				s.log.Error("Failed to persist billing payment URL",
					zap.String("payment_id", payment.ID.String()),
					zap.Error(persistErr),
				)
				return nil, fmt.Errorf("persist billing payment URL: %w", persistErr)
			}
		}
	}

	return &BillingPaymentResult{
		PaymentID:     payment.ID,
		PaymentURL:    paymentURL,
		GrossAmount:   payment.GrossAmount.Int64(),
		ExpiredAt:     payment.ExpiredAt,
		ReferenceType: payment.ReferenceType,
		ReferenceID:   payment.ReferenceID,
	}, nil
}

// createMidtransTransaction calls the real Midtrans Snap API (sandbox-only in this build)
// and returns the redirect URL. Replaces the prior simulator stub.
//
// Safety contract:
//   - Refuses to run if the Midtrans client is nil.
//   - Refuses to run if the client is configured for production.
//   - Refuses an empty RedirectURL response from the provider.
//   - Marks payment_attempt.gateway_reached only AFTER a successful Snap response,
//     so the metric reflects actual provider reach.
func (s *PaymentInitiationService) createMidtransTransaction(
	ctx context.Context,
	payment *paymentrepo.Payment,
	order *orderentity.Order,
	paymentAttempt *paymentrepo.PaymentAttempt,
	enabledPayments []string,
) (string, error) {
	if s.snapService == nil {
		return "", fmt.Errorf("snap service not configured")
	}

	orderNumber := ""
	if order != nil && order.OrderNumber != nil {
		orderNumber = *order.OrderNumber
	}

	paymentURL, err := s.snapService.CreateSession(SnapSessionInput{
		MidtransOrderID: payment.MidtransOrderID,
		GrossAmount:     payment.GrossAmount.Int64(),
		ExpiredAt:       payment.ExpiredAt,
		OrderNumber:     orderNumber,
		// Buyer left empty intentionally for STEP B — buyer enrichment is a
		// separate follow-up requiring a user repository.
		Buyer:           SnapBuyerInfo{},
		Now:             time.Now(),
		EnabledPayments: enabledPayments,
	})
	if err != nil {
		return "", fmt.Errorf("midtrans snap call: %w", err)
	}

	// Mark gateway_reached only after a confirmed real provider response.
	if paymentAttempt != nil && s.paymentAttemptRepo != nil {
		mErr := s.db.WithTx(ctx, func(tx db.Tx) error {
			return s.paymentAttemptRepo.MarkGatewayReached(ctx, tx, paymentAttempt.ID, payment.MidtransOrderID)
		})
		if mErr != nil {
			s.log.Warn("Failed to mark gateway reached (non-critical)",
				zap.String("payment_attempt_id", paymentAttempt.ID.String()),
				zap.Error(mErr),
			)
		}
	}

	s.log.Info("Midtrans Snap transaction created",
		zap.String("payment_id", payment.ID.String()),
		zap.String("midtrans_order_id", payment.MidtransOrderID),
	)

	return paymentURL, nil
}

func (s *PaymentInitiationService) isDefinitiveMidtransSnapRefusal(err error) bool {
	var apiErr *midtrans.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.DefinitiveRefusal()
}

// compensateDefinitiveMidtransRefusal atomically terminalizes the payment
// after a provider-side Snap refusal that proves the transaction was not
// created.
func (s *PaymentInitiationService) compensateDefinitiveMidtransRefusal(
	ctx context.Context,
	paymentID uuid.UUID,
	failedStatus string,
) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		payment, err := s.paymentRepo.GetByIDForUpdate(ctx, tx, paymentID)
		if err != nil {
			return fmt.Errorf("lock payment for definitive refusal compensation: %w", err)
		}

		switch {
		case payment.IsSettled():
			return nil
		case payment.IsPending():
			if err := s.paymentRepo.MarkAsFailed(ctx, tx, payment.ID, failedStatus); err != nil {
				return fmt.Errorf("terminalize payment after definitive refusal: %w", err)
			}
		case payment.IsFailed():
			// Already terminalized by a prior compensation attempt or another
			// canonical failure path.
			return nil
		default:
			return fmt.Errorf("payment not eligible for definitive refusal compensation: current status=%s", payment.Status)
		}
		return nil
	})
}
