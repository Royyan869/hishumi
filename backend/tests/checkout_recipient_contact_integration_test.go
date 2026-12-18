//go:build integration

package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepoImpl "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	orderinfra "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	pricingtokenApp "github.com/hishumi/backend/internal/pricing/token/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// DB/HTTP proof for the Owner-canonical checkout recipient-contact contract.
//
// Invariants proven here against PostgreSQL (real order tables, no order fake):
//  1. Missing/blank/whitespace/invalid recipient contact is rejected by the
//     real POST /orders pipeline with the canonical 400 code.
//  2. No orders / order_items row is written for a rejected request.
//  3. A valid explicit contact is persisted exactly as the order snapshot.
//  4. A valid bid-win order uses the same contract.
//  5. Changing the buyer profile after creation does not rewrite the snapshot;
//     the repository read path returns the frozen order values.

type recipientOrderErrorEnvelope struct {
	Success bool `json:"success"`
	Error   struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type recipientCreatedOrderEnvelope struct {
	Success bool `json:"success"`
	Data    struct {
		ID string `json:"id"`
	} `json:"data"`
}

func recipientStrPtr(v string) *string { return &v }

func (f *checkoutHTTPFixture) postOrderWithRecipient(
	t *testing.T,
	userID uuid.UUID,
	token uuid.UUID,
	quoteVersion string,
	idempotencyKey string,
	name, phone *string,
) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]any{
		"product_id":          f.productID.String(),
		"source_type":         "for_sale",
		"source_id":           f.saleID.String(),
		"quantity":            1,
		"address_id":          f.addressID.String(),
		"shipping_option_id":  f.optionID.String(),
		"pricing_token":       token.String(),
		"payment_method_code": "bank_transfer",
	}
	if quoteVersion != "" {
		payload["payment_method_quote_version"] = quoteVersion
	}
	if name != nil {
		payload["recipient_name"] = *name
	}
	if phone != nil {
		payload["recipient_phone"] = *phone
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", userID.String())
	req.Header.Set("Idempotency-Key", idempotencyKey)
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *checkoutHTTPFixture) postBidWinWithRecipient(
	t *testing.T,
	userID, productID, auctionID, addressID, optionID, token uuid.UUID,
	idempotencyKey string,
	name, phone *string,
) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]any{
		"product_id":         productID.String(),
		"source_type":        "auction",
		"source_id":          auctionID.String(),
		"quantity":           1,
		"address_id":         addressID.String(),
		"shipping_option_id": optionID.String(),
		"pricing_token":      token.String(),
	}
	if name != nil {
		payload["recipient_name"] = *name
	}
	if phone != nil {
		payload["recipient_phone"] = *phone
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", userID.String())
	req.Header.Set("Idempotency-Key", idempotencyKey)
	f.router.ServeHTTP(rec, req)
	return rec
}

