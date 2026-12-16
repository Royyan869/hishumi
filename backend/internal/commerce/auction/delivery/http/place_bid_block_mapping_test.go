package http

// BLOCK CONVERGENCE — PlaceBid denial mapping (unit contract).
//
// writePlaceBidError must map the shared bilateral-block denial to the stable
// 403 TRANSACTION_BLOCKED contract (same code/message as order creation and
// the central error mapper), never the generic 500, and the public body must
// not reveal who blocked whom.

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/platform/response"
)

func invokeBlockBidMapping(t *testing.T, err error) (int, response.Response) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	writePlaceBidError(c, err)
	var resp response.Response
	if jerr := json.Unmarshal(w.Body.Bytes(), &resp); jerr != nil {
		t.Fatalf("response is not JSON: %v (body=%s)", jerr, w.Body.String())
	}
	return w.Code, resp
}

func TestWritePlaceBidError_BlockedByRelationship(t *testing.T) {
	actorID := uuid.New()
	counterpartyID := uuid.New()
	err := &commerceShared.BlockedByRelationshipError{ActorID: actorID, CounterpartyID: counterpartyID}

	code, resp := invokeBlockBidMapping(t, err)
	if code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", code)
	}
	if resp.Error == nil {
		t.Fatal("error envelope must be present")
	}
	if resp.Error.Code != commerceShared.RelationshipBlockDenialCode {
		t.Fatalf("code = %q, want %q", resp.Error.Code, commerceShared.RelationshipBlockDenialCode)
	}
	if resp.Error.Message != commerceShared.RelationshipBlockDenialMessage {
		t.Fatalf("message = %q, want %q", resp.Error.Message, commerceShared.RelationshipBlockDenialMessage)
	}
	body := resp.Error.Message
	for _, id := range []string{actorID.String(), counterpartyID.String()} {
		if containsFold(body, id) {
			t.Fatalf("denial message leaks an identity: %q", id)
		}
	}
}

func TestWritePlaceBidError_BlockDenialSurvivesWrapping(t *testing.T) {
	inner := &commerceShared.BlockedByRelationshipError{ActorID: uuid.New(), CounterpartyID: uuid.New()}
	wrapped := errors.Join(errors.New("place bid failed"), inner)

	code, resp := invokeBlockBidMapping(t, wrapped)
	if code != http.StatusForbidden {
		t.Fatalf("wrapped denial status = %d, want 403", code)
	}
	if resp.Error == nil || resp.Error.Code != commerceShared.RelationshipBlockDenialCode {
		t.Fatalf("wrapped denial must keep code %q", commerceShared.RelationshipBlockDenialCode)
	}
}

func TestWritePlaceBidError_InfrastructureFailureIsNotBlockDenial(t *testing.T) {
	code, resp := invokeBlockBidMapping(t, errors.New("acquire relationship lock failed: conn reset"))
	if code != http.StatusInternalServerError {
		t.Fatalf("infrastructure failure status = %d, want 500", code)
	}
	if resp.Error != nil && resp.Error.Code == commerceShared.RelationshipBlockDenialCode {
		t.Fatal("infrastructure failure must not reuse the block denial code")
	}
}

func containsFold(haystack, needle string) bool {
	if len(needle) == 0 {
		return false
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
