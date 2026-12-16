package dto

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/stretchr/testify/assert"
)

// Addendum: extension CTA must not appear on day 1-4; it appears only inside
// the last 24 hours of the effective deadline.
func TestDecisionBuilder_ExtensionOnlyInLast24Hours(t *testing.T) {
	order := &entity.Order{
		ID:       uuid.New(),
		BuyerID:  uuid.New(),
		SellerID: uuid.New(),
		Status:   entity.StatusShipped,
	}
	day2 := time.Now().Add(72 * time.Hour)
	order.AutoReleaseAt = &day2
	in := decisionInputFromOrder(order, "buyer", false, nil, nil, true)
	decision := buildDecisionV2ForOrder(in)
	for _, a := range decision.SecondaryActions {
		assert.NotEqual(t, ActionExtendConfirmation, a.Type, "extension must not appear on day 2")
	}

	lastDay := time.Now().Add(12 * time.Hour)
	order.AutoReleaseAt = &lastDay
	in = decisionInputFromOrder(order, "buyer", false, nil, nil, true)
	decision = buildDecisionV2ForOrder(in)
	found := false
	for _, a := range decision.SecondaryActions {
		if a.Type == ActionExtendConfirmation {
			found = true
		}
	}
	assert.True(t, found, "extension must appear inside the last 24 hours")
}

// Active Resolution Case hides every ordinary lifecycle action.
func TestDecisionBuilder_ActiveCaseHidesExtensionAndCompletion(t *testing.T) {
	order := &entity.Order{
		ID:       uuid.New(),
		BuyerID:  uuid.New(),
		SellerID: uuid.New(),
		Status:   entity.StatusShipped,
	}
	lastDay := time.Now().Add(12 * time.Hour)
	order.AutoReleaseAt = &lastDay
	in := decisionInputFromOrder(order, "buyer", false, nil, nil, true)
	in.ResolutionCase = &ResolutionCaseSummary{ID: uuid.New(), Status: "awaiting_seller"}
	decision := buildDecisionV2ForOrder(in)
	assert.Equal(t, ActionViewResolution, decision.PrimaryAction.Type)
	for _, a := range decision.SecondaryActions {
		assert.NotEqual(t, ActionExtendConfirmation, a.Type)
		assert.NotEqual(t, ActionComplete, a.Type)
	}
}
