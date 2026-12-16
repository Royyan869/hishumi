//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/stretchr/testify/require"
)

func createAddressForGeo(t *testing.T, h *contractHarness, userID uuid.UUID, cityID, provinceID, cityName string) {
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO addresses (id, user_id, nickname, province_id, province_name, city_id, city_name, district_id, district_name, village_id, village_name, street_address, postal_code, is_primary, is_available_for_checkout)
		VALUES ($1,$2,'Home',$3,$4,$5,$6,'dist1','District','vill1','Village','Jl Test', '12345', true, true)
		ON CONFLICT (id) DO NOTHING
	`, uuid.New(), userID, provinceID, "Prov"+provinceID, cityID, cityName)
	require.NoError(t, err)
}

// seedCanonicalGeographies stands on the canonical Geography Master seeded by
// the test bootstrap. The retired per-test city fixture is gone — the master
// is the single authority and already holds the full Indonesian hierarchy.
func seedCanonicalGeographies(t *testing.T, h *contractHarness) {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM canonical_geographies`).Scan(&n))
	require.Greater(t, n, 0, "canonical Geography Master must be seeded by the test bootstrap")
}

func TestGeography_EmptySelectionRejected(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 100_000)

	// Empty city_ids WITHOUT the explicit nationwide flag is invalid: an empty
	// selection MUST NOT silently mean nationwide (canonical §8.4).
	_, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(),
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3, CityIDs: []string{},
	})
	require.ErrorIs(t, err, application.ErrPromotionGeographyRequired)
	require.Equal(t, 0, h.countContracts(t, seller, entity.KindInternal))
}

func TestGeography_BlankCityIDsRejected(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 100_000)

	// Whitespace/empty entries must not smuggle an empty selection past the
	// rule by making len(city_ids) non-zero.
	_, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(),
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3, CityIDs: []string{"", "   "},
	})
	require.ErrorIs(t, err, application.ErrPromotionGeographyRequired)
	require.Equal(t, 0, h.countContracts(t, seller, entity.KindInternal))
}

func TestGeography_ExplicitNationwide(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 100_000)

	c, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(),
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3, Nationwide: true,
	})
	require.NoError(t, err)
	var cnt int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM promotion_contract_geographies WHERE contract_id=$1`, c.ID).Scan(&cnt))
	require.Equal(t, 0, cnt, "explicit nationwide persists zero geography rows")
}

func TestGeography_SingleCity(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 100_000)

	c, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(),
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3, CityIDs: []string{"3171"},
	})
	require.NoError(t, err)
	var cnt int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM promotion_contract_geographies WHERE contract_id=$1`, c.ID).Scan(&cnt))
	require.Equal(t, 1, cnt)
	var cityID, provinceID string
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT city_id, province_id FROM promotion_contract_geographies WHERE contract_id=$1`, c.ID).Scan(&cityID, &provinceID))
	require.Equal(t, "3171", cityID)
	require.NotEmpty(t, provinceID)
}

func TestGeography_NationwideWithCitiesRejected(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 100_000)

	_, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(),
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3, Nationwide: true, CityIDs: []string{"3171"},
	})
	require.ErrorIs(t, err, application.ErrPromotionGeographyContradictory)
	require.Equal(t, 0, h.countContracts(t, seller, entity.KindInternal))
}

func TestGeography_MoreThanTenCitiesAccepted(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)

	// The obsolete maximum-10-city rule is gone: any number of canonical
	// cities/regencies must be accepted and persisted.
	cities := []string{
		"1101", "1102", "1103", "1104", "1105", "1106", "1107",
		"1108", "1109", "1110", "1111", "1112", "1113",
	}
	seller := h.newSeller(t, 100_000)
	c, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(),
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3, CityIDs: cities,
	})
	require.NoError(t, err)
	var cnt int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM promotion_contract_geographies WHERE contract_id=$1`, c.ID).Scan(&cnt))
	require.Equal(t, len(cities), cnt, "every selected city/regency must be persisted")

	// PreviewFunding shares the same geography authority and accepts the same
	// unlimited selection.
	previewSeller := h.newSeller(t, 100_000)
	_, err = h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID: previewSeller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3, CityIDs: cities,
	})
	require.NoError(t, err)
}

func TestGeography_PreviewFundingSharesRule(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 100_000)

	// Empty selection without nationwide → rejected at preview.
	_, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3,
	})
	require.ErrorIs(t, err, application.ErrPromotionGeographyRequired)

	// Explicit nationwide → accepted at preview.
	preview, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3, Nationwide: true,
	})
	require.NoError(t, err)
	require.NotNil(t, preview)

	// Vocabulary parity with Create: an unknown city ID is rejected by the
	// preview itself, not deferred to Create.
	_, err = h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3, CityIDs: []string{"9999"},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "not in canonical geography vocabulary")

	// A canonical city ID is accepted by the preview.
	_, err = h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000, DurationDays: 3, CityIDs: []string{"3171"},
	})
	require.NoError(t, err)
}

