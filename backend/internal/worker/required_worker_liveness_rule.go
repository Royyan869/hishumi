package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	alertentity "github.com/hishumi/backend/internal/platform/alert/entity"
	"github.com/hishumi/backend/internal/monitoring"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// Group key for the aggregate required-worker liveness alert. A single
// aggregate key (not per worker) matches the DetectionRule contract of one
// finding per cycle; per-worker identity is carried in metadata and in the
// /health/system worker_liveness payload.
const RequiredWorkerLivenessGroupKey = "required_worker_not_running:active"

// LivenessAlertResolver resolves active alerts by group key. It is satisfied
// by *application.AlertService in production and by a fake in tests.
type LivenessAlertResolver interface {
	ResolveActiveByGroupKey(ctx context.Context, groupKey string, resolvedBy uuid.UUID) (int, error)
}

// RequiredWorkerLivenessRule detects Owner-required workers that are
// intended enabled but observably not running.
//
// READ-ONLY with respect to business state: it never starts, stops, or
// reconfigures workers. Its only write is the operational alert itself.
//
// Alert policy (Owner D2):
//   - intended && actual=="stopped" → alert (warning).
//   - intended && actual=="unknown" → NO alert (transient shutdown
//     ambiguity must not spam); still visible as degraded in /health/system.
//   - !intended ("disabled") → normal, never an alert.
//   - dormant workers are not part of the spec list at all.
type RequiredWorkerLivenessRule struct {
	provider WorkerLivenessProvider
	resolver LivenessAlertResolver
	log      *zap.Logger
}

// NewRequiredWorkerLivenessRule creates the rule. provider supplies the live
// snapshot (shared with /health/system); resolver clears the alert on
// recovery and may be nil (detection-only, e.g. when alerting is disabled).
func NewRequiredWorkerLivenessRule(provider WorkerLivenessProvider, resolver LivenessAlertResolver, log *zap.Logger) *RequiredWorkerLivenessRule {
	if log == nil {
		log = zap.NewNop()
	}
	return &RequiredWorkerLivenessRule{
		provider: provider,
		resolver: resolver,
		log:      log,
	}
}

func (r *RequiredWorkerLivenessRule) Name() string {
	return "required_worker_liveness"
}

// Detect reports true when at least one intended worker is observably
// stopped. The finding aggregates all stopped workers of this cycle.
func (r *RequiredWorkerLivenessRule) Detect(ctx context.Context, tx db.Tx) (bool, *AnomalyFinding, error) {
	if r.provider == nil {
		return false, nil, nil
	}

	var stopped []monitoring.RequiredWorkerStatus
	for _, s := range r.provider() {
		if s.Intended && s.Actual == monitoring.WorkerActualStopped {
			stopped = append(stopped, s)
		}
	}

	if len(stopped) == 0 {
		return false, nil, nil
	}

	names := make([]string, 0, len(stopped))
	detail := make([]map[string]interface{}, 0, len(stopped))
	for _, s := range stopped {
		names = append(names, s.Name)
		detail = append(detail, map[string]interface{}{
			"name":     s.Name,
			"intended": s.Intended,
			"actual":   s.Actual,
			"reason":   s.Reason,
		})
	}

	groupKey := RequiredWorkerLivenessGroupKey
	entityID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("required-worker-liveness"))

	metadata := alertentity.AlertMetadata{
		"stopped_workers": names,
		"stopped_count":   len(stopped),
		"detail":          detail,
		"detected_at":     time.Now().UTC().Format(time.RFC3339),
	}

	return true, &AnomalyFinding{
		AlertType:  alertentity.AlertTypeRequiredWorkerNotRunning,
		Severity:   alertentity.SeverityWarning,
		EntityType: "worker",
		EntityID:   entityID,
		Message: fmt.Sprintf("%d required worker(s) intended but not running: %v",
			len(stopped), names),
		Metadata: metadata,
		GroupKey: &groupKey,
	}, nil
}

// ResolveRecovered resolves the aggregate liveness alert once no intended
// worker is observably stopped. Unknown-only states do not block
// resolution: an "unknown" snapshot is transient shutdown ambiguity, and
// holding a stale stopped-alert for it would be a false positive.
func (r *RequiredWorkerLivenessRule) ResolveRecovered(ctx context.Context) (int, error) {
	if r.provider == nil || r.resolver == nil {
		return 0, nil
	}
	for _, s := range r.provider() {
		if s.Intended && s.Actual == monitoring.WorkerActualStopped {
			return 0, nil
		}
	}
	return r.resolver.ResolveActiveByGroupKey(ctx, RequiredWorkerLivenessGroupKey, uuid.Nil)
}
