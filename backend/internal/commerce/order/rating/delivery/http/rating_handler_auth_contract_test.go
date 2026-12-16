package http

import (
	"os"
	"strings"
	"testing"
)

// =============================================================================
// CONTRACT LOCK: GET /orders/:id/ratings authorization.
//   - CreateRating has no dispute gate: the rejected dispute-domain check
//     must never return, and every pre-existing error mapping stays intact.
//
// Source-inspection tests — same idiom as the rating-fact and payment-status
// contract locks. Behaviour being locked:
//   - GetByOrder reads the caller from the auth context (userID).
//   - GetByOrder resolves the admin bypass via the canonical roleChecker.
//   - Non-admin callers go through GetRatingByOrderForParticipant (the
//     participant-only enforcement in the rating domain service).
//   - ErrNotOrderParticipant → 403; ErrOrderNotFound → 404; unrated → 404.
//   - Every pre-existing error mapping stays intact; CreateRating carries
//     no dispute gate (the rejected dispute-domain check stays dead).
// =============================================================================

func readRatingHandlerSource(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile("rating_handler.go")
	if err != nil {
		t.Fatalf("read rating_handler.go: %v", err)
	}
	return string(src)
}

func methodBody(t *testing.T, source, signature string) string {
	t.Helper()
	start := strings.Index(source, signature)
	if start < 0 {
		t.Fatalf("signature %q not found", signature)
	}
	open := strings.Index(source[start:], "{")
	if open < 0 {
		t.Fatalf("body of %q not found", signature)
	}
	depth := 0
	for i := start + open; i < len(source); i++ {
		switch source[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return source[start : i+1]
			}
		}
	}
	t.Fatalf("unbalanced body for %q", signature)
	return ""
}

func TestGetByOrder_EnforcesParticipantAuthorization(t *testing.T) {
	body := methodBody(t, readRatingHandlerSource(t), "func (h *RatingHandler) GetByOrder(c *gin.Context)")

	for _, want := range []string{
		`c.Get("user_id")`,
		"h.roleChecker.IsAdmin",
		"h.ratingService.GetRatingByOrderForParticipant",
		"ratingEntity.ErrNotOrderParticipant",
		`response.Forbidden(c, "You are not a participant in this order")`,
		"ratingEntity.ErrOrderNotFound",
		`response.NotFound(c, "Order not found")`,
		`response.NotFound(c, "Rating not found")`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GetByOrder missing %q", want)
		}
	}

	// The unauthenticated caller is rejected before any data access.
	if !strings.Contains(body, `response.Unauthorized(c, "User not authenticated")`) {
		t.Error("GetByOrder must reject unauthenticated callers")
	}
}

func TestGetByOrder_WiresRoleCheckerThroughConstructor(t *testing.T) {
	src := readRatingHandlerSource(t)
	if !strings.Contains(src, "roleChecker auth.RoleChecker") {
		t.Error("RatingHandler must hold the canonical auth.RoleChecker")
	}
	if !strings.Contains(src, "roleChecker auth.RoleChecker,") {
		t.Error("NewRatingHandler must accept the role checker")
	}
}

func TestCreateRating_HasNoDisputeMapping(t *testing.T) {
	body := methodBody(t, readRatingHandlerSource(t), "func (h *RatingHandler) CreateRating(c *gin.Context)")

	// The rejected dispute gate must stay dead: no dispute error, no
	// ORDER_IN_DISPUTE code anywhere in the create-rating path.
	for _, dead := range []string{
		"ErrOrderHasActiveDispute",
		"ORDER_IN_DISPUTE",
		"active dispute",
	} {
		if strings.Contains(body, dead) {
			t.Fatalf("CreateRating must not resurrect the rejected dispute gate %q", dead)
		}
	}

	// Pre-existing mappings must stay intact.
	for _, want := range []string{
		`response.Error(c, 409, "INVALID_STATE", "Can only rate completed orders")`,
		`response.Forbidden(c, "Only the buyer can rate the seller")`,
		`response.Error(c, 409, "ALREADY_RATED", "Order has already been rated")`,
		`response.NotFound(c, "Order not found")`,
		`response.BadRequest(c, "Invalid request")`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("CreateRating lost pre-existing mapping %q", want)
		}
	}
}
