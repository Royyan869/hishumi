package http

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	commercequery "github.com/hishumi/backend/internal/commerce/query"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryentity "github.com/hishumi/backend/internal/pricing/promotion/delivery/entity"
	promotionquery "github.com/hishumi/backend/internal/pricing/promotion/query"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// scriptedHandoff returns a fixed canonical selection outcome.
type scriptedHandoff struct {
	candidates []contractApp.DeliveryCandidate
	err        error
	calls      int
}

func (h *scriptedHandoff) SelectForDelivery(context.Context, int) ([]contractApp.DeliveryCandidate, error) {
	h.calls++
	return h.candidates, h.err
}

// recordingIssuer records ticket issuance attempts.
type recordingIssuer struct {
	ticket *deliveryentity.DeliveryTicket
	err    error
	calls  int
}

func (i *recordingIssuer) IssueTicket(context.Context, deliveryApp.IssueTicketInput) (*deliveryentity.DeliveryTicket, error) {
	i.calls++
	if i.err != nil {
		return nil, i.err
	}
	if i.ticket == nil {
		return &deliveryentity.DeliveryTicket{ID: uuid.New()}, nil
	}
	return i.ticket, nil
}

// recordingMeasurement records canonical inclusion observations. It must never
// be reached when delivery is disabled.
type recordingMeasurement struct {
	calls int
}

func (m *recordingMeasurement) RecordIncluded(context.Context, []deliveryApp.DeliveryInclusion) (map[uuid.UUID]uuid.UUID, error) {
	m.calls++
	return map[uuid.UUID]uuid.UUID{}, nil
}

// panicPool fails the test if promotion touches the database. It proves the
// disabled path returns before any allocation/ledger/contract read or write.
type panicPool struct{}

func (panicPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("promotion DB accessed while delivery is disabled")
}

func (panicPool) QueryRow(context.Context, string, ...any) pgx.Row {
	panic("promotion DB accessed while delivery is disabled")
}

// fixturePool serves the owner-domain query contracts used by an enabled
// delivery path. It also satisfies the relationship pool interface but panics
// if anything queries through it directly, proving hydration no longer issues
// cross-domain SQL from the injector.
type fixturePool struct {
	forSaleIDs []uuid.UUID
	sellerIDs  []uuid.UUID
}

func (p *fixturePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("promotion injector issued direct SQL during hydration")
}

func (p *fixturePool) QueryRow(context.Context, string, ...any) pgx.Row {
	panic("promotion injector issued direct SQL during hydration")
}

func (p *fixturePool) GetPublicForSaleCards(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]commercequery.ForSaleCard, error) {
	out := make(map[uuid.UUID]commercequery.ForSaleCard, len(p.forSaleIDs))
	for _, id := range p.forSaleIDs {
		out[id] = commercequery.ForSaleCard{
			ID:           id,
			Title:        "Promoted For Sale",
			PricePerUnit: 5000,
			ImageURL:     "https://example.com/card.jpg",
		}
	}
	return out, nil
}

func (p *fixturePool) GetAuctionCards(context.Context, []uuid.UUID) (map[uuid.UUID]commercequery.AuctionCard, error) {
	return map[uuid.UUID]commercequery.AuctionCard{}, nil
}

func (p *fixturePool) GetSellerStoreNames(context.Context, []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(p.sellerIDs))
	for _, id := range p.sellerIDs {
		out[id] = "Farm"
	}
	return out, nil
}

func (p *fixturePool) GetExternalAdCards(context.Context, []uuid.UUID) (map[uuid.UUID]promotionquery.ExternalAdCard, error) {
	return map[uuid.UUID]promotionquery.ExternalAdCard{}, nil
}

func (p *fixturePool) GetUsersFacts(context.Context, []uuid.UUID) (map[uuid.UUID]identityquery.UserFacts, error) {
	out := make(map[uuid.UUID]identityquery.UserFacts, len(p.sellerIDs))
	for _, id := range p.sellerIDs {
		username := "seller"
		out[id] = identityquery.UserFacts{
			UserID:        id,
			Username:      &username,
			AccountStatus: "active",
			IsDeleted:     false,
		}
	}
	return out, nil
}

// TestFeedPromotion_DisabledSwitchIsExpectedSkipNotHandoffFailure proves the
// intentional Disabled switch yields a normal skip: organic feed unchanged, no
// ticket authorization, no inclusion measurement, no DB access, no handoff
// warning and no pointless retry.
func TestFeedPromotion_DisabledSwitchIsExpectedSkipNotHandoffFailure(t *testing.T) {
	handoff := &scriptedHandoff{err: contractApp.ErrDeliveryDisabled}
	issuer := &recordingIssuer{}
	measure := &recordingMeasurement{}
	core, logs := observer.New(zap.DebugLevel)
	inj := NewFeedPromotionInjector(handoff, measure, issuer, panicPool{}, nil, nil, nil, zap.New(core))

	organic := makeOrganic(5)
	got := inj.InjectPromotionsWithGeography(context.Background(), uuid.New(), "", false, organic)

	require.Equal(t, organic, got, "organic feed must be served unchanged")
	require.Equal(t, 1, handoff.calls, "disabled handoff must be called once and never retried")
	require.Zero(t, issuer.calls, "disabled delivery must issue no ticket")
	require.Zero(t, measure.calls, "disabled delivery must record no inclusion")
	require.Empty(t, logs.FilterLevelExact(zap.WarnLevel).All(),
		"intentional Disabled state must not be logged as a technical failure")
	require.NotEmpty(t, logs.FilterMessage("feed promotion: delivery disabled, skipping promoted delivery").All())
}

