package http

import (
	"context"

	"github.com/google/uuid"
	feedentity "github.com/hishumi/backend/internal/social/feed/entity"
	postApp "github.com/hishumi/backend/internal/social/post/application"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// batchFeedTaggedUsers loads the Tag People preview (max 3) + full count for
// the organic feed page in ONE batch query. Mention is never read here.
//
// Fail-open: a projection failure leaves preview empty and count 0 for the
// page rather than blocking the feed.
func (h *FeedHandler) batchFeedTaggedUsers(
	ctx context.Context,
	items []*feedentity.FeedItem,
) (map[uuid.UUID][]postApp.TaggedUserView, map[uuid.UUID]int) {
	views := map[uuid.UUID][]postApp.TaggedUserView{}
	counts := map[uuid.UUID]int{}
	if h.db == nil || len(items) == 0 {
		return views, counts
	}

	ids := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, item := range items {
		if item == nil || item.ID == uuid.Nil {
			continue
		}
		if _, duplicate := seen[item.ID]; duplicate {
			continue
		}
		seen[item.ID] = struct{}{}
		ids = append(ids, item.ID)
	}
	if len(ids) == 0 {
		return views, counts
	}

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var loadErr error
		views, counts, loadErr = postApp.LoadTaggedUserViews(
			ctx,
			tx,
			postrepo.NewTaggedUserRepository(),
			ids,
			3,
		)
		return loadErr
	})
	if err != nil {
		h.log.Warn("failed to load feed tagged users", zap.Error(err))
		return map[uuid.UUID][]postApp.TaggedUserView{}, map[uuid.UUID]int{}
	}
	return views, counts
}