func requireRecipientOrderRows(t *testing.T, f *checkoutHTTPFixture, token uuid.UUID, want int) {
	t.Helper()
	var orders int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM orders WHERE pricing_token_id = $1`, token).Scan(&orders))
	require.Equal(t, want, orders, "orders row count for pricing token")

	var items int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `
		SELECT COUNT(*)
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		WHERE o.pricing_token_id = $1
	`, token).Scan(&items))
	if want == 0 {
		require.Equal(t, 0, items, "a rejected request must not persist order_items")
	} else {
		require.Greater(t, items, 0, "a created order must persist its order_items")
	}
}

func sqSeedActiveBuyNowAuction(
	t *testing.T, ctx context.Context, tdb *testdb.TestDB,
	sellerID, productID uuid.UUID, startPrice, buyNowPrice int64,
) uuid.UUID {
	t.Helper()
	auction := auctionEntity.NewScheduled(
		sellerID, productID, startPrice, 5_000, &buyNowPrice,
		time.Now().Add(-time.Hour), time.Now().Add(time.Hour),
	)
	require.NoError(t, auction.Activate())
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return auctionRepoImpl.NewAuctionRepository().CreateTx(ctx, tx, auction)
	}))
	return auction.ID
}

func (f *checkoutHTTPFixture) postAuctionBuyNowWithRecipient(
	t *testing.T,
	userID, productID, auctionID, addressID, optionID, token uuid.UUID,
	quoteVersion, idempotencyKey string,
	name, phone *string,
) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]any{
		"product_id":                   productID.String(),
		"source_type":                  "auction",
		"source_id":                    auctionID.String(),
		"quantity":                     1,
		"address_id":                   addressID.String(),
		"shipping_option_id":           optionID.String(),
		"pricing_token":                token.String(),
		"payment_method_code":          "bank_transfer",
		"payment_method_quote_version": quoteVersion,
	}
	if name != nil {
		payload["recipient_name"] = *name
	}
	if phone != nil {
		payload["recipient_phone"] = *phone
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", userID.String())
	req.Header.Set("Idempotency-Key", idempotencyKey)
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *checkoutHTTPFixture) postNegotiationWithRecipient(
	t *testing.T,
	userID uuid.UUID,
	sessionID, token uuid.UUID,
	quoteVersion, idempotencyKey string,
	name, phone *string,
) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]any{
		"product_id":                   f.productID.String(),
		"source_type":                  "for_sale",
		"source_id":                    f.saleID.String(),
		"negotiation_id":               sessionID.String(),
		"quantity":                     1,
		"address_id":                   f.addressID.String(),
		"shipping_option_id":           f.optionID.String(),
		"pricing_token":                token.String(),
		"payment_method_code":          "bank_transfer",
		"payment_method_quote_version": quoteVersion,
	}
	if name != nil {
		payload["recipient_name"] = *name
	}
	if phone != nil {
		payload["recipient_phone"] = *phone
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", userID.String())
	req.Header.Set("Idempotency-Key", idempotencyKey)
	f.router.ServeHTTP(rec, req)
	return rec
}

func TestCheckoutHTTP_Negotiation_RecipientContact_RejectsInvalid_AndPersistsSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	sessionID := uuid.New()
	stage5NegotiationSession(t, f.ctx, f.tdb, sessionID, f.saleID, f.sellerID, f.buyerID)

	newToken := func() uuid.UUID {
		var token uuid.UUID
		require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
			res, err := f.pricingSvc.GenerateForNegotiation(
				f.ctx, tx, &pricingtokenApp.GenerateForNegotiationRequest{
					UserID:          f.buyerID,
					NegotiationID:   sessionID,
					Quantity:        1,
					AddressID:       f.addressID,
					ShippingSetupID: &f.optionID,
				},
			)
			if err != nil {
				return err
			}
			token = res.Token
			return nil
		}))
		return token
	}

	validPhone := "081234567890"
	invalidToken := newToken()
	invalidMethods := f.listPreOrderMethods(t, invalidToken)
	require.NotEmpty(t, invalidMethods.Data.Methods)
	invalid := f.postNegotiationWithRecipient(
		t, f.buyerID, sessionID, invalidToken,
		invalidMethods.Data.Methods[0].QuoteVersion,
		"recipient-negotiation-invalid", nil, &validPhone,
	)
	require.Equal(t, http.StatusBadRequest, invalid.Code, invalid.Body.String())
	var errEnv recipientOrderErrorEnvelope
	require.NoError(t, json.Unmarshal(invalid.Body.Bytes(), &errEnv))
	require.Equal(t, "RECIPIENT_NAME_REQUIRED", errEnv.Error.Code)
	requireRecipientOrderRows(t, f, invalidToken, 0)

	token := newToken()
	methods := f.listPreOrderMethods(t, token)
	require.NotEmpty(t, methods.Data.Methods)
	name := "Pembeli Negosiasi"
	phone := "081234567890"
	valid := f.postNegotiationWithRecipient(
		t, f.buyerID, sessionID, token,
		methods.Data.Methods[0].QuoteVersion,
		"recipient-negotiation-valid", &name, &phone,
	)
	require.Equal(t, http.StatusCreated, valid.Code, valid.Body.String())

	var created recipientCreatedOrderEnvelope
	require.NoError(t, json.Unmarshal(valid.Body.Bytes(), &created))
	orderID, err := uuid.Parse(created.Data.ID)
	require.NoError(t, err)

	var dbName, dbPhone string
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT recipient_name, recipient_phone FROM orders WHERE id = $1`,
		orderID).Scan(&dbName, &dbPhone))
	require.Equal(t, name, dbName)
	require.Equal(t, phone, dbPhone)
	requireRecipientOrderRows(t, f, token, 1)
}

