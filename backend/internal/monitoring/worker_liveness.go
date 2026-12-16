package monitoring

// RequiredWorkerStatus describes the operational liveness of one worker the
// Owner considers REQUIRED for beta business operation, as observed by the
// operational health surface (GET /health/system).
//
// It deliberately reports lifecycle state only — never functional health.
// A worker reporting "running" has started and not yet stopped; it says
// nothing about whether the worker is successfully moving money, polling,
// or recovering transactions.
//
// Status is one of:
//   - "disabled": the worker is intentionally not enabled (opt-out / opt-in
//     left off). Normal by Owner policy; never a failure.
//   - "running":  intended AND the lifecycle probe observed IsRunning()==true.
//   - "stopped":  intended BUT the probe observed IsRunning()==false.
//     Operational degradation; raises an actionable alert.
//   - "unknown":  intended BUT the probe could not determine state within the
//     snapshot timeout (e.g. the worker holds its lifecycle lock while
//     shutting down). Honestly unknown — never reported as healthy.
//     Visible as degraded; does not raise a liveness alert by itself so that
//     brief shutdown ambiguity cannot spam the alert pipeline.
type RequiredWorkerStatus struct {
	Name      string `json:"name"`
	Intended  bool   `json:"intended"`
	Actual    string `json:"actual"`
	Degraded  bool   `json:"degraded"`
	Reason    string `json:"reason"`
}

// Lifecycle states for RequiredWorkerStatus.Actual.
const (
	WorkerActualDisabled = "disabled"
	WorkerActualRunning  = "running"
	WorkerActualStopped  = "stopped"
	WorkerActualUnknown  = "unknown"
)

// AnyRequiredWorkerDegraded reports whether any required worker snapshot is
// degraded (stopped or unknown while intended).
func AnyRequiredWorkerDegraded(statuses []RequiredWorkerStatus) bool {
	for _, s := range statuses {
		if s.Degraded {
			return true
		}
	}
	return false
}
