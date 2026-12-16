package worker

// PushRetryWorker — reliability layer for failed FCM push notifications.
//
// Business truth: push delivery may fail (FCM outage, token churn, network).
// Important notifications (chat/order/payment/withdrawal) must have retry
// capability. Retry must not become infinite spam.
//
// Design:
//   - ONE authority: push_retry_queue, one row per (notification_id, fcm_token).
//   - Polls every 30 seconds; atomic SKIP LOCKED claim with a 5-minute lease.
//   - Per-token exponential backoff: 1m → 5m → 15m → 1h → 4h → 8h.
//   - Max 10 attempts or 24-hour window, whichever comes first.
//   - provider_accepted rows are kept as durable success state (purged after
//     retention by CleanupWorker); permanently_failed rows are NEVER deleted
//     automatically and can be replayed by an authorized operator.
//   - Duplicate enqueue is idempotent via the unique (notification_id,
//     fcm_token) index.
//   - Policy: push eligibility is evaluated upstream (PushService); the
//     worker re-sends only the already-approved token on that row.

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

const (
	// maxPushRetryAttempts is the maximum number of retry attempts for a push notification.
	maxPushRetryAttempts = 10

	// pushRetryWindow is the maximum time window for retry attempts.
	pushRetryWindow = 24 * time.Hour

	// pushBatchSize is the number of push retries to process in one batch.
	pushBatchSize = 100

	// DefaultPushRetryPollInterval is the default poll interval for PushRetryWorker.
	DefaultPushRetryPollInterval = 30 * time.Second

	// pushDispatchLease is how long a claimed per-token row is hidden from
	// other workers. If the process crashes, the row becomes claimable again
	// after this lease.
	pushDispatchLease = 5 * time.Minute
)

// Canonical per-token delivery states.
const (
	pushStatusPending           = "pending"
	pushStatusProcessing        = "processing"
	pushStatusProviderAccepted  = "provider_accepted"
	pushStatusRetryPending      = "retry_pending"
	pushStatusPermanentlyFailed = "permanently_failed"
)

// DBPushRetryQueue is the database-backed authority for per-token push
// delivery obligations. Duplicate enqueue is safe: the unique index on
// (notification_id, fcm_token) silently ignores re-inserts.
type DBPushRetryQueue struct {
	db *dbpkg.DB
}

// NewDBPushRetryQueue creates a DB-backed push retry queue.
func NewDBPushRetryQueue(db *dbpkg.DB) *DBPushRetryQueue {
	return &DBPushRetryQueue{db: db}
}

// EnqueuePushRetry implements service.PushRetryQueue.
// Idempotent: ON CONFLICT DO NOTHING ensures duplicate enqueue is a no-op.
func (q *DBPushRetryQueue) EnqueuePushRetry(
	ctx context.Context,
	notificationID, recipientID uuid.UUID,
	fcmToken, title, body string,
	data map[string]interface{},
) error {
	return EnqueuePushRetry(ctx, q.db, notificationID, recipientID, fcmToken, title, body, data)
}

