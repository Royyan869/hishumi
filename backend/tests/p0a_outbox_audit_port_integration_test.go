//go:build integration

package tests

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/audit"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/outbox"
	outboxApp "github.com/hishumi/backend/internal/platform/outbox/application"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

const p0aEventType = "test.p0a.outbox"

var p0aRegisterOnce sync.Once

func registerP0AEventType(t *testing.T) {
	t.Helper()
	p0aRegisterOnce.Do(func() {
		if err := outbox.DefaultRegistry().Register(outbox.Definition{
			Name:  p0aEventType,
			Owner: "test",
		}); err != nil {
			panic(err)
		}
	})
}

func insertP0AUser(ctx context.Context, tx db.Tx) (uuid.UUID, error) {
	id := uuid.New()
	_, err := tx.Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW(), 'user')
	`, id, "fb-"+id.String(), id.String()+"@p0a.test")
	return id, err
}

type p0aHandler struct {
	mu            sync.Mutex
	calls         int
	eventIDs      []uuid.UUID
	seenStatuses  []string
	fail          bool
	failErr       error
	observeStatus bool
	tdb           *testdb.TestDB
}

func (h *p0aHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	h.mu.Lock()
	h.calls++
	h.eventIDs = append(h.eventIDs, event.ID)
	fail := h.fail
	failErr := h.failErr
	h.mu.Unlock()

	if h.observeStatus && h.tdb != nil {
		var status string
		if err := h.tdb.Pool().QueryRow(ctx, `SELECT status::text FROM outbox WHERE id = $1`, event.ID).Scan(&status); err == nil {
			h.mu.Lock()
			h.seenStatuses = append(h.seenStatuses, status)
			h.mu.Unlock()
		}
	}
	if fail {
		if failErr != nil {
			return failErr
		}
		return errors.New("handler failure")
	}
	return nil
}

func (h *p0aHandler) setFail(fail bool, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fail = fail
	h.failErr = err
}

func (h *p0aHandler) snapshot() (int, []uuid.UUID, []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.calls, append([]uuid.UUID(nil), h.eventIDs...), append([]string(nil), h.seenStatuses...)
}

func TestP0A_OutboxEnvelope_TransactionalAtomicityAndImmutability(t *testing.T) {
	registerP0AEventType(t)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	repo := outboxRepo.NewOutboxRepository(appDB)

	occurredAt := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
	eventID := uuid.New()
	var userID uuid.UUID
	var key string
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		userID, err = insertP0AUser(ctx, tx)
		if err != nil {
			return err
		}
		env := outbox.Envelope{
			ID:             eventID,
			EventType:      p0aEventType,
			EventVersion:   1,
			Producer:       "test",
			AggregateType:  "test",
			AggregateID:    userID,
			OccurredAt:     occurredAt,
			Payload:        map[string]any{"user_id": userID.String(), "status": "active"},
			IdempotencyKey: outbox.KeyForAggregate(p0aEventType, userID),
			CorrelationID:  "corr-p0a",
			CausationID:    "cause-p0a",
		}
		key = env.IdempotencyKey
		return repo.Append(ctx, tx, env)
	})
	require.NoError(t, err)

	var (
		gotEventType, gotProducer, gotAggType, gotKey, gotCorr, gotCause string
		gotVersion                                                       int
		gotOccurred, gotCreated                                          time.Time
		gotPayload                                                       []byte
	)
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT event_type, event_version, producer, aggregate_type,
		       occurred_at, payload, idempotency_key,
		       COALESCE(correlation_id, ''), COALESCE(causation_id, ''), created_at
		FROM outbox WHERE id = $1
	`, eventID).Scan(&gotEventType, &gotVersion, &gotProducer, &gotAggType,
		&gotOccurred, &gotPayload, &gotKey, &gotCorr, &gotCause, &gotCreated))
	require.Equal(t, p0aEventType, gotEventType)
	require.Equal(t, 1, gotVersion)
	require.Equal(t, "test", gotProducer)
	require.Equal(t, "test", gotAggType)
	require.Equal(t, key, gotKey)
	require.Equal(t, "corr-p0a", gotCorr)
	require.Equal(t, "cause-p0a", gotCause)
	require.WithinDuration(t, occurredAt, gotOccurred, time.Microsecond)
	require.WithinDuration(t, time.Now(), gotCreated, 5*time.Second)
	require.True(t, gotCreated.After(gotOccurred), "recorded_at must be distinguished from occurred_at")
	var payload map[string]any
	require.NoError(t, json.Unmarshal(gotPayload, &payload))
	require.Equal(t, userID.String(), payload["user_id"])

	// Duplicate idempotency key is a safe no-op and preserves the original row.
	duplicate := outbox.Envelope{
		EventType:      p0aEventType,
		AggregateID:    userID,
		Payload:        map[string]any{"user_id": userID.String(), "status": "changed"},
		IdempotencyKey: key,
	}
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		return repo.Append(ctx, tx, duplicate)
	}))
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE idempotency_key = $1`, key).Scan(&count))
	require.Equal(t, 1, count)
	var preserved []byte
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT payload FROM outbox WHERE id = $1`, eventID).Scan(&preserved))
	require.JSONEq(t, string(gotPayload), string(preserved))

	// Invalid envelope fails the domain transaction (fail-closed atomicity).
	var rolledBackUser uuid.UUID
	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		rolledBackUser, err = insertP0AUser(ctx, tx)
		if err != nil {
			return err
		}
		bad := outbox.NewEnvelope("unknown.event.type", rolledBackUser, map[string]any{"x": 1})
		return repo.Append(ctx, tx, bad)
	})
	require.Error(t, err)
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE id = $1`, rolledBackUser).Scan(&count))
	require.Zero(t, count, "domain state must roll back when outbox append fails")

	// Sensitive event payload is rejected fail-closed before persistence.
	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		bad := outbox.NewEnvelope(p0aEventType, userID, map[string]any{
			"access_token": "secret-value",
		})
		return repo.Append(ctx, tx, bad)
	})
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "sensitive data") || strings.Contains(err.Error(), "forbidden"))

	// Envelope fields are immutable after append.
	_, err = tdb.Pool().Exec(ctx, `UPDATE outbox SET payload = '{"tampered":true}' WHERE id = $1`, eventID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "immutable")
	_, err = tdb.Pool().Exec(ctx, `UPDATE outbox SET event_type = 'test.changed' WHERE id = $1`, eventID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "immutable")

	// Valid status-only update still works (operational metadata is mutable).
	_, err = tdb.Pool().Exec(ctx, `UPDATE outbox SET status = 'failed', retry_count = 1 WHERE id = $1`, eventID)
	require.NoError(t, err)
}

func TestP0A_OutboxWorker_AtLeastOnceAndConsumerIdempotency(t *testing.T) {
	registerP0AEventType(t)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	repo := outboxRepo.NewOutboxRepository(appDB)

	eventID := uuid.New()
	aggregateID := uuid.New()
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		return repo.Append(ctx, tx, outbox.Envelope{
			ID:             eventID,
			EventType:      p0aEventType,
			AggregateID:    aggregateID,
			Payload:        map[string]any{"proof": "at-least-once"},
			IdempotencyKey: outbox.KeyForAggregate(p0aEventType, aggregateID),
		})
	}))

	w := worker.NewOutboxWorker(appDB, zap.NewNop(), worker.DefaultOutboxWorkerConfig())
	handler := &p0aHandler{observeStatus: true, tdb: tdb}
	w.RegisterHandler(p0aEventType, handler)

	require.NoError(t, w.ManualProcess(ctx))

	calls, ids, statuses := handler.snapshot()
	require.Equal(t, 1, calls)
	require.Equal(t, []uuid.UUID{eventID}, ids)
	require.Equal(t, []string{"processing"}, statuses,
		"handler must run after the claim commits, outside a worker DB transaction")

	var status string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status::text FROM outbox WHERE id = $1`, eventID).Scan(&status))
	require.Equal(t, "succeeded", status)

	var inboxCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox_consumer_inbox
		WHERE consumer_name = $1 AND event_id = $2
	`, p0aEventType+"#0", eventID).Scan(&inboxCount))
	require.Equal(t, 1, inboxCount)

	// Simulate duplicate delivery (e.g. crash between handler success and ack).
	_, err := tdb.Pool().Exec(ctx, `
		UPDATE outbox SET status = 'pending', retry_count = 0, next_attempt_at = NOW()
		WHERE id = $1
	`, eventID)
	require.NoError(t, err)
	require.NoError(t, w.ManualProcess(ctx))

	calls, _, _ = handler.snapshot()
	require.Equal(t, 1, calls, "consumer inbox must skip duplicate delivery of the same event ID")
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status::text FROM outbox WHERE id = $1`, eventID).Scan(&status))
	require.Equal(t, "succeeded", status)
}

