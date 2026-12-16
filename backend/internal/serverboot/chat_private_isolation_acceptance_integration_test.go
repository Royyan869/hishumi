//go:build integration

package serverboot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	fpsRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

func seedNonDirectRoom(t *testing.T, f *chatProjectionHTTPFixture, a, b uuid.UUID, typ chatEntity.RoomType) uuid.UUID {
	t.Helper()
	if a.String() > b.String() {
		a, b = b, a
	}
	id := uuid.New()
	_, err := f.appDB.Pool().Exec(context.Background(), `INSERT INTO chat_rooms
        (id, room_type, participant_a, participant_b, created_at, updated_at, last_message_at)
        VALUES ($1,$2,$3,$4,$5,$5,$5)`, id, typ.String(), a, b, time.Now().UTC())
	require.NoError(t, err)
	return id
}

func rawContains(v any, marker string) bool {
	switch x := v.(type) {
	case string:
		return strings.Contains(x, marker)
	case map[string]any:
		for _, child := range x {
			if rawContains(child, marker) {
				return true
			}
		}
	case []any:
		for _, child := range x {
			if rawContains(child, marker) {
				return true
			}
		}
	}
	return false
}

func privateAcceptanceSale(t *testing.T, f *chatProjectionHTTPFixture, seller, buyer uuid.UUID, marker string) uuid.UUID {
	id := f.seedSale(t, seller, marker)
	f.setForSaleRecipient(t, id, buyer)
	return id
}

func projectedMessage(t *testing.T, f *chatProjectionHTTPFixture, viewer, room uuid.UUID) map[string]any {
	t.Helper()
	status, resp := f.doJSON(t, f.routerFor(viewer), http.MethodGet, "/api/v1/chat/rooms/"+room.String()+"/messages", nil)
	require.Equal(t, http.StatusOK, status)
	msgs := messageDataFromHTTPResponse(t, resp)
	require.NotEmpty(t, msgs)
	return msgs[0]
}

