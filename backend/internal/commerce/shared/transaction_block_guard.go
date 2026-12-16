package shared

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
)

// Relationship block denial contract shared by every new-transaction
// initiation boundary (order creation, bid placement, negotiation start).
// The code and message are deliberately generic: they never reveal which
// party blocked the other or in which direction the block exists.
const (
	// RelationshipBlockDenialCode is the stable client-facing code for a
	// bilateral-block denial on a new transaction initiation.
	RelationshipBlockDenialCode = "TRANSACTION_BLOCKED"
	// RelationshipBlockDenialMessage is the stable client-facing message.
	// It carries no actor identity and no direction information.
	RelationshipBlockDenialMessage = "This transaction is not allowed between these users."
)

// BlockedByRelationshipError denies a NEW transaction initiation because a
// bilateral block relationship is active between the two parties.
//
// The Error string is intentionally free of identities and direction: it is
// safe if ever surfaced, and handlers map it to the stable denial contract
// above. Actor fields exist only for server-side logs.
type BlockedByRelationshipError struct {
	ActorID        uuid.UUID
	CounterpartyID uuid.UUID
}

func (e *BlockedByRelationshipError) Error() string {
	return "transaction blocked by user relationship"
}

// TxBlockAuthority is the transaction-scoped canonical block authority
// consumed by commerce mutation boundaries.
//
// It mirrors the Social Graph repository surface (pair advisory lock +
// bilateral block reads) so the canonical social implementation satisfies it
// structurally — no adapter, no second provider, no alternate authority.
// The transaction passed through must be the SAME transaction as the
// mutation: the pair lock is pg_advisory_xact_lock (tx-scoped) and only
// serializes correctly when lock, check, and mutation share one tx.
type TxBlockAuthority interface {
	// AcquireFollowLock acquires the canonical sorted-pair advisory
	// transaction lock for (userA, userB). Order-independent: (A,B) and
	// (B,A) contend on the same lock.
	AcquireFollowLock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) error
	// ExistsBlock reports whether a block exists in either direction.
	ExistsBlock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error)
	// GetBlockEpisode returns the start of the currently-active bilateral
	// block episode for the canonical pair. active=false when no episode
	// row exists. startedAt=nil marks a legacy/unverified episode whose
	// true start cannot be proven — it must never authorize a timestamp
	// comparison.
	GetBlockEpisode(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (startedAt *time.Time, active bool, err error)
}

// RequireNoRelationshipBlock enforces the new-transaction invariant for one
// pair inside the caller's mutation transaction: pair lock, then bilateral
// block check, both on tx.
//
// Fail-closed: a nil authority, a lock failure, or a read failure denies the
// mutation with an internal error (never a silent pass). An active block
// denies with *BlockedByRelationshipError (maps to the stable 403 denial).
// Only a verified no-block returns nil.
func RequireNoRelationshipBlock(
	ctx context.Context,
	tx db.Tx,
	authority TxBlockAuthority,
	userA, userB uuid.UUID,
) error {
	if authority == nil {
		return fmt.Errorf("relationship block authority not wired: refusing transaction")
	}
	if err := authority.AcquireFollowLock(ctx, tx, userA, userB); err != nil {
		return fmt.Errorf("acquire relationship lock failed: %w", err)
	}
	blocked, err := authority.ExistsBlock(ctx, tx, userA, userB)
	if err != nil {
		return fmt.Errorf("check relationship block failed: %w", err)
	}
	if blocked {
		return &BlockedByRelationshipError{ActorID: userA, CounterpartyID: userB}
	}
	return nil
}

// ActiveBlockEpisode reports the start of the currently-active bilateral
// block episode, holding the canonical pair lock on tx first so a concurrent
// Block/Unblock commit cannot invalidate the answer before the caller
// mutates. Returns (nil, false, nil) when no episode is active. A non-nil
// startedAt with active=true is a trustworthy post-lock database timestamp;
// a nil startedAt with active=true marks a legacy/unverified episode whose
// true start cannot be proven. Fail-closed on nil authority, lock failure,
// or read failure.
func ActiveBlockEpisode(
	ctx context.Context,
	tx db.Tx,
	authority TxBlockAuthority,
	userA, userB uuid.UUID,
) (*time.Time, bool, error) {
	if authority == nil {
		return nil, false, fmt.Errorf("relationship block authority not wired: refusing transaction")
	}
	if err := authority.AcquireFollowLock(ctx, tx, userA, userB); err != nil {
		return nil, false, fmt.Errorf("acquire relationship lock failed: %w", err)
	}
	startedAt, active, err := authority.GetBlockEpisode(ctx, tx, userA, userB)
	if err != nil {
		return nil, false, fmt.Errorf("read active block episode failed: %w", err)
	}
	return startedAt, active, nil
}
