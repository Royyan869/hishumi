//go:build integration

package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	forsaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forsaleHttp "github.com/hishumi/backend/internal/commerce/forsale/delivery/http"
	forsaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	productRepo "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/identity/auth"
	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// ── fixtures ──────────────────────────────────────────────────────────────

func seedPublishUser(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	uid := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
	`, uid, "fb-"+uid.String(), uid.String()+"@test.invalid")
	require.NoError(t, err)
	return uid
}

// seedPublishSeller seeds the seller row plus the active subscription/profile
// used by the canonical public-discovery predicate.
func seedPublishSeller(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	seller := seedPublishUser(t, ctx, tdb)
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO seller_profiles (id, user_id, store_name, tier, created_at, updated_at)
		VALUES ($1, $2, 'Publish Store', 'basic', NOW(), NOW())
	`, uuid.New(), seller)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO seller_subscriptions
			(id, user_id, status, started_at, expires_at, duration_days, amount_paid, currency, payment_id, created_at, updated_at)
		VALUES ($1, $2, 'active', NOW() - INTERVAL '1 day', NOW() + INTERVAL '30 days', 30, 0, 'IDR', gen_random_uuid(), NOW(), NOW())
	`, uuid.New(), seller)
	require.NoError(t, err)
	return seller
}

// seedExpiredSeller seeds the seller row with an EXPIRED subscription plus
// profile used by the canonical public-discovery predicate.
func seedExpiredSeller(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	seller := seedPublishUser(t, ctx, tdb)
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO seller_profiles (id, user_id, store_name, tier, created_at, updated_at)
		VALUES ($1, $2, 'Expired Store', 'basic', NOW(), NOW())
	`, uuid.New(), seller)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO seller_subscriptions
			(id, user_id, status, started_at, expires_at, duration_days, amount_paid, currency, payment_id, created_at, updated_at)
		VALUES ($1, $2, 'expired', NOW() - INTERVAL '60 days', NOW() - INTERVAL '30 days', 30, 0, 'IDR', gen_random_uuid(), NOW(), NOW())
	`, uuid.New(), seller)
	require.NoError(t, err)
	return seller
}

// seedPublishListing persists a product + for_sale row in the requested
// visibility/lifecycle and returns (forSaleID, productID).
func seedPublishListing(t *testing.T, ctx context.Context, tdb *testdb.TestDB, seller, buyer uuid.UUID, visibility string, status string) (uuid.UUID, uuid.UUID) {
	t.Helper()
	productID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at)
		VALUES ($1, $2, 'publish fixture', 'desc', '[]'::jsonb, 'kohaku', 'unknown', '1_3_days', NOW(), NOW())
	`, productID, seller)
	require.NoError(t, err)

	forSaleID := uuid.New()
	var recipient any
	if visibility == "private" {
		recipient = buyer
	}
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO for_sales
			(id, product_id, seller_id, price_per_unit, negotiation_enabled, status, quantity_available,
			 visibility, recipient_buyer_id, created_at, updated_at, inventory_model)
		VALUES ($1, $2, $3, 100000, false, $4, 3, $5, $6, NOW(), NOW(), 'inventory')
	`, forSaleID, productID, seller, status, visibility, recipient)
	require.NoError(t, err)
	return forSaleID, productID
}

// seedPublishOrder persists an existing pending order that references the
// listing, so Publish can be proven not to mutate orders.
func seedPublishOrder(t *testing.T, ctx context.Context, tdb *testdb.TestDB, seller, buyer, forSaleID uuid.UUID) uuid.UUID {
	t.Helper()
	orderID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO orders
			(id, buyer_id, seller_id, source_type, source_id, quantity, unit_price,
			 subtotal, shipping_total, commission_percent, commission_amount, status,
			 order_number, seller_store_name_snapshot, sender_name, sender_phone,
			 recipient_name, recipient_phone, created_at, updated_at)
		VALUES ($1, $2, $3, 'for_sale', $4, 1, 100000, 100000, 0, 0, 0,
		        'pending_payment', $5, 'Publish Store', 'Publish Seller', '081234567890',
		        'Publish Buyer', '081298765432', NOW(), NOW())
	`, orderID, buyer, seller, forSaleID, "PUB-"+orderID.String())
	require.NoError(t, err)
	return orderID
}

