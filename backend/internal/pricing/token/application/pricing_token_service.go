// ============================================================================
// PRICING TOKEN SERVICE - SOURCE OF TRUTH
// ============================================================================
//
// SOURCE OF TRUTH: All pricing calculation must go through this service.
//
// DOMAIN RULE: This service is the SINGLE SOURCE OF TRUTH for pricing.
// - Values are computed once at token generation and NEVER recomputed
// - Order creation uses snapshot values directly (NO recalculation)
// - This eliminates duplicate logic and ensures pricing consistency
//
// BUSINESS RULES:
// - Commission calculated on (subtotal - discount) net amount
// - Commission safety: final_order_value >= commission_amount
// - Economic safety: discount percentage capped at 50% maximum
//
// NO PRICING CALCULATION SHALL HAPPEN OUTSIDE THIS SERVICE.
// ============================================================================
package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepoImpl "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forSaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	forSalerepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	negotiationRepoImpl "github.com/hishumi/backend/internal/commerce/negotiation/infrastructure/repository"
	negotiationrepo "github.com/hishumi/backend/internal/commerce/negotiation/repository"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingRepoImpl "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	shippingrepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	shippingQuoteEntity "github.com/hishumi/backend/internal/commerce/shipping/quote/entity"
	shippingquoteRepoImpl "github.com/hishumi/backend/internal/commerce/shipping/quote/infrastructure/repository"
	shippingquoteRepo "github.com/hishumi/backend/internal/commerce/shipping/quote/repository"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	addressrepo "github.com/hishumi/backend/internal/identity/address/repository"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	discountApp "github.com/hishumi/backend/internal/pricing/discount/application"
	discountentity "github.com/hishumi/backend/internal/pricing/discount/entity"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	pricingtokenrepoimpl "github.com/hishumi/backend/internal/pricing/token/infrastructure/repository"
	pricingtokenrepo "github.com/hishumi/backend/internal/pricing/token/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/shopspring/decimal"
)

// PricingTokenService handles pricing token generation and validation.
//
// ============================================================================
// PRICING TOKEN IS AUTHORITATIVE (PURE PRICING LAYER)
// ============================================================================
// CRITICAL ARCHITECTURAL RULE:
// - PricingToken is the SINGLE SOURCE OF TRUTH for pricing
// - Values are computed once at token generation and NEVER recomputed
// - Order creation uses snapshot values directly (NO recalculation)
// - This eliminates duplicate logic and ensures pricing consistency
// - Token stores immutable snapshot for validation during order creation
//
// This prevents:
// - Client-side price manipulation
// - Race conditions between preview and order creation
// - Stale pricing data being used for transactions
//
// FLOW:
// 1. GenerateForForSale/Negotiation/Auction → Token (PREVIEW)
// 2. Client displays preview to user
// 3. ValidateForOrderLocked → validates snapshot under lock, returns snapshot
// 4. Order creation uses the validated snapshot from token
//
// CHAT COMMERCE EXTENSION:
// - Supports token generation from accepted negotiations
// - Private agreement prices are used instead of forSale prices
//
// AUCTION EXTENSION:
// - Supports token generation from auctions (buy-now and bid-win checkout)
// - Auction prices are authoritative (buy-now price or winning bid)
type PricingTokenService struct {
	tokenRepo        pricingtokenrepo.PricingTokenRepository
	forSaleRepo      forSalerepo.ForSaleRepository
	shippingRepo     shippingrepo.ShippingSetupRepository
	coverageRepo     shippingrepo.ShippingCoverageRepository
	cityOverrideRepo shippingrepo.CityOverrideRepository
	addressRepo      addressrepo.AddressRepository
	configService    *platformconfigApp.ConfigService
	auctionRepo      *auctionRepoImpl.AuctionRepository
	discountService  *discountApp.DiscountService
	// Chat commerce dependencies (added for safety closure)
	negotiationRepo negotiationrepo.Repository
	// Shipping quote dependency (added for manual shipping quotes)
	shippingQuoteRepo shippingquoteRepo.ShippingQuoteRepository
}

// NewPricingTokenService creates a new PricingTokenService.
func NewPricingTokenService(
	configService *platformconfigApp.ConfigService,
) *PricingTokenService {
	return &PricingTokenService{
		tokenRepo:         pricingtokenrepoimpl.NewPricingTokenRepository(),
		forSaleRepo:       forSaleRepoImpl.NewForSaleRepository(),
		shippingRepo:      shippingRepoImpl.NewShippingSetupRepository(),
		coverageRepo:      shippingRepoImpl.NewShippingCoverageRepository(),
		cityOverrideRepo:  shippingRepoImpl.NewCityOverrideRepository(),
		addressRepo:       addressRepoImpl.NewAddressRepository(),
		configService:     configService,
		auctionRepo:       auctionRepoImpl.NewAuctionRepository(),
		discountService:   discountApp.NewDiscountService(),
		negotiationRepo:   negotiationRepoImpl.NewNegotiationRepository(),
		shippingQuoteRepo: shippingquoteRepoImpl.NewShippingQuoteRepository(),
	}
}

// GenerateForForSaleRequest contains the parameters for generating a pricing token.
//
// SHIPPING SOURCE (REPLACE MODE):
// - Exactly one of ShippingQuoteID or ShippingSetupID must be provided
// - If ShippingQuoteID is set, shipping cost comes from the manual quote
// - If ShippingSetupID is set, shipping cost comes from forSale shipping options
// - Providing both or neither is a validation error
type GenerateForForSaleRequest struct {
	UserID          uuid.UUID
	ProductID       uuid.UUID
	SourceType      string
	SourceID        uuid.UUID
	Quantity        int
	ShippingSetupID *uuid.UUID // Optional: Pointer to allow nil when using ShippingQuote
	ShippingQuoteID *uuid.UUID // Optional: When set, uses manual shipping quote
	ChatID          *uuid.UUID // Required when ShippingQuoteID is set: the conversation that produced the quote
	AddressID       uuid.UUID
	DiscountCode    *string
}

// GenerateForForSaleResponse contains the generated pricing token and its snapshot.
type GenerateForForSaleResponse struct {
	Token           uuid.UUID
	ExpiresAt       string
	PricingSnapshot PricingSnapshot
	// ShippingQuote is the token-bound quote projection for quote checkouts.
	ShippingQuote *ShippingQuoteSummary
}

// ShippingQuoteSummary is the token-bound projection of a manual shipping
// quote. Checkout renders THIS data (not the chat card) so the displayed
// offer is exactly the one the pricing token was built from.
//
// CheckoutUsable delegates to the quote entity's canonical buyer-usability
// predicate; the UI never recomputes quote lifecycle.
type ShippingQuoteSummary struct {
	ID                      string `json:"id"`
	Status                  string `json:"status"`
	TransportType           string `json:"transport_type"`
	CourierName             string `json:"courier_name"`
	Cost                    int64  `json:"cost"`
	DestinationProvinceID   string `json:"destination_province_id,omitempty"`
	DestinationProvinceName string `json:"destination_province_name,omitempty"`
	DestinationCityID       string `json:"destination_city_id,omitempty"`
	DestinationCityName     string `json:"destination_city_name,omitempty"`
	ExpiresAt               string `json:"expires_at,omitempty"`
	CheckoutUsable          bool   `json:"checkout_usable"`
}

func buildShippingQuoteSummary(q *shippingQuoteEntity.ShippingQuote) *ShippingQuoteSummary {
	if q == nil {
		return nil
	}
	summary := &ShippingQuoteSummary{
		ID:            q.ID.String(),
		Status:        string(q.Status),
		TransportType: string(q.TransportType),
		CourierName:   q.CourierName,
		Cost:          q.Cost.Int64(),
	}
	if q.DestinationProvinceID != nil {
		summary.DestinationProvinceID = *q.DestinationProvinceID
	}
	if q.DestinationProvinceName != nil {
		summary.DestinationProvinceName = *q.DestinationProvinceName
	}
	if q.DestinationCityID != nil {
		summary.DestinationCityID = *q.DestinationCityID
	}
	if q.DestinationCityName != nil {
		summary.DestinationCityName = *q.DestinationCityName
	}
	if q.ExpiresAt != nil {
		summary.ExpiresAt = q.ExpiresAt.Format(time.RFC3339)
	}
	summary.CheckoutUsable = q.IsBuyerUsableAt(time.Now())
	return summary
}

