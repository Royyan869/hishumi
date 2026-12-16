package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type creationContextRoomRepo struct {
	chatRepo.Repository
	roomID uuid.UUID
	tx     db.Tx
	room   *chatEntity.ChatRoom
	err    error
}

func (r *creationContextRoomRepo) GetRoomByID(_ context.Context, tx interface{}, roomID uuid.UUID) (*chatEntity.ChatRoom, error) {
	r.tx, r.roomID = tx.(db.Tx), roomID
	return r.room, r.err
}

func TestCreationContextResolverRejectsInvalidPersistedRoomContext(t *testing.T) {
	seller, buyer, other, requestedRoom := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	validRoom := &chatEntity.ChatRoom{ID: requestedRoom, RoomType: chatEntity.RoomTypeDirect, ParticipantA: seller, ParticipantB: buyer}
	tests := []struct {
		name string
		room *chatEntity.ChatRoom
		err  error
	}{
		{"room not found", nil, nil},
		{"repository error", nil, errors.New("database read failed")},
		{"wrong persisted room id", &chatEntity.ChatRoom{ID: uuid.New(), RoomType: chatEntity.RoomTypeDirect, ParticipantA: seller, ParticipantB: buyer}, nil},
		{"group room", &chatEntity.ChatRoom{ID: requestedRoom, RoomType: chatEntity.RoomTypeNegotiation, ParticipantA: seller, ParticipantB: buyer}, nil},
		{"seller absent", &chatEntity.ChatRoom{ID: requestedRoom, RoomType: chatEntity.RoomTypeDirect, ParticipantA: buyer, ParticipantB: other}, nil},
		{"missing other participant", &chatEntity.ChatRoom{ID: requestedRoom, RoomType: chatEntity.RoomTypeDirect, ParticipantA: seller}, nil},
		{"duplicate participant", &chatEntity.ChatRoom{ID: requestedRoom, RoomType: chatEntity.RoomTypeDirect, ParticipantA: seller, ParticipantB: seller}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resolver := NewCreationContextResolver(&creationContextRoomRepo{room: tc.room, err: tc.err})
			_, err := resolver.Resolve(context.Background(), &resolverTestTx{}, seller, &requestedRoom, nil)
			require.Error(t, err)
		})
	}
	invalidVisibility := entity.ForSaleVisibility("invalid")
	_, err := NewCreationContextResolver(&creationContextRoomRepo{room: validRoom}).Resolve(context.Background(), &resolverTestTx{}, seller, &requestedRoom, &invalidVisibility)
	require.Error(t, err)
	resolver := NewCreationContextResolver(&creationContextRoomRepo{room: validRoom})
	resolved, err := resolver.Resolve(context.Background(), &resolverTestTx{}, seller, &requestedRoom, nil)
	require.NoError(t, err)
	require.Equal(t, entity.ForSaleVisibilityPrivate, resolved.Visibility)
	require.Equal(t, buyer, *resolved.RecipientBuyerID)
}

func TestCreationContextResolverPositiveMatrix(t *testing.T) {
	seller, buyer, roomID := uuid.New(), uuid.New(), uuid.New()
	room := &chatEntity.ChatRoom{ID: roomID, RoomType: chatEntity.RoomTypeDirect, ParticipantA: seller, ParticipantB: buyer}
	tx := &resolverTestTx{}
	repo := &creationContextRoomRepo{room: room}
	resolver := NewCreationContextResolver(repo)
	public := entity.ForSaleVisibilityPublic
	private := entity.ForSaleVisibilityPrivate

	tests := []struct {
		name       string
		roomID     *uuid.UUID
		requested  *entity.ForSaleVisibility
		visibility entity.ForSaleVisibility
		recipient  *uuid.UUID
	}{
		{"direct omitted", &roomID, nil, entity.ForSaleVisibilityPrivate, &buyer},
		{"direct private", &roomID, &private, entity.ForSaleVisibilityPrivate, &buyer},
		{"direct public", &roomID, &public, entity.ForSaleVisibilityPublic, nil},
		{"outside omitted", nil, nil, entity.ForSaleVisibilityPublic, nil},
		{"outside public", nil, &public, entity.ForSaleVisibilityPublic, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolver.Resolve(context.Background(), tx, seller, tc.roomID, tc.requested)
			require.NoError(t, err)
			require.Equal(t, tc.visibility, got.Visibility)
			if tc.recipient == nil {
				require.Nil(t, got.RecipientBuyerID)
			} else {
				require.Equal(t, *tc.recipient, *got.RecipientBuyerID)
			}
			if tc.roomID != nil {
				require.Equal(t, roomID, repo.roomID)
				require.Same(t, tx, repo.tx)
			}
		})
	}
}

type resolverTestTx struct{}

func (*resolverTestTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (*resolverTestTx) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (*resolverTestTx) QueryRow(context.Context, string, ...any) pgx.Row        { return nil }
func (*resolverTestTx) Commit(context.Context) error                            { return nil }
func (*resolverTestTx) Rollback(context.Context) error                          { return nil }

var _ db.Tx = (*resolverTestTx)(nil)
