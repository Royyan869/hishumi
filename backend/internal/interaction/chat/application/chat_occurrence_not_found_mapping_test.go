package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	postEntity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// F8 — a resource_occurrence that points at a non-existent source row is a
// client-reference error, not an infrastructure failure. The service must
// surface it through the canonical domain sentinels so the delivery layer can
// answer 4xx.

type noRowsProfileBuilder struct{}

func (noRowsProfileBuilder) BuildProfileFallback(context.Context, db.Tx, uuid.UUID) (json.RawMessage, error) {
	return nil, fmt.Errorf("build profile fallback: %w", pgx.ErrNoRows)
}

type noRowsPostBuilder struct{}

func (noRowsPostBuilder) BuildPostFallback(context.Context, db.Tx, uuid.UUID) (json.RawMessage, error) {
	return nil, fmt.Errorf("build post fallback: %w", pgx.ErrNoRows)
}

type noRowsFPSBuilder struct{}

func (noRowsFPSBuilder) BuildFPSFallback(context.Context, db.Tx, uuid.UUID) (json.RawMessage, error) {
	return nil, fmt.Errorf("build fps fallback: %w", pgx.ErrNoRows)
}

type noRowsAuctionBuilder struct{}

func (noRowsAuctionBuilder) BuildAuctionFallback(context.Context, db.Tx, uuid.UUID) (json.RawMessage, error) {
	return nil, fmt.Errorf("build auction fallback: %w", pgx.ErrNoRows)
}

type noRowsOrderBuilder struct{}

func (noRowsOrderBuilder) BuildOrderFallback(context.Context, db.Tx, uuid.UUID) (json.RawMessage, error) {
	return nil, fmt.Errorf("build order fallback: %w", pgx.ErrNoRows)
}

// The share-to-chat gate now reads the original Post's visibility before the
// fallback builder. This double keeps this test's intent (missing source maps
// to the canonical not-found sentinel) intact for the post case.
type noRowsPostShareVisibilityReader struct{}

func (noRowsPostShareVisibilityReader) GetVisibilityForUpdate(context.Context, db.Tx, uuid.UUID) (postEntity.Visibility, error) {
	return "", fmt.Errorf("read post visibility: %w", pgx.ErrNoRows)
}

func TestPersistResourceOccurrence_MissingSourceMapsToCanonicalNotFound(t *testing.T) {
	service := &Service{
		commerceRefValidator:      noopCommerceValidator{},
		chatReferenceValidator:    noopCommerceValidator{},
		postShareVisibilityReader: noRowsPostShareVisibilityReader{},
		occurrenceFallbacks: NewOccurrenceFallbackBuilders(
			noRowsProfileBuilder{},
			noRowsPostBuilder{},
			noRowsFPSBuilder{},
			noRowsAuctionBuilder{},
			noRowsOrderBuilder{},
		),
	}

	tests := []struct {
		name         string
		resourceType chatEntity.ResourceOccurrenceResourceType
		want         error
	}{
		{
			name:         "profile",
			resourceType: chatEntity.ResourceOccurrenceResourceTypeProfile,
			want:         chatRepo.ErrAttachmentProfileNotFound,
		},
		{
			name:         "post",
			resourceType: chatEntity.ResourceOccurrenceResourceTypePost,
			want:         chatRepo.ErrAttachmentPostNotFound,
		},
		{
			name:         "for sale",
			resourceType: chatEntity.ResourceOccurrenceResourceTypeForSale,
			want:         chatRepo.ErrAttachmentForSaleNotFound,
		},
		{
			name:         "auction",
			resourceType: chatEntity.ResourceOccurrenceResourceTypeAuction,
			want:         chatRepo.ErrAttachmentAuctionNotFound,
		},
		{
			name:         "order",
			resourceType: chatEntity.ResourceOccurrenceResourceTypeOrder,
			want:         chatRepo.ErrAttachmentOrderNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			identity := &chatEntity.ResourceOccurrenceIdentity{
				Operation:    chatEntity.ResourceOccurrenceOperationShareToChat,
				ResourceType: tc.resourceType,
				ResourceID:   uuid.New(),
			}

			sender := uuid.New()
			err := service.persistResourceOccurrence(context.Background(), nil, uuid.New(), identity, sender, chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, sender, uuid.New()))

			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want canonical sentinel %v", err, tc.want)
			}
		})
	}
}
