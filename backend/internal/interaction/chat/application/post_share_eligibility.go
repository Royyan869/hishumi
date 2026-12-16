package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	postEntity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// PostShareVisibilityReader reads the ORIGINAL Post's visibility inside the
// caller's transaction. The interface is deliberately narrow: chat needs only
// this one fact and must not depend on the whole Post service.
type PostShareVisibilityReader interface {
	GetVisibilityForUpdate(ctx context.Context, tx db.Tx, postID uuid.UUID) (postEntity.Visibility, error)
}

// dbPostShareVisibilityReader is the production reader.
//
// The row is locked FOR UPDATE for the same reason the repost writer locks it:
// Post visibility mutations lock that row before committing. A share either
// observes the committed public original, or loses the race and is rejected —
// no unlocked read is treated as authoritative for a distribution decision.
type dbPostShareVisibilityReader struct{}

func (dbPostShareVisibilityReader) GetVisibilityForUpdate(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
) (postEntity.Visibility, error) {
	if tx == nil {
		return "", fmt.Errorf("post share visibility check requires an active transaction")
	}
	var raw string
	if err := tx.QueryRow(ctx, `
		SELECT visibility
		FROM posts
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, postID).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", chatRepo.ErrAttachmentPostNotFound
		}
		return "", fmt.Errorf("read post visibility for share: %w", err)
	}
	return postEntity.Visibility(raw), nil
}

// validatePublicOnlyPostShare enforces the canonical public-only rule for a
// Post that is about to be distributed through a chat share reference.
// It is called inside the message transaction, before the occurrence is
// persisted, so a rejected share leaves no message and no occurrence behind.
func (s *Service) validatePublicOnlyPostShare(ctx context.Context, tx db.Tx, postID uuid.UUID) error {
	if s.postShareVisibilityReader == nil {
		// Fail closed: an unconfigured authority must never silently allow a
		// distribution decision. Production wiring always injects the DB reader.
		return fmt.Errorf("post share eligibility reader not configured")
	}
	visibility, err := s.postShareVisibilityReader.GetVisibilityForUpdate(ctx, tx, postID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return chatRepo.ErrAttachmentPostNotFound
		}
		return err
	}
	if !postEntity.CanSharePostVisibility(visibility) {
		return chatRepo.ErrSharePostOriginalNotPublic
	}
	return nil
}
