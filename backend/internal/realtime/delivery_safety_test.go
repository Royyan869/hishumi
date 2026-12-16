package realtime

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// These tests lock the Phase 2A delivery invariant: a connection close racing a
// broadcast (user-targeted, room-targeted, or presence-style TrySend) must never
// panic, and a full buffer must terminate the socket rather than orphaning it.

func newSafetyConn(hub *Hub, userID uuid.UUID, capacity int) *Connection {
	return &Connection{
		ID:     uuid.NewString(),
		UserID: userID,
		Send:   make(chan []byte, capacity),
		Rooms:  make(map[uuid.UUID]struct{}),
		hub:    hub,
		log:    zap.NewNop(),
	}
}

func TestConnection_TrySendVsClose_NoPanic(t *testing.T) {
	conn := newSafetyConn(nil, uuid.New(), 4)
	var wg sync.WaitGroup

	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 5000; i++ {
			conn.TrySend([]byte(`{"type":"test"}`))
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			conn.Close()
		}
	}()
	wg.Wait()

	if !conn.IsClosed() {
		t.Fatal("connection must be closed")
	}
	if conn.TrySend([]byte(`{"type":"after"}`)) {
		t.Fatal("TrySend after close must return false")
	}
}

func TestHub_BroadcastToUserVsClose_NoPanic(t *testing.T) {
	hub := NewHub(zap.NewNop())
	userID := uuid.New()
	conn := newSafetyConn(hub, userID, 1)
	hub.Register(conn)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			hub.BroadcastToUserFiltered(userID, []byte(`{"type":"user"}`), nil)
		}
	}()
	go func() {
		defer wg.Done()
		time.Sleep(time.Millisecond)
		conn.Close()
	}()
	wg.Wait()

	if hub.GetConnectionCount() != 0 {
		t.Fatalf("closed connection must be unregistered, count=%d", hub.GetConnectionCount())
	}
}

func TestHub_BroadcastToRoomVsClose_NoPanic(t *testing.T) {
	hub := NewHub(zap.NewNop())
	userID := uuid.New()
	roomID := uuid.New()
	conn := newSafetyConn(hub, userID, 1)
	hub.Register(conn)
	hub.Subscribe(conn, roomID)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			hub.BroadcastToRoomFiltered(roomID, []byte(`{"type":"room"}`), nil)
		}
	}()
	go func() {
		defer wg.Done()
		time.Sleep(time.Millisecond)
		conn.Close()
	}()
	wg.Wait()

	if hub.GetRoomCount() != 0 {
		t.Fatalf("closed connection must be removed from rooms, count=%d", hub.GetRoomCount())
	}
}

func TestHub_SlowClient_IsActuallyClosed(t *testing.T) {
	hub := NewHub(zap.NewNop())
	userID := uuid.New()
	conn := newSafetyConn(hub, userID, 1)
	// Fill the only buffer slot so the next delivery is a slow-client event.
	conn.Send <- []byte(`{"type":"prefilled"}`)
	hub.Register(conn)

	hub.BroadcastToUserFiltered(userID, []byte(`{"type":"overflow"}`), nil)

	if !conn.IsClosed() {
		t.Fatal("slow client must be closed, not merely unregistered")
	}
	if hub.GetConnectionCount() != 0 {
		t.Fatalf("slow client must leave the hub, count=%d", hub.GetConnectionCount())
	}
}

func TestHub_EvictSession_OnlyMatchingSession(t *testing.T) {
	hub := NewHub(zap.NewNop())
	userID := uuid.New()
	sessionA := uuid.New()
	sessionB := uuid.New()

	connA := newSafetyConn(hub, userID, 1)
	connA.SessionID = sessionA
	connB := newSafetyConn(hub, userID, 1)
	connB.SessionID = sessionB
	hub.Register(connA)
	hub.Register(connB)

	hub.EvictSession(userID, sessionA)

	if !connA.IsClosed() {
		t.Fatal("matching session connection must be evicted")
	}
	if connB.IsClosed() {
		t.Fatal("unrelated session must remain connected")
	}
}

