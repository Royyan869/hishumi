//go:build integration

package http

// Focused handler runtime proof: AuctionHandler.PlaceBid maps a service-level
// KYC denial to HTTP 403 + KYC_REQUIRED (never generic 500).
//
// Unlike place_bid_kyc_contract_test.go (pure mapping function), this test
// drives the REAL handler: gin context -> binding -> WithTx -> AuctionService.
// PlaceBid with a denying KYC guard, asserting the wire contract end to end.
// No source-layout dependence: helpers may live anywhere in the file.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/response"
	socialRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// kycDenyingAccountStatus lets the bidder pass the account gate so the request
// reaches the KYC gate (the denial under test).
type kycDenyingAccountStatus struct{}

func (kycDenyingAccountStatus) EnsureActive(context.Context, uuid.UUID) error { return nil }
func (kycDenyingAccountStatus) GetStatus(context.Context, uuid.UUID) (string, error) {
	return "active", nil
}
func (kycDenyingAccountStatus) IsBanned(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

// kycDenyingRoleChecker grants the seller account authority so the request
// reaches the KYC gate instead of failing on seller authority.
type kycDenyingRoleChecker struct{}

func (kycDenyingRoleChecker) HasActiveSellerCapabilityTx(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return true, nil
}
func (kycDenyingRoleChecker) HasSellerActiveAuctionAuthorityTx(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return true, nil
}

// kycDenyingGuard models a bidder without approved global KYC: every
// verification lookup reports unverified without error.
type kycDenyingGuard struct{}

func (kycDenyingGuard) IsUserVerifiedTx(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return false, nil
}

func callPlaceBid(t *testing.T, h *AuctionHandler, auctionID uuid.UUID, bidderID uuid.UUID, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: auctionID.String()}}
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auctions/"+auctionID.String()+"/bid", bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", bidderID)
	h.PlaceBid(c)
	return w
}

func TestPlaceBidHandler_KYCDenial_Is403KYCRequired(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())

	seller := seedAuctionViewUser(t, ctx, tdb)
	bidder := seedAuctionViewUser(t, ctx, tdb)
	_, auctionID := seedAuctionViewListing(t, ctx, tdb, seller)

	outboxSvc := auctionApp.NewAuctionService(
		kycDenyingAccountStatus{},
		nil, nil, nil, nil, nil, nil,
		kycDenyingRoleChecker{},
		nil,
		zap.NewNop(),
	)
	outboxSvc.SetBidderKYCGuard(kycDenyingGuard{})
	// BLOCK ENFORCEMENT: canonical authority, exactly as production wires it
	// (no blocks in this fixture, so the KYC gate remains the denial under test).
	outboxSvc.SetBlockGuard(socialRepo.NewSocialRepository())
	outboxSvc.SetCommerceGovRepository(commercegovrepo.NewRepository())
	h := NewAuctionHandler(outboxSvc, nil, nil, database, zap.NewNop(), nil)

	// Rp1.500.000 crosses the Rp1.000.000 lifetime threshold, so the
	// unverified bidder must be denied with the canonical KYC contract.
	// Start price is Rp10.000 with Rp1.000 increment, auction is active with a
	// +1 day end, so amount/timing/minimum gates all pass and KYC is the
	// denial under test.
	w := callPlaceBid(t, h, auctionID, bidder, `{"amount": 1500000, "idempotency_key": "kyc-handler-1"}`)

	require.Equal(t, http.StatusForbidden, w.Code, "KYC denial must be 403, never generic 500")
	var resp response.Response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.NotNil(t, resp.Error)
	require.Equal(t, "KYC_REQUIRED", resp.Error.Code)
	require.Contains(t, resp.Error.Message, "Identity verification (KYC) is required before placing a bid.")
	require.NotEqual(t, "INTERNAL_SERVER_ERROR", resp.Error.Code)

	// The denied bid must leave no side effect: no bid row, auction untouched.
	var bidCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM auction_bids WHERE auction_id = $1`, auctionID).Scan(&bidCount))
	require.Equal(t, 0, bidCount, "denied bid must persist nothing")
	var currentBid *int64
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT current_bid FROM auctions WHERE id = $1`, auctionID).Scan(&currentBid))
	require.Nil(t, currentBid)
}
