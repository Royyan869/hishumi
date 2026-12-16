package http

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type stubShippingQuoteOfferEligibilityResolver struct {
	targets []chatApp.ShippingQuoteOfferTarget
	result  map[uuid.UUID]bool
	err     error
}

func (s *stubShippingQuoteOfferEligibilityResolver) ResolveShippingQuoteOfferEligibility(
	_ context.Context,
	_ uuid.UUID,
	targets []chatApp.ShippingQuoteOfferTarget,
) (map[uuid.UUID]bool, error) {
	s.targets = append(s.targets, targets...)
	if s.err != nil {
		return nil, s.err
	}
	return s.result, nil
}

func offerEligibilityProjection(t *testing.T) commerceshared.ResourceProjection {
	t.Helper()
	projection, err := commerceshared.NewLiveResourceProjection(
		commerceshared.ProjectionResourceTypeForSale,
		uuid.New(),
		commerceshared.ForSaleLivePayload{Title: "Koi"},
		commerceshared.ProjectionViewerCapabilities{CanView: true, CanManage: true},
	)
	require.NoError(t, err)
	return projection
}

func TestHydrateShippingQuoteOfferEligibility_AttachesPerMessageCapability(t *testing.T) {
	saleID := uuid.New()
	roomA := uuid.New()
	roomB := uuid.New()
	messageA := uuid.New()
	messageB := uuid.New()

	messages := []*chatEntity.ChatMessage{
		{ID: messageA, RoomID: roomA},
		{ID: messageB, RoomID: roomB},
	}
	occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		messageA: chatEntity.NewChatMessageResourceOccurrence(
			messageA,
			chatEntity.ResourceOccurrenceOperationDirectCommerceInsertChat,
			chatEntity.ResourceOccurrenceResourceTypeForSale,
			saleID,
			nil,
		),
		messageB: chatEntity.NewChatMessageResourceOccurrence(
			messageB,
			chatEntity.ResourceOccurrenceOperationDirectCommerceInsertChat,
			chatEntity.ResourceOccurrenceResourceTypeForSale,
			saleID,
			nil,
		),
	}

	projection := offerEligibilityProjection(t)
	projections := map[uuid.UUID]*commerceshared.ResourceProjection{
		messageA: &projection,
		messageB: &projection,
	}

	resolver := &stubShippingQuoteOfferEligibilityResolver{
		result: map[uuid.UUID]bool{messageA: true, messageB: false},
	}
	h := &Handler{
		log:                                   zap.NewNop(),
		shippingQuoteOfferEligibilityResolver: resolver,
	}

	h.hydrateShippingQuoteOfferEligibility(context.Background(), uuid.New(), messages, occurrences, projections)

	require.Len(t, resolver.targets, 2)
	require.Equal(t, messageA, resolver.targets[0].MessageID)
	require.Equal(t, roomA, resolver.targets[0].ChatID)
	require.Equal(t, "for_sale", resolver.targets[0].SourceType)
	require.Equal(t, saleID, resolver.targets[0].SourceID)

	require.True(t, projections[messageA].ViewerCapabilities.CanOfferShippingQuote)
	require.False(t, projections[messageB].ViewerCapabilities.CanOfferShippingQuote)
	// The shared source projection must never be mutated in place.
	require.False(t, projection.ViewerCapabilities.CanOfferShippingQuote)

	encoded, err := json.Marshal(projections[messageA])
	require.NoError(t, err)
	var wire map[string]any
	require.NoError(t, json.Unmarshal(encoded, &wire))
	caps, ok := wire["viewer_capabilities"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, caps["can_offer_shipping_quote"])
}

func TestHydrateShippingQuoteOfferEligibility_FailsClosedOnResolverError(t *testing.T) {
	saleID := uuid.New()
	roomID := uuid.New()
	messageID := uuid.New()
	messages := []*chatEntity.ChatMessage{{ID: messageID, RoomID: roomID}}
	occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		messageID: chatEntity.NewChatMessageResourceOccurrence(
			messageID,
			chatEntity.ResourceOccurrenceOperationDirectCommerceInsertChat,
			chatEntity.ResourceOccurrenceResourceTypeForSale,
			saleID,
			nil,
		),
	}
	projection := offerEligibilityProjection(t)
	projections := map[uuid.UUID]*commerceshared.ResourceProjection{messageID: &projection}
	h := &Handler{
		log: zap.NewNop(),
		shippingQuoteOfferEligibilityResolver: &stubShippingQuoteOfferEligibilityResolver{
			err: errors.New("commerce unavailable"),
		},
	}

	h.hydrateShippingQuoteOfferEligibility(context.Background(), uuid.New(), messages, occurrences, projections)

	require.False(t, projections[messageID].ViewerCapabilities.CanOfferShippingQuote)
}

func TestHydrateShippingQuoteOfferEligibility_SkipsNonCommerceResources(t *testing.T) {
	messageID := uuid.New()
	messages := []*chatEntity.ChatMessage{{ID: messageID, RoomID: uuid.New()}}
	occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		messageID: chatEntity.NewChatMessageResourceOccurrence(
			messageID,
			chatEntity.ResourceOccurrenceOperationShareToChat,
			chatEntity.ResourceOccurrenceResourceTypePost,
			uuid.New(),
			nil,
		),
	}
	projection := offerEligibilityProjection(t)
	projections := map[uuid.UUID]*commerceshared.ResourceProjection{messageID: &projection}
	resolver := &stubShippingQuoteOfferEligibilityResolver{result: map[uuid.UUID]bool{}}
	h := &Handler{
		log:                                   zap.NewNop(),
		shippingQuoteOfferEligibilityResolver: resolver,
	}

	h.hydrateShippingQuoteOfferEligibility(context.Background(), uuid.New(), messages, occurrences, projections)

	require.Empty(t, resolver.targets)
	require.False(t, projections[messageID].ViewerCapabilities.CanOfferShippingQuote)
}