// seedPublishAcceptedNegotiation persists an accepted negotiation bound to the
// listing and buyer, so Publish can be proven not to alter accepted terms.
func seedPublishAcceptedNegotiation(t *testing.T, ctx context.Context, tdb *testdb.TestDB, seller, buyer, forSaleID uuid.UUID) uuid.UUID {
	t.Helper()
	sessionID := uuid.New()
	now := time.Now()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO negotiation_sessions
			(id, resource_type, for_sale_id, buyer_id, seller_id, chat_room_id,
			 status, expires_at, current_price, accepted_price, accepted_at,
			 proposal_sequence, created_at, updated_at)
		VALUES ($1, 'for_sale', $2, $3, $4, NULL, 'accepted',
		        $5, 90000, 90000, $6, 1, $6, $6)
	`, sessionID, forSaleID, buyer, seller, now.Add(time.Hour), now)
	require.NoError(t, err)
	return sessionID
}

func newPublishHTTPHandler(t *testing.T, appDB *db.DB) *forsaleHttp.ForSaleHandler {
	t.Helper()
	svc := forsaleApp.NewForSaleService(forsaleApp.ForSaleServiceDependencies{
		ForSaleRepo: forsaleRepo.NewForSaleRepository(),
		ProductRepo: productRepo.NewProductRepository(),
		OutboxRepo:  outboxRepo.NewOutboxRepository(appDB),
		RoleChecker: liveFakeRoleChecker{},
		ChatRepo:    chatRepo.NewChatRepository(),
	})
	return forsaleHttp.NewForSaleHandler(svc, appDB, zap.NewNop(), liveFakeOrderRepo{}, nil, nil)
}

func newPublishHTTPHandlerWithChecker(t *testing.T, appDB *db.DB, checker *auth.RoleCheckerDB) *forsaleHttp.ForSaleHandler {
	t.Helper()
	svc := forsaleApp.NewForSaleService(forsaleApp.ForSaleServiceDependencies{
		ForSaleRepo: forsaleRepo.NewForSaleRepository(),
		ProductRepo: productRepo.NewProductRepository(),
		OutboxRepo:  outboxRepo.NewOutboxRepository(appDB),
		RoleChecker: checker,
		ChatRepo:    chatRepo.NewChatRepository(),
	})
	return forsaleHttp.NewForSaleHandler(svc, appDB, zap.NewNop(), liveFakeOrderRepo{}, nil, nil)
}

func realRoleChecker(t *testing.T, tdb *testdb.TestDB) *auth.RoleCheckerDB {
	t.Helper()
	return auth.NewRoleCheckerDB(db.NewFromPool(tdb.Pool()), audit.NewAdminAuditLoggerDB(tdb.Pool()))
}

func invokePublish(handler *forsaleHttp.ForSaleHandler, rawID string, caller *uuid.UUID) *httptest.ResponseRecorder {
	return invokePublishWithBody(handler, rawID, caller, "")
}

func invokePublishWithBody(handler *forsaleHttp.ForSaleHandler, rawID string, caller *uuid.UUID, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/for-sale/"+rawID+"/publish", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: rawID}}
	if caller != nil {
		c.Set("user_id", *caller)
	}
	handler.PublishForSale(c)
	return w
}

func invokeWithdraw(handler *forsaleHttp.ForSaleHandler, rawID string, caller *uuid.UUID) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/for-sale/"+rawID, nil)
	c.Params = gin.Params{{Key: "id", Value: rawID}}
	if caller != nil {
		c.Set("user_id", *caller)
	}
	handler.DeleteForSale(c)
	return w
}

func invokeRelist(handler *forsaleHttp.ForSaleHandler, rawID string, caller *uuid.UUID) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/for-sale/"+rawID+"/relist", nil)
	c.Params = gin.Params{{Key: "id", Value: rawID}}
	if caller != nil {
		c.Set("user_id", *caller)
	}
	handler.RelistForSale(c)
	return w
}

func decodePublishBody(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &decoded), w.Body.String())
	return decoded
}

func publishOutboxCount(t *testing.T, ctx context.Context, tdb *testdb.TestDB, forSaleID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE event_type = 'for_sale.published' AND aggregate_id = $1`,
		forSaleID).Scan(&n))
	return n
}

// ── tests ─────────────────────────────────────────────────────────────────

