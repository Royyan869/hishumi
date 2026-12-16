//go:build integration

package tests

import (
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	pricingtokenApp "github.com/hishumi/backend/internal/pricing/token/application"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	pricingtokenRepo "github.com/hishumi/backend/internal/pricing/token/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

// ============================================================================
// NEGOTIATION CHECKOUT — PRICING-TOKEN IDENTITY (END-TO-END RUNTIME PROOF)
//
// Business truth:
//   - a negotiation is a PRICE AGREEMENT, not a purchase surface;
//   - the purchased object is the ForSale sale surface, so the pricing token
//     binds to source_type="for_sale", source_id=<for_sale_id>, and carries the
//     negotiation_id ONLY as the price-agreement context;
//   - POST /orders validates the token against that same source identity and
//     only then creates the order (source_type="for_sale", source_id=<fps>,
//     negotiation_id=<session>) at the negotiated price.
//
// This proves the REAL producer (GenerateForNegotiation) → the REAL consumer
// (ValidateForOrderLocked, the exact method POST /orders calls) → the REAL
// order-creation path against Postgres. The rejected negotiation-as-source
// identity stays rejected and produces no order.
// ============================================================================

func TestNegotiationCheckout_TokenIdentity_EndToEnd(t *testing.T) {
	f := newShippingRateFixture(t, "3171")
	defer f.cleanup()

	sessionID := uuid.New()
	stage5NegotiationSession(t, f.ctx, f.tdb, sessionID, f.saleID, f.sellerID, f.buyerID)

	// --- PRODUCER: the real negotiation pricing-token authority -------------
	var preview *pricingtokenApp.GenerateForNegotiationResponse
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var err error
		preview, err = f.pricingSvc.GenerateForNegotiation(
			f.ctx, tx, &pricingtokenApp.GenerateForNegotiationRequest{
				UserID:          f.buyerID,
				NegotiationID:   sessionID,
				Quantity:        1,
				AddressID:       f.buyerAddressID,
				ShippingSetupID: &f.optionID,
			},
		)
		return err
	}))
	require.NotNil(t, preview)

	var token *pricingtokenentity.PricingToken
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var err error
		token, err = pricingtokenRepo.NewPricingTokenRepository().GetByToken(f.ctx, tx, preview.Token)
		return err
	}))

	// CANONICAL IDENTITY: source = the ForSale sale surface.
	require.Equal(t, "for_sale", token.SourceType,
		"negotiation token source_type must be the sale surface")
	require.Equal(t, f.saleID, token.SourceID,
		"negotiation token source_id must be the for_sale_id")
	require.NotNil(t, token.NegotiationID)
	require.Equal(t, sessionID, *token.NegotiationID,
		"negotiation_id stays the price-agreement context")
	require.Equal(t, int64(90_000), token.UnitPrice.Int64())

	// --- CONSUMER: the exact token validation POST /orders performs ---------
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := f.pricingSvc.ValidateForOrderLocked(
			f.ctx, tx, token.Token, f.buyerID, f.productID,
			"for_sale", f.saleID, 1, f.buyerAddressID, f.optionID,
		)
		return err
	}), "the negotiation token must validate against its sale-surface identity")

	// --- NEGATIVE: the rejected negotiation-as-source identity stays rejected
	require.Error(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := f.pricingSvc.ValidateForOrderLocked(
			f.ctx, tx, token.Token, f.buyerID, f.productID,
			"negotiation", sessionID, 1, f.buyerAddressID, f.optionID,
		)
		return err
	}), "the negotiation-as-source identity must be rejected")

	var ordersBefore int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM orders WHERE source_id = $1`, f.saleID).Scan(&ordersBefore))
	require.Equal(t, 0, ordersBefore, "a rejected token identity must not create an order")

	// --- VALID: create the negotiation order --------------------------------
	var order *orderentity.Order
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var err error
		order, err = f.orderSvc.CreateFromSaleSurface(f.ctx, tx, orderApp.CreateFromSaleSurfaceInput{
			ProductID:       f.productID,
			SourceType:      orderentity.OrderSourceForSale,
			SourceID:        f.saleID,
			BuyerID:         f.buyerID,
			Quantity:        1,
			AddressID:       f.buyerAddressID,
			ShippingSetupID: f.optionID,
			NegotiationID:   &sessionID,
			PricingSnapshot: orderSnapshotFromShippingToken(t, token),
			RecipientName:   orderRecipientName(),
			RecipientPhone:  orderRecipientPhone(),
		})
		return err
	}))
	require.NotNil(t, order)

	var sourceType, sourceIDStr, negotiationID string
	var unitPrice int64
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `
		SELECT source_type, source_id::text, COALESCE(negotiation_id::text, ''), unit_price
		FROM orders WHERE id = $1`, order.ID).
		Scan(&sourceType, &sourceIDStr, &negotiationID, &unitPrice))
	require.Equal(t, "for_sale", sourceType,
		"a negotiation order must carry the ForSale source identity")
	require.Equal(t, f.saleID.String(), sourceIDStr)
	require.Equal(t, sessionID.String(), negotiationID,
		"the negotiation must be recorded as a reference on the order")
	require.Equal(t, int64(90_000), unitPrice,
		"the order must charge the negotiated price")

	// The negotiation is settled to this order (one order per deal).
	var settledOrderID string
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COALESCE(order_id::text, '') FROM negotiation_sessions WHERE id = $1`, sessionID).
		Scan(&settledOrderID))
	require.Equal(t, order.ID.String(), settledOrderID)
}

