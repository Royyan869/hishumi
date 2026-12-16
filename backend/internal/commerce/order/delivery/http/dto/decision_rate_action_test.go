package dto

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
)

// CANONICAL RATE-ACTION CONTRACT TEST
//
// Locks the Decision V2 rate action (buyer → seller review submission from a
// completed order detail):
//   - offered ONLY for completed + buyer + VERIFIED-unrated (RatingExists=false)
//   - withheld for unknown rating fact (nil), already-rated (true), seller
//     perspective, and non-completed statuses
//   - endpoint/method/input_schema pinned to the POST /orders/:id/ratings
//     contract (rating_value required 1-5, comment optional)
//   - display next_action mirrors the executable action

func rateTestOrder(status entity.Status) *entity.Order {
	now := time.Now().Add(-time.Hour)
	return &entity.Order{
		ID:        uuid.New(),
		BuyerID:   uuid.New(),
		SellerID:  uuid.New(),
		Status:    status,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func rateTestInput(order *entity.Order, role string, ratingExists *bool) DecisionInput {
	return DecisionInput{
		OrderID:      order.ID,
		SellerID:     order.SellerID,
		Status:       order.Status,
		UpdatedAt:    order.UpdatedAt,
		Role:         role,
		RatingExists: ratingExists,
	}
}

func boolPtr(b bool) *bool { return &b }

func findRateAction(d *Decision) *Action {
	if d.PrimaryAction != nil && d.PrimaryAction.Type == ActionRate {
		return d.PrimaryAction
	}
	for i := range d.SecondaryActions {
		if d.SecondaryActions[i].Type == ActionRate {
			return &d.SecondaryActions[i]
		}
	}
	return nil
}

func TestRateAction_CompletedBuyerUnrated_OfferedAsPrimary(t *testing.T) {
	order := rateTestOrder(entity.StatusCompleted)
	decision := buildDecisionV2ForOrder(rateTestInput(order, "buyer", boolPtr(false)))

	action := findRateAction(decision)
	if action == nil {
		t.Fatal("completed + buyer + unrated must offer the rate action")
	}
	if decision.PrimaryAction == nil || decision.PrimaryAction.Type != ActionRate {
		t.Fatalf("rate must be the primary action, got %+v", decision.PrimaryAction)
	}
	wantEndpoint := "/api/v1/orders/" + order.ID.String() + "/ratings"
	if action.Endpoint != wantEndpoint {
		t.Errorf("endpoint = %q, want %q", action.Endpoint, wantEndpoint)
	}
	if action.Method != "POST" {
		t.Errorf("method = %q, want POST", action.Method)
	}
	if action.LabelKey != "action.rate_seller" {
		t.Errorf("label_key = %q, want action.rate_seller", action.LabelKey)
	}
	if !action.Enabled {
		t.Error("rate action must be enabled")
	}
	if action.Financial {
		t.Error("rate action must not be financial")
	}
	if action.RequiresIdempotency {
		t.Error("rate action must not require an idempotency key (natural UNIQUE(order_id) guard)")
	}

	// Input schema: rating_value required 1-5; comment optional.
	if action.InputSchema == nil {
		t.Fatal("rate action must carry an input schema")
	}
	fields := map[string]InputFieldDefinition{}
	for _, f := range action.InputSchema.Fields {
		fields[f.Key] = f
	}
	rv, ok := fields["rating_value"]
	if !ok {
		t.Fatal("input schema missing rating_value")
	}
	if rv.Type != InputTypeNumber {
		t.Errorf("rating_value type = %q, want number", rv.Type)
	}
	if rv.Validation == nil || rv.Validation.Required == nil || !*rv.Validation.Required {
		t.Error("rating_value must be required")
	}
	if rv.Validation == nil || rv.Validation.Min == nil || *rv.Validation.Min != 1 {
		t.Error("rating_value min must be 1")
	}
	if rv.Validation == nil || rv.Validation.Max == nil || *rv.Validation.Max != 5 {
		t.Error("rating_value max must be 5")
	}
	comment, ok := fields["comment"]
	if !ok {
		t.Fatal("input schema missing comment")
	}
	if comment.Type != InputTypeTextarea {
		t.Errorf("comment type = %q, want textarea", comment.Type)
	}
	if comment.Validation == nil || comment.Validation.Required == nil || *comment.Validation.Required {
		t.Error("comment must be optional")
	}

	// Display next_action mirrors the executable action.
	if decision.Display == nil || decision.Display.NextAction == nil {
		t.Fatal("display hints missing next action")
	}
	if decision.Display.NextAction.Type != ActionRate {
		t.Errorf("display next action type = %q, want rate", decision.Display.NextAction.Type)
	}
	if decision.Display.NextAction.LabelKey != "action.rate_seller" {
		t.Errorf("display next action label = %q, want action.rate_seller", decision.Display.NextAction.LabelKey)
	}
	if !decision.Display.NextAction.Enabled {
		t.Error("display next action must be enabled for the eligible buyer")
	}
}

func TestRateAction_WithheldUnlessVerifiedUnrated(t *testing.T) {
	cases := []struct {
		name         string
		status       entity.Status
		role         string
		ratingExists *bool
	}{
		{"unknown rating fact (nil)", entity.StatusCompleted, "buyer", nil},
		{"already rated (true)", entity.StatusCompleted, "buyer", boolPtr(true)},
		{"seller perspective", entity.StatusCompleted, "seller", boolPtr(false)},
		{"not completed — shipped", entity.StatusShipped, "buyer", boolPtr(false)},
		{"not completed — paid", entity.StatusPaid, "buyer", boolPtr(false)},
		{"refunded", entity.StatusRefunded, "buyer", boolPtr(false)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			order := rateTestOrder(tc.status)
			decision := buildDecisionV2ForOrder(rateTestInput(order, tc.role, tc.ratingExists))
			if action := findRateAction(decision); action != nil {
				t.Fatalf("rate action must be withheld, got %+v", action)
			}
			if tc.ratingExists != nil && *tc.ratingExists &&
				decision.Display != nil && decision.Display.NextAction != nil &&
				decision.Display.NextAction.Type == ActionRate {
				t.Error("display must not promise rate for an already-rated order")
			}
		})
	}
}

func TestRateAction_AlreadyRated_DisplayStaysOrderCompleted(t *testing.T) {
	order := rateTestOrder(entity.StatusCompleted)
	decision := buildDecisionV2ForOrder(rateTestInput(order, "buyer", boolPtr(true)))
	if decision.Display == nil || decision.Display.NextAction == nil {
		t.Fatal("display hints missing next action")
	}
	if decision.Display.NextAction.Type != ActionNone {
		t.Errorf("already-rated completed order next action = %q, want none", decision.Display.NextAction.Type)
	}
	if decision.Display.NextAction.LabelKey != "action.order_completed" {
		t.Errorf("already-rated next action label = %q, want action.order_completed", decision.Display.NextAction.LabelKey)
	}
	if decision.PrimaryAction != nil {
		t.Errorf("already-rated completed order must have no primary action, got %v", decision.PrimaryAction.Type)
	}
}

// TestRateAction_DetailResponseThreadsRatingFact proves the DETAIL response
// builder forwards the rating fact into the canonical decision builder.
func TestRateAction_DetailResponseThreadsRatingFact(t *testing.T) {
	order := rateTestOrder(entity.StatusCompleted)

	unrated := OrderToDetailResponseWithIdentity(
		order, order.BuyerID,
		"", "", "", "", "", "",
		nil, nil, false, nil, nil, nil, nil,
		boolPtr(false),
	)
	if unrated.Decision == nil || unrated.Decision.PrimaryAction == nil ||
		unrated.Decision.PrimaryAction.Type != ActionRate {
		t.Fatal("detail response with RatingExists=false must carry the rate action")
	}

	rated := OrderToDetailResponseWithIdentity(
		order, order.BuyerID,
		"", "", "", "", "", "",
		nil, nil, false, nil, nil, nil, nil,
		boolPtr(true),
	)
	if rated.Decision != nil && rated.Decision.PrimaryAction != nil &&
		rated.Decision.PrimaryAction.Type == ActionRate {
		t.Fatal("detail response with RatingExists=true must NOT carry the rate action")
	}

	unknown := OrderToDetailResponseWithIdentity(
		order, order.BuyerID,
		"", "", "", "", "", "",
		nil, nil, false, nil, nil, nil, nil,
		nil,
	)
	if unknown.Decision != nil && unknown.Decision.PrimaryAction != nil &&
		unknown.Decision.PrimaryAction.Type == ActionRate {
		t.Fatal("detail response with unknown rating fact must NOT carry the rate action")
	}
}
