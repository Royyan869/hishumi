package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	billingApp "github.com/hishumi/backend/internal/finance/billing/application"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/integration/payment/application"
	"github.com/hishumi/backend/internal/platform/logger"
	"github.com/hishumi/backend/internal/platform/response"
	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	promotionCutover "github.com/hishumi/backend/internal/pricing/promotion/cutover"
	"go.uber.org/zap"
)

// PaymentHandler handles the payment HTTP surface: request binding, actor
// extraction, application orchestration calls, and HTTP response mapping.
type PaymentHandler struct {
	initiation *application.PaymentInitiationService
	query      *application.PaymentQueryService
	log        *logger.Logger
}

// NewPaymentHandler creates a PaymentHandler backed by the canonical payment
// application services.
func NewPaymentHandler(
	initiation *application.PaymentInitiationService,
	query *application.PaymentQueryService,
	log *logger.Logger,
) *PaymentHandler {
	if log == nil {
		log = &logger.Logger{Logger: zap.NewNop()}
	}
	return &PaymentHandler{
		initiation: initiation,
		query:      query,
		log:        log,
	}
}

// CreatePaymentRequest holds the request payload for creating a payment
type CreatePaymentRequest struct {
	OrderID uuid.UUID `json:"order_id" binding:"required"`
	// PaymentMethodCode is the canonical method the buyer selected (see
	// payment_methods table / GET /payments/methods). The backend looks up
	// the method's fee formula and computes gross_amount itself — the
	// client never submits a fee or gross amount (PASS_18V).
	PaymentMethodCode string     `json:"payment_method_code" binding:"required"`
	PriceSnapshotID   *uuid.UUID `json:"price_snapshot_id"`
}

// CreateBillingPaymentRequest holds the request payload for initiating a billing payment.
//
// PASS_18V: payment_method_code is required — the backend is the sole authority
// for the buyer payment fee. The client never submits a fee or gross amount.
type CreateBillingPaymentRequest struct {
	BillingID         uuid.UUID `json:"billing_id" binding:"required"`
	PaymentMethodCode string    `json:"payment_method_code" binding:"required"`
}

// CreatePayment handles POST /api/v1/payments.
// PAYMENT BOUNDARY HARDENING V1: Payment amount is DERIVED from Order, not received from client.
func (h *PaymentHandler) CreatePayment(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var req CreatePaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, fmt.Sprintf("Invalid request: %v", err))
		return
	}

	result, err := h.initiation.CreatePayment(ctx, userID, application.CreateOrderPaymentInput{
		OrderID:           req.OrderID,
		PaymentMethodCode: req.PaymentMethodCode,
		PriceSnapshotID:   req.PriceSnapshotID,
		UserAgent:         c.GetHeader("User-Agent"),
		IPAddress:         c.ClientIP(),
	})
	if err != nil {
		var notPayable *application.OrderNotPayableError
		switch {
		case errors.Is(err, application.ErrOrderNotFound):
			response.NotFound(c, "Order not found")
		case errors.Is(err, application.ErrPaymentOrderForbidden):
			response.Forbidden(c, "You can only create payment for your own orders")
		case errors.As(err, &notPayable):
			response.Conflict(c, fmt.Sprintf(
				"Order is not payable. Current status: %s", notPayable.Status,
			))
		case errors.Is(err, application.ErrPaymentWindowExpired):
			response.Gone(c, "Payment window has expired for this order")
		case errors.Is(err, application.ErrUnknownPaymentMethod):
			response.BadRequest(c, fmt.Sprintf("Unknown payment method: %s", req.PaymentMethodCode))
		case errors.Is(err, application.ErrPaymentMethodLookupFailed):
			response.InternalServerError(c, "Failed to load payment method")
		case errors.Is(err, application.ErrPaymentMethodDisabled):
			response.BadRequest(c, fmt.Sprintf("Payment method is disabled: %s", req.PaymentMethodCode))
		case errors.Is(err, application.ErrPricingSnapshotLoadFailed):
			response.InternalServerError(c, "Failed to load pricing token snapshot")
		case errors.Is(err, application.ErrPaymentMethodMismatch):
			response.Conflict(c, "Payment method does not match the method selected at checkout")
		case errors.Is(err, application.ErrOrderPaymentSnapshotInvalid):
			response.Error(c, http.StatusConflict, "INVALID_PAYMENT_SNAPSHOT",
				"Order payment fee snapshot is invalid; recreate the order")
		case errors.Is(err, application.ErrPaymentFeeCalculationFailed):
			response.InternalServerError(c, "Failed to calculate payment fee")
		case errors.Is(err, application.ErrGrossAmountNotPositive):
			response.BadRequest(c, "Gross amount must be positive")
		case errors.Is(err, application.ErrOrderCommissionInvalid):
			response.InternalServerError(c, "Invalid order configuration: base amount below commission")
		case errors.Is(err, application.ErrActivePaymentUnderReview):
			response.Error(c, http.StatusConflict, "INVALID_PAYMENT_STATUS",
				"Payment is under review; check payment status.")
		case errors.Is(err, application.ErrActivePaymentDifferentIntent):
			response.Conflict(c, "Active payment already exists with different intent")
		case errors.Is(err, application.ErrGatewayInitializationFailed):
			response.InternalServerError(c, "Failed to initialize payment gateway")
		case errors.Is(err, application.ErrPaymentInitializationInProgress):
			response.InternalServerError(c, "Payment initialization is already in progress; please retry")
		case errors.Is(err, application.ErrPaymentURLPersistenceFailed):
			response.InternalServerError(c, "Failed to persist payment URL")
		default:
			response.InternalServerError(c, "Failed to create payment")
		}
		return
	}

	response.Success(c, gin.H{
		"payment_id":               result.PaymentID,
		"status":                   result.Status,
		"payment_number":           result.PaymentNumber,
		"payment_url":              result.PaymentURL,
		"payment_method_code":      result.PaymentMethodCode,
		"buyer_payment_fee_amount": result.BuyerPaymentFeeAmount,
		"gross_amount":             result.GrossAmount,
		"reference_type":           result.ReferenceType,
		"reference_id":             result.ReferenceID,
		"expired_at":               result.ExpiredAt,
	})
}

