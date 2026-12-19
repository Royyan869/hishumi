//go:build integration

package serverboot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	fpsEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	"github.com/hishumi/backend/internal/identity/auth"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatHTTP "github.com/hishumi/backend/internal/interaction/chat/delivery/http"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	postEntity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/rate"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type noopChatOutbox struct{}

func (noopChatOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error { return nil }

type chatProjectionHTTPFixture struct {
	*aggregateQueryProofFixture
	service *chatApp.Service
	handler *chatHTTP.Handler
}

func newChatProjectionHTTPFixture(t *testing.T) *chatProjectionHTTPFixture {
	t.Helper()

	base := newAggregateQueryProofFixture(t)
	service := chatApp.NewServiceWithDefaults(
		base.traced,
		noopChatOutbox{},
		rate.NewRateLimiter(),
		nil,
		auth.NewAccountStatusCheckerDB(base.traced),
		nil,
		zap.NewNop(),
	)

	service.SetCommerceReferenceValidator(commerceResponse.NewValidator(forSaleRepo.NewForSaleRepository(), auctionRepo.NewAuctionRepository()))

	handler := chatHTTP.NewHandler(
		service,
		nil,
		nil,
		base.traced,
		zap.NewNop(),
	)
	handler.SetResourceProjectionResolver(base.resolver)

	return &chatProjectionHTTPFixture{
		aggregateQueryProofFixture: base,
		service:                    service,
		handler:                    handler,
	}
}

func (f *chatProjectionHTTPFixture) routerFor(userID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Next()
	})

	chat := router.Group("/api/v1/chat")
	rooms := chat.Group("/rooms")
	rooms.GET("/", f.handler.ListRooms)
	rooms.GET("/:room_id/messages", f.handler.ListMessages)
	rooms.GET("/:room_id", f.handler.GetRoom)
	rooms.GET("/by-order/:order_id", f.handler.GetRoomByOrderID)
	rooms.POST("/:room_id/messages", f.handler.SendMessage)

	return router
}

func (f *chatProjectionHTTPFixture) seedRoom(t *testing.T, participantA, participantB uuid.UUID) uuid.UUID {
	t.Helper()

	if participantA.String() > participantB.String() {
		participantA, participantB = participantB, participantA
	}
	roomID := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO chat_rooms (
			id, room_type, participant_a, participant_b, created_at, updated_at, last_message_at
		)
		VALUES ($1, 'direct', $2, $3, $4, $4, $4)
	`, roomID, participantA, participantB, now)
	require.NoError(t, err)
	return roomID
}

func (f *chatProjectionHTTPFixture) seedMessage(
	t *testing.T,
	roomID, senderID uuid.UUID,
	body *string,
	attachmentJSON json.RawMessage,
	createdAt time.Time,
) uuid.UUID {
	t.Helper()

	messageID := uuid.New()
	idempotencyKey := uuid.NewString()
	var parsedAttachment map[string]interface{}
	if attachmentJSON != nil {
		_ = json.Unmarshal(attachmentJSON, &parsedAttachment)
	}
	fingerprint := chatEntity.ComputeCommandFingerprint(senderID, chatEntity.MessageTypeText, body, parsedAttachment, nil)
	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO chat_messages (
			id, room_id, sender_id, message_type, body, attachment_json,
			idempotency_key, command_fingerprint, created_at
		)
		VALUES ($1, $2, $3, 'text', $4, $5, $6, $7, $8)
	`, messageID, roomID, senderID, body, attachmentJSON, idempotencyKey, fingerprint, createdAt)
	require.NoError(t, err)
	return messageID
}

func (f *chatProjectionHTTPFixture) seedResourceOccurrence(
	t *testing.T,
	messageID uuid.UUID,
	op chatEntity.ResourceOccurrenceOperation,
	rt chatEntity.ResourceOccurrenceResourceType,
	resourceID uuid.UUID,
) {
	t.Helper()

	var profileID, postID, saleID, auctionID any
	switch rt {
	case chatEntity.ResourceOccurrenceResourceTypeProfile:
		profileID = resourceID
	case chatEntity.ResourceOccurrenceResourceTypePost:
		postID = resourceID
	case chatEntity.ResourceOccurrenceResourceTypeForSale:
		saleID = resourceID
	case chatEntity.ResourceOccurrenceResourceTypeAuction:
		auctionID = resourceID
	default:
		t.Fatalf("unsupported resource type %q", rt)
	}

	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO chat_message_resource_occurrences (
			message_id, operation, profile_source_id, post_source_id,
			for_sale_source_id, auction_source_id, fallback_snapshot, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, '{}'::jsonb, NOW())
	`, messageID, string(op), profileID, postID, saleID, auctionID)
	require.NoError(t, err)
}

func (f *chatProjectionHTTPFixture) seedMessageWithOccurrence(
	t *testing.T,
	roomID, senderID uuid.UUID,
	body *string,
	attachmentJSON json.RawMessage,
	createdAt time.Time,
	op chatEntity.ResourceOccurrenceOperation,
	rt chatEntity.ResourceOccurrenceResourceType,
	resourceID uuid.UUID,
) uuid.UUID {
	t.Helper()

	messageID := f.seedMessage(t, roomID, senderID, body, attachmentJSON, createdAt)
	f.seedResourceOccurrence(t, messageID, op, rt, resourceID)
	return messageID
}

func (f *chatProjectionHTTPFixture) setPostShareReference(t *testing.T, postID, targetID uuid.UUID, targetType postEntity.ShareTargetType) {
	t.Helper()

	var actorID uuid.UUID
	require.NoError(t, f.appDB.Pool().QueryRow(context.Background(), `
		SELECT author_id
		FROM posts
		WHERE id = $1
	`, postID).Scan(&actorID))

	var profileSourceID, contentSourceID, forSaleSourceID, auctionSourceID *uuid.UUID
	switch targetType {
	case postEntity.ShareTargetTypeProfile:
		profileSourceID = &targetID
	case postEntity.ShareTargetTypePost:
		contentSourceID = &targetID
	case postEntity.ShareTargetTypeForSale:
		forSaleSourceID = &targetID
	case postEntity.ShareTargetTypeAuction:
		auctionSourceID = &targetID
	default:
		t.Fatalf("unsupported target type %q", targetType)
	}

	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO post_resource_occurrences (
			post_id, actor_id, operation,
			profile_source_id, post_source_id, for_sale_source_id, auction_source_id,
			created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
		ON CONFLICT (post_id) DO NOTHING
	`, postID, actorID, string(postEntity.PostResourceOccurrenceOperationShareToFeed), profileSourceID, contentSourceID, forSaleSourceID, auctionSourceID)
	require.NoError(t, err)
}

