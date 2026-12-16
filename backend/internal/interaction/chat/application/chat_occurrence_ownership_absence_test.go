package application

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// F6 — a canonical product occurrence is IDENTITY ONLY. The service accepts the
// resource id without any seller/ownership input; ownership is never a Chat
// attachment rule (and must not be added here).

type successFPSFallbackBuilder struct{}

func (successFPSFallbackBuilder) BuildFPSFallback(context.Context, db.Tx, uuid.UUID) (json.RawMessage, error) {
	return json.RawMessage(`{"title":"canonical product"}`), nil
}

type noopCommerceValidator struct{}

func (noopCommerceValidator) ValidateReference(context.Context, db.Tx, commerceResponse.ResourceType, uuid.UUID) error {
	return nil
}

func (noopCommerceValidator) ValidateChatReference(context.Context, db.Tx, commerceResponse.ResourceType, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, string) error {
	return nil
}

type recordingOccurrenceTx struct {
	execArgs []any
}

func (t *recordingOccurrenceTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	t.execArgs = args
	return pgconn.CommandTag{}, nil
}

func (t *recordingOccurrenceTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func (t *recordingOccurrenceTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

func (t *recordingOccurrenceTx) Commit(context.Context) error   { return nil }
func (t *recordingOccurrenceTx) Rollback(context.Context) error { return nil }

// Assert the fake satisfies the production seam.
var _ db.Tx = (*recordingOccurrenceTx)(nil)

func TestPersistResourceOccurrence_AcceptsProductIdentityWithoutOwnershipInput(t *testing.T) {
	tx := &recordingOccurrenceTx{}
	service := &Service{
		commerceRefValidator:   noopCommerceValidator{},
		chatReferenceValidator: noopCommerceValidator{},
		occurrenceFallbacks: NewOccurrenceFallbackBuilders(
			nil,
			nil,
			successFPSFallbackBuilder{},
			nil,
			nil,
		),
	}

	messageID := uuid.New()
	senderID := uuid.New()
	otherID := uuid.New()
	// Deliberately no seller/owner argument exists on this path: the product may
	// belong to another seller (buyer attaches it from the product detail page).
	forSaleID := uuid.New()
	identity := &chatEntity.ResourceOccurrenceIdentity{
		Operation:    chatEntity.ResourceOccurrenceOperationDirectCommerceInsertChat,
		ResourceType: chatEntity.ResourceOccurrenceResourceTypeForSale,
		ResourceID:   forSaleID,
	}

	if err := service.persistResourceOccurrence(context.Background(), tx, messageID, identity, senderID, chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, senderID, otherID)); err != nil {
		t.Fatalf("persistResourceOccurrence returned %v", err)
	}

	if len(tx.execArgs) != 8 {
		t.Fatalf("insert args = %d, want 8", len(tx.execArgs))
	}
	if got := tx.execArgs[0]; got != messageID {
		t.Fatalf("message id arg = %v, want %s", got, messageID)
	}
	if got := tx.execArgs[1]; got != string(chatEntity.ResourceOccurrenceOperationDirectCommerceInsertChat) {
		t.Fatalf("operation arg = %v", got)
	}
	for _, idx := range []int{2, 3, 5, 6} {
		ptr, ok := tx.execArgs[idx].(*uuid.UUID)
		if !ok || ptr != nil {
			t.Fatalf("non-product source column %d must be a nil *uuid.UUID: %#v", idx, tx.execArgs[idx])
		}
	}
	forSaleArg, ok := tx.execArgs[4].(*uuid.UUID)
	if !ok || forSaleArg == nil {
		t.Fatalf("for_sale source arg = %#v, want *uuid.UUID", tx.execArgs[4])
	}
	if *forSaleArg != forSaleID {
		t.Fatalf("for_sale source = %s, want %s", *forSaleArg, forSaleID)
	}
}
