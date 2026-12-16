package serverboot

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	forSaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	postApp "github.com/hishumi/backend/internal/social/post/application"
	"github.com/hishumi/backend/pkg/db"
)

// chatProjectionDB is the minimal transactional seam the adapter needs.
type chatProjectionDB interface {
	WithTx(ctx context.Context, fn func(db.Tx) error) error
}

// chatResourceProjectionAdapter is the ONLY chat-side projection path.
//
// Chat's real responsibility here is the MESSAGE → RESOURCE IDENTITY mapping:
// a chat message carries a resource occurrence (message → type + source id),
// and the caller wants the answer keyed by message id. Everything else —
// visibility, access, payload assembly — is delegated to the ONE canonical
// resolver, exactly as feed / content detail / search / comment do.
//
// There is deliberately no chat-specific loader, query or payload builder:
// those were four duplicate assemblers whose answers disagreed with the other
// surfaces (store-image avatars, dropped seller tier, dropped can_manage,
// hard failure on a missing row).
type chatResourceProjectionAdapter struct {
	db       chatProjectionDB
	resolver *postApp.PostResourceProjectionResolver
}

func newChatResourceProjectionAdapter(database chatProjectionDB) chatApp.ResourceProjectionResolver {
	return &chatResourceProjectionAdapter{
		db:       database,
		resolver: postApp.NewPostResourceProjectionResolver(),
	}
}

var _ chatApp.ResourceProjectionResolver = (*chatResourceProjectionAdapter)(nil)

func (a *chatResourceProjectionAdapter) ResolveResourceProjections(
	ctx context.Context,
	viewerID uuid.UUID,
	room *chatEntity.ChatRoom,
	occurrences map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence,
) (map[uuid.UUID]*chatApp.ResourceProjection, error) {
	if len(occurrences) == 0 {
		return map[uuid.UUID]*chatApp.ResourceProjection{}, nil
	}
	if a == nil || a.db == nil || a.resolver == nil {
		return nil, fmt.Errorf("chat: resource projection resolver not configured")
	}
	if room == nil {
		return nil, fmt.Errorf("chat: persisted room context required")
	}

	result := make(map[uuid.UUID]*chatApp.ResourceProjection, len(occurrences))
	identities := make([]postApp.ResourceIdentity, 0, len(occurrences))
	identityByMessageID := make(map[uuid.UUID]postApp.ResourceIdentity, len(occurrences))
	var audienceRejected = make(map[uuid.UUID]bool)
	for messageID, occurrence := range occurrences {
		if occurrence == nil {
			return nil, fmt.Errorf("chat: nil occurrence for message %s", messageID)
		}
		resourceType := occurrence.ResourceType()
		if !resourceType.IsValid() {
			return nil, fmt.Errorf("chat: malformed occurrence identity for message %s", messageID)
		}
		sourceID := occurrence.SourceID()
		if sourceID == uuid.Nil {
			return nil, fmt.Errorf("chat: malformed occurrence identity for message %s", messageID)
		}
		// Room audience is evaluated inside the same persisted-resource transaction below.
		if resourceType == chatEntity.ResourceOccurrenceResourceTypeForSale && room.RoomType != chatEntity.RoomTypeDirect {
			audienceRejected[messageID] = true
			proj, err := commerceshared.NewTombstoneResourceProjection(commerceshared.ProjectionResourceTypeForSale, sourceID)
			if err != nil {
				return nil, err
			}
			result[messageID] = &proj
			continue
		}
		identity := postApp.ResourceIdentity{
			Type: commerceshared.ProjectionResourceType(resourceType),
			ID:   sourceID,
		}
		identityByMessageID[messageID] = identity
		identities = append(identities, identity)
	}

	err := a.db.WithTx(ctx, func(tx db.Tx) error {
		meta := make(map[uuid.UUID]struct {
			visibility  string
			sellerID    uuid.UUID
			recipientID *uuid.UUID
		})
		ids := make([]uuid.UUID, 0)
		seen := make(map[uuid.UUID]bool)
		for _, occurrence := range occurrences {
			if occurrence != nil && occurrence.ResourceType() == chatEntity.ResourceOccurrenceResourceTypeForSale && !seen[occurrence.SourceID()] {
				seen[occurrence.SourceID()] = true
				ids = append(ids, occurrence.SourceID())
			}
		}
		if len(ids) > 0 {
			rows, err := tx.Query(ctx, `SELECT id, visibility, seller_id, recipient_buyer_id FROM for_sales WHERE id = ANY($1)`, ids)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id uuid.UUID
				var m struct {
					visibility  string
					sellerID    uuid.UUID
					recipientID *uuid.UUID
				}
				if err := rows.Scan(&id, &m.visibility, &m.sellerID, &m.recipientID); err != nil {
					return err
				}
				meta[id] = m
			}
			if err := rows.Err(); err != nil {
				return err
			}
		}
		for messageID, occurrence := range occurrences {
			if occurrence == nil || occurrence.ResourceType() != chatEntity.ResourceOccurrenceResourceTypeForSale || audienceRejected[messageID] {
				continue
			}
			m, ok := meta[occurrence.SourceID()]
			if !ok || !commerceResponse.EvaluateChatAudience(commerceResponse.ChatAudienceInput{
				ViewerID: viewerID, RoomType: room.RoomType.String(), ParticipantA: room.ParticipantA, ParticipantB: room.ParticipantB,
				SellerID: m.sellerID, RecipientBuyerID: m.recipientID, Visibility: forSaleEntity.ForSaleVisibility(m.visibility),
			}) {
				audienceRejected[messageID] = true
			}
		}
		filtered := identities[:0]
		for messageID, identity := range identityByMessageID {
			if audienceRejected[messageID] {
				proj, err := commerceshared.NewTombstoneResourceProjection(commerceshared.ProjectionResourceTypeForSale, identity.ID)
				if err != nil {
					return err
				}
				result[messageID] = &proj
				continue
			}
			filtered = append(filtered, identity)
		}
		identities = filtered
		resolved, err := a.resolver.ResolveIdentities(ctx, tx, viewerID, identities)
		if err != nil {
			return err
		}
		for messageID, identity := range identityByMessageID {
			if audienceRejected[messageID] {
				continue
			}
			projection, ok := resolved[identity]
			if !ok || projection == nil {
				return fmt.Errorf("chat: resolver omitted projection for message %s", messageID)
			}
			if err := projection.Validate(); err != nil {
				return fmt.Errorf("chat: invalid projection for message %s: %w", messageID, err)
			}
			result[messageID] = projection
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
