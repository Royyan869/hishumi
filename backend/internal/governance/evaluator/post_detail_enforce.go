package evaluator

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/hishumi/backend/internal/governance/viewercontext"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
)

// F1-W3B — /posts/:id evaluator fail-CLOSED enforcement helper,
// canonical signature.
//
// EnforcePostDetail is the synchronous, handler-side counterpart to
// the fire-and-forget PostDetailShadowRunner. It consumes the same
// pre-hydrated *viewercontext.ViewerContext + *viewercontext.TargetContext
// + *contententity.Content the handler builds at the boundary, runs the
// SAME pure EvaluatePostDetail decision, translates the result
// through AdaptPostDetailDecision, and returns the allow/deny verdict
// to the handler so non-allow can be converted to HTTP 404 BEFORE
// response serialization.
//
// CANONICAL CONTRACT (D1 / F1-W3B):
//
//   - Unconditional enforcement. There is no mode parameter: the helper
//     always runs the fail-CLOSED pass.
//   - Further-restrict only. The helper NEVER allows a row the legacy
//     handler would have 404'd — the legacy gate runs first; this helper
//     only converts a legacy-200 into a 404 when the evaluator decision
//     disagrees in enforce mode.
//   - Fail-CLOSED on UNKNOWN — doctrine §8.5. The handler emits 404 when
//     overlays did not hydrate.
//   - The shadow runner's async dispatch remains in place AFTER the
//     handler writes the response as pure observability, so the existing
//     shadow_* telemetry continues to fire. The shadow runner and this
//     helper run two passes of the same pure evaluator over the same row;
//     the cost is negligible.
//   - F1-W3B — neither the helper nor the runner touches the DB. Both
//     consume pre-hydrated canonical overlays from the handler boundary.

// PostDetailEnforcementAction is the bounded label set for the
// post_detail_enforcement_applied_total counter. Cardinality
// discipline mirrors the feed / search enforcement counters.
type PostDetailEnforcementAction string

const (
	// PostDetailEnforcementActionDeny404 is emitted once per request the
	// enforce pass converted from a legacy-200 to a 404 because the
	// evaluator returned DENY / TOMBSTONE / REDACT (block, viewer-side
	// lifecycle, owner-side lifecycle, hidden, deleted).
	PostDetailEnforcementActionDeny404 PostDetailEnforcementAction = "deny_404"

	// PostDetailEnforcementActionUnknownFailClosed404 is emitted once
	// per request the enforce pass converted from a legacy-200 to a 404
	// because the evaluator returned UNKNOWN (overlay hydration failure /
	// input-invalid). Distinct from deny_404 so ops can monitor the
	// hydration-degradation rate separately from intentional denies.
	PostDetailEnforcementActionUnknownFailClosed404 PostDetailEnforcementAction = "unknown_fail_closed_404"
)

// PostDetailEnforcementResult is the value returned by
// EnforcePostDetail.
type PostDetailEnforcementResult struct {
	// Allow reports whether the handler should write its successful
	// response. Allow is the adapter's Include flag.
	Allow bool

	// Reason is the bounded telemetry-safe label carried back to the
	// handler so it can decide which 404 reason to emit (or no-op when
	// Allow=true).
	Reason PostDetailDecisionReason

	// ShadowDecision passes through the raw evaluator decision for the
	// handler's structured logs.
	ShadowDecision ShadowDecision
}

// EnforcePostDetail runs the synchronous enforcement pass on one
// /posts/:id request. See the package docstring above for the full
// contract.
//
// F1-W3B — canonical signature consuming pre-hydrated
// *viewercontext.ViewerContext + *viewercontext.TargetContext +
// *contententity.Content. No DB access, no IO, no pool reference.
//
// Enforcement is unconditional:
//   - Runs EvaluatePostDetail + AdaptPostDetailDecision.
//   - Returns Allow=false on every non-ALLOW decision.
//   - Emits one post_detail_enforcement_applied_total{action} per
//     non-allow outcome.
//
// Nil-safety: a nil vc / tc / content causes EvaluatePostDetail to
// classify the request as UNKNOWN/input_invalid. Under fail-CLOSED
// doctrine this becomes Allow=false with reason=unknown_fail_closed.
// The safe-default behaviour prevents a construction defect from
// silently exposing unmoderated content.
func EnforcePostDetail(
	vc *viewercontext.ViewerContext,
	tc *viewercontext.TargetContext,
	content *postentity.Post,
) PostDetailEnforcementResult {
	decision, reason := EvaluatePostDetail(vc, tc, content)
	adapted := AdaptPostDetailDecision(decision, reason)
	if !adapted.Include {
		switch adapted.Reason {
		case PostDetailDecisionReasonDeny:
			contentDetailEnforcementApplied.
				WithLabelValues(string(PostDetailEnforcementActionDeny404)).Inc()
		case PostDetailDecisionReasonUnknownFailClosed:
			contentDetailEnforcementApplied.
				WithLabelValues(string(PostDetailEnforcementActionUnknownFailClosed404)).Inc()
		}
	}
	return PostDetailEnforcementResult{
		Allow:          adapted.Include,
		Reason:         adapted.Reason,
		ShadowDecision: adapted.ShadowDecision,
	}
}

// D1 — Bounded telemetry counters. Mirror of the
// hishumi_evaluator_feed_* trio. Namespace + name + label sets preserved
// VERBATIM across the F1-W3B rebuild so existing dashboards are
// unaffected.

var (
	contentDetailEnforcementApplied = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "hishumi_evaluator_post_detail",
		Name:      "enforcement_applied_total",
		Help:      "Per-request enforcement actions taken by the /posts/:id evaluator. Bounded labels: action in {deny_404, unknown_fail_closed_404}.",
	}, []string{"action"})

	contentDetailWouldEnforceDecisionTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "hishumi_evaluator_post_detail",
		Name:      "would_enforce_decision_total",
		Help:      "Per-request adapter classification emitted by the /posts/:id observability runner. Labels are bounded to the PostDetailDecisionReason enum.",
	}, []string{"adapter_reason"})

	contentDetailEnforceModeTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "hishumi_evaluator_post_detail",
		Name:      "enforce_mode_total",
		Help:      "Per-request count of the /posts/:id evaluator integration. Always labeled mode=enforce.",
	}, []string{"mode"})
)

// recordPostDetailWouldEnforceDecision emits the per-request adapter
// classification. The dominant ALLOW pass-through is intentionally not
// counted; the agreement cell is captured by
// hishumi_evaluator_shadow_divergence_total{surface="post_detail"}.
func recordPostDetailWouldEnforceDecision(reason PostDetailDecisionReason) {
	if reason == PostDetailDecisionReasonNone {
		return
	}
	contentDetailWouldEnforceDecisionTotal.WithLabelValues(string(reason)).Inc()
}

// recordPostDetailEnforceMode emits enforce_mode_total once per
// observability run.
func recordPostDetailEnforceMode() {
	contentDetailEnforceModeTotal.WithLabelValues("enforce").Inc()
}
