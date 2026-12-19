//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	configapp "github.com/hishumi/backend/internal/platform/config/application"
	configrepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/featureflag"
	"github.com/hishumi/backend/internal/platform/geography"
	contractapp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	contractentity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	deliveryapp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/delivery/infrastructure/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func createApprovedDeliveryContract(
	t *testing.T,
	tdb *testdb.TestDB,
	svc *contractapp.PromotionContractService,
	input contractapp.CreatePromotionInput,
) (*contractentity.Contract, error) {
	t.Helper()
	input.IdempotencyKey = uuid.New().String()
	res, err := svc.Submit(context.Background(), input)
	if err != nil {
		return nil, err
	}
	if res.Contract.Status != contractentity.StatusPendingReview {
		return res.Contract, nil
	}
	adminID := uuid.New()
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'admin')
	`, adminID, "fb-admin-"+adminID.String()[:8], adminID.String()+"@test.local")
	if err != nil {
		return nil, err
	}
	return svc.Approve(context.Background(), adminID, res.Contract.ID)
}

func TestCanonicalDeliveryGate_Disabled_IssueTicketFails(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	bootstrap := financeapp.NewSystemAccountBootstrapFromPgx(db.NewFromPool(tdb.Pool()))
	_, err := bootstrap.EnsureSystemAccounts(ctx)
	require.NoError(t, err)

	financeSvc := financeapp.NewFinanceService()
	cfgRepo := configrepo.NewPlatformConfigRepository()
	cfgSvc := configapp.NewConfigService(cfgRepo)
	deliveryRepo := deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(tdb.Pool()))

	contractSvc := contractapp.NewPromotionContractService(
		db.NewFromPool(tdb.Pool()),
		financeSvc,
		cfgSvc,
		featureflag.NewService(cfgRepo),
		allowAllGate{},
		deliveryRepo,
		geography.NewRepository(tdb.Pool()),
	)

	deliverySvc := deliveryapp.NewDeliveryService(
		db.NewFromPool(tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		deliveryRepo,
		financeSvc,
		featureflag.NewService(cfgRepo),
		&stubEligibility{preflightOperable: true, txBoundaryOperable: true},
	)

	// Seed the promotion config (test cleanup truncates platform_configs),
	// then explicitly disable delivery.
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO platform_configs (key, value_numeric, value_text, updated_by, updated_at)
		VALUES
			('promotion_cpm', 7500, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_min_daily_budget', 10000, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_delivery_enabled', NULL, 'enabled', NULL, EXTRACT(epoch FROM now())::bigint)
		ON CONFLICT (key) DO UPDATE
			SET value_numeric = EXCLUDED.value_numeric,
			    value_text = EXCLUDED.value_text,
			    updated_at = EXTRACT(epoch FROM now())::bigint
	`)
	require.NoError(t, err)

	sellerID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
	`, sellerID, "fb-test-"+sellerID.String()[:8], sellerID.String()+"@test.local")
	require.NoError(t, err)

	seedPromotionCredit(t, tdb, sellerID, 500000)

	targetID := uuid.New()
	viewerID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
	`, viewerID, "fb-viewer-"+viewerID.String()[:8], viewerID.String()+"@test.local")
	require.NoError(t, err)

	// Create contract
	contract, err := createApprovedDeliveryContract(t, tdb, contractSvc, contractapp.CreatePromotionInput{
		SellerID:     sellerID,
		Kind:         contractentity.KindInternal,
		Targets:      []contractapp.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 100_000,
		DurationDays: 1,
		Nationwide:   true,
	})
	require.NoError(t, err)

	// Disablement is a delivery gate; the contract was created while enabled.
	_, err = tdb.Pool().Exec(ctx, `UPDATE platform_configs SET value_text = 'disabled' WHERE key = 'promotion_delivery_enabled'`)
	require.NoError(t, err)

	_, err = deliverySvc.IssueTicket(ctx, deliveryapp.IssueTicketInput{
		ContractID: contract.ID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   targetID,
		ViewerID:   viewerID,
		Surface:    deliveryapp.SurfaceFeed,
		Placement:  deliveryapp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, deliveryapp.ErrDeliveryDisabled)

	// Assert no ticket created
	var count int
	err = tdb.Pool().QueryRow(ctx, "SELECT count(*) FROM promotion_delivery_tickets").Scan(&count)
	require.NoError(t, err)
	require.Equal(t, 0, count)
}

