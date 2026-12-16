package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	"github.com/hishumi/backend/pkg/rate"
	"go.uber.org/zap"
)

// ============================================================================
// DIRECT-CONVERSATION LIFECYCLE AUTHORITY
//
// The canonical contract: a direct conversation becomes persistent exactly
// when its first message is accepted (Service.SendDirectMessage), never when
// a chat surface is opened (Service.FindDirectRoom is read-only). These tests
// pin the service-side seam of that contract.
// ============================================================================

func newDirectLifecycleService(repo *roomUpdatedMockRepo, social *roomUpdatedMockSocialRepo, outbox *roomUpdatedMockOutbox) *Service {
	return &Service{
		db:          &roomUpdatedMockTransactor{tx: &roomUpdatedMockTx{}},
		repo:        repo,
		socialRepo:  social,
		outboxRepo:  outbox,
		rateLimiter: rate.NewRateLimiter(),
		log:         zap.NewNop(),
	}
}

func outboxCountsByType(outbox *roomUpdatedMockOutbox) map[string]int {
	counts := map[string]int{}
	for _, insert := range outbox.inserts {
		counts[insert.eventType]++
	}
	return counts
}

func TestFindDirectRoom_MissingPairDoesNotCreate(t *testing.T) {
	senderID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	recipientID := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	repo := &roomUpdatedMockRepo{getDirectRoomErr: chatRepo.ErrRoomNotFound}
	outbox := &roomUpdatedMockOutbox{}
	service := newDirectLifecycleService(repo, &roomUpdatedMockSocialRepo{}, outbox)

	room, err := service.FindDirectRoom(context.Background(), senderID, recipientID)
	if !errors.Is(err, chatRepo.ErrRoomNotFound) {
		t.Fatalf("err=%v want ErrRoomNotFound", err)
	}
	if room != nil {
		t.Fatal("expected nil room")
	}
	if repo.createRoomCalls != 0 {
		t.Fatalf("CreateRoom calls=%d want 0 (open must never persist)", repo.createRoomCalls)
	}
	if len(outbox.inserts) != 0 {
		t.Fatalf("outbox inserts=%d want 0", len(outbox.inserts))
	}
}

func TestFindDirectRoom_SelfChatRejected(t *testing.T) {
	userID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	repo := &roomUpdatedMockRepo{}
	service := newDirectLifecycleService(repo, &roomUpdatedMockSocialRepo{}, &roomUpdatedMockOutbox{})

	_, err := service.FindDirectRoom(context.Background(), userID, userID)
	if !errors.Is(err, chatRepo.ErrSelfChat) {
		t.Fatalf("err=%v want ErrSelfChat", err)
	}
	if repo.createRoomCalls != 0 {
		t.Fatalf("CreateRoom calls=%d want 0", repo.createRoomCalls)
	}
}

func TestFindDirectRoom_ExistingRoomReturned(t *testing.T) {
	senderID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	recipientID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	existing := &chatEntity.ChatRoom{
		ID:           uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
		RoomType:     chatEntity.RoomTypeDirect,
		ParticipantA: senderID,
		ParticipantB: recipientID,
	}

	repo := &roomUpdatedMockRepo{room: existing}
	service := newDirectLifecycleService(repo, &roomUpdatedMockSocialRepo{}, &roomUpdatedMockOutbox{})

	room, err := service.FindDirectRoom(context.Background(), senderID, recipientID)
	if err != nil {
		t.Fatalf("FindDirectRoom failed: %v", err)
	}
	if room == nil || room.ID != existing.ID {
		t.Fatalf("room=%v want existing room", room)
	}
	if repo.createRoomCalls != 0 {
		t.Fatalf("CreateRoom calls=%d want 0", repo.createRoomCalls)
	}
}

func TestSendDirectMessage_NewPairPersistsRoomAndMessageAsOneUnit(t *testing.T) {
	senderID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	recipientID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	body := "halo"

	repo := &roomUpdatedMockRepo{getDirectRoomErr: chatRepo.ErrRoomNotFound}
	outbox := &roomUpdatedMockOutbox{}
	service := newDirectLifecycleService(repo, &roomUpdatedMockSocialRepo{}, outbox)

	message, room, err := service.SendDirectMessage(
		context.Background(), senderID, recipientID,
		chatEntity.MessageTypeText, &body, nil, "key-1", nil, nil,
	)
	if err != nil {
		t.Fatalf("SendDirectMessage failed: %v", err)
	}
	if message == nil || room == nil {
		t.Fatal("expected message and room results")
	}
	if repo.createRoomCalls != 1 {
		t.Fatalf("CreateRoom calls=%d want 1", repo.createRoomCalls)
	}
	if repo.createMessageCalls != 1 {
		t.Fatalf("CreateMessage calls=%d want 1", repo.createMessageCalls)
	}
	if repo.updateRoomLastMessageAt != 1 {
		t.Fatalf("UpdateRoomLastMessageAt calls=%d want 1", repo.updateRoomLastMessageAt)
	}

	counts := outboxCountsByType(outbox)
	if counts["chat.room.created"] != 2 {
		t.Fatalf("chat.room.created=%d want 2 (one per participant)", counts["chat.room.created"])
	}
	if counts["chat.message.notification"] != 1 {
		t.Fatalf("chat.message.notification=%d want 1", counts["chat.message.notification"])
	}
	if counts["chat.room.updated"] != 2 {
		t.Fatalf("chat.room.updated=%d want 2", counts["chat.room.updated"])
	}
}

