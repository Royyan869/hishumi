package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/interaction/notification/entity"
	"github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	firebasepkg "github.com/hishumi/backend/pkg/firebase"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
)

// PoolQuerier is the minimal interface required by PushService for FCM token
// pool-fallback queries. Satisfied by *pgxpool.Pool and by test fakes.
type PoolQuerier interface {
	Query(ctx context.Context, query string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
}

// PushRetryQueue defines the interface for enqueuing failed push notifications.
type PushRetryQueue interface {
	EnqueuePushRetry(
		ctx context.Context,
		notificationID, recipientID uuid.UUID,
		fcmToken, title, body string,
		data map[string]interface{},
	) error
}

// BatchPushClient is the minimal FCM send surface PushService depends on.
// Satisfied by *firebasepkg.Client; tests inject fakes to exercise the
// failure contract without a real Firebase backend.
type BatchPushClient interface {
	SendBatchPush(ctx context.Context, fcmTokens []string, title, body string, data map[string]string) ([]string, error)
}

// SinglePushClient is the per-token FCM send surface. Satisfied by
// *firebasepkg.Client.
type SinglePushClient interface {
	SendTokenPush(ctx context.Context, token, title, body string, data map[string]string) (string, error)
}

// PushService handles sending push notifications via FCM.
//
// HARDENED (SESSION 2):
// - Failed pushes are enqueued for retry (no fire-and-forget)
// - Retry queue implements exponential backoff with 24h window
//
// CONTRACT (retry-fix):
//   - SendNotification returns non-nil when the FCM batch send fails, after
//     enqueueing retry entries. Callers (sendPushAsync, PushRetryWorker) rely
//     on this to avoid treating transport failures as success.
//   - No-op paths (no tokens, mock mode, token lookup failure) still return nil.
//
// PushProviderSendTimeout bounds ONE provider call, including Firebase SDK
// internal retries and the underlying HTTP request. It must stay well below
// the 5-minute queue lease.
const PushProviderSendTimeout = 60 * time.Second

type PushService struct {
	batchPush       BatchPushClient  // nil = messaging unavailable (mock mode)
	singlePush      SinglePushClient // nil = per-token messaging unavailable (mock mode)
	tokenRepo       *repository.FCMTokenRepository
	retryQueue      PushRetryQueue // Optional: if nil, no retry
	providerTimeout time.Duration  // test seam; zero uses PushProviderSendTimeout
	log             *zap.Logger
}

// NewPushService creates a new PushService.
// pool is used as the DB fallback when SendNotification is called with tx=nil
// (the normal async push path). Passing pool=nil is safe: token lookup will
// return a controlled error (logged as Warn) instead of panicking.
//
// batchPush is derived from firebaseClient: it is set only when both the
// client and its MessagingClient are non-nil (real Firebase mode). In mock
// mode (firebaseClient nil, or MessagingClient nil) batchPush stays nil and
// SendNotification no-ops — preserving the existing mock-mode behavior.
func NewPushService(firebaseClient *firebasepkg.Client, pool PoolQuerier, retryQueue PushRetryQueue, log *zap.Logger) *PushService {
	if log == nil {
		log = zap.NewNop()
	}
	var batchPush BatchPushClient
	var singlePush SinglePushClient
	if firebaseClient != nil && firebaseClient.MessagingClient != nil {
		batchPush = firebaseClient
		singlePush = firebaseClient
	}
	return &PushService{
		batchPush:       batchPush,
		singlePush:      singlePush,
		tokenRepo:       repository.NewFCMTokenRepository(pool),
		retryQueue:      retryQueue,
		providerTimeout: PushProviderSendTimeout,
		log:             log,
	}
}

// SendNotification sends a push notification for a given notification.
// Implements worker.PushSender interface.
// It safely handles cases where:
// - No FCM tokens exist for the user
// - All tokens are invalid
// - FCM sending fails
//
// Notification record creation is NOT affected by push failures.
//
// The notification parameter can be either:
// - *entity.Notification: Full notification entity with all fields
// - map[string]interface{}: Minimal notification info from worker (contains recipient_id, type, data)
//
// HARDENED (SESSION 2):
// - Failed pushes are enqueued for retry if retryQueue is configured
//
// CONTRACT (retry-fix):
//   - nil: the push attempt completed without a transport-level FCM failure
//     (success OR legitimate no-op: no tokens, mock mode, token lookup failure).
//   - non-nil: the FCM batch send failed after retry entries were enqueued.
//     Callers must NOT treat this as success (retry worker schedules backoff;
//     async push path logs delivery "failed").
func (s *PushService) SendNotification(ctx context.Context, tx interface{}, notification interface{}, title, body string) error {
	return s.sendNotification(ctx, tx, notification, title, body)
}

// SendTokenNotification performs ONE provider attempt for ONE token. It is the
// per-token authority used by the durable push queue. It never enqueues retries
// itself; the caller persists the returned outcome on that token's row.
func (s *PushService) SendTokenNotification(
	ctx context.Context,
	notification interface{},
	title, body, token string,
) entity.TokenPushResult {
	recipientID, notifyType, data, _ := parsePushNotification(notification)
	if recipientID == uuid.Nil {
		return entity.TokenPushResult{Outcome: entity.TokenPushPermanent, Error: "invalid recipient id"}
	}
	if token == "" {
		return entity.TokenPushResult{Outcome: entity.TokenPushPermanent, Error: "empty fcm token"}
	}
	if s.singlePush == nil {
		// Mock/no messaging client: provider send is legitimately unavailable,
		// so the obligation is complete (never an infinite retry).
		return entity.TokenPushResult{Outcome: entity.TokenPushAccepted}
	}

	fcmData := s.buildDataPayload(data, notifyType)
	timeout := s.providerTimeout
	if timeout <= 0 {
		timeout = PushProviderSendTimeout
	}
	// The SAME context reaches MessagingClient.Send. Firebase's HTTP client
	// passes it to http.Request.WithContext and waits on ctx.Done during its
	// internal retry sleeps, so this bounds the whole provider operation.
	providerCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	messageID, err := s.singlePush.SendTokenPush(providerCtx, token, title, body, fcmData)
	if err == nil {
		return entity.TokenPushResult{Outcome: entity.TokenPushAccepted, MessageID: messageID}
	}

	if firebasepkg.IsInvalidTokenError(err) {
		deactivationFailed := false
		if deactErr := s.tokenRepo.DeactivateByToken(ctx, nil, token); deactErr != nil {
			deactivationFailed = true
			s.log.Warn("Failed to deactivate invalid FCM token", zap.Error(deactErr))
		}
		return entity.TokenPushResult{
			Outcome:            entity.TokenPushPermanent,
			Error:              err.Error(),
			InvalidToken:       true,
			DeactivationFailed: deactivationFailed,
		}
	}
	if firebasepkg.IsPermanentPushError(err) {
		return entity.TokenPushResult{Outcome: entity.TokenPushPermanent, Error: err.Error()}
	}
	// Unknown transport/network/provider errors are treated as retryable.
	// They are bounded by attempts/expiry, so an unclassifiable error cannot
	// become an infinite retry loop.
	return entity.TokenPushResult{Outcome: entity.TokenPushRetryable, Error: err.Error()}
}

// DeactivateToken is the canonical deactivation seam used by PushRetryWorker
// to retry a failed invalid-token deactivation. It is idempotent.
func (s *PushService) DeactivateToken(ctx context.Context, token string) error {
	return s.tokenRepo.DeactivateByToken(ctx, nil, token)
}

func parsePushNotification(notification interface{}) (uuid.UUID, string, map[string]interface{}, uuid.UUID) {
	var recipientID, notificationID uuid.UUID
	var notifyType string
	var data map[string]interface{}

	switch n := notification.(type) {
	case *entity.Notification:
		recipientID = n.RecipientID
		notifyType = string(n.Type)
		data = n.Data
		notificationID = n.ID
	case map[string]interface{}:
		if recipientIDStr, ok := n["recipient_id"].(string); ok {
			if parsed, err := uuid.Parse(recipientIDStr); err == nil {
				recipientID = parsed
			}
		}
		notifyType, _ = n["type"].(string)
		data = n
		if idStr, ok := n["id"].(string); ok {
			if parsed, err := uuid.Parse(idStr); err == nil {
				notificationID = parsed
			}
		}
	}
	return recipientID, notifyType, data, notificationID
}

func (s *PushService) sendNotification(
	ctx context.Context,
	tx interface{},
	notification interface{},
	title, body string,
) error {
	recipientID, notifyType, data, notificationID := parsePushNotification(notification)
	if recipientID == uuid.Nil {
		s.log.Warn("Invalid recipient ID for push notification")
		return nil
	}
	if notifyType == "" && data != nil {
		notifyType, _ = data["type"].(string)
	}

	// Get active FCM tokens for the recipient
	tokens, err := s.tokenRepo.GetActiveTokensByUser(ctx, tx, recipientID)
	if err != nil {
		s.log.Warn("Failed to get FCM tokens for push",
			zap.String("recipient_id", recipientID.String()),
			zap.Error(err),
		)
		// FAIL-SAFE: Don't fail - notification record is still created
		return nil
	}

	if len(tokens) == 0 {
		s.log.Debug("No active FCM tokens for user, skipping push",
			zap.String("recipient_id", recipientID.String()),
		)
		return nil
	}

	// Prepare data payload for navigation
	fcmData := s.buildDataPayload(data, notifyType)

	// Collect FCM token strings
	fcmTokens := make([]string, len(tokens))
	for i, t := range tokens {
		fcmTokens[i] = t.Token
	}

	// Send push notification via Firebase
	// If Firebase messaging client is not available (mock mode), just log
	if s.batchPush == nil {
		s.log.Debug("Firebase messaging client not available, skipping push",
			zap.String("recipient_id", recipientID.String()),
			zap.Int("token_count", len(fcmTokens)),
		)
		return nil
	}

	// Send to all tokens
	invalidTokens, err := s.batchPush.SendBatchPush(ctx, fcmTokens, title, body, fcmData)
	if err != nil {
		s.log.Warn("Failed to send batch FCM push",
			zap.String("recipient_id", recipientID.String()),
			zap.Error(err),
		)

		// Legacy batch path: enqueue per-token retries. The canonical
		// per-token delivery path uses SendTokenNotification and never reaches
		// this branch.
		if s.retryQueue != nil {
			for _, token := range fcmTokens {
				// Skip invalid tokens
				isInvalid := false
				for _, invalid := range invalidTokens {
					if token == invalid {
						isInvalid = true
						break
					}
				}
				if isInvalid {
					continue
				}

				// Enqueue for retry
				if retryErr := s.retryQueue.EnqueuePushRetry(
					ctx,
					notificationID,
					recipientID,
					token,
					title,
					body,
					data,
				); retryErr != nil {
					s.log.Error("Failed to enqueue push retry",
						zap.String("recipient_id", recipientID.String()),
						zap.Error(retryErr),
					)
				}
			}
		}

		// CONTRACT (retry-fix): surface the FCM failure to callers so the
		// retry worker does not treat the entry as delivered, and the async
		// push path logs delivery as "failed" instead of "sent".
		// Notification record creation is unaffected: push is async.
		return fmt.Errorf("fcm batch send failed: %w", err)
	}

	// Clean up invalid tokens asynchronously (don't block)
	if len(invalidTokens) > 0 {
		go s.cleanupInvalidTokens(context.Background(), recipientID, invalidTokens)
	}

	s.log.Debug("Push notification sent successfully",
		zap.String("recipient_id", recipientID.String()),
		zap.Int("token_count", len(fcmTokens)),
		zap.Int("invalid_count", len(invalidTokens)),
	)

	return nil
}

// buildDataPayload builds the data payload for FCM.
// This includes navigation data and notification metadata.
func (s *PushService) buildDataPayload(data map[string]interface{}, notifyType string) map[string]string {
	fcmData := make(map[string]string)

	// Add notification type for routing
	if notifyType != "" {
		fcmData["type"] = notifyType
	}

	// Add navigation data from the notification's Data field
	if data != nil {
		for k, v := range data {
			// Convert interface{} to string
			switch val := v.(type) {
			case string:
				fcmData[k] = val
			case uuid.UUID:
				fcmData[k] = val.String()
			case int, int32, int64:
				fcmData[k] = fmt.Sprintf("%d", val)
			case float64:
				fcmData[k] = fmt.Sprintf("%.0f", val)
			case bool:
				if val {
					fcmData[k] = "true"
				} else {
					fcmData[k] = "false"
				}
			}
		}
	}

	return fcmData
}

// cleanupInvalidTokens removes invalid FCM tokens from the database.
// This runs asynchronously to avoid blocking the notification flow.
func (s *PushService) cleanupInvalidTokens(ctx context.Context, userID uuid.UUID, invalidTokens []string) {
	for _, token := range invalidTokens {
		if err := s.tokenRepo.DeactivateByToken(ctx, nil, token); err != nil {
			s.log.Warn("Failed to deactivate invalid FCM token",
				zap.String("token", token[:20]+"..."),
				zap.Error(err),
			)
		}
	}

	s.log.Info("Cleaned up invalid FCM tokens",
		zap.String("user_id", userID.String()),
		zap.Int("count", len(invalidTokens)),
	)
}