func TestCanonicalDeliveryGate_Disabled_QualifyTicketFails(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	bootstrap := financeapp.NewSystemAccountBootstrapFromPgx(db.NewFromPool(tdb.Pool()))
	_, err := bootstrap.EnsureSystemAccounts(ctx)
	require.NoError(t, err)

	financeSvc := financeapp.NewFinanceService()
	cfgRepo := configrepo.NewPlatformConfigRepository()
	cfgSvc := configapp.NewConfigService(cfgRepo)
	deliveryRepo := deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(tdb.Pool()))

	contractSvc := contractapp.NewPromotionContractService(
		db.NewFromPool(tdb.Pool()),
		financeSvc,
		cfgSvc,
		featureflag.NewService(cfgRepo),
		allowAllGate{},
		deliveryRepo,
		geography.NewRepository(tdb.Pool()),
	)

	deliverySvc := deliveryapp.NewDeliveryService(
		db.NewFromPool(tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		deliveryRepo,
		financeSvc,
		featureflag.NewService(cfgRepo),
		&stubEligibility{preflightOperable: true, txBoundaryOperable: true},
	)

	sellerID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
	`, sellerID, "fb-test-"+sellerID.String()[:8], sellerID.String()+"@test.local")
	require.NoError(t, err)

	seedPromotionCredit(t, tdb, sellerID, 500000)

	targetID := uuid.New()
	viewerID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
	`, viewerID, "fb-viewer-"+viewerID.String()[:8], viewerID.String()+"@test.local")
	require.NoError(t, err)

	// Ensure delivery is enabled so we can issue a ticket (in-flight ticket)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO platform_configs (key, value_numeric, value_text, updated_by, updated_at)
		VALUES
			('promotion_cpm', 7500, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_min_daily_budget', 10000, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_delivery_enabled', NULL, 'enabled', NULL, EXTRACT(epoch FROM now())::bigint)
		ON CONFLICT (key) DO UPDATE
			SET value_numeric = EXCLUDED.value_numeric,
			    value_text = EXCLUDED.value_text,
			    updated_at = EXTRACT(epoch FROM now())::bigint
	`)
	require.NoError(t, err)

	// Create contract
	contract, err := createApprovedDeliveryContract(t, tdb, contractSvc, contractapp.CreatePromotionInput{
		SellerID:     sellerID,
		Kind:         contractentity.KindInternal,
		Targets:      []contractapp.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 100_000,
		DurationDays: 1,
		Nationwide:   true,
	})
	require.NoError(t, err)

	ticket, err := deliverySvc.IssueTicket(ctx, deliveryapp.IssueTicketInput{
		ContractID: contract.ID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   targetID,
		ViewerID:   viewerID,
		Surface:    deliveryapp.SurfaceFeed,
		Placement:  deliveryapp.PlacementFeedSlot1,
	})
	require.NoError(t, err)

	// Now DISABLE delivery
	_, err = tdb.Pool().Exec(ctx, `UPDATE platform_configs SET value_text = 'disabled' WHERE key = 'promotion_delivery_enabled'`)
	require.NoError(t, err)

	// Attempt qualification of the in-flight ticket
	_, _, err = deliverySvc.RecordQualifiedView(ctx, deliveryapp.RecordQualifiedViewInput{
		TicketID:           ticket.ID,
		ViewerID:           viewerID,
		EvidenceID:         uuid.New(),
		MinVisibleFraction: 0.8,
		ContinuousMS:       1200,
		SampleCount:        5,
	})
	require.ErrorIs(t, err, deliveryapp.ErrDeliveryDisabled)

	// Assert no qualified impression created
	var count int
	err = tdb.Pool().QueryRow(ctx, "SELECT count(*) FROM promotion_qualified_impressions").Scan(&count)
	require.NoError(t, err)
	require.Equal(t, 0, count)
}

// TestCanonicalDeliveryGate_MissingConfig_QualifyTicketReturnsControlledError
// proves a config read failure on the qualification path fails closed with a
// controlled error, never a panic.
func TestCanonicalDeliveryGate_MissingConfig_QualifyTicketReturnsControlledError(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	bootstrap := financeapp.NewSystemAccountBootstrapFromPgx(db.NewFromPool(tdb.Pool()))
	_, err := bootstrap.EnsureSystemAccounts(ctx)
	require.NoError(t, err)

	financeSvc := financeapp.NewFinanceService()
	cfgRepo := configrepo.NewPlatformConfigRepository()
	cfgSvc := configapp.NewConfigService(cfgRepo)
	deliveryRepo := deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(tdb.Pool()))

	contractSvc := contractapp.NewPromotionContractService(
		db.NewFromPool(tdb.Pool()),
		financeSvc,
		cfgSvc,
		featureflag.NewService(cfgRepo),
		allowAllGate{},
		deliveryRepo,
		geography.NewRepository(tdb.Pool()),
	)

	deliverySvc := deliveryapp.NewDeliveryService(
		db.NewFromPool(tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		deliveryRepo,
		financeSvc,
		featureflag.NewService(cfgRepo),
		&stubEligibility{preflightOperable: true, txBoundaryOperable: true},
	)

	// Enable delivery so a ticket can be issued.
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO platform_configs (key, value_numeric, value_text, updated_by, updated_at)
		VALUES
			('promotion_cpm', 7500, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_min_daily_budget', 10000, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_delivery_enabled', NULL, 'enabled', NULL, EXTRACT(epoch FROM now())::bigint)
		ON CONFLICT (key) DO UPDATE
			SET value_numeric = EXCLUDED.value_numeric,
			    value_text = EXCLUDED.value_text,
			    updated_at = EXTRACT(epoch FROM now())::bigint
	`)
	require.NoError(t, err)

	sellerID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
	`, sellerID, "fb-test-"+sellerID.String()[:8], sellerID.String()+"@test.local")
	require.NoError(t, err)

	seedPromotionCredit(t, tdb, sellerID, 500000)

	targetID := uuid.New()
	viewerID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
	`, viewerID, "fb-viewer-"+viewerID.String()[:8], viewerID.String()+"@test.local")
	require.NoError(t, err)

	contract, err := createApprovedDeliveryContract(t, tdb, contractSvc, contractapp.CreatePromotionInput{
		SellerID:     sellerID,
		Kind:         contractentity.KindInternal,
		Targets:      []contractapp.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 100_000,
		DurationDays: 1,
		Nationwide:   true,
	})
	require.NoError(t, err)

	ticket, err := deliverySvc.IssueTicket(ctx, deliveryapp.IssueTicketInput{
		ContractID: contract.ID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   targetID,
		ViewerID:   viewerID,
		Surface:    deliveryapp.SurfaceFeed,
		Placement:  deliveryapp.PlacementFeedSlot1,
	})
	require.NoError(t, err)

	// Remove the delivery gate row entirely.
	_, err = tdb.Pool().Exec(ctx, `DELETE FROM platform_configs WHERE key = 'promotion_delivery_enabled'`)
	require.NoError(t, err)

	var qualifyErr error
	require.NotPanics(t, func() {
		_, _, qualifyErr = deliverySvc.RecordQualifiedView(ctx, deliveryapp.RecordQualifiedViewInput{
			TicketID:           ticket.ID,
			ViewerID:           viewerID,
			EvidenceID:         uuid.New(),
			MinVisibleFraction: 0.8,
			ContinuousMS:       1200,
			SampleCount:        5,
		})
	})
	require.Error(t, qualifyErr)

	var count int
	err = tdb.Pool().QueryRow(ctx, "SELECT count(*) FROM promotion_qualified_impressions").Scan(&count)
	require.NoError(t, err)
	require.Equal(t, 0, count)
}
