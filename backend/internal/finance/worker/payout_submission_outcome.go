package worker

import "fmt"

// AmbiguousSubmissionError indicates that a payout request may have reached the
// gateway, but its external outcome could not be determined.
//
// Examples: timeout or connection reset after the request was written, a 5xx
// response, an unreadable/empty response body, or a 2xx response carrying an
// unrecognized payout status.
//
// Callers MUST NOT retry and MUST NOT refund on this error: the payout may
// already exist at the provider. The only safe action is to persist a
// non-terminal "outcome unknown" state and wait for an authoritative callback
// or operator verification.
type AmbiguousSubmissionError struct {
	Cause error
}

func (e *AmbiguousSubmissionError) Error() string {
	if e == nil || e.Cause == nil {
		return "payout submission outcome unknown"
	}
	return fmt.Sprintf("payout submission outcome unknown: %v", e.Cause)
}

func (e *AmbiguousSubmissionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