// PricingSnapshot contains the complete pricing breakdown.
type PricingSnapshot struct {
	UnitPrice               money.Money      `json:"unit_price"`
	Quantity                int              `json:"quantity"`
	Subtotal                money.Money      `json:"subtotal"`
	ShippingTotal           money.Money      `json:"shipping_total"`
	CommissionPercent       int64            `json:"commission_percent"`
	CommissionAmount        money.Money      `json:"commission_amount"`
	DiscountAmount          money.Money      `json:"discount_amount"`
	DiscountedProductAmount int64            `json:"discounted_product_amount"`
	ServiceFeeAmount        money.Money      `json:"service_fee_amount"`
	TotalPayableAmount      money.Money      `json:"total_payable_amount"`
	DiscountCode            *string          `json:"discount_code,omitempty"`
	DiscountType            *string          `json:"discount_type,omitempty"`
	DiscountValue           *decimal.Decimal `json:"discount_value,omitempty"`
	EscrowAmount            money.Money      `json:"escrow_amount"`

	// ============================================================================
	// SHIPPING MODE INDICATOR (UI CONTRACT FIX)
	// ============================================================================
	// ShippingMode indicates the shipping source for UI to properly display:
	// - "quote": Manual shipping quote from seller (no shipping option selection)
	// - "standard": Standard forSale shipping options (user selects shipping)
	//
	// This allows UI to:
	// - Hide shipping option dropdown when mode is "quote"
	// - Show appropriate labels ("Pengiriman (Hasil Negosiasi)" vs "Pilih Pengiriman")
	// - Prevent dual source confusion
	ShippingMode string `json:"shipping_mode"` // "standard" | "quote"
}

// MarshalJSON serializes the snapshot with every money field emitted as int64
// minor units.
//
// money.Money holds an unexported int64 and implements no json.Marshaler, so a
// struct-embedded money.Money marshals to `{}`. Serializing this snapshot
// directly (POST /pricing/preview) therefore emitted non-numeric amounts, so
// clients never received the canonical keys — e.g. total_payable_amount and
// escrow_amount (PD+S) arrived as `{}` instead of a number. ValidateToken and
// GetToken already emit int64 via pricingSnapshotFromEntity; this makes the
// preview path honor the same numeric contract without changing the key set.
//
// BUYER WIRE CONTRACT: commission_percent/commission_amount are seller-side
// deductions. They remain computed on the token (settlement still needs them)
// but are NEVER emitted on the buyer-facing pricing preview/validate/get
// surfaces.
func (s PricingSnapshot) MarshalJSON() ([]byte, error) {
	type pricingSnapshotJSON struct {
		UnitPrice               int64            `json:"unit_price"`
		Quantity                int              `json:"quantity"`
		Subtotal                int64            `json:"subtotal"`
		ShippingTotal           int64            `json:"shipping_total"`
		DiscountAmount          int64            `json:"discount_amount"`
		DiscountedProductAmount int64            `json:"discounted_product_amount"`
		ServiceFeeAmount        int64            `json:"service_fee_amount"`
		TotalPayableAmount      int64            `json:"total_payable_amount"`
		DiscountCode            *string          `json:"discount_code,omitempty"`
		DiscountType            *string          `json:"discount_type,omitempty"`
		DiscountValue           *decimal.Decimal `json:"discount_value,omitempty"`
		EscrowAmount            int64            `json:"escrow_amount"`
		ShippingMode            string           `json:"shipping_mode"`
	}
	return json.Marshal(pricingSnapshotJSON{
		UnitPrice:               s.UnitPrice.Int64(),
		Quantity:                s.Quantity,
		Subtotal:                s.Subtotal.Int64(),
		ShippingTotal:           s.ShippingTotal.Int64(),
		DiscountAmount:          s.DiscountAmount.Int64(),
		DiscountedProductAmount: s.DiscountedProductAmount,
		ServiceFeeAmount:        s.ServiceFeeAmount.Int64(),
		TotalPayableAmount:      s.TotalPayableAmount.Int64(),
		DiscountCode:            s.DiscountCode,
		DiscountType:            s.DiscountType,
		DiscountValue:           s.DiscountValue,
		EscrowAmount:            s.EscrowAmount.Int64(),
		ShippingMode:            s.ShippingMode,
	})
}

