//go:build integration

package commercepromotion_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	ledgerRepoImpl "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	configapp "github.com/hishumi/backend/internal/platform/config/application"
	configrepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/featureflag"
	"github.com/hishumi/backend/internal/platform/geography"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	promoApp "github.com/hishumi/backend/internal/pricing/promotion/application"
	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	contractEntity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/delivery/infrastructure/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// COMMERCE PLACEMENT PARITY
//
// Proves the SAME canonical pipeline bills on both Commerce placements:
//
//	Delivery Ticket (surface=marketplace, placement=<tab>)
//	    â†’ Qualified Impression (evidence 50% / 1000ms / 2 samples)
//	    â†’ PROMOTION_ALLOCATION â†’ PLATFORM_REVENUE charge
//
// and that the QVI evidence CHECK admits both placements (migration 000203).
// No second delivery or billing path is introduced.
// ============================================================================

type allowAllGate struct{}

func (allowAllGate) EnsureCanPromote(context.Context, db.Tx, uuid.UUID) error { return nil }

type harness struct {
	tdb     *testdb.TestDB
	svc     *contractApp.PromotionContractService
	deliver *deliveryApp.DeliveryService
	measure *deliveryApp.DeliveryMeasurementService
	finance *financeapp.FinanceService
	config  *configapp.ConfigService
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	bootstrap := financeapp.NewSystemAccountBootstrapFromPgx(db.NewFromPool(tdb.Pool()))
	_, err := bootstrap.EnsureSystemAccounts(ctx)
	require.NoError(t, err)

	financeSvc := financeapp.NewFinanceService()
	cfgSvc := configapp.NewConfigService(configrepo.NewPlatformConfigRepository())
	svc := contractApp.NewPromotionContractService(
		db.NewFromPool(tdb.Pool()),
		financeSvc,
		cfgSvc,
		featureflag.NewService(configrepo.NewPlatformConfigRepository()),
		allowAllGate{},
		deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(tdb.Pool())),
		geography.NewRepository(tdb.Pool()),
	)
	deliver := deliveryApp.NewDeliveryService(
		db.NewFromPool(tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(tdb.Pool())),
		financeSvc,
		featureflag.NewService(configrepo.NewPlatformConfigRepository()),
		promoApp.NewOperabilityCheckerImpl(db.NewFromPool(tdb.Pool())),
	)
	// Production wires the geography repository (dependencies.go). Without it
	// the delivery authority skips geographic eligibility entirely, so the
	// harness must wire it too or geo tests would pass vacuously.
	deliver.SetGeographyRepository(contractRepoImpl.NewContractGeographyRepository())

	measure := deliveryApp.NewDeliveryMeasurementService(
		db.NewFromPool(tdb.Pool()),
		deliveryRepoImpl.NewMeasurementRepository(),
		outboxRepo.NewOutboxRepository(db.NewFromPool(tdb.Pool())),
	)

	return &harness{tdb: tdb, svc: svc, deliver: deliver, measure: measure, finance: financeSvc, config: cfgSvc}
}

func (h *harness) seedEnabledConfig(t *testing.T) {
	t.Helper()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO platform_configs (key, value_numeric, value_text, updated_by, updated_at)
		VALUES
			('promotion_cpm', 7500, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_min_daily_budget', 10000, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_delivery_enabled', NULL, 'enabled', NULL, EXTRACT(epoch FROM now())::bigint)
		ON CONFLICT (key) DO UPDATE
			SET value_numeric = EXCLUDED.value_numeric,
			    value_text = EXCLUDED.value_text
	`)
	require.NoError(t, err)
}

func (h *harness) newUser(t *testing.T) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', now(), now(), 'user')
	`, id, "fb-"+id.String()[:8], id.String()+"@test.local")
	require.NoError(t, err)
	return id
}