func TestGeography_DuplicateDedup(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 100_000)
	c, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(), SellerID: seller, Kind: entity.KindInternal, Targets: []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}}, BudgetRupiah: 30_000, DurationDays: 3, CityIDs: []string{"3171", "3171", "3171", "3204", "3204"}})
	require.NoError(t, err)
	var cnt int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM promotion_contract_geographies WHERE contract_id=$1`, c.ID).Scan(&cnt))
	require.Equal(t, 2, cnt, "duplicate city_ids must be deduped deterministically")
}

func TestGeography_MultiCity(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 100_000)
	c, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(), SellerID: seller, Kind: entity.KindInternal, Targets: []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}}, BudgetRupiah: 30_000, DurationDays: 3, CityIDs: []string{"3204", "3171", "5103"}})
	require.NoError(t, err)
	var cnt int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM promotion_contract_geographies WHERE contract_id=$1`, c.ID).Scan(&cnt))
	require.Equal(t, 3, cnt)
	// verify all cities present
	rows, err := h.tdb.Pool().Query(context.Background(), `SELECT city_id FROM promotion_contract_geographies WHERE contract_id=$1 ORDER BY city_id`, c.ID)
	require.NoError(t, err)
	defer rows.Close()
	var got []string
	for rows.Next() {
		var cid string
		require.NoError(t, rows.Scan(&cid))
		got = append(got, cid)
	}
	require.Equal(t, []string{"3171", "3204", "5103"}, got)
}

func TestGeography_Atomicity_NoPartialOnFailure(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 5_000) // below budget: submission must still succeed pending
	c, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(), SellerID: seller, Kind: entity.KindInternal, Targets: []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}}, BudgetRupiah: 30_000, DurationDays: 3, CityIDs: []string{"3171", "3204"}})
	require.NoError(t, err)
	// Review-before-payment: insufficient credit is NOT a submission failure.
	require.Equal(t, entity.StatusPendingReview, c.Status)
	require.Equal(t, 1, h.countContracts(t, seller, entity.KindInternal))
	// Geography rows are persisted atomically with the pending contract and
	// never orphaned.
	var geoCnt, orphanCnt int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM promotion_contract_geographies WHERE contract_id = $1`, c.ID).Scan(&geoCnt))
	require.Equal(t, 2, geoCnt)
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM promotion_contract_geographies g
		LEFT JOIN promotion_contracts c ON c.id = g.contract_id
		WHERE c.id IS NULL
	`).Scan(&orphanCnt))
	require.Equal(t, 0, orphanCnt)
}

func TestGeography_InvalidCity_Rejected(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 100_000)
	for _, invalid := range []string{"9999", "abc", "foobar", "123456789"} {
		_, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(), SellerID: seller, Kind: entity.KindInternal, Targets: []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}}, BudgetRupiah: 30_000, DurationDays: 3, CityIDs: []string{invalid}})
		require.Error(t, err, "invalid city %s should be rejected", invalid)
		require.Contains(t, err.Error(), "not in canonical geography vocabulary")
		// ensure no partial contract
		require.Equal(t, 0, h.countContracts(t, seller, entity.KindInternal))
		// need new seller for next iteration because slot may still be free but we check 0
		seller = h.newSeller(t, 100_000)
	}
}

func TestGeography_ValidCityAbsentFromAddresses_StillSucceeds(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seedCanonicalGeographies(t, h)
	seller := h.newSeller(t, 100_000)
	// 5103 is in canonical_geographies but no user address currently uses it
	var addrCnt int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM addresses WHERE city_id='5103'`).Scan(&addrCnt))
	require.Equal(t, 0, addrCnt, "no address uses 5103 yet")
	c, err := h.svc.Create(context.Background(), application.CreatePromotionInput{IdempotencyKey: uuid.New().String(), SellerID: seller, Kind: entity.KindInternal, Targets: []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}}, BudgetRupiah: 30_000, DurationDays: 3, CityIDs: []string{"5103"}})
	require.NoError(t, err)
	var cnt int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM promotion_contract_geographies WHERE contract_id=$1 AND city_id='5103'`, c.ID).Scan(&cnt))
	require.Equal(t, 1, cnt)
	var cityName, provinceID string
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `SELECT city_name, province_id FROM promotion_contract_geographies WHERE contract_id=$1`, c.ID).Scan(&cityName, &provinceID))
	// Authoritative master: 5103 = Kabupaten Badung (Bali). The retired 7-city
	// fixture had mislabeled 5103 as Gianyar; the canonical dataset is correct.
	require.Equal(t, "Kabupaten Badung", cityName)
	require.Equal(t, "51", provinceID)
}