// EnqueueTokenObligationsTx writes one durable obligation per currently active
// FCM token for the recipient, in the SAME transaction as the notification
// INSERT. A recipient with no active token has no push obligation (there is
// nowhere to send), which is a legitimate no-op.
func (q *DBPushRetryQueue) EnqueueTokenObligationsTx(
	ctx context.Context,
	tx dbpkg.Tx,
	notificationID, recipientID uuid.UUID,
	title, body string,
	data map[string]interface{},
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO push_retry_queue (
			notification_id, recipient_id, fcm_token,
			attempts, max_attempts, next_attempt_at, expires_at,
			title, body, data, status
		)
		SELECT $1, $2, t.token, 0, $3, NOW(), NOW() + INTERVAL '24 hours',
		       $4, $5, $6, 'pending'
		FROM fcm_tokens t
		WHERE t.user_id = $2
		  AND t.is_active = true
		  AND NOT EXISTS (
		      SELECT 1 FROM push_retry_queue p
		      WHERE p.fcm_token = t.token
		        AND p.token_deactivation_pending = true
		  )
		ON CONFLICT (notification_id, fcm_token) DO NOTHING
	`, notificationID, recipientID, maxPushRetryAttempts, title, body, data)
	return err
}

// ListPushFailures returns terminal per-token failures for operator
// review. The raw FCM token is deliberately not selected.
func (q *DBPushRetryQueue) ListPushFailures(
	ctx context.Context,
	page, pageSize int,
	since time.Time,
) ([]notificationentity.PushFailureRecord, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	var total int
	if err := q.db.Pool().QueryRow(ctx, `
		SELECT COUNT(*)
		FROM push_retry_queue
		WHERE status = 'permanently_failed'
		  AND updated_at >= $1
	`, since).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := q.db.Pool().Query(ctx, `
		SELECT p.id, p.notification_id, p.recipient_id,
		       COALESCE(n.type, ''), COALESCE(n.entity_id, '00000000-0000-0000-0000-000000000000'::uuid),
		       p.attempts, COALESCE(p.last_error, ''), p.created_at, p.updated_at
		FROM push_retry_queue p
		LEFT JOIN notifications n ON n.id = p.notification_id
		WHERE p.status = 'permanently_failed'
		  AND p.updated_at >= $1
		ORDER BY p.updated_at DESC
		LIMIT $2 OFFSET $3
	`, since, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var records []notificationentity.PushFailureRecord
	for rows.Next() {
		var r notificationentity.PushFailureRecord
		if err := rows.Scan(
			&r.ID, &r.NotificationID, &r.RecipientID,
			&r.Notification, &r.EntityID,
			&r.Attempts, &r.LastError, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		records = append(records, r)
	}
	return records, total, rows.Err()
}

// ReplayPushFailure moves one terminal token obligation back to pending.
// It never touches the notification row and only affects a terminal row.
func (q *DBPushRetryQueue) ReplayPushFailure(ctx context.Context, id uuid.UUID) (bool, error) {
	tag, err := q.db.Pool().Exec(ctx, `
		UPDATE push_retry_queue
		SET status = 'pending',
		    attempts = 0,
		    next_attempt_at = NOW(),
		    expires_at = NOW() + INTERVAL '24 hours',
		    last_error = NULL,
		    provider_message_id = NULL,
		    updated_at = NOW()
		WHERE id = $1
		  AND status = 'permanently_failed'
		  AND EXISTS (
		      SELECT 1 FROM fcm_tokens t
		      WHERE t.token = push_retry_queue.fcm_token
		        AND t.is_active = true
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM push_retry_queue p
		      WHERE p.fcm_token = push_retry_queue.fcm_token
		        AND p.token_deactivation_pending = true
		  )
	`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// PushRetryWorker retries failed FCM push notifications with exponential backoff.
//
// Lifecycle: Start() / Stop() / IsRunning() satisfy serverboot.Worker.
// The worker owns its context; callers do not pass one.
type PushRetryWorker struct {
	db             *dbpkg.DB
	sender         PushSender
	deliveryLogger DeliveryLogger // Optional: for audit trail
	log            *zap.Logger

	pollInterval time.Duration
	batchSize    int

	mu          sync.RWMutex
	running     bool
	shutdownCtx context.Context
	cancelFn    context.CancelFunc
	wg          sync.WaitGroup
}

// NewPushRetryWorker creates a new PushRetryWorker.
func NewPushRetryWorker(db *dbpkg.DB, sender PushSender, log *zap.Logger) *PushRetryWorker {
	if log == nil {
		log = zap.NewNop()
	}
	return &PushRetryWorker{
		db:           db,
		sender:       sender,
		log:          log,
		pollInterval: DefaultPushRetryPollInterval,
		batchSize:    pushBatchSize,
	}
}

// SetDeliveryLogger wires an audit-trail logger. Optional; call before Start.
func (w *PushRetryWorker) SetDeliveryLogger(logger DeliveryLogger) {
	w.deliveryLogger = logger
}

// Start begins the push retry worker loop in the background.
// Idempotent: calling Start on an already-running worker is a no-op.
func (w *PushRetryWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		w.log.Warn("PushRetryWorker already running")
		return
	}

	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.wg.Add(1)
	go w.run()

	w.log.Info("PushRetryWorker started",
		zap.Duration("poll_interval", w.pollInterval),
		zap.Int("batch_size", w.batchSize),
		zap.Int("max_attempts", maxPushRetryAttempts),
		zap.Duration("retry_window", pushRetryWindow),
	)
}

// Stop signals the worker to stop and waits for the current cycle to finish.
func (w *PushRetryWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.running {
		return
	}

	w.cancelFn()
	w.wg.Wait()
	w.running = false

	w.log.Info("PushRetryWorker stopped")
}

// IsRunning returns true if the worker loop is active.
func (w *PushRetryWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

func (w *PushRetryWorker) run() {
	defer w.wg.Done()

	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-w.shutdownCtx.Done():
			return
		case <-ticker.C:
			if err := w.processBatch(w.shutdownCtx); err != nil {
				w.log.Error("Failed to process push retry batch", zap.Error(err))
			}
		}
	}
}

// ManualProcess runs one retry/dispatch batch immediately. Useful for tests
// and controlled operational recovery; the ticker remains the production path.
func (w *PushRetryWorker) ManualProcess(ctx context.Context) error {
	return w.processBatch(ctx)
}

// processPendingTokenDeactivations retries durable invalid-token deactivation
// obligations carried by terminal push rows. It never sends a push.
func (w *PushRetryWorker) processPendingTokenDeactivations(ctx context.Context) {
	deactivator, ok := w.sender.(TokenDeactivator)
	if !ok {
		return
	}

	rows, err := w.db.Pool().Query(ctx, `
		WITH locked AS (
			SELECT id, fcm_token, token_deactivation_attempts
			FROM push_retry_queue
			WHERE token_deactivation_pending = true
			  AND status = 'permanently_failed'
			  AND token_deactivation_next_at <= NOW()
			ORDER BY token_deactivation_next_at ASC, id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 100
		)
		SELECT fcm_token, MAX(token_deactivation_attempts)
		FROM locked
		GROUP BY fcm_token
	`)
	if err != nil {
		w.log.Warn("PushRetryWorker: failed to load token deactivation obligations", zap.Error(err))
		return
	}
	defer rows.Close()

	type tokenAttempts struct {
		token    string
		attempts int
	}
	var pending []tokenAttempts
	for rows.Next() {
		var p tokenAttempts
		if err := rows.Scan(&p.token, &p.attempts); err != nil {
			w.log.Warn("PushRetryWorker: scan token deactivation obligation", zap.Error(err))
			return
		}
		pending = append(pending, p)
	}
	if err := rows.Err(); err != nil {
		w.log.Warn("PushRetryWorker: iterate token deactivation obligations", zap.Error(err))
		return
	}

	for _, p := range pending {
		if err := deactivator.DeactivateToken(ctx, p.token); err != nil {
			nextAttempt := p.attempts + 1
			delay := tokenDeactivationBackoff(nextAttempt)
			w.log.Warn("PushRetryWorker: token deactivation retry failed",
				zap.String("token_suffix", tokenSuffix(p.token)),
				zap.Int("attempt", nextAttempt),
				zap.Duration("next_after", delay),
				zap.Error(err),
			)
			if _, scheduleErr := w.db.Pool().Exec(ctx, `
				UPDATE push_retry_queue
				SET token_deactivation_attempts = $2,
				    token_deactivation_next_at = NOW() + make_interval(secs => $3),
				    updated_at = NOW()
				WHERE fcm_token = $1
				  AND token_deactivation_pending = true
			`, p.token, nextAttempt, delay.Seconds()); scheduleErr != nil {
				w.log.Warn("PushRetryWorker: failed to schedule token deactivation retry",
					zap.String("token_suffix", tokenSuffix(p.token)),
					zap.Error(scheduleErr),
				)
			}
			continue
		}
		if _, err := w.db.Pool().Exec(ctx, `
			UPDATE push_retry_queue
			SET token_deactivation_pending = false,
			    token_deactivation_attempts = 0,
			    token_deactivation_next_at = NOW(),
			    updated_at = NOW()
			WHERE fcm_token = $1
			  AND token_deactivation_pending = true
		`, p.token); err != nil {
			w.log.Warn("PushRetryWorker: failed to clear token deactivation obligation",
				zap.String("token_suffix", tokenSuffix(p.token)),
				zap.Error(err),
			)
		}
	}
}

// tokenDeactivationBackoff maps the failing attempt number to the next retry
// delay. The initial invalid-token failure schedules attempt 1 at +1 minute.
func tokenDeactivationBackoff(attempt int) time.Duration {
	switch {
	case attempt <= 1:
		return 1 * time.Minute
	case attempt == 2:
		return 5 * time.Minute
	case attempt == 3:
		return 15 * time.Minute
	default:
		return 1 * time.Hour
	}
}

func tokenSuffix(token string) string {
	if len(token) <= 8 {
		return token
	}
	return token[len(token)-8:]
}

// processBatch processes a batch of pending push retries.
func (w *PushRetryWorker) processBatch(ctx context.Context) error {
	w.processPendingTokenDeactivations(ctx)

	entries, err := w.fetchPendingRetries(ctx)
	if err != nil {
		return fmt.Errorf("fetch pending retries: %w", err)
	}

	if len(entries) == 0 {
		return nil
	}

	w.log.Debug("Processing push retry batch", zap.Int("count", len(entries)))

	for _, entry := range entries {
		if err := w.processEntry(ctx, entry); err != nil {
			w.log.Warn("Failed to process push retry entry",
				zap.String("entry_id", entry.ID.String()),
				zap.Error(err),
			)
		}
	}

	return nil
}

// pushRetryQueueEntry represents a pending push retry entry.
type pushRetryQueueEntry struct {
	ID                       uuid.UUID
	NotificationID           uuid.UUID
	RecipientID              uuid.UUID
	FCMToken                 string
	Attempts                 int
	NextAttemptAt            time.Time
	ExpiresAt                time.Time
	Title                    string
	Body                     string
	Data                     map[string]interface{}
	Status                   string
	ProviderMessageID        *string
	LastAttemptAt            *time.Time
	TokenDeactivationPending bool
}

// fetchPendingRetries retrieves ready-to-retry entries from the queue.
func (w *PushRetryWorker) fetchPendingRetries(ctx context.Context) ([]pushRetryQueueEntry, error) {
	// Atomic claim: rows are selected with SKIP LOCKED and immediately leased
	// by moving next_attempt_at forward. A crashed worker's row becomes
	// claimable again when the lease expires; terminal/accepted rows are kept.
	return w.claim(ctx, "", nil, w.batchSize)
}

// ProcessNotification immediately processes the pending per-token rows for one
// notification. It is the accelerator used after notification commit; the same
// rows remain recoverable by the periodic worker.
func (w *PushRetryWorker) ProcessNotification(ctx context.Context, notificationID uuid.UUID) error {
	entries, err := w.claim(ctx, "AND notification_id = $3", []any{notificationID}, pushBatchSize)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := w.processEntry(ctx, entry); err != nil {
			w.log.Warn("Failed to process immediate push obligation",
				zap.String("entry_id", entry.ID.String()),
				zap.Error(err),
			)
		}
	}
	return nil
}

func (w *PushRetryWorker) claim(
	ctx context.Context,
	filter string,
	filterArgs []any,
	limit int,
) ([]pushRetryQueueEntry, error) {
	query := `
		WITH claimed AS (
			SELECT id
			FROM push_retry_queue
			WHERE status IN ('pending', 'retry_pending', 'processing')
			  AND next_attempt_at <= NOW()
			  AND expires_at > NOW()
			  ` + filter + `
			ORDER BY next_attempt_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE push_retry_queue q
		SET status = 'processing',
		    next_attempt_at = NOW() + make_interval(secs => $2),
		    last_attempt_at = NOW(),
		    updated_at = NOW()
		FROM claimed
		WHERE q.id = claimed.id
		RETURNING
			q.id, q.notification_id, q.recipient_id, q.fcm_token,
			q.attempts, q.next_attempt_at, q.expires_at,
			q.title, q.body, q.data, q.status,
			q.provider_message_id, q.last_attempt_at, q.token_deactivation_pending
	`
	args := []any{limit, pushDispatchLease.Seconds()}
	args = append(args, filterArgs...)

	rows, err := w.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []pushRetryQueueEntry
	for rows.Next() {
		var e pushRetryQueueEntry
		if err := rows.Scan(
			&e.ID, &e.NotificationID, &e.RecipientID, &e.FCMToken,
			&e.Attempts, &e.NextAttemptAt, &e.ExpiresAt,
			&e.Title, &e.Body, &e.Data, &e.Status,
			&e.ProviderMessageID, &e.LastAttemptAt, &e.TokenDeactivationPending,
		); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}

	return entries, rows.Err()
}

// processEntry attempts delivery for exactly one (notification, token) row.
func (w *PushRetryWorker) processEntry(ctx context.Context, entry pushRetryQueueEntry) error {
	if w.sender == nil {
		return w.markPermanentlyFailed(ctx, entry, entry.Attempts+1, "push sender not configured", false)
	}

	// Preserve the original push payload (notification type, actor metadata).
	notif := make(map[string]interface{}, len(entry.Data)+2)
	for k, v := range entry.Data {
		notif[k] = v
	}
	notif["id"] = entry.NotificationID.String()
	notif["recipient_id"] = entry.RecipientID.String()
	if _, ok := notif["type"]; !ok {
		notif["type"] = "push_retry"
	}

	if tokenSender, ok := w.sender.(TokenPushSender); ok && entry.FCMToken != "" {
		result := tokenSender.SendTokenNotification(ctx, notif, entry.Title, entry.Body, entry.FCMToken)
		switch result.Outcome {
		case notificationentity.TokenPushAccepted:
			w.logRetryDelivery(entry.NotificationID, entry.RecipientID, "sent", entry.Attempts+1, "")
			return w.markProviderAccepted(ctx, entry.ID, result.MessageID)
		case notificationentity.TokenPushRetryable:
			return w.scheduleRetry(ctx, entry, result.Error)
		default:
			reason := result.Error
			if reason == "" {
				reason = "permanent provider rejection"
			}
			return w.markPermanentlyFailed(ctx, entry, entry.Attempts+1, reason, result.DeactivationFailed)
		}
	}

	// Fallback for legacy/fake senders that do not expose per-token outcomes.
	err := w.sender.SendNotification(ctx, nil, notif, entry.Title, entry.Body)
	if err == nil {
		w.logRetryDelivery(entry.NotificationID, entry.RecipientID, "sent", entry.Attempts+1, "")
		return w.markProviderAccepted(ctx, entry.ID, "")
	}
	return w.scheduleRetry(ctx, entry, err.Error())
}

func (w *PushRetryWorker) scheduleRetry(ctx context.Context, entry pushRetryQueueEntry, reason string) error {
	nextAttempt := w.calculateNextAttempt(entry.Attempts + 1)
	if entry.Attempts+1 >= maxPushRetryAttempts || nextAttempt.After(entry.ExpiresAt) {
		terminalReason := fmt.Sprintf("exhausted after %d attempts: %s", entry.Attempts+1, reason)
		if nextAttempt.After(entry.ExpiresAt) {
			terminalReason = "retry window exceeded: " + reason
		}
		return w.markPermanentlyFailed(ctx, entry, entry.Attempts+1, terminalReason, false)
	}
	w.logRetryDelivery(entry.NotificationID, entry.RecipientID, "retrying", entry.Attempts+1, reason)
	return w.markRetryPending(ctx, entry.ID, entry.Attempts+1, nextAttempt, reason)
}

func (w *PushRetryWorker) markProviderAccepted(ctx context.Context, id uuid.UUID, messageID string) error {
	tag, err := w.db.Pool().Exec(ctx, `
		UPDATE push_retry_queue
		SET status = 'provider_accepted',
		    provider_message_id = NULLIF($2, ''),
		    last_error = NULL,
		    updated_at = NOW()
		WHERE id = $1
	`, id, messageID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("push obligation %s disappeared or changed before provider_accepted was persisted", id)
	}
	return nil
}

func (w *PushRetryWorker) markRetryPending(ctx context.Context, id uuid.UUID, attempts int, nextAttempt time.Time, lastError string) error {
	tag, err := w.db.Pool().Exec(ctx, `
		UPDATE push_retry_queue
		SET status = 'retry_pending',
		    attempts = $2,
		    next_attempt_at = $3,
		    last_error = $4,
		    updated_at = NOW()
		WHERE id = $1
	`, id, attempts, nextAttempt, lastError)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("push obligation %s disappeared or changed before retry_pending was persisted", id)
	}
	return nil
}

func (w *PushRetryWorker) markPermanentlyFailed(
	ctx context.Context,
	entry pushRetryQueueEntry,
	attempts int,
	reason string,
	tokenDeactivationPending bool,
) error {
	tag, err := w.db.Pool().Exec(ctx, `
		UPDATE push_retry_queue
		SET status = 'permanently_failed',
		    attempts = $2,
		    last_error = $3,
		    token_deactivation_pending = token_deactivation_pending OR $4,
		    token_deactivation_attempts = CASE
		        WHEN $4 AND NOT token_deactivation_pending
		            THEN GREATEST(token_deactivation_attempts, 1)
		        ELSE token_deactivation_attempts
		    END,
		    token_deactivation_next_at = CASE
		        WHEN $4 AND NOT token_deactivation_pending
		            THEN NOW() + INTERVAL '1 minute'
		        ELSE token_deactivation_next_at
		    END,
		    updated_at = NOW()
		WHERE id = $1
	`, entry.ID, attempts, reason, tokenDeactivationPending)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("push obligation %s disappeared or changed before permanently_failed was persisted", entry.ID)
	}
	w.logRetryDelivery(entry.NotificationID, entry.RecipientID, "failed", attempts, reason)
	w.log.Warn("PushRetryWorker: token permanently failed",
		zap.String("entry_id", entry.ID.String()),
		zap.String("notification_id", entry.NotificationID.String()),
		zap.Int("attempts", attempts),
		zap.String("reason", reason),
		zap.Bool("token_deactivation_pending", tokenDeactivationPending),
	)
	return nil
}

// logRetryDelivery emits a delivery log event asynchronously (non-blocking).
func (w *PushRetryWorker) logRetryDelivery(
	notificationID, recipientID uuid.UUID,
	status string,
	attempt int,
	reason string,
) {
	if w.deliveryLogger == nil {
		return
	}

	metadata := map[string]interface{}{
		"retry_attempt": attempt,
		"max_attempts":  maxPushRetryAttempts,
	}

	go func() {
		w.deliveryLogger.LogDelivery(
			context.Background(),
			notificationID, recipientID,
			"push_retry", status,
			reason, metadata,
		)
	}()
}

// calculateNextAttempt returns the next retry time using exponential backoff with ±20% jitter.
func (w *PushRetryWorker) calculateNextAttempt(attempt int) time.Time {
	var delay time.Duration
	switch attempt {
	case 1:
		delay = 1 * time.Minute
	case 2:
		delay = 5 * time.Minute
	case 3:
		delay = 15 * time.Minute
	case 4:
		delay = 1 * time.Hour
	case 5:
		delay = 4 * time.Hour
	default:
		delay = 8 * time.Hour
	}

	// ±20% jitter to avoid thundering herd.
	jitter := time.Duration(float64(delay) * 0.2 * (2.0*float64(time.Now().UnixNano()%1000)/1000.0 - 1.0))
	return time.Now().Add(delay + jitter)
}

// EnqueuePushRetry inserts a new entry into the push_retry_queue.
// Called by PushService on initial FCM send failure.
// Idempotent: ON CONFLICT DO NOTHING prevents duplicate retry entries
// for the same (notification_id, fcm_token) within the 24h window.
func EnqueuePushRetry(
	ctx context.Context,
	db *dbpkg.DB,
	notificationID, recipientID uuid.UUID,
	fcmToken, title, body string,
	data map[string]interface{},
) error {
	query := `
		INSERT INTO push_retry_queue (
			notification_id, recipient_id, fcm_token,
			attempts, max_attempts, next_attempt_at, expires_at,
			title, body, data
		) VALUES ($1, $2, $3, 0, $4, NOW(), NOW() + INTERVAL '24 hours', $5, $6, $7)
		ON CONFLICT DO NOTHING
	`

	_, err := db.Pool().Exec(ctx, query,
		notificationID, recipientID, fcmToken,
		maxPushRetryAttempts, title, body, data,
	)
	return err
}