func TestHub_EvictFamily_OnlyMatchingFamily(t *testing.T) {
	hub := NewHub(zap.NewNop())
	userID := uuid.New()
	familyA := uuid.New()
	familyB := uuid.New()

	connA := newSafetyConn(hub, userID, 1)
	connA.FamilyID = familyA
	connB := newSafetyConn(hub, userID, 1)
	connB.FamilyID = familyB
	otherUser := newSafetyConn(hub, uuid.New(), 1)
	otherUser.FamilyID = familyA
	hub.Register(connA)
	hub.Register(connB)
	hub.Register(otherUser)

	hub.EvictFamily(userID, familyA)

	if !connA.IsClosed() {
		t.Fatal("matching family connection must be evicted")
	}
	if connB.IsClosed() {
		t.Fatal("unrelated family must remain connected")
	}
	if otherUser.IsClosed() {
		t.Fatal("same family id on another user must remain connected")
	}
}

func TestHub_EvictUser_AllDevices(t *testing.T) {
	hub := NewHub(zap.NewNop())
	userID := uuid.New()
	connA := newSafetyConn(hub, userID, 1)
	connB := newSafetyConn(hub, userID, 1)
	other := newSafetyConn(hub, uuid.New(), 1)
	hub.Register(connA)
	hub.Register(connB)
	hub.Register(other)

	hub.EvictUser(userID)

	if !connA.IsClosed() || !connB.IsClosed() {
		t.Fatal("all user connections must be evicted")
	}
	if other.IsClosed() {
		t.Fatal("unrelated user must remain connected")
	}
}

func TestConnection_WritePump_ClosesOnAccessTokenExpiry(t *testing.T) {
	hub := NewHub(zap.NewNop())
	conn := NewConnection(uuid.New(), nil, hub, nil, nil, zap.NewNop(), nil)
	conn.AccessExpiresAt = time.Now().Add(20 * time.Millisecond)
	hub.Register(conn)

	go conn.WritePump()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if conn.IsClosed() {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !conn.IsClosed() {
		t.Fatal("connection must close when its access token expires")
	}
	if hub.GetConnectionCount() != 0 {
		t.Fatalf("expired connection must be unregistered, count=%d", hub.GetConnectionCount())
	}
}

func TestDispatcher_StableEnvelopeIDAcrossRetries(t *testing.T) {
	hub := NewHub(zap.NewNop())
	userID := uuid.New()
	conn := newSafetyConn(hub, userID, 8)
	hub.Register(conn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	eventID := uuid.New()
	payload, err := json.Marshal(map[string]any{
		"recipient_id":    userID.String(),
		"notification_id": uuid.NewString(),
		"type":            "chat_message",
		"unread_count":    1,
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	for i := 0; i < 2; i++ {
		if err := dispatcher.Dispatch(context.Background(), eventID, EventTypeNotificationCreated, payload); err != nil {
			t.Fatalf("dispatch %d: %v", i, err)
		}
	}

	first := decodeEnvelope(t, <-conn.Send)
	second := decodeEnvelope(t, <-conn.Send)
	if first.ID != eventID.String() || second.ID != eventID.String() {
		t.Fatalf("retry envelope ids = %q/%q, want stable %q", first.ID, second.ID, eventID)
	}

	otherID := uuid.New()
	if err := dispatcher.Dispatch(context.Background(), otherID, EventTypeNotificationCreated, payload); err != nil {
		t.Fatalf("dispatch other: %v", err)
	}
	third := decodeEnvelope(t, <-conn.Send)
	if third.ID != otherID.String() {
		t.Fatalf("different outbox row id = %q, want %q", third.ID, otherID)
	}
	if third.ID == first.ID {
		t.Fatal("different outbox rows must not share an envelope id")
	}
}