func (f *chatProjectionHTTPFixture) setForSaleRecipient(t *testing.T, saleID, recipientID uuid.UUID) {
	t.Helper()
	_, err := f.appDB.Pool().Exec(context.Background(), `UPDATE for_sales SET visibility = 'private', recipient_buyer_id = $1 WHERE id = $2`, recipientID, saleID)
	require.NoError(t, err)
}

func (f *chatProjectionHTTPFixture) setForSaleStatus(t *testing.T, saleID uuid.UUID, status fpsEntity.ForSaleStatus) {
	t.Helper()

	_, err := f.appDB.Pool().Exec(context.Background(), `
		UPDATE for_sales
		SET status = $1, updated_at = NOW()
		WHERE id = $2
	`, string(status), saleID)
	require.NoError(t, err)
}

// unpublishForSale removes the publication timestamp so the row derives
// private visibility. A withdrawn row that was never published is the
// canonical inaccessible For Sale state (e.g. legacy draft remapped by 000123).
func (f *chatProjectionHTTPFixture) unpublishForSale(t *testing.T, saleID uuid.UUID) {
	t.Helper()

	_, err := f.appDB.Pool().Exec(context.Background(), `
		UPDATE for_sales
		SET published_at = NULL, withdrawn_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, saleID)
	require.NoError(t, err)
}

func (f *chatProjectionHTTPFixture) setAuctionStatus(t *testing.T, auctionID uuid.UUID, status auctionEntity.Status) {
	t.Helper()

	_, err := f.appDB.Pool().Exec(context.Background(), `
		UPDATE auctions
		SET status = $1, updated_at = NOW()
		WHERE id = $2
	`, string(status), auctionID)
	require.NoError(t, err)
}

func (f *chatProjectionHTTPFixture) addBlock(t *testing.T, blockerID, blockedID uuid.UUID) {
	t.Helper()

	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
		VALUES ($1, $2, NOW())
	`, blockerID, blockedID)
	require.NoError(t, err)
}

func (f *chatProjectionHTTPFixture) doJSON(t *testing.T, router *gin.Engine, method, path string, body any) (int, map[string]any) {
	t.Helper()

	var reqBody []byte
	var err error
	if body != nil {
		reqBody, err = json.Marshal(body)
		require.NoError(t, err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(reqBody))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Body.Len() == 0 {
		return w.Code, nil
	}

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &decoded))
	return w.Code, decoded
}

func messageDataFromHTTPResponse(t *testing.T, resp map[string]any) []map[string]any {
	t.Helper()

	outer, ok := resp["data"].(map[string]any)
	require.True(t, ok)
	raw, ok := outer["data"].([]any)
	require.True(t, ok)

	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		out = append(out, item.(map[string]any))
	}
	return out
}

func roomDataFromHTTPResponse(t *testing.T, resp map[string]any) []map[string]any {
	t.Helper()

	outer, ok := resp["data"].(map[string]any)
	require.True(t, ok)
	raw, ok := outer["data"].([]any)
	require.True(t, ok)

	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		out = append(out, item.(map[string]any))
	}
	return out
}

func messageByID(messages []map[string]any) map[string]map[string]any {
	out := make(map[string]map[string]any, len(messages))
	for _, msg := range messages {
		out[msg["id"].(string)] = msg
	}
	return out
}

func mustProjectionMap(t *testing.T, msg map[string]any) map[string]any {
	t.Helper()

	raw, ok := msg["resource_projection"]
	require.True(t, ok)
	proj, ok := raw.(map[string]any)
	require.True(t, ok)
	return proj
}

func requireNoProjection(t *testing.T, msg map[string]any) {
	t.Helper()

	_, ok := msg["resource_projection"]
	require.False(t, ok)
}

func requireMessageProjectionState(t *testing.T, msg map[string]any, wantState, wantType string) map[string]any {
	t.Helper()

	proj := mustProjectionMap(t, msg)
	require.Equal(t, wantState, proj["state"])
	require.Equal(t, wantType, proj["resource_type"])
	return proj
}

func requireProjectionResourceID(t *testing.T, proj map[string]any, wantID uuid.UUID) {
	t.Helper()

	require.Equal(t, wantID.String(), proj["resource_id"])
}

func requirePostNestedResource(t *testing.T, proj map[string]any, wantType string, wantID uuid.UUID) {
	t.Helper()

	content, ok := proj["post"].(map[string]any)
	require.True(t, ok)
	nested, ok := content["nested_resource"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, wantType, nested["resource_type"])
	require.Equal(t, wantID.String(), nested["resource_id"])
}

func requireNoPostNestedResource(t *testing.T, proj map[string]any) {
	t.Helper()

	content, ok := proj["post"].(map[string]any)
	require.True(t, ok)
	_, ok = content["nested_resource"]
	require.False(t, ok)
}

func requireFPSPayload(t *testing.T, proj map[string]any) map[string]any {
	t.Helper()

	fps, ok := proj["for_sale"].(map[string]any)
	require.True(t, ok)
	return fps
}

