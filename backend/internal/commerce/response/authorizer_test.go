package response_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forSaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/internal/commerce/response"
	"github.com/hishumi/backend/pkg/db"
)

// ---------------------------------------------------------------------------
// Test doubles
// ---------------------------------------------------------------------------

type stubForSale struct {
	status     forSaleEntity.ForSaleStatus
	visibility forSaleEntity.ForSaleVisibility
}

type stubAuction struct {
	status auctionEntity.Status
}

type stubFPSGetter struct {
	fps map[uuid.UUID]stubForSale
}

func (g *stubFPSGetter) GetByID(_ context.Context, _ db.Tx, id uuid.UUID) (*forSaleEntity.ForSale, error) {
	f, ok := g.fps[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return &forSaleEntity.ForSale{
		Status:     f.status,
		Visibility: f.visibility,
	}, nil
}

type stubAuctionGetter struct {
	auctions map[uuid.UUID]stubAuction
}

func (g *stubAuctionGetter) GetByID(_ context.Context, _ db.Tx, id uuid.UUID) (*auctionEntity.Auction, error) {
	a, ok := g.auctions[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return &auctionEntity.Auction{
		Status: a.status,
	}, nil
}

// ---------------------------------------------------------------------------
// For Sale tests
// ---------------------------------------------------------------------------

func TestValidatePublicReference_ForSale_Private_Fails(t *testing.T) {
	fpsID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{fpsID: {status: forSaleEntity.ForSaleStatusActive, visibility: forSaleEntity.ForSaleVisibilityPrivate}}},
		&stubAuctionGetter{},
	)
	err := v.(response.PublicReferenceValidator).ValidatePublicReference(context.Background(), nil, response.ResourceTypeForSale, fpsID)
	require.ErrorIs(t, err, response.ErrResourceNotDisplayable)
}

func TestValidateChatReference_ForSale_Public_RemainsShareable(t *testing.T) {
	fpsID := uuid.New()
	viewerID, participantA, participantB := uuid.New(), uuid.New(), uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{fpsID: {status: forSaleEntity.ForSaleStatusActive, visibility: forSaleEntity.ForSaleVisibilityPublic}}},
		&stubAuctionGetter{},
	)

	err := v.(response.ChatReferenceValidator).ValidateChatReference(
		context.Background(), nil, response.ResourceTypeForSale, fpsID, viewerID, participantA, participantB, "support",
	)
	require.NoError(t, err, "Public For Sale references remain valid in existing non-direct Chat surfaces")
}

func TestValidateReference_ForSale_Active_Passes(t *testing.T) {
	fpsID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{fpsID: {status: forSaleEntity.ForSaleStatusActive}}},
		&stubAuctionGetter{},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeForSale, fpsID)
	require.NoError(t, err)
}

func TestValidateReference_ForSale_Sold_Fails(t *testing.T) {
	fpsID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{fpsID: {status: forSaleEntity.ForSaleStatusSold}}},
		&stubAuctionGetter{},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeForSale, fpsID)
	require.ErrorIs(t, err, response.ErrResourceNotDisplayable)
}

func TestValidateReference_ForSale_Withdrawn_Fails(t *testing.T) {
	fpsID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{fpsID: {status: forSaleEntity.ForSaleStatusWithdrawn}}},
		&stubAuctionGetter{},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeForSale, fpsID)
	require.ErrorIs(t, err, response.ErrResourceNotDisplayable)
}

func TestValidateReference_ForSale_NotFound_Fails(t *testing.T) {
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{}},
		&stubAuctionGetter{},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeForSale, uuid.New())
	require.ErrorIs(t, err, response.ErrResourceNotFound)
}

// ---------------------------------------------------------------------------
// Auction tests
// ---------------------------------------------------------------------------

func TestValidateReference_Auction_Scheduled_Passes(t *testing.T) {
	auctionID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{auctionID: {status: auctionEntity.StatusScheduled}}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, auctionID)
	require.NoError(t, err)
}

func TestValidateReference_Auction_Active_Passes(t *testing.T) {
	auctionID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{auctionID: {status: auctionEntity.StatusActive}}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, auctionID)
	require.NoError(t, err)
}

func TestValidateReference_Auction_Ended_Fails(t *testing.T) {
	auctionID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{auctionID: {status: auctionEntity.StatusEnded}}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, auctionID)
	require.ErrorIs(t, err, response.ErrResourceNotDisplayable)
}

func TestValidateReference_Auction_Cancelled_Fails(t *testing.T) {
	auctionID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{auctionID: {status: auctionEntity.StatusCancelled}}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, auctionID)
	require.ErrorIs(t, err, response.ErrResourceNotDisplayable)
}

func TestValidateReference_Auction_WaitingSettlement_Fails(t *testing.T) {
	auctionID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{auctionID: {status: auctionEntity.StatusWaitingSettlement}}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, auctionID)
	require.ErrorIs(t, err, response.ErrResourceNotDisplayable)
}

func TestValidateReference_Auction_NotFound_Fails(t *testing.T) {
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, uuid.New())
	require.ErrorIs(t, err, response.ErrResourceNotFound)
}

// ---------------------------------------------------------------------------
// Unsupported type
// ---------------------------------------------------------------------------

func TestValidateReference_UnsupportedType_Fails(t *testing.T) {
	v := response.NewValidator(&stubFPSGetter{}, &stubAuctionGetter{})
	err := v.ValidateReference(context.Background(), nil, response.ResourceType("profile"), uuid.New())
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported commerce resource type")
}