// CreateBillingPayment handles POST /api/v1/payments/billing.
//
// Canonical use-case: Promotion contract funding.
// Source of truth for amount is billing.gross_amount (server-derived).
func (h *PaymentHandler) CreateBillingPayment(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var req CreateBillingPaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, fmt.Sprintf("Invalid request: %v", err))
		return
	}

	result, err := h.initiation.InitiateBillingPayment(ctx, userID, req.BillingID, req.PaymentMethodCode)
	if err != nil {
		if errors.Is(err, auth.ErrOwnerRequired) {
			response.Forbidden(c, "You can only create payment for your own billing")
			return
		}
		if errors.Is(err, billingApp.ErrPaymentIntentProcessing) {
			response.Error(c, http.StatusConflict, "PAYMENT_INTENT_PROCESSING", "A payment for this billing is being processed.")
			return
		}
		if errors.Is(err, billingApp.ErrPaymentIntentUnderReview) {
			response.Error(c, http.StatusConflict, "PAYMENT_INTENT_UNDER_REVIEW", "A payment for this billing is under review.")
			return
		}
		if errors.Is(err, billingApp.ErrPaymentIntentContention) {
			response.Error(c, http.StatusConflict, "PAYMENT_INTENT_CONTENTION", "Payment intent changed concurrently; retry.")
			return
		}
		if errors.Is(err, contractApp.ErrPromotionNotApproved) {
			response.Error(c, http.StatusConflict, "PROMOTION_NOT_APPROVED", "Promotion campaign is not approved.")
			return
		}
		if errors.Is(err, contractApp.ErrPromotionCreativeInvalidated) {
			response.Error(c, http.StatusConflict, "PROMOTION_CREATIVE_INVALIDATED", "Promotion creative is invalidated; payment is blocked.")
			return
		}
		if errors.Is(err, contractApp.ErrPromotionNotPayable) {
			response.Error(c, http.StatusConflict, "PROMOTION_NOT_PAYABLE", "Promotion campaign is not payable.")
			return
		}
		if errors.Is(err, promotionCutover.ErrPromotionFrozen) {
			response.Error(c, http.StatusConflict, "PROMOTION_WRITE_FROZEN", "Promotion writes are frozen for cutover; retry after unfreeze.")
			return
		}
		if errors.Is(err, promotionCutover.ErrFreezeAuthorityMissing) {
			response.Error(c, http.StatusServiceUnavailable, "PROMOTION_FREEZE_UNAVAILABLE", "Promotion freeze authority is unavailable.")
			return
		}
		if application.IsPaymentNotPending(err) {
			response.Conflict(c, "Billing payment is no longer pending; refresh billing status.")
			return
		}
		if strings.Contains(err.Error(), "persist billing payment URL") {
			response.InternalServerError(c, "Failed to persist billing payment URL")
			return
		}
		if strings.Contains(err.Error(), "not pending") {
			response.Conflict(c, "Billing is not payable")
			return
		}
		if strings.Contains(err.Error(), "payment method is disabled") {
			response.BadRequest(c, err.Error())
			return
		}
		if strings.Contains(err.Error(), "load payment method") {
			response.BadRequest(c, err.Error())
			return
		}
		h.log.Error("Failed to create billing payment",
			zap.String("user_id", userID.String()),
			zap.String("billing_id", req.BillingID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to create billing payment")
		return
	}

	response.Success(c, gin.H{
		"payment_id":     result.PaymentID,
		"payment_url":    result.PaymentURL,
		"gross_amount":   result.GrossAmount,
		"expired_at":     result.ExpiredAt,
		"reference_type": result.ReferenceType,
		"reference_id":   result.ReferenceID,
	})
}

// ListPaymentMethods handles GET /api/v1/payments/methods?order_id=<uuid>.
//
// LIFECYCLE: this is the POST-ORDER disclosure — it is keyed by order_id.
// The PRE-ORDER equivalent is ListPreOrderPaymentMethods.
func (h *PaymentHandler) ListPaymentMethods(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	orderIDParam := c.Query("order_id")
	orderID, err := uuid.Parse(orderIDParam)
	if err != nil {
		response.BadRequest(c, "order_id query parameter is required and must be a valid UUID")
		return
	}

	result, err := h.query.ListPaymentMethods(ctx, userID, orderID)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrOrderNotFound):
			response.NotFound(c, "Order not found")
		case errors.Is(err, application.ErrPaymentMethodListForbidden):
			response.Forbidden(c, "You can only view payment methods for your own orders")
		case errors.Is(err, application.ErrPaymentMethodsLoadFailed):
			response.InternalServerError(c, "Failed to load payment methods")
		case errors.Is(err, application.ErrPricingSnapshotLoadFailed):
			response.InternalServerError(c, "Failed to load pricing token snapshot")
		default:
			response.InternalServerError(c, "Failed to load payment methods")
		}
		return
	}

	out := make([]gin.H, 0, len(result.Methods))
	for _, o := range result.Methods {
		out = append(out, gin.H{
			"method_code":              o.MethodCode,
			"display_name":             o.DisplayName,
			"cash_amount":              result.BaseAmount,
			"buyer_payment_fee_amount": o.BuyerPaymentFeeAmount,
			"total_payable_amount":     o.FinalPayableAmount,
			"fee_disclosure":           o.Disclosure,
		})
	}

	response.Success(c, gin.H{
		"order_id":    result.OrderID,
		"base_amount": result.BaseAmount,
		"methods":     out,
	})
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
// SEMANTIC BOUNDARY: this surface emits `final_payable_amount` (after the
// payment fee). It deliberately does NOT emit `total_payable_amount`, which is
// the pre-fee preview amount on POST /pricing/preview — the two must never be
// confused.
func (h *PaymentHandler) ListPreOrderPaymentMethods(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	tokenParam := c.Query("pricing_token")
	tokenID, err := uuid.Parse(tokenParam)
	if err != nil {
		response.BadRequest(c, "pricing_token query parameter is required and must be a valid UUID")
		return
	}

	result, err := h.query.ListPreOrderPaymentMethods(ctx, userID, tokenID)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrPricingTokenNotFound):
			response.NotFound(c, "Pricing token not found")
		case errors.Is(err, application.ErrPricingTokenLoadFailed):
			response.InternalServerError(c, "Failed to load pricing token")
		case errors.Is(err, application.ErrPreOrderPricingForbidden):
			response.Forbidden(c, "You can only view pricing for your own checkout")
		case errors.Is(err, application.ErrPricingTokenUsed):
			response.Conflict(c, "Pricing token has already been used")
		case errors.Is(err, application.ErrPricingTokenExpired):
			response.Gone(c, "Pricing token has expired")
		case errors.Is(err, application.ErrPaymentMethodsLoadFailed):
			response.InternalServerError(c, "Failed to load payment methods")
		default:
			response.InternalServerError(c, "Failed to load payment methods")
		}
		return
	}

	out := make([]gin.H, 0, len(result.Methods))
	for _, o := range result.Methods {
		out = append(out, gin.H{
			"method_code":              o.MethodCode,
			"display_name":             o.DisplayName,
			"buyer_payment_fee_amount": o.BuyerPaymentFeeAmount,
			"final_payable_amount":     o.FinalPayableAmount,
			"quote_version":            o.QuoteVersion,
			"fee_disclosure":           o.Disclosure,
		})
	}

	response.Success(c, gin.H{
		"pricing_token": result.PricingToken,
		"expires_at":    result.ExpiresAt,
		"escrow_amount": result.EscrowAmount,
		"cash_amount":   result.CashAmount,
		"currency":      "IDR",
		"methods":       out,
	})
}

