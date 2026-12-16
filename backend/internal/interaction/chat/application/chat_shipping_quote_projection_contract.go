package application

import (
	"context"

	"github.com/google/uuid"
)

// ShippingQuoteProjection is the viewer-scoped availability/actionability of a
// shipping quote as projected into a conversation message.
//
// The values are produced by the Shipping commerce authority (quote lifecycle +
// buyer eligibility). Conversation surfaces only RENDER them; they must never
// compute "is this the current/actionable quote" themselves, and must never
// derive buyer/seller identity.
type ShippingQuoteProjection struct {
	// Lifecycle is the read-time Shipping lifecycle for the badge:
	// active | expired | used | superseded | invalid | unavailable.
	Lifecycle        string
	IsCurrent        bool
	ViewerActionable bool
}

// ShippingQuoteProjectionResolver resolves viewer-scoped shipping quote
// projections for a BATCH of quotes (keyed by quote id) in one call.
//
// This is the conversation-side port. It is defined here (Chat owns the shape
// it consumes) and implemented in wiring by the Shipping commerce authority, so
// Chat does not import Shipping internals and never becomes Commerce authority.
type ShippingQuoteProjectionResolver interface {
	ResolveShippingQuoteProjections(
		ctx context.Context,
		viewerID uuid.UUID,
		quoteIDs []uuid.UUID,
	) (map[uuid.UUID]ShippingQuoteProjection, error)
}

// ShippingQuoteOfferTarget is one conversation resource (a for_sale or auction
// bubble) for which Chat asks Commerce whether the viewer may offer a Shipping
// Quote. MessageID is the result key; ChatID supplies the room/recipient
// context and is never used to derive eligibility on the client.
type ShippingQuoteOfferTarget struct {
	MessageID  uuid.UUID
	ChatID     uuid.UUID
	SourceType string
	SourceID   uuid.UUID
}

// ShippingQuoteOfferEligibilityResolver is the conversation-side port for the
// seller's Shipping Quote offer capability. Implemented in wiring by the
// Shipping commerce authority; Chat only transports the boolean answer.
type ShippingQuoteOfferEligibilityResolver interface {
	ResolveShippingQuoteOfferEligibility(
		ctx context.Context,
		viewerID uuid.UUID,
		targets []ShippingQuoteOfferTarget,
	) (map[uuid.UUID]bool, error)
}
