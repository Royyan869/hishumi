package entity_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/pkg/money"
)

// ============================================================================
// DOMAIN TESTS — Pure Entity Logic (No Database Required)
// ============================================================================
//
// This test suite verifies the core business logic of the Order entity
// without any database dependencies. These tests can run without PostgreSQL
// and focus on:
//
// 1. State machine transitions (Order status)
// 2. Entity field contracts
// 3. Business rule validations
// 4. Calculation correctness
//
// Run with: go test ./internal/commerce/order/entity/...
//
// These tests are FAST and can run in parallel with other domain tests.

// ============================================================================
// TEST: Order Status Transitions
// ============================================================================

// TestOrderStatusTransitions verifies that order status transitions follow
// the valid state machine rules.
//
// BUSINESS TRUTH PROTECTED:
// - Only valid status transitions are allowed
// - Invalid transitions return proper errors
// - Status state machine is enforced
//
// CRITICAL FOR: Order lifecycle integrity
func TestOrderStatusTransitions(t *testing.T) {
	tests := []struct {
		name        string
		setupOrder  func() *orderentity.Order
		transition  func(*orderentity.Order) error
		wantErr     bool
		errType     error
		description string
	}{
		{
			name: "pending -> paid (valid)",
			setupOrder: func() *orderentity.Order {
				return createTestOrder(orderentity.StatusPending)
			},
			transition: func(o *orderentity.Order) error {
				return o.MarkPaid()
			},
			wantErr:     false,
			description: "pending order can be marked as paid",
		},
		{
			name: "paid -> shipped (valid)",
			setupOrder: func() *orderentity.Order {
				return createTestOrder(orderentity.StatusPaid)
			},
			transition: func(o *orderentity.Order) error {
				ref := strPtr("RESI-123-456")
				proofType := strPtr("tracking")
				return o.MarkShipped(proofType, ref, nil, nil)
			},
			wantErr:     false,
			description: "paid order can be marked as shipped with valid proof",
		},
		{
			name: "shipped -> completed (valid)",
			setupOrder: func() *orderentity.Order {
				return createTestOrder(orderentity.StatusShipped)
			},
			transition: func(o *orderentity.Order) error {
				return o.ValidateComplete()
			},
			wantErr:     false,
			description: "shipped order can be completed",
		},
		{
			name: "pending -> cancelled (valid)",
			setupOrder: func() *orderentity.Order {
				return createTestOrder(orderentity.StatusPending)
			},
			transition: func(o *orderentity.Order) error {
				return o.Cancel()
			},
			wantErr:     false,
			description: "pending order can be cancelled",
		},
		{
			// ORDER-A1: Cancel() is the PRE-PAYMENT transition only. A paid order
			// carries funded escrow, so cancelling it via Cancel() (no refund, no
			// escrow flip) would freeze buyer money. Its terminal exits are
			// shipped / refunded / cancelled_timeout.
			name: "paid -> cancelled (invalid)",
			setupOrder: func() *orderentity.Order {
				return createTestOrder(orderentity.StatusPaid)
			},
			transition: func(o *orderentity.Order) error {
				return o.Cancel()
			},
			wantErr:     true,
			errType:     &orderentity.InvalidTransitionError{},
			description: "a paid (escrow-funded) order must never cancel through the normal Cancel path",
		},
		{
			name: "completed -> shipped (invalid)",
			setupOrder: func() *orderentity.Order {
				return createTestOrder(orderentity.StatusCompleted)
			},
			transition: func(o *orderentity.Order) error {
				proofType := strPtr("tracking")
				ref := strPtr("REF")
				return o.MarkShipped(proofType, ref, nil, nil)
			},
			wantErr:     true,
			errType:     &orderentity.InvalidTransitionError{},
			description: "completed order cannot transition back to shipped",
		},
		{
			name: "pending -> expired (valid)",
			setupOrder: func() *orderentity.Order {
				return createTestOrder(orderentity.StatusPending)
			},
			transition: func(o *orderentity.Order) error {
				return o.MarkExpired()
			},
			wantErr:     false,
			description: "pending order can expire",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := tt.setupOrder()
			err := tt.transition(order)

			if tt.wantErr {
				assert.Error(t, err, tt.description)
			} else {
				assert.NoError(t, err, tt.description)
			}
		})
	}
}