// TestFeedPromotion_GenuineHandoffFailureWarnsAndFailsOpen proves real
// technical failures remain observable and fail open to organic feed.
func TestFeedPromotion_GenuineHandoffFailureWarnsAndFailsOpen(t *testing.T) {
	handoff := &scriptedHandoff{err: errors.New("promotion contract repository unavailable")}
	issuer := &recordingIssuer{}
	core, logs := observer.New(zap.DebugLevel)
	inj := NewFeedPromotionInjector(handoff, nil, issuer, panicPool{}, nil, nil, nil, zap.New(core))

	organic := makeOrganic(5)
	got := inj.InjectPromotionsWithGeography(context.Background(), uuid.New(), "", false, organic)

	require.Equal(t, organic, got)
	require.Zero(t, issuer.calls)
	require.Len(t, logs.FilterMessage("feed promotion: canonical handoff failed, fail-open").All(), 1,
		"genuine handoff failure must stay observable")
}

// TestFeedPromotion_ConfigReadFailureIsObservableAndFailsClosed proves a config
// read/validation failure is NOT mistaken for the intentional Disabled state:
// no promoted delivery and a warning are preserved.
func TestFeedPromotion_ConfigReadFailureIsObservableAndFailsClosed(t *testing.T) {
	configErr := fmt.Errorf("promotion delivery gate: %w",
		errors.New("platform config promotion_delivery_enabled: not found"))
	handoff := &scriptedHandoff{err: configErr}
	issuer := &recordingIssuer{}
	core, logs := observer.New(zap.DebugLevel)
	inj := NewFeedPromotionInjector(handoff, nil, issuer, panicPool{}, nil, nil, nil, zap.New(core))

	organic := makeOrganic(5)
	got := inj.InjectPromotionsWithGeography(context.Background(), uuid.New(), "", false, organic)

	require.Equal(t, organic, got)
	require.Zero(t, issuer.calls, "unreadable config must fail closed")
	require.Len(t, logs.FilterMessage("feed promotion: canonical handoff failed, fail-open").All(), 1,
		"config failure must remain observable, not become a normal skip")
	require.Empty(t, logs.FilterMessage("feed promotion: delivery disabled, skipping promoted delivery").All())
}

// TestFeedPromotion_EnabledSwitchPreservesCanonicalHandoff proves an enabled
// switch still runs the canonical handoff, issues the ticket and injects the
// promoted card.
func TestFeedPromotion_EnabledSwitchPreservesCanonicalHandoff(t *testing.T) {
	contractID := uuid.New()
	sellerID := uuid.New()
	targetID := uuid.New()
	handoff := &scriptedHandoff{candidates: []contractApp.DeliveryCandidate{{
		ContractID: contractID,
		SellerID:   sellerID,
		Kind:       "internal",
		TargetType: "for_sale",
		TargetID:   targetID,
	}}}
	ticket := &deliveryentity.DeliveryTicket{ID: uuid.New()}
	issuer := &recordingIssuer{ticket: ticket}
	core, logs := observer.New(zap.DebugLevel)
	fixture := &fixturePool{forSaleIDs: []uuid.UUID{targetID}, sellerIDs: []uuid.UUID{sellerID}}
	inj := NewFeedPromotionInjector(handoff, nil, issuer, fixture, fixture, fixture, fixture, zap.New(core))

	organic := makeOrganic(5)
	got := inj.InjectPromotionsWithGeography(context.Background(), uuid.Nil, "", false, organic)

	require.Equal(t, 1, handoff.calls)
	require.Equal(t, 1, issuer.calls, "enabled delivery must issue the canonical ticket")
	require.Len(t, got, 6, "enabled delivery must inject the promoted card")
	require.Equal(t, "promoted_for_sale", got[2]["type"])
	require.Equal(t, ticket.ID.String(), got[2]["canonical_ticket_id"])
	require.Empty(t, logs.FilterLevelExact(zap.WarnLevel).All())
}

// TestFeedPromotion_DisabledAtTicketIssuanceStopsWithoutWarning proves a switch
// that flips between selection and issuance is still the expected Disabled
// outcome: no warning, no ticket, and no repeated issuance for the rest of the
// request.
func TestFeedPromotion_DisabledAtTicketIssuanceStopsWithoutWarning(t *testing.T) {
	seller1, seller2 := uuid.New(), uuid.New()
	target1, target2 := uuid.New(), uuid.New()
	handoff := &scriptedHandoff{candidates: []contractApp.DeliveryCandidate{
		{ContractID: uuid.New(), SellerID: seller1, Kind: "internal", TargetType: "for_sale", TargetID: target1},
		{ContractID: uuid.New(), SellerID: seller2, Kind: "internal", TargetType: "for_sale", TargetID: target2},
	}}
	issuer := &recordingIssuer{err: deliveryApp.ErrDeliveryDisabled}
	core, logs := observer.New(zap.DebugLevel)
	fixture := &fixturePool{
		forSaleIDs: []uuid.UUID{target1, target2},
		sellerIDs:  []uuid.UUID{seller1, seller2},
	}
	inj := NewFeedPromotionInjector(handoff, nil, issuer, fixture, fixture, fixture, fixture, zap.New(core))

	organic := makeOrganic(8)
	got := inj.InjectPromotionsWithGeography(context.Background(), uuid.Nil, "", false, organic)

	require.Equal(t, organic, got)
	require.Equal(t, 1, issuer.calls, "disabled issuance must stop after the first card")
	require.Empty(t, logs.FilterLevelExact(zap.WarnLevel).All())
	require.NotEmpty(t, logs.FilterMessage("feed promotion: delivery disabled at ticket issuance, skipping remaining cards").All())
}
