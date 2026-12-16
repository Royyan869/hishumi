package http

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/internal/identity/auth"
)

func TestMarkShippedErrorResponse(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "seller authority wrapped",
			err:        fmt.Errorf("seller check: %w", auth.ErrSellerRequired),
			wantStatus: http.StatusForbidden,
			wantCode:   "FORBIDDEN",
		},
		{
			name:       "invalid shipping proof",
			err:        &orderEntity.InvalidShippingProofError{Reason: "tracking_number is required"},
			wantStatus: http.StatusBadRequest,
			wantCode:   "INVALID_PROOF",
		},
		{
			name: "invalid transition",
			err: &orderEntity.InvalidTransitionError{
				CurrentStatus: orderEntity.StatusShipped,
				TargetStatus:  orderEntity.StatusShipped,
			},
			wantStatus: http.StatusConflict,
			wantCode:   "INVALID_STATE",
		},
		{
			name:       "shipment deadline exceeded",
			err:        &orderEntity.ErrShipmentDeadlineExceeded{},
			wantStatus: http.StatusConflict,
			wantCode:   "SHIPMENT_DEADLINE_EXCEEDED",
		},
		{
			name:       "shipping proof immutable",
			err:        &orderEntity.ErrImmutableShippingProof{Field: "tracking_number", Reason: "already shipped"},
			wantStatus: http.StatusConflict,
			wantCode:   "SHIPPING_PROOF_IMMUTABLE",
		},
		{
			name:       "unknown internal error",
			err:        errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mapping := markShippedErrorResponse(tt.err)
			if mapping.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", mapping.StatusCode, tt.wantStatus)
			}
			if mapping.Code != tt.wantCode {
				t.Fatalf("code = %q, want %q", mapping.Code, tt.wantCode)
			}
			if mapping.Message == "" {
				t.Fatal("message must not be empty")
			}
		})
	}
}

// TestMarkShipped_UsesTypedErrorMapping locks the wiring: the handler must call
// the typed classifier and must not resurrect the legacy text comparison.
func TestMarkShipped_UsesTypedErrorMapping(t *testing.T) {
	src, err := os.ReadFile("order_handler.go")
	if err != nil {
		t.Fatalf("read order_handler.go: %v", err)
	}
	source := string(src)

	if strings.Contains(source, `err.Error() == "cannot mark shipped: current status does not allow this transition"`) {
		t.Fatal("MarkShipped must classify InvalidTransitionError by type, not by a string literal")
	}
	if strings.Contains(source, `strings.Contains(err.Error(), "invalid shipping proof")`) {
		t.Fatal("MarkShipped must classify InvalidShippingProofError by type, not by string matching")
	}
	if !strings.Contains(source, "mapping := markShippedErrorResponse(err)") {
		t.Fatal("MarkShipped must use markShippedErrorResponse(err) for its error response")
	}
}