func TestChatPrivateIsolationPostgresReadMatrix(t *testing.T) {
	f := newChatProjectionHTTPFixture(t)
	seller := f.seedActiveSeller(t, uniqueUsername("iso-seller"), "Isolation Farm")
	recipient := f.seedUser(t, "active", nil, uniqueUsername("iso-recipient"), nil, nil, nil)
	outsider := f.seedUser(t, "active", nil, uniqueUsername("iso-outsider"), nil, nil, nil)
	sale := privateAcceptanceSale(t, f, seller, recipient, uniqueUsername("private-isolation"))

	origin := f.seedRoom(t, seller, recipient)
	directOther := f.seedRoom(t, seller, outsider)
	nonDirect := seedNonDirectRoom(t, f, seller, recipient, chatEntity.RoomTypeNegotiation)
	originMsg := f.seedMessageWithOccurrence(t, origin, seller, strPtr("origin"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, sale)
	otherMsg := f.seedMessageWithOccurrence(t, directOther, seller, strPtr("other"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, sale)
	groupMsg := f.seedMessageWithOccurrence(t, nonDirect, seller, strPtr("negotiation"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, sale)

	for _, viewer := range []uuid.UUID{seller, recipient} {
		p := projectedMessage(t, f, viewer, origin)
		require.Equal(t, "LIVE", mustProjectionMap(t, p)["state"])
	}
	for _, tc := range []struct{ viewer, room, msg uuid.UUID }{{seller, directOther, otherMsg}, {seller, nonDirect, groupMsg}, {recipient, nonDirect, groupMsg}} {
		p := projectedMessage(t, f, tc.viewer, tc.room)
		require.Equal(t, "TOMBSTONE", mustProjectionMap(t, p)["state"])
		require.Equal(t, tc.msg.String(), p["id"])
	}
	// The same persisted legacy occurrence is exercised through reload and cursor pagination.
	p := projectedMessage(t, f, seller, origin)
	require.Equal(t, originMsg.String(), p["id"])
	status, roomResp := f.doJSON(t, f.routerFor(seller), http.MethodGet, "/api/v1/chat/rooms/"+origin.String(), nil)
	require.Equal(t, http.StatusOK, status)
	require.NotNil(t, roomResp)
	status, listResp := f.doJSON(t, f.routerFor(seller), http.MethodGet, "/api/v1/chat/rooms/", nil)
	require.Equal(t, http.StatusOK, status)
	require.NotNil(t, listResp)
}

func TestChatPrivateIsolationPublicAndRawJSONNoLeak(t *testing.T) {
	f := newChatProjectionHTTPFixture(t)
	seller := f.seedActiveSeller(t, uniqueUsername("raw-seller"), "Raw Farm")
	recipient := f.seedUser(t, "active", nil, uniqueUsername("raw-recipient"), nil, nil, nil)
	marker := "UNIQUE_PRIVATE_MARKER_" + uuid.NewString()
	sale := privateAcceptanceSale(t, f, seller, recipient, marker)
	outsider := f.seedUser(t, "active", nil, uniqueUsername("raw-outsider"), nil, nil, nil)
	direct := f.seedRoom(t, seller, outsider)
	negotiation := seedNonDirectRoom(t, f, seller, recipient, chatEntity.RoomTypeNegotiation)
	f.seedMessageWithOccurrence(t, direct, seller, strPtr("invalid-direct"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, sale)
	f.seedMessageWithOccurrence(t, negotiation, seller, strPtr("invalid-group"), nil, time.Now().UTC(), chatEntity.ResourceOccurrenceOperationShareToChat, chatEntity.ResourceOccurrenceResourceTypeForSale, sale)
	for _, room := range []uuid.UUID{direct, negotiation} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/rooms/"+room.String()+"/messages", nil)
		w := httptest.NewRecorder()
		f.routerFor(seller).ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var decoded any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &decoded))
		require.False(t, rawContains(decoded, marker), "private product marker leaked: %s", w.Body.String())
		messages := messageDataFromHTTPResponse(t, decoded.(map[string]any))
		require.Len(t, messages, 1)
		require.Contains(t, messages[0], "resource_projection")
		requireProjectionIsTombstone(t, messages[0], "for_sale")
	}
}

func TestChatPrivateIsolationWriteRollbackAndPublish(t *testing.T) {
	f := newChatProjectionHTTPFixture(t)
	seller := f.seedActiveSeller(t, uniqueUsername("write-seller"), "Write Farm")
	recipient := f.seedUser(t, "active", nil, uniqueUsername("write-recipient"), nil, nil, nil)
	outsider := f.seedUser(t, "active", nil, uniqueUsername("write-outsider"), nil, nil, nil)
	badRoom := f.seedRoom(t, seller, outsider)
	group := seedNonDirectRoom(t, f, seller, recipient, chatEntity.RoomTypeNegotiation)
	sale := privateAcceptanceSale(t, f, seller, recipient, uniqueUsername("write-private"))
	body := "write"
	for _, room := range []uuid.UUID{badRoom, group} {
		_, err := f.service.SendMessage(context.Background(), room, seller, chatEntity.MessageTypeText, &body, map[string]any{"type": "for_sale", "data": map[string]any{"for_sale_id": sale.String()}}, uuid.NewString())
		require.Error(t, err)
		_, err = f.service.SendMessageWithResourceOccurrence(context.Background(), room, seller, chatEntity.MessageTypeText, &body, nil, uuid.NewString(), nil, &chatEntity.ResourceOccurrenceIdentity{Operation: chatEntity.ResourceOccurrenceOperationShareToChat, ResourceType: chatEntity.ResourceOccurrenceResourceTypeForSale, ResourceID: sale})
		require.Error(t, err)
		var messages, occurrences int
		require.NoError(t, f.appDB.Pool().QueryRow(context.Background(), `SELECT count(*) FROM chat_messages WHERE room_id=$1`, room).Scan(&messages))
		require.NoError(t, f.appDB.Pool().QueryRow(context.Background(), `SELECT count(*) FROM chat_message_resource_occurrences o JOIN chat_messages m ON m.id=o.message_id WHERE m.room_id=$1`, room).Scan(&occurrences))
		require.Zero(t, messages)
		require.Zero(t, occurrences)
	}
	origin := f.seedRoom(t, seller, recipient)
	msg, err := f.service.SendMessageWithResourceOccurrence(context.Background(), origin, seller, chatEntity.MessageTypeText, &body, nil, uuid.NewString(), nil, &chatEntity.ResourceOccurrenceIdentity{Operation: chatEntity.ResourceOccurrenceOperationShareToChat, ResourceType: chatEntity.ResourceOccurrenceResourceTypeForSale, ResourceID: sale})
	require.NoError(t, err)
	var count int
	require.NoError(t, f.appDB.Pool().QueryRow(context.Background(), `SELECT count(*) FROM chat_message_resource_occurrences WHERE message_id=$1`, msg.ID).Scan(&count))
	require.Equal(t, 1, count)
	repo := fpsRepo.NewForSaleRepository()
	var occurrenceID uuid.UUID
	require.NoError(t, f.appDB.Pool().QueryRow(context.Background(), `SELECT message_id FROM chat_message_resource_occurrences WHERE message_id=$1`, msg.ID).Scan(&occurrenceID))
	require.Equal(t, msg.ID, occurrenceID)
	require.NoError(t, f.appDB.WithTx(context.Background(), func(tx db.Tx) error {
		saleEntity, err := repo.GetByID(context.Background(), tx, sale)
		if err != nil {
			return err
		}
		if err = saleEntity.Publish(); err != nil {
			return err
		}
		return repo.Publish(context.Background(), tx, saleEntity)
	}))
	require.Equal(t, sale, func() uuid.UUID {
		var id uuid.UUID
		require.NoError(t, f.appDB.Pool().QueryRow(context.Background(), `SELECT id FROM for_sales WHERE id=$1`, sale).Scan(&id))
		return id
	}())
	require.Equal(t, "LIVE", mustProjectionMap(t, projectedMessage(t, f, seller, origin))["state"])
	require.NoError(t, f.appDB.Pool().QueryRow(context.Background(), `SELECT count(*) FROM chat_message_resource_occurrences WHERE message_id=$1`, msg.ID).Scan(&count))
	require.Equal(t, 1, count)
}

func TestChatPrivateIsolationLegacyReferencePreviewDoesNotLeak(t *testing.T) {
	f := newChatProjectionHTTPFixture(t)
	seller := f.seedActiveSeller(t, uniqueUsername("legacy-seller"), "Legacy Farm")
	recipient := f.seedUser(t, "active", nil, uniqueUsername("legacy-recipient"), nil, nil, nil)
	outsider := f.seedUser(t, "active", nil, uniqueUsername("legacy-outsider"), nil, nil, nil)
	titleMarker := "LEGACY_PRIVATE_TITLE_" + uuid.NewString()
	imageMarker := "https://private.invalid/" + uuid.NewString() + ".jpg"
	sale := privateAcceptanceSale(t, f, seller, recipient, titleMarker)
	room := f.seedRoom(t, seller, outsider)
	attachment, err := json.Marshal(map[string]any{
		"type": "reference",
		"data": map[string]any{
			"target_type": "for_sale",
			"target_id":   sale.String(),
			"preview": map[string]any{
				"title":       titleMarker,
				"imageUrl":    imageMarker,
				"isAvailable": true,
			},
		},
	})
	require.NoError(t, err)
	f.seedMessage(t, room, seller, strPtr("historical reference"), attachment, time.Now().UTC())
	legacyForSale, err := json.Marshal(map[string]any{
		"type": "for_sale",
		"data": map[string]any{
			"for_sale_id": sale.String(),
			"title":       titleMarker,
			"image_url":   imageMarker,
			"price":       334567,
		},
	})
	require.NoError(t, err)
	f.seedMessage(t, room, seller, strPtr("historical legacy for-sale attachment"), legacyForSale, time.Now().UTC().Add(time.Millisecond))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/rooms/"+room.String()+"/messages", nil)
	w := httptest.NewRecorder()
	f.routerFor(outsider).ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
	require.False(t, rawContains(payload, titleMarker), "legacy preview title leaked")
	require.False(t, rawContains(payload, imageMarker), "legacy preview image leaked")
	messages := messageDataFromHTTPResponse(t, payload)
	require.Len(t, messages, 2)
	for _, msg := range messages {
		requireProjectionIsTombstone(t, msg, "for_sale")
		legacyAttachment := msg["attachment_json"].(map[string]any)
		require.Equal(t, "reference", legacyAttachment["type"])
		legacyData := legacyAttachment["data"].(map[string]any)
		require.Equal(t, "for_sale", legacyData["target_type"])
		require.Equal(t, sale.String(), legacyData["target_id"])
		require.NotContains(t, legacyData, "preview")
		require.Len(t, legacyData, 2, "legacy attachment contains identity only")
	}
}
