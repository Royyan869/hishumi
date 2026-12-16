package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/interaction/notification/entity"
	"github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap/zaptest"
)

// =============================================================================
// Fakes for BatchPushClient / PoolQuerier / PushRetryQueue
// =============================================================================

type fakeBatchPush struct {
	calls  int
	tokens []string
	err    error
}

func (f *fakeBatchPush) SendBatchPush(_ context.Context, tokens []string, _, _ string, _ map[string]string) ([]string, error) {
	f.calls++
	f.tokens = tokens
	return nil, f.err
}

type fakePool struct {
	rows pgx.Rows
	err  error
}

func (p *fakePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if p.err != nil {
		return nil, p.err
	}
	if p.rows == nil {
		return &fakeRows{}, nil
	}
	return p.rows, nil
}

func (p *fakePool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK"), nil
}

type fakeRows struct{}

func (r *fakeRows) Next() bool                                   { return false }
func (r *fakeRows) Err() error                                   { return nil }
func (r *fakeRows) Close()                                       {}
func (r *fakeRows) Scan(dest ...any) error                       { return pgx.ErrNoRows }
func (r *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("SELECT 0") }
func (r *fakeRows) Fields() []pgconn.FieldDescription            { return nil }
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) RawValues() [][]byte                          { return nil }
func (r *fakeRows) Values() ([]any, error)                       { return nil, nil }
func (r *fakeRows) Conn() *pgx.Conn                              { return nil }

// tokenRows returns one active FCM token row for the requested user.
type tokenRows struct {
	served bool
	token  string
}

func (r *tokenRows) Next() bool {
	if r.served {
		return false
	}
	r.served = true
	return true
}
func (r *tokenRows) Err() error { return nil }
func (r *tokenRows) Close()     {}
func (r *tokenRows) Scan(dest ...any) error {
	// Scan matches FCMTokenRepository.GetActiveTokensByUser column order:
	// id, user_id, token, platform, device_id, device_name, app_version,
	// is_active, last_used_at, created_at, updated_at
	if len(dest) < 11 {
		return errors.New("unexpected scan arity")
	}
	if p, ok := dest[0].(*uuid.UUID); ok {
		*p = uuid.New()
	}
	if p, ok := dest[1].(*uuid.UUID); ok {
		*p = uuid.New()
	}
	if p, ok := dest[2].(*string); ok {
		*p = r.token
	}
	if p, ok := dest[3].(*string); ok {
		*p = "android"
	}
	if p, ok := dest[4].(**string); ok {
		*p = nil
	}
	if p, ok := dest[5].(**string); ok {
		*p = nil
	}
	if p, ok := dest[6].(**string); ok {
		*p = nil
	}
	if p, ok := dest[7].(*bool); ok {
		*p = true
	}
	// timestamps: leave zero values
	return nil
}
func (r *tokenRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("SELECT 1") }
func (r *tokenRows) Fields() []pgconn.FieldDescription            { return nil }
func (r *tokenRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *tokenRows) RawValues() [][]byte                          { return nil }
func (r *tokenRows) Values() ([]any, error)                       { return nil, nil }
func (r *tokenRows) Conn() *pgx.Conn                              { return nil }

type enqueueCall struct {
	notificationID uuid.UUID
	recipientID    uuid.UUID
	token          string
}

type fakeRetryQueue struct {
	calls []enqueueCall
	err   error
}

func (q *fakeRetryQueue) EnqueuePushRetry(_ context.Context, notificationID, recipientID uuid.UUID, fcmToken, _, _ string, _ map[string]interface{}) error {
	q.calls = append(q.calls, enqueueCall{notificationID: notificationID, recipientID: recipientID, token: fcmToken})
	return q.err
}

// =============================================================================
// Contract tests: FCM failure must surface a non-nil error
// =============================================================================

func TestSendNotification_FCMFailure_ReturnsNonNilError(t *testing.T) {
	log := zaptest.NewLogger(t)
	fcm := &fakeBatchPush{err: errors.New("fcm unavailable")}
	retry := &fakeRetryQueue{}
	pool := &fakePool{rows: &tokenRows{token: "tok-1"}}

	svc := &PushService{
		batchPush:  fcm,
		tokenRepo:  newTestTokenRepo(pool),
		retryQueue: retry,
		log:        log,
	}

	recipient := uuid.New()
	notifID := uuid.New()
	notif := map[string]interface{}{
		"id":           notifID.String(),
		"recipient_id": recipient.String(),
		"type":         "chat.message",
	}

	err := svc.SendNotification(context.Background(), nil, notif, "T", "B")
	if err == nil {
		t.Fatal("expected non-nil error on FCM batch failure, got nil")
	}
	if fcm.calls != 1 {
		t.Errorf("SendBatchPush calls = %d, want 1", fcm.calls)
	}
	if len(retry.calls) != 1 {
		t.Errorf("EnqueuePushRetry calls = %d, want 1", len(retry.calls))
	}
	if len(retry.calls) == 1 {
		if retry.calls[0].notificationID != notifID {
			t.Errorf("enqueued notificationID = %v, want %v (must not be uuid.Nil)", retry.calls[0].notificationID, notifID)
		}
		if retry.calls[0].recipientID != recipient {
			t.Errorf("enqueued recipientID = %v, want %v", retry.calls[0].recipientID, recipient)
		}
	}
}

