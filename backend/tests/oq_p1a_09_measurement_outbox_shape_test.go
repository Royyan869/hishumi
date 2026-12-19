package tests

import (
	"os"
	"strings"
	"testing"
)

func readOQP1A09Source(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// TestOQP1A09_MeasurementOutboxBoundaryShape locks the durable publication
// boundary: every measurement observation write emits its owner-domain outbox
// event inside the same Promotion-local transaction, and the event types are
// registered in the canonical registry/allowlist without adding consumers.
func TestOQP1A09_MeasurementOutboxBoundaryShape(t *testing.T) {
	measurement := readOQP1A09Source(t, "../internal/pricing/promotion/delivery/application/measurement.go")
	for _, required := range []string{
		`measurementEventTypeIncluded   = "promotion.delivery.included"`,
		`measurementEventTypeImpression = "promotion.delivery.impression"`,
		`measurementEventTypeClick      = "promotion.delivery.click"`,
		"func (s *DeliveryMeasurementService) emitMeasurementOutboxTx(",
		"outboxpkg.NewEnvelope(eventType, event.ID, payload)",
		"envelope.OccurredAt = event.ServerOccurredAt.UTC()",
	} {
		if !strings.Contains(measurement, required) {
			t.Errorf("measurement.go missing required outbox publication primitive %q", required)
		}
	}
	if got := strings.Count(measurement, "s.emitMeasurementOutboxTx(ctx, tx,"); got != 3 {
		t.Errorf("measurement.go emitMeasurementOutboxTx call sites = %d, want exactly 3 (included, impression, click)", got)
	}
	for _, signature := range []string{
		"func (s *DeliveryMeasurementService) RecordIncluded(",
		"func (s *DeliveryMeasurementService) AcknowledgeImpression(",
		"func (s *DeliveryMeasurementService) AcknowledgeClick(",
	} {
		start := strings.Index(measurement, signature)
		if start < 0 {
			t.Fatalf("measurement write function %q not found", signature)
		}
		region := measurement[start:]
		if end := strings.Index(region[len(signature):], "\nfunc "); end >= 0 {
			region = region[:len(signature)+end]
		}
		recordAt := strings.Index(region, "s.repo.RecordDeliveryEvent(")
		emitAt := strings.Index(region, "s.emitMeasurementOutboxTx(")
		if recordAt < 0 || emitAt < 0 || emitAt < recordAt {
			t.Errorf("%s must append the outbox event after persisting the measurement event in the same transaction", signature)
		}
	}
	if !strings.Contains(measurement, `if s.outbox == nil {`) {
		t.Error("measurement.go must fail closed when the outbox boundary is not configured")
	}

	registry := readOQP1A09Source(t, "../internal/platform/outbox/registry.go")
	allowlist := readOQP1A09Source(t, "../internal/worker/outbox_event_registry.go")
	knownProduced := readOQP1A09Source(t, "../internal/worker/outbox_event_registry_test.go")
	for _, eventType := range []string{
		"promotion.delivery.included",
		"promotion.delivery.impression",
		"promotion.delivery.click",
	} {
		if !strings.Contains(registry, `"`+eventType+`"`) {
			t.Errorf("canonical outbox registry missing %q", eventType)
		}
		if !strings.Contains(allowlist, `"`+eventType+`"`) {
			t.Errorf("worker no-handler allowlist missing %q", eventType)
		}
		if !strings.Contains(knownProduced, `"`+eventType+`"`) {
			t.Errorf("worker produced-events list missing %q", eventType)
		}
	}
	if strings.Count(allowlist, "NoHandlerFutureHook") < 4 {
		t.Error("measurement events must be explicitly classified as future_hook no-handler events (no consumers added)")
	}

	deps := readOQP1A09Source(t, "../internal/serverboot/dependencies.go")
	if !strings.Contains(deps, "deliveryApp.NewDeliveryMeasurementService(") {
		t.Fatal("serverboot missing canonical measurement service wiring")
	}
	start := strings.Index(deps, "deliveryApp.NewDeliveryMeasurementService(")
	if start < 0 {
		t.Fatal("measurement service constructor not found in serverboot")
	}
	window := deps[start:]
	if len(window) > 500 {
		window = window[:500]
	}
	if !strings.Contains(window, "outboxRepository") {
		t.Error("production measurement service must be wired with the canonical outbox repository")
	}
}

// TestOQP1A09_NoCompensatingDirectMeasurementWriter ensures the existing
// canonical measurement repository is the only writer to
// canonical_promotion_delivery_events; no parallel direct-only path exists.
func TestOQP1A09_NoCompensatingDirectMeasurementWriter(t *testing.T) {
	application := readOQP1A09Source(t, "../internal/pricing/promotion/delivery/application/measurement.go")
	if strings.Contains(application, "INSERT INTO canonical_promotion_delivery_events") {
		t.Error("application service must persist measurement observations through the repository boundary")
	}
	repository := readOQP1A09Source(t, "../internal/pricing/promotion/delivery/infrastructure/repository/measurement_repository_impl.go")
	if !strings.Contains(repository, "INSERT INTO canonical_promotion_delivery_events") {
		t.Error("measurement repository must remain the canonical writer to canonical_promotion_delivery_events")
	}
	if !strings.Contains(repository, "ON CONFLICT DO NOTHING") {
		t.Error("duplicate acknowledgement handling must not abort the idempotent transaction")
	}
}
