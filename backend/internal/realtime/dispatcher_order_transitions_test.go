package realtime

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

func orderPaidPayload(t *testing.T, orderID, buyerID, sellerID uuid.UUID) []byte {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"order_id":          orderID.String(),
		"buyer_id":          buyerID.String(),
		"seller_id":         sellerID.String(),
		"status":            "paid",
		"subtotal":          123456,
		"shipping_total":    7890,
		"commission_amount": 4321,
	})
	if err != nil {
		t.Fatalf("marshal order.paid payload: %v", err)
	}
	return payload
}

func TestDispatcher_OrderPaid_DeliversToBuyerAndSellerOnly(t *testing.T) {
	hub := NewHub(zap.NewNop())
	orderID := uuid.New()
	buyerID := uuid.New()
	sellerID := uuid.New()
	unrelatedID := uuid.New()

	buyerConn := &Connection{ID: "buyer", UserID: buyerID, Send: make(chan []byte, 4), Rooms: map[uuid.UUID]struct{}{}}
	sellerConn := &Connection{ID: "seller", UserID: sellerID, Send: make(chan []byte, 4), Rooms: map[uuid.UUID]struct{}{}}
	unrelatedConn := &Connection{ID: "unrelated", UserID: unrelatedID, Send: make(chan []byte, 4), Rooms: map[uuid.UUID]struct{}{}}
	hub.Register(buyerConn)
	hub.Register(sellerConn)
	hub.Register(unrelatedConn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	eventID := uuid.New()
	payload := orderPaidPayload(t, orderID, buyerID, sellerID)

	if err := dispatcher.Dispatch(context.Background(), eventID, "order.paid", payload); err != nil {
		t.Fatalf("dispatch order.paid: %v", err)
	}

	for name, conn := range map[string]*Connection{"buyer": buyerConn, "seller": sellerConn} {
		var env WSEnvelope
		if err := json.Unmarshal(<-conn.Send, &env); err != nil {
			t.Fatalf("%s frame decode: %v", name, err)
		}
		if env.Type != EventTypeOrderUpdated {
			t.Fatalf("%s type = %q, want %s", name, env.Type, EventTypeOrderUpdated)
		}
		if env.ID != eventID.String() {
			t.Fatalf("%s envelope id = %q, want stable outbox id %q", name, env.ID, eventID)
		}
		if got := env.Data["order_id"]; got != orderID.String() {
			t.Fatalf("%s order_id = %v, want %s", name, got, orderID)
		}
		if got := env.Data["status"]; got != "paid" {
			t.Fatalf("%s status = %v, want paid", name, got)
		}
		if _, leaked := env.Data["buyer_id"]; leaked {
			t.Fatalf("%s frame must not expose buyer_id", name)
		}
		if _, leaked := env.Data["seller_id"]; leaked {
			t.Fatalf("%s frame must not expose seller_id", name)
		}
		if _, leaked := env.Data["subtotal"]; leaked {
			t.Fatalf("%s frame must not expose financial data", name)
		}
	}

	assertNoEnvelope(t, unrelatedConn.Send)
}

func TestDispatcher_OrderPaid_StableEventIDAcrossRetries(t *testing.T) {
	hub := NewHub(zap.NewNop())
	orderID := uuid.New()
	buyerID := uuid.New()
	sellerID := uuid.New()
	buyerConn := &Connection{ID: "buyer", UserID: buyerID, Send: make(chan []byte, 4), Rooms: map[uuid.UUID]struct{}{}}
	hub.Register(buyerConn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	eventID := uuid.New()
	payload := orderPaidPayload(t, orderID, buyerID, sellerID)

	for i := 0; i < 2; i++ {
		if err := dispatcher.Dispatch(context.Background(), eventID, "order.paid", payload); err != nil {
			t.Fatalf("dispatch attempt %d: %v", i, err)
		}
	}

	for i := 0; i < 2; i++ {
		var env WSEnvelope
		if err := json.Unmarshal(<-buyerConn.Send, &env); err != nil {
			t.Fatalf("frame %d decode: %v", i, err)
		}
		if env.ID != eventID.String() {
			t.Fatalf("frame %d id = %q, want %q", i, env.ID, eventID)
		}
	}
}

func orderShippedPayload(t *testing.T, orderID, buyerID, sellerID uuid.UUID) []byte {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"order_id":             orderID.String(),
		"buyer_id":             buyerID.String(),
		"seller_id":            sellerID.String(),
		"status":               "shipped",
		"tracking_number":      "JNE-SECRET-123",
		"shipping_proof_media": "s3://private/proof.jpg",
		"subtotal":             123456,
	})
	if err != nil {
		t.Fatalf("marshal order.shipped payload: %v", err)
	}
	return payload
}

