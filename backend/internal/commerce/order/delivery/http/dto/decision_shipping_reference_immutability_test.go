package dto

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
)

// SHIPPING REFERENCE IMMUTABILITY CONTRACT
//
// Owner decision (Batch 02): a seller may set the shipping reference exactly
// once, inside the paid -> shipped transition. The reference is immutable after
// the order is shipped. Therefore the decision contract must never offer an
// "update tracking" action in ANY state or role, and must never advertise a
// shipping-reference update endpoint.
//
// Positive half of the contract: the seller still receives mark_shipped while
// the order is paid.

func shippingReferenceTestOrder(status entity.Status) *entity.Order {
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

func shippingReferenceTestInput(order *entity.Order, role string) DecisionInput {
	return DecisionInput{
		OrderID:          order.ID,
		SellerID:         order.SellerID,
		Status:           order.Status,
		UpdatedAt:        order.UpdatedAt,
		Role:             role,
		PaymentExpiresAt: time.Now().Add(time.Hour),
	}
}

func allShippedReferenceActions(decision *Decision) []Action {
	actions := make([]Action, 0, len(decision.SecondaryActions)+1)
	if decision.PrimaryAction != nil {
		actions = append(actions, *decision.PrimaryAction)
	}
	actions = append(actions, decision.SecondaryActions...)
	return actions
}

// TestDecision_NeverOffersUpdateTracking locks the owner decision across every
// order state and both perspectives. A shipped order is the critical case: it
// is exactly where the removed CTA used to appear.
func TestDecision_NeverOffersUpdateTracking(t *testing.T) {
	statuses := []entity.Status{
		entity.StatusPending,
		entity.StatusPaid,
		entity.StatusShipped,
		entity.StatusCompleted,
		entity.StatusCancelled,
		entity.StatusCancelledTimeout,
		entity.StatusRefunded,
		entity.StatusPartiallyRefunded,
		entity.StatusExpired,
	}

	for _, status := range statuses {
		for _, role := range []string{"seller", "buyer"} {
			t.Run(string(status)+"/"+role, func(t *testing.T) {
				order := shippingReferenceTestOrder(status)
				decision := buildDecisionV2ForOrder(shippingReferenceTestInput(order, role))

				for _, action := range allShippedReferenceActions(decision) {
					if string(action.Type) == "update_tracking" {
						t.Fatalf("update_tracking must never be offered, got %+v", action)
					}
					if action.LabelKey == "action.update_tracking" {
						t.Fatalf("action.update_tracking label must never be offered, got %+v", action)
					}
					if action.Endpoint == "/api/v1/orders/"+order.ID.String()+"/tracking" {
						t.Fatalf("phantom tracking endpoint must never be advertised, got %+v", action)
					}
				}
			})
		}
	}
}

// TestDecision_ShippedSellerHasNoEditableReferenceAction proves the exact
// regression: the seller viewing a shipped order gets no reference-edit CTA and
// no secondary action that targets the order tracking route.
func TestDecision_ShippedSellerHasNoEditableReferenceAction(t *testing.T) {
	order := shippingReferenceTestOrder(entity.StatusShipped)
	decision := buildDecisionV2ForOrder(shippingReferenceTestInput(order, "seller"))

	if decision.PrimaryAction != nil {
		t.Fatalf("shipped seller must not get a primary action, got %+v", decision.PrimaryAction)
	}
	if len(decision.SecondaryActions) != 0 {
		t.Fatalf("shipped seller must not get secondary actions, got %+v", decision.SecondaryActions)
	}
}

// TestDecision_PaidSellerKeepsMarkShippedAndBuyerDoesNot proves mark-shipped
// remains the single, seller-authorized reference write path.
func TestDecision_PaidSellerKeepsMarkShippedAndBuyerDoesNot(t *testing.T) {
	order := shippingReferenceTestOrder(entity.StatusPaid)

	sellerDecision := buildDecisionV2ForOrder(shippingReferenceTestInput(order, "seller"))
	if sellerDecision.PrimaryAction == nil {
		t.Fatal("paid seller must receive mark_shipped")
	}
	if sellerDecision.PrimaryAction.Type != ActionMarkShipped {
		t.Fatalf("paid seller primary = %q, want %q", sellerDecision.PrimaryAction.Type, ActionMarkShipped)
	}
	if sellerDecision.PrimaryAction.Endpoint != "/api/v1/orders/"+order.ID.String()+"/ship" {
		t.Fatalf("mark_shipped endpoint = %q", sellerDecision.PrimaryAction.Endpoint)
	}

	buyerDecision := buildDecisionV2ForOrder(shippingReferenceTestInput(order, "buyer"))
	for _, action := range allShippedReferenceActions(buyerDecision) {
		if action.Type == ActionMarkShipped {
			t.Fatalf("buyer must never receive mark_shipped, got %+v", action)
		}
	}
}
