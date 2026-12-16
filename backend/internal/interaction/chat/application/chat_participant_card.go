package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/publickyc"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/pkg/db"
)

// BuildChatParticipantCardsWithLifecycle is the ONE chat participant-card
// hydrator. Both the REST room/message responses and the realtime outbox
// summaries use it, so the `other_user`/sender identity (username, avatar,
// lifecycle) cannot drift between the two transports.
//
// SLOT-PERSISTENCE: there is no `users.deleted_at IS NULL` filter. Deleted or
// suspended participants still receive a card carrying the coarsened
// lifecycle ("removed"/"unavailable"); dropping the row would break chat
// continuity.
//
// Missing user rows still get a username-empty card (ID + nil lifecycle)
// so a consumer never invents an identity and no UUID-derived username is
// ever formed.
func BuildChatParticipantCardsWithLifecycle(
	ctx context.Context,
	tx db.Tx,
	ids []uuid.UUID,
) (map[uuid.UUID]publiccard.UserCard, error) {
	out := make(map[uuid.UUID]publiccard.UserCard, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	if tx == nil {
		return out, fmt.Errorf("chat participant hydration: nil transaction")
	}

	const query = `
		SELECT
			u.id,
			COALESCE(p.username, '') AS username,
			p.avatar_url,
			u.account_status,
			(u.deleted_at IS NOT NULL) AS is_deleted
		FROM users u
		LEFT JOIN user_profiles p ON p.user_id = u.id
		WHERE u.id = ANY($1)
	`

	rows, err := tx.Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("chat participant hydration: query failed: %w", err)
	}
	if rows == nil {
		return nil, fmt.Errorf("chat participant hydration: query returned no rows handle")
	}
	defer rows.Close()

	for rows.Next() {
		var (
			userID        uuid.UUID
			username      string
			avatarURL     *string
			accountStatus string
			isDeleted     bool
		)
		if err := rows.Scan(&userID, &username, &avatarURL, &accountStatus, &isDeleted); err != nil {
			return nil, fmt.Errorf("chat participant hydration: scan failed: %w", err)
		}
		out[userID] = ChatParticipantCardFromRow(userID, username, avatarURL, accountStatus, isDeleted)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("chat participant hydration: rows iteration failed: %w", err)
	}

	// Username-empty handling for input ids that didn't match a row
	// (hard-deleted, never-existed). Every non-nil input id gets a card, never
	// an absent map entry. Lifecycle stays nil ("no truth") rather than
	// asserting active. No UUID-derived username is ever formed.
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := out[id]; ok {
			continue
		}
		out[id] = publiccard.Anonymous(id)
	}

	// Canonical public KYC projection: one batch read for the whole page.
	verified, err := publickyc.LoadVerified(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for id, card := range out {
		card.IsKYCVerified = verified[id]
		out[id] = card
	}

	return out, nil
}

// ChatParticipantCardFromRow is the pure, DB-free per-row builder. It coarsens
// raw users.account_status + users.deleted_at into the canonical public
// lifecycle vocabulary and produces the wire-shape card.
func ChatParticipantCardFromRow(
	userID uuid.UUID,
	username string,
	avatarURL *string,
	accountStatus string,
	isDeleted bool,
) publiccard.UserCard {
	// Avatar normalisation: treat empty string the same as nil so the wire card
	// never carries an empty avatar_url.
	var avatar *string
	if avatarURL != nil && *avatarURL != "" {
		v := *avatarURL
		avatar = &v
	}
	lifecycle := string(viewercontext.CoarsenLifecycle(accountStatus, isDeleted))
	return publiccard.NewWithLifecycle(userID, username, avatar, lifecycle)
}
