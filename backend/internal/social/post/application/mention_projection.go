package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/publickyc"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
)

// MentionOccurrenceView is the public-safe projection of one persisted Post
// mention occurrence. StartOffset/EndOffset are Unicode code point offsets and
// the interval is half-open [start_offset, end_offset).
type MentionOccurrenceView struct {
	User        publiccard.UserCard
	StartOffset int
	EndOffset   int
}

// MentionOccurrenceResponse is the wire shape shared by Post Detail, Post
// Feed, and user post lists. It carries occurrence identity + offsets + the
// public user projection required for rendering and navigation.
type MentionOccurrenceResponse struct {
	UserID        uuid.UUID `json:"user_id"`
	Username      string    `json:"username"`
	AvatarURL     *string   `json:"avatar_url"`
	Lifecycle     *string   `json:"lifecycle"`
	IsKYCVerified bool      `json:"is_kyc_verified"`
	StartOffset   int       `json:"start_offset"`
	EndOffset     int       `json:"end_offset"`
}

// LoadMentionOccurrenceViews batch-loads ordered Post mention projections for
// the given Posts. Every occurrence is preserved; repeated occurrences of the
// same user remain separate entries. Unavailable/suspended users remain in the
// list with their coarsened lifecycle so the presentation layer can render them
// muted and non-clickable.
func LoadMentionOccurrenceViews(
	ctx context.Context,
	tx db.Tx,
	repo repository.MentionRepository,
	postIDs []uuid.UUID,
) (map[uuid.UUID][]MentionOccurrenceView, error) {
	if repo == nil {
		return nil, fmt.Errorf("mention repository not configured")
	}
	rows, err := repo.ListProjectionsByPostIDs(ctx, tx, postIDs)
	if err != nil {
		return nil, err
	}

	views := make(map[uuid.UUID][]MentionOccurrenceView)
	userIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		lifecycle := string(viewercontext.CoarsenLifecycle(row.AccountStatus, row.UserDeleted))
		avatar := row.AvatarURL
		if lifecycle != string(viewercontext.PublicLifecycleStateActive) {
			avatar = nil
		}
		card := publiccard.NewWithLifecycle(row.UserID, row.Username, avatar, lifecycle)
		views[row.PostID] = append(views[row.PostID], MentionOccurrenceView{
			User:        card,
			StartOffset: row.StartOffset,
			EndOffset:   row.EndOffset,
		})
		userIDs = append(userIDs, row.UserID)
	}
	if err := applyMentionKYC(ctx, tx, views, userIDs); err != nil {
		return nil, err
	}
	return views, nil
}

// LoadCommentMentionOccurrenceViews batch-loads ordered Comment mention
// projections for the given Comments. Every occurrence is preserved; repeated
// occurrences of the same user remain separate entries. Unavailable/suspended
// users remain in the list with their coarsened lifecycle so the presentation
// layer can render them muted and non-clickable.
func LoadCommentMentionOccurrenceViews(
	ctx context.Context,
	tx db.Tx,
	repo repository.MentionRepository,
	commentIDs []uuid.UUID,
) (map[uuid.UUID][]MentionOccurrenceView, error) {
	if repo == nil {
		return nil, fmt.Errorf("mention repository not configured")
	}
	rows, err := repo.ListProjectionsByCommentIDs(ctx, tx, commentIDs)
	if err != nil {
		return nil, err
	}

	views := make(map[uuid.UUID][]MentionOccurrenceView)
	userIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		// Same public projection policy as Post Mention: coarsen raw
		// lifecycle truth, suppress avatar for non-active users, and keep the
		// occurrence in the relation regardless of lifecycle state.
		lifecycle := string(viewercontext.CoarsenLifecycle(row.AccountStatus, row.UserDeleted))
		avatar := row.AvatarURL
		if lifecycle != string(viewercontext.PublicLifecycleStateActive) {
			avatar = nil
		}
		card := publiccard.NewWithLifecycle(row.UserID, row.Username, avatar, lifecycle)
		views[row.CommentID] = append(views[row.CommentID], MentionOccurrenceView{
			User:        card,
			StartOffset: row.StartOffset,
			EndOffset:   row.EndOffset,
		})
		userIDs = append(userIDs, row.UserID)
	}
	if err := applyMentionKYC(ctx, tx, views, userIDs); err != nil {
		return nil, err
	}
	return views, nil
}

func applyMentionKYC(
	ctx context.Context,
	tx db.Tx,
	views map[uuid.UUID][]MentionOccurrenceView,
	userIDs []uuid.UUID,
) error {
	verified, err := publickyc.LoadVerified(ctx, tx, userIDs)
	if err != nil {
		return err
	}
	for _, occurrences := range views {
		for i := range occurrences {
			occurrences[i].User.IsKYCVerified = verified[occurrences[i].User.ID]
		}
	}
	return nil
}

// Response converts the internal view to the shared wire DTO.
func (v MentionOccurrenceView) Response() MentionOccurrenceResponse {
	return MentionOccurrenceResponse{
		UserID:        v.User.ID,
		Username:      v.User.Username,
		AvatarURL:     v.User.AvatarURL,
		Lifecycle:     v.User.Lifecycle,
		IsKYCVerified: v.User.IsKYCVerified,
		StartOffset:   v.StartOffset,
		EndOffset:     v.EndOffset,
	}
}

// MentionOccurrenceResponses converts an ordered view slice to wire DTOs.
// It always returns a non-nil slice so the wire shape is a stable array.
func MentionOccurrenceResponses(views []MentionOccurrenceView) []MentionOccurrenceResponse {
	out := make([]MentionOccurrenceResponse, 0, len(views))
	for _, view := range views {
		out = append(out, view.Response())
	}
	return out
}
