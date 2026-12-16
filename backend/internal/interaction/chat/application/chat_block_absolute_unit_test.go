package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/rate"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TASK 4F-3B §5A/§5D: bilateral block enforcement at unit level.
// Every send variant funnels through persistMessage's single unconditional
// gate (lock + bilateral ExistsBlock before insert), so each type is proven
// denied for a blocked pair in both directions.

type blockAbsoluteOrderReader struct {
	buyerID, sellerID uuid.UUID
	err               error
}

func (f *blockAbsoluteOrderReader) GetOrderParticipants(context.Context, db.Tx, uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	return f.buyerID, f.sellerID, f.err
}

func newBlockAbsoluteService(repo *roomUpdatedMockRepo, blocked bool, orderReader OrderOwnershipReader) *Service {
	return &Service{
		db:          &roomUpdatedMockTransactor{tx: &roomUpdatedMockTx{}},
		repo:        repo,
		socialRepo:  &roomUpdatedMockSocialRepo{blocked: blocked},
		outboxRepo:  &roomUpdatedMockOutbox{},
		rateLimiter: rate.NewRateLimiter(),
		orderReader: orderReader,
		log:         zap.NewNop(),
	}
}

func blockAbsoluteDirectRoom(a, b uuid.UUID) *chatEntity.ChatRoom {
	return &chatEntity.ChatRoom{
		ID:           uuid.New(),
		RoomType:     chatEntity.RoomTypeDirect,
		ParticipantA: a,
		ParticipantB: b,
	}
}

func TestBlockAbsolute_BilateralCreateDenied(t *testing.T) {
	newUser := uuid.New
	a, b := newUser(), newUser()
	repo := &roomUpdatedMockRepo{room: blockAbsoluteDirectRoom(a, b)}
	svc := newBlockAbsoluteService(repo, true, nil)

	if _, err := svc.GetOrCreateDirectRoom(context.Background(), a, b); !isUserBlockedErr(err) {
		t.Fatalf("A->B create err = %v, want ErrUserBlocked", err)
	}
	if _, err := svc.GetOrCreateDirectRoom(context.Background(), b, a); !isUserBlockedErr(err) {
		t.Fatalf("B->A create err = %v, want ErrUserBlocked", err)
	}
	if repo.createRoomCalls != 0 {
		t.Fatalf("createRoomCalls = %d, want 0 (denial precedes creation)", repo.createRoomCalls)
	}
}

func isUserBlockedErr(err error) bool {
	return err == chatRepo.ErrUserBlocked
}

func TestBlockAbsolute_BilateralSendDenied(t *testing.T) {
	newUser := uuid.New
	a, b := newUser(), newUser()
	repo := &roomUpdatedMockRepo{room: blockAbsoluteDirectRoom(a, b)}
	svc := newBlockAbsoluteService(repo, true, nil)
	body := "halo"

	if _, err := svc.SendMessage(context.Background(), repo.room.ID, a, chatEntity.MessageTypeText, &body, nil, uuid.NewString()); !isUserBlockedErr(err) {
		t.Fatalf("A send err = %v, want ErrUserBlocked", err)
	}
	if _, err := svc.SendMessage(context.Background(), repo.room.ID, b, chatEntity.MessageTypeText, &body, nil, uuid.NewString()); !isUserBlockedErr(err) {
		t.Fatalf("B send err = %v, want ErrUserBlocked", err)
	}
	if repo.createMessageCalls != 0 {
		t.Fatalf("createMessageCalls = %d, want 0 (gate precedes insert)", repo.createMessageCalls)
	}
}

