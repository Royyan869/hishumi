package http

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/identity/auth"
)

func TestCompleteOrderErrorResponse(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "buyer authority wrapped",
			err:        fmt.Errorf("buyer check: %w", auth.ErrBuyerRequired),
			wantStatus: http.StatusForbidden,
			wantCode:   "FORBIDDEN",
		},
		{
			name:       "purchase requires global KYC",
			err:        fmt.Errorf("complete: %w", verificationEntity.ErrKYCRequired),
			wantStatus: http.StatusForbidden,
			wantCode:   "KYC_REQUIRED",
		},
		{
			name:       "active resolution case",
			err:        orderApp.ErrResolutionCaseActive,
			wantStatus: http.StatusConflict,
			wantCode:   "RESOLUTION_ACTIVE",
		},
		{
			name: "invalid transition",
			err: &orderEntity.InvalidTransitionError{
				CurrentStatus: orderEntity.StatusPaid,
				TargetStatus:  orderEntity.StatusCompleted,
			},
			wantStatus: http.StatusConflict,
			wantCode:   "INVALID_STATE",
		},
		{
			name: "invalid escrow status",
			err: &orderEntity.InvalidEscrowStatusError{
				CurrentStatus:  "refunded",
				RequiredStatus: "holding",
			},
			wantStatus: http.StatusConflict,
			wantCode:   "INVALID_ESCROW_STATE",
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
			mapping := completeOrderErrorResponse(tt.err)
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

// TestCompleteOrder_UsesTypedErrorMapping locks the wiring: CompleteOrder must
// call the typed classifier and must not resurrect the legacy text comparison
// that turned typed rejections into opaque HTTP 500s.
func TestCompleteOrder_UsesTypedErrorMapping(t *testing.T) {
	src, err := os.ReadFile("order_handler.go")
	if err != nil {
		t.Fatalf("read order_handler.go: %v", err)
	}
	source := string(src)

	for _, forbidden := range []string{
		`strings.Contains(err.Error(), "cannot complete order with active dispute")`,
		`strings.Contains(err.Error(), "invalid order status transition")`,
		`strings.Contains(err.Error(), "invalid escrow status")`,
	} {
		if strings.Contains(source, forbidden) {
			t.Fatalf("CompleteOrder must classify by typed error, not by text: %s", forbidden)
		}
	}
	if !strings.Contains(source, "mapping := completeOrderErrorResponse(err)") {
		t.Fatal("CompleteOrder must use completeOrderErrorResponse(err) for its error response")
	}
}