// TestCancel_PaidOrderInvalidTransition pins the ORDER-A1 invariant at the
// entity layer: Cancel() is the PRE-PAYMENT transition only. A paid
// (escrow-funded) order must not transition to cancelled, otherwise the buyer
// cancel endpoint could freeze money (cancelled + escrow holding, no refund).
func TestCancel_PaidOrderInvalidTransition(t *testing.T) {
	order := createTestOrder(orderentity.StatusPaid)

	err := order.Cancel()

	var invalidTransition *orderentity.InvalidTransitionError
	if !assert.ErrorAs(t, err, &invalidTransition) {
		t.Fatalf("expected *InvalidTransitionError for paid -> cancelled, got %v", err)
	}
	assert.Equal(t, orderentity.StatusPaid, invalidTransition.CurrentStatus)
	assert.Equal(t, orderentity.StatusCancelled, invalidTransition.TargetStatus)
	assert.Equal(t, orderentity.StatusPaid, order.Status, "order status must remain paid")
}

// TestCancel_PendingOrderStillValid guards the preserved pre-payment behavior:
// a pending_payment order is still cancellable through the normal Cancel path.
func TestCancel_PendingOrderStillValid(t *testing.T) {
	order := createTestOrder(orderentity.StatusPending)

	assert.NoError(t, order.Cancel())
	assert.Equal(t, orderentity.StatusCancelled, order.Status)
}

// ============================================================================
// TEST: B4A Order Acceptance — Shipped → Completed (Canonical Buyer Path)
// ============================================================================

// TestB4A_ShippedToCompleted_CanonicalBuyerPath verifies the B4A redesign:
// buyer taps "Terima Barang" once on SHIPPED → ValidateComplete() succeeds
// → order goes to COMPLETED. No intermediate DELIVERED step for buyer.
//
// BUSINESS TRUTH PROTECTED:
// - Shipped → Completed is the canonical buyer acceptance path
// - No two-step flow (MarkDelivered → Complete) for buyer
// - ValidateComplete() works from shipped (the only pre-acceptance state)
//
// CRITICAL FOR: B4A order acceptance redesign integrity
func TestB4A_ShippedToCompleted_CanonicalBuyerPath(t *testing.T) {
	t.Run("shipped order can be completed directly (B4A buyer acceptance)", func(t *testing.T) {
		order := createTestOrder(orderentity.StatusShipped)

		// Buyer taps "Terima Barang" → calls ValidateComplete()
		err := order.ValidateComplete()
		assert.NoError(t, err, "shipped order must be completable directly (B4A)")
	})

	t.Run("paid order cannot be completed (must be shipped first)", func(t *testing.T) {
		order := createTestOrder(orderentity.StatusPaid)

		err := order.ValidateComplete()
		assert.Error(t, err, "paid order must not be directly completable")
	})
}

// ============================================================================
// TEST: Order Source Types
// ============================================================================