func TestSendNotification_FCMFailure_EnqueueErrStillReturnsFCMError(t *testing.T) {
	log := zaptest.NewLogger(t)
	fcm := &fakeBatchPush{err: errors.New("fcm down")}
	retry := &fakeRetryQueue{err: errors.New("db down")}
	pool := &fakePool{rows: &tokenRows{token: "tok-1"}}

	svc := &PushService{
		batchPush:  fcm,
		tokenRepo:  newTestTokenRepo(pool),
		retryQueue: retry,
		log:        log,
	}

	notif := map[string]interface{}{
		"id":           uuid.New().String(),
		"recipient_id": uuid.New().String(),
		"type":         "chat.message",
	}

	err := svc.SendNotification(context.Background(), nil, notif, "T", "B")
	if err == nil {
		t.Fatal("expected non-nil FCM error even when enqueue fails, got nil")
	}
}

func TestSendNotification_Success_ReturnsNilAndNoEnqueue(t *testing.T) {
	log := zaptest.NewLogger(t)
	fcm := &fakeBatchPush{err: nil}
	retry := &fakeRetryQueue{}
	pool := &fakePool{rows: &tokenRows{token: "tok-1"}}

	svc := &PushService{
		batchPush:  fcm,
		tokenRepo:  newTestTokenRepo(pool),
		retryQueue: retry,
		log:        log,
	}

	notif := map[string]interface{}{
		"id":           uuid.New().String(),
		"recipient_id": uuid.New().String(),
		"type":         "chat.message",
	}

	err := svc.SendNotification(context.Background(), nil, notif, "T", "B")
	if err != nil {
		t.Fatalf("expected nil on success, got %v", err)
	}
	if len(retry.calls) != 0 {
		t.Errorf("expected no enqueue on success, got %d calls", len(retry.calls))
	}
}

// =============================================================================
// No-op paths must remain nil (contract preserved)
// =============================================================================

func TestSendNotification_NoTokens_ReturnsNil(t *testing.T) {
	log := zaptest.NewLogger(t)
	fcm := &fakeBatchPush{err: errors.New("must not be called")}
	pool := &fakePool{rows: &fakeRows{}} // empty result set

	svc := &PushService{
		batchPush: fcm,
		tokenRepo: newTestTokenRepo(pool),
		log:       log,
	}

	notif := map[string]interface{}{
		"id":           uuid.New().String(),
		"recipient_id": uuid.New().String(),
		"type":         "chat.message",
	}

	err := svc.SendNotification(context.Background(), nil, notif, "T", "B")
	if err != nil {
		t.Fatalf("expected nil for no-token no-op, got %v", err)
	}
	if fcm.calls != 0 {
		t.Errorf("SendBatchPush should not be called on no-token path, got %d calls", fcm.calls)
	}
}

func TestSendNotification_MockMode_ReturnsNil(t *testing.T) {
	log := zaptest.NewLogger(t)
	pool := &fakePool{rows: &tokenRows{token: "tok-1"}}

	// batchPush nil = mock mode (messaging unavailable)
	svc := &PushService{
		batchPush: nil,
		tokenRepo: newTestTokenRepo(pool),
		log:       log,
	}

	notif := map[string]interface{}{
		"id":           uuid.New().String(),
		"recipient_id": uuid.New().String(),
		"type":         "chat.message",
	}

	err := svc.SendNotification(context.Background(), nil, notif, "T", "B")
	if err != nil {
		t.Fatalf("expected nil for mock-mode no-op, got %v", err)
	}
}

func TestSendNotification_UnknownType_ReturnsNil(t *testing.T) {
	log := zaptest.NewLogger(t)
	svc := &PushService{log: log}

	err := svc.SendNotification(context.Background(), nil, "not-a-notif", "T", "B")
	if err != nil {
		t.Fatalf("expected nil for unknown notification type, got %v", err)
	}
}