// ---------------------------------------------------------------------------
// Validator-level cross-caller behavior (NOT endpoint authorization)
//
// This validator API takes no caller identity. Surfaces that require seller
// capability or ownership — including the Comment commerce-reference endpoint —
// enforce those at their own boundary before calling the validator.
// ---------------------------------------------------------------------------

func TestValidateReference_ForSale_CallerlessValidatorPasses(t *testing.T) {
	// The validator does not receive a caller. Ownership/seller capability are
	// endpoint concerns and are not checked here.
	fpsID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{fpsID: {status: forSaleEntity.ForSaleStatusActive}}},
		&stubAuctionGetter{},
	)

	// Different user referencing — should pass
	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeForSale, fpsID)
	require.NoError(t, err)
}

func TestValidateReference_Auction_CallerlessValidatorPasses(t *testing.T) {
	auctionID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{auctionID: {status: auctionEntity.StatusActive}}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, auctionID)
	require.NoError(t, err)
}

// ---------------------------------------------------------------------------
// COUNTERFACTUAL PROOF: validator-level displayability locks
// ---------------------------------------------------------------------------
//
// These tests lock the validator contract only:
// - The validator checks existence + displayability
// - The validator has no caller identity, so it cannot check ownership or
//   seller capability
// - The Comment commerce-reference endpoint enforces seller capability and
//   ownership at its own boundary before this validator runs

// TestCounterfactual_ActorBReferencesActorAsActiveForSale locks:
// Actor B references Actor A's active ForSale → ALLOWED.
func TestCounterfactual_ActorBReferencesActorAsActiveForSale(t *testing.T) {
	actorA_FPS := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{actorA_FPS: {status: forSaleEntity.ForSaleStatusActive}}},
		&stubAuctionGetter{},
	)

	// Actor B (no identity passed to validator) references Actor A's resource.
	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeForSale, actorA_FPS)
	require.NoError(t, err, "Actor B MUST be allowed to reference Actor A's active ForSale")
}

// TestCounterfactual_ActorBReferencesActorAsScheduledAuction locks:
// Actor B references Actor A's scheduled Auction → ALLOWED.
func TestCounterfactual_ActorBReferencesActorAsScheduledAuction(t *testing.T) {
	auctionID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{auctionID: {status: auctionEntity.StatusScheduled}}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, auctionID)
	require.NoError(t, err, "Actor B MUST be allowed to reference Actor A's scheduled Auction")
}

// TestCounterfactual_ActorBReferencesActorAsActiveAuction locks:
// Actor B references Actor A's active Auction → ALLOWED.
func TestCounterfactual_ActorBReferencesActorAsActiveAuction(t *testing.T) {
	auctionID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{auctionID: {status: auctionEntity.StatusActive}}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, auctionID)
	require.NoError(t, err, "Actor B MUST be allowed to reference Actor A's active Auction")
}

// TestCounterfactual_NoSellerCapability_CanReference locks validator behavior:
// the validator passes a displayable resource because it receives no caller.
// The Comment endpoint denies non-sellers before this call; this test does not
// grant endpoint access.
func TestCounterfactual_NoSellerCapability_CanReference(t *testing.T) {
	fpsID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{fpsID: {status: forSaleEntity.ForSaleStatusActive}}},
		&stubAuctionGetter{},
	)

	// The validator API takes no callerID — it cannot check seller capability.
	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeForSale, fpsID)
	require.NoError(t, err, "validator must pass: it receives no caller identity")
}

// TestCounterfactual_NonExistentForSale_Rejected locks:
// Referencing a non-existent ForSale → REJECTED with ErrResourceNotFound.
func TestCounterfactual_NonExistentForSale_Rejected(t *testing.T) {
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{}},
		&stubAuctionGetter{},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeForSale, uuid.New())
	require.ErrorIs(t, err, response.ErrResourceNotFound, "non-existent ForSale MUST be rejected")
}

// TestCounterfactual_NonExistentAuction_Rejected locks:
// Referencing a non-existent Auction → REJECTED with ErrResourceNotFound.
func TestCounterfactual_NonExistentAuction_Rejected(t *testing.T) {
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, uuid.New())
	require.ErrorIs(t, err, response.ErrResourceNotFound, "non-existent Auction MUST be rejected")
}

// TestCounterfactual_NonDisplayableForSale_Rejected locks:
// Referencing a non-active ForSale → REJECTED with ErrResourceNotDisplayable.
func TestCounterfactual_NonDisplayableForSale_Rejected(t *testing.T) {
	fpsID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{fps: map[uuid.UUID]stubForSale{fpsID: {status: forSaleEntity.ForSaleStatusWithdrawn}}},
		&stubAuctionGetter{},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeForSale, fpsID)
	require.ErrorIs(t, err, response.ErrResourceNotDisplayable, "withdrawn ForSale MUST be rejected (not displayable)")
}

// TestCounterfactual_NonDisplayableAuction_Rejected locks:
// Referencing a non-discoverable Auction (e.g. lapsed, which never went
// live) → REJECTED with ErrResourceNotDisplayable.
func TestCounterfactual_NonDisplayableAuction_Rejected(t *testing.T) {
	auctionID := uuid.New()
	v := response.NewValidator(
		&stubFPSGetter{},
		&stubAuctionGetter{auctions: map[uuid.UUID]stubAuction{auctionID: {status: auctionEntity.StatusLapsed}}},
	)

	err := v.ValidateReference(context.Background(), nil, response.ResourceTypeAuction, auctionID)
	require.ErrorIs(t, err, response.ErrResourceNotDisplayable, "lapsed Auction MUST be rejected (not displayable)")
}