func TestDispatcher_OrderShipped_DeliversToBuyerAndSellerOnly(t *testing.T) {
	hub := NewHub(zap.NewNop())
	orderID := uuid.New()
	buyerID := uuid.New()
	sellerID := uuid.New()
	unrelatedID := uuid.New()

	buyerConn := &Connection{ID: "buyer", UserID: buyerID, Send: make(chan []byte, 4), Rooms: map[uuid.UUID]struct{}{}}
	sellerConn := &Connection{ID: "seller", UserID: sellerID, Send: make(chan []byte, 4), Rooms: map[uuid.UUID]struct{}{}}
	unrelatedConn := &Connection{ID: "unrelated", UserID: unrelatedID, Send: make(chan []byte, 4), Rooms: map[uuid.UUID]struct{}{}}
	hub.Register(buyerConn)
	hub.Register(sellerConn)
	hub.Register(unrelatedConn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	eventID := uuid.New()
	payload := orderShippedPayload(t, orderID, buyerID, sellerID)

	if err := dispatcher.Dispatch(context.Background(), eventID, "order.shipped", payload); err != nil {
		t.Fatalf("dispatch order.shipped: %v", err)
	}

	for name, conn := range map[string]*Connection{"buyer": buyerConn, "seller": sellerConn} {
		var env WSEnvelope
		if err := json.Unmarshal(<-conn.Send, &env); err != nil {
			t.Fatalf("%s frame decode: %v", name, err)
		}
		if env.Type != EventTypeOrderUpdated {
			t.Fatalf("%s type = %q, want %s", name, env.Type, EventTypeOrderUpdated)
		}
		if env.ID != eventID.String() {
			t.Fatalf("%s envelope id = %q, want stable outbox id %q", name, env.ID, eventID)
		}
		if got := env.Data["order_id"]; got != orderID.String() {
			t.Fatalf("%s order_id = %v, want %s", name, got, orderID)
		}
		if got := env.Data["status"]; got != "shipped" {
			t.Fatalf("%s status = %v, want shipped", name, got)
		}
		for _, private := range []string{
			"buyer_id", "seller_id", "subtotal", "tracking_number", "shipping_proof_media",
		} {
			if _, leaked := env.Data[private]; leaked {
				t.Fatalf("%s frame must not expose %s", name, private)
			}
		}
	}

	assertNoEnvelope(t, unrelatedConn.Send)
}

func orderCompletedPayload(t *testing.T, orderID, buyerID, sellerID uuid.UUID) []byte {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"order_id":          orderID.String(),
		"buyer_id":          buyerID.String(),
		"seller_id":         sellerID.String(),
		"status":            "completed",
		"subtotal":          123456,
		"commission_amount": 4321,
		"gross":             123456,
		"seller_net":        119135,
	})
	if err != nil {
		t.Fatalf("marshal order.completed payload: %v", err)
	}
	return payload
}

