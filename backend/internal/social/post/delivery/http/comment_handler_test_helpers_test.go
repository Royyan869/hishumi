package http

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	contentApp "github.com/hishumi/backend/internal/social/post/application"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
)

func (h *CommentHandler) buildCanonicalCommentResponse(
	ctx context.Context,
	tx db.Tx,
	comment *entity.Comment,
) (*contentApp.CommentResponse, error) {
	if comment == nil {
		return nil, errors.New("comment is nil")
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
		WHERE u.id = $1
	`

	var (
		userID        uuid.UUID
		username      string
		avatarURL     *string
		accountStatus string
		isDeleted     bool
	)
	if err := tx.QueryRow(ctx, query, comment.AuthorID).Scan(&userID, &username, &avatarURL, &accountStatus, &isDeleted); err != nil {
		return nil, err
	}

	lifecycle := string(viewercontext.CoarsenLifecycle(accountStatus, isDeleted))
	if lifecycle != string(viewercontext.PublicLifecycleStateActive) {
		username = ""
		avatarURL = nil
	}
	authorCard := publiccard.UserCard{
		ID:       userID,
		Username: username,
	}
	if avatarURL != nil && *avatarURL != "" {
		authorCard.AvatarURL = avatarURL
	}
	if lifecycle != "" {
		authorCard.Lifecycle = &lifecycle
	}

	resp := &contentApp.CommentResponse{
		ID:              comment.ID,
		TargetID:        comment.TargetID,
		AuthorID:        comment.AuthorID,
		AuthorUsername:  username,
		AuthorAvatarURL: authorCard.AvatarURL,
		Author:          &authorCard,
		Body:            comment.Body,
		Type:            string(comment.Type),
		ParentID:        comment.ParentID,
		CreatedAt:       comment.CreatedAt,
		DeletedAt:       comment.DeletedAt,
	}
	if comment.Reference != nil {
		resp.Reference = &contentApp.CommentReference{
			TargetType: comment.Reference.TargetType,
			TargetID:   comment.Reference.TargetID,
		}
	}

	return resp, nil
}
