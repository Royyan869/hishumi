package outbox

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRegistryValidation(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(Definition{Name: "demo.created", Owner: "demo", Versions: []int{1, 2}}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := reg.Register(Definition{Name: "demo.retired", Owner: "demo", Status: EventRetired}); err != nil {
		t.Fatalf("register retired: %v", err)
	}

	base := func() Envelope {
		return Envelope{
			EventType:      "demo.created",
			Producer:       "demo",
			AggregateID:    uuid.New(),
			Payload:        map[string]any{"id": uuid.NewString()},
			IdempotencyKey: "demo.created.key",
			OccurredAt:     time.Now().UTC(),
		}
	}

	t.Run("normalizes defaults", func(t *testing.T) {
		env := base()
		env.EventVersion = 0
		env.Producer = ""
		env.AggregateType = ""
		got, payload, err := reg.Validate(env)
		if err != nil {
			t.Fatalf("validate: %v", err)
		}
		if got.EventVersion != 2 {
			t.Fatalf("version = %d, want latest 2", got.EventVersion)
		}
		if got.Producer != "demo" || got.AggregateType != "demo" {
			t.Fatalf("producer/aggregate = %q/%q", got.Producer, got.AggregateType)
		}
		if got.ID == uuid.Nil {
			t.Fatal("event ID must be assigned")
		}
		if _, err := MarshalPayload(payload); err != nil {
			t.Fatalf("payload not marshalable: %v", err)
		}
	})

	cases := []struct {
		name   string
		mutate func(*Envelope)
	}{
		{"unknown event type", func(e *Envelope) { e.EventType = "demo.unknown" }},
		{"retired event type", func(e *Envelope) { e.EventType = "demo.retired" }},
		{"unsupported version", func(e *Envelope) { e.EventVersion = 9 }},
		{"producer mismatch", func(e *Envelope) { e.Producer = "other" }},
		{"missing idempotency key", func(e *Envelope) { e.IdempotencyKey = " " }},
		{"missing payload", func(e *Envelope) { e.Payload = nil }},
		{"non-object payload", func(e *Envelope) { e.Payload = []any{1, 2} }},
		{"password field", func(e *Envelope) { e.Payload = map[string]any{"password": "secret"} }},
		{"token field", func(e *Envelope) { e.Payload = map[string]any{"access_token": "abc"} }},
		{"nik field", func(e *Envelope) { e.Payload = map[string]any{"nik": "123"} }},
		{"bank account number field", func(e *Envelope) { e.Payload = map[string]any{"bank_account_number": "1234567890"} }},
		{"nik literal in text", func(e *Envelope) { e.Payload = map[string]any{"note": "NIK 1234567890123456"} }},
		{"jwt literal in text", func(e *Envelope) {
			e.Payload = map[string]any{"note": "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3OCJ9.signature"}
		}},
		{"bad correlation id", func(e *Envelope) { e.CorrelationID = "1234567890123456" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := base()
			tc.mutate(&env)
			if _, _, err := reg.Validate(env); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}

	t.Run("explicit reference fields are allowed", func(t *testing.T) {
		env := base()
		env.Payload = map[string]any{
			"bank_account_id":    uuid.NewString(),
			"pricing_token_id":   uuid.NewString(),
			"withdrawal_id":      uuid.NewString(),
			"shipping_total":     12000,
			"idempotency_key_id": uuid.NewString(),
		}
		if _, _, err := reg.Validate(env); err != nil {
			t.Fatalf("safe reference payload rejected: %v", err)
		}
	})

	t.Run("custom payload validator runs", func(t *testing.T) {
		r := NewRegistry()
		r.MustRegister(Definition{
			Name:  "demo.custom",
			Owner: "demo",
			ValidatePayload: func(payload json.RawMessage) error {
				var obj map[string]any
				if err := json.Unmarshal(payload, &obj); err != nil {
					return err
				}
				if _, ok := obj["order_id"]; !ok {
					return errMissingField
				}
				return nil
			},
		})
		env := Envelope{EventType: "demo.custom", Payload: map[string]any{"x": 1}, IdempotencyKey: "k"}
		if _, _, err := r.Validate(env); err == nil {
			t.Fatal("expected custom validator error")
		}
		env.Payload = map[string]any{"order_id": "x"}
		if _, _, err := r.Validate(env); err != nil {
			t.Fatalf("valid custom payload rejected: %v", err)
		}
	})
}

type missingFieldError struct{}

func (missingFieldError) Error() string { return "missing order_id" }

var errMissingField = missingFieldError{}

func TestEnvelopeKeys(t *testing.T) {
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	if got := KeyForAggregate("order.created", id); got != "order.created.11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected aggregate key %q", got)
	}
	if got := KeyForSuffix("auction.bid.updated", id, "bid-1"); got != "auction.bid.updated.11111111-1111-1111-1111-111111111111.bid-1" {
		t.Fatalf("unexpected suffix key %q", got)
	}
	if got := KeyForExplicit("order.created", "order.created.custom"); got != "order.created.custom" {
		t.Fatalf("prefixed explicit key must not double namespace: %q", got)
	}
	if got := KeyForExplicit("order.created", "custom"); got != "order.created.custom" {
		t.Fatalf("unprefixed explicit key must be namespaced: %q", got)
	}
	env := NewEnvelopeWithSuffix("auction.bid.updated", id, map[string]any{"a": 1}, "bid-1")
	if got := SuffixFromEnvelope(env); got != "bid-1" {
		t.Fatalf("suffix = %q", got)
	}
}
