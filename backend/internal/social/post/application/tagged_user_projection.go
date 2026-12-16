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

// TaggedUserView is the public-safe Tag People projection assembled from the
// persisted relation + public identity lifecycle.
type TaggedUserView struct {
	User     publiccard.UserCard
	Position int
}

// TaggedUserResponse is the wire shape shared by Post Detail, Create Post,
// user post lists, feed previews, and the tagged-users endpoint.
type TaggedUserResponse struct {
	UserID        uuid.UUID `json:"user_id"`
	Username      string    `json:"username"`
	AvatarURL     *string   `json:"avatar_url"`
	Position      int       `json:"position"`
	Lifecycle     *string   `json:"lifecycle"`
	IsKYCVerified bool      `json:"is_kyc_verified"`
}

// LoadTaggedUserViews batch-loads ordered Tag People projections for the given
// Posts. perPostLimit <= 0 loads the full list; a positive value loads only
// that many preview rows per Post while preserving the full total count.
func LoadTaggedUserViews(
	ctx context.Context,
	tx db.Tx,
	repo repository.TaggedUserRepository,
	postIDs []uuid.UUID,
	perPostLimit int,
) (map[uuid.UUID][]TaggedUserView, map[uuid.UUID]int, error) {
	if repo == nil {
		return nil, nil, fmt.Errorf("tagged user repository not configured")
	}
	rows, err := repo.ListProjectionsByPostIDs(ctx, tx, postIDs, perPostLimit)
	if err != nil {
		return nil, nil, err
	}

	views := make(map[uuid.UUID][]TaggedUserView)
	counts := make(map[uuid.UUID]int)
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
		views[row.PostID] = append(views[row.PostID], TaggedUserView{
			User:     card,
			Position: row.Position,
		})
		counts[row.PostID] = row.TotalCount
		userIDs = append(userIDs, row.UserID)
	}
	verified, err := publickyc.LoadVerified(ctx, tx, userIDs)
	if err != nil {
		return nil, nil, err
	}
	for _, tagged := range views {
		for i := range tagged {
			tagged[i].User.IsKYCVerified = verified[tagged[i].User.ID]
		}
	}
	return views, counts, nil
}

// Response converts the internal view to the shared wire DTO.
func (v TaggedUserView) Response() TaggedUserResponse {
	return TaggedUserResponse{
		UserID:        v.User.ID,
		Username:      v.User.Username,
		AvatarURL:     v.User.AvatarURL,
		Position:      v.Position,
		Lifecycle:     v.User.Lifecycle,
		IsKYCVerified: v.User.IsKYCVerified,
	}
}

// Responses converts an ordered view slice to wire DTOs.
func TaggedUserResponses(views []TaggedUserView) []TaggedUserResponse {
	out := make([]TaggedUserResponse, 0, len(views))
	if len(views) == 0 {
		return out
	}
	for _, view := range views {
		out = append(out, view.Response())
	}
	return out
}

// TaggedUserCount returns the persisted full count for one Post.
func TaggedUserCount(postID uuid.UUID, counts map[uuid.UUID]int) int {
	if counts == nil {
		return 0
	}
	return counts[postID]
}