func TestSendDirectMessage_ExistingRoomIsNotRecreated(t *testing.T) {
	senderID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	recipientID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	body := "lanjut"
	existing := &chatEntity.ChatRoom{
		ID:           uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
		RoomType:     chatEntity.RoomTypeDirect,
		ParticipantA: senderID,
		ParticipantB: recipientID,
	}

	repo := &roomUpdatedMockRepo{room: existing}
	outbox := &roomUpdatedMockOutbox{}
	service := newDirectLifecycleService(repo, &roomUpdatedMockSocialRepo{}, outbox)

	message, room, err := service.SendDirectMessage(
		context.Background(), senderID, recipientID,
		chatEntity.MessageTypeText, &body, nil, "key-2", nil, nil,
	)
	if err != nil {
		t.Fatalf("SendDirectMessage failed: %v", err)
	}
	if message == nil || room.ID != existing.ID {
		t.Fatal("expected message in the existing room")
	}
	if repo.createRoomCalls != 0 {
		t.Fatalf("CreateRoom calls=%d want 0 (existing room)", repo.createRoomCalls)
	}
	if repo.createMessageCalls != 1 {
		t.Fatalf("CreateMessage calls=%d want 1", repo.createMessageCalls)
	}
	counts := outboxCountsByType(outbox)
	if counts["chat.room.created"] != 0 {
		t.Fatalf("chat.room.created=%d want 0 for an existing room", counts["chat.room.created"])
	}
}

func TestSendDirectMessage_FailedMessagePersistAbortsTheUnit(t *testing.T) {
	senderID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	recipientID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	body := " gagal"

	repo := &roomUpdatedMockRepo{
		getDirectRoomErr: chatRepo.ErrRoomNotFound,
		createMessageErr: errors.New("insert failed"),
	}
	outbox := &roomUpdatedMockOutbox{}
	service := newDirectLifecycleService(repo, &roomUpdatedMockSocialRepo{}, outbox)

	_, _, err := service.SendDirectMessage(
		context.Background(), senderID, recipientID,
		chatEntity.MessageTypeText, &body, nil, "key-3", nil, nil,
	)
	if err == nil {
		t.Fatal("expected error from failed message persist")
	}
	// The room insert and the message insert share ONE transaction: the tx
	// callback returning an error aborts the whole unit — the room row and
	// every in-tx outbox row (room.created, message events) roll back with
	// it, so a failed first send can never leave a phantom conversation or a
	// dangling notification. The real rollback is proven by the integration
	// test; here we pin the error propagation out of the shared tx seam.
	if repo.createMessageCalls != 1 {
		t.Fatalf("CreateMessage calls=%d want 1", repo.createMessageCalls)
	}
}

func TestSendDirectMessage_BlockedPairAbortsTheUnit(t *testing.T) {
	senderID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	recipientID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	body := "halo"

	repo := &roomUpdatedMockRepo{getDirectRoomErr: chatRepo.ErrRoomNotFound}
	outbox := &roomUpdatedMockOutbox{}
	service := newDirectLifecycleService(repo, &roomUpdatedMockSocialRepo{blocked: true}, outbox)

	_, _, err := service.SendDirectMessage(
		context.Background(), senderID, recipientID,
		chatEntity.MessageTypeText, &body, nil, "key-4", nil, nil,
	)
	if !errors.Is(err, chatRepo.ErrUserBlocked) {
		t.Fatalf("err=%v want ErrUserBlocked", err)
	}
	if repo.createMessageCalls != 0 {
		t.Fatalf("CreateMessage calls=%d want 0", repo.createMessageCalls)
	}
	// The room insert and its in-tx room.created outbox rows share the send
	// transaction: ErrUserBlocked aborts the tx and rolls all of it back, so
	// no phantom room and no dangling effect survive. (The real rollback is
	// proven by TestDirectLifecycle_FailedFirstSendLeavesNoPhantomRoom.)
}