func TestBlockAbsolute_MessageTypesDenied(t *testing.T) {
	newUser := uuid.New
	a, b := newUser(), newUser()
	newSvc := func() (*Service, *roomUpdatedMockRepo) {
		repo := &roomUpdatedMockRepo{room: blockAbsoluteDirectRoom(a, b)}
		return newBlockAbsoluteService(repo, true, nil), repo
	}
	body := "x"

	t.Run("negotiation type denied", func(t *testing.T) {
		svc, repo := newSvc()
		_, err := svc.SendMessage(context.Background(), repo.room.ID, a, chatEntity.MessageTypeNegotiationProposal, &body, nil, uuid.NewString())
		require.True(t, isUserBlockedErr(err), "got %v", err)
		assert.Equal(t, 0, repo.createMessageCalls)
	})

	t.Run("resource occurrence denied before occurrence handling", func(t *testing.T) {
		svc, repo := newSvc()
		occurrence := &chatEntity.ResourceOccurrenceIdentity{}
		_, err := svc.SendMessageWithResourceOccurrence(context.Background(), repo.room.ID, a, chatEntity.MessageTypeText, &body, nil, uuid.NewString(), nil, occurrence)
		require.True(t, isUserBlockedErr(err), "got %v", err)
		assert.Equal(t, 0, repo.createMessageCalls)
	})

	t.Run("system message denied for blocked pair", func(t *testing.T) {
		svc, repo := newSvc()
		err := svc.SendSystemMessage(context.Background(), repo.room.ID, a, "closed", uuid.NewString(), nil)
		require.True(t, isUserBlockedErr(err), "got %v", err)
		assert.Equal(t, 0, repo.createMessageCalls)
	})

	t.Run("retry with same key denied, not replayed", func(t *testing.T) {
		// First send while unblocked persists.
		repo := &roomUpdatedMockRepo{room: blockAbsoluteDirectRoom(a, b)}
		svc := newBlockAbsoluteService(repo, false, nil)
		key := uuid.NewString()
		_, err := svc.SendMessage(context.Background(), repo.room.ID, a, chatEntity.MessageTypeText, &body, nil, key)
		require.NoError(t, err)

		// Same idempotency key after a block must be denied, not replayed.
		blockedSvc := newBlockAbsoluteService(repo, true, nil)
		_, err = blockedSvc.SendMessage(context.Background(), repo.room.ID, a, chatEntity.MessageTypeText, &body, nil, key)
		require.True(t, isUserBlockedErr(err), "got %v", err)
	})
}

func TestBlockAbsolute_SupportEnforcement(t *testing.T) {
	newUser := uuid.New
	owner, agent := newUser(), newUser()

	t.Run("agent send denied when blocked with owner", func(t *testing.T) {
		repo := &roomUpdatedMockRepo{room: chatEntity.NewSupportRoom(owner)}
		svc := newBlockAbsoluteService(repo, true, nil)
		_, err := svc.SendSupportMessage(context.Background(), repo.room.ID, agent, "balasan", uuid.NewString(), owner)
		require.True(t, isUserBlockedErr(err), "got %v", err)
		assert.Equal(t, 0, repo.createMessageCalls)
	})

	t.Run("owner send denied when blocked with assigned admin", func(t *testing.T) {
		repo := &roomUpdatedMockRepo{room: chatEntity.NewSupportRoom(owner)}
		svc := newBlockAbsoluteService(repo, true, nil)
		_, err := svc.SendSupportMessage(context.Background(), repo.room.ID, owner, "tolong", uuid.NewString(), agent)
		require.True(t, isUserBlockedErr(err), "got %v", err)
		assert.Equal(t, 0, repo.createMessageCalls)
	})

	t.Run("owner send to unassigned ticket allowed without counterpart", func(t *testing.T) {
		repo := &roomUpdatedMockRepo{room: chatEntity.NewSupportRoom(owner)}
		svc := newBlockAbsoluteService(repo, false, nil)
		msg, err := svc.SendSupportMessage(context.Background(), repo.room.ID, owner, "tolong", uuid.NewString(), uuid.Nil)
		require.NoError(t, err)
		require.NotNil(t, msg)
	})
}

func TestBlockAbsolute_OrderLinkDenied(t *testing.T) {
	newUser := uuid.New
	buyer, seller := newUser(), newUser()
	orderID := uuid.New()

	t.Run("explicit link denied under block", func(t *testing.T) {
		room := blockAbsoluteDirectRoom(buyer, seller)
		repo := &roomUpdatedMockRepo{room: room}
		svc := newBlockAbsoluteService(repo, true, &blockAbsoluteOrderReader{buyerID: buyer, sellerID: seller})
		_, err := svc.LinkOrderToChat(context.Background(), room.ID, orderID, buyer)
		require.True(t, isUserBlockedErr(err), "got %v", err)
		assert.Equal(t, 0, repo.updateLinkedOrderIDCalls)
	})

	t.Run("auto-link denied under block", func(t *testing.T) {
		repo := &roomUpdatedMockRepo{room: blockAbsoluteDirectRoom(buyer, seller)}
		svc := newBlockAbsoluteService(repo, true, nil)
		_, err := svc.AutoLinkOrderToDirectRoom(context.Background(), buyer, seller, orderID)
		require.True(t, isUserBlockedErr(err), "got %v", err)
		assert.Equal(t, 0, repo.createRoomCalls, "denial must precede room ensure")
		assert.Equal(t, 0, repo.updateLinkedOrderIDCalls)
	})
}
