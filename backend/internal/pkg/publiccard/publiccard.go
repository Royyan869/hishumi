// Package publiccard hosts the canonical PublicCard exposure types.
//
// PHASE 2A SCOPE — three card families:
//   - CommentAuthorCard
//   - ChatParticipantCard
//   - NotificationActorCard
//
// All three share a single minimal shape today (UserCard) and use the same
// public-safe hydration path. Per-family Build functions are exposed so call
// sites are doctrinally attributed even though the type shape is currently
// shared; a future divergence (e.g. ChatParticipantCard gaining a
// relationship overlay) can change the family type without touching call
// site call shapes.
//
// PUBLIC BOUNDARY GUARANTEES:
//   - email, phone, firebase_uid, account_status, legacy KYC flags, and
//     full_name are never read by this package.
//   - IsKYCVerified is the ONE canonical public KYC fact and is sourced only
//     from publickyc.LoadVerified (user_verifications.status == approved).
//   - Username falls back to "" when no user_profiles row is present or the
//     stored username is blank. No UUID-derived synthetic is ever formed;
//     the internal ID field remains the routing/authorization identity and
//     is never display identity.
//   - Lifecycle is reserved for a future coarsened public lifecycle string
//     and is always nil today.
package publiccard

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/publickyc"
	"github.com/hishumi/backend/internal/pkg/userdisplay"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/pkg/db"
)

// UserCard is the minimal canonical public-safe user identity shape that
// underlies CommentAuthorCard / ChatParticipantCard / NotificationActorCard
// in Phase 2A. JSON keys match the existing authorref.AuthorRef shape so
// this type is a drop-in replacement on surfaces that already emit a typed
// author block.
type UserCard struct {
	ID             uuid.UUID `json:"id"`
	Username       string    `json:"username"`
	AvatarURL      *string   `json:"avatar_url"`
	Lifecycle      *string   `json:"lifecycle"`
	FollowersCount int       `json:"followers_count,omitempty"`
	FollowingCount int       `json:"following_count,omitempty"`

	// IsKYCVerified is the canonical public KYC indicator:
	// user_verifications.status == approved. False for every other lifecycle
	// state and for users without a verification row. The lifecycle itself is
	// never exposed here.
	IsKYCVerified bool `json:"is_kyc_verified"`
}

// New builds a UserCard from already-hydrated identity values. This is the
// fast path for call sites whose own batch query has already loaded
// username/avatar (e.g. the comment SQL projection); they should NOT do a
// second DB hit through BuildMany.
//
// `avatarURL` may be nil; an empty/whitespace string is treated the same as nil.
// The persisted reference (storage key, fresh-or-expired read URL) is projected
// onto its canonical readable URL through the mediaresolve authority — so every
// card built through this constructor carries a browser-loadable avatar and a
// raw or expired reference can never leak onto the wire.
//
// USERNAME CONTRACT (public identity = user_profiles.username only):
//   - a non-blank username is carried verbatim, including genuine
//     "user_..."-prefixed names stored in user_profiles — the wire never
//     reinterprets stored data;
//   - a blank (empty/whitespace-only) username yields "" — never a
//     UUID-derived synthetic. The internal ID stays on the ID field for
//     routing/authorization/relations; it is never display identity.
//
// LIFECYCLE: This constructor leaves Lifecycle nil. Call sites that have
// hydrated the coarsened public user lifecycle from canonical truth
// (users.account_status, users.deleted_at) MUST use NewWithLifecycle
// instead — never set Lifecycle on the returned struct after the fact.
func New(id uuid.UUID, username string, avatarURL *string) UserCard {
	card := UserCard{ID: id}
	if strings.TrimSpace(username) == "" {
		card.Username = ""
	} else {
		card.Username = username
	}
	card.AvatarURL = mediaresolve.ResolveOptional(avatarURL)
	return card
}

// NewWithLifecycle is the additive lifecycle-carrying constructor. It is
// the canonical builder for call sites that have already projected the raw
// lifecycle truth (users.account_status + users.deleted_at) and coarsened
// it via viewercontext.CoarsenLifecycle. The lifecycle string MUST be one
// of the canonical coarsened values:
//
//   - "active"
//   - "unavailable"
//   - "removed"
//
// Empty string leaves the Lifecycle field nil (identical to New) — this is
// the safe default for surfaces that have not yet been wired through the
// hydration seam.
//
// PUBLIC BOUNDARY: This constructor never reads raw account_status enum
// values; it only accepts the already-coarsened public lifecycle string.
// Raw enum strings must NEVER reach this function.
func NewWithLifecycle(id uuid.UUID, username string, avatarURL *string, lifecycle string) UserCard {
	card := New(id, username, avatarURL)
	if lifecycle != "" {
		v := lifecycle
		card.Lifecycle = &v
	}
	return card
}

// BuildMany batch-hydrates UserCards for the given user IDs via
// userdisplay.FetchMany. The returned map has an entry for every non-nil ID
// in the input; missing user_profiles rows yield a username-empty card.
// Lifecycle stays nil for those entries ("no truth") rather than asserting
// active.
//
// PUBLIC BOUNDARY: userdisplay.FetchMany selects only username and avatar_url
// from user_profiles + users.deleted_at filter; no email / phone /
// firebase_uid / account_status column is ever read.
func BuildMany(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]UserCard, error) {
	out := make(map[uuid.UUID]UserCard, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	infos, err := userdisplay.FetchMany(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	verified, err := publickyc.LoadVerified(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		out[id] = cardFromInfo(id, infos[id], verified[id])
	}
	return out, nil
}

// BuildOne is the single-ID convenience wrapper.
func BuildOne(ctx context.Context, tx db.Tx, id uuid.UUID) (UserCard, error) {
	if id == uuid.Nil {
		return UserCard{}, nil
	}
	info, err := userdisplay.FetchOne(ctx, tx, id)
	if err != nil {
		return UserCard{}, err
	}
	verified, err := publickyc.LoadVerified(ctx, tx, []uuid.UUID{id})
	if err != nil {
		return UserCard{}, err
	}
	return cardFromInfo(id, info, verified[id]), nil
}

// Anonymous returns a username-empty public-safe card for the given id.
// Used when the caller cannot or does not want to hit the DB.
//
// The card carries NO public username ("") and a nil Lifecycle ("no
// truth"). The internal ID stays populated for routing/authorization;
// it is never display identity and no UUID-derived username is formed.
func Anonymous(id uuid.UUID) UserCard {
	return UserCard{
		ID:       id,
		Username: "",
	}
}

func cardFromInfo(id uuid.UUID, info userdisplay.Info, isKYCVerified bool) UserCard {
	var avatar *string
	if info.AvatarURL != "" {
		v := info.AvatarURL
		avatar = &v
	}
	card := New(id, info.Username, avatar)
	card.IsKYCVerified = isKYCVerified
	return card
}