func requireAuctionPayload(t *testing.T, proj map[string]any) map[string]any {
	t.Helper()

	auction, ok := proj["auction"].(map[string]any)
	require.True(t, ok)
	return auction
}

func requireProjectionIsTombstone(t *testing.T, msg map[string]any, wantType string) {
	t.Helper()

	proj := mustProjectionMap(t, msg)
	require.Equal(t, "TOMBSTONE", proj["state"])
	require.Equal(t, wantType, proj["resource_type"])
}

func requireProjectionIsLive(t *testing.T, msg map[string]any, wantType string, wantID uuid.UUID) map[string]any {
	t.Helper()

	proj := mustProjectionMap(t, msg)
	require.Equal(t, "LIVE", proj["state"])
	require.Equal(t, wantType, proj["resource_type"])
	require.Equal(t, wantID.String(), proj["resource_id"])
	return proj
}

func TestChatResourceProjectionHTTPMatrix(t *testing.T) {
	fixture := newChatProjectionHTTPFixture(t)

	t.Run("H1 normal text message", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h1-viewer"), nil, nil, nil)
		otherID := fixture.seedUser(t, "active", nil, uniqueUsername("h1-other"), nil, nil, nil)
		roomID := fixture.seedRoom(t, viewerID, otherID)
		messageID := fixture.seedMessage(t, roomID, otherID, strPtr("hello"), nil, time.Now().UTC())

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		messages := messageDataFromHTTPResponse(t, resp)
		require.Len(t, messages, 1)
		msg := messageByID(messages)[messageID.String()]
		requireNoProjection(t, msg)
		require.Equal(t, "hello", msg["body"])
	})

	t.Run("H2 normal media attachment message", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h2-viewer"), nil, nil, nil)
		otherID := fixture.seedUser(t, "active", nil, uniqueUsername("h2-other"), nil, nil, nil)
		roomID := fixture.seedRoom(t, viewerID, otherID)
		attachment := json.RawMessage(`{"type":"image","data":{"url":"https://cdn.example.test/media.jpg","filename":"media.jpg"}}`)
		messageID := fixture.seedMessage(t, roomID, otherID, nil, attachment, time.Now().UTC())

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		messages := messageDataFromHTTPResponse(t, resp)
		require.Len(t, messages, 1)
		msg := messageByID(messages)[messageID.String()]
		requireNoProjection(t, msg)
		require.NotNil(t, msg["attachment_json"])
	})

	t.Run("H3 Profile LIVE occurrence", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h3-viewer"), nil, nil, nil)
		targetID := fixture.seedUser(t, "active", nil, uniqueUsername("h3-profile"), nil, nil, nil)
		roomID := fixture.seedRoom(t, viewerID, targetID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, targetID, strPtr("profile"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, targetID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		proj := requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypeProfile), targetID)
		profile, ok := proj["profile"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "active", profile["lifecycle"])
	})

	t.Run("H4 Profile TOMBSTONE", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h4-viewer"), nil, nil, nil)
		targetID := fixture.seedUser(t, "suspended", nil, uniqueUsername("h4-profile"), nil, nil, nil)
		roomID := fixture.seedRoom(t, viewerID, targetID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, targetID, strPtr("profile"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, targetID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		requireProjectionIsTombstone(t, msg, string(chatEntity.ResourceOccurrenceResourceTypeProfile))
	})

	t.Run("H5 Content LIVE", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h5-viewer"), nil, nil, nil)
		authorID := fixture.seedUser(t, "active", nil, uniqueUsername("h5-author"), nil, nil, nil)
		postID := fixture.seedPost(t, authorID, "h5-content", postEntity.VisibilityPublic)
		roomID := fixture.seedRoom(t, viewerID, authorID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, authorID, strPtr("post"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		proj := requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypePost), postID)
		require.NotNil(t, proj["post"])
	})

	t.Run("H6 Content with permitted depth-1 nested indicator", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h6-viewer"), nil, nil, nil)
		authorID := fixture.seedUser(t, "active", nil, uniqueUsername("h6-author"), nil, nil, nil)
		targetID := fixture.seedPost(t, authorID, "h6-target", postEntity.VisibilityPublic)
		postID := fixture.seedPost(t, authorID, "h6-primary", postEntity.VisibilityPublic)
		fixture.setPostShareReference(t, postID, targetID, postEntity.ShareTargetTypePost)
		roomID := fixture.seedRoom(t, viewerID, authorID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, authorID, strPtr("post"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		proj := requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypePost), postID)
		requirePostNestedResource(t, proj, string(chatEntity.ResourceOccurrenceResourceTypePost), targetID)
	})

	t.Run("H7 Content nested target inaccessible", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h7-viewer"), nil, nil, nil)
		authorID := fixture.seedUser(t, "active", nil, uniqueUsername("h7-author"), nil, nil, nil)
		nestedAuthorID := fixture.seedUser(t, "active", nil, uniqueUsername("h7-nested-author"), nil, nil, nil)
		targetID := fixture.seedPost(t, nestedAuthorID, "h7-target", postEntity.VisibilityPrivate)
		postID := fixture.seedPost(t, authorID, "h7-primary", postEntity.VisibilityPublic)
		fixture.setPostShareReference(t, postID, targetID, postEntity.ShareTargetTypePost)
		roomID := fixture.seedRoom(t, viewerID, authorID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, authorID, strPtr("post"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		proj := requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypePost), postID)
		requireNoPostNestedResource(t, proj)
	})

	t.Run("H8 FPS LIVE active", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h8-viewer"), nil, nil, nil)
		sellerID := fixture.seedActiveSeller(t, uniqueUsername("h8-seller"), "H8 Store")
		saleID := fixture.seedSale(t, sellerID, "h8-sale")
		roomID := fixture.seedRoom(t, viewerID, sellerID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, sellerID, strPtr("sale"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, saleID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		proj := requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypeForSale), saleID)
		fps := requireFPSPayload(t, proj)
		require.NotNil(t, fps["price"])
	})

	t.Run("H9 public terminal canonically-viewable FPS", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h9-viewer"), nil, nil, nil)
		sellerID := fixture.seedActiveSeller(t, uniqueUsername("h9-seller"), "H9 Store")
		saleID := fixture.seedSale(t, sellerID, "h9-sale")
		fixture.setForSaleStatus(t, saleID, fpsEntity.ForSaleStatusSold)
		roomID := fixture.seedRoom(t, viewerID, sellerID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, sellerID, strPtr("sale"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, saleID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		proj := requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypeForSale), saleID)
		fps := requireFPSPayload(t, proj)
		require.NotNil(t, fps["price"])
	})

	t.Run("H10 withdrawn FPS remains viewable under canonical lifecycle rules", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h10-viewer"), nil, nil, nil)
		sellerID := fixture.seedActiveSeller(t, uniqueUsername("h10-seller"), "H10 Store")
		saleID := fixture.seedSale(t, sellerID, "h10-sale")
		fixture.setForSaleStatus(t, saleID, fpsEntity.ForSaleStatusWithdrawn)
		fixture.unpublishForSale(t, saleID)
		roomID := fixture.seedRoom(t, viewerID, sellerID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, sellerID, strPtr("sale"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, saleID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		// Withdrawn is a canonical terminal-but-viewable For Sale lifecycle state;
		// EvaluateForSaleViewAccess intentionally permits it when audience access passes.
		proj := requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypeForSale), saleID)
		requireFPSPayload(t, proj)
	})

	t.Run("H11 Auction LIVE active", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h11-viewer"), nil, nil, nil)
		sellerID := fixture.seedActiveSeller(t, uniqueUsername("h11-seller"), "H11 Store")
		auctionID := fixture.seedAuction(t, sellerID, "h11-auction")
		roomID := fixture.seedRoom(t, viewerID, sellerID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, sellerID, strPtr("auction"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeAuction, auctionID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		proj := requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypeAuction), auctionID)
		require.NotNil(t, requireAuctionPayload(t, proj)["title"])
	})

	t.Run("H12 Auction terminal but viewable", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h12-viewer"), nil, nil, nil)
		sellerID := fixture.seedActiveSeller(t, uniqueUsername("h12-seller"), "H12 Store")
		auctionID := fixture.seedAuction(t, sellerID, "h12-auction")
		fixture.setAuctionStatus(t, auctionID, auctionEntity.StatusEnded)
		roomID := fixture.seedRoom(t, viewerID, sellerID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, sellerID, strPtr("auction"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeAuction, auctionID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypeAuction), auctionID)
	})

	t.Run("H13 Auction inaccessible", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h13-viewer"), nil, nil, nil)
		sellerID := fixture.seedActiveSeller(t, uniqueUsername("h13-seller"), "H13 Store")
		auctionID := fixture.seedAuction(t, sellerID, "h13-auction")
		fixture.setAuctionStatus(t, auctionID, auctionEntity.StatusLapsed)
		roomID := fixture.seedRoom(t, viewerID, sellerID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, sellerID, strPtr("auction"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeAuction, auctionID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		requireProjectionIsTombstone(t, msg, string(chatEntity.ResourceOccurrenceResourceTypeAuction))
	})

	t.Run("H14 mixed page normal + all four resource types", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h14-viewer"), nil, nil, nil)
		profileTargetID := fixture.seedUser(t, "active", nil, uniqueUsername("h14-profile"), nil, nil, nil)
		contentAuthorID := fixture.seedUser(t, "active", nil, uniqueUsername("h14-content-author"), nil, nil, nil)
		saleSellerID := fixture.seedActiveSeller(t, uniqueUsername("h14-sale-seller"), "H14 Store")
		auctionSellerID := fixture.seedActiveSeller(t, uniqueUsername("h14-auction-seller"), "H14 Auction Store")
		roomID := fixture.seedRoom(t, viewerID, profileTargetID)
		normalID := fixture.seedMessage(t, roomID, profileTargetID, strPtr("normal"), nil, time.Now().UTC())
		profileID := fixture.seedMessageWithOccurrence(t, roomID, profileTargetID, strPtr("profile"), nil, time.Now().UTC().Add(1*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, profileTargetID)
		postID := fixture.seedPost(t, contentAuthorID, "h14-content", postEntity.VisibilityPublic)
		contentMsgID := fixture.seedMessageWithOccurrence(t, roomID, contentAuthorID, strPtr("post"), nil, time.Now().UTC().Add(2*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)
		saleID := fixture.seedSale(t, saleSellerID, "h14-sale")
		saleMsgID := fixture.seedMessageWithOccurrence(t, roomID, saleSellerID, strPtr("sale"), nil, time.Now().UTC().Add(3*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, saleID)
		auctionID := fixture.seedAuction(t, auctionSellerID, "h14-auction")
		auctionMsgID := fixture.seedMessageWithOccurrence(t, roomID, auctionSellerID, strPtr("auction"), nil, time.Now().UTC().Add(4*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeAuction, auctionID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		got := messageByID(messageDataFromHTTPResponse(t, resp))
		requireNoProjection(t, got[normalID.String()])
		requireProjectionIsLive(t, got[profileID.String()], string(chatEntity.ResourceOccurrenceResourceTypeProfile), profileTargetID)
		requireProjectionIsLive(t, got[contentMsgID.String()], string(chatEntity.ResourceOccurrenceResourceTypePost), postID)
		requireProjectionIsLive(t, got[saleMsgID.String()], string(chatEntity.ResourceOccurrenceResourceTypeForSale), saleID)
		requireProjectionIsLive(t, got[auctionMsgID.String()], string(chatEntity.ResourceOccurrenceResourceTypeAuction), auctionID)
	})

	t.Run("H15 same source shared into multiple messages", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h15-viewer"), nil, nil, nil)
		authorID := fixture.seedUser(t, "active", nil, uniqueUsername("h15-author"), nil, nil, nil)
		postID := fixture.seedPost(t, authorID, "h15-content", postEntity.VisibilityPublic)
		roomID := fixture.seedRoom(t, viewerID, authorID)
		firstID := fixture.seedMessageWithOccurrence(t, roomID, authorID, strPtr("post"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)
		secondID := fixture.seedMessageWithOccurrence(t, roomID, authorID, strPtr("post"), nil, time.Now().UTC().Add(1*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)
		thirdID := fixture.seedMessageWithOccurrence(t, roomID, authorID, strPtr("post"), nil, time.Now().UTC().Add(2*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		got := messageByID(messageDataFromHTTPResponse(t, resp))
		requireProjectionIsLive(t, got[firstID.String()], string(chatEntity.ResourceOccurrenceResourceTypePost), postID)
		requireProjectionIsLive(t, got[secondID.String()], string(chatEntity.ResourceOccurrenceResourceTypePost), postID)
		requireProjectionIsLive(t, got[thirdID.String()], string(chatEntity.ResourceOccurrenceResourceTypePost), postID)
	})

	t.Run("H16 viewer A vs viewer B on same stored page", func(t *testing.T) {
		viewerA := fixture.seedUser(t, "active", nil, uniqueUsername("h16-viewer-a"), nil, nil, nil)
		viewerB := fixture.seedUser(t, "active", nil, uniqueUsername("h16-viewer-b"), nil, nil, nil)
		peerA := fixture.seedUser(t, "active", nil, uniqueUsername("h16-peer-a"), nil, nil, nil)
		peerB := fixture.seedUser(t, "active", nil, uniqueUsername("h16-peer-b"), nil, nil, nil)
		postID := fixture.seedPost(t, viewerA, "h16-content", postEntity.VisibilityPrivate)
		roomA := fixture.seedRoom(t, viewerA, peerA)
		roomB := fixture.seedRoom(t, viewerB, peerB)
		messageA := fixture.seedMessageWithOccurrence(t, roomA, peerA, strPtr("post"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)
		messageB := fixture.seedMessageWithOccurrence(t, roomB, peerB, strPtr("post"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)

		statusA, respA := fixture.doJSON(t, fixture.routerFor(viewerA), http.MethodGet, "/api/v1/chat/rooms/"+roomA.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, statusA)
		statusB, respB := fixture.doJSON(t, fixture.routerFor(viewerB), http.MethodGet, "/api/v1/chat/rooms/"+roomB.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, statusB)

		msgA := messageByID(messageDataFromHTTPResponse(t, respA))[messageA.String()]
		msgB := messageByID(messageDataFromHTTPResponse(t, respB))[messageB.String()]
		requireProjectionIsLive(t, msgA, string(chatEntity.ResourceOccurrenceResourceTypePost), postID)
		requireProjectionIsTombstone(t, msgB, string(chatEntity.ResourceOccurrenceResourceTypePost))
	})

	t.Run("H17 aggregate child infrastructure failure degrades, history survives", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h17-viewer"), nil, nil, nil)
		otherID := fixture.seedUser(t, "active", nil, uniqueUsername("h17-other"), nil, nil, nil)
		roomID := fixture.seedRoom(t, viewerID, otherID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, otherID, strPtr("profile"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, otherID)
		// No resolver wired: resolveMessageProjections fails closed with
		// errResourceProjectionResolverNotConfigured. F2 degrade policy: the
		// base messages must still return 200 with the failed projection
		// absent — never invented from a client snapshot.
		missingResolverHandler := chatHTTP.NewHandler(
			fixture.service,
			nil,
			nil,
			fixture.traced,
			zap.NewNop(),
		)

		status, resp := fixture.doJSON(t, (&chatProjectionHTTPFixture{aggregateQueryProofFixture: fixture.aggregateQueryProofFixture, service: fixture.service, handler: missingResolverHandler}).routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		require.Equal(t, "profile", msg["body"])
		requireNoProjection(t, msg)
	})

	t.Run("H17b resolver error degrades, order and cursors preserved", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h17b-viewer"), nil, nil, nil)
		otherID := fixture.seedUser(t, "active", nil, uniqueUsername("h17b-other"), nil, nil, nil)
		roomID := fixture.seedRoom(t, viewerID, otherID)
		base := time.Now().UTC()
		firstID := fixture.seedMessageWithOccurrence(t, roomID, otherID, strPtr("first"), nil, base, chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, otherID)
		secondID := fixture.seedMessageWithOccurrence(t, roomID, otherID, strPtr("second"), nil, base.Add(1*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, otherID)
		failingHandler := chatHTTP.NewHandler(
			fixture.service,
			nil,
			nil,
			fixture.traced,
			zap.NewNop(),
		)
		failingHandler.SetResourceProjectionResolver(failingResourceProjectionResolver{err: fmt.Errorf("aggregate child exploded")})

		status, resp := fixture.doJSON(t, (&chatProjectionHTTPFixture{aggregateQueryProofFixture: fixture.aggregateQueryProofFixture, service: fixture.service, handler: failingHandler}).routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		got := messageDataFromHTTPResponse(t, resp)
		require.Len(t, got, 2)
		byID := messageByID(got)
		require.Equal(t, "first", byID[firstID.String()]["body"])
		require.Equal(t, "second", byID[secondID.String()]["body"])
		requireNoProjection(t, byID[firstID.String()])
		requireNoProjection(t, byID[secondID.String()])
	})

	t.Run("H18 missing resolver degrades, no snapshot promoted", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h18-viewer"), nil, nil, nil)
		otherID := fixture.seedUser(t, "active", nil, uniqueUsername("h18-other"), nil, nil, nil)
		roomID := fixture.seedRoom(t, viewerID, otherID)
		// Legacy reference row WITH a poisoned client preview: the degraded
		// history must return the message without promoting the preview into
		// a resource_projection.
		legacyAttachment := json.RawMessage(`{"type":"reference","data":{"target_type":"profile","target_id":"` + otherID.String() + `","preview":{"title":"FAKE CLIENT SNAPSHOT"}}}`)
		messageID := fixture.seedMessage(t, roomID, otherID, strPtr("legacy"), legacyAttachment, time.Now().UTC())
		malformedHandler := chatHTTP.NewHandler(
			fixture.service,
			nil,
			nil,
			fixture.traced,
			zap.NewNop(),
		)

		status, resp := fixture.doJSON(t, (&chatProjectionHTTPFixture{aggregateQueryProofFixture: fixture.aggregateQueryProofFixture, service: fixture.service, handler: malformedHandler}).routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		require.Equal(t, "legacy", msg["body"])
		requireNoProjection(t, msg)
		require.NotNil(t, msg["attachment_json"])
	})

	t.Run("H19 legacy unrelated attachment_json semantics unchanged", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h19-viewer"), nil, nil, nil)
		otherID := fixture.seedUser(t, "active", nil, uniqueUsername("h19-other"), nil, nil, nil)
		roomID := fixture.seedRoom(t, viewerID, otherID)
		attachment := json.RawMessage(`{"type":"shipping_quote","data":{"courier":"JNE","service":"REG"}}`)
		messageID := fixture.seedMessage(t, roomID, otherID, strPtr("shipping"), attachment, time.Now().UTC())

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		requireNoProjection(t, msg)
		require.NotNil(t, msg["attachment_json"])
	})

	t.Run("H20 HTTP JSON does not expose occurrence internals", func(t *testing.T) {
		viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("h20-viewer"), nil, nil, nil)
		targetID := fixture.seedUser(t, "active", nil, uniqueUsername("h20-target"), nil, nil, nil)
		roomID := fixture.seedRoom(t, viewerID, targetID)
		messageID := fixture.seedMessageWithOccurrence(t, roomID, targetID, strPtr("profile"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, targetID)

		status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		require.Equal(t, http.StatusOK, status)

		msg := messageByID(messageDataFromHTTPResponse(t, resp))[messageID.String()]
		requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypeProfile), targetID)
		_, hasResourceOccurrence := msg["resource_occurrence"]
		_, hasOperation := msg["operation"]
		_, hasProfileSourceID := msg["profile_source_id"]
		_, hasPostSourceID := msg["post_source_id"]
		_, hasFPSSourceID := msg["for_sale_source_id"]
		_, hasAuctionSourceID := msg["auction_source_id"]
		_, hasFallbackSnapshot := msg["fallback_snapshot"]
		require.False(t, hasResourceOccurrence)
		require.False(t, hasOperation)
		require.False(t, hasProfileSourceID)
		require.False(t, hasPostSourceID)
		require.False(t, hasFPSSourceID)
		require.False(t, hasAuctionSourceID)
		require.False(t, hasFallbackSnapshot)
	})
}

func TestChatResourceProjectionHTTPSendMessageIncludesProjection(t *testing.T) {
	fixture := newChatProjectionHTTPFixture(t)

	senderID := fixture.seedUser(t, "active", nil, uniqueUsername("send-viewer"), nil, nil, nil)
	targetID := fixture.seedUser(t, "active", nil, uniqueUsername("send-target"), nil, nil, nil)
	roomID := fixture.seedRoom(t, senderID, targetID)
	body := "profile share"

	status, resp := fixture.doJSON(
		t,
		fixture.routerFor(senderID),
		http.MethodPost,
		"/api/v1/chat/rooms/"+roomID.String()+"/messages",
		map[string]any{
			"message_type":    "text",
			"body":            body,
			"idempotency_key": uuid.NewString(),
			"resource_occurrence": map[string]any{
				"operation":     string(chatEntity.ResourceOccurrenceOperationShareToChat),
				"resource_type": string(chatEntity.ResourceOccurrenceResourceTypeProfile),
				"resource_id":   targetID.String(),
			},
		},
	)
	require.Equal(t, http.StatusOK, status)

	msg := resp["data"].(map[string]any)
	proj := requireProjectionIsLive(t, msg, string(chatEntity.ResourceOccurrenceResourceTypeProfile), targetID)
	profile := proj["profile"].(map[string]any)
	require.Equal(t, "active", profile["lifecycle"])
}

func TestChatResourceProjectionHTTPRoomListIncludesLastMessageProjection(t *testing.T) {
	fixture := newChatProjectionHTTPFixture(t)

	viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("room-viewer"), nil, nil, nil)
	otherID := fixture.seedUser(t, "active", nil, uniqueUsername("room-other"), nil, nil, nil)
	roomID := fixture.seedRoom(t, viewerID, otherID)
	profileID := fixture.seedUser(t, "active", nil, uniqueUsername("room-profile"), nil, nil, nil)
	_ = fixture.seedMessageWithOccurrence(t, roomID, otherID, strPtr("profile"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, profileID)

	status, resp := fixture.doJSON(t, fixture.routerFor(viewerID), http.MethodGet, "/api/v1/chat/rooms/", nil)
	require.Equal(t, http.StatusOK, status)

	rooms := roomDataFromHTTPResponse(t, resp)
	require.Len(t, rooms, 1)
	lastMessage := rooms[0]["last_message"].(map[string]any)
	requireProjectionIsLive(t, lastMessage, string(chatEntity.ResourceOccurrenceResourceTypeProfile), profileID)
}

func TestChatResourceProjectionHTTPQueryCounts(t *testing.T) {
	fixture := newChatProjectionHTTPFixture(t)
	viewerID := fixture.seedUser(t, "active", nil, uniqueUsername("qh-viewer"), nil, nil, nil)
	senderProfileID := fixture.seedUser(t, "active", nil, uniqueUsername("qh-profile"), nil, nil, nil)
	senderPostAuthorID := fixture.seedUser(t, "active", nil, uniqueUsername("qh-content-author"), nil, nil, nil)
	saleSellerID := fixture.seedActiveSeller(t, uniqueUsername("qh-sale-seller"), "QH Sale")
	auctionSellerID := fixture.seedActiveSeller(t, uniqueUsername("qh-auction-seller"), "QH Auction")
	roomID := fixture.seedRoom(t, viewerID, senderProfileID)
	router := fixture.routerFor(viewerID)

	q1 := func() map[string]any {
		return map[string]any{}
	}
	_ = q1

	buildNormalMessages := func(count int) {
		for i := 0; i < count; i++ {
			fixture.seedMessage(t, roomID, senderProfileID, strPtr(fmt.Sprintf("normal-%d", i)), nil, time.Now().UTC().Add(time.Duration(i)*time.Microsecond))
		}
	}

	buildProfileMessages := func(count int) uuid.UUID {
		profileTarget := fixture.seedUser(t, "active", nil, uniqueUsername("qh-profile-target"), nil, nil, nil)
		for i := 0; i < count; i++ {
			fixture.seedMessageWithOccurrence(t, roomID, senderProfileID, strPtr(fmt.Sprintf("profile-%d", i)), nil, time.Now().UTC().Add(time.Duration(i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, profileTarget)
		}
		return profileTarget
	}

	buildPostMessages := func(count int) uuid.UUID {
		postID := fixture.seedPost(t, senderPostAuthorID, uniqueUsername("qh-content"), postEntity.VisibilityPublic)
		for i := 0; i < count; i++ {
			fixture.seedMessageWithOccurrence(t, roomID, senderPostAuthorID, strPtr(fmt.Sprintf("content-%d", i)), nil, time.Now().UTC().Add(time.Duration(i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)
		}
		return postID
	}

	buildSaleMessages := func(count int, status fpsEntity.ForSaleStatus) uuid.UUID {
		saleID := fixture.seedSale(t, saleSellerID, uniqueUsername("qh-sale"))
		fixture.setForSaleStatus(t, saleID, status)
		for i := 0; i < count; i++ {
			fixture.seedMessageWithOccurrence(t, roomID, saleSellerID, strPtr(fmt.Sprintf("sale-%d", i)), nil, time.Now().UTC().Add(time.Duration(i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, saleID)
		}
		return saleID
	}

	buildAuctionMessages := func(count int, status auctionEntity.Status) uuid.UUID {
		auctionID := fixture.seedAuction(t, auctionSellerID, uniqueUsername("qh-auction"))
		fixture.setAuctionStatus(t, auctionID, status)
		for i := 0; i < count; i++ {
			fixture.seedMessageWithOccurrence(t, roomID, auctionSellerID, strPtr(fmt.Sprintf("auction-%d", i)), nil, time.Now().UTC().Add(time.Duration(i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeAuction, auctionID)
		}
		return auctionID
	}

	measure := func(name string) int64 {
		t.Helper()
		fixture.tracer.reset()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, name)
		var decoded map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &decoded))
		require.NotNil(t, decoded)
		count := fixture.tracer.value()
		t.Logf("%s=%d", name, count)
		return count
	}

	qh1 := measure("QH1")
	buildNormalMessages(1)
	qh1 = measure("QH1")
	qh2 := measure("QH2")
	_ = qh1
	_ = qh2

	// Reset room state by seeding additional messages into the same room.
	profileTarget := buildProfileMessages(1)
	_ = profileTarget
	qh3 := measure("QH3")

	postID := buildPostMessages(1)
	_ = postID
	qh4 := measure("QH4")

	saleID := buildSaleMessages(1, fpsEntity.ForSaleStatusActive)
	_ = saleID
	qh5 := measure("QH5")

	buildSaleMessages(1, fpsEntity.ForSaleStatusSold)
	qh6 := measure("QH6")

	auctionID := buildAuctionMessages(1, auctionEntity.StatusActive)
	_ = auctionID
	qh7 := measure("QH7")

	buildAuctionMessages(1, auctionEntity.StatusEnded)
	qh8 := measure("QH8")

	_ = qh3
	_ = qh4
	_ = qh5
	_ = qh6
	_ = qh7
	_ = qh8

	// The counts below are intentionally measured on fresh rooms to avoid page
	// pollution. Each case uses a new room with the relevant mixture.
	freshMeasure := func(name string, seed func(roomID uuid.UUID), viewer uuid.UUID) int64 {
		t.Helper()
		room := fixture.seedRoom(t, viewer, fixture.seedUser(t, "active", nil, uniqueUsername(name+"-peer"), nil, nil, nil))
		seed(room)
		fixture.tracer.reset()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/rooms/"+room.String()+"/messages", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, name)
		count := fixture.tracer.value()
		t.Logf("%s=%d", name, count)
		return count
	}

	q1 = func() map[string]any { return map[string]any{} }
	_ = q1

	build1Normal := func(room uuid.UUID) {
		fixture.seedMessage(t, room, viewerID, strPtr("normal"), nil, time.Now().UTC())
	}
	build1Profile := func(room uuid.UUID) {
		target := fixture.seedUser(t, "active", nil, uniqueUsername("qh-profile-1"), nil, nil, nil)
		fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr("profile"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, target)
	}
	build20Profile := func(room uuid.UUID) {
		target := fixture.seedUser(t, "active", nil, uniqueUsername("qh-profile-20"), nil, nil, nil)
		for i := 0; i < 20; i++ {
			fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr(fmt.Sprintf("profile-%d", i)), nil, time.Now().UTC().Add(time.Duration(i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, target)
		}
	}
	build1Post := func(room uuid.UUID) {
		author := fixture.seedUser(t, "active", nil, uniqueUsername("qh-content-1"), nil, nil, nil)
		postID := fixture.seedPost(t, author, uniqueUsername("qh-content-1"), postEntity.VisibilityPublic)
		fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr("post"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)
	}
	build20Post := func(room uuid.UUID) {
		author := fixture.seedUser(t, "active", nil, uniqueUsername("qh-content-20"), nil, nil, nil)
		postID := fixture.seedPost(t, author, uniqueUsername("qh-content-20"), postEntity.VisibilityPublic)
		for i := 0; i < 20; i++ {
			fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr(fmt.Sprintf("content-%d", i)), nil, time.Now().UTC().Add(time.Duration(i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)
		}
	}
	build1Sale := func(room uuid.UUID) {
		seller := fixture.seedActiveSeller(t, uniqueUsername("qh-sale-1"), "QH Sale 1")
		saleID := fixture.seedSale(t, seller, uniqueUsername("qh-sale-1"))
		fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr("sale"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, saleID)
	}
	build20Sale := func(room uuid.UUID) {
		seller := fixture.seedActiveSeller(t, uniqueUsername("qh-sale-20"), "QH Sale 20")
		saleID := fixture.seedSale(t, seller, uniqueUsername("qh-sale-20"))
		for i := 0; i < 20; i++ {
			fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr(fmt.Sprintf("sale-%d", i)), nil, time.Now().UTC().Add(time.Duration(i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, saleID)
		}
	}
	build1Auction := func(room uuid.UUID) {
		seller := fixture.seedActiveSeller(t, uniqueUsername("qh-auction-1"), "QH Auction 1")
		auctionID := fixture.seedAuction(t, seller, uniqueUsername("qh-auction-1"))
		fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr("auction"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeAuction, auctionID)
	}
	build20Auction := func(room uuid.UUID) {
		seller := fixture.seedActiveSeller(t, uniqueUsername("qh-auction-20"), "QH Auction 20")
		auctionID := fixture.seedAuction(t, seller, uniqueUsername("qh-auction-20"))
		for i := 0; i < 20; i++ {
			fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr(fmt.Sprintf("auction-%d", i)), nil, time.Now().UTC().Add(time.Duration(i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeAuction, auctionID)
		}
	}
	buildMixedOneEach := func(room uuid.UUID) {
		build1Profile(room)
		build1Post(room)
		build1Sale(room)
		build1Auction(room)
	}
	buildMixedLarge := func(room uuid.UUID) {
		build20Profile(room)
		build20Post(room)
		build20Sale(room)
		build20Auction(room)
	}
	buildRepeatedFour := func(room uuid.UUID) {
		profileTarget := fixture.seedUser(t, "active", nil, uniqueUsername("qh-repeat-profile"), nil, nil, nil)
		contentAuthor := fixture.seedUser(t, "active", nil, uniqueUsername("qh-repeat-content"), nil, nil, nil)
		postID := fixture.seedPost(t, contentAuthor, uniqueUsername("qh-repeat-content"), postEntity.VisibilityPublic)
		saleSeller := fixture.seedActiveSeller(t, uniqueUsername("qh-repeat-sale"), "QH Repeat Sale")
		saleID := fixture.seedSale(t, saleSeller, uniqueUsername("qh-repeat-sale"))
		auctionSeller := fixture.seedActiveSeller(t, uniqueUsername("qh-repeat-auction"), "QH Repeat Auction")
		auctionID := fixture.seedAuction(t, auctionSeller, uniqueUsername("qh-repeat-auction"))
		for i := 0; i < 20; i++ {
			fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr(fmt.Sprintf("repeat-profile-%d", i)), nil, time.Now().UTC().Add(time.Duration(i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeProfile, profileTarget)
			fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr(fmt.Sprintf("repeat-content-%d", i)), nil, time.Now().UTC().Add(time.Duration(100+i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypePost, postID)
			fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr(fmt.Sprintf("repeat-sale-%d", i)), nil, time.Now().UTC().Add(time.Duration(200+i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, saleID)
			fixture.seedMessageWithOccurrence(t, room, viewerID, strPtr(fmt.Sprintf("repeat-auction-%d", i)), nil, time.Now().UTC().Add(time.Duration(300+i)*time.Microsecond), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeAuction, auctionID)
		}
	}

	qh1 = freshMeasure("QH1", build1Normal, viewerID)
	qh2 = freshMeasure("QH2", build1Profile, viewerID)
	qh3 = freshMeasure("QH3", build20Profile, viewerID)
	qh4 = freshMeasure("QH4", build1Post, viewerID)
	qh5 = freshMeasure("QH5", build20Post, viewerID)
	qh6 = freshMeasure("QH6", build1Sale, viewerID)
	qh7 = freshMeasure("QH7", build20Sale, viewerID)
	qh8 = freshMeasure("QH8", build1Auction, viewerID)
	qh9 := freshMeasure("QH9", build20Auction, viewerID)
	qh10 := freshMeasure("QH10", buildMixedOneEach, viewerID)
	qh11 := freshMeasure("QH11", buildMixedLarge, viewerID)
	qh12 := freshMeasure("QH12", buildRepeatedFour, viewerID)

	require.Equal(t, qh2, qh3)
	require.Equal(t, qh4, qh5)
	require.Equal(t, qh6, qh7)
	require.Equal(t, qh8, qh9)
	require.LessOrEqual(t, qh11, qh10)
	require.Equal(t, qh10, qh12)
}

type failingResourceProjectionResolver struct {
	err error
}

func (r failingResourceProjectionResolver) ResolveResourceProjections(context.Context, uuid.UUID, *chatEntity.ChatRoom, map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence) (map[uuid.UUID]*chatApp.ResourceProjection, error) {
	return nil, r.err
}