// TestPublishForSaleHTTP_OwnerPublishes proves the full HTTP → handler →
// application → repository → DB path for the canonical private → public
// transition, including recipient clear, identity preservation, outbox event,
// and public discovery eligibility.
func TestPublishForSaleHTTP_OwnerPublishes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, productID := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")
	orderID := seedPublishOrder(t, ctx, tdb, seller, buyer, forSaleID)
	negotiationID := seedPublishAcceptedNegotiation(t, ctx, tdb, seller, buyer, forSaleID)
	handler := newPublishHTTPHandler(t, appDB)

	// Before publish the listing is not publicly discoverable and has no
	// document in the canonical search doc source.
	require.False(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID),
		"private listing must not be publicly discoverable before publish")
	require.False(t, inForSaleDocSource(t, appDB, forSaleID),
		"private listing must not be in the search doc source before publish")

	w := invokePublish(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	body := decodePublishBody(t, w)
	require.Equal(t, true, body["success"])
	data, ok := body["data"].(map[string]any)
	require.True(t, ok, "response data missing")
	require.Equal(t, forSaleID.String(), data["id"])
	require.Equal(t, "public", data["visibility"])

	var (
		gotVisibility string
		gotRecipient  *uuid.UUID
		gotProduct    uuid.UUID
		gotStatus     string
		gotQuantity   int
		gotPrice      int64
	)
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT visibility, recipient_buyer_id, product_id, status, quantity_available, price_per_unit
		FROM for_sales WHERE id = $1
	`, forSaleID).Scan(&gotVisibility, &gotRecipient, &gotProduct, &gotStatus, &gotQuantity, &gotPrice))

	require.Equal(t, "public", gotVisibility)
	require.Nil(t, gotRecipient, "private recipient must be cleared")
	require.Equal(t, productID, gotProduct, "Product identity must be preserved")
	require.Equal(t, "active", gotStatus, "lifecycle must be preserved")
	require.Equal(t, 3, gotQuantity, "stock must be preserved")
	require.Equal(t, int64(100000), gotPrice, "price must be preserved")

	// Existing order and accepted negotiation are untouched by publish.
	var (
		orderStatus string
		orderQty    int
		orderUnit   int64
	)
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status, quantity, unit_price FROM orders WHERE id = $1`, orderID).
		Scan(&orderStatus, &orderQty, &orderUnit))
	require.Equal(t, "pending_payment", orderStatus)
	require.Equal(t, 1, orderQty)
	require.Equal(t, int64(100000), orderUnit)

	var (
		negotiationStatus string
		acceptedPrice     int64
		negotiationBuyer  uuid.UUID
	)
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status, accepted_price, buyer_id FROM negotiation_sessions WHERE id = $1`, negotiationID).
		Scan(&negotiationStatus, &acceptedPrice, &negotiationBuyer))
	require.Equal(t, "accepted", negotiationStatus)
	require.Equal(t, int64(90000), acceptedPrice)
	require.Equal(t, buyer, negotiationBuyer)

	require.Equal(t, 1, publishOutboxCount(t, ctx, tdb, forSaleID), "exactly one published event")
	require.True(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID),
		"published active in-stock listing must be publicly discoverable")
	require.True(t, inForSaleDocSource(t, appDB, forSaleID),
		"published listing must enter the canonical search doc source")
}

// TestPublishForSaleHTTP_ExistingChatReferenceKeepsIdentityAndAccess proves
// publishing leaves a persisted direct-Chat occurrence bound to the same
// For Sale ID and the canonical entitlement expands to the public audience.
func TestPublishForSaleHTTP_ExistingChatReferenceKeepsIdentityAndAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	publicViewer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")

	roomID := uuid.New()
	participantA, participantB := seller, buyer
	if participantA.String() > participantB.String() {
		participantA, participantB = participantB, participantA
	}
	now := time.Now().UTC()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO chat_rooms (id, room_type, participant_a, participant_b, created_at, updated_at, last_message_at)
		VALUES ($1, 'direct', $2, $3, $4, $4, $4)
	`, roomID, participantA, participantB, now)
	require.NoError(t, err)

	messageID := uuid.New()
	body := "existing listing reference"
	fingerprint := chatEntity.ComputeCommandFingerprint(
		seller, chatEntity.MessageTypeText, &body, nil, nil,
	)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO chat_messages (
			id, room_id, sender_id, message_type, body, idempotency_key, command_fingerprint, created_at
		) VALUES ($1, $2, $3, 'text', $4, $5, $6, $7)
	`, messageID, roomID, seller, body, uuid.NewString(), fingerprint, now)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO chat_message_resource_occurrences (
			message_id, operation, for_sale_source_id, fallback_snapshot, created_at
		) VALUES ($1, $2, $3, '{}'::jsonb, $4)
	`, messageID, string(chatEntity.ResourceOccurrenceOperationShareToChat), forSaleID, now)
	require.NoError(t, err)

	var referenceBefore uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT for_sale_source_id FROM chat_message_resource_occurrences WHERE message_id = $1`, messageID).
		Scan(&referenceBefore))
	require.Equal(t, forSaleID, referenceBefore)
	require.True(t, canViewPublishListing(seller, seller, &buyer, "private"))
	require.True(t, canViewPublishListing(buyer, seller, &buyer, "private"))
	require.False(t, canViewPublishListing(publicViewer, seller, &buyer, "private"))

	handler := newPublishHTTPHandler(t, appDB)
	w := invokePublish(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var referenceAfter uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT for_sale_source_id FROM chat_message_resource_occurrences WHERE message_id = $1`, messageID).
		Scan(&referenceAfter))
	require.Equal(t, referenceBefore, referenceAfter)
	require.Equal(t, forSaleID, referenceAfter)
	require.True(t, canViewPublishListing(seller, seller, nil, "public"))
	require.True(t, canViewPublishListing(buyer, seller, nil, "public"))
	require.True(t, canViewPublishListing(publicViewer, seller, nil, "public"))
}