func TestCheckoutHTTP_RecipientContact_RejectsInvalid_AndPersistsSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	validName := "Budi Penerima"
	validPhone := "081234567890"

	tests := []struct {
		name      string
		recipient *string
		phone     *string
		code      string
	}{
		{name: "absent name", recipient: nil, phone: &validPhone, code: "RECIPIENT_NAME_REQUIRED"},
		{name: "empty name", recipient: recipientStrPtr(""), phone: &validPhone, code: "RECIPIENT_NAME_REQUIRED"},
		{name: "whitespace name", recipient: recipientStrPtr("   \t"), phone: &validPhone, code: "RECIPIENT_NAME_REQUIRED"},
		{name: "absent phone", recipient: &validName, phone: nil, code: "RECIPIENT_PHONE_REQUIRED"},
		{name: "empty phone", recipient: &validName, phone: recipientStrPtr(""), code: "RECIPIENT_PHONE_REQUIRED"},
		{name: "whitespace phone", recipient: &validName, phone: recipientStrPtr("   "), code: "RECIPIENT_PHONE_REQUIRED"},
		{name: "short phone", recipient: &validName, phone: recipientStrPtr("0812"), code: "RECIPIENT_PHONE_INVALID"},
		{name: "letters phone", recipient: &validName, phone: recipientStrPtr("0812abc6789"), code: "RECIPIENT_PHONE_INVALID"},
		{name: "unknown prefix", recipient: &validName, phone: recipientStrPtr("1234567890"), code: "RECIPIENT_PHONE_INVALID"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			token := f.newPricingToken(t, f.buyerID, f.addressID)
			methods := f.listPreOrderMethods(t, token)
			require.NotEmpty(t, methods.Data.Methods)
			quoteVersion := methods.Data.Methods[0].QuoteVersion

			rec := f.postOrderWithRecipient(
				t, f.buyerID, token, quoteVersion,
				"recipient-invalid-"+uuid.NewString()[:8], tc.recipient, tc.phone,
			)
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

			var env recipientOrderErrorEnvelope
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
			require.False(t, env.Success)
			require.Equal(t, tc.code, env.Error.Code)

			requireRecipientOrderRows(t, f, token, 0)
		})
	}

	// VALID: explicit contact is frozen exactly (name trimmed by the domain).
	token := f.newPricingToken(t, f.buyerID, f.addressID)
	methods := f.listPreOrderMethods(t, token)
	require.NotEmpty(t, methods.Data.Methods)
	quoteVersion := methods.Data.Methods[0].QuoteVersion
	name := "  Budi Penerima  "
	phone := "0812-3456-7890"

	rec := f.postOrderWithRecipient(
		t, f.buyerID, token, quoteVersion, "recipient-valid", &name, &phone,
	)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var created recipientCreatedOrderEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	require.True(t, created.Success)
	orderID, err := uuid.Parse(created.Data.ID)
	require.NoError(t, err)

	var dbName, dbPhone, senderName, senderPhone string
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `
		SELECT recipient_name, recipient_phone, sender_name, sender_phone
		FROM orders WHERE id = $1
	`, orderID).Scan(&dbName, &dbPhone, &senderName, &senderPhone))
	require.Equal(t, "Budi Penerima", dbName)
	require.Equal(t, "0812-3456-7890", dbPhone)
	require.NotEmpty(t, senderName, "sender snapshot must still come from the seller profile")
	require.NotEmpty(t, senderPhone)
	requireRecipientOrderRows(t, f, token, 1)

	// Profile change AFTER creation must not rewrite the order snapshot.
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(f.ctx,
			`UPDATE users SET phone_number = $2 WHERE id = $1`,
			f.buyerID, "089999999999"); err != nil {
			return err
		}
		_, err := tx.Exec(f.ctx,
			`UPDATE user_profiles SET username = $2 WHERE user_id = $1`,
			f.buyerID, "profile-changed-after-order")
		return err
	}))

	// Read path (the repository used by handlers) returns the frozen snapshot.
	repo := orderinfra.NewOrderRepository()
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		order, err := repo.GetByID(f.ctx, tx, orderID)
		require.NoError(t, err)
		require.NotNil(t, order)
		require.Equal(t, "Budi Penerima", order.RecipientName,
			"read path must return the frozen recipient name")
		require.Equal(t, "0812-3456-7890", order.RecipientPhone,
			"read path must return the frozen recipient phone")
		require.NotEqual(t, "profile-changed-after-order", order.RecipientName,
			"read path must never substitute the live profile username")
		require.NotEqual(t, "089999999999", order.RecipientPhone,
			"read path must never substitute the live profile phone")
		return nil
	}))
}

