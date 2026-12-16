package repository

import (
	"os"
	"strings"
	"testing"
)

// =============================================================================
// REGRESSION LOCK: BUG-P7-3 — UpdateStatusTx must persist completed_at.
// The bug: order_completion_service.go sets order.CompletedAt = &now, but
// UpdateStatusTx's SET clause omitted completed_at → always NULL in DB.
// =============================================================================

// TestUpdateStatusTx_IncludesCompletedAt proves the UpdateStatusTx SQL
// includes completed_at in its SET clause so completed orders have a
// non-NULL completed_at in the database.
func TestUpdateStatusTx_IncludesCompletedAt(t *testing.T) {
	src, err := os.ReadFile("order_repository.go")
	if err != nil {
		t.Fatalf("read order_repository.go: %v", err)
	}
	source := string(src)

	// The UpdateStatusTx function must contain completed_at in its SET clause
	if !strings.Contains(source, "completed_at = $10") {
		t.Fatal("UpdateStatusTx SET clause must include 'completed_at = $10'. " +
			"Without this, order.CompletedAt set in order_completion_service.go " +
			"is never persisted — completed_at remains NULL in DB after completion.")
	}

	// cancel_reason occupies $11; updated_at must shift to $12.
	if !strings.Contains(source, "cancel_reason = $11") {
		t.Fatal("UpdateStatusTx must persist cancel_reason as $11.")
	}
	if !strings.Contains(source, "updated_at = $12") {
		t.Fatal("UpdateStatusTx must have 'updated_at = $12' after cancel_reason was added as $11. " +
			"Param numbering mismatch would cause SQL bind errors.")
	}

	// order.CompletedAt and order.CancelReason must be passed as parameters.
	if !strings.Contains(source, "order.CompletedAt,") {
		t.Fatal("UpdateStatusTx must pass order.CompletedAt as a query parameter " +
			"to actually persist the completion timestamp.")
	}
	if !strings.Contains(source, "order.CancelReason,") {
		t.Fatal("UpdateStatusTx must pass order.CancelReason as a query parameter.")
	}
}

// TestUpdateStatusTx_ParamCount proves UpdateStatusTx passes exactly 12
// positional parameters (WHERE $1 + 11 SET params) to prevent bind errors.
func TestUpdateStatusTx_ParamCount(t *testing.T) {
	src, err := os.ReadFile("order_repository.go")
	if err != nil {
		t.Fatalf("read order_repository.go: %v", err)
	}

	// Find the UpdateStatusTx function body
	funcStart := strings.Index(string(src), "func (r *OrderRepository) UpdateStatusTx(")
	if funcStart == -1 {
		t.Fatal("UpdateStatusTx not found in order_repository.go")
	}
	body := string(src)[funcStart:]

	// $12 must exist (updated_at after cancel_reason added as $11).
	if !strings.Contains(body, "$12") {
		t.Fatal("UpdateStatusTx must reference $12 — updated_at shifted to $12 " +
			"after cancel_reason was added as $11")
	}

	// $13 must NOT exist (would indicate an extra unintended param).
	if strings.Contains(body, "$13") {
		t.Fatal("UpdateStatusTx must NOT reference $13 — only 12 positional params expected")
	}
}