func canViewPublishListing(viewerID, sellerID uuid.UUID, recipientID *uuid.UUID, visibility string) bool {
	return commerceShared.EvaluateForSaleViewAccess(commerceShared.ForSaleViewAccessInput{
		ViewerID:         viewerID,
		SellerID:         sellerID,
		RecipientBuyerID: recipientID,
		Status:           "active",
		Visibility:       visibility,
		Seller: commerceShared.SellerAccessSnapshot{
			AccountStatus:      "active",
			SubscriptionStatus: "active",
		},
	})
}

// TestPublishForSaleHTTP_AnonymousUnauthorized proves anonymous calls are
// rejected before any mutation.
func TestPublishForSaleHTTP_AnonymousUnauthorized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")
	handler := newPublishHTTPHandler(t, appDB)

	w := invokePublish(handler, forSaleID.String(), nil)
	require.Equal(t, http.StatusUnauthorized, w.Code, w.Body.String())
	require.Equal(t, 0, publishOutboxCount(t, ctx, tdb, forSaleID))
	requireListingVisibility(t, ctx, tdb, forSaleID, "private")
}

// TestPublishForSaleHTTP_NonOwnerForbidden proves only the owning seller may
// publish and the listing is untouched.
func TestPublishForSaleHTTP_NonOwnerForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	outsider := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")
	handler := newPublishHTTPHandler(t, appDB)

	w := invokePublish(handler, forSaleID.String(), &outsider)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	require.Equal(t, 0, publishOutboxCount(t, ctx, tdb, forSaleID))
	requireListingVisibility(t, ctx, tdb, forSaleID, "private")
}

// TestPublishForSaleHTTP_RecipientOtherSellerAndSpoofedOwnerDenied proves the
// actor comes only from authentication and persisted ownership. Recipient,
// unrelated seller, and client-supplied seller identity cannot publish.
func TestPublishForSaleHTTP_RecipientOtherSellerAndSpoofedOwnerDenied(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	otherSeller := seedPublishSeller(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")
	handler := newPublishHTTPHandler(t, appDB)

	for _, tc := range []struct {
		name  string
		actor uuid.UUID
		body  string
	}{
		{name: "exact recipient", actor: buyer},
		{name: "another seller", actor: otherSeller},
		{name: "spoofed owner in body", actor: buyer, body: `{"seller_id":"` + seller.String() + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := invokePublishWithBody(handler, forSaleID.String(), &tc.actor, tc.body)
			require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
			require.Equal(t, 0, publishOutboxCount(t, ctx, tdb, forSaleID))
			requireListingState(t, ctx, tdb, forSaleID, "private", &buyer, "active")
		})
	}
}