func TestPrivateNegotiationCheckout_ExactRecipientSucceeds(t *testing.T) {
	f := newShippingRateFixture(t, "3171")
	defer f.cleanup()
	sessionID := uuid.New()
	stage5NegotiationSession(t, f.ctx, f.tdb, sessionID, f.saleID, f.sellerID, f.buyerID)
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE for_sales SET visibility='private', recipient_buyer_id=$2 WHERE id=$1`, f.saleID, f.buyerID)
		return err
	}))

	var preview *pricingtokenApp.GenerateForNegotiationResponse
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var err error
		preview, err = f.pricingSvc.GenerateForNegotiation(f.ctx, tx, &pricingtokenApp.GenerateForNegotiationRequest{
			UserID: f.buyerID, NegotiationID: sessionID, Quantity: 1,
			AddressID: f.buyerAddressID, ShippingSetupID: &f.optionID,
		})
		return err
	}))
	require.NotNil(t, preview)

	var token *pricingtokenentity.PricingToken
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var err error
		token, err = pricingtokenRepo.NewPricingTokenRepository().GetByToken(f.ctx, tx, preview.Token)
		return err
	}))
	var order *orderentity.Order
	idempotencyKey := "private-exact-recipient-retry"
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var err error
		order, err = f.orderSvc.CreateFromSaleSurface(f.ctx, tx, orderApp.CreateFromSaleSurfaceInput{
			ProductID: f.productID, SourceType: orderentity.OrderSourceForSale, SourceID: f.saleID,
			BuyerID: f.buyerID, Quantity: 1, AddressID: f.buyerAddressID, ShippingSetupID: f.optionID,
			NegotiationID: &sessionID, PricingSnapshot: orderSnapshotFromShippingToken(t, token),
			IdempotencyKey: &idempotencyKey, PricingTokenID: &preview.Token,
			RecipientName: orderRecipientName(), RecipientPhone: orderRecipientPhone(),
		})
		return err
	}))
	require.NotNil(t, order)
	require.Equal(t, f.buyerID, order.BuyerID)

	// The internal service recovery path also remains subject to current Private
	// entitlement. A replay after the persisted recipient changes must not return
	// the previous order to the now-unauthorized buyer.
	newRecipientID := uuid.New()
	stage5User(t, f.ctx, f.tdb, newRecipientID)
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE for_sales SET recipient_buyer_id=$2 WHERE id=$1`, f.saleID, newRecipientID)
		return err
	}))
	retryErr := f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := f.orderSvc.CreateFromSaleSurface(f.ctx, tx, orderApp.CreateFromSaleSurfaceInput{
			ProductID: f.productID, SourceType: orderentity.OrderSourceForSale, SourceID: f.saleID,
			BuyerID: f.buyerID, Quantity: 1, AddressID: f.buyerAddressID, ShippingSetupID: f.optionID,
			NegotiationID: &sessionID, PricingSnapshot: orderSnapshotFromShippingToken(t, token),
			IdempotencyKey: &idempotencyKey, PricingTokenID: &preview.Token,
			RecipientName: orderRecipientName(), RecipientPhone: orderRecipientPhone(),
		})
		return err
	})
	require.Error(t, retryErr, "idempotent retry must revalidate the persisted recipient")
	var orderCount int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `SELECT COUNT(*) FROM orders WHERE source_id=$1`, f.saleID).Scan(&orderCount))
	require.Equal(t, 1, orderCount, "denied retry must not create another order")
}

