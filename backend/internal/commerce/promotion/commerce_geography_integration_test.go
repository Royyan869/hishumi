//go:build integration

package commercepromotion_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	commercepromotion "github.com/hishumi/backend/internal/commerce/promotion"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	promoApp "github.com/hishumi/backend/internal/pricing/promotion/application"
	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	contractEntity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// GEOGRAPHIC ELIGIBILITY PARITY â€” Commerce must use the same canonical rule
// as Feed, and must FAIL CLOSED when geography is unavailable.
// ============================================================================

// seedCity inserts one canonical geography regency (the vocabulary the
// contract's city targeting resolves against) under its province.
func (h *harness) seedCity(t *testing.T, code, parentCode, name string) {
	t.Helper()
	// Parent province first â€” canonical_geographies has a self-referencing FK.
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO canonical_geographies (code, level, name, parent_code, created_at)
		VALUES ($1, 'province', $2, NULL, now())
		ON CONFLICT (code) DO NOTHING
	`, parentCode, "Province "+parentCode)
	require.NoError(t, err, "seeding canonical province %s", parentCode)

	_, err = h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO canonical_geographies (code, level, name, parent_code, created_at)
		VALUES ($1, 'regency', $2, $3, now())
		ON CONFLICT (code) DO NOTHING
	`, code, name, parentCode)
	require.NoError(t, err, "seeding canonical geography %s", code)

	// Address rows carry a full hierarchy (province â†’ regency â†’ district â†’
	// village), each enforced by a self-referencing FK. Seed the tail so a
	// primary address can reference a real chain.
	districtCode := code + "-dist"
	_, err = h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO canonical_geographies (code, level, name, parent_code, created_at)
		VALUES ($1, 'district', $2, $3, now())
		ON CONFLICT (code) DO NOTHING
	`, districtCode, "District "+districtCode, code)
	require.NoError(t, err)

	villageCode := code + "-vill"
	_, err = h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO canonical_geographies (code, level, name, parent_code, created_at)
		VALUES ($1, 'village', $2, $3, now())
		ON CONFLICT (code) DO NOTHING
	`, villageCode, "Village "+villageCode, districtCode)
	require.NoError(t, err)
}