func TestP0A_OutboxWorker_RetryDeadLetterReplayAndSanitization(t *testing.T) {
	registerP0AEventType(t)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	repo := outboxRepo.NewOutboxRepository(appDB)

	eventID := uuid.New()
	aggregateID := uuid.New()
	key := outbox.KeyForAggregate(p0aEventType, aggregateID)
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		return repo.Append(ctx, tx, outbox.Envelope{
			ID:             eventID,
			EventType:      p0aEventType,
			AggregateID:    aggregateID,
			Payload:        map[string]any{"proof": "replay"},
			IdempotencyKey: key,
		})
	}))

	cfg := worker.DefaultOutboxWorkerConfig()
	cfg.MaxAttempts = 2
	cfg.BaseBackoff = time.Millisecond
	cfg.MaxBackoff = time.Millisecond
	w := worker.NewOutboxWorker(appDB, zap.NewNop(), cfg)
	handler := &p0aHandler{fail: true, failErr: errors.New("provider error token=supersecret nik=1234567890123456")}
	w.RegisterHandler(p0aEventType, handler)

	require.NoError(t, w.ManualProcess(ctx))

	var status, lastError string
	var retryCount int
	var nextAttempt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text, retry_count, COALESCE(last_error, ''), next_attempt_at
		FROM outbox WHERE id = $1
	`, eventID).Scan(&status, &retryCount, &lastError, &nextAttempt))
	require.Equal(t, "failed", status)
	require.Equal(t, 1, retryCount)
	require.NotEmpty(t, lastError)
	require.NotContains(t, lastError, "supersecret")
	require.NotContains(t, lastError, "1234567890123456")
	require.NotNil(t, nextAttempt)

	_, err := tdb.Pool().Exec(ctx, `UPDATE outbox SET next_attempt_at = NOW() WHERE id = $1`, eventID)
	require.NoError(t, err)
	require.NoError(t, w.ManualProcess(ctx))

	var deadLetterAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text, retry_count, dead_letter_at
		FROM outbox WHERE id = $1
	`, eventID).Scan(&status, &retryCount, &deadLetterAt))
	require.Equal(t, "dead_letter", status)
	require.Equal(t, 2, retryCount)
	require.NotNil(t, deadLetterAt)

	// Replay preserves identity/payload/key and writes canonical AuditPort record.
	auditPort := audit.NewSQLPort(tdb.Pool())
	replaySvc := outboxApp.NewAdminReplayService(appDB, repo, auditPort)
	actorID := uuid.New()
	replayed, err := replaySvc.ReplayDeadLetter(ctx, actorID, eventID)
	require.NoError(t, err)
	require.Equal(t, eventID, replayed.ID)
	require.Equal(t, key, replayed.IdempotencyKey)

	var storedKey, storedEventType, storedProducer string
	var storedPayload []byte
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT status::text, idempotency_key, event_type, producer, payload
		FROM outbox WHERE id = $1
	`, eventID).Scan(&status, &storedKey, &storedEventType, &storedProducer, &storedPayload))
	require.Equal(t, "pending", status)
	require.Equal(t, key, storedKey)
	require.Equal(t, p0aEventType, storedEventType)
	require.Equal(t, "test", storedProducer)
	require.JSONEq(t, `{"proof":"replay"}`, string(storedPayload))

	var auditCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_records
		WHERE actor_id = $1 AND action = 'admin_outbox_dead_letter_replayed' AND target_id = $2
	`, actorID, eventID).Scan(&auditCount))
	require.Equal(t, 1, auditCount)

	handler.setFail(false, nil)
	require.NoError(t, w.ManualProcess(ctx))
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status::text FROM outbox WHERE id = $1`, eventID).Scan(&status))
	require.Equal(t, "succeeded", status)

	calls, ids, _ := handler.snapshot()
	require.Equal(t, 3, calls)
	for _, id := range ids {
		require.Equal(t, eventID, id, "retry and replay must preserve stable event ID")
	}
}

func TestP0A_OutboxWorker_StuckRecovery(t *testing.T) {
	registerP0AEventType(t)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	repo := outboxRepo.NewOutboxRepository(appDB)

	eventID := uuid.New()
	aggregateID := uuid.New()
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		return repo.Append(ctx, tx, outbox.Envelope{
			ID:             eventID,
			EventType:      p0aEventType,
			AggregateID:    aggregateID,
			Payload:        map[string]any{"proof": "stuck"},
			IdempotencyKey: outbox.KeyForAggregate(p0aEventType, aggregateID),
		})
	}))
	_, err := tdb.Pool().Exec(ctx, `
		UPDATE outbox SET status = 'processing', claimed_at = NOW(), updated_at = NOW() - INTERVAL '10 minutes'
		WHERE id = $1
	`, eventID)
	require.NoError(t, err)

	res, err := repo.RecoverStuckEvents(ctx, 5*time.Minute, 3)
	require.NoError(t, err)
	require.Equal(t, 1, res.Requeued)
	require.Zero(t, res.DeadLetter)

	var status string
	var retry int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status::text, retry_count FROM outbox WHERE id = $1`, eventID).Scan(&status, &retry))
	require.Equal(t, "pending", status)
	require.Equal(t, 1, retry)

	// A second stuck recovery that exhausts max attempts dead-letters the row.
	_, err = tdb.Pool().Exec(ctx, `
		UPDATE outbox SET status = 'processing', retry_count = 2, updated_at = NOW() - INTERVAL '10 minutes'
		WHERE id = $1
	`, eventID)
	require.NoError(t, err)
	res, err = repo.RecoverStuckEvents(ctx, 5*time.Minute, 3)
	require.NoError(t, err)
	require.Zero(t, res.Requeued)
	require.Equal(t, 1, res.DeadLetter)
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status::text FROM outbox WHERE id = $1`, eventID).Scan(&status))
	require.Equal(t, "dead_letter", status)
}

func TestP0A_AuditPort_TransactionalAppendOnlyAndSafe(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	port := audit.NewSQLPort(tdb.Pool())

	var userID uuid.UUID
	entryID := uuid.New()
	entry := audit.Entry{
		ID:             entryID,
		ActorType:      audit.ActorTypeAdmin,
		ActorID:        uuidPtr(uuid.New()),
		Action:         "p0a_test_action",
		TargetType:     "user",
		TargetID:       uuid.New(),
		Reason:         "manual review",
		SourceDomain:   "test",
		Metadata:       map[string]any{"bank_account_id": uuid.NewString(), "count": 2},
		IdempotencyKey: "p0a-audit-idem",
	}
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		userID, err = insertP0AUser(ctx, tx)
		if err != nil {
			return err
		}
		entry.TargetID = userID
		return port.RecordTx(ctx, tx, entry)
	}))

	var gotAction, gotReason, gotActorType string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT action, COALESCE(reason, ''), actor_type
		FROM audit_records WHERE id = $1
	`, entryID).Scan(&gotAction, &gotReason, &gotActorType))
	require.Equal(t, "p0a_test_action", gotAction)
	require.Equal(t, "manual review", gotReason)
	require.Equal(t, "admin", gotActorType)

	// Idempotency: same key is a no-op, not a duplicate.
	require.NoError(t, port.Record(ctx, entry))
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM audit_records WHERE idempotency_key = $1`, "p0a-audit-idem").Scan(&count))
	require.Equal(t, 1, count)

	// Mandatory audit validation/failure rolls back the domain transaction.
	var rolledBackUser uuid.UUID
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		rolledBackUser, err = insertP0AUser(ctx, tx)
		if err != nil {
			return err
		}
		bad := audit.AdminEntry(uuid.New(), "p0a_bad_audit", "user", rolledBackUser, map[string]any{
			"password": "secret",
		})
		return port.RecordTx(ctx, tx, bad)
	})
	require.Error(t, err)
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE id = $1`, rolledBackUser).Scan(&count))
	require.Zero(t, count, "domain state must roll back when mandatory audit fails")

	// DB-level failure inside the same transaction also rolls back domain state.
	var dbFailUser uuid.UUID
	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		dbFailUser, err = insertP0AUser(ctx, tx)
		if err != nil {
			return err
		}
		return port.RecordTx(ctx, tx, audit.Entry{
			ActorType:  audit.ActorTypeSystem,
			ActorRef:   "test",
			Action:     "p0a_db_failure",
			TargetType: "user",
			TargetID:   dbFailUser,
			Metadata:   map[string]any{"nul": "bad\x00json"},
		})
	})
	require.Error(t, err)
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE id = $1`, dbFailUser).Scan(&count))
	require.Zero(t, count, "domain state must roll back when audit INSERT fails in DB")

	// Sensitive data is rejected fail-closed and never stored.
	before := countAuditRows(t, ctx, tdb)
	for _, bad := range []audit.Entry{
		audit.AdminEntry(uuid.New(), "p0a_sensitive", "user", userID, map[string]any{"access_token": "secret"}),
		audit.AdminEntry(uuid.New(), "p0a_sensitive", "user", userID, map[string]any{"nik": "1234567890123456"}),
		func() audit.Entry {
			e := audit.AdminEntry(uuid.New(), "p0a_sensitive", "user", userID, nil)
			e.Reason = "bank 1234567890123456"
			return e
		}(),
	} {
		require.Error(t, port.Record(ctx, bad))
	}
	require.Equal(t, before, countAuditRows(t, ctx, tdb))

	// SystemCallerID is recorded and audited rather than skipped.
	systemID := uuid.New()
	require.NoError(t, port.Record(ctx, audit.AdminEntry(audit.SystemCallerID, "p0a_system_action", "user", systemID, nil)))
	var actorType, actorRef string
	var actorID *uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT actor_type, COALESCE(actor_ref, ''), actor_id
		FROM audit_records WHERE action = 'p0a_system_action' AND target_id = $1
	`, systemID).Scan(&actorType, &actorRef, &actorID))
	require.Equal(t, "system", actorType)
	require.Equal(t, "system", actorRef)
	require.NotNil(t, actorID)
	require.Equal(t, audit.SystemCallerID, *actorID)

	// Append-only: UPDATE and DELETE are rejected by the database trigger.
	_, err = tdb.Pool().Exec(ctx, `UPDATE audit_records SET reason = 'tampered' WHERE id = $1`, entryID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "immutable")
	_, err = tdb.Pool().Exec(ctx, `DELETE FROM audit_records WHERE id = $1`, entryID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "immutable")

	// Query contract reads the canonical record.
	records, err := port.GetByTarget(ctx, "user", userID, 10)
	require.NoError(t, err)
	found := false
	for _, rec := range records {
		if rec.ID == entryID {
			found = true
			require.Equal(t, "manual review", rec.Reason)
		}
	}
	require.True(t, found)
}