// TestPublishForSaleHTTP_OutboxFailureRollsBackPublication proves the
// visibility/recipient update and its outbox event share one transaction.
func TestPublishForSaleHTTP_OutboxFailureRollsBackPublication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer func() {
		_, cleanupErr := tdb.Pool().Exec(context.Background(), `
			DROP TRIGGER IF EXISTS reject_publish_outbox ON outbox;
			DROP FUNCTION IF EXISTS reject_publish_outbox();
		`)
		if cleanupErr != nil {
			t.Errorf("drop injected outbox failure trigger: %v", cleanupErr)
		}
		cleanup()
	}()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")
	_, err := tdb.Pool().Exec(ctx, `
		DROP TRIGGER IF EXISTS reject_publish_outbox ON outbox;
		DROP FUNCTION IF EXISTS reject_publish_outbox();
		CREATE FUNCTION reject_publish_outbox() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.event_type = 'for_sale.published' THEN
				RAISE EXCEPTION 'injected publish outbox failure';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER reject_publish_outbox BEFORE INSERT ON outbox
		FOR EACH ROW EXECUTE FUNCTION reject_publish_outbox();
	`)
	require.NoError(t, err)

	handler := newPublishHTTPHandler(t, appDB)
	w := invokePublish(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
	require.Equal(t, 0, publishOutboxCount(t, ctx, tdb, forSaleID))
	requireListingState(t, ctx, tdb, forSaleID, "private", &buyer, "active")
	require.False(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID))
	require.False(t, inForSaleDocSource(t, appDB, forSaleID))
}

// TestPublishForSaleHTTP_AlreadyPublicConflict proves a public listing cannot
// be published again (Public → Private/republish is not a valid operation).
func TestPublishForSaleHTTP_AlreadyPublicConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "public", "active")
	handler := newPublishHTTPHandler(t, appDB)

	w := invokePublish(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	body := decodePublishBody(t, w)
	require.Equal(t, "CONFLICT", body["error"].(map[string]any)["code"])
	require.Equal(t, 0, publishOutboxCount(t, ctx, tdb, forSaleID))
	requireListingVisibility(t, ctx, tdb, forSaleID, "public")
}

// TestPublishForSaleHTTP_InvalidAndMissingID proves request/contract errors.
func TestPublishForSaleHTTP_InvalidAndMissingID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	seller := seedPublishUser(t, ctx, tdb)
	handler := newPublishHTTPHandler(t, appDB)

	w := invokePublish(handler, "not-a-uuid", &seller)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())

	w = invokePublish(handler, uuid.New().String(), &seller)
	require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
}

// TestPublishForSaleHTTP_RepeatIsConflictAndSingleEvent proves retry safety:
// the second call is rejected and does not duplicate the outbox side effect.
func TestPublishForSaleHTTP_RepeatIsConflictAndSingleEvent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")
	handler := newPublishHTTPHandler(t, appDB)

	first := invokePublish(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())

	second := invokePublish(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusConflict, second.Code, second.Body.String())
	require.Equal(t, 1, publishOutboxCount(t, ctx, tdb, forSaleID), "repeat must not duplicate the event")
}

// TestPublishForSaleHTTP_ConcurrentPublishSerialized proves two concurrent
// publishes cannot both win: exactly one 200, one 409, and the row is public.
func TestPublishForSaleHTTP_ConcurrentPublishSerialized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")
	handler := newPublishHTTPHandler(t, appDB)

	codes := make([]int, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			codes[i] = invokePublish(handler, forSaleID.String(), &seller).Code
		}(i)
	}
	close(start)
	wg.Wait()

	statuses := map[int]int{}
	for _, code := range codes {
		statuses[code]++
	}
	require.Equal(t, 1, statuses[http.StatusOK], "exactly one publish must win: %v", codes)
	require.Equal(t, 1, statuses[http.StatusConflict], "the loser must be a conflict: %v", codes)
	require.Equal(t, 1, publishOutboxCount(t, ctx, tdb, forSaleID))
	requireListingVisibility(t, ctx, tdb, forSaleID, "public")
}