// GenerateForForSale generates a pricing token for a forSale purchase.
// It calculates the complete pricing snapshot and stores it for later validation.
//
// SHIPPING SOURCE (REPLACE MODE):
// - Exactly one of ShippingQuoteID or ShippingSetupID must be provided
// - If ShippingQuoteID is set, shipping cost comes from the manual quote
// - If ShippingSetupID is set, shipping cost comes from forSale shipping options
// - Providing both or neither is a validation error
func (s *PricingTokenService) GenerateForForSale(
	ctx context.Context,
	tx db.Tx,
	req *GenerateForForSaleRequest,
) (*GenerateForForSaleResponse, error) {
	// ============================================================================
	// STEP 0: VALIDATE SHIPPING SOURCE (EXACTLY ONE REQUIRED)
	// ============================================================================
	hasShippingQuote := req.ShippingQuoteID != nil && *req.ShippingQuoteID != uuid.Nil
	hasShippingSetup := req.ShippingSetupID != nil && *req.ShippingSetupID != uuid.Nil

	if hasShippingQuote && hasShippingSetup {
		return nil, fmt.Errorf("invalid shipping source: both shipping_quote_id and shipping_option_id cannot be provided")
	}
	if !hasShippingQuote && !hasShippingSetup {
		return nil, fmt.Errorf("invalid shipping source: either shipping_quote_id or shipping_option_id must be provided")
	}
	// A manual shipping quote is conversation-scoped: the token MUST carry the
	// originating chat so order creation can enforce that the quote is used only
	// in the conversation that produced it.
	if hasShippingQuote && req.ChatID == nil {
		return nil, fmt.Errorf("chat_id is required when using shipping_quote_id")
	}

	// Validate quantity
	if req.Quantity <= 0 {
		return nil, fmt.Errorf("invalid quantity: %d", req.Quantity)
	}

	// Fetch product authority using the ForSale UUID (source_id)
	forSale, err := s.forSaleRepo.GetByID(ctx, tx, req.SourceID)
	if err != nil {
		return nil, fmt.Errorf("forSale not found: %w", err)
	}

	// Validate forSale is active
	if forSale.Status != forSaleentity.ForSaleStatusActive {
		return nil, fmt.Errorf("forSale is not active: %s", forSale.Status)
	}
	if forSale.Visibility == forSaleentity.ForSaleVisibilityPrivate &&
		!commerceShared.EvaluateForSaleViewAccess(commerceShared.ForSaleViewAccessInput{
			ViewerID: req.UserID, SellerID: forSale.SellerID,
			RecipientBuyerID: forSale.RecipientBuyerID,
			Status:           string(forSale.Status), Visibility: string(forSale.Visibility),
		}) {
		return nil, fmt.Errorf("requester is not authorized for this private For Sale")
	}

	// Validate sufficient stock
	if forSale.QuantityAvailable < req.Quantity {
		return nil, fmt.Errorf("insufficient stock: requested=%d, available=%d", req.Quantity, forSale.QuantityAvailable)
	}

	// Prevent self-purchase
	if forSale.SellerID == req.UserID {
		return nil, errors.New("cannot purchase own forSale")
	}

	// ============================================================================
	// STEP 1: DETERMINE SHIPPING COST AND DETAILS
	// ============================================================================
	var shippingTotal money.Money
	var shippingSetupID uuid.UUID
	var shippingSetupName string
	var shippingTransportType string
	var quoteSummary *ShippingQuoteSummary

	if hasShippingQuote {
		// ========================================================================
		// SHIPPING QUOTE MODE: Use manual shipping quote
		// ========================================================================
		quote, err := s.shippingQuoteRepo.GetByID(ctx, tx, *req.ShippingQuoteID)
		if err != nil {
			return nil, fmt.Errorf("shipping quote not found: %w", err)
		}

		// Validate quote belongs to the same forSale
		if quote.ProductID != req.ProductID {
			return nil, fmt.Errorf("shipping quote product mismatch: quote_product=%s, request_product=%s",
				quote.ProductID, req.ProductID)
		}
		if quote.SourceType == nil || quote.SourceID == nil || *quote.SourceType != req.SourceType || *quote.SourceID != req.SourceID {
			quoteSourceType := "<nil>"
			quoteSourceID := "<nil>"
			if quote.SourceType != nil {
				quoteSourceType = *quote.SourceType
			}
			if quote.SourceID != nil {
				quoteSourceID = quote.SourceID.String()
			}
			return nil, fmt.Errorf("shipping quote source mismatch: quote=%s:%s request=%s:%s",
				quoteSourceType, quoteSourceID, req.SourceType, req.SourceID)
		}

		// Validate quote is for the same buyer
		if quote.BuyerID != req.UserID {
			return nil, fmt.Errorf("shipping quote buyer mismatch: quote_buyer=%s, requester=%s",
				quote.BuyerID, req.UserID)
		}

		// Use quote cost as shipping total
		shippingTotal = quote.Cost

		// Quote identity IS the shipping identity: the order snapshot must
		// carry the seller's real transport type + service name, never a
		// generic "manual" placeholder.
		shippingSetupID = uuid.Nil
		shippingSetupName = quote.CourierName
		shippingTransportType = string(quote.TransportType)
		quoteSummary = buildShippingQuoteSummary(quote)
	} else {
		// ========================================================================
		// SHIPPING OPTION MODE: Use forSale shipping options
		// ========================================================================
		// Fetch shipping option
		shippingSetup, err := s.shippingRepo.GetByID(ctx, tx, *req.ShippingSetupID)
		if err != nil {
			return nil, fmt.Errorf("shipping option not found: %w", err)
		}

		// Get buyer province/city for shipping coverage and override lookup.
		provinceCode, cityCode, _, err := s.getAddressLocation(ctx, tx, req.AddressID)
		if err != nil {
			return nil, fmt.Errorf("failed to get buyer location: %w", err)
		}

		// Resolve the effective rate for this destination (city override wins).
		shippingTotal, err = s.getShippingCostAndETA(ctx, tx, *req.ShippingSetupID, provinceCode, cityCode)
		if err != nil {
			return nil, fmt.Errorf("failed to get shipping cost for province %s city %s: %w", provinceCode, cityCode, err)
		}

		// Store shipping option details
		shippingSetupID = shippingSetup.ID
		shippingSetupName = shippingSetup.Name
		shippingTransportType = string(shippingSetup.TransportType)
	}

	// Calculate base pricing
	unitPrice := forSale.PricePerUnit
	subtotal := money.New(int64(req.Quantity) * unitPrice.Int64())

	// Initialize discount values
	var discountID *uuid.UUID
	var discountCode *string
	var discountType *discountentity.DiscountType
	var discountValue *decimal.Decimal
	var discountAmount money.Money = money.Zero()

	// Apply discount if provided
	// DISCOUNT TRUTH: Validate and calculate discount using canonical discount domain
	// No placeholder acceptance - either valid discount or error returned
	if req.DiscountCode != nil && *req.DiscountCode != "" {
		result, err := s.discountService.ApplyDiscountAtCheckout(
			ctx,
			tx,
			req.UserID,
			*req.DiscountCode,
			subtotal.Int64(),
			discountentity.DiscountContextForSale,
			&forSale.SellerID,
		)
		if err != nil {
			// Return validation error to user - honest failure instead of silent ignore
			return nil, fmt.Errorf("discount validation failed: %w", err)
		}

		// Store validated discount details in pricing token
		// CRITICAL: Store DiscountID for atomic usage recording during token consumption
		discountID = &result.DiscountID
		discountCode = &result.Code
		dt := result.Type
		discountType = &dt
		discountValue = &result.Value
		discountAmount = money.New(result.DiscountAmount.IntPart())
	}

	// ============================================================================
	// CANONICAL POST-DISCOUNT MONEY FLOW
	// ============================================================================
	commissionPercent := s.configService.GetForSaleCommission(ctx, tx)
	postDiscount, err := calculatePostDiscountMoneyFlow(subtotal, discountAmount, shippingTotal, commissionPercent)
	if err != nil {
		return nil, err
	}

	// Fetch address snapshot
	addressSnapshot, err := s.getAddressSnapshot(ctx, tx, req.AddressID)
	if err != nil {
		return nil, fmt.Errorf("failed to get address snapshot: %w", err)
	}

	// Create pricing token with shipping quote ID if applicable
	token := pricingtokenentity.NewPricingToken(
		req.UserID,
		req.ProductID,
		req.SourceType,
		req.SourceID,
		req.Quantity,
		unitPrice,
		shippingTotal,
		commissionPercent.IntPart(),
		postDiscount.CommissionAmount,
		postDiscount.EscrowAmount,
		money.Zero(),
		shippingSetupID,
		shippingSetupName,
		shippingTransportType,
		req.AddressID,
		addressSnapshot,
		discountID, // Added for atomic discount usage recording
		discountCode,
		discountType,
		discountValue,
		discountAmount,
		req.ShippingQuoteID,                  // Optional: Pass shipping quote ID
		postDiscount.DiscountedProductAmount, // Canonical discounted product value (PD)
	)
	// Canonical conversation binding (quote checkouts): carried so order creation
	// can enforce the quote is used only in the conversation that produced it.
	token.ChatID = req.ChatID

	// Store token
	if err := s.tokenRepo.CreateTx(ctx, tx, token); err != nil {
		return nil, fmt.Errorf("failed to create pricing token: %w", err)
	}

	// Prepare response
	var discountTypeStr *string
	if discountType != nil {
		dt := string(*discountType)
		discountTypeStr = &dt
	}

	// Determine shipping mode based on whether we're using a shipping quote
	// This allows the UI to properly display shipping options vs fixed quote
	shippingMode := "standard"
	if hasShippingQuote {
		shippingMode = "quote"
	}

	return &GenerateForForSaleResponse{
		Token:         token.Token,
		ExpiresAt:     token.ExpiresAt.Format("2006-01-02T15:04:05Z07:00"),
		ShippingQuote: quoteSummary,
		PricingSnapshot: PricingSnapshot{
			UnitPrice:               unitPrice,
			Quantity:                req.Quantity,
			Subtotal:                subtotal,
			ShippingTotal:           shippingTotal,
			CommissionPercent:       commissionPercent.IntPart(),
			CommissionAmount:        postDiscount.CommissionAmount,
			DiscountAmount:          discountAmount,
			DiscountedProductAmount: postDiscount.DiscountedProductAmount,
			ServiceFeeAmount:        money.Zero(),
			TotalPayableAmount:      postDiscount.TotalPayableAmount,
			DiscountCode:            discountCode,
			DiscountType:            discountTypeStr,
			DiscountValue:           discountValue,
			EscrowAmount:            postDiscount.EscrowAmount,
			ShippingMode:            shippingMode,
		},
	}, nil
}

