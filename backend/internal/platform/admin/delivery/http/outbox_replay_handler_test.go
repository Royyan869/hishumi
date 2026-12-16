package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	outboxApp "github.com/hishumi/backend/internal/platform/outbox/application"
)

type mockOutboxDeadLetterManager struct {
	records []outboxApp.DeadLetterEvent
	total   int
	replay  *outboxApp.DeadLetterEvent
	err     error
}

func (m *mockOutboxDeadLetterManager) ListDeadLetters(context.Context, int, int) ([]outboxApp.DeadLetterEvent, int, error) {
	return m.records, m.total, m.err
}

func (m *mockOutboxDeadLetterManager) ReplayDeadLetter(context.Context, uuid.UUID, uuid.UUID) (*outboxApp.DeadLetterEvent, error) {
	return m.replay, m.err
}

func TestStep7F_GetOutboxDeadLetters_ReturnsPayloadFreeRows(t *testing.T) {
	deadLetterAt := time.Now().UTC()
	record := outboxApp.DeadLetterEvent{
		ID:             uuid.New(),
		AggregateType:  "for_sale",
		AggregateID:    uuid.New(),
		EventType:      "for_sale.withdrawn",
		RetryCount:     5,
		IdempotencyKey: "for_sale.withdrawn." + uuid.NewString() + ".1",
		LastError:      "negotiation closure failed",
		DeadLetterAt:   &deadLetterAt,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}
	handler := NewAdminHandler(nil, &mockAuditLogger{}, nil, nil)
	handler.SetOutboxDeadLetterManager(&mockOutboxDeadLetterManager{
		records: []outboxApp.DeadLetterEvent{record},
		total:   1,
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/outbox/dead-letters", nil)
	setAdminContext(c, uuid.New())

	handler.GetOutboxDeadLetters(c)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200 body=%s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	data := resp["data"].(map[string]interface{})
	rows := data["dead_letters"].([]interface{})
	if len(rows) != 1 {
		t.Fatalf("dead_letters=%d want 1", len(rows))
	}
	row := rows[0].(map[string]interface{})
	if row["id"] != record.ID.String() {
		t.Errorf("id=%v want %s", row["id"], record.ID)
	}
	if _, leaked := row["payload"]; leaked {
		t.Fatal("payload must never be exposed by the operator list")
	}
	if row["last_error"] != record.LastError {
		t.Errorf("last_error=%v want %q", row["last_error"], record.LastError)
	}
}

func TestStep7F_ReplayOutboxDeadLetter_ReturnsPendingIdentity(t *testing.T) {
	id := uuid.New()
	handler := NewAdminHandler(nil, &mockAuditLogger{}, nil, nil)
	handler.SetOutboxDeadLetterManager(&mockOutboxDeadLetterManager{
		replay: &outboxApp.DeadLetterEvent{
			ID:             id,
			EventType:      "for_sale.sold",
			IdempotencyKey: "for_sale.sold." + uuid.NewString() + ".2",
		},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/outbox/dead-letters/"+id.String()+"/replay", nil)
	c.Params = gin.Params{{Key: "id", Value: id.String()}}
	setAdminContext(c, uuid.New())

	handler.ReplayOutboxDeadLetter(c)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200 body=%s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	data := resp["data"].(map[string]interface{})
	if data["status"] != "pending" {
		t.Fatalf("status=%v want pending", data["status"])
	}
	if data["id"] != id.String() {
		t.Fatalf("id=%v want %s", data["id"], id)
	}
}

func TestStep7F_ReplayOutboxDeadLetter_NonDeadLetterIsConflict(t *testing.T) {
	handler := NewAdminHandler(nil, &mockAuditLogger{}, nil, nil)
	handler.SetOutboxDeadLetterManager(&mockOutboxDeadLetterManager{
		err: outboxApp.ErrDeadLetterNotReplayable,
	})

	id := uuid.New()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/outbox/dead-letters/"+id.String()+"/replay", nil)
	c.Params = gin.Params{{Key: "id", Value: id.String()}}
	setAdminContext(c, uuid.New())

	handler.ReplayOutboxDeadLetter(c)
	if w.Code != http.StatusConflict {
		t.Fatalf("status=%d want 409 body=%s", w.Code, w.Body.String())
	}
}

func TestStep7F_ReplayOutboxDeadLetter_NotFound(t *testing.T) {
	handler := NewAdminHandler(nil, &mockAuditLogger{}, nil, nil)
	handler.SetOutboxDeadLetterManager(&mockOutboxDeadLetterManager{
		err: outboxApp.ErrDeadLetterNotFound,
	})

	id := uuid.New()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/outbox/dead-letters/"+id.String()+"/replay", nil)
	c.Params = gin.Params{{Key: "id", Value: id.String()}}
	setAdminContext(c, uuid.New())

	handler.ReplayOutboxDeadLetter(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status=%d want 404 body=%s", w.Code, w.Body.String())
	}
}
