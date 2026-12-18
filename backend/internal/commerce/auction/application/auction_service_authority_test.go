package application

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// auctionUpdateSpyRow simulates a row produced by joinedAuctionColumns
// (auction columns + canonical Product columns). Auction content
// (title, description, koi, preparation, media) is read from Product —
// never from the auctions table.
type auctionUpdateSpyRow struct {
	auction *entity.Auction
}

func (r auctionUpdateSpyRow) Scan(dest ...any) error {
	if len(dest) != 36 {
		return fmt.Errorf("expected 36 scan destinations, got %d", len(dest))
	}

	auction := r.auction
	var product productEntity.Product
	if auction.Product != nil {
		product = *auction.Product
	}

	*dest[0].(*uuid.UUID) = auction.ID
	*dest[1].(*uuid.UUID) = auction.SellerID
	*dest[2].(*uuid.UUID) = auction.ProductID
	*dest[3].(**uuid.UUID) = auction.OrderID
	*dest[4].(*int64) = auction.StartPrice
	*dest[5].(*int64) = auction.BidIncrement
	*dest[6].(**int64) = auction.BuyNowPrice
	*dest[7].(*time.Time) = auction.StartAt
	*dest[8].(*time.Time) = auction.EndAt
	*dest[9].(**int64) = auction.CurrentBid
	*dest[10].(**uuid.UUID) = auction.CurrentWinnerID
	*dest[11].(**time.Time) = auction.ShippingResolvedAt
	*dest[12].(*bool) = auction.SellerActionRequired
	*dest[13].(*bool) = auction.SellerQuoteProvided
	*dest[14].(*string) = string(auction.Status)
	*dest[15].(*time.Time) = auction.CreatedAt
	*dest[16].(*time.Time) = auction.UpdatedAt
	*dest[17].(*int64) = int64(auction.AntiSnipeExtensionTotal / time.Second)
	var settlementMethod *string
	if auction.SettlementMethod != "" {
		m := string(auction.SettlementMethod)
		settlementMethod = &m
	}
	*dest[18].(**string) = settlementMethod
	*dest[19].(*uuid.UUID) = product.ID
	*dest[20].(*uuid.UUID) = product.SellerID
	*dest[21].(*string) = product.Title
	*dest[22].(*string) = product.Description
	mediaJSON := json.RawMessage("[]")
	if len(product.MediaURLs) > 0 {
		mediaJSON, _ = json.Marshal(product.MediaURLs)
	}
	*dest[23].(*json.RawMessage) = mediaJSON
	*dest[24].(**uuid.UUID) = product.VarietyID
	*dest[25].(**string) = product.VarietyCustom
	*dest[26].(*string) = product.VarietyDisplayName
	*dest[27].(**int) = product.SizeCm
	*dest[28].(**int) = product.AgeMonths
	*dest[29].(**string) = product.Gender
	*dest[30].(**string) = product.Breeder
	*dest[31].(**string) = product.Bloodline
	certs := product.Certificates
	if certs == nil {
		certs = []string{}
	}
	*dest[32].(*[]string) = certs
	*dest[33].(*string) = product.PreparationTime
	*dest[34].(*time.Time) = product.CreatedAt
	*dest[35].(*time.Time) = product.UpdatedAt
	return nil
}

var _ pgx.Row = auctionUpdateSpyRow{}

type auctionUpdateSpyTx struct {
	row      pgx.Row
	execSQL  []string
	execArgs [][]any
}

func (t *auctionUpdateSpyTx) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return t.row
}

func (t *auctionUpdateSpyTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	t.execSQL = append(t.execSQL, sql)
	t.execArgs = append(t.execArgs, args)
	return pgconn.CommandTag{}, nil
}

func (t *auctionUpdateSpyTx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return nil, nil
}

func (t *auctionUpdateSpyTx) Commit(_ context.Context) error   { return nil }
func (t *auctionUpdateSpyTx) Rollback(_ context.Context) error { return nil }