func TestSendDirectMessage_SelfChatRejectedBeforeAnyWrite(t *testing.T) {
	userID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	body := "halo"

	repo := &roomUpdatedMockRepo{getDirectRoomErr: chatRepo.ErrRoomNotFound}
	service := newDirectLifecycleService(repo, &roomUpdatedMockSocialRepo{}, &roomUpdatedMockOutbox{})

	_, _, err := service.SendDirectMessage(
		context.Background(), userID, userID,
		chatEntity.MessageTypeText, &body, nil, "key-5", nil, nil,
	)
	if !errors.Is(err, chatRepo.ErrSelfChat) {
		t.Fatalf("err=%v want ErrSelfChat", err)
	}
	if repo.createRoomCalls != 0 || repo.createMessageCalls != 0 {
		t.Fatalf("writes occurred: rooms=%d messages=%d want 0/0",
			repo.createRoomCalls, repo.createMessageCalls)
	}
}

// Concurrent first-message sends between the same pair: the losing creator
// hits the (participant_a, participant_b, room_type) unique index, converges
// on the winner room through getOrCreateDirectRoomTx's ErrDuplicateRoom
// recovery, and still persists its own message into that room.
func TestSendDirectMessage_ConcurrentFirstSendsConvergeOnOneRoom(t *testing.T) {
	senderID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	recipientID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	body := "race"
	winner := &chatEntity.ChatRoom{
		ID:           uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
		RoomType:     chatEntity.RoomTypeDirect,
		ParticipantA: senderID,
		ParticipantB: recipientID,
	}

	repo := &roomUpdatedMockRepo{
		room: winner,
		// Lookup sequence: (1) SendDirectMessage pre-check miss,
		// (2) getOrCreateDirectRoomTx initial miss, (3) the re-fetch after
		// CreateRoomIfAbsent reports the winner already exists.
		getDirectRoomErrScript: []error{chatRepo.ErrRoomNotFound, chatRepo.ErrRoomNotFound, nil},
	}
	outbox := &roomUpdatedMockOutbox{}
	service := newDirectLifecycleService(repo, &roomUpdatedMockSocialRepo{}, outbox)

	message, room, err := service.SendDirectMessage(
		context.Background(), senderID, recipientID,
		chatEntity.MessageTypeText, &body, nil, "key-6", nil, nil,
	)
	if err != nil {
		t.Fatalf("SendDirectMessage failed: %v", err)
	}
	if room.ID != winner.ID {
		t.Fatalf("room=%v want winner room %s", room.ID, winner.ID)
	}
	if message.RoomID != winner.ID {
		t.Fatalf("message room=%v want winner room", message.RoomID)
	}
	if repo.createRoomIfAbsentCalls != 1 {
		t.Fatalf("CreateRoomIfAbsent calls=%d want 1", repo.createRoomIfAbsentCalls)
	}
	if repo.createMessageCalls != 1 {
		t.Fatalf("CreateMessage calls=%d want 1", repo.createMessageCalls)
	}
	// The winner room already existed from the racing transaction's point of
	// view: no second chat.room.created event may fire.
	counts := outboxCountsByType(outbox)
	if counts["chat.room.created"] != 0 {
		t.Fatalf("chat.room.created=%d want 0 after convergence", counts["chat.room.created"])
	}
}

// Replaying the same first-message command (same sender + idempotency key +
// fingerprint) must converge on the persisted message and must not provision
// anything again.
func TestSendDirectMessage_IdempotentReplayConverges(t *testing.T) {
	senderID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	recipientID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	body := "retry me"

	repo := &roomUpdatedMockRepo{getDirectRoomErr: chatRepo.ErrRoomNotFound}
	outbox := &roomUpdatedMockOutbox{}
	service := newDirectLifecycleService(repo, &roomUpdatedMockSocialRepo{}, outbox)

	first, room, err := service.SendDirectMessage(
		context.Background(), senderID, recipientID,
		chatEntity.MessageTypeText, &body, nil, "key-replay", nil, nil,
	)
	if err != nil {
		t.Fatalf("first send failed: %v", err)
	}
	// The room now exists for every subsequent lookup.
	repo.getDirectRoomErr = nil

	second, secondRoom, err := service.SendDirectMessage(
		context.Background(), senderID, recipientID,
		chatEntity.MessageTypeText, &body, nil, "key-replay", nil, nil,
	)
	if err != nil {
		t.Fatalf("replay failed: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("replay message=%v want original %v", second.ID, first.ID)
	}
	if secondRoom.ID != room.ID {
		t.Fatalf("replay room=%v want original room", secondRoom.ID)
	}
	if repo.createRoomCalls != 1 {
		t.Fatalf("CreateRoom calls=%d want 1", repo.createRoomCalls)
	}
	if repo.createMessageCalls != 1 {
		t.Fatalf("CreateMessage calls=%d want 1 (replay must not re-insert)", repo.createMessageCalls)
	}
	if repo.updateRoomLastMessageAt != 1 {
		t.Fatalf("UpdateRoomLastMessageAt calls=%d want 1", repo.updateRoomLastMessageAt)
	}
}
