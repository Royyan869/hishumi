package entity

import "errors"

var (
	// ErrResourceNotOwned is returned when the caller does not own the target
	// commerce resource for a commerce-reference comment.
	ErrResourceNotOwned = errors.New("resource not owned")

	// ErrIdempotencyConflict is returned when an idempotency key is replayed
	// with a different actor or payload fingerprint.
	ErrIdempotencyConflict = errors.New("idempotency conflict")

	// ErrPostNotFound is the canonical not-found signal for the public
	// content read surfaces (`GET /api/v1/posts/:id`). A missing row and an
	// existing-but-undisplayable row (private / followers-only / deleted /
	// hidden / inactive author / malformed repost) collapse into this ONE
	// non-leaking outcome. The delivery layer classifies it via errors.Is and
	// maps it to a generic 404; genuine repository/infrastructure failures are
	// returned as ordinary (non-sentinel) errors and remain 5xx.
	ErrPostNotFound = errors.New("content not found")

	// ErrCommentNotFound is the canonical not-found signal for comment
	// mutations (DELETE /api/v1/comments/:id). Classified with errors.Is in
	// the delivery layer and mapped to a generic 404; repository/transaction
	// failures stay ordinary errors and remain 5xx. Never string-matched.
	ErrCommentNotFound = errors.New("comment not found")

	// ErrInvalidTaggedUser is returned when a Tag People selection contains an
	// unknown/invalid user. Tag People is independent from Mention.
	ErrInvalidTaggedUser = errors.New("invalid tagged user")

	// ErrTooManyTaggedUsers is returned when a Post exceeds the Tag People cap.
	ErrTooManyTaggedUsers = errors.New("too many tagged users")

	// ErrInvalidMentionOccurrence is returned when a Mention occurrence payload
	// violates the canonical entity/database range contract.
	ErrInvalidMentionOccurrence = errors.New("invalid mention occurrence")
)