var _ db.Tx = (*auctionUpdateSpyTx)(nil)

type auctionRoleCheckerStub struct {
	hasCapability bool
	err           error
	// accountAuthorityOverride, when non-nil, decouples the subscription-exempt
	// PlaceBid gate from the full market-authority verdict: it models a seller
	// whose subscription expired (hasCapability=false) but whose account and
	// profile are still valid (account gate=true) — the WS-AUCTION Q1 case.
	// Nil means "follow hasCapability".
	accountAuthorityOverride *bool
	// Call tracking for the REQUIRED-1 pin: the market verdict must come from
	// the caller's tx, never from a pool read. Counters are optional pointers
	// so existing literals stay zero-value usable.
	marketTxCalls  *int
	accountTxCalls *int
	poolCalls      *int
	gotMarketTx    *db.Tx
	gotAccountTx   *db.Tx
}

func (r auctionRoleCheckerStub) IsAdmin(context.Context, uuid.UUID) (bool, error)  { return false, nil }
func (r auctionRoleCheckerStub) IsSeller(context.Context, uuid.UUID) (bool, error) { return true, nil }
func (r auctionRoleCheckerStub) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	if r.poolCalls != nil {
		*r.poolCalls++
	}
	return r.hasCapability, r.err
}
func (r auctionRoleCheckerStub) HasActiveSellerCapabilityTx(_ context.Context, tx db.Tx, _ uuid.UUID) (bool, error) {
	if r.marketTxCalls != nil {
		*r.marketTxCalls++
	}
	if r.gotMarketTx != nil {
		*r.gotMarketTx = tx
	}
	return r.hasCapability, r.err
}
func (r auctionRoleCheckerStub) HasSellerActiveAuctionAuthorityTx(_ context.Context, tx db.Tx, _ uuid.UUID) (bool, error) {
	if r.accountTxCalls != nil {
		*r.accountTxCalls++
	}
	if r.gotAccountTx != nil {
		*r.gotAccountTx = tx
	}
	if r.accountAuthorityOverride != nil {
		return *r.accountAuthorityOverride, r.err
	}
	return r.hasCapability, r.err
}

var _ auth.RoleChecker = auctionRoleCheckerStub{}
var _ AuctionAuthorityChecker = auctionRoleCheckerStub{}

func newAuctionForUpdateAuthority(status entity.Status, sellerID uuid.UUID) *entity.Auction {
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	buyNow := int64(1_500_000)
	currentBid := int64(1_200_000)
	productID := uuid.New()
	return &entity.Auction{
		ID:                      uuid.New(),
		SellerID:                sellerID,
		ProductID:               productID,
		StartPrice:              1_000_000,
		BidIncrement:            100_000,
		BuyNowPrice:             &buyNow,
		StartAt:                 now.Add(2 * time.Hour),
		EndAt:                   now.Add(26 * time.Hour),
		CurrentBid:              &currentBid,
		Status:                  status,
		CreatedAt:               now,
		UpdatedAt:               now,
		AntiSnipeExtensionTotal: 0,
		Product: &productEntity.Product{
			ID:              productID,
			SellerID:        sellerID,
			Title:           "Kohaku 50cm",
			Description:     "Draft awal",
			PreparationTime: string(forsaleEntity.PreparationTime1To3Days),
		},
	}
}

// ValidateScheduleGates is the single market-entry gate for create and
// relist — there is no draft state and no separate schedule step anymore.
func TestValidateScheduleGates_ExpiredSellerIsDenied(t *testing.T) {
	sellerID := uuid.New()
	auction := newAuctionForUpdateAuthority(entity.StatusScheduled, sellerID)
	svc := newAuctionServiceForCreateTiming()
	svc.roleChecker = auctionRoleCheckerStub{hasCapability: false}

	err := svc.validateScheduleGates(context.Background(), nil, auction, sellerID)

	require.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	assert.Equal(t, entity.StatusScheduled, auction.Status)
}
