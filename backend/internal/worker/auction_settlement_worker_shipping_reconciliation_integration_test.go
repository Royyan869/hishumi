//go:build integration

package worker

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	addressRepo "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/testdb"
)

// TestAuctionSettlementWorker_ReconcilesLatestShippingCoverage proves the
// Owner decision: if the latest normal shipping configuration covers the
// winner's current primary address, the seller must not be classified as
// shipping-default for failing to create a quote.
func TestAuctionSettlementWorker_ReconcilesLatestShippingCoverage(t *testing.T) {
	for _, tc := range []struct {
		name       string
		covered    bool
		wantSeller bool
		wantBuyer  bool
	}{
		{name: "latest coverage covers winner", covered: true, wantSeller: false, wantBuyer: true},
		{name: "latest coverage still uncovered", covered: false, wantSeller: true, wantBuyer: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tdb, cleanup := testdb.SetupDB(t)
			defer cleanup()
			ctx := context.Background()
			pool := tdb.Pool()

			dbWrap, sellerID, buyerID, auctionID := seedSettlementAuctionFixture(t, ctx, tdb)

			var productID uuid.UUID
			require.NoError(t, pool.QueryRow(ctx, `SELECT product_id FROM auctions WHERE id=$1`, auctionID).Scan(&productID))

			// Winner has a usable primary shipping address in province 31.
			// Geography values come from the canonical master (31 → 3171 → 317101 → 3171011001).
			// notes is a Go string in the domain, so the app never writes NULL.
			_, err := pool.Exec(ctx, `
				INSERT INTO addresses (
					id, user_id, nickname, province_id, province_name, city_id, city_name,
					district_id, district_name, village_id, village_name, street_address,
					postal_code, notes, is_primary, is_available_for_checkout
				) VALUES ($1,$2,'Home','31','Daerah Khusus Ibukota Jakarta','3171','Kota Administrasi Jakarta Pusat',
					'317101','Gambir','3171011001','Gambir','Jl. Test','10110','',true,true)
			`, uuid.New(), buyerID)
			require.NoError(t, err)

			coverageProvince := "32"
			if tc.covered {
				coverageProvince = "31"
			}
			optionID := uuid.New()
			_, err = pool.Exec(ctx, `
				INSERT INTO shipping_options (id, seller_id, name, transport_type, is_active, created_at, updated_at)
				VALUES ($1,$2,'Kurir Uji','custom',true,NOW(),NOW())
			`, optionID, sellerID)
			require.NoError(t, err)
			_, err = pool.Exec(ctx, `
				INSERT INTO shipping_coverages (id, shipping_option_id, province_code, province_name, province_rate, is_available, created_at)
				VALUES ($1,$2,$3,'Provinsi',$4,true,NOW())
			`, uuid.New(), optionID, coverageProvince, int64(15000))
			require.NoError(t, err)
			_, err = pool.Exec(ctx, `INSERT INTO product_shipping_options (product_id, shipping_option_id, sort_order, created_at) VALUES ($1,$2,0,NOW())`, productID, optionID)
			require.NoError(t, err)

			// Stale classification: auction ended when coverage did not reach
			// the winner. The worker must reconcile against the latest links.
			_, err = pool.Exec(ctx, `UPDATE auctions SET seller_action_required=true WHERE id=$1`, auctionID)
			require.NoError(t, err)

			setupRepo := shippingRepo.NewShippingSetupRepository()
			coverageRepo := shippingRepo.NewShippingCoverageRepository()
			cityOverrideRepo := shippingRepo.NewCityOverrideRepository()
			productShippingRepo := shippingRepo.NewProductShippingSetupRepository(setupRepo)
			shippingSvc := shippingApp.NewShippingService(
				setupRepo,
				coverageRepo,
				cityOverrideRepo,
				productShippingRepo,
			)
			auctionSvc := auctionApp.NewAuctionService(
				nil,
				shippingSvc,
				setupRepo,
				coverageRepo,
				productShippingRepo,
				nil,
				nil,
				nil,
				addressRepo.NewAddressRepository(),
				zap.NewNop(),
			)
			w := NewAuctionSettlementWorker(
				dbWrap,
				auctionSvc,
				commercegovrepo.NewRepository(),
				outboxRepo.NewOutboxRepository(dbWrap),
				zap.NewNop(),
				AuctionSettlementWorkerConfig{},
			)

			require.NoError(t, w.processExpiredSettlement(ctx, auctionID))

			var sellerViolations, buyerViolations int
			require.NoError(t, pool.QueryRow(ctx,
				`SELECT COUNT(*) FROM commerce_violations WHERE user_id=$1 AND source_id=$2`,
				sellerID, auctionID,
			).Scan(&sellerViolations))
			require.NoError(t, pool.QueryRow(ctx,
				`SELECT COUNT(*) FROM commerce_violations WHERE user_id=$1 AND source_id=$2`,
				buyerID, auctionID,
			).Scan(&buyerViolations))

			if tc.wantSeller {
				require.Equal(t, 1, sellerViolations)
			} else {
				require.Zero(t, sellerViolations)
			}
			if tc.wantBuyer {
				require.Equal(t, 1, buyerViolations)
			} else {
				require.Zero(t, buyerViolations)
			}
		})
	}
}