// ValidateForOrderLocked validates a pricing token for order creation without consuming it.
//
// ============================================================================
// PREVIEW-ONLY SEMANTICS ENFORCEMENT
// ============================================================================
// CRITICAL: This method enforces that pricing is always computed by the backend.
//
// The pricing token was created at preview time with a complete pricing snapshot.
// This method validates that the snapshot hasn't been tampered with and that
// all parameters match exactly what was previewed to the user.
//
// Returned snapshot is IMMUTABLE and used directly for order creation.
// No pricing recalculation happens at order creation time - the snapshot
// from the validated token is the source of truth.
//
// This should be called atomically with order creation (within same transaction).
// The token row is locked FOR UPDATE so no concurrent transaction can consume it
// before this transaction either finalizes or rolls back.
func (s *PricingTokenService) ValidateForOrderLocked(
	ctx context.Context,
	tx db.Tx,
	token uuid.UUID,
	requesterID uuid.UUID,
	productID uuid.UUID,
	sourceType string,
	sourceID uuid.UUID,
	quantity int,
	addressID uuid.UUID,
	shippingSetupID uuid.UUID,
) (*pricingtokenentity.PricingToken, error) {
	// Fetch token with FOR UPDATE lock to prevent concurrent use
	pricingToken, err := s.tokenRepo.GetByTokenForUpdate(ctx, tx, token)
	if err != nil {
		if errors.Is(err, pricingtokenentity.ErrTokenNotFound) {
			return nil, pricingtokenentity.NewValidationError(
				pricingtokenentity.CodeTokenNotFound,
				"pricing token not found",
			)
		}
		return nil, fmt.Errorf("failed to fetch pricing token: %w", err)
	}

	quantityToValidate := quantity
	if quantityToValidate <= 0 {
		quantityToValidate = pricingToken.Quantity
	}

	// Validate token for order creation
	if err := pricingToken.ValidateForOrder(
		requesterID,
		productID,
		sourceType,
		sourceID,
		quantityToValidate,
		addressID,
		shippingSetupID,
	); err != nil {
		return nil, err
	}

	return pricingToken, nil
}

// FinalizeOrderConsumption marks a previously validated token as used and links it to the real order.
//
// This MUST be called in the same transaction as ValidateForOrder and order creation.
// If the transaction rolls back, both the order row and token usage rollback together.
func (s *PricingTokenService) FinalizeOrderConsumption(
	ctx context.Context,
	tx db.Tx,
	pricingToken *pricingtokenentity.PricingToken,
	orderID uuid.UUID,
) error {
	// ============================================================
	// ATOMIC DISCOUNT USAGE RECORDING (STEP 6)
	// ============================================================
	// Record discount usage atomically with token consumption.
	// This ensures discount cannot be used twice in concurrent requests.
	//
	// If pricingToken.DiscountID is set, the discount is validated
	// and its usage is recorded in the same transaction as token marking.
	// This prevents race conditions where discount could be used multiple times.
	// ============================================================
	if pricingToken.DiscountID != nil {
		if err := s.discountService.RecordUsage(
			ctx,
			tx,
			*pricingToken.DiscountID,
			pricingToken.UserID,
			orderID,
		); err != nil {
			return fmt.Errorf("failed to record discount usage: %w", err)
		}
	}

	// Mark token as used
	if err := s.tokenRepo.MarkAsUsedTx(ctx, tx, pricingToken.ID, orderID); err != nil {
		return fmt.Errorf("failed to mark token as used: %w", err)
	}

	return nil
}

// GetSnapshot retrieves a pricing token's snapshot without consuming it.
// Useful for re-displaying order details before final confirmation.
func (s *PricingTokenService) GetSnapshot(
	ctx context.Context,
	tx db.Tx,
	token uuid.UUID,
) (*pricingtokenentity.PricingToken, error) {
	pricingToken, err := s.tokenRepo.GetByToken(ctx, tx, token)
	if err != nil {
		return nil, err
	}
	return pricingToken, nil
}

// Helper functions

// calculateCommission calculates the commission amount.
func calculateCommission(subtotal money.Money, percent decimal.Decimal) money.Money {
	commission := subtotal.Int64() * percent.IntPart() / 100
	return money.New(commission)
}

// ============================================================================
// CANONICAL POST-DISCOUNT MONEY FLOW
// ============================================================================
//
// Every pricing model (For Sale, Negotiation, Auction) converges into this
// single canonical money-flow calculation after discount is applied.
//
// Input:
//
//	P    = final product transaction price (subtotal before discount)
//	D    = discount amount (from DiscountService)
//	S    = shipping cost
//	C%   = commission percent (rate varies by selling surface)
//
// Output:
//
//	PD             = P - D (discounted product value)
//	Commission     = f(PD, C%)
//	CommissionSafe = PD + S >= Commission (rejection if false)
//	Escrow         = PD + S
//	DiscountedProductAmount = PD
//
// This function is the SINGLE authority for post-discount money calculations.
// No path-specific money logic may exist outside this function.
type PostDiscountMoneyFlow struct {
	DiscountedProduct       int64
	CommissionAmount        money.Money
	EscrowAmount            money.Money
	TotalPayableAmount      money.Money
	DiscountedProductAmount int64
}

func calculatePostDiscountMoneyFlow(
	subtotal money.Money,
	discountAmount money.Money,
	shippingTotal money.Money,
	commissionPercent decimal.Decimal,
) (*PostDiscountMoneyFlow, error) {
	// PD = P - D
	netSubtotal := subtotal.Sub(discountAmount)
	PD := subtotal.Int64() - discountAmount.Int64()

	// Commission = f(PD, C%)
	commissionAmount := calculateCommission(netSubtotal, commissionPercent)

	// Commission safety: PD + S >= Commission
	finalOrderValue := PD + shippingTotal.Int64()
	if finalOrderValue < commissionAmount.Int64() {
		return nil, fmt.Errorf(
			"discount rejected: final_order_value (%d) < commission_amount (%d): discount cannot reduce order value below safe commission threshold",
			finalOrderValue, commissionAmount.Int64())
	}

	// Escrow = PD + S
	escrowAmount := money.New(PD).Add(shippingTotal)

	// Total payable = Escrow + ServiceFee (fee unknown at preview time)
	serviceFeeAmount := money.Zero()
	totalPayableAmount := escrowAmount.Add(serviceFeeAmount)

	return &PostDiscountMoneyFlow{
		DiscountedProduct:       PD,
		CommissionAmount:        commissionAmount,
		EscrowAmount:            escrowAmount,
		TotalPayableAmount:      totalPayableAmount,
		DiscountedProductAmount: PD,
	}, nil
}

// getAddressSnapshot retrieves an address as a JSON snapshot.
func (s *PricingTokenService) getAddressSnapshot(
	ctx context.Context,
	tx db.Tx,
	addressID uuid.UUID,
) ([]byte, error) {
	address, err := s.addressRepo.GetByID(ctx, tx, addressID)
	if err != nil {
		return nil, err
	}
	// Convert to JSON snapshot (location only: no recipient name, no phone —
	// contacts live on profiles and per-order fields, never on addresses).
	return json.Marshal(map[string]interface{}{
		"id":             address.ID,
		"province_id":    address.ProvinceID,
		"province_name":  address.ProvinceName,
		"city_id":        address.CityID,
		"city_name":      address.CityName,
		"district_id":    address.DistrictID,
		"district_name":  address.DistrictName,
		"village_id":     address.VillageID,
		"village_name":   address.VillageName,
		"street_address": address.StreetAddress,
		"postal_code":    address.PostalCode,
		"latitude":       address.Latitude,
		"longitude":      address.Longitude,
	})
}

// getAddressLocation retrieves the buyer's province/city codes for shipping
// coverage and city-override lookup.
func (s *PricingTokenService) getAddressLocation(
	ctx context.Context,
	tx db.Tx,
	addressID uuid.UUID,
) (provinceCode string, cityCode string, provinceName string, err error) {
	address, err := s.addressRepo.GetByID(ctx, tx, addressID)
	if err != nil {
		return "", "", "", fmt.Errorf("address not found: %w", err)
	}
	if address.ProvinceID == "" {
		return "", "", "", fmt.Errorf("address missing province_id: %s", addressID)
	}
	return address.ProvinceID, address.CityID, address.ProvinceName, nil
}

