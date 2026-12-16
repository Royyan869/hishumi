//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/stretchr/testify/require"
)

func (h *chainHarness) submitExternalCreative(t *testing.T, seller uuid.UUID, budget, days int64, key string) (*application.SubmitResult, error) {
	t.Helper()
	return h.svc.Submit(context.Background(), application.CreatePromotionInput{
		SellerID:       seller,
		Kind:           entity.KindExternal,
		BudgetRupiah:   budget,
		DurationDays:   days,
		Nationwide:     true,
		IdempotencyKey: key,
		Creative: &entity.ExternalCreativeInput{
			ObjectName:     "Toko Kopi Contoh",
			Headline:       "Kopi segar setiap hari",
			Description:    stringPtr("Buka setiap hari 08.00–22.00"),
			CTAType:        "LEARN_MORE",
			DestinationURL: "https://example.test/promo",
			Media: []entity.ExternalCreativeMediaInput{
				{StorageKey: "images/commerce/kopi-1.jpg"},
				{StorageKey: "videos/commerce/kopi-1.mp4"},
			},
		},
	})
}

// Acceptance: External submits without any External Product prerequisite; one
// campaign yields exactly one creative, ordered assets/associations, and one
// external_creative target. Replay is idempotent.
func TestExternalCreative_SubmissionOwnsEncodedCreative(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.setFakeMediaValidator()
	seller := h.newSeller(t, 0)
	key := uuid.New().String()

	res, err := h.submitExternalCreative(t, seller, 30_000, 3, key)
	require.NoError(t, err)
	require.True(t, res.Created)
	c := res.Contract
	require.Equal(t, entity.StatusPendingReview, c.Status)

	var externalProducts int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM external_products`).Scan(&externalProducts))
	require.Zero(t, externalProducts, "no External Product may be created")

	var creatives, assets, associations, targets int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM promotion_contract_creatives WHERE contract_id=$1`, c.ID).Scan(&creatives))
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM promotion_creative_media_assets`).Scan(&assets))
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM promotion_contract_creative_media m
		JOIN promotion_contract_creatives cc ON cc.id=m.creative_id
		WHERE cc.contract_id=$1`, c.ID).Scan(&associations))
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM promotion_contract_targets WHERE contract_id=$1 AND target_type='external_creative'`, c.ID).Scan(&targets))
	require.Equal(t, 1, creatives)
	require.Equal(t, 2, assets)
	require.Equal(t, 2, associations)
	require.Equal(t, 1, targets)

	creative, media, err := h.svc.GetCreative(context.Background(), c.ID)
	require.NoError(t, err)
	require.NotNil(t, creative)
	require.Equal(t, entity.CTALearnMore, creative.CTAType)
	require.Len(t, media, 2)
	require.Equal(t, "images/commerce/kopi-1.jpg", media[0].StorageKey)
	require.Equal(t, "videos/commerce/kopi-1.mp4", media[1].StorageKey)

	replay, err := h.submitExternalCreative(t, seller, 30_000, 3, key)
	require.NoError(t, err)
	require.False(t, replay.Created)
	require.Equal(t, c.ID, replay.Contract.ID)
	require.Equal(t, 1, h.countReviewHistory(t, c.ID, "submit"))
}

// CTA authority: legacy marker and free text are never accepted from a client.
func TestExternalCreative_RejectsLegacyAndUnknownCTA(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.setFakeMediaValidator()
	seller := h.newSeller(t, 0)

	for _, cta := range []string{"LEGACY_UNSPECIFIED", "FREE_TEXT", ""} {
		_, err := h.svc.Submit(context.Background(), application.CreatePromotionInput{
			SellerID:       seller,
			Kind:           entity.KindExternal,
			BudgetRupiah:   30_000,
			DurationDays:   3,
			Nationwide:     true,
			IdempotencyKey: uuid.New().String(),
			Creative: &entity.ExternalCreativeInput{
				ObjectName:     "Object",
				Headline:       "Headline",
				CTAType:        cta,
				DestinationURL: "https://example.test",
				Media:          []entity.ExternalCreativeMediaInput{{StorageKey: "images/commerce/x.jpg"}},
			},
		})
		require.ErrorIs(t, err, application.ErrPromotionCreativeInvalid, "CTA %q must be rejected", cta)
	}
}

// Full lifecycle: approval -> direct payment funding -> active -> delivery with
// the new external_creative target. Invalid creative blocks delivery.
func TestExternalCreative_ApprovalPaymentDeliveryAndInvalidation(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.setFakeMediaValidator()
	h.wireBilling()

	seller := h.newSeller(t, 0)
	viewer := h.newViewer(t)
	res, err := h.submitExternalCreative(t, seller, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)
	prepared, err := h.svc.Approve(context.Background(), admin, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, prepared.Status)

	billingID, _, _ := h.fundingBilling(t, prepared.ID)
	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.True(t, paid)

	active, err := h.svc.Get(context.Background(), seller, prepared.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)

	creative, _, err := h.svc.GetCreative(context.Background(), active.ID)
	require.NoError(t, err)
	require.NotNil(t, creative)

	ticket, err := h.deliver.IssueTicket(context.Background(), deliveryApp.IssueTicketInput{
		ContractID: active.ID,
		TargetType: promoentity.TargetTypeExternalCreative,
		TargetID:   creative.ID,
		ViewerID:   viewer,
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.NoError(t, err, "active funded external creative must issue a ticket")
	require.Equal(t, promoentity.TargetTypeExternalCreative, ticket.TargetType)

	// Invalidation pauses the active campaign and kills outstanding tickets.
	require.NoError(t, h.svc.InvalidateCreative(context.Background(), admin, active.ID, "Konten dicabut"))
	paused, err := h.svc.Get(context.Background(), seller, active.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, paused.Status)
	require.Equal(t, entity.PauseTargetIneligible, paused.PauseReason)

	_, err = h.deliver.IssueTicket(context.Background(), deliveryApp.IssueTicketInput{
		ContractID: active.ID,
		TargetType: promoentity.TargetTypeExternalCreative,
		TargetID:   creative.ID,
		ViewerID:   h.newViewer(t),
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, deliveryApp.ErrContractNotActive)

	// Restore never auto-resumes.
	require.NoError(t, h.svc.RestoreCreative(context.Background(), admin, active.ID))
	stillPaused, err := h.svc.Get(context.Background(), seller, active.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, stillPaused.Status)
}
