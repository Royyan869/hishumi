package application

import (
	"context"

	"github.com/google/uuid"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// roomEventParticipantCards hydrates the canonical public cards for both
// participants of a room inside the caller's transaction.
//
// DEGRADATION IS EXPLICIT: a hydration failure omits the nested `other_user`
// card (the consumer fail-closes to "no identity truth") but must never abort
// the message send/read transaction. The UUID identity fields remain, so the
// event is still routable; REST remains the recovery path.
func (s *Service) roomEventParticipantCards(
	ctx context.Context,
	tx db.Tx,
	room *chatEntity.ChatRoom,
) map[uuid.UUID]publiccard.UserCard {
	ids := make([]uuid.UUID, 0, 2)
	if room.ParticipantA != uuid.Nil {
		ids = append(ids, room.ParticipantA)
	}
	if room.ParticipantB != uuid.Nil {
		ids = append(ids, room.ParticipantB)
	}
	if len(ids) == 0 {
		return map[uuid.UUID]publiccard.UserCard{}
	}

	cards, err := BuildChatParticipantCardsWithLifecycle(ctx, tx, ids)
	if err != nil {
		if s.log != nil {
			s.log.Warn("chat: room event participant hydration failed; emitting UUID-only room summary",
				zap.String("room_id", room.ID.String()),
				zap.Error(err),
			)
		}
		return map[uuid.UUID]publiccard.UserCard{}
	}
	return cards
}

// roomEventOtherUserCard returns the counterparty card for one viewer, or nil
// when the room has no counterparty (support rooms) or hydration degraded.
func roomEventOtherUserCard(
	cards map[uuid.UUID]publiccard.UserCard,
	room *chatEntity.ChatRoom,
	viewerID uuid.UUID,
) *publiccard.UserCard {
	otherID := room.OtherParticipant(viewerID)
	if otherID == uuid.Nil {
		return nil
	}
	card, ok := cards[otherID]
	if !ok {
		return nil
	}
	return &card
}