// cityTargetedContract creates an active contract restricted to one city.
func (h *harness) cityTargetedContract(
	t *testing.T,
	seller, target uuid.UUID,
	kind contractEntity.Kind,
	targetType string,
	cityID string,
) *contractEntity.Contract {
	t.Helper()
	if kind == contractEntity.KindExternal {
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
		_, err = h.tdb.Pool().Exec(context.Background(), `
			INSERT INTO promotion_contract_targets (id, contract_id, target_type, target_id, position, added_at)
			VALUES ($1,$2,'external_creative',$3,0,NOW())
		`, uuid.New(), contractID, target)
		require.NoError(t, err)
		_, err = h.tdb.Pool().Exec(context.Background(), `
			INSERT INTO promotion_contract_geographies (contract_id, city_id, city_name, province_id)
			VALUES ($1,$2,'Test City','prov-test')
		`, contractID, cityID)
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
		CityIDs:        []string{cityID},
		Nationwide:     false,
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

// setViewerCity writes the viewer's canonical primary address city.
func (h *harness) setViewerCity(t *testing.T, viewer uuid.UUID, cityID string) {
	t.Helper()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		UPDATE addresses
		SET city_id = $2
		WHERE user_id = $1 AND is_primary = true
	`, viewer, cityID)
	require.NoError(t, err)
}

// resolveGeo is the canonical resolver the handlers use.
func (h *harness) resolveGeo(t *testing.T, viewer uuid.UUID) viewercontext.GeographyOverlay {
	t.Helper()
	return viewercontext.ResolveViewerGeography(context.Background(), h.tdb.Pool(), viewer)
}

// selectionOperability adapts the canonical OperabilityCheckerImpl onto the
// string-typed surface SelectionOperabilityChecker expects.
type selectionOperability struct {
	checker *promoApp.OperabilityCheckerImpl
}

func (a selectionOperability) CheckOperability(ctx context.Context, targetType string, targetID *uuid.UUID) (bool, string, error) {
	return a.checker.CheckOperability(ctx, promoType(targetType), targetID)
}

// promoType converts a string target type onto the canonical enum.
func promoType(s string) targetTypeEnum { return targetTypeEnum(s) }

type targetTypeEnum = promoentity.TargetType

// buildInjector wires the real bridge over the real handoff/issuer.
func (h *harness) buildInjector(t *testing.T) *commercepromotion.Injector {
	t.Helper()
	handoff := contractApp.NewDeliveryHandoffService(
		db.NewFromPool(h.tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		contractRepoImpl.NewContractTargetRepository(),
		selectionOperability{checker: promoApp.NewOperabilityCheckerImpl(db.NewFromPool(h.tdb.Pool()))},
		h.config,
	)
	return commercepromotion.New(handoff, h.deliver, h.measure, h.tdb.Pool(), nil)
}

// A viewer whose primary address city MATCHES the contract's target city
// receives a promoted card on Commerce (same rule as Feed).
func TestCommerceGeography_ViewerInTargetCityReceivesCard(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	seller := h.newSeller(t)
	h.seedCredit(t, seller, 30_000)
	forSaleID := h.seedForSale(t, seller)

	const cityID = "city-jakarta"
	h.seedCity(t, cityID, "prov-dki", "Jakarta")
	contract := h.cityTargetedContract(t, seller, forSaleID, contractEntity.KindInternal, "for_sale", cityID)

	viewer := h.newUser(t)
	h.ensurePrimaryAddress(t, viewer, "prov-dki", cityID)

	geo := h.resolveGeo(t, viewer)
	require.True(t, geo.HasGeography(), "viewer must resolve to a city")

	inj := h.buildInjector(t)
	out := inj.Inject(context.Background(), viewer, geo,
		commercepromotion.PlacementForSale, 10)

	require.Len(t, out, 1, "an in-city viewer must receive the promoted card")
	require.Equal(t, 2, out[0].InjectAt)
	require.Equal(t, contract.ID.String(), out[0].Payload["contract_id"])
	require.NotEmpty(t, out[0].Payload["canonical_ticket_id"],
		"the card must carry a server-issued ticket")
	require.NotEmpty(t, out[0].Payload["canonical_exposure_id"],
		"the card must carry its issued exposure identity")
}

// A viewer OUTSIDE the target city is refused by the delivery authority.
func TestCommerceGeography_ViewerOutsideTargetCityRefused(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	seller := h.newSeller(t)
	h.seedCredit(t, seller, 30_000)
	forSaleID := h.seedForSale(t, seller)

	const targetCity = "city-bandung"
	const otherCity = "city-surabaya"
	h.seedCity(t, targetCity, "prov-jabar", "Bandung")
	h.seedCity(t, otherCity, "prov-jatim", "Surabaya")
	h.cityTargetedContract(t, seller, forSaleID, contractEntity.KindInternal, "for_sale", targetCity)

	viewer := h.newUser(t)
	h.ensurePrimaryAddress(t, viewer, "prov-jatim", otherCity)

	geo := h.resolveGeo(t, viewer)
	require.True(t, geo.HasGeography())
	require.Equal(t, otherCity, geo.CityID)

	inj := h.buildInjector(t)
	out := inj.Inject(context.Background(), viewer, geo,
		commercepromotion.PlacementForSale, 10)

	require.Nil(t, out, "an out-of-city viewer must receive no promoted card")
}

// Geography unavailable (unhydrated) fails CLOSED: no card, no ticket.
func TestCommerceGeography_UnavailableFailsClosed(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	seller := h.newSeller(t)
	h.seedCredit(t, seller, 30_000)
	forSaleID := h.seedForSale(t, seller)
	// NATIONWIDE contract: even this must not be delivered when the caller did
	// not hydrate geography, because the bridge cannot prove eligibility.
	nationwide := h.activeContract(t, seller, forSaleID, contractEntity.KindInternal, "for_sale")
	nationwideContractID := nationwide.ID

	viewer := h.newUser(t)
	inj := h.buildInjector(t)

	unhydrated := viewercontext.NewGeographyOverlay("", "", "", false, false)
	out := inj.Inject(context.Background(), viewer, unhydrated,
		commercepromotion.PlacementForSale, 10)

	require.Nil(t, out, "unhydrated geography must fail closed even for a nationwide contract")

	// A ticket can only be issued through the promotion path, and the bridge
	// refused before selection. Prove no ticket exists for THIS contract.
	var tickets int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM promotion_delivery_tickets WHERE contract_id = $1`,
		nationwideContractID).Scan(&tickets))
	require.Zero(t, tickets, "no ticket may be issued when geography is unavailable")
}

