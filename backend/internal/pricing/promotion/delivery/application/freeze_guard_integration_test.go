//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	financeapp "github.com/hishumi/backend/internal/finance/application"
	configapp "github.com/hishumi/backend/internal/platform/config/application"
	configrepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	contractapp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	contractentity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
	deliveryapp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/delivery/infrastructure/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestCutoverFreeze_IssueTicketAndQualifyRejected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	bootstrap := financeapp.NewSystemAccountBootstrapFromPgx(db.NewFromPool(tdb.Pool()))
	_, err := bootstrap.EnsureSystemAccounts(ctx)
	require.NoError(t, err)

	financeSvc := financeapp.NewFinanceService()
	cfgSvc := configapp.NewConfigService(configrepo.NewPlatformConfigRepository())
	deliveryRepo := deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(tdb.Pool()))

	contractSvc := contractapp.NewPromotionContractService(
		db.NewFromPool(tdb.Pool()),
		financeSvc,
		cfgSvc,
		allowAllGate{},
		deliveryRepo,
	)
	deliverySvc := deliveryapp.NewDeliveryService(
		db.NewFromPool(tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		deliveryRepo,
		financeSvc,
		cfgSvc,
		&stubEligibility{preflightOperable: true, txBoundaryOperable: true},
	)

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

	viewerID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
	`, viewerID, "fb-viewer-"+viewerID.String()[:8], viewerID.String()+"@test.local")
	require.NoError(t, err)

	// Full-credit approval activates immediately.
	contract, err := createApprovedDeliveryContract(t, tdb, contractSvc, contractapp.CreatePromotionInput{
		SellerID:     sellerID,
		Kind:         contractentity.KindInternal,
		Targets:      []contractapp.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 100_000,
		DurationDays: 1,
		Nationwide:   true,
	})
	require.NoError(t, err)
	require.Equal(t, contractentity.StatusActive, contract.Status)

	targetID := uuid.New()
	ticket, err := deliverySvc.IssueTicket(ctx, deliveryapp.IssueTicketInput{
		ContractID: contract.ID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   targetID,
		ViewerID:   viewerID,
		Surface:    deliveryapp.SurfaceFeed,
		Placement:  deliveryapp.PlacementFeedSlot1,
	})
	require.NoError(t, err)

	_, err = tdb.Pool().Exec(ctx,
		`UPDATE public.promotion_cutover_freeze SET frozen = true, generation = generation + 1, frozen_at = clock_timestamp(), reason = 'delivery freeze proof', updated_at = clock_timestamp() WHERE id = 1`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = tdb.Pool().Exec(context.Background(),
			`UPDATE public.promotion_cutover_freeze SET frozen = false, frozen_at = NULL, updated_at = clock_timestamp() WHERE id = 1`)
	})

	_, err = deliverySvc.IssueTicket(ctx, deliveryapp.IssueTicketInput{
		ContractID: contract.ID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   uuid.New(),
		ViewerID:   viewerID,
		Surface:    deliveryapp.SurfaceFeed,
		Placement:  deliveryapp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, cutover.ErrPromotionFrozen)

	measureSvc := deliveryapp.NewDeliveryMeasurementService(
		db.NewFromPool(tdb.Pool()),
		deliveryRepoImpl.NewMeasurementRepository(),
	)

	_, _, err = deliverySvc.RecordQualifiedView(ctx, deliveryapp.RecordQualifiedViewInput{
		TicketID:           ticket.ID,
		ViewerID:           viewerID,
		EvidenceID:         uuid.New(),
		MinVisibleFraction: 0.8,
		ContinuousMS:       1200,
		SampleCount:        5,
	})
	require.ErrorIs(t, err, cutover.ErrPromotionFrozen)

	_, err = measureSvc.RecordIncluded(ctx, []deliveryapp.DeliveryInclusion{{
		ContractID: contract.ID,
		TargetType: string(promoentity.TargetTypeForSale),
		TargetID:   uuid.New(),
		ViewerID:   viewerID,
	}})
	require.ErrorIs(t, err, cutover.ErrPromotionFrozen)

	// No ticket beyond the pre-freeze one, no QVI, no charge ledger.
	var tickets, qvis, charges int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM promotion_delivery_tickets`).Scan(&tickets))
	require.Equal(t, 1, tickets)
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM promotion_qualified_impressions`).Scan(&qvis))
	require.Equal(t, 0, qvis)
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key LIKE 'promotion_qi_%'`).Scan(&charges))
	require.Equal(t, 0, charges)
}