func TestDispatcher_OrderCompleted_DeliversToBuyerAndSellerOnly(t *testing.T) {
	hub := NewHub(zap.NewNop())
	orderID := uuid.New()
	buyerID := uuid.New()
	sellerID := uuid.New()
	unrelatedID := uuid.New()

	buyerConn := &Connection{ID: "buyer", UserID: buyerID, Send: make(chan []byte, 4), Rooms: map[uuid.UUID]struct{}{}}
	sellerConn := &Connection{ID: "seller", UserID: sellerID, Send: make(chan []byte, 4), Rooms: map[uuid.UUID]struct{}{}}
	unrelatedConn := &Connection{ID: "unrelated", UserID: unrelatedID, Send: make(chan []byte, 4), Rooms: map[uuid.UUID]struct{}{}}
	hub.Register(buyerConn)
	hub.Register(sellerConn)
	hub.Register(unrelatedConn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	eventID := uuid.New()
	payload := orderCompletedPayload(t, orderID, buyerID, sellerID)

	if err := dispatcher.Dispatch(context.Background(), eventID, "order.completed", payload); err != nil {
		t.Fatalf("dispatch order.completed: %v", err)
	}

	for name, conn := range map[string]*Connection{"buyer": buyerConn, "seller": sellerConn} {
		var env WSEnvelope
		if err := json.Unmarshal(<-conn.Send, &env); err != nil {
			t.Fatalf("%s frame decode: %v", name, err)
		}
		if env.Type != EventTypeOrderUpdated {
			t.Fatalf("%s type = %q, want %s", name, env.Type, EventTypeOrderUpdated)
		}
		if env.ID != eventID.String() {
			t.Fatalf("%s envelope id = %q, want stable outbox id %q", name, env.ID, eventID)
		}
		if got := env.Data["order_id"]; got != orderID.String() {
			t.Fatalf("%s order_id = %v, want %s", name, got, orderID)
		}
		if got := env.Data["status"]; got != "completed" {
			t.Fatalf("%s status = %v, want completed", name, got)
		}
		for _, private := range []string{
			"buyer_id", "seller_id", "subtotal", "commission_amount",
			"gross", "seller_net",
		} {
			if _, leaked := env.Data[private]; leaked {
				t.Fatalf("%s frame must not expose %s", name, private)
			}
		}
	}

	assertNoEnvelope(t, unrelatedConn.Send)
}

// TestDispatcher_OrderCancelled_MapsToSingleOrderUpdatedFrame proves a
// non-payment lifecycle event uses the SAME outbound contract: the business
// event name never reaches the client.
func TestDispatcher_OrderCancelled_MapsToSingleOrderUpdatedFrame(t *testing.T) {
	hub := NewHub(zap.NewNop())
	orderID := uuid.New()
	buyerID := uuid.New()
	sellerID := uuid.New()

	buyerConn := &Connection{ID: "buyer", UserID: buyerID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	sellerConn := &Connection{ID: "seller", UserID: sellerID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	hub.Register(buyerConn)
	hub.Register(sellerConn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	payload, err := json.Marshal(map[string]any{
		"order_id":  orderID.String(),
		"buyer_id":  buyerID.String(),
		"seller_id": sellerID.String(),
		"status":    "cancelled",
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	if err := dispatcher.Dispatch(context.Background(), uuid.New(), "order.cancelled", payload); err != nil {
		t.Fatalf("dispatch order.cancelled: %v", err)
	}

	for name, conn := range map[string]*Connection{"buyer": buyerConn, "seller": sellerConn} {
		var env WSEnvelope
		if err := json.Unmarshal(<-conn.Send, &env); err != nil {
			t.Fatalf("%s frame decode: %v", name, err)
		}
		if env.Type != EventTypeOrderUpdated {
			t.Fatalf("%s type = %q, want %s", name, env.Type, EventTypeOrderUpdated)
		}
		if got := env.Data["status"]; got != "cancelled" {
			t.Fatalf("%s status = %v, want cancelled", name, got)
		}
	}
}

func TestDispatcher_OrderShipped_MissingRecipientFailsClosed(t *testing.T) {
	hub := NewHub(zap.NewNop())
	orderID := uuid.New()
	buyerID := uuid.New()
	conn := &Connection{ID: "buyer", UserID: buyerID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	hub.Register(conn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	payload, err := json.Marshal(map[string]any{
		"order_id": orderID.String(),
		"buyer_id": buyerID.String(),
		// seller_id intentionally missing
		"status": "shipped",
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	if err := dispatcher.Dispatch(context.Background(), uuid.New(), "order.shipped", payload); err == nil {
		t.Fatal("order.shipped without seller_id must fail closed")
	}
	assertNoEnvelope(t, conn.Send)
}

func TestDispatcher_OrderPaid_MissingRecipientFailsClosed(t *testing.T) {
	hub := NewHub(zap.NewNop())
	orderID := uuid.New()
	buyerID := uuid.New()
	conn := &Connection{ID: "buyer", UserID: buyerID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	hub.Register(conn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	payload, err := json.Marshal(map[string]any{
		"order_id": orderID.String(),
		"buyer_id": buyerID.String(),
		// seller_id intentionally missing
		"status": "paid",
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	if err := dispatcher.Dispatch(context.Background(), uuid.New(), "order.paid", payload); err == nil {
		t.Fatal("order.paid without seller_id must fail closed")
	}
	assertNoEnvelope(t, conn.Send)
}