// TestPublishForSaleHTTP_ConcurrentPublishAndWithdrawSerialize proves concurrent
// publish and withdraw writers serialize on the persisted row lock and leave a
// valid end state: withdraw always lands (it starts from active), while publish
// succeeds only when it wins the lock first. Either way the final listing is
// withdrawn and hidden, with at most one published event.
func TestPublishForSaleHTTP_ConcurrentPublishAndWithdrawSerialize(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")
	handler := newPublishHTTPHandler(t, appDB)

	start := make(chan struct{})
	publishCh := make(chan int, 1)
	withdrawCh := make(chan int, 1)
	go func() {
		<-start
		publishCh <- invokePublish(handler, forSaleID.String(), &seller).Code
	}()
	go func() {
		<-start
		withdrawCh <- invokeWithdraw(handler, forSaleID.String(), &seller).Code
	}()
	close(start)
	publishCode, withdrawCode := <-publishCh, <-withdrawCh
	require.Equal(t, http.StatusOK, withdrawCode, "withdraw from active must land")
	require.Contains(t, []int{http.StatusOK, http.StatusConflict}, publishCode,
		"publish succeeds only when it wins the row lock first")

	// Either order leaves a withdrawn listing with matching discoverability.
	// A winning publish clears the private recipient; otherwise it is preserved.
	wantVisibility := "private"
	var wantRecipient *uuid.UUID = &buyer
	wantEvents := 0
	if publishCode == http.StatusOK {
		wantVisibility = "public"
		wantRecipient = nil
		wantEvents = 1
	}
	requireListingState(t, ctx, tdb, forSaleID, wantVisibility, wantRecipient, "withdrawn")
	require.Equal(t, wantEvents, publishOutboxCount(t, ctx, tdb, forSaleID))
	require.False(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID),
		"withdrawn listing remains excluded by the normal discovery predicate")
}

// TestPublishForSaleHTTP_PublishRequiresActiveLifecycle locks the GEO-2.2A
// market-entry rule: only an ACTIVE listing may be published. Sold and
// withdrawn listings are rejected as conflicts; withdrawn listings return to
// the market exclusively through the relist path (see relist tests below).
func TestPublishForSaleHTTP_PublishRequiresActiveLifecycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	handler := newPublishHTTPHandler(t, appDB)
	for _, tc := range []struct {
		status   string
		quantity int
		wantCode int
	}{
		{status: "active", quantity: 3, wantCode: http.StatusOK},
		{status: "active", quantity: 0, wantCode: http.StatusOK},
		{status: "sold", quantity: 0, wantCode: http.StatusConflict},
		{status: "withdrawn", quantity: 3, wantCode: http.StatusConflict},
		{status: "deferred", quantity: 3, wantCode: http.StatusConflict},
	} {
		forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", tc.status)
		if tc.quantity == 0 {
			_, err := tdb.Pool().Exec(ctx, `UPDATE for_sales SET quantity_available = 0 WHERE id = $1`, forSaleID)
			require.NoError(t, err)
		}
		w := invokePublish(handler, forSaleID.String(), &seller)
		require.Equal(t, tc.wantCode, w.Code, "publish status=%s: %s", tc.status, w.Body.String())
		if tc.wantCode == http.StatusOK {
			requireListingState(t, ctx, tdb, forSaleID, "public", nil, tc.status)
		} else {
			// Rejected publish changes nothing.
			requireListingVisibility(t, ctx, tdb, forSaleID, "private")
		}
	}
}