// getShippingCostAndETA resolves the shipping cost for the buyer's exact
// destination. It delegates the city-over-province precedence to the ONE
// shipping resolver so preview and order creation share the same rule.
// Returns an explicit error when the province or city is not served.
func (s *PricingTokenService) getShippingCostAndETA(
	ctx context.Context,
	tx db.Tx,
	shippingSetupID uuid.UUID,
	provinceCode string,
	cityCode string,
) (shippingCost money.Money, err error) {
	coverage, err := s.coverageRepo.GetByOptionAndProvince(ctx, tx, shippingSetupID, provinceCode)
	if err != nil {
		return money.Zero(), fmt.Errorf("shipping coverage not found for province %s: %w", provinceCode, err)
	}

	rate, available, err := shippingApp.ResolveEffectiveRate(
		ctx, tx, s.cityOverrideRepo, coverage, cityCode,
	)
	if err != nil {
		return money.Zero(), fmt.Errorf("failed to resolve shipping rate for province %s city %s: %w", provinceCode, cityCode, err)
	}
	if !available {
		return money.Zero(), fmt.Errorf("shipping not available for province %s city %s", provinceCode, cityCode)
	}
	return rate, nil
}

// ValidateForOrderRequest represents the validation request parameters.
//
// SHIPPING SOURCE (REPLACE MODE):
// - Exactly one of ShippingQuoteID or ShippingSetupID must be provided
// - If ShippingQuoteID is set, shipping comes from manual quote
// - If ShippingSetupID is set, shipping comes from forSale options
type ValidateForOrderRequest struct {
	Token           uuid.UUID
	RequesterID     uuid.UUID
	ProductID       uuid.UUID
	SourceType      string
	SourceID        uuid.UUID
	Quantity        int
	AddressID       uuid.UUID
	ShippingSetupID *uuid.UUID // Optional: Pointer to allow nil when using ShippingQuote
	ShippingQuoteID *uuid.UUID // Optional: When set, uses manual shipping quote
}

// ValidateForOrder validates a pricing token without consuming it.
// Returns the pricing snapshot if valid, or an error if validation fails.
func (s *PricingTokenService) ValidateForOrder(
	ctx context.Context,
	tx db.Tx,
	req *ValidateForOrderRequest,
) (*pricingtokenentity.PricingToken, error) {
	// Fetch token (without lock for read-only validation)
	pricingToken, err := s.tokenRepo.GetByToken(ctx, tx, req.Token)
	if err != nil {
		if errors.Is(err, pricingtokenentity.ErrTokenNotFound) {
			return nil, pricingtokenentity.NewValidationError(
				pricingtokenentity.CodeTokenNotFound,
				"pricing token not found",
			)
		}
		return nil, fmt.Errorf("failed to fetch pricing token: %w", err)
	}

	// Determine shipping option ID for validation
	// If token has ShippingQuoteID, pass uuid.Nil for shipping option validation
	shippingSetupID := uuid.Nil
	if req.ShippingSetupID != nil {
		shippingSetupID = *req.ShippingSetupID
	}

	// Validate token for order creation
	if err := pricingToken.ValidateForOrder(
		req.RequesterID,
		req.ProductID,
		req.SourceType,
		req.SourceID,
		req.Quantity,
		req.AddressID,
		shippingSetupID,
	); err != nil {
		return nil, err
	}

	return pricingToken, nil
}

// ============================================================================
// CHAT COMMERCE: GENERATE TOKEN FROM NEGOTIATION
// ============================================================================

// GenerateForNegotiationRequest contains parameters for generating a pricing token from an accepted negotiation.
//
// SHIPPING AUTHORITY (N3 CONVERGENCE):
// - Exactly one of ShippingSetupID or ShippingQuoteID must be provided.
// - Quote path uses quote.cost as shipping total; option path uses coverage.
type GenerateForNegotiationRequest struct {
	UserID        uuid.UUID
	NegotiationID uuid.UUID
	// Quantity is the number of units the buyer chose. The agreed price is PER
	// UNIT (owner truth): subtotal = accepted_price × quantity. The client only
	// supplies the quantity — the unit price is always the session's
	// accepted_price.
	Quantity        int
	AddressID       uuid.UUID
	ShippingSetupID *uuid.UUID // Optional: nil when using ShippingQuoteID (N3 XOR)
	ShippingQuoteID *uuid.UUID // Optional: nil when using ShippingSetupID (N3 XOR)
	ChatID          *uuid.UUID // Required when ShippingQuoteID is set: the conversation that produced the quote
	DiscountCode    *string
}

// GenerateForNegotiationResponse contains the generated pricing token and its snapshot.
type GenerateForNegotiationResponse struct {
	Token           uuid.UUID
	ExpiresAt       string
	PricingSnapshot PricingSnapshot
	ShippingQuote   *ShippingQuoteSummary
}

