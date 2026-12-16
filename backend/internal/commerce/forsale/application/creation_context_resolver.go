package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	"github.com/hishumi/backend/pkg/db"
)

type ResolvedCreationContext struct {
	Visibility       entity.ForSaleVisibility
	RecipientBuyerID *uuid.UUID
}

type CreationContextResolver interface {
	Resolve(context.Context, db.Tx, uuid.UUID, *uuid.UUID, *entity.ForSaleVisibility) (ResolvedCreationContext, error)
}

type persistedChatCreationContextResolver struct{ rooms chatRepo.Repository }

func NewCreationContextResolver(rooms chatRepo.Repository) CreationContextResolver {
	return &persistedChatCreationContextResolver{rooms: rooms}
}

func (r *persistedChatCreationContextResolver) Resolve(ctx context.Context, tx db.Tx, sellerID uuid.UUID, roomID *uuid.UUID, requested *entity.ForSaleVisibility) (ResolvedCreationContext, error) {
	if sellerID == uuid.Nil {
		return ResolvedCreationContext{}, fmt.Errorf("invalid creation context")
	}
	visibility, err := requestedVisibility(requested)
	if err != nil {
		return ResolvedCreationContext{}, err
	}
	if roomID == nil {
		if visibility == entity.ForSaleVisibilityPrivate {
			return ResolvedCreationContext{}, fmt.Errorf("invalid creation context")
		}
		return ResolvedCreationContext{Visibility: entity.ForSaleVisibilityPublic}, nil
	}
	if r.rooms == nil {
		return ResolvedCreationContext{}, fmt.Errorf("invalid creation context")
	}
	room, err := r.rooms.GetRoomByID(ctx, tx, *roomID)
	if err != nil || room == nil || room.ID != *roomID || room.RoomType != chatEntity.RoomTypeDirect || room.ParticipantA == uuid.Nil || room.ParticipantB == uuid.Nil || room.ParticipantA == room.ParticipantB || !room.HasParticipant(sellerID) {
		return ResolvedCreationContext{}, fmt.Errorf("invalid creation context")
	}
	other := room.OtherParticipant(sellerID)
	if other == uuid.Nil {
		return ResolvedCreationContext{}, fmt.Errorf("invalid creation context")
	}
	if visibility == entity.ForSaleVisibilityPublic {
		return ResolvedCreationContext{Visibility: visibility}, nil
	}
	return ResolvedCreationContext{Visibility: entity.ForSaleVisibilityPrivate, RecipientBuyerID: &other}, nil
}

func requestedVisibility(value *entity.ForSaleVisibility) (entity.ForSaleVisibility, error) {
	if value == nil {
		return "", nil
	}
	if *value != entity.ForSaleVisibilityPrivate && *value != entity.ForSaleVisibilityPublic {
		return "", fmt.Errorf("invalid visibility")
	}
	return *value, nil
}