// TestPublishForSaleHTTP_PublishedListingStillLifecycleBound proves the
// canonical publish path does not move lifecycle boundaries: once public,
// the ordinary withdrawal path still works and marks the listing withdrawn.
func TestPublishForSaleHTTP_PublishedListingStillLifecycleBound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")
	handler := newPublishHTTPHandler(t, appDB)

	require.Equal(t, http.StatusOK, invokePublish(handler, forSaleID.String(), &seller).Code)
	require.True(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID))

	// Withdraw through the existing canonical route/handler path.
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/for-sale/"+forSaleID.String(), nil)
	c.Params = gin.Params{{Key: "id", Value: forSaleID.String()}}
	c.Set("user_id", seller)
	handler.DeleteForSale(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var status string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM for_sales WHERE id = $1`, forSaleID).Scan(&status))
	require.Equal(t, "withdrawn", status)
	require.False(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID))
}

// ── relist (withdrawn → active, same listing identity) ──────────────────────

// TestRelistForSaleHTTP_PublicWithdrawnRelistRestoresMarket proves the
// canonical relist: a withdrawn public listing returns to active with the
// SAME id, no duplicate row, restored discoverability, and exactly one
// market-entry event.
func TestRelistForSaleHTTP_PublicWithdrawnRelistRestoresMarket(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, productID := seedPublishListing(t, ctx, tdb, seller, buyer, "public", "active")
	handler := newPublishHTTPHandler(t, appDB)

	require.Equal(t, http.StatusOK, invokeWithdraw(handler, forSaleID.String(), &seller).Code)
	requireListingState(t, ctx, tdb, forSaleID, "public", nil, "withdrawn")
	require.False(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID),
		"withdrawn listing must be hidden from public discovery")

	w := invokeRelist(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// Same identity, no duplicate: exactly one row with this id, same product.
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM for_sales WHERE id = $1`, forSaleID).Scan(&count))
	require.Equal(t, 1, count, "relist must not create a duplicate listing")
	requireListingState(t, ctx, tdb, forSaleID, "public", nil, "active")
	var gotProduct uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT product_id FROM for_sales WHERE id = $1`, forSaleID).Scan(&gotProduct))
	require.Equal(t, productID, gotProduct)
	require.True(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID),
		"relisted listing must be discoverable again")
	require.Equal(t, 1, publishOutboxCount(t, ctx, tdb, forSaleID),
		"public relist emits exactly one market-entry event")
}

// TestRelistForSaleHTTP_PrivateWithdrawnRelistStaysPrivate proves relist
// preserves visibility: a withdrawn private listing returns to active without
// becoming public, emits no market-entry event, and stays undiscoverable.
func TestRelistForSaleHTTP_PrivateWithdrawnRelistStaysPrivate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "private", "active")
	handler := newPublishHTTPHandler(t, appDB)

	require.Equal(t, http.StatusOK, invokeWithdraw(handler, forSaleID.String(), &seller).Code)
	w := invokeRelist(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// Visibility AND recipient are preserved: relist restores market
	// availability without touching the private listing shape.
	requireListingState(t, ctx, tdb, forSaleID, "private", &buyer, "active")
	require.False(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID))
	require.Equal(t, 0, publishOutboxCount(t, ctx, tdb, forSaleID),
		"private relist is not a market entry and emits no published event")
}

// TestRelistForSaleHTTP_SoldCannotRelist proves sold listings are terminal
// for sellers: relist is rejected, state is unchanged, no event is emitted.
func TestRelistForSaleHTTP_SoldCannotRelist(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "public", "sold")
	handler := newPublishHTTPHandler(t, appDB)

	w := invokeRelist(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	requireListingState(t, ctx, tdb, forSaleID, "public", nil, "sold")
	require.Equal(t, 0, publishOutboxCount(t, ctx, tdb, forSaleID))
}

// TestRelistForSaleHTTP_ActiveCannotRelist proves relisting an already-active
// listing is a conflict, not a duplicate event.
func TestRelistForSaleHTTP_ActiveCannotRelist(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "public", "active")
	handler := newPublishHTTPHandler(t, appDB)

	w := invokeRelist(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	requireListingState(t, ctx, tdb, forSaleID, "public", nil, "active")
}

// TestRelistForSaleHTTP_RelistRequiresMarketAuthority proves relist enforces
// the canonical eligibility gate end-to-end: an expired-subscription seller is
// rejected while the listing stays withdrawn. Uses the real role checker so
// the verdict reflects the persisted subscription state.
func TestRelistForSaleHTTP_RelistRequiresMarketAuthority(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedExpiredSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "public", "withdrawn")
	handler := newPublishHTTPHandlerWithChecker(t, appDB, realRoleChecker(t, tdb))

	w := invokeRelist(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "MARKET_AUTHORITY_REQUIRED")
	requireListingState(t, ctx, tdb, forSaleID, "public", nil, "withdrawn")
	require.Equal(t, 0, publishOutboxCount(t, ctx, tdb, forSaleID))
}

// TestRelistForSaleHTTP_RelistRejectsNonOwnerAndBadIDs proves relist
// authorization and input validation: non-owners are forbidden, malformed IDs
// are bad requests, unknown IDs are not found.
func TestRelistForSaleHTTP_RelistRejectsNonOwnerAndBadIDs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	other := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "public", "withdrawn")
	handler := newPublishHTTPHandler(t, appDB)

	require.Equal(t, http.StatusForbidden, invokeRelist(handler, forSaleID.String(), &other).Code)
	require.Equal(t, http.StatusBadRequest, invokeRelist(handler, "not-a-uuid", &seller).Code)
	require.Equal(t, http.StatusNotFound, invokeRelist(handler, uuid.New().String(), &seller).Code)
	require.Equal(t, http.StatusUnauthorized, invokeRelist(handler, forSaleID.String(), nil).Code)
	requireListingState(t, ctx, tdb, forSaleID, "public", nil, "withdrawn")
}

// TestRelistForSaleHTTP_WithdrawnHiddenRelistedDiscoverable proves the
// discovery contract across the full withdraw → relist cycle, including that
// orders placed before withdrawal survive untouched as history.
func TestRelistForSaleHTTP_WithdrawnHiddenRelistedDiscoverable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "public", "active")
	handler := newPublishHTTPHandler(t, appDB)
	require.True(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID))

	orderID := seedPublishOrder(t, ctx, tdb, seller, buyer, forSaleID)

	require.Equal(t, http.StatusOK, invokeWithdraw(handler, forSaleID.String(), &seller).Code)
	require.False(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID),
		"withdrawn listing must vanish from public discovery")

	w := invokeRelist(handler, forSaleID.String(), &seller)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.True(t, listingIsPubliclyDiscoverable(t, appDB, forSaleID),
		"relisted listing must reappear in public discovery")

	// Historical order relationship is intact and still references the listing.
	var orderSource uuid.UUID
	var orderStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT source_id, status FROM orders WHERE id = $1`, orderID).Scan(&orderSource, &orderStatus))
	require.Equal(t, forSaleID, orderSource)
	require.Equal(t, "pending_payment", orderStatus)
}