// SyncPayment handles POST /payments/:id/sync.
//
// On-demand payment status sync: runs the SAME canonical gateway-inquiry ->
// settle -> domain-finalization pipeline as the REC-5 discovery worker scan
// loop (single shared authority — no competing settle path), for the caller's
// own payment.
//
// Authorization: only the payment's owner may sync it. The response is a
// status projection, never the full payment row (GET /payments/:id remains
// the read authority).
func (h *PaymentHandler) SyncPayment(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	paymentID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid payment ID")
		return
	}

	result, err := h.query.SyncPayment(ctx, userID, paymentID)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrPaymentNotFound):
			response.NotFound(c, "Payment not found")
		case errors.Is(err, application.ErrPaymentSyncUnavailable):
			response.InternalServerError(c, "Payment sync is not available")
		case errors.Is(err, application.ErrPaymentSyncForbidden):
			response.Forbidden(c, "You can only sync your own payments")
		case errors.Is(err, application.ErrPaymentSyncFailed):
			response.InternalServerError(c, "Failed to sync payment status")
		case errors.Is(err, application.ErrPaymentReloadFailed):
			response.InternalServerError(c, "Failed to reload payment status")
		default:
			response.InternalServerError(c, "Failed to sync payment status")
		}
		return
	}

	response.Success(c, gin.H{
		"payment_id":     result.PaymentID.String(),
		"status":         result.Status,
		"provider_state": result.ProviderState,
		"settled":        result.Settled,
		"mutated":        result.Mutated,
	})
}