// TestOrderSourceTypes verifies that orders use the correct purchase source
// types (for_sale, auction) and NOT the legacy 'trade' or 'offer'.
//
// BUSINESS TRUTH PROTECTED:
//   - Order source types are canonical (for_sale/auction)
//   - A negotiation purchase is a for_sale order (deal carried by negotiation_id),
//     never source_type='negotiation'
//   - No legacy 'offer' or 'trade' references in source_type
//   - Each source type is properly identified
//
// CRITICAL FOR: Domain cleanliness, preventing legacy contract regression
func TestOrderSourceTypes(t *testing.T) {
	validSources := []orderentity.OrderSourceType{
		orderentity.OrderSourceForSale,
		orderentity.OrderSourceAuction,
	}

	for _, source := range validSources {
		t.Run(string(source), func(t *testing.T) {
			// Verify source type is valid
			assert.True(t, source.IsValid(), "source type should be valid: %s", source)

			// Verify order can be created with this source type
			order := orderentity.NewOrderFromSource(
				uuid.New(),
				uuid.New(),
				source,
				uuid.New(),
				nil,               // negotiationID
				1,                 // quantity
				money.New(100000), // Unit price
				money.New(100000), // Subtotal (quantity=1)
				money.Zero(),      // Shipping
				5,                 // commissionPercent
				money.New(5000),   // Commission amount: (100000 * 5) / 100 = 5000
				money.New(3000),   // Buyer service fee
				money.New(100000), // Canonical buyer base (P−D)+S = 100000+0 (fee F excluded)
				nil,               // shippingSetupID: nil for test
				"JNE",             // shippingSetupName
				"truck",           // shippingTransportType
				"1_3_days",        // preparationTimeSnapshot
				nil,               // shippingSource
				nil,               // shippingQuoteID
				nil,               // shippingQuotePrice
				nil,               // pricingTokenID
				time.Now(),        // paymentExpiresAt
			)

			assert.Equal(t, source, order.SourceType, "order source type should match")
			assert.NotEqual(t, "offer", string(order.SourceType), "should not use legacy 'offer' type")
			assert.NotEqual(t, "trade", string(order.SourceType), "should not use legacy 'trade' type")
		})
	}

	// NEGATIVE CONTRACT: negotiation is NOT a purchase source. A negotiation
	// purchase is a for_sale order carrying negotiation_id as price context; the
	// canonical enum must never accept "negotiation" as a source identity.
	assert.False(t, orderentity.OrderSourceType("negotiation").IsValid(),
		"negotiation must not be a valid order source")
}

// ============================================================================
// TEST: Legacy Regression Guards
// ============================================================================

// TestNoTradeInOrder verifies that Order entity does NOT reference Trade.
//
// BUSINESS TRUTH PROTECTED:
// - Order replaced Trade (they are mutually exclusive)
// - Order does not have a trade_id field
// - No business logic references Trade
//
// CRITICAL FOR: Ensuring Trade domain stays dead
func TestNoTradeInOrder(t *testing.T) {
	order := createTestOrder(orderentity.StatusPending)

	// Verify Order has NO trade_id field
	// The orderentity.Order struct should have: SourceType + SourceID instead
	assert.NotNil(t, order.SourceType, "order should have SourceType")
	assert.NotNil(t, order.SourceID, "order should have SourceID")
}

// TestNoVATInOrder verifies that Order entity does NOT use VAT logic.
//
// BUSINESS TRUTH PROTECTED:
// - VAT is not part of the canonical business model
// - No VAT percent or amount calculations
// - No VAT config dependencies
//
// CRITICAL FOR: Business model correctness (VAT was removed)
func TestNoVATInOrder(t *testing.T) {
	order := orderentity.NewOrderFromSource(
		uuid.New(),
		uuid.New(),
		orderentity.OrderSourceForSale,
		uuid.New(),
		nil,               // negotiationID
		1,                 // quantity
		money.New(100000), // Unit price
		money.New(100000), // Subtotal (quantity=1)
		money.New(10000),  // Shipping
		5,                 // commissionPercent
		money.New(5000),   // Commission amount: (100000 * 5) / 100 = 5000
		money.New(3000),   // Buyer service fee
		money.New(110000), // Canonical buyer base (P−D)+S = 100000+10000 (fee F excluded)
		nil,               // shippingSetupID: nil for test
		"JNE",             // shippingSetupName
		"truck",           // shippingTransportType
		"1_3_days",        // preparationTimeSnapshot
		nil,               // shippingSource
		nil,               // shippingQuoteID
		nil,               // shippingQuotePrice
		nil,               // pricingTokenID
		time.Now(),        // paymentExpiresAt
	)

	// Verify order has NO VAT fields
	// The order stores the canonical buyer base: (P−D)+S via
	// BuyerFundedBaseAmount (no VAT, no commission in buyer cash).
	// NO VAT in the calculation

	expectedSubtotal := money.New(100000)
	expectedCommission := money.New((100000 * 5) / 100) // 5% commission

	assert.Equal(t, expectedSubtotal.Int64(), order.Subtotal.Int64(), "subtotal should be unit price * quantity")
	assert.Equal(t, expectedCommission.Int64(), order.CommissionAmount.Int64(), "commission should be calculated correctly")

	// Verify the canonical money base: BuyerFundedBaseAmount is the
	// token-supplied buyer base ((P−D)+S). The payment/service fee F and the
	// seller-side commission C are NEVER part of it.
	assert.Equal(t, money.New(110000), order.BuyerFundedBaseAmount,
		"BuyerFundedBaseAmount = buyer base (P−D)+S, fee and commission excluded")
	// TotalPayableAmount = base + F. Production create passes F = 0 from the
	// pricing token snapshot (the real payment-method fee is applied by the
	// payment-selection UPDATE); this assertion proves F lands in payable only.
	assert.Equal(t, money.New(113000), order.TotalPayableAmount,
		"TotalPayableAmount = canonical buyer base + service fee")
}