// TestRelistForSaleHTTP_ConcurrentRelistSerialized proves concurrent relists
// serialize on the row lock: exactly one wins, the listing stays a single
// active row, and exactly one market-entry event is emitted.
func TestRelistForSaleHTTP_ConcurrentRelistSerialized(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedPublishSeller(t, ctx, tdb)
	buyer := seedPublishUser(t, ctx, tdb)
	forSaleID, _ := seedPublishListing(t, ctx, tdb, seller, buyer, "public", "withdrawn")
	handler := newPublishHTTPHandler(t, appDB)

	codes := make([]int, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			codes[i] = invokeRelist(handler, forSaleID.String(), &seller).Code
		}(i)
	}
	close(start)
	wg.Wait()

	statuses := map[int]int{}
	for _, code := range codes {
		statuses[code]++
	}
	require.Equal(t, 1, statuses[http.StatusOK], "exactly one relist must win: %v", codes)
	require.Equal(t, 1, statuses[http.StatusConflict], "the loser must be a conflict: %v", codes)
	requireListingState(t, ctx, tdb, forSaleID, "public", nil, "active")
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM for_sales WHERE id = $1`, forSaleID).Scan(&count))
	require.Equal(t, 1, count)
	require.Equal(t, 1, publishOutboxCount(t, ctx, tdb, forSaleID))
}

// ── assertions ────────────────────────────────────────────────────────────

func requireListingVisibility(t *testing.T, ctx context.Context, tdb *testdb.TestDB, id uuid.UUID, want string) {
	t.Helper()
	var got string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT visibility FROM for_sales WHERE id = $1`, id).Scan(&got))
	require.Equal(t, want, got)
}

func requireListingState(t *testing.T, ctx context.Context, tdb *testdb.TestDB, id uuid.UUID, visibility string, recipient *uuid.UUID, status string) {
	t.Helper()
	var gotVisibility, gotStatus string
	var gotRecipient *uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT visibility, recipient_buyer_id, status FROM for_sales WHERE id = $1`, id).
		Scan(&gotVisibility, &gotRecipient, &gotStatus))
	require.Equal(t, visibility, gotVisibility)
	if recipient == nil {
		require.Nil(t, gotRecipient)
	} else {
		require.NotNil(t, gotRecipient)
		require.Equal(t, *recipient, *gotRecipient)
	}
	require.Equal(t, status, gotStatus)
}

func listingIsPubliclyDiscoverable(t *testing.T, appDB *db.DB, id uuid.UUID) bool {
	t.Helper()
	ctx := context.Background()
	var found bool
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		rows, err := forsaleRepo.NewForSaleRepository().GetPublic(ctx, tx, 100, 0)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.ID == id {
				found = true
				return nil
			}
		}
		return nil
	}))
	return found
}

// inForSaleDocSource checks the canonical For Sale search document source
// (the periodic reconcile sweep's pager), which is the only indexing
// authority. A private row is absent; a published row is present.
func inForSaleDocSource(t *testing.T, appDB *db.DB, id uuid.UUID) bool {
	t.Helper()
	ctx := context.Background()
	var found bool
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		rows, err := searchES.ForSaleDocSourcePager(ctx, tx, uuid.Nil, 1000)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.ID == id {
				found = true
				return nil
			}
		}
		return nil
	}))
	return found
}
