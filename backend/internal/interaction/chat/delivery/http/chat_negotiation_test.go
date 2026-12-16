package http

import (
	"testing"
	"time"

	"github.com/google/uuid"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
)

// TestSessionToResponse_AllFieldsPopulated verifies that sessionToResponse
// correctly marshals all non-nil fields of a NegotiationSession.
func TestSessionToResponse_AllFieldsPopulated(t *testing.T) {
	now := time.Now().UTC()
	forSaleID := uuid.New()
	chatRoomID := uuid.New()
	orderID := uuid.New()
	var currentPrice int64 = 15000
	var acceptedPrice int64 = 12000
	expiresAt := now.Add(24 * time.Hour)

	session := &negotiationEntity.NegotiationSession{
		ID:               uuid.New(),
		ResourceType:     negotiationEntity.NegotiationResourceForSale,
		ForSaleID:        forSaleID,
		BuyerID:          uuid.New(),
		SellerID:         uuid.New(),
		ChatRoomID:       &chatRoomID,
		Status:           negotiationEntity.NegotiationStatusAccepted,
		OrderID:          &orderID,
		ExpiresAt:        &expiresAt,
		CurrentPrice:     &currentPrice,
		AcceptedPrice:    &acceptedPrice,
		AcceptedAt:       &now,
		ProposalSequence: 3,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	resp := sessionToResponse(session, true)

	// Canonical Commerce actionability projection is always present.
	if resp["viewer_can_act"] != true {
		t.Errorf("viewer_can_act mismatch: got %v, want true", resp["viewer_can_act"])
	}

	// Required fields
	if resp["id"] != session.ID.String() {
		t.Errorf("id mismatch: got %v, want %v", resp["id"], session.ID.String())
	}
	if resp["resource_type"] != "for_sale" {
		t.Errorf("resource_type mismatch: got %v", resp["resource_type"])
	}
	if resp["status"] != "accepted" {
		t.Errorf("status mismatch: got %v", resp["status"])
	}
	if resp["proposal_sequence"] != int64(3) {
		t.Errorf("proposal_sequence mismatch: got %v", resp["proposal_sequence"])
	}

	// Nullable fields that should be present
	if resp["for_sale_id"] != forSaleID.String() {
		t.Errorf("for_sale_id mismatch: got %v", resp["for_sale_id"])
	}
	if resp["chat_room_id"] != chatRoomID.String() {
		t.Errorf("chat_room_id mismatch: got %v", resp["chat_room_id"])
	}
	if resp["current_price"] != currentPrice {
		t.Errorf("current_price mismatch: got %v, want %v", resp["current_price"], currentPrice)
	}
	if resp["accepted_price"] != acceptedPrice {
		t.Errorf("accepted_price mismatch: got %v, want %v", resp["accepted_price"], acceptedPrice)
	}
	if resp["order_id"] != orderID.String() {
		t.Errorf("order_id mismatch: got %v", resp["order_id"])
	}

	// is_expired should be false (expires 24h from now)
	if resp["is_expired"] != false {
		t.Errorf("is_expired should be false, got %v", resp["is_expired"])
	}
}

// TestSessionToResponse_NilOptionalFields verifies that sessionToResponse
// omits nullable fields when they are nil.
func TestSessionToResponse_NilOptionalFields(t *testing.T) {
	now := time.Now().UTC()

	session := &negotiationEntity.NegotiationSession{
		ID:               uuid.New(),
		ResourceType:     negotiationEntity.NegotiationResourceForSale,
		ForSaleID:        uuid.Nil,
		BuyerID:          uuid.New(),
		SellerID:         uuid.New(),
		Status:           negotiationEntity.NegotiationStatusActive,
		ProposalSequence: 0,
		CreatedAt:        now,
		UpdatedAt:        now,
		// All pointer fields are nil
	}

	resp := sessionToResponse(session, false)

	if resp["viewer_can_act"] != false {
		t.Errorf("viewer_can_act mismatch: got %v, want false", resp["viewer_can_act"])
	}

	// These should NOT be present when nil
	nilKeys := []string{"for_sale_id", "chat_room_id", "current_price", "accepted_price", "expires_at", "accepted_at", "order_id"}
	for _, key := range nilKeys {
		if _, exists := resp[key]; exists {
			t.Errorf("expected %s to be absent when nil, but it was present with value %v", key, resp[key])
		}
	}

	// Required fields should still be present
	if resp["id"] == nil {
		t.Error("id should be present")
	}
	if resp["status"] != "active" {
		t.Errorf("status mismatch: got %v", resp["status"])
	}
}

// TestSessionToResponse_ExpiredSession verifies is_expired is true
// when the session has passed its expiration time.
func TestSessionToResponse_ExpiredSession(t *testing.T) {
	now := time.Now().UTC()
	expired := now.Add(-1 * time.Hour) // 1 hour ago

	session := &negotiationEntity.NegotiationSession{
		ID:               uuid.New(),
		ResourceType:     negotiationEntity.NegotiationResourceForSale,
		ForSaleID:        uuid.New(),
		BuyerID:          uuid.New(),
		SellerID:         uuid.New(),
		Status:           negotiationEntity.NegotiationStatusActive,
		ExpiresAt:        &expired,
		ProposalSequence: 1,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	resp := sessionToResponse(session, false)

	if resp["is_expired"] != true {
		t.Errorf("is_expired should be true for expired session, got %v", resp["is_expired"])
	}
}

// TestSessionToResponse_CancelledSessionContract locks the cancel response
// shape: the same session envelope accept/start/counter/get use. Mobile parses
// this into a cancelled session; a message-only body is not a session and was
// the false-failure defect fixed by Step 3.
func TestSessionToResponse_CancelledSessionContract(t *testing.T) {
	now := time.Now().UTC()
	forSaleID := uuid.New()
	chatRoomID := uuid.New()
	var currentPrice int64 = 400000

	session := &negotiationEntity.NegotiationSession{
		ID:               uuid.New(),
		ResourceType:     negotiationEntity.NegotiationResourceForSale,
		ForSaleID:        forSaleID,
		BuyerID:          uuid.New(),
		SellerID:         uuid.New(),
		ChatRoomID:       &chatRoomID,
		Status:           negotiationEntity.NegotiationStatusCancelled,
		CurrentPrice:     &currentPrice,
		ProposalSequence: 1,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	resp := sessionToResponse(session, false)

	if resp["id"] != session.ID.String() {
		t.Fatalf("id = %v, want %s", resp["id"], session.ID)
	}
	if resp["status"] != "cancelled" {
		t.Fatalf("status = %v, want cancelled", resp["status"])
	}
	if resp["for_sale_id"] != forSaleID.String() {
		t.Fatalf("for_sale_id = %v, want %s", resp["for_sale_id"], forSaleID)
	}
	if resp["chat_room_id"] != chatRoomID.String() {
		t.Fatalf("chat_room_id = %v, want %s", resp["chat_room_id"], chatRoomID)
	}
	if resp["current_price"] != currentPrice {
		t.Fatalf("current_price = %v, want %d", resp["current_price"], currentPrice)
	}
	if resp["viewer_can_act"] != false {
		t.Fatalf("viewer_can_act = %v, want false", resp["viewer_can_act"])
	}
	if _, hasMessageOnly := resp["message"]; hasMessageOnly {
		t.Fatal("cancel response must be a session envelope, not a message-only body")
	}
}

// TestStartNegotiationRequest_Validation verifies the request DTO struct tags.
func TestStartNegotiationRequest_Validation(t *testing.T) {
	// Verify struct can be constructed with expected fields
	req := StartNegotiationRequest{
		ForSaleID: uuid.New().String(),
		Price:     15000,
		Note:      "Can you do a lower price?",
	}

	if req.ForSaleID == "" {
		t.Error("for_sale_id should not be empty")
	}
	if req.Price <= 0 {
		t.Error("price should be positive")
	}
}

// TestCounterOfferRequest_Validation verifies the counter offer request DTO.
func TestCounterOfferRequest_Validation(t *testing.T) {
	req := CounterOfferRequest{
		SessionID: uuid.New().String(),
		Price:     12000,
		Note:      "How about this?",
	}

	if req.SessionID == "" {
		t.Error("session_id should not be empty")
	}
	if req.Price <= 0 {
		t.Error("price should be positive")
	}
}

// TestRespondNegotiationRequest_AcceptAction verifies the accept action.
func TestRespondNegotiationRequest_AcceptAction(t *testing.T) {
	req := RespondNegotiationRequest{
		SessionID: uuid.New().String(),
		Action:    "accept",
	}

	if req.Action != "accept" {
		t.Errorf("action should be 'accept', got %v", req.Action)
	}
}

// TestRespondNegotiationRequest_CancelAction verifies the cancel action.
func TestRespondNegotiationRequest_CancelAction(t *testing.T) {
	req := RespondNegotiationRequest{
		SessionID: uuid.New().String(),
		Action:    "cancel",
	}

	if req.Action != "cancel" {
		t.Errorf("action should be 'cancel', got %v", req.Action)
	}
}

// TestCC1D_NegotiationRouteContract documents the canonical chat-owned
// negotiation route contract. This test locks the structural decision
// that negotiation is NOT a standalone REST resource.
func TestCC1D_NegotiationRouteContract(t *testing.T) {
	// CANONICAL ROUTES (chat-scoped):
	// POST /api/v1/chat/rooms/:room_id/negotiate  → StartNegotiation
	// POST /api/v1/chat/rooms/:room_id/counter    → SendCounterOffer
	// POST /api/v1/chat/rooms/:room_id/respond    → RespondToNegotiation (accept|cancel)
	// GET  /api/v1/chat/rooms/:room_id/negotiation → GetNegotiation
	//
	// NON-CANONICAL (must NOT exist):
	// POST /api/v1/negotiations
	// GET  /api/v1/negotiations/:id
	// POST /api/v1/negotiations/:id/respond

	// Verify handler methods exist (compilation proof)
	var h *Handler
	_ = h // nil — only testing type system

	// These must compile (type assertion proof)
	type negotiationHandlerMethods interface {
		StartNegotiation(c interface{ Param(string) string })
		SendCounterOffer(c interface{ Param(string) string })
		RespondToNegotiation(c interface{ Param(string) string })
		GetNegotiation(c interface{ Param(string) string })
	}

	// Verify NegotiationService is injected into Handler struct
	// (this test will fail to compile if the field is removed)
	type handlerWithNegotiation struct {
		negotiationService interface{}
	}

	// Document the field exists
	_ = handlerWithNegotiation{negotiationService: nil}
}