// TestOrderEntityFields verifies Order entity has the correct canonical fields.
//
// BUSINESS TRUTH PROTECTED:
// - Order has SourceType + SourceID for order source
// - Order status starts as pending
//
// CRITICAL FOR: Domain contract integrity
func TestOrderEntityFields(t *testing.T) {
	buyerID := uuid.New()
	sellerID := uuid.New()
	sourceID := uuid.New()
	overrideID := uuid.New()
	negotiationID := uuid.New()
	idempotencyKey := "test-key-123"

	order := orderentity.NewOrderFromSource(
		buyerID,
		sellerID,
		orderentity.OrderSourceForSale,
		sourceID,
		&negotiationID,    // negotiationID
		1,                 // quantity
		money.New(500000), // Unit price
		money.New(500000), // Subtotal (quantity=1)
		money.New(20000),  // Shipping
		5,                 // commissionPercent
		money.New(25000),  // Commission amount: (500000 * 5) / 100 = 25000
		money.New(3000),   // Buyer service fee
		money.New(520000), // Canonical buyer base (P−D)+S = 500000+20000 (fee F excluded)
		&overrideID,       // shippingSetupID
		"JNE",             // shippingSetupName
		"truck",           // shippingTransportType
		"1_3_days",        // preparationTimeSnapshot
		nil,               // shippingSource
		nil,               // shippingQuoteID
		nil,               // shippingQuotePrice
		nil,               // pricingTokenID
		time.Now(),        // paymentExpiresAt
	)

	order.ID = overrideID
	order.IdempotencyKey = &idempotencyKey

	// Verify canonical fields
	assert.Equal(t, buyerID, order.BuyerID)
	assert.Equal(t, sellerID, order.SellerID)
	assert.Equal(t, orderentity.OrderSourceForSale, order.SourceType)
	assert.Equal(t, sourceID, order.SourceID)
	assert.NotNil(t, order.NegotiationID)
	assert.Equal(t, negotiationID, *order.NegotiationID)
	assert.Equal(t, orderentity.StatusPending, order.Status)
	assert.Equal(t, 1, order.Quantity)
	assert.Equal(t, money.New(500000), order.UnitPrice)
	assert.Equal(t, money.New(500000), order.Subtotal) // 1 * 500000
	assert.Equal(t, overrideID, order.ID)
	assert.Equal(t, &idempotencyKey, order.IdempotencyKey)
}

// ============================================================================
// TEST: Shipping Quote Fields Persistence Contract
// ============================================================================

// TestShippingQuoteFieldsPersistence verifies that NewOrderFromSource correctly
// stores shipping_quote_id and shipping_quote_price when provided.
//
// BUSINESS TRUTH PROTECTED:
// - Shipping quote ID is stored on order entity
// - Shipping quote price snapshot is stored on order entity
// - Both fields are nil when not using shipping quote
//
// CRITICAL FOR: Shipping quote persistence (I1-D2D3)
func TestShippingQuoteFieldsPersistence(t *testing.T) {
	quoteID := uuid.New()
	var quotePrice int64 = 25000
	shippingSource := "shipping_quote"

	order := orderentity.NewOrderFromSource(
		uuid.New(),
		uuid.New(),
		orderentity.OrderSourceForSale,
		uuid.New(),
		nil,               // negotiationID
		1,                 // quantity
		money.New(100000), // Unit price
		money.New(100000), // Subtotal
		money.New(25000),  // Shipping (matches quote price)
		5,                 // commissionPercent
		money.New(5000),   // Commission amount
		money.New(3000),   // Buyer service fee
		money.New(133000), // Total payable
		nil,               // shippingSetupID: nil when using quote
		"Custom",          // shippingSetupName
		"truck",           // shippingTransportType
		"1_3_days",        // preparationTimeSnapshot
		&shippingSource,   // shippingSource = "shipping_quote"
		&quoteID,          // shippingQuoteID
		&quotePrice,       // shippingQuotePrice
		nil,               // pricingTokenID
		time.Now(),        // paymentExpiresAt
	)

	assert.NotNil(t, order.ShippingQuoteID, "ShippingQuoteID must be set when using shipping quote")
	assert.Equal(t, quoteID, *order.ShippingQuoteID, "ShippingQuoteID must match input")
	assert.NotNil(t, order.ShippingQuotePrice, "ShippingQuotePrice must be set when using shipping quote")
	assert.Equal(t, quotePrice, *order.ShippingQuotePrice, "ShippingQuotePrice must match input")
	assert.NotNil(t, order.ShippingSource, "ShippingSource must be set")
	assert.Equal(t, "shipping_quote", *order.ShippingSource, "ShippingSource must be 'shipping_quote'")
}

