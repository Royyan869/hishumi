package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	postEntity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// TASK 4 — the public-only distribution rule applies to EVERY Post share
// channel. These tests pin the chat write boundary (the one previously missing
// the gate) and prove commerce shares are unaffected.

type shareGatePostFallbackBuilder struct{}

func (shareGatePostFallbackBuilder) BuildPostFallback(context.Context, db.Tx, uuid.UUID) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

type shareGateTx struct {
	execCalls int
	execArgs  []any
}

func (t *shareGateTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	t.execCalls++
	t.execArgs = args
	return pgconn.CommandTag{}, nil
}
func (t *shareGateTx) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (t *shareGateTx) QueryRow(context.Context, string, ...any) pgx.Row        { return nil }
func (t *shareGateTx) Commit(context.Context) error                            { return nil }
func (t *shareGateTx) Rollback(context.Context) error                          { return nil }

var _ db.Tx = (*shareGateTx)(nil)

type fakePostShareVisibilityReader struct {
	visibility postEntity.Visibility
	calls      int
}

func (r *fakePostShareVisibilityReader) GetVisibilityForUpdate(
	context.Context, db.Tx, uuid.UUID,
) (postEntity.Visibility, error) {
	r.calls++
	return r.visibility, nil
}

func newShareGateService(visibility postEntity.Visibility) (*Service, *fakePostShareVisibilityReader) {
	reader := &fakePostShareVisibilityReader{visibility: visibility}
	service := &Service{
		postShareVisibilityReader: reader,
		commerceRefValidator:      noopCommerceValidator{},
		chatReferenceValidator:    noopCommerceValidator{},
		occurrenceFallbacks: NewOccurrenceFallbackBuilders(
			nil,
			shareGatePostFallbackBuilder{},
			successFPSFallbackBuilder{},
			nil,
			nil,
		),
	}
	return service, reader
}

func TestShareToChat_PublicOnlyEligibility(t *testing.T) {
	cases := []struct {
		name                   string
		visibility             postEntity.Visibility
		callerIsOriginalAuthor bool
		wantAllowed            bool
	}{
		{name: "public", visibility: postEntity.VisibilityPublic, wantAllowed: true},
		{name: "followers_only", visibility: postEntity.VisibilityFollowersOnly},
		{name: "private", visibility: postEntity.VisibilityPrivate},
		{name: "private, caller is the author", visibility: postEntity.VisibilityPrivate, callerIsOriginalAuthor: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, reader := newShareGateService(tc.visibility)
			tx := &shareGateTx{}
			originalID := uuid.New()
			senderID := uuid.New()
			if tc.callerIsOriginalAuthor {
				senderID = originalID
			}
			// Sender identity is deliberately NOT an input to the share gate.
			_ = senderID

			sender := uuid.New()
			err := service.persistResourceOccurrence(context.Background(), tx, uuid.New(), &chatEntity.ResourceOccurrenceIdentity{
				Operation:    chatEntity.ResourceOccurrenceOperationShareToChat,
				ResourceType: chatEntity.ResourceOccurrenceResourceTypePost,
				ResourceID:   originalID,
			}, sender, chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, sender, uuid.New()))

			if tc.wantAllowed {
				if err != nil {
					t.Fatalf("public Post must be shareable to chat: %v", err)
				}
				if tx.execCalls != 1 {
					t.Fatalf("occurrence writes = %d, want 1", tx.execCalls)
				}
			} else {
				if !errors.Is(err, chatRepo.ErrSharePostOriginalNotPublic) {
					t.Fatalf("err = %v, want ErrSharePostOriginalNotPublic", err)
				}
				if tx.execCalls != 0 {
					t.Fatalf("occurrence writes = %d, want 0 for rejected share", tx.execCalls)
				}
			}
			if reader.calls != 1 {
				t.Fatalf("eligibility reads = %d, want exactly one canonical check", reader.calls)
			}
		})
	}
}

func TestLegacyChatPostReference_PublicOnlyEligibility(t *testing.T) {
	for _, visibility := range []postEntity.Visibility{
		postEntity.VisibilityFollowersOnly,
		postEntity.VisibilityPrivate,
	} {
		t.Run(string(visibility), func(t *testing.T) {
			service, reader := newShareGateService(visibility)
			err := service.validatePostReferenceExists(
				context.Background(), &shareGateTx{}, uuid.New(), "post", chatRepo.ErrAttachmentPostNotFound,
			)
			if !errors.Is(err, chatRepo.ErrSharePostOriginalNotPublic) {
				t.Fatalf("err = %v, want ErrSharePostOriginalNotPublic", err)
			}
			if reader.calls != 1 {
				t.Fatalf("eligibility reads = %d, want 1", reader.calls)
			}
		})
	}

	service, reader := newShareGateService(postEntity.VisibilityPublic)
	if err := service.validatePostReferenceExists(
		context.Background(), &shareGateTx{}, uuid.New(), "post", chatRepo.ErrAttachmentPostNotFound,
	); err != nil {
		t.Fatalf("public Post reference must be accepted: %v", err)
	}
	if reader.calls != 1 {
		t.Fatalf("eligibility reads = %d, want 1", reader.calls)
	}
}

func TestChatShareGate_DoesNotAffectCommerceShares(t *testing.T) {
	service, reader := newShareGateService(postEntity.VisibilityPrivate)
	tx := &shareGateTx{}

	sender := uuid.New()
	err := service.persistResourceOccurrence(context.Background(), tx, uuid.New(), &chatEntity.ResourceOccurrenceIdentity{
		Operation:    chatEntity.ResourceOccurrenceOperationShareToChat,
		ResourceType: chatEntity.ResourceOccurrenceResourceTypeForSale,
		ResourceID:   uuid.New(),
	}, sender, chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, sender, uuid.New()))
	if err != nil {
		t.Fatalf("For Sale sharing must be unchanged: %v", err)
	}
	if reader.calls != 0 {
		t.Fatalf("commerce share must not consult the Post rule; reads = %d", reader.calls)
	}
	if tx.execCalls != 1 {
		t.Fatalf("occurrence writes = %d, want 1", tx.execCalls)
	}
}

func TestChatShareGate_FailsClosedWithoutAuthority(t *testing.T) {
	service := &Service{}
	sender := uuid.New()
	err := service.persistResourceOccurrence(context.Background(), &shareGateTx{}, uuid.New(), &chatEntity.ResourceOccurrenceIdentity{
		Operation:    chatEntity.ResourceOccurrenceOperationShareToChat,
		ResourceType: chatEntity.ResourceOccurrenceResourceTypePost,
		ResourceID:   uuid.New(),
	}, sender, chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, sender, uuid.New()))
	if err == nil {
		t.Fatal("missing eligibility authority must fail closed")
	}
}

func TestCanonicalPostSharePredicate(t *testing.T) {
	post := &postEntity.Post{}
	for _, tc := range []struct {
		visibility postEntity.Visibility
		want       bool
	}{
		{postEntity.VisibilityPublic, true},
		{postEntity.VisibilityFollowersOnly, false},
		{postEntity.VisibilityPrivate, false},
		{postEntity.Visibility("unknown"), false},
		{postEntity.Visibility(""), false},
	} {
		post.Visibility = tc.visibility
		if got := postEntity.CanSharePost(post); got != tc.want {
			t.Fatalf("CanSharePost(%q) = %v, want %v", tc.visibility, got, tc.want)
		}
	}
	if postEntity.CanSharePost(nil) {
		t.Fatal("nil Post must not be shareable")
	}
}