func TestPrivateNegotiationCheckout_RejectsWrongRecipientWithoutPartialOrder(t *testing.T) {
	f := newShippingRateFixture(t, "3171")
	defer f.cleanup()
	sessionID := uuid.New()
	stage5NegotiationSession(t, f.ctx, f.tdb, sessionID, f.saleID, f.sellerID, f.buyerID)
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE for_sales SET visibility='private', recipient_buyer_id=$2 WHERE id=$1`, f.saleID, f.buyerID)
		return err
	}))
	var preview *pricingtokenApp.GenerateForNegotiationResponse
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var err error
		preview, err = f.pricingSvc.GenerateForNegotiation(f.ctx, tx, &pricingtokenApp.GenerateForNegotiationRequest{
			UserID: f.buyerID, NegotiationID: sessionID, Quantity: 1,
			AddressID: f.buyerAddressID, ShippingSetupID: &f.optionID,
		})
		return err
	}))

	otherBuyerID := uuid.New()
	stage5User(t, f.ctx, f.tdb, otherBuyerID)
	otherAddressID := uuid.New()
	checkoutHTTPAddress(t, f.ctx, f.tdb, otherAddressID, otherBuyerID)
	otherSessionID := uuid.New()
	stage5NegotiationSession(t, f.ctx, f.tdb, otherSessionID, f.saleID, f.sellerID, otherBuyerID)
	err := f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := f.pricingSvc.GenerateForNegotiation(f.ctx, tx, &pricingtokenApp.GenerateForNegotiationRequest{
			UserID: otherBuyerID, NegotiationID: otherSessionID, Quantity: 1,
			AddressID: otherAddressID, ShippingSetupID: &f.optionID,
		})
		return err
	})
	require.Error(t, err, "a non-recipient must not receive a negotiation pricing token")

	// Change the persisted recipient after issuance. Token binding remains
	// cryptographically valid, but OrderCreationService must revalidate current
	// listing entitlement in the same transaction before any mutation.
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE for_sales SET recipient_buyer_id=$2 WHERE id=$1`, f.saleID, otherBuyerID)
		return err
	}))
	var token *pricingtokenentity.PricingToken
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var err error
		token, err = pricingtokenRepo.NewPricingTokenRepository().GetByToken(f.ctx, tx, preview.Token)
		return err
	}))
	err = f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := f.pricingSvc.ValidateForOrderLocked(f.ctx, tx, preview.Token, f.buyerID, f.productID,
			"for_sale", f.saleID, 1, f.buyerAddressID, f.optionID)
		if err != nil {
			return err
		}
		_, err = f.orderSvc.CreateFromSaleSurface(f.ctx, tx, orderApp.CreateFromSaleSurfaceInput{
			ProductID: f.productID, SourceType: orderentity.OrderSourceForSale, SourceID: f.saleID,
			BuyerID: f.buyerID, Quantity: 1, AddressID: f.buyerAddressID, ShippingSetupID: f.optionID,
			NegotiationID: &sessionID, PricingSnapshot: orderSnapshotFromShippingToken(t, token),
			RecipientName: orderRecipientName(), RecipientPhone: orderRecipientPhone(),
		})
		return err
	})
	require.Error(t, err)
	var orderCount int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `SELECT COUNT(*) FROM orders WHERE source_id=$1`, f.saleID).Scan(&orderCount))
	require.Zero(t, orderCount, "authorization failure must not leave a partial order")
	var quantity int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `SELECT quantity_available FROM for_sales WHERE id=$1`, f.saleID).Scan(&quantity))
	require.Equal(t, 2, quantity, "authorization failure must not mutate stock")
}