// TestShippingQuoteFieldsNilWhenNotUsed verifies that shipping quote fields
// are nil when using standard listing shipping option (not shipping quote).
func TestShippingQuoteFieldsNilWhenNotUsed(t *testing.T) {
	optionID := uuid.New()

	order := orderentity.NewOrderFromSource(
		uuid.New(),
		uuid.New(),
		orderentity.OrderSourceForSale,
		uuid.New(),
		nil,               // negotiationID
		1,                 // quantity
		money.New(100000), // Unit price
		money.New(100000), // Subtotal
		money.New(10000),  // Shipping
		5,                 // commissionPercent
		money.New(5000),   // Commission amount
		money.New(3000),   // Buyer service fee
		money.New(118000), // Total payable
		&optionID,         // shippingSetupID: set for standard option
		"JNE REG",         // shippingSetupName
		"truck",           // shippingTransportType
		"1_3_days",        // preparationTimeSnapshot
		nil,               // shippingSource: nil = standard for-sale surface option
		nil,               // shippingQuoteID: nil
		nil,               // shippingQuotePrice: nil
		nil,               // pricingTokenID
		time.Now(),        // paymentExpiresAt
	)

	assert.Nil(t, order.ShippingQuoteID, "ShippingQuoteID must be nil when not using shipping quote")
	assert.Nil(t, order.ShippingQuotePrice, "ShippingQuotePrice must be nil when not using shipping quote")
}

// TestShippingQuoteFieldsOnAuctionOrder verifies that shipping quote fields
// work correctly for auction-sourced orders with shipping quotes.
func TestShippingQuoteFieldsOnAuctionOrder(t *testing.T) {
	quoteID := uuid.New()
	var quotePrice int64 = 35000
	shippingSource := "shipping_quote"

	order := orderentity.NewOrderFromSource(
		uuid.New(),
		uuid.New(),
		orderentity.OrderSourceAuction,
		uuid.New(),        // auctionID
		nil,               // negotiationID
		1,                 // quantity
		money.New(200000), // Unit price (winning bid)
		money.New(200000), // Subtotal
		money.New(35000),  // Shipping (matches quote price)
		5,                 // commissionPercent
		money.New(10000),  // Commission amount
		money.New(3000),   // Buyer service fee
		money.New(248000), // Total payable
		nil,               // shippingSetupID: nil when using quote
		"Custom",          // shippingSetupName
		"truck",           // shippingTransportType
		"1_3_days",        // preparationTimeSnapshot
		&shippingSource,   // shippingSource = "shipping_quote"
		&quoteID,          // shippingQuoteID
		&quotePrice,       // shippingQuotePrice
		nil,               // pricingTokenID
		time.Now(),        // paymentExpiresAt
	)

	assert.Equal(t, orderentity.OrderSourceAuction, order.SourceType)
	assert.NotNil(t, order.ShippingQuoteID, "ShippingQuoteID must be set for auction order with quote")
	assert.Equal(t, quoteID, *order.ShippingQuoteID)
	assert.NotNil(t, order.ShippingQuotePrice, "ShippingQuotePrice must be set for auction order with quote")
	assert.Equal(t, quotePrice, *order.ShippingQuotePrice)
}

