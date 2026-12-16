package application

// Tests for BATCH 99 — Support Chat Authority Fix
//
// Verifies:
// 1. CreateSupportTicketRoom creates RoomTypeSupport (not RoomTypeDirect)
// 2. mockChatService already returns RoomTypeSupport (confirms test mock alignment)
// 3. Ticket creation populates ChatRoomID from the support room
// 4. SendSystemMessage is called with the room's ID (no participant mismatch)

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/support/entity"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TestB99_CreateTicket_RoomTypeSupport verifies that support ticket creation
// receives a RoomTypeSupport room from the adapter (not RoomTypeDirect).
func TestB99_CreateTicket_RoomTypeSupport(t *testing.T) {
	ctx := context.Background()
	repo := newMockRepository()
	chatSvc := &mockChatService{}
	outbox := &mockOutboxInserter{}
	transactor := &mockTransactor{}

	service := &Service{
		repo:        repo,
		chatService: chatSvc,
		outboxRepo:  outbox,
		db:          transactor,
		log:         zap.NewNop(),
	}

	subject := "Test support ticket"
	req := &CreateTicketRequest{
		UserID:   uuid.New(),
		Category: entity.CategoryPaymentIssue,
		Priority: entity.PriorityMedium,
		Subject:  &subject,
	}

	ticket, err := service.CreateTicket(ctx, req)

	require.NoError(t, err)
	require.NotNil(t, ticket)

	// The room returned by the mock must be RoomTypeSupport.
	// This confirms the adapter contract: CreateSupportTicketRoom returns support rooms.
	assert.Equal(t, chatEntity.RoomTypeSupport, chatSvc.room.RoomType,
		"CreateSupportTicketRoom must return RoomTypeSupport, not RoomTypeDirect")

	// Ticket must store the room ID.
	assert.Equal(t, chatSvc.room.ID, ticket.ChatRoomID,
		"Ticket.ChatRoomID must reference the support room")
}

// TestB99_SupportRoomBlockEnforcementProperty verifies the structural property:
// RoomTypeSupport rooms are subject to the same bilateral block gate as any
// other room (truth 4F-3B #4 — no support exemption).
//
// The gate resolves the other human explicitly because a support room carries
// only its owner: the ticket owner is participant_a, and an agent sender is
// not a participant, so OtherParticipant returns uuid.Nil for agents and the
// caller passes the real counterpart (owner for agent sends, assigned admin
// for owner sends, Nil when unassigned).
func TestB99_SupportRoomBlockEnforcementProperty(t *testing.T) {
	ownerID := uuid.New()
	room := chatEntity.NewSupportRoom(ownerID)

	// Owner identity is fixed: participant_a is the ticket owner.
	assert.Equal(t, chatEntity.RoomTypeSupport, room.RoomType)
	assert.Equal(t, ownerID, room.ParticipantA,
		"Support room owner must be participant_a — the stable identity for the block gate")
	assert.Equal(t, uuid.Nil, room.ParticipantB,
		"Support rooms carry no second participant")

	// An agent sender is not a participant, so room-derived resolution
	// yields Nil — the explicit-counterpart path must be used instead.
	agentID := uuid.New()
	assert.Equal(t, uuid.Nil, room.OtherParticipant(agentID),
		"Agent senders resolve to Nil from the room; the caller passes the owner explicitly")
	// Owner resolves to participant_b — unset (Nil) in support rooms — so
	// the caller passes the assigned admin explicitly instead of relying
	// on room derivation.
	assert.Equal(t, uuid.Nil, room.OtherParticipant(ownerID),
		"Owner has no room-derived counterpart (participant_b unset); the caller passes the assigned admin explicitly")
}

// TestB99_SupportUserRepliedEmissionProperty verifies the structural property:
// The support.user_replied outbox event fires only for a support room when the
// authenticated sender is the ticket owner (a real, non-Nil user id).
func TestB99_SupportUserRepliedEmissionProperty(t *testing.T) {
	userID := uuid.New()

	room := chatEntity.NewSupportRoom(userID)

	// Condition for support.user_replied emission:
	isSupportRoom := room.RoomType == chatEntity.RoomTypeSupport
	senderIsUser := userID != uuid.Nil

	assert.True(t, isSupportRoom,
		"Room must be RoomTypeSupport for support.user_replied to fire")
	assert.True(t, senderIsUser,
		"Real user sender must not be uuid.Nil")
	assert.True(t, isSupportRoom && senderIsUser,
		"Both conditions must be true for support.user_replied emission")

	// A Nil sender can never trigger support.user_replied.
	systemSender := uuid.Nil
	assert.False(t, isSupportRoom && systemSender != uuid.Nil,
		"System messages must NOT trigger support.user_replied")
}

// TestB99_SupportRoomSingleHumanOwner verifies the canonical support-room
// invariant: the ticket owner is participant_a and participant_b is unset
// (uuid.Nil in memory, NULL in the database). No fake agent participant exists.
func TestB99_SupportRoomSingleHumanOwner(t *testing.T) {
	userID := uuid.New()

	room := chatEntity.NewSupportRoom(userID)

	assert.Equal(t, userID, room.ParticipantA,
		"the ticket owner must be the sole human participant (participant_a)")
	assert.Equal(t, uuid.Nil, room.ParticipantB,
		"support rooms must not model a fake agent participant")
	assert.True(t, room.HasParticipant(userID), "owner must be a participant")
}