// GetPayment handles GET /api/v1/payments/:id.
func (h *PaymentHandler) GetPayment(c *gin.Context) {
	ctx := context.Background()

	// Get authenticated user ID from context
	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	// Parse payment ID from URL parameter
	paymentID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid payment ID")
		return
	}

	result, err := h.query.GetPayment(ctx, userID, paymentID)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrPaymentNotFound):
			response.NotFound(c, "Payment not found")
		case errors.Is(err, application.ErrPaymentAccessForbidden):
			response.Forbidden(c, "You can only view your own payments")
		default:
			response.InternalServerError(c, "Failed to fetch payment")
		}
		return
	}

	// Convert to response format (snake_case to match Flutter PaymentDto expectations)
	paymentData := gin.H{
		"id":                result.ID.String(),
		"payment_number":    result.PaymentNumber,
		"user_id":           result.UserID.String(),
		"gross_amount":      result.GrossAmount,
		"status":            result.Status,
		"midtrans_order_id": result.MidtransOrderID,
		"midtrans_transaction_id": func() *string {
			if result.TransactionID != nil && *result.TransactionID != "" {
				return result.TransactionID
			}
			return nil
		}(),
		"midtrans_payment_type": func() *string {
			if result.PaymentType != nil && *result.PaymentType != "" {
				return result.PaymentType
			}
			return nil
		}(),
		"reference_type": result.ReferenceType,
		"reference_id": func() *string {
			if result.ReferenceID != nil {
				refID := result.ReferenceID.String()
				return &refID
			}
			return nil
		}(),
		"created_at":  result.CreatedAt,
		"paid_at":     result.PaidAt,
		"expired_at":  result.ExpiredAt,
		"payment_url": result.PaymentURL,
		"price_snapshot_id": func() *string {
			if result.PriceSnapshotID != nil {
				psID := result.PriceSnapshotID.String()
				return &psID
			}
			return nil
		}(),
		"updated_at": result.UpdatedAt,
	}

	response.Success(c, paymentData)
}