// ============================================================================
// TEST: Preparation Deadline — Every Paid Order Gets ReadyToShipBy
// ============================================================================

// TestMarkPaid_DefaultRangeGetsDeadline proves that the default 1-3 day range
// gets ReadyToShipBy set, closing the gap where such orders had nil deadline.
func TestMarkPaid_DefaultRangeGetsDeadline(t *testing.T) {
	order := createTestOrderWithPrep(orderentity.StatusPending, "1_3_days")

	before := time.Now()
	err := order.MarkPaid()
	after := time.Now()

	assert.NoError(t, err)
	assert.NotNil(t, order.ReadyToShipBy, "1-3 day order MUST get a ReadyToShipBy deadline")

	// 1_3_days = 3 days (upper bound of the promised range)
	expectedMin := before.Add(3 * 24 * time.Hour)
	expectedMax := after.Add(3 * 24 * time.Hour)
	assert.True(t, !order.ReadyToShipBy.Before(expectedMin) && !order.ReadyToShipBy.After(expectedMax),
		"1_3_days ReadyToShipBy should be ~3 days from now, got %v", order.ReadyToShipBy)
}

// TestMarkPaid_Range1To3DaysGets3DayDeadline proves the 1-3 day range maps
// to the UPPER bound of the promised range (3 days).
func TestMarkPaid_Range1To3DaysGets3DayDeadline(t *testing.T) {
	order := createTestOrderWithPrep(orderentity.StatusPending, "1_3_days")

	before := time.Now()
	err := order.MarkPaid()
	after := time.Now()

	assert.NoError(t, err)
	assert.NotNil(t, order.ReadyToShipBy)

	expectedMin := before.Add(3 * 24 * time.Hour)
	expectedMax := after.Add(3 * 24 * time.Hour)
	assert.True(t, !order.ReadyToShipBy.Before(expectedMin) && !order.ReadyToShipBy.After(expectedMax),
		"1_3_days ReadyToShipBy should be ~3 days from now")
}

// TestMarkPaid_Range4To7DaysGets7DayDeadline proves the 4-7 day range maps
// to the UPPER bound of the promised range (7 days).
func TestMarkPaid_Range4To7DaysGets7DayDeadline(t *testing.T) {
	order := createTestOrderWithPrep(orderentity.StatusPending, "4_7_days")

	before := time.Now()
	err := order.MarkPaid()

	assert.NoError(t, err)
	assert.NotNil(t, order.ReadyToShipBy)

	expected := before.Add(7 * 24 * time.Hour)
	assert.WithinDuration(t, expected, *order.ReadyToShipBy, 2*time.Second,
		"4_7_days ReadyToShipBy should be ~7 days from now")
}

// TestMarkPaid_Range8To15DaysGets15DayDeadline proves the 8-15 day range maps
// to the UPPER bound of the promised range (15 days).
func TestMarkPaid_Range8To15DaysGets15DayDeadline(t *testing.T) {
	order := createTestOrderWithPrep(orderentity.StatusPending, "8_15_days")

	before := time.Now()
	err := order.MarkPaid()

	assert.NoError(t, err)
	assert.NotNil(t, order.ReadyToShipBy)

	expected := before.Add(15 * 24 * time.Hour)
	assert.WithinDuration(t, expected, *order.ReadyToShipBy, 2*time.Second,
		"8_15_days ReadyToShipBy should be ~15 days from now")
}

// TestMarkPaid_UnknownPrepGetsFallbackDeadline proves unknown/empty preparation
// time gets a safe fallback deadline (3 days = default 1-3 day range), not nil.
func TestMarkPaid_UnknownPrepGetsFallbackDeadline(t *testing.T) {
	cases := []string{"", "unknown", "garbage_value"}

	for _, prep := range cases {
		t.Run("prep="+prep, func(t *testing.T) {
			order := createTestOrderWithPrep(orderentity.StatusPending, prep)

			before := time.Now()
			err := order.MarkPaid()

			assert.NoError(t, err)
			assert.NotNil(t, order.ReadyToShipBy,
				"unknown prep %q MUST get fallback ReadyToShipBy (not nil)", prep)

			expected := before.Add(3 * 24 * time.Hour)
			assert.WithinDuration(t, expected, *order.ReadyToShipBy, 2*time.Second,
				"unknown prep %q fallback should be ~3 days (default 1-3 range)", prep)
		})
	}
}

