package worker

import (
	"regexp"
	"strings"
)

var (
	outboxNumericIDPattern = regexp.MustCompile(`[0-9]{10,19}`)
	outboxSecretPattern    = regexp.MustCompile(`(?i)(password|passwd|token|secret|authorization)\s*[:=]\s*\S+`)
	outboxJWTPattern       = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`)
)

// sanitizeOutboxError removes credential/identifier shapes and bounds length
// before persisting last_error for operator/DLQ visibility.
func sanitizeOutboxError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	msg = outboxSecretPattern.ReplaceAllString(msg, "$1=[redacted]")
	msg = outboxJWTPattern.ReplaceAllString(msg, "[redacted-token]")
	msg = outboxNumericIDPattern.ReplaceAllString(msg, "[redacted-number]")
	msg = strings.Join(strings.Fields(msg), " ")
	if len(msg) > 1000 {
		msg = msg[:1000]
	}
	return msg
}