// GenerateForNegotiation generates a pricing token from an accepted negotiation.
//
// CRITICAL INVARIANT:
// Order price MUST come from negotiation_sessions.accepted_price in the database.
// NEVER from external input or parameters. This prevents price manipulation attacks.
//
// CHAT COMMERCE SAFETY:
// - Validates negotiation is accepted and belongs to the buyer
// - Uses negotiated price (NOT forSale price) as unit price
// - Token is linked to negotiation_id for validation
// - Token consumption creates order with negotiated price
//
// DISCOUNT: Negotiation supports promo discounts.
// - Discount is calculated against the final negotiated price (P).
// - The negotiated price is the final transaction price, not the forSale price.
func (s *PricingTokenService) GenerateForNegotiation(
	ctx context.Context,
	tx db.Tx,
	req *GenerateForNegotiationRequest,
) (*GenerateForNegotiationResponse, error) {
	// ============================================================
	// DISCOUNT: Negotiation discounts use the final negotiated price (P).
	// The negotiated price is the final transaction price, not the forSale price.
	// Discount is applied during the subsequent checkout/pricing-token flow.
	// ============================================================
	// STEP 1: VALIDATE NEGOTIATION
	// ============================================================
	session, err := s.negotiationRepo.GetSession(ctx, tx, req.NegotiationID)
	if err != nil {
		return nil, fmt.Errorf("negotiation session not found: %w", err)
	}

	// Guard: User must be the buyer — runs BEFORE the settlement gate so a
	// non-buyer can never observe a session's settlement state (OrderID).
	if session.BuyerID != req.UserID {
		return nil, fmt.Errorf("negotiation buyer mismatch: session_buyer=%s, requester=%s",
			session.BuyerID, req.UserID)
	}

	// Lifecycle settlement eligibility — one canonical entity predicate
	// (accepted AND not expired AND not settled). The switch below only maps
	// the failure to a distinct actionable error; the eligibility decision
	// itself lives in NegotiationSession.CanSettle.
	if !session.CanSettle() {
		switch {
		case session.Status != negotiationEntity.NegotiationStatusAccepted:
			return nil, fmt.Errorf("negotiation is not accepted: current_status=%s", session.Status)
		case session.IsExpired():
			// NEGOTIATION EXPIRY CONSISTENCY: Even if status is "accepted", an
			// expired negotiation must not be settleable (no token generation).
			return nil, fmt.Errorf("negotiation expired: session_id=%s, expired_at=%v",
				session.ID, session.ExpiresAt)
		default:
			// Status accepted + not expired + CanSettle false ⇒ already settled
			// (OrderID != nil && != uuid.Nil) — duplicate order prevention.
			return nil, fmt.Errorf("negotiation already settled: order_id=%s", *session.OrderID)
		}
	}

	// CRITICAL: Validate accepted_price is set
	// This is the ONLY source of truth for order unit price
	if session.AcceptedPrice == nil {
		return nil, fmt.Errorf("negotiation accepted_price not set: session_id=%s, status=%s",
			session.ID, session.Status)
	}

	// ============================================================
	// STEP 2.5: QUANTITY — the agreed price is PER UNIT (owner truth)
	// ============================================================
	// The client may ONLY choose how many units to buy; the unit price always
	// comes from the session's accepted_price. subtotal = accepted_price × qty.
	quantity := req.Quantity
	if quantity <= 0 {
		return nil, fmt.Errorf("invalid quantity: %d", quantity)
	}

	// ============================================================
	// STEP 3: VALIDATE SALE SURFACE / PRODUCT
	// ============================================================
	if session.ForSaleID == uuid.Nil {
		return nil, fmt.Errorf("negotiation session has no for_sale_id")
	}
	forSale, err := s.forSaleRepo.GetByID(ctx, tx, session.ForSaleID)
	if err != nil {
		return nil, fmt.Errorf("For Sale not found: %w", err)
	}

	if forSale.Status != forSaleentity.ForSaleStatusActive {
		return nil, fmt.Errorf("forSale is not active: %s", forSale.Status)
	}
	if session.SellerID != forSale.SellerID {
		return nil, fmt.Errorf("negotiation seller mismatch: session_seller=%s, for_sale_seller=%s", session.SellerID, forSale.SellerID)
	}
	if forSale.Visibility == forSaleentity.ForSaleVisibilityPrivate {
		if session.BuyerID != req.UserID || forSale.RecipientBuyerID == nil || session.BuyerID != *forSale.RecipientBuyerID ||
			!commerceShared.EvaluateForSaleViewAccess(commerceShared.ForSaleViewAccessInput{
				ViewerID: req.UserID, SellerID: forSale.SellerID,
				RecipientBuyerID: forSale.RecipientBuyerID,
				Status:           string(forSale.Status), Visibility: string(forSale.Visibility),
			}) {
			return nil, fmt.Errorf("negotiation buyer is not authorized for this private For Sale")
		}
	}

	if forSale.QuantityAvailable < quantity {
		return nil, fmt.Errorf("insufficient stock: available=%d, requested=%d", forSale.QuantityAvailable, quantity)
	}

	// Prevent self-purchase
	if forSale.SellerID == req.UserID {
		return nil, errors.New("cannot purchase own forSale")
	}

	// ============================================================
	// STEP 4: SHIPPING AUTHORITY — XOR (N3 CONVERGENCE)
	// ============================================================================
	hasShippingQuote := req.ShippingQuoteID != nil && *req.ShippingQuoteID != uuid.Nil
	hasShippingSetup := req.ShippingSetupID != nil && *req.ShippingSetupID != uuid.Nil
	if hasShippingQuote && hasShippingSetup {
		return nil, fmt.Errorf("invalid shipping source: both shipping_quote_id and shipping_option_id cannot be provided")
	}
	if !hasShippingQuote && !hasShippingSetup {
		return nil, fmt.Errorf("invalid shipping source: either shipping_quote_id or shipping_option_id must be provided")
	}
	// A manual shipping quote is conversation-scoped: the token MUST carry the
	// originating chat so order creation can enforce that the quote is used only
	// in the conversation that produced it.
	if hasShippingQuote && req.ChatID == nil {
		return nil, fmt.Errorf("chat_id is required when using shipping_quote_id")
	}

	var shippingTotal money.Money
	var shippingSetupID uuid.UUID
	var shippingSetupName string
	var shippingTransportType string
	var quoteSummary *ShippingQuoteSummary

	if hasShippingQuote {
		quote, err := s.shippingQuoteRepo.GetByID(ctx, tx, *req.ShippingQuoteID)
		if err != nil {
			return nil, fmt.Errorf("shipping quote not found: %w", err)
		}
		if quote.ProductID != forSale.ProductID {
			return nil, fmt.Errorf("shipping quote product mismatch: quote_product=%s, product=%s", quote.ProductID, forSale.ProductID)
		}
		if quote.SourceType == nil || quote.SourceID == nil || *quote.SourceType != "for_sale" || *quote.SourceID != forSale.ID {
			qst := "<nil>"
			qsid := "<nil>"
			if quote.SourceType != nil {
				qst = *quote.SourceType
			}
			if quote.SourceID != nil {
				qsid = quote.SourceID.String()
			}
			return nil, fmt.Errorf("shipping quote source mismatch: quote=%s:%s, for_sale=%s", qst, qsid, forSale.ID)
		}
		if quote.BuyerID != req.UserID {
			return nil, fmt.Errorf("shipping quote buyer mismatch: quote_buyer=%s, requester=%s", quote.BuyerID, req.UserID)
		}
		if quote.SellerID != forSale.SellerID {
			return nil, fmt.Errorf("shipping quote seller mismatch: quote_seller=%s, for_sale_seller=%s", quote.SellerID, forSale.SellerID)
		}
		shippingTotal = quote.Cost
		shippingSetupID = uuid.Nil
		shippingSetupName = quote.CourierName
		shippingTransportType = string(quote.TransportType)
		quoteSummary = buildShippingQuoteSummary(quote)
	} else {
		shippingSetup, err := s.shippingRepo.GetByID(ctx, tx, *req.ShippingSetupID)
		if err != nil {
			return nil, fmt.Errorf("shipping option not found: %w", err)
		}
		provinceCode, cityCode, _, err := s.getAddressLocation(ctx, tx, req.AddressID)
		if err != nil {
			return nil, fmt.Errorf("failed to get buyer location: %w", err)
		}
		st, err := s.getShippingCostAndETA(ctx, tx, *req.ShippingSetupID, provinceCode, cityCode)
		if err != nil {
			return nil, fmt.Errorf("failed to get shipping cost for province %s city %s: %w", provinceCode, cityCode, err)
		}
		shippingTotal = st
		shippingSetupID = shippingSetup.ID
		shippingSetupName = shippingSetup.Name
		shippingTransportType = string(shippingSetup.TransportType)
	}

	// ============================================================
	// STEP 4: CALCULATE PRICING (using negotiated price)
	// ============================================================
	// CRITICAL: Use accepted price from negotiation session (NOT forSale price)
	// Price is validated above to be non-nil. The agreed price is PER UNIT.
	unitPrice := money.New(*session.AcceptedPrice)
	subtotal := money.New(int64(quantity) * unitPrice.Int64())

	// Get commission rate
	commissionPercent := s.configService.GetForSaleCommission(ctx, tx)

	// Initialize discount values
	var discountCode *string
	var discountType *discountentity.DiscountType
	var discountValue *decimal.Decimal
	var discountAmount money.Money = money.Zero()

	// Apply discount if provided and valid for the for_sale context.
	// DISCOUNT TRUTH: Negotiation uses the final negotiated price as P.
	// Discount is calculated from the negotiated price, not the original forSale price.
	var discountID *uuid.UUID
	if req.DiscountCode != nil && *req.DiscountCode != "" {
		result, err := s.discountService.ApplyDiscountAtCheckout(
			ctx,
			tx,
			req.UserID,
			*req.DiscountCode,
			subtotal.Int64(),
			discountentity.DiscountContextForSale,
			&forSale.SellerID,
		)
		if err != nil {
			return nil, fmt.Errorf("discount validation failed: %w", err)
		}
		discountID = &result.DiscountID
		discountCode = &result.Code
		dt := result.Type
		discountType = &dt
		discountValue = &result.Value
		discountAmount = money.New(result.DiscountAmount.IntPart())
	}

	// ============================================================================
	// CANONICAL POST-DISCOUNT MONEY FLOW
	// ============================================================================
	postDiscount, err := calculatePostDiscountMoneyFlow(subtotal, discountAmount, shippingTotal, commissionPercent)
	if err != nil {
		return nil, err
	}

	// Fetch address snapshot
	addressSnapshot, err := s.getAddressSnapshot(ctx, tx, req.AddressID)
	if err != nil {
		return nil, fmt.Errorf("failed to get address snapshot: %w", err)
	}

	// ============================================================
	// STEP 5: CREATE PRICING TOKEN WITH NEGOTIATION CONTEXT
	// ============================================================
	shippingMode := "standard"
	if hasShippingQuote {
		shippingMode = "quote"
	}
	token := pricingtokenentity.NewPricingTokenFromNegotiation(
		req.UserID,
		forSale.ProductID,
		session.ID,
		// CANONICAL IDENTITY: the purchased object is the ForSale sale surface,
		// so the token is bound to for_sale/for_sale_id — the negotiation_id is
		// carried as the price-agreement context, never as the source identity.
		forSale.ID,
		quantity,  // Units chosen by the buyer (price is PER UNIT)
		unitPrice, // Negotiated accepted price, NOT forSale price
		shippingTotal,
		commissionPercent.IntPart(),
		postDiscount.CommissionAmount,
		postDiscount.EscrowAmount,
		money.Zero(),
		shippingSetupID,
		shippingSetupName,
		shippingTransportType,
		req.AddressID,
		addressSnapshot,
		discountID, // Discount may be applied for negotiation checkout
		discountCode,
		discountType,
		discountValue,
		discountAmount,
		postDiscount.DiscountedProductAmount, // Canonical discounted product value (PD)
		req.ShippingQuoteID,                  // N3: quote authority (nil for option)
	)
	// Canonical conversation binding (quote checkouts): carried so order creation
	// can enforce the quote is used only in the conversation that produced it.
	token.ChatID = req.ChatID

	if err := s.tokenRepo.CreateTx(ctx, tx, token); err != nil {
		return nil, fmt.Errorf("failed to create pricing token: %w", err)
	}

	// Prepare response
	var discountTypeStr *string
	if discountType != nil {
		dt := string(*discountType)
		discountTypeStr = &dt
	}

	return &GenerateForNegotiationResponse{
		Token:         token.Token,
		ExpiresAt:     token.ExpiresAt.Format("2006-01-02T15:04:05Z07:00"),
		ShippingQuote: quoteSummary,
		PricingSnapshot: PricingSnapshot{
			UnitPrice:               unitPrice,
			Quantity:                quantity,
			Subtotal:                subtotal,
			ShippingTotal:           shippingTotal,
			CommissionPercent:       commissionPercent.IntPart(),
			CommissionAmount:        postDiscount.CommissionAmount,
			DiscountAmount:          discountAmount,
			DiscountedProductAmount: postDiscount.DiscountedProductAmount,
			ServiceFeeAmount:        money.Zero(),
			TotalPayableAmount:      postDiscount.TotalPayableAmount,
			DiscountCode:            discountCode,
			DiscountType:            discountTypeStr,
			DiscountValue:           discountValue,
			EscrowAmount:            postDiscount.EscrowAmount,
			ShippingMode:            shippingMode,
		},
	}, nil
}

