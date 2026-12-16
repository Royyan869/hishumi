package dto

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/stretchr/testify/assert"
)

// CANONICAL ONE-DOOR: shipped buyer sees complete + exactly one open_resolution
// action. The removed refund/dispute intakes must never be emitted.
func TestDecisionBuilder_ShippedBuyerHasOneProblemDoor(t *testing.T) {
	order := &entity.Order{
		ID:       uuid.New(),
		BuyerID:  uuid.New(),
		SellerID: uuid.New(),
		Status:   entity.StatusShipped,
	}
	decision := buildDecisionV2ForOrder(decisionInputFromOrder(order, "buyer", false, nil, nil, true))

	types := map[AllowedAction]bool{}
	for _, a := range decision.SecondaryActions {
		types[a.Type] = true
	}
	assert.True(t, types[ActionOpenResolution], "one problem intake must be visible")
	assert.False(t, types["request_refund"], "separate refund intake must not exist")
	assert.False(t, types["open_dispute"], "separate dispute intake must not exist")
	assert.Equal(t, ActionComplete, decision.PrimaryAction.Type)
}

// An active case owns the action surface: no complete, no second case.
func TestDecisionBuilder_ActiveResolutionCaseOwnsSurface(t *testing.T) {
	order := &entity.Order{
		ID:       uuid.New(),
		BuyerID:  uuid.New(),
		SellerID: uuid.New(),
		Status:   entity.StatusShipped,
	}
	in := decisionInputFromOrder(order, "buyer", false, nil, nil, true)
	in.ResolutionCase = &ResolutionCaseSummary{ID: uuid.New(), Status: "awaiting_seller"}
	decision := buildDecisionV2ForOrder(in)

	assert.Equal(t, ActionViewResolution, decision.PrimaryAction.Type)
	for _, a := range decision.SecondaryActions {
		assert.NotEqual(t, ActionComplete, a.Type)
		assert.NotEqual(t, ActionOpenResolution, a.Type)
	}
}

func TestDecisionBuilder_SellerCanRespondToActiveCase(t *testing.T) {
	order := &entity.Order{
		ID:       uuid.New(),
		BuyerID:  uuid.New(),
		SellerID: uuid.New(),
		Status:   entity.StatusShipped,
	}
	in := decisionInputFromOrder(order, "seller", false, nil, nil, true)
	in.ResolutionCase = &ResolutionCaseSummary{ID: uuid.New(), Status: "awaiting_seller"}
	decision := buildDecisionV2ForOrder(in)

	assert.Equal(t, ActionRespondResolution, decision.PrimaryAction.Type)
}
