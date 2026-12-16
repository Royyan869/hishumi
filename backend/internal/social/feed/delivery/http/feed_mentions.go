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

// batchFeedMentions loads the canonical Post Mention occurrences for the
// organic feed page in ONE batch query. Source: mention_occurrences only.
//
// Every occurrence is preserved (including repeated mentions of the same user)
// and unavailable/suspended users remain in the projection with their lifecycle
// for presentation policy.
//
// Fail-open: a projection failure leaves the page with no mention occurrences
// rather than blocking the feed.
func (h *FeedHandler) batchFeedMentions(
	ctx context.Context,
	items []*feedentity.FeedItem,
) map[uuid.UUID][]postApp.MentionOccurrenceView {
	empty := map[uuid.UUID][]postApp.MentionOccurrenceView{}
	if h.db == nil || len(items) == 0 {
		return empty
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
		return empty
	}

	var views map[uuid.UUID][]postApp.MentionOccurrenceView
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var loadErr error
		views, loadErr = postApp.LoadMentionOccurrenceViews(
			ctx,
			tx,
			postrepo.NewMentionRepository(),
			ids,
		)
		return loadErr
	})
	if err != nil {
		h.log.Warn("failed to load feed mentions", zap.Error(err))
		return empty
	}
	if views == nil {
		return empty
	}
	return views
}