// ============================================================================
// AUCTION: GENERATE TOKEN FROM AUCTION
// ============================================================================

// GenerateForAuctionRequest contains parameters for generating a pricing token from an auction.
type GenerateForAuctionRequest struct {
	UserID          uuid.UUID
	AuctionID       uuid.UUID
	AddressID       uuid.UUID
	ShippingSetupID uuid.UUID  // Normal shipping option; uuid.Nil when using a manual shipping quote
	ShippingQuoteID *uuid.UUID // Optional: manual shipping quote (mutually exclusive with ShippingSetupID)
	ChatID          *uuid.UUID // Required when ShippingQuoteID is set: the conversation that produced the quote
	DiscountCode    *string
}

// GenerateForAuctionResponse contains the generated pricing token and its snapshot.
type GenerateForAuctionResponse struct {
	Token                 uuid.UUID
	ExpiresAt             string
	PricingSnapshot       PricingSnapshot
	AuctionSettlementType string // "buy_now" or "bid_win"
	ShippingQuote         *ShippingQuoteSummary
}

// GenerateForAuction generates a pricing token from an auction.
//
// AUCTION CHECKOUT SAFETY:
// - Validates auction exists and is in valid state for checkout
// - Uses auction price (buy-now price or winning bid, NOT forSale price)
// - Token consumption creates order with auction source
//
// AUCTION PRICING GUARD:
// - Buy-now: Treated as fixed-price checkout, promo discounts ALLOWED
// - Bid-win: Competitive final price, promo discounts ALLOWED (owner canonical 2026-06-16)
func (s *PricingTokenService) GenerateForAuction(
	ctx context.Context,
	tx db.Tx,
	req *GenerateForAuctionRequest,
) (*GenerateForAuctionResponse, error) {
	// ============================================================
	// STEP 1: VALIDATE AUCTION EXISTS AND GET CONTEXT
	// ============================================================
	auction, err := s.auctionRepo.GetByID(ctx, tx, req.AuctionID)
	if err != nil {
		return nil, fmt.Errorf("auction not found: %w", err)
	}

	// ============================================================
	// STEP 2: DETERMINE SETTLEMENT TYPE
	// ============================================================
	// Auction checkout can happen via two paths:
	// - Buy-now: User clicks buy-now while auction is active
	// - Bid-win: Auction ended with this user as winner; the winner completes
	//   the shared Checkout inside the settlement window (end_at + 24h)
	//
	// For buy-now: auction must be active, have buy_now_price set
	// For bid-win: auction must be ended/waiting_settlement, caller must be the winner
	var settlementType orderentity.AuctionSettlementType
	var unitPrice int64

	if auction.Status == auctionentity.StatusActive && auction.BuyNowPrice != nil {
		// BUY-NOW FLOW
		settlementType = orderentity.AuctionSettlementBuyNow
		unitPrice = *auction.BuyNowPrice

		// Validate caller is not the seller
		if req.UserID == auction.SellerID {
			return nil, fmt.Errorf("cannot buy own auction")
		}

	} else if (auction.Status == auctionentity.StatusEnded || auction.Status == auctionentity.StatusWaitingSettlement) && auction.HasWinner() {
		// WINNER CLAIM FLOW (bid-win checkout via the shared Checkout surface)
		settlementType = orderentity.AuctionSettlementBidWin

		// Validate caller is the winner
		if auction.WinnerID() == nil || *auction.WinnerID() != req.UserID {
			return nil, fmt.Errorf("caller is not the auction winner")
		}

		// Auction settlement window (end_at + 24h): preview fails early and
		// honestly once it has passed. Authoritative enforcement remains at
		// POST /orders (re-checked under the auction row lock).
		if auction.SettlementDeadlinePassed(time.Now()) {
			return nil, fmt.Errorf("auction settlement deadline has passed")
		}

		// Get winning bid amount
		winningBid := auction.WinningBid()
		if winningBid == nil {
			return nil, fmt.Errorf("auction has no winning bid amount")
		}
		unitPrice = *winningBid

	} else {
		// Invalid state for checkout
		if auction.Status == auctionentity.StatusActive {
			return nil, fmt.Errorf("auction does not have buy-now option available")
		}
		return nil, fmt.Errorf("auction is not eligible for checkout: status=%s", auction.Status)
	}

	// ============================================================
	// STEP 3: CHECK FOR DUPLICATE SETTLEMENT
	// ============================================================
	// Guard: If auction.order_id is already set, prevent double settlement
	if auction.OrderID != nil {
		return nil, fmt.Errorf("auction already settled: order_id=%s", *auction.OrderID)
	}

	// ============================================================
	// STEP 4: VALIDATE AUCTION ELIGIBILITY
	// ============================================================
	// Auction products do not have a corresponding ForSale record.
	// For bid-win checkout, validate directly against the auction entity:
	// - Prevent self-purchase (buyer == seller)
	// Quantity and active status are guaranteed by the auction lifecycle (step 2).

	// Prevent self-purchase
	if auction.SellerID == req.UserID {
		return nil, errors.New("cannot purchase own forSale")
	}

	// ============================================================
	// STEP 5: RESOLVE SHIPPING SOURCE (exactly one: option or manual quote)
	// ============================================================
	// A manual shipping quote is a Commerce promise made by the seller in the
	// buyer/seller conversation; it replaces the normal shipping option. It is
	// conversation-scoped, so chat_id is required.
	hasShippingQuote := req.ShippingQuoteID != nil && *req.ShippingQuoteID != uuid.Nil
	hasShippingSetup := req.ShippingSetupID != uuid.Nil
	if hasShippingQuote == hasShippingSetup {
		return nil, fmt.Errorf("invalid shipping source: exactly one of shipping_option_id or shipping_quote_id must be provided")
	}

	var shippingTotal money.Money
	var shippingSetupID uuid.UUID
	var shippingSetupName string
	var shippingTransportType string
	var quoteSummary *ShippingQuoteSummary

	if hasShippingQuote {
		if req.ChatID == nil {
			return nil, fmt.Errorf("chat_id is required when using shipping_quote_id")
		}
		quote, err := s.shippingQuoteRepo.GetByID(ctx, tx, *req.ShippingQuoteID)
		if err != nil {
			return nil, fmt.Errorf("shipping quote not found: %w", err)
		}
		if quote == nil {
			return nil, fmt.Errorf("shipping quote not found: %s", *req.ShippingQuoteID)
		}
		if quote.ProductID != auction.ProductID {
			return nil, fmt.Errorf("shipping quote product mismatch: quote_product=%s, auction_product=%s", quote.ProductID, auction.ProductID)
		}
		if quote.SourceType == nil || quote.SourceID == nil || *quote.SourceType != "auction" || *quote.SourceID != auction.ID {
			return nil, fmt.Errorf("shipping quote auction mismatch: quote_source=%v:%v, auction=%s", quote.SourceType, quote.SourceID, auction.ID)
		}
		if quote.SellerID != auction.SellerID {
			return nil, fmt.Errorf("shipping quote seller mismatch: quote_seller=%s, auction_seller=%s", quote.SellerID, auction.SellerID)
		}
		if quote.BuyerID != req.UserID {
			return nil, fmt.Errorf("shipping quote buyer mismatch: quote_buyer=%s, requester=%s", quote.BuyerID, req.UserID)
		}
		shippingTotal = quote.Cost
		shippingSetupID = uuid.Nil
		shippingSetupName = quote.CourierName
		shippingTransportType = string(quote.TransportType)
		quoteSummary = buildShippingQuoteSummary(quote)
	} else {
		shippingSetup, err := s.shippingRepo.GetByID(ctx, tx, req.ShippingSetupID)
		if err != nil {
			return nil, fmt.Errorf("shipping option not found: %w", err)
		}

		// Get buyer province/city for shipping coverage and override lookup.
		provinceCode, cityCode, _, err := s.getAddressLocation(ctx, tx, req.AddressID)
		if err != nil {
			return nil, fmt.Errorf("failed to get buyer location: %w", err)
		}

		// Resolve the effective rate for this destination (city override wins).
		total, err := s.getShippingCostAndETA(ctx, tx, req.ShippingSetupID, provinceCode, cityCode)
		if err != nil {
			return nil, fmt.Errorf("failed to get shipping cost for province %s city %s: %w", provinceCode, cityCode, err)
		}
		shippingTotal = total
		shippingSetupID = shippingSetup.ID
		shippingSetupName = shippingSetup.Name
		shippingTransportType = string(shippingSetup.TransportType)
	}

	// ============================================================
	// STEP 6: CALCULATE PRICING
	// ============================================================
	subtotal := money.New(unitPrice) // Auction is always for 1 item

	// Initialize discount values
	var discountID *uuid.UUID
	var discountCode *string
	var discountType *discountentity.DiscountType
	var discountValue *decimal.Decimal
	var discountAmount money.Money = money.Zero()

	// Apply discount if provided and valid for the auction context.
	// DISCOUNT TRUTH: Validate and calculate discount using canonical discount domain
	if req.DiscountCode != nil && *req.DiscountCode != "" {
		result, err := s.discountService.ApplyDiscountAtCheckout(
			ctx,
			tx,
			req.UserID,
			*req.DiscountCode,
			subtotal.Int64(),
			discountentity.DiscountContextAuction,
			&auction.SellerID,
		)
		if err != nil {
			// Return validation error to user - honest failure instead of silent ignore
			return nil, fmt.Errorf("discount validation failed: %w", err)
		}

		// Store validated discount details in pricing token
		// CRITICAL: Store DiscountID for atomic usage recording during token consumption
		discountID = &result.DiscountID
		discountCode = &result.Code
		dt := result.Type
		discountType = &dt
		discountValue = &result.Value
		discountAmount = money.New(result.DiscountAmount.IntPart())
	}

	// ============================================================================
	// CANONICAL POST-DISCOUNT MONEY FLOW
	// ============================================================================
	commissionPercent := s.configService.GetAuctionCommission(ctx, tx)
	postDiscount, err := calculatePostDiscountMoneyFlow(subtotal, discountAmount, shippingTotal, commissionPercent)
	if err != nil {
		return nil, err
	}

	// Fetch address snapshot
	addressSnapshot, err := s.getAddressSnapshot(ctx, tx, req.AddressID)
	if err != nil {
		return nil, fmt.Errorf("failed to get address snapshot: %w", err)
	}

	// ============================================================
	// STEP 7: CREATE PRICING TOKEN WITH AUCTION CONTEXT
	// ============================================================
	token := pricingtokenentity.NewPricingTokenFromAuction(
		req.UserID,
		auction.ProductID,
		auction.ID,
		1,                    // Auction is always for 1 item
		money.New(unitPrice), // Auction price (buy-now or winning bid)
		shippingTotal,
		commissionPercent.IntPart(),
		postDiscount.CommissionAmount,
		postDiscount.EscrowAmount,
		money.Zero(),
		shippingSetupID,
		shippingSetupName,
		shippingTransportType,
		req.AddressID,
		addressSnapshot,
		discountID, // Added for atomic discount usage recording
		discountCode,
		discountType,
		discountValue,
		discountAmount,
		postDiscount.DiscountedProductAmount, // Canonical discounted product value (PD)
	)
	// Manual shipping quote (auction): carry the quote + originating
	// conversation so the order path consumes it through the ONE authority.
	token.ShippingQuoteID = req.ShippingQuoteID
	token.ChatID = req.ChatID

	if err := s.tokenRepo.CreateTx(ctx, tx, token); err != nil {
		return nil, fmt.Errorf("failed to create pricing token: %w", err)
	}

	// Prepare response
	var discountTypeStr *string
	if discountType != nil {
		dt := string(*discountType)
		discountTypeStr = &dt
	}

	// Map settlement type to string
	var settlementTypeStr string
	switch settlementType {
	case orderentity.AuctionSettlementBuyNow:
		settlementTypeStr = "buy_now"
	case orderentity.AuctionSettlementBidWin:
		settlementTypeStr = "bid_win"
	}

	shippingMode := "standard"
	if hasShippingQuote {
		shippingMode = "quote"
	}

	return &GenerateForAuctionResponse{
		Token:         token.Token,
		ExpiresAt:     token.ExpiresAt.Format("2006-01-02T15:04:05Z07:00"),
		ShippingQuote: quoteSummary,
		PricingSnapshot: PricingSnapshot{
			UnitPrice:               money.New(unitPrice),
			Quantity:                1,
			Subtotal:                subtotal,
			ShippingTotal:           shippingTotal,
			CommissionPercent:       commissionPercent.IntPart(),
			CommissionAmount:        postDiscount.CommissionAmount,
			DiscountAmount:          discountAmount,
			DiscountedProductAmount: postDiscount.DiscountedProductAmount,
			ServiceFeeAmount:        money.Zero(),
			TotalPayableAmount:      postDiscount.TotalPayableAmount,
			DiscountCode:            discountCode,
			DiscountType:            discountTypeStr,
			DiscountValue:           discountValue,
			EscrowAmount:            postDiscount.EscrowAmount,
			ShippingMode:            shippingMode,
		},
		AuctionSettlementType: settlementTypeStr,
	}, nil
}