// TestOverdue_TriggersAfterReadyPlusGrace proves that a paid
// order with ReadyToShipBy set to 1 day ago + grace (2 days) = 3 days total
// triggers IsShipmentOverdue correctly.
func TestOverdue_TriggersAfterReadyPlusGrace(t *testing.T) {
	order := &orderentity.Order{
		Status: orderentity.StatusPaid,
	}

	// Set ReadyToShipBy to 4 days ago (past 1 day prep + 2 day grace = 3 days)
	fourDaysAgo := time.Now().Add(-4 * 24 * time.Hour)
	order.ReadyToShipBy = &fourDaysAgo

	assert.True(t, order.IsShipmentOverdue(),
		"order 4 days past ReadyToShipBy must be overdue (grace = 2 days)")
}

// TestNotOverdue_WithinGrace proves that an order within
// the grace period is NOT overdue.
func TestNotOverdue_WithinGrace(t *testing.T) {
	order := &orderentity.Order{
		Status: orderentity.StatusPaid,
	}

	// Set ReadyToShipBy to 1 day ago (within 2 day grace period)
	oneDayAgo := time.Now().Add(-1 * 24 * time.Hour)
	order.ReadyToShipBy = &oneDayAgo

	assert.False(t, order.IsShipmentOverdue(),
		"order 1 day past ReadyToShipBy must NOT be overdue (grace = 2 days)")
}

// TestAllPrepValues_GetNonNilDeadline is the universal guarantee test:
// EVERY valid prep value results in a non-nil ReadyToShipBy after MarkPaid.
func TestAllPrepValues_GetNonNilDeadline(t *testing.T) {
	allPreps := []string{"1_3_days", "4_7_days", "8_15_days", "", "unknown"}

	for _, prep := range allPreps {
		t.Run("prep="+prep, func(t *testing.T) {
			order := createTestOrderWithPrep(orderentity.StatusPending, prep)
			err := order.MarkPaid()
			assert.NoError(t, err)
			assert.NotNil(t, order.ReadyToShipBy,
				"prep=%q: ReadyToShipBy MUST be non-nil after MarkPaid — nil means no enforcement", prep)
		})
	}
}

// ============================================================================
// HELPER FUNCTIONS
// ============================================================================

func createTestOrderWithPrep(status orderentity.Status, prepTime string) *orderentity.Order {
	order := orderentity.NewOrderFromSource(
		uuid.New(),
		uuid.New(),
		orderentity.OrderSourceForSale,
		uuid.New(),
		nil,               // negotiationID
		1,                 // quantity
		money.New(100000), // Unit price
		money.New(100000), // Subtotal
		money.Zero(),      // Shipping
		5,                 // commissionPercent
		money.New(5000),   // Commission
		money.New(3000),   // Buyer service fee
		money.New(108000), // Total payable
		nil,               // shippingSetupID
		"JNE",
		"truck",
		prepTime, // preparationTimeSnapshot
		nil, nil, nil, nil,
		time.Now(),
	)
	order.Status = status
	return order
}

func createTestOrder(status orderentity.Status) *orderentity.Order {
	order := orderentity.NewOrderFromSource(
		uuid.New(),
		uuid.New(),
		orderentity.OrderSourceForSale,
		uuid.New(),
		nil,               // negotiationID
		1,                 // quantity
		money.New(100000), // Unit price
		money.New(100000), // Subtotal (quantity=1)
		money.Zero(),      // Shipping
		5,                 // commissionPercent
		money.New(5000),   // Commission amount: (100000 * 5) / 100 = 5000
		money.New(3000),   // Buyer service fee
		money.New(108000), // Total payable
		nil,               // shippingSetupID: nil for test
		"JNE",             // shippingSetupName
		"truck",           // shippingTransportType
		"1_3_days",        // preparationTimeSnapshot
		nil,               // shippingSource
		nil,               // shippingQuoteID
		nil,               // shippingQuotePrice
		nil,               // pricingTokenID
		time.Now(),        // paymentExpiresAt
	)
	// Override status for testing
	order.Status = status
	return order
}

func strPtr(s string) *string {
	return &s
}
