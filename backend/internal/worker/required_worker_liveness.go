package worker

import (
	"time"

	"github.com/hishumi/backend/internal/monitoring"
)

// RequiredWorkerProbeTimeout bounds a single IsRunning() lifecycle read.
//
// Most worker Stop() implementations hold the lifecycle mutex while waiting
// for the run loop (up to 10s). A health snapshot must never block behind
// that, so a probe that does not answer in time is reported as "unknown"
// rather than stalling the /health/system response.
const RequiredWorkerProbeTimeout = 250 * time.Millisecond

// RequiredWorkerSpec declares one Owner-required worker for operational
// liveness observation.
//
// IntendedEnabled must be the exact gate result used at startup wiring
// (the workerEnabled() outcome), so intent can never drift from what was
// actually started. Check must call the worker's IsRunning().
type RequiredWorkerSpec struct {
	Name            string
	Purpose         string
	IntendedEnabled bool
	Check           func() bool
}

// WorkerLivenessProvider returns the current snapshot of all required
// workers. It is built once at startup wiring and shared by the operational
// health handler and the liveness alert rule so both surfaces observe the
// same state.
type WorkerLivenessProvider func() []monitoring.RequiredWorkerStatus

// SnapshotRequiredWorkers evaluates every spec into an explicit lifecycle
// status. It never claims functional health: "running" means the lifecycle
// flag was observed true within the probe timeout, nothing more.
func SnapshotRequiredWorkers(specs []RequiredWorkerSpec) []monitoring.RequiredWorkerStatus {
	statuses := make([]monitoring.RequiredWorkerStatus, 0, len(specs))
	for _, spec := range specs {
		statuses = append(statuses, snapshotOne(spec))
	}
	return statuses
}

func snapshotOne(spec RequiredWorkerSpec) monitoring.RequiredWorkerStatus {
	if !spec.IntendedEnabled {
		return monitoring.RequiredWorkerStatus{
			Name:     spec.Name,
			Intended: false,
			Actual:   monitoring.WorkerActualDisabled,
			Degraded: false,
			Reason:   spec.Name + " is intentionally not enabled — normal by Owner policy",
		}
	}

	running, known := probeIsRunning(spec.Check)
	switch {
	case !known:
		return monitoring.RequiredWorkerStatus{
			Name:     spec.Name,
			Intended: true,
			Actual:   monitoring.WorkerActualUnknown,
			Degraded: true,
			Reason:   spec.Name + " is intended but state could not be determined within the snapshot timeout (possible shutdown ambiguity) — treated as degraded, not healthy",
		}
	case running:
		return monitoring.RequiredWorkerStatus{
			Name:     spec.Name,
			Intended: true,
			Actual:   monitoring.WorkerActualRunning,
			Degraded: false,
			Reason:   spec.Name + " is started (lifecycle state only — not a functional health claim)",
		}
	default:
		return monitoring.RequiredWorkerStatus{
			Name:     spec.Name,
			Intended: true,
			Actual:   monitoring.WorkerActualStopped,
			Degraded: true,
			Reason:   spec.Name + " is intended but not running — operator attention required",
		}
	}
}

// probeIsRunning reads check() with a timeout. It returns (running, known):
// known==false means the read did not complete in time and no claim about
// the worker state is made.
func probeIsRunning(check func() bool) (running bool, known bool) {
	if check == nil {
		return false, false
	}
	result := make(chan bool, 1)
	go func() {
		result <- check()
	}()
	select {
	case running = <-result:
		return running, true
	case <-time.After(RequiredWorkerProbeTimeout):
		return false, false
	}
}