// newSeller creates a user with a live seller capability: an active
// subscription inside its validity interval AND a seller profile. The canonical
// operability checker verifies both before any ticket may be issued or charged.
func (h *harness) newSeller(t *testing.T) uuid.UUID {
	t.Helper()
	seller := h.newUser(t)
	ctx := context.Background()

	_, err := h.tdb.Pool().Exec(ctx, `
		INSERT INTO seller_profiles (user_id, store_name, created_at, updated_at)
		VALUES ($1, $2, now(), now())
	`, seller, "Store "+seller.String()[:8])
	require.NoError(t, err)

	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO seller_subscriptions
			(id, user_id, status, started_at, expires_at, duration_days, amount_paid, currency, payment_id, created_at, updated_at)
		VALUES ($1, $2, 'active', now() - interval '1 day', now() + interval '30 days', 30, 0, 'IDR', $3, now(), now())
	`, uuid.New(), seller, uuid.New())
	require.NoError(t, err)
	return seller
}

// seedForSale creates a product + active/public/in-stock for_sale.
func (h *harness) seedForSale(t *testing.T, seller uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	productID := uuid.New()
	_, err := h.tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at)
		VALUES ($1, $2, 'Koi', 'Test koi', '["https://cdn.test/a.jpg"]', 'Kohaku', 'unknown', '1_3_days', now(), now())
	`, productID, seller)
	require.NoError(t, err)

	forSaleID := uuid.New()
	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO for_sales (id, seller_id, product_id, status, quantity_available, price_per_unit, created_at, updated_at, inventory_model)
		VALUES ($1, $2, $3, 'active', 10, 5000, now(), now(), 'inventory')
	`, forSaleID, seller, productID)
	require.NoError(t, err)
	return forSaleID
}

// seedAuction creates a product + active auction.
func (h *harness) seedAuction(t *testing.T, seller uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	productID := uuid.New()
	_, err := h.tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at)
		VALUES ($1, $2, 'Koi Auction', 'Test auction koi', '["https://cdn.test/b.jpg"]', 'Kohaku', 'unknown', '1_3_days', now(), now())
	`, productID, seller)
	require.NoError(t, err)

	auctionID := uuid.New()
	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO auctions (id, seller_id, product_id, status, start_price, bid_increment, start_at, end_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', 10000, 1000, now() - interval '1 hour', now() + interval '1 day', now(), now())
	`, auctionID, seller, productID)
	require.NoError(t, err)
	return auctionID
}

// seedCredit gives the seller a balanced PROMOTION_CREDIT opening balance so a
// fully credit-funded contract activates immediately (test-only seeding; real
// credit only ever comes from a released allocation).
func (h *harness) seedCredit(t *testing.T, seller uuid.UUID, amount int64) {
	t.Helper()
	ledger := ledgerRepoImpl.NewLedgerRepository()
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		bankID, err := ledger.GetSystemAccountID(context.Background(), tx, finance.AccountBankSettlement)
		if err != nil {
			return err
		}
		creditID, err := ledger.GetOrCreateUserAccount(context.Background(), tx, finance.AccountPromotionCredit, seller)
		if err != nil {
			return err
		}
		_, _, err = ledger.CreateTransaction(context.Background(), tx,
			"test_credit_"+uuid.New().String(), "test_promotion_credit", uuid.New(), nil, nil,
			[]ledgerepo.Entry{
				{AccountID: bankID, Amount: money.New(amount)},
				{AccountID: creditID, Amount: money.New(-amount)},
			})
		return err
	}))
}

func (h *harness) allocationBalance(t *testing.T, contractID uuid.UUID) int64 {
	t.Helper()
	var bal int64
	err := h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COALESCE(balance, 0) FROM financial_accounts
		WHERE account_type = $1 AND holder_id = $2
	`, finance.AccountPromotionAllocation, contractID).Scan(&bal)
	if err != nil {
		return 0
	}
	return bal
}

func (h *harness) qviCount(t *testing.T, contractID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM promotion_qualified_impressions WHERE contract_id = $1`, contractID).Scan(&n))
	return n
}

// backdateWindow shifts the contract's delivery window into the past by
// secondsAgo seconds, so the pacing envelope has legitimate elapsed time. It
// does NOT bypass pacing: the same arithmetic still decides.
func (h *harness) backdateWindow(t *testing.T, contractID uuid.UUID, secondsAgo int) {
	t.Helper()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		UPDATE promotion_contracts
		SET planned_start = planned_start - make_interval(secs => $2),
		    planned_finish = planned_finish - make_interval(secs => $2)
		WHERE id = $1
	`, contractID, secondsAgo)
	require.NoError(t, err)
}

