package http

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	"go.uber.org/zap"
)

// F8 — HTTP mapping. These drive the SAME functions the registered endpoints
// use: respondSendMessageError (both SendMessage and SendDirectMessage) and the
// ListMessages handler itself. A wrapped domain error must keep its 4xx
// contract; only a genuinely unknown failure stays 500.

func TestRespondSendMessageError_MapsWrappedDomainErrors(t *testing.T) {
	h := &Handler{log: zap.NewNop()}

	tests := []struct {
		name string
		err  error
		want int
	}{
		{
			name: "wrapped room not found",
			err:  fmt.Errorf("room not found: %w", chatRepo.ErrRoomNotFound),
			want: http.StatusNotFound,
		},
		{
			name: "wrapped message body too long",
			err:  fmt.Errorf("send message: %w", chatRepo.ErrMessageBodyTooLong),
			want: http.StatusBadRequest,
		},
		{
			name: "wrapped resource not promotable",
			err:  fmt.Errorf("send message: %w", chatRepo.ErrResourceNotPromotable),
			want: http.StatusBadRequest,
		},
		{
			name: "missing for sale reference",
			err:  fmt.Errorf("send message: %w", chatRepo.ErrAttachmentForSaleNotFound),
			want: http.StatusBadRequest,
		},
		{
			name: "missing profile reference",
			err:  chatRepo.ErrAttachmentProfileNotFound,
			want: http.StatusBadRequest,
		},
		{
			name: "participant mismatch",
			err:  chatRepo.ErrParticipantMismatch,
			want: http.StatusForbidden,
		},
		{
			name: "media asset not attachable",
			err:  chatRepo.ErrMediaAssetNotAttachable,
			want: http.StatusConflict,
		},
		{
			name: "idempotency conflict",
			err:  chatRepo.ErrIdempotencyKeyConflict,
			want: http.StatusConflict,
		},
		{
			name: "unknown internal failure stays 500",
			err:  errors.New("database exploded"),
			want: http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, w := makeChatTestContext(http.MethodPost, "/", "", uuid.New(), nil)
			h.respondSendMessageError(c, tc.err, uuid.New(), uuid.New())
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.want, w.Body.String())
			}
		})
	}
}

func TestListMessagesHTTP_WrappedRoomNotFoundIs404(t *testing.T) {
	h := newLinkOrderTestHandler(&linkOrderFakeRepo{}, nil)
	c, w := makeChatTestContext(
		http.MethodGet,
		"/",
		"",
		uuid.New(),
		gin.Params{{Key: "room_id", Value: uuid.New().String()}},
	)

	h.ListMessages(c)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusNotFound, w.Body.String())
	}
}

func TestListMessagesHTTP_NonParticipantIs403(t *testing.T) {
	roomID := uuid.New()
	repo := &linkOrderFakeRepo{
		room: &chatEntity.ChatRoom{
			ID:           roomID,
			RoomType:     chatEntity.RoomTypeDirect,
			ParticipantA: uuid.New(),
			ParticipantB: uuid.New(),
		},
	}
	h := newLinkOrderTestHandler(repo, nil)
	c, w := makeChatTestContext(
		http.MethodGet,
		"/",
		"",
		uuid.New(), // stranger
		gin.Params{{Key: "room_id", Value: roomID.String()}},
	)

	h.ListMessages(c)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusForbidden, w.Body.String())
	}
}

func TestListMessagesHTTP_ParticipantStillReads(t *testing.T) {
	roomID := uuid.New()
	userID := uuid.New()
	orderID := uuid.New()
	repo := &linkOrderFakeRepo{
		room: &chatEntity.ChatRoom{
			ID:           roomID,
			RoomType:     chatEntity.RoomTypeDirect,
			ParticipantA: userID,
			ParticipantB: uuid.New(),
			// The handler read gate runs the bilateral block check for every
			// room type (no order-linked exemption since 4F-3B); this unit
			// harness has no block between the pair, so the participant read
			// itself is what this test locks.
			LinkedOrderID: &orderID,
		},
	}
	h := newLinkOrderTestHandler(repo, nil)
	c, w := makeChatTestContext(
		http.MethodGet,
		"/",
		"",
		userID,
		gin.Params{{Key: "room_id", Value: roomID.String()}},
	)

	h.ListMessages(c)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusOK, w.Body.String())
	}
}
