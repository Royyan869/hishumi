package evaluator

// D1 — /posts/:id (content detail) governance convergence adapter.
//
// This file lands the pure adapter type + mapping function used to translate
// the canonical EvaluatePostDetail shadow decision into an enforcement-
// ready outcome. It mirrors search_post_adapter.go / feed_adapter.go BUT
// honors detail-surface doctrine differences:
//
//   * Feed / /search/posts are DISCOVERY surfaces — further-restrict-only;
//     UNKNOWN fail-OPEN (feed) or fail-CLOSED-on-input-invalid only
//     (/search/posts); TOMBSTONE / REDACT emit lifecycle override on the
//     wire so the row remains visible with a degraded card.
//
//   * /posts/:id is a DETAIL surface — the viewer explicitly navigated
//     to a single object. Detail-surface doctrine:
//       - fail-CLOSED on UNKNOWN (the seam must NEVER silently pass an
//         unhydrated decision through to the wire);
//       - tombstone semantic is HTTP 404 on this surface (existing
//         architectural truth — see post_handler.go GetContent gate),
//         no in-wire tombstone JSON body, no LifecycleOverrides map on the
//         enforcement result.
//
// CONTRACT:
//
//   - Pure: no DB reads, no IO, no logging. Caller-side telemetry only.
//   - Single source of decision truth: the canonical ShadowDecision enum
//     from shadow_types.go. No new top-level enum is introduced.
//   - Enforcement is unconditional. The mapping below IS the canonical
//     business answer; there is no shadow/enforce branch.

// PostDetailDecisionReason is the bounded telemetry-safe reason label
// emitted on a non-ALLOW adapter outcome. Cardinality is intentionally
// narrow — the detail surface coarsens all non-ALLOW decisions to a single
// "deny" or "unknown_fail_closed" reason because the wire response (HTTP
// 404) does not differentiate sub-reasons. Sub-reasons are still observable
// via the existing hishumi_evaluator_shadow_unknown_total /
// hishumi_evaluator_shadow_divergence_total{surface="post_detail"}
// counters.
type PostDetailDecisionReason string

const (
	PostDetailDecisionReasonNone              PostDetailDecisionReason = ""
	PostDetailDecisionReasonDeny              PostDetailDecisionReason = "deny"
	PostDetailDecisionReasonUnknownFailClosed PostDetailDecisionReason = "unknown_fail_closed"
)

// PostDetailDecision is the adapter's per-request enforcement-ready
// output. Note there is no LifecycleOverride field — detail surface
// tombstones via HTTP 404, not via in-wire lifecycle vocabulary. This is a
// deliberate doctrine divergence from feed/search and is documented in the
// package docstring above.
type PostDetailDecision struct {
	// Include reports whether the handler should emit its successful
	// response. Include=false causes the handler to write HTTP 404 instead
	// of the 200 payload the legacy gate already approved.
	Include bool

	// Reason is the bounded telemetry-safe label. Empty when the decision
	// is plain ALLOW.
	Reason PostDetailDecisionReason

	// ShadowDecision passes through the raw evaluator decision for tests
	// and downstream callers that already log against the shadow enum.
	ShadowDecision ShadowDecision
}

// AdaptPostDetailDecision converts the pure shadow evaluator output for
// one content-detail request into an enforcement-ready decision.
//
// Mapping (input → output):
//
//	ShadowDecisionAllow      → Include=true,  Reason=none
//	ShadowDecisionDeny       → Include=false, Reason=deny
//	ShadowDecisionTombstone  → Include=false, Reason=deny  (detail collapses to 404)
//	ShadowDecisionRedact     → Include=false, Reason=deny  (detail collapses to 404)
//	ShadowDecisionUnknown    → Include=false, Reason=unknown_fail_closed
//	  (DETAIL fail-CLOSED on every UNKNOWN reason — doctrine §8.5. This is
//	   the documented inversion of feed's fail-OPEN policy.)
//
// The mapping above is unconditional.
func AdaptPostDetailDecision(
	decision ShadowDecision,
	_ UnknownReason, // accepted for forward-compat + parity with sibling adapters
) PostDetailDecision {
	switch decision {
	case ShadowDecisionAllow:
		return PostDetailDecision{
			Include:        true,
			Reason:         PostDetailDecisionReasonNone,
			ShadowDecision: decision,
		}
	case ShadowDecisionDeny, ShadowDecisionTombstone, ShadowDecisionRedact:
		return PostDetailDecision{
			Include:        false,
			Reason:         PostDetailDecisionReasonDeny,
			ShadowDecision: decision,
		}
	case ShadowDecisionUnknown:
		// Detail fail-CLOSED on every UNKNOWN reason. The handler emits
		// 404; telemetry counter unknown_fail_closed lets ops observe
		// hydration-degradation rate without leaking visibility.
		return PostDetailDecision{
			Include:        false,
			Reason:         PostDetailDecisionReasonUnknownFailClosed,
			ShadowDecision: decision,
		}
	default:
		// Future-proofing: any unrecognised ShadowDecision coarsens to
		// fail-CLOSED with the unknown_fail_closed label. Promoting a new
		// decision value on this surface MUST add an explicit mapping
		// above before it can ship.
		return PostDetailDecision{
			Include:        false,
			Reason:         PostDetailDecisionReasonUnknownFailClosed,
			ShadowDecision: decision,
		}
	}
}
