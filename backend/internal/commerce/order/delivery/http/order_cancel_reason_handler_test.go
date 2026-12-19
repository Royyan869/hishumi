package http

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCancelOrderHandler_BindsAndForwardsReason locks the HTTP-layer
// contract of POST /orders/:id/cancel (owner canonical 3C-2):
//   - binds the OPTIONAL `reason` body field;
//   - trims it and rejects inputs longer than
//     entity.MaxCancelReasonLength code points with CANCEL_REASON_TOO_LONG;
//   - forwards the normalized reason into BOTH the normal Cancel path and
//     the overdue self-cancel path (both are buyer-dialog cancellations);
//   - never invents a fallback reason.
func TestCancelOrderHandler_BindsAndForwardsReason(t *testing.T) {
	raw, err := os.ReadFile("order_handler.go")
	require.NoError(t, err)
	source := string(raw)

	start := strings.Index(source, "func (h *OrderHandler) CancelOrder(")
	require.Greater(t, start, 0, "CancelOrder handler must exist")
	end := strings.Index(source[start:], "\nfunc (h *OrderHandler) ")
	if end < 0 {
		end = len(source) - start
	}
	require.Greater(t, end, 0, "CancelOrder body must be delimited")
	body := source[start : start+end]

	require.Contains(t, body, "`json:\"reason\"`",
		"handler must bind the optional reason field from the request body")
	require.Contains(t, body, "strings.TrimSpace(cancelReq.Reason)",
		"handler must trim the reason before storing")
	require.Contains(t, body, "utf8.RuneCountInString(cancelReason) > orderEntity.MaxCancelReasonLength",
		"handler must reject oversized reasons by Unicode code point count")
	require.Contains(t, body, "CANCEL_REASON_TOO_LONG",
		"oversized reasons must surface a machine-readable error code")
	require.Contains(t, body, "h.orderService.CancelOverdue(ctx, tx, orderID, idempotencyKey, userID, cancelReason)",
		"the overdue self-cancel dialog path must forward the reason")
	require.Contains(t, body, "h.orderService.Cancel(ctx, tx, orderID, idempotencyKey, userID, cancelReason)",
		"the normal cancel path must forward the reason")
	require.NotContains(t, body, "User cancelled",
		"the handler must never fabricate a fallback reason")
}
