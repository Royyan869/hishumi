//go:build integration

package http

import (
	"context"
	"errors"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"testing"
	"time"

	"github.com/google/uuid"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatInfraRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	notificationpkg "github.com/hishumi/backend/internal/interaction/notification"
	notificationEntity "github.com/hishumi/backend/internal/interaction/notification/entity"
	notificationRepoImpl "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	socialInfraRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/rate"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TASK 3 — CHAT READ COMPLETES CHAT NOTIFICATIONS (one transaction).
//
// Proves that POST /chat/rooms/:id/read (service MarkAsRead) marks ONLY the
// chat_message notifications of the room being read, atomically with the
// chat read-state upsert:
//   - other rooms' chat notifications stay unread;
//   - non-chat notifications stay unread;
//   - a failing notification sync rolls back the chat read state too.

type notifSyncFixture struct {
	tdb       *testdb.TestDB
	appDB     *db.DB
	service   *chatApp.Service
	chatRepo  chatRepo.Repository
	notifRepo notificationpkg.Repository
	syncer    *notificationpkg.ChatRoomReadSyncer

	recipient uuid.UUID // u1 — the viewer who reads rooms
	senderA   uuid.UUID // u2 — other participant of room1
	senderB   uuid.UUID // u3 — other participant of room2

	room1 uuid.UUID // u1 <-> u2
	room2 uuid.UUID // u1 <-> u3
}

type notifSyncRecordingOutbox struct{}

func (notifSyncRecordingOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	return nil
}

// notifSyncFailingSyncer forces the notification half of the combined
// operation to fail so rollback of the chat half can be proven.
type notifSyncFailingSyncer struct {
	err error
}

func (f *notifSyncFailingSyncer) MarkChatRoomNotificationsRead(
	context.Context, db.Tx, uuid.UUID, uuid.UUID, time.Time, *uuid.UUID,
) error {
	return f.err
}

func newNotifSyncFixture(t *testing.T) *notifSyncFixture {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	appDB := db.NewFromPool(tdb.Pool())
	chatRepository := chatInfraRepo.NewChatRepository()
	notifRepository := notificationRepoImpl.NewNotificationRepository()
	syncer := &notificationpkg.ChatRoomReadSyncer{Repo: notifRepository}

	service := chatApp.NewService(
		appDB,
		chatRepository,
		socialInfraRepo.NewSocialRepository(),
		notifSyncRecordingOutbox{},
		rate.NewRateLimiter(),
		nil,
		nil,
		nil,
		zap.NewNop(),
	)
	service.SetChatNotificationReadSyncer(syncer)

	f := &notifSyncFixture{
		tdb:       tdb,
		appDB:     appDB,
		service:   service,
		chatRepo:  chatRepository,
		notifRepo: notifRepository,
		syncer:    syncer,
		recipient: notifSyncSeedUser(t, appDB),
		senderA:   notifSyncSeedUser(t, appDB),
		senderB:   notifSyncSeedUser(t, appDB),
	}
	f.room1 = notifSyncSeedRoom(t, appDB, f.recipient, f.senderA)
	f.room2 = notifSyncSeedRoom(t, appDB, f.recipient, f.senderB)
	return f
}

func notifSyncSeedUser(t *testing.T, appDB *db.DB) uuid.UUID {
	t.Helper()

	userID := uuid.New()
	_, err := appDB.Pool().Exec(context.Background(),
		`INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
		 VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())`,
		userID, "fb-"+userID.String(), userID.String()+"@test.invalid",
	)
	require.NoError(t, err)
	return userID
}

func notifSyncSeedRoom(t *testing.T, appDB *db.DB, a, b uuid.UUID) uuid.UUID {
	t.Helper()

	if a.String() > b.String() {
		a, b = b, a
	}
	roomID := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err := appDB.Pool().Exec(context.Background(), `
		INSERT INTO chat_rooms (
			id, room_type, participant_a, participant_b, created_at, updated_at, last_message_at
		)
		VALUES ($1, 'direct', $2, $3, $4, $4, $4)
	`, roomID, a, b, now)
	require.NoError(t, err)
	return roomID
}

func notifSyncSeedMessage(t *testing.T, appDB *db.DB, roomID, senderID uuid.UUID) uuid.UUID {
	t.Helper()

	id, err := notifSyncInsertMessage(context.Background(), appDB, roomID, senderID, time.Now().UTC().Truncate(time.Microsecond))
	require.NoError(t, err)
	return id
}

func notifSyncInsertMessage(
	ctx context.Context,
	appDB *db.DB,
	roomID, senderID uuid.UUID,
	createdAt time.Time,
) (uuid.UUID, error) {
	messageID := uuid.New()
	body := "hello"
	attachment := "{}"
	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO chat_messages (
			id, room_id, sender_id, message_type, body, attachment_json,
			idempotency_key, command_fingerprint, created_at
		)
		VALUES ($1, $2, $3, 'text', $4, $5::jsonb, $6, $7, $8)
	`,
		messageID, roomID, senderID, body, attachment,
		uuid.NewString(),
		chatEntity.ComputeCommandFingerprint(senderID, chatEntity.MessageTypeText, &body, map[string]interface{}{}, nil),
		createdAt,
	)
	if err != nil {
		return uuid.Nil, err
	}
	return messageID, nil
}

func notifSyncSeedMessageAt(
	t *testing.T,
	appDB *db.DB,
	roomID, senderID uuid.UUID,
	createdAt time.Time,
) uuid.UUID {
	t.Helper()

	id, err := notifSyncInsertMessage(context.Background(), appDB, roomID, senderID, createdAt)
	require.NoError(t, err)
	return id
}

// notifSyncSeedChatNotification writes the exact row the production producer
// (handleChatMessage) writes: type=chat_message, entity_id=room, and
// data.messageId naming the message the notification is about. The boundary
// sync relies on that identity; a row without it cannot prove coverage and is
// deliberately left unread.
func notifSyncSeedChatNotification(
	t *testing.T,
	f *notifSyncFixture,
	recipientID, senderID, roomID, messageID uuid.UUID,
) uuid.UUID {
	t.Helper()

	id, err := notifSyncInsertChatNotification(
		context.Background(), f, recipientID, senderID, roomID, messageID,
	)
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, id)
	return id
}

func notifSyncInsertChatNotification(
	ctx context.Context,
	f *notifSyncFixture,
	recipientID, senderID, roomID, messageID uuid.UUID,
) (uuid.UUID, error) {
	var id uuid.UUID
	err := f.appDB.WithTx(ctx, func(tx db.Tx) error {
		var insertErr error
		id, _, insertErr = f.notifRepo.Insert(ctx, tx,
			notificationEntity.NewNotification(
				recipientID,
				notificationEntity.UserActor(senderID),
				notificationEntity.TypeChatMessage,
				roomID,
				map[string]interface{}{"messageId": messageID.String()},
			),
		)
		return insertErr
	})
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func notifSyncSeedNonChatNotification(
	t *testing.T,
	f *notifSyncFixture,
	recipientID, actorID uuid.UUID,
) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	err := f.appDB.WithTx(context.Background(), func(tx db.Tx) error {
		var insertErr error
		id, _, insertErr = f.notifRepo.Insert(context.Background(), tx,
			notificationEntity.NewNotification(
				recipientID,
				notificationEntity.UserActor(actorID),
				notificationEntity.TypeOrderCreated,
				uuid.New(), // order id — unrelated entity
				map[string]interface{}{},
			),
		)
		return insertErr
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, id)
	return id
}

func notifSyncIsRead(t *testing.T, f *notifSyncFixture, notificationID uuid.UUID) bool {
	t.Helper()

	var isRead bool
	err := f.appDB.Pool().QueryRow(context.Background(),
		"SELECT is_read FROM notifications WHERE id = $1", notificationID,
	).Scan(&isRead)
	require.NoError(t, err)
	return isRead
}

func notifSyncHasReadState(t *testing.T, f *notifSyncFixture, roomID, userID uuid.UUID) bool {
	t.Helper()

	var exists bool
	err := f.appDB.Pool().QueryRow(context.Background(),
		"SELECT EXISTS (SELECT 1 FROM chat_read_states WHERE room_id = $1 AND user_id = $2)",
		roomID, userID,
	).Scan(&exists)
	require.NoError(t, err)
	return exists
}

// TestChatRead_CompletesOnlyThatRoomsChatNotifications covers Cases 1-3:
// reading room1 marks room1's chat notification read, while room2's chat
// notification and the non-chat notification stay unread.
func TestChatRead_CompletesOnlyThatRoomsChatNotifications(t *testing.T) {
	f := newNotifSyncFixture(t)
	ctx := context.Background()

	messageRoom1 := notifSyncSeedMessage(t, f.appDB, f.room1, f.senderA)
	messageRoom2 := notifSyncSeedMessage(t, f.appDB, f.room2, f.senderB)

	notifRoom1 := notifSyncSeedChatNotification(t, f, f.recipient, f.senderA, f.room1, messageRoom1)
	notifRoom2 := notifSyncSeedChatNotification(t, f, f.recipient, f.senderB, f.room2, messageRoom2)
	notifPayment := notifSyncSeedNonChatNotification(t, f, f.recipient, f.senderA)

	require.False(t, notifSyncIsRead(t, f, notifRoom1))
	require.False(t, notifSyncIsRead(t, f, notifRoom2))
	require.False(t, notifSyncIsRead(t, f, notifPayment))

	_, err := f.service.MarkAsRead(ctx, f.room1, f.recipient, nil)
	require.NoError(t, err)

	// Chat authority: read state advanced for room1.
	require.True(t, notifSyncHasReadState(t, f, f.room1, f.recipient))

	// Case 1: room1's chat notification completed.
	require.True(t, notifSyncIsRead(t, f, notifRoom1),
		"the read room's chat notification must be marked read")

	// Case 2: the OTHER room's chat notification stays unread.
	require.False(t, notifSyncIsRead(t, f, notifRoom2),
		"a different room's chat notification must stay unread")

	// Case 3: the non-chat notification stays unread.
	require.False(t, notifSyncIsRead(t, f, notifPayment),
		"a non-chat notification must stay unread")
}

// TestChatRead_CompletesEveryChatNotificationForTheRoom (Case 4): the chat
// read semantic is ROOM-level, so every chat_message notification for
// (recipient, room) completes — regardless of which actor produced it.
// (The producer's per-(sender,room) dedup usually caps this at one row; the
// sync must still be room-scoped, not row-scoped.)
func TestChatRead_CompletesEveryChatNotificationForTheRoom(t *testing.T) {
	f := newNotifSyncFixture(t)
	ctx := context.Background()

	message := notifSyncSeedMessage(t, f.appDB, f.room1, f.senderA)

	notifFromSender := notifSyncSeedChatNotification(t, f, f.recipient, f.senderA, f.room1, message)

	// Second chat_message row for the SAME room under a different actor key,
	// about the SAME already-covered message.
	var notifFromSystem uuid.UUID
	err := f.appDB.WithTx(ctx, func(tx db.Tx) error {
		id, _, insertErr := f.notifRepo.Insert(ctx, tx,
			notificationEntity.NewNotification(
				f.recipient,
				notificationEntity.SystemActor(),
				notificationEntity.TypeChatMessage,
				f.room1,
				map[string]interface{}{"messageId": message.String()},
			),
		)
		notifFromSystem = id
		return insertErr
	})
	require.NoError(t, err)
	require.False(t, notifSyncIsRead(t, f, notifFromSender))
	require.False(t, notifSyncIsRead(t, f, notifFromSystem))

	_, err = f.service.MarkAsRead(ctx, f.room1, f.recipient, nil)
	require.NoError(t, err)

	require.True(t, notifSyncIsRead(t, f, notifFromSender))
	require.True(t, notifSyncIsRead(t, f, notifFromSystem),
		"every chat_message notification covered by the boundary must complete")
}

// TestChatRead_NotificationSyncFailureRollsBackChatRead (Case 5): one failed
// combined operation leaves BOTH authorities unchanged — no partial commit.
func TestChatRead_NotificationSyncFailureRollsBackChatRead(t *testing.T) {
	f := newNotifSyncFixture(t)
	ctx := context.Background()

	message := notifSyncSeedMessage(t, f.appDB, f.room1, f.senderA)
	notifRoom1 := notifSyncSeedChatNotification(t, f, f.recipient, f.senderA, f.room1, message)

	// Force the notification half to fail inside the same transaction.
	f.service.SetChatNotificationReadSyncer(&notifSyncFailingSyncer{
		err: errors.New("forced notification sync failure"),
	})

	_, err := f.service.MarkAsRead(ctx, f.room1, f.recipient, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forced notification sync failure")

	// Chat read state rolled back.
	require.False(t, notifSyncHasReadState(t, f, f.room1, f.recipient),
		"a failed combined operation must not leave chat read committed")

	// Notification read state rolled back (never marked).
	require.False(t, notifSyncIsRead(t, f, notifRoom1),
		"a failed combined operation must not leave the notification read")

	// Recovery: restore the real syncer — the retry succeeds atomically.
	f.service.SetChatNotificationReadSyncer(f.syncer)
	_, err = f.service.MarkAsRead(ctx, f.room1, f.recipient, nil)
	require.NoError(t, err)
	require.True(t, notifSyncHasReadState(t, f, f.room1, f.recipient))
	require.True(t, notifSyncIsRead(t, f, notifRoom1))
}

// TestChatRead_PartialBoundaryLeavesNewerNotificationUnread proves the sync is
// boundary-aware, not room-wide: a notification produced for a message after
// the displayed read boundary stays unread. Reading through the newer message
// completes it.
func TestChatRead_PartialBoundaryLeavesNewerNotificationUnread(t *testing.T) {
	f := newNotifSyncFixture(t)
	ctx := context.Background()

	displayedAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
	newerAt := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Microsecond)
	displayed := notifSyncSeedMessageAt(t, f.appDB, f.room1, f.senderA, displayedAt)
	newer := notifSyncSeedMessageAt(t, f.appDB, f.room1, f.senderB, newerAt)

	notifDisplayed := notifSyncSeedChatNotification(t, f, f.recipient, f.senderA, f.room1, displayed)
	notifNewer := notifSyncSeedChatNotification(t, f, f.recipient, f.senderB, f.room1, newer)

	_, err := f.service.MarkAsRead(ctx, f.room1, f.recipient, &displayed)
	require.NoError(t, err)

	require.True(t, notifSyncIsRead(t, f, notifDisplayed),
		"the notification for the displayed message must be read")
	require.False(t, notifSyncIsRead(t, f, notifNewer),
		"the notification for a message after the boundary must stay unread")

	// Explicit mark-all now covers the newer message too.
	_, err = f.service.MarkAsRead(ctx, f.room1, f.recipient, nil)
	require.NoError(t, err)
	require.True(t, notifSyncIsRead(t, f, notifNewer))
}

// TestChatRead_ConcurrentNewerNotificationInsertStaysUnread runs the read sync
// and the insertion of a newer message + notification concurrently. Whichever
// commits first, the newer notification must remain unread.
func TestChatRead_ConcurrentNewerNotificationInsertStaysUnread(t *testing.T) {
	f := newNotifSyncFixture(t)
	ctx := context.Background()

	displayedAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
	displayed := notifSyncSeedMessageAt(t, f.appDB, f.room1, f.senderA, displayedAt)
	notifDisplayed := notifSyncSeedChatNotification(t, f, f.recipient, f.senderA, f.room1, displayed)

	start := make(chan struct{})
	errs := make(chan error, 2)
	newerNotif := make(chan uuid.UUID, 1)

	go func() {
		<-start
		newer, err := notifSyncInsertMessage(ctx, f.appDB, f.room1, f.senderB, time.Now().UTC().Truncate(time.Microsecond))
		if err != nil {
			errs <- err
			return
		}
		notif, err := notifSyncInsertChatNotification(ctx, f, f.recipient, f.senderB, f.room1, newer)
		if err != nil {
			errs <- err
			return
		}
		newerNotif <- notif
		errs <- nil
	}()

	go func() {
		<-start
		_, err := f.service.MarkAsRead(ctx, f.room1, f.recipient, &displayed)
		errs <- err
	}()

	close(start)
	require.NoError(t, <-errs)
	require.NoError(t, <-errs)
	notif := <-newerNotif

	require.True(t, notifSyncIsRead(t, f, notifDisplayed))
	require.False(t, notifSyncIsRead(t, f, notif),
		"a concurrently inserted newer notification must never be marked read")
}

// TestChatRead_NilSyncerKeepsChatOnlyBehavior: services wired without the
// syncer (existing tests, minimal embeddings) keep pure chat-read behavior —
// the optional dependency never breaks legacy wiring.
func TestChatRead_NilSyncerKeepsChatOnlyBehavior(t *testing.T) {
	f := newNotifSyncFixture(t)
	ctx := context.Background()

	message := notifSyncSeedMessage(t, f.appDB, f.room1, f.senderA)
	notifRoom1 := notifSyncSeedChatNotification(t, f, f.recipient, f.senderA, f.room1, message)

	f.service.SetChatNotificationReadSyncer(nil)
	_, err := f.service.MarkAsRead(ctx, f.room1, f.recipient, nil)
	require.NoError(t, err)

	require.True(t, notifSyncHasReadState(t, f, f.room1, f.recipient),
		"chat read must still work without the syncer")
	require.False(t, notifSyncIsRead(t, f, notifRoom1),
		"without the syncer the notification domain is untouched (legacy behavior)")
}