func TestP0A_MigrationSchemaAndLegacyRetirement(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	for _, column := range []string{
		"event_version", "producer", "occurred_at", "correlation_id",
		"causation_id", "claimed_at", "processed_at",
	} {
		var exists bool
		require.NoError(t, tdb.Pool().QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM information_schema.columns
				WHERE table_schema='public' AND table_name='outbox' AND column_name=$1
			)
		`, column).Scan(&exists))
		require.True(t, exists, "outbox missing column %s", column)
	}

	for _, table := range []string{"audit_records", "outbox_consumer_inbox"} {
		var exists bool
		require.NoError(t, tdb.Pool().QueryRow(ctx, `
			SELECT to_regclass('public.' || $1) IS NOT NULL
		`, table).Scan(&exists))
		require.True(t, exists, "missing canonical table %s", table)
	}
	for _, legacy := range []string{"admin_audit_logs", "audit_events", "payout_whitelist_audit_logs"} {
		var exists bool
		require.NoError(t, tdb.Pool().QueryRow(ctx, `
			SELECT to_regclass('public.' || $1) IS NOT NULL
		`, legacy).Scan(&exists))
		require.False(t, exists, "legacy audit table %s must be removed", legacy)
	}
	for _, trigger := range []string{"trg_audit_records_immutable", "trg_outbox_envelope_immutable"} {
		var exists bool
		require.NoError(t, tdb.Pool().QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM pg_trigger WHERE tgname = $1 AND NOT tgisinternal
			)
		`, trigger).Scan(&exists))
		require.True(t, exists, "missing trigger %s", trigger)
	}
}

func uuidPtr(id uuid.UUID) *uuid.UUID { return &id }

func countAuditRows(t *testing.T, ctx context.Context, tdb *testdb.TestDB) int {
	t.Helper()
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM audit_records`).Scan(&count))
	return count
}