func (h *harness) ticketPlacement(t *testing.T, ticketID uuid.UUID) (surface, placement string) {
	t.Helper()
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT surface, placement FROM promotion_delivery_tickets WHERE id = $1`, ticketID).Scan(&surface, &placement))
	return
}

// activeContract creates a fully credit-funded, immediately active contract.
func (h *harness) activeContract(
	t *testing.T,
	seller, target uuid.UUID,
	kind contractEntity.Kind,
	targetType string,
) *contractEntity.Contract {
	t.Helper()
	if kind == contractEntity.KindExternal {
		// External fixture: one campaign-owned creative. The passed target id is
		// reused as the creative id so existing placement assertions can issue a
		// ticket against the same identifier.
		contractID := uuid.New()
		allocationID := uuid.New()
		_, err := h.tdb.Pool().Exec(context.Background(), `
			INSERT INTO financial_accounts (id, user_id, account_type, balance, currency, name, is_active, holder_type, holder_id, created_at, updated_at)
			VALUES ($1, $2, 'PROMOTION_ALLOCATION', 30000, 'IDR', 'Promotion Allocation', true, 'promotion', $3, NOW(), NOW())
		`, allocationID, seller, contractID)
		require.NoError(t, err)
		_, err = h.tdb.Pool().Exec(context.Background(), `
			INSERT INTO promotion_contracts (
				id, seller_id, kind, status, budget_rupiah, cpm_rupiah, duration_days,
				credit_applied_rupiah, amount_due_rupiah, funding_expires_at,
				planned_start, planned_finish, allocation_account_id,
				submitted_at, approved_at, reviewed_at, approval_source,
				created_at, updated_at
			) VALUES ($1,$2,'external','active',30000,7500,3,30000,0,NOW()+INTERVAL '24 hours',
				NOW(), NOW()+INTERVAL '3 days', $3, NOW(), NOW(), NOW(), 'legacy_implicit', NOW(), NOW())
		`, contractID, seller, allocationID)
		require.NoError(t, err)
		_, err = h.tdb.Pool().Exec(context.Background(), `
			INSERT INTO promotion_contract_creatives (
				id, contract_id, object_name, headline, description, cta_type,
				destination_url, normalized_destination_url, content_hash, status, created_at, updated_at
			) VALUES ($1,$2,'Promoted Creative','Promoted Creative','Fixture creative','LEGACY_UNSPECIFIED',
				'https://example.test','https://example.test','fixture-hash','active',NOW(),NOW())
		`, target, contractID)
		require.NoError(t, err)
		assetID := uuid.New()
		_, err = h.tdb.Pool().Exec(context.Background(), `
			INSERT INTO promotion_creative_media_assets (id, owner_user_id, media_type, storage_key, url, origin, created_at)
			VALUES ($1,$2,'image',$3,'https://cdn.test/fixture.jpg','upload',NOW())
		`, assetID, seller, "images/commerce/fixture-"+target.String()+".jpg")
		require.NoError(t, err)
		_, err = h.tdb.Pool().Exec(context.Background(), `
			INSERT INTO promotion_contract_creative_media (id, creative_id, asset_id, sort_order, created_at)
			VALUES ($1,$2,$3,0,NOW())
		`, uuid.New(), target, assetID)
		require.NoError(t, err)
		c, err := h.svc.Get(context.Background(), seller, contractID)
		require.NoError(t, err)
		return c
	}

	res, err := h.svc.Submit(context.Background(), contractApp.CreatePromotionInput{
		SellerID:       seller,
		Kind:           kind,
		BudgetRupiah:   30_000,
		DurationDays:   3,
		Nationwide:     true,
		Targets:        []contractApp.PromotionTargetInput{{TargetType: targetType, TargetID: target}},
		IdempotencyKey: uuid.New().String(),
	})
	require.NoError(t, err)
	adminID := uuid.New()
	_, err = h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'admin')
	`, adminID, "fb-admin-"+adminID.String()[:8], adminID.String()+"@test.local")
	require.NoError(t, err)
	c, err := h.svc.Approve(context.Background(), adminID, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, contractEntity.StatusActive, c.Status)
	return c
}

// issueTicket issues a Commerce ticket on the requested placement.
func (h *harness) issueTicket(
	t *testing.T,
	contractID, target, viewer uuid.UUID,
	placement string,
	targetType promoentity.TargetType,
) (uuid.UUID, error) {
	t.Helper()
	ticket, err := h.deliver.IssueTicket(context.Background(), deliveryApp.IssueTicketInput{
		ContractID: contractID,
		TargetType: targetType,
		TargetID:   target,
		ViewerID:   viewer,
		Surface:    deliveryApp.SurfaceMarketplace,
		Placement:  placement,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return ticket.ID, nil
}

// qualify issues a ticket on the requested placement, backdates it (so the
// server-observed minimum ticket age is satisfied without slowing the test), and
// records one Qualified Impression.
func (h *harness) qualify(
	t *testing.T,
	contractID, target, viewer uuid.UUID,
	placement string,
	targetType promoentity.TargetType,
) (uuid.UUID, error) {
	t.Helper()
	ticketID, err := h.issueTicket(t, contractID, target, viewer, placement, targetType)
	if err != nil {
		return uuid.Nil, err
	}
	_, err = h.tdb.Pool().Exec(context.Background(), `
		UPDATE promotion_delivery_tickets SET issued_at = now() - interval '5 seconds' WHERE id = $1
	`, ticketID)
	require.NoError(t, err)

	_, _, qviErr := h.deliver.RecordQualifiedView(context.Background(), deliveryApp.RecordQualifiedViewInput{
		TicketID:           ticketID,
		ViewerID:           viewer,
		EvidenceID:         uuid.New(),
		MinVisibleFraction: 0.9,
		ContinuousMS:       2000,
		SampleCount:        5,
	})
	if qviErr != nil {
		return uuid.Nil, qviErr
	}
	return ticketID, nil
}