// INTERNAL and EXTERNAL obey the SAME geography rule.
func TestCommerceGeography_InternalAndExternalFollowSameRule(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	const cityID = "city-medan"
	const otherCity = "city-makassar"
	h.seedCity(t, cityID, "prov-sumut", "Medan")
	h.seedCity(t, otherCity, "prov-sulsel", "Makassar")

	// Internal (for_sale) contract in the target city.
	internalSeller := h.newSeller(t)
	h.seedCredit(t, internalSeller, 30_000)
	forSaleID := h.seedForSale(t, internalSeller)
	h.cityTargetedContract(t, internalSeller, forSaleID, contractEntity.KindInternal, "for_sale", cityID)

	// External (ad creative) contract in the SAME target city.
	externalSeller := h.newSeller(t)
	h.seedCredit(t, externalSeller, 30_000)
	productID := h.seedExternalProduct(t, externalSeller)
	h.cityTargetedContract(t, externalSeller, productID, contractEntity.KindExternal, "external_creative", cityID)

	inj := h.buildInjector(t)

	inCity := h.newUser(t)
	h.ensurePrimaryAddress(t, inCity, "prov-sumut", cityID)
	geoIn := h.resolveGeo(t, inCity)

	outIn := inj.Inject(context.Background(), inCity, geoIn,
		commercepromotion.PlacementForSale, 10)
	require.Len(t, outIn, 1,
		"an in-city viewer receives exactly one card (both kinds share one engine)")

	targetType, _ := outIn[0].Payload["target_type"].(string)
	require.Contains(t,
		[]string{string("for_sale"), string("external_creative")},
		targetType,
		"the delivered card must be a billable commerce-kind target")

	outOfCity := h.newUser(t)
	h.ensurePrimaryAddress(t, outOfCity, "prov-sulsel", otherCity)
	geoOut := h.resolveGeo(t, outOfCity)

	outOut := inj.Inject(context.Background(), outOfCity, geoOut,
		commercepromotion.PlacementForSale, 10)
	require.Nil(t, outOut, "an out-of-city viewer receives nothing, for BOTH kinds")
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// ensurePrimaryAddress creates a primary address row for the viewer using the
// actual NOT NULL column set. provinceCityCode is the canonical regency code,
// whose parent province is derived by the caller.
func (h *harness) ensurePrimaryAddress(t *testing.T, viewer uuid.UUID, provinceCode, cityCode string) {
	t.Helper()
	var exists bool
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM addresses WHERE user_id = $1 AND is_primary = true)`,
		viewer).Scan(&exists))
	if exists {
		_, err := h.tdb.Pool().Exec(context.Background(), `
			UPDATE addresses SET province_id = $2, city_id = $3
			WHERE user_id = $1 AND is_primary = true
		`, viewer, provinceCode, cityCode)
		require.NoError(t, err)
		return
	}
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO addresses (
			id, user_id, nickname, province_id, province_name, city_id, city_name,
			district_id, district_name, village_id, village_name,
			street_address, postal_code, is_primary, is_available_for_checkout,
			created_at, updated_at)
		VALUES ($1, $2, 'Home', $3, 'Test Province', $4, 'Test City',
			$4 || '-dist', 'Test District', $4 || '-vill', 'Test Village',
			'Jl Test', '12345', true, true, now(), now())
	`, uuid.New(), viewer, provinceCode, cityCode)
	require.NoError(t, err)
}

// seedExternalProduct inserts an approved external product with media.
func (h *harness) seedExternalProduct(t *testing.T, seller uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	productID := uuid.New()
	_, err := h.tdb.Pool().Exec(ctx, `
		INSERT INTO external_products (
			id, owner_user_id, title, description, external_url,
			normalized_external_url, review_status, unsafe_url_flag, created_at, updated_at)
		VALUES ($1, $2, 'Ad', 'Ad description', 'https://example.test',
			'https://example.test', 'approved', false, now(), now())
	`, productID, seller)
	require.NoError(t, err)
	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO external_product_media (
			id, external_product_id, media_type, storage_key, url, sort_order, created_at)
		VALUES ($1, $2, 'image', 'images/commerce/ad.jpg', 'https://cdn.test/ad.jpg', 0, now())
	`, uuid.New(), productID)
	require.NoError(t, err)
	return productID
}