func TestForSaleCheckout_ConcurrentPurchasesDoNotOversell(t *testing.T) {
	f := newShippingRateFixture(t, "3171")
	defer f.cleanup()
	otherBuyerID := uuid.New()
	stage5User(t, f.ctx, f.tdb, otherBuyerID)
	otherAddressID := uuid.New()
	checkoutHTTPAddress(t, f.ctx, f.tdb, otherAddressID, otherBuyerID)
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE for_sales SET quantity_available=1, status='active' WHERE id=$1`, f.saleID)
		return err
	}))

	newToken := func(userID, addressID uuid.UUID) (*pricingtokenentity.PricingToken, error) {
		var tokenID uuid.UUID
		err := f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
			preview, err := f.pricingSvc.GenerateForForSale(f.ctx, tx, &pricingtokenApp.GenerateForForSaleRequest{
				UserID: userID, ProductID: f.productID, SourceType: "for_sale", SourceID: f.saleID,
				Quantity: 1, ShippingSetupID: &f.optionID, AddressID: addressID,
			})
			if err != nil {
				return err
			}
			tokenID = preview.Token
			return nil
		})
		if err != nil {
			return nil, err
		}
		var token *pricingtokenentity.PricingToken
		err = f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
			var loadErr error
			token, loadErr = pricingtokenRepo.NewPricingTokenRepository().GetByToken(f.ctx, tx, tokenID)
			return loadErr
		})
		return token, err
	}
	buyerToken, err := newToken(f.buyerID, f.buyerAddressID)
	require.NoError(t, err)
	otherToken, err := newToken(otherBuyerID, otherAddressID)
	require.NoError(t, err)

	type purchaseResult struct{ err error }
	start := make(chan struct{})
	results := make(chan purchaseResult, 2)
	var wg sync.WaitGroup
	placeOrder := func(userID, addressID uuid.UUID, token *pricingtokenentity.PricingToken) {
		defer wg.Done()
		<-start
		results <- purchaseResult{err: f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
			_, err := f.orderSvc.CreateFromSaleSurface(f.ctx, tx, orderApp.CreateFromSaleSurfaceInput{
				ProductID: f.productID, SourceType: orderentity.OrderSourceForSale, SourceID: f.saleID,
				BuyerID: userID, Quantity: 1, AddressID: addressID, ShippingSetupID: f.optionID,
				PricingSnapshot: orderSnapshotFromShippingToken(t, token),
				RecipientName:   orderRecipientName(), RecipientPhone: orderRecipientPhone(),
			})
			return err
		})}
	}
	wg.Add(2)
	go placeOrder(f.buyerID, f.buyerAddressID, buyerToken)
	go placeOrder(otherBuyerID, otherAddressID, otherToken)
	close(start)
	wg.Wait()
	close(results)
	succeeded, rejected := 0, 0
	for result := range results {
		if result.err == nil {
			succeeded++
		} else {
			rejected++
		}
	}
	require.Equal(t, 1, succeeded)
	require.Equal(t, 1, rejected)
	var orderCount, quantity int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `SELECT COUNT(*) FROM orders WHERE source_id=$1`, f.saleID).Scan(&orderCount))
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `SELECT quantity_available FROM for_sales WHERE id=$1`, f.saleID).Scan(&quantity))
	require.Equal(t, 1, orderCount, "one locked unit cannot create two orders")
	require.Zero(t, quantity, "successful purchase must consume the only unit exactly once")
}