func TestSendNotification_NilRecipient_ReturnsNil(t *testing.T) {
	log := zaptest.NewLogger(t)
	svc := &PushService{log: log}

	notif := map[string]interface{}{
		"id":           uuid.New().String(),
		"recipient_id": uuid.Nil.String(),
		"type":         "chat.message",
	}

	err := svc.SendNotification(context.Background(), nil, notif, "T", "B")
	if err != nil {
		t.Fatalf("expected nil for nil recipient, got %v", err)
	}
}

// =============================================================================
// NotificationID extraction: map with string "id" must not become uuid.Nil
// =============================================================================

func TestSendNotification_StringID_ParsedIntoEnqueue(t *testing.T) {
	log := zaptest.NewLogger(t)
	fcm := &fakeBatchPush{err: errors.New("fcm down")}
	retry := &fakeRetryQueue{}
	pool := &fakePool{rows: &tokenRows{token: "tok-1"}}

	svc := &PushService{
		batchPush:  fcm,
		tokenRepo:  newTestTokenRepo(pool),
		retryQueue: retry,
		log:        log,
	}

	recipient := uuid.New()
	notifID := uuid.New()
	notif := map[string]interface{}{
		"id":           notifID.String(), // string — the shape PushRetryWorker must send
		"recipient_id": recipient.String(),
		"type":         "push_retry",
	}

	err := svc.SendNotification(context.Background(), nil, notif, "T", "B")
	if err == nil {
		t.Fatal("expected error")
	}
	if len(retry.calls) != 1 {
		t.Fatalf("expected 1 enqueue, got %d", len(retry.calls))
	}
	if retry.calls[0].notificationID == uuid.Nil {
		t.Error("notificationID must not be uuid.Nil when map id is a valid string UUID")
	}
	if retry.calls[0].notificationID != notifID {
		t.Errorf("notificationID = %v, want %v", retry.calls[0].notificationID, notifID)
	}
}

func TestSendNotification_UUIDTypedID_DoesNotPanic(t *testing.T) {
	// Regression: if "id" is uuid.UUID (not string), extraction yields uuid.Nil.
	// Enqueue still proceeds with uuid.Nil (pre-existing behavior); this test
	// pins that we do not panic and that the string form is the supported path.
	log := zaptest.NewLogger(t)
	fcm := &fakeBatchPush{err: errors.New("fcm down")}
	retry := &fakeRetryQueue{}
	pool := &fakePool{rows: &tokenRows{token: "tok-1"}}

	svc := &PushService{
		batchPush:  fcm,
		tokenRepo:  newTestTokenRepo(pool),
		retryQueue: retry,
		log:        log,
	}

	notif := map[string]interface{}{
		"id":           uuid.New(), // uuid.UUID type — NOT the supported shape
		"recipient_id": uuid.New().String(),
		"type":         "push_retry",
	}

	// Must not panic; enqueue uses uuid.Nil for notificationID (documented gap
	// fixed on the worker side by sending .String()).
	err := svc.SendNotification(context.Background(), nil, notif, "T", "B")
	if err == nil {
		t.Fatal("expected error")
	}
	if len(retry.calls) != 1 {
		t.Fatalf("expected 1 enqueue, got %d", len(retry.calls))
	}
	if retry.calls[0].notificationID != uuid.Nil {
		t.Errorf("with uuid.UUID-typed id, extraction is expected to yield uuid.Nil; got %v", retry.calls[0].notificationID)
	}
}

// =============================================================================
// *entity.Notification path
// =============================================================================

func TestSendNotification_EntityNotification_FCMFailure(t *testing.T) {
	log := zaptest.NewLogger(t)
	fcm := &fakeBatchPush{err: errors.New("fcm down")}
	retry := &fakeRetryQueue{}
	pool := &fakePool{rows: &tokenRows{token: "tok-1"}}

	svc := &PushService{
		batchPush:  fcm,
		tokenRepo:  newTestTokenRepo(pool),
		retryQueue: retry,
		log:        log,
	}

	recipient := uuid.New()
	notifID := uuid.New()
	entityNotif := &entity.Notification{
		ID:          notifID,
		RecipientID: recipient,
		Type:        entity.NotificationType("chat.message"),
		Data:        map[string]interface{}{"room_id": "r1"},
	}

	err := svc.SendNotification(context.Background(), nil, entityNotif, "T", "B")
	if err == nil {
		t.Fatal("expected non-nil error on FCM failure with entity notification")
	}
	if len(retry.calls) != 1 {
		t.Fatalf("expected 1 enqueue, got %d", len(retry.calls))
	}
	if retry.calls[0].notificationID != notifID {
		t.Errorf("notificationID = %v, want %v", retry.calls[0].notificationID, notifID)
	}
}

// =============================================================================
// helpers
// =============================================================================

func newTestTokenRepo(pool PoolQuerier) *repository.FCMTokenRepository {
	return repository.NewFCMTokenRepository(pool)
}