func TestCheckoutHTTP_AuctionBuyNow_RecipientContact_RejectsInvalid_AndPersistsSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	buyNowProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Recipient DB Proof Buy Now")
	const (
		startPrice  int64 = 50_000
		buyNowPrice int64 = 200_000
	)
	auctionID := sqSeedActiveBuyNowAuction(
		t, f.ctx, f.tdb, f.sellerID, buyNowProduct, startPrice, buyNowPrice,
	)
	optionID := stage5Shipping(t, f.ctx, f.tdb, f.sellerID, buyNowProduct)

	validPhone := "081234567890"
	invalidToken, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	invalidMethods := f.listPreOrderMethods(t, invalidToken)
	require.NotEmpty(t, invalidMethods.Data.Methods)
	invalid := f.postAuctionBuyNowWithRecipient(
		t, f.buyerID, buyNowProduct, auctionID, f.addressID, optionID,
		invalidToken, invalidMethods.Data.Methods[0].QuoteVersion,
		"recipient-buynow-invalid", nil, &validPhone,
	)
	require.Equal(t, http.StatusBadRequest, invalid.Code, invalid.Body.String())
	var errEnv recipientOrderErrorEnvelope
	require.NoError(t, json.Unmarshal(invalid.Body.Bytes(), &errEnv))
	require.Equal(t, "RECIPIENT_NAME_REQUIRED", errEnv.Error.Code)
	requireRecipientOrderRows(t, f, invalidToken, 0)

	token, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	methods := f.listPreOrderMethods(t, token)
	require.NotEmpty(t, methods.Data.Methods)
	name := "Pembeli Buy Now"
	phone := "081234567890"
	valid := f.postAuctionBuyNowWithRecipient(
		t, f.buyerID, buyNowProduct, auctionID, f.addressID, optionID,
		token, methods.Data.Methods[0].QuoteVersion,
		"recipient-buynow-valid", &name, &phone,
	)
	require.Equal(t, http.StatusCreated, valid.Code, valid.Body.String())

	var created recipientCreatedOrderEnvelope
	require.NoError(t, json.Unmarshal(valid.Body.Bytes(), &created))
	orderID, err := uuid.Parse(created.Data.ID)
	require.NoError(t, err)

	var dbName, dbPhone string
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT recipient_name, recipient_phone FROM orders WHERE id = $1`,
		orderID).Scan(&dbName, &dbPhone))
	require.Equal(t, name, dbName)
	require.Equal(t, phone, dbPhone)
	requireRecipientOrderRows(t, f, token, 1)
}

func TestCheckoutHTTP_BidWin_RecipientContact_RejectsInvalid_AndPersistsSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Recipient DB Proof Auction")
	const winningBid int64 = 100_000
	auctionID := sqSeedWaitingSettlementAuction(
		t, f.ctx, f.tdb, f.sellerID, auctionProduct, f.buyerID, winningBid,
	)
	sqSeedWinningBid(t, f.ctx, f.tdb, auctionID, f.buyerID, winningBid)
	optionID := stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)

	validPhone := "081234567890"
	invalidToken, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	invalid := f.postBidWinWithRecipient(
		t, f.buyerID, auctionProduct, auctionID, f.addressID, optionID,
		invalidToken, "recipient-bidwin-invalid", nil, &validPhone,
	)
	require.Equal(t, http.StatusBadRequest, invalid.Code, invalid.Body.String())
	var errEnv recipientOrderErrorEnvelope
	require.NoError(t, json.Unmarshal(invalid.Body.Bytes(), &errEnv))
	require.Equal(t, "RECIPIENT_NAME_REQUIRED", errEnv.Error.Code)
	requireRecipientOrderRows(t, f, invalidToken, 0)

	token, _ := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)
	name := "Pemenang Lelang"
	phone := "+62 812 3456 7890"
	valid := f.postBidWinWithRecipient(
		t, f.buyerID, auctionProduct, auctionID, f.addressID, optionID,
		token, "recipient-bidwin-valid", &name, &phone,
	)
	require.Equal(t, http.StatusCreated, valid.Code, valid.Body.String())

	var created recipientCreatedOrderEnvelope
	require.NoError(t, json.Unmarshal(valid.Body.Bytes(), &created))
	orderID, err := uuid.Parse(created.Data.ID)
	require.NoError(t, err)

	var dbName, dbPhone string
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT recipient_name, recipient_phone FROM orders WHERE id = $1`,
		orderID).Scan(&dbName, &dbPhone))
	require.Equal(t, name, dbName)
	require.Equal(t, phone, dbPhone)
	requireRecipientOrderRows(t, f, token, 1)
}
