package application

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
)

// TestPostCreateFingerprint_MentionOccurrencesAreIdentity proves that the
// idempotency fingerprint covers every occurrence, including user_id,
// offsets, order, and repeated occurrences of the same user.
func TestPostCreateFingerprint_MentionOccurrencesAreIdentity(t *testing.T) {
	callerID := uuid.New()
	userA := uuid.New()
	userB := uuid.New()
	base := []MentionOccurrenceInput{
		{UserID: userA, StartOffset: 0, EndOffset: 5},
		{UserID: userB, StartOffset: 6, EndOffset: 11},
	}
	reordered := []MentionOccurrenceInput{
		{UserID: userB, StartOffset: 6, EndOffset: 11},
		{UserID: userA, StartOffset: 0, EndOffset: 5},
	}
	shifted := []MentionOccurrenceInput{
		{UserID: userA, StartOffset: 1, EndOffset: 6},
		{UserID: userB, StartOffset: 6, EndOffset: 11},
	}
	repeatedSameUser := []MentionOccurrenceInput{
		{UserID: userA, StartOffset: 0, EndOffset: 5},
		{UserID: userA, StartOffset: 6, EndOffset: 11},
	}

	fingerprint := func(mentions []MentionOccurrenceInput) string {
		return postCreateFingerprint(
			callerID,
			"@a @b",
			entity.VisibilityPublic,
			nil,
			nil, nil,
			nil,
			mentions,
			nil,
			nil,
			nil,
		)
	}

	baseFingerprint := fingerprint(base)
	if baseFingerprint != fingerprint(base) {
		t.Fatal("identical occurrence payload must produce the same fingerprint")
	}
	if baseFingerprint == fingerprint(reordered) {
		t.Fatal("occurrence order must be part of the idempotency fingerprint")
	}
	if baseFingerprint == fingerprint(shifted) {
		t.Fatal("occurrence offsets must be part of the idempotency fingerprint")
	}
	if baseFingerprint == fingerprint(repeatedSameUser) {
		t.Fatal("repeated occurrences of the same user must be part of the idempotency fingerprint")
	}
	if fingerprint(repeatedSameUser) == fingerprint(repeatedSameUser[:1]) {
		t.Fatal("a repeated occurrence must not collapse into a single-occurrence payload")
	}
}
