//go:build integration

package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	contractentity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryapp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/delivery/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

const (
	outboxIncluded   = "promotion.delivery.included"
	outboxImpression = "promotion.delivery.impression"
	outboxClick      = "promotion.delivery.click"
)

type measurementFailingOutbox struct{}

func (measurementFailingOutbox) Append(context.Context, db.Tx, outboxpkg.Envelope) error {
	return errors.New("outbox backend unavailable")
}

type measurementFixture struct {
	h          *deliveryHarness
	svc        *deliveryapp.DeliveryMeasurementService
	contractID uuid.UUID
	viewerID   uuid.UUID
	realOutbox deliveryapp.OutboxInserter
}

func newMeasurementFixture(t *testing.T) *measurementFixture {
	t.Helper()
	h := newDeliveryHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seller := h.newSeller(t, 100_000)
	contract := h.createContract(t, seller, contractentity.KindInternal, 30_000, 3)
	viewer := h.newViewer(t)
	dbConn := db.NewFromPool(h.tdb.Pool())
	realOutbox := outboxRepo.NewOutboxRepository(dbConn)
	svc := deliveryapp.NewDeliveryMeasurementService(dbConn, deliveryRepoImpl.NewMeasurementRepository(), realOutbox)
	return &measurementFixture{
		h:          h,
		svc:        svc,
		contractID: contract.ID,
		viewerID:   viewer,
		realOutbox: realOutbox,
	}
}

func (f *measurementFixture) countMeasurement(t *testing.T, eventType string) int {
	t.Helper()
	var n int
	require.NoError(t, f.h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM canonical_promotion_delivery_events WHERE event_type = $1
	`, eventType).Scan(&n))
	return n
}

func (f *measurementFixture) countOutbox(t *testing.T, eventType string) int {
	t.Helper()
	var n int
	require.NoError(t, f.h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM outbox WHERE event_type = $1
	`, eventType).Scan(&n))
	return n
}

type measurementRow struct {
	ID               uuid.UUID
	ContractID       uuid.UUID
	TargetType       string
	TargetID         uuid.UUID
	ViewerID         uuid.UUID
	EventType        string
	ExposureID       uuid.UUID
	ServerOccurredAt time.Time
	CreatedAt        time.Time
}

func (f *measurementFixture) eventRow(t *testing.T, eventType string, exposureID uuid.UUID) measurementRow {
	t.Helper()
	var row measurementRow
	require.NoError(t, f.h.tdb.Pool().QueryRow(context.Background(), `
		SELECT id, contract_id, target_type, target_id, viewer_id, event_type, exposure_id, server_occurred_at, created_at
		FROM canonical_promotion_delivery_events
		WHERE event_type = $1 AND exposure_id = $2
	`, eventType, exposureID).Scan(
		&row.ID, &row.ContractID, &row.TargetType, &row.TargetID, &row.ViewerID,
		&row.EventType, &row.ExposureID, &row.ServerOccurredAt, &row.CreatedAt,
	))
	return row
}

type measurementOutboxRow struct {
	AggregateID   uuid.UUID
	EventVersion  int
	Producer      string
	AggregateType string
	OccurredAt    time.Time
	Payload       map[string]any
}

func (f *measurementFixture) outboxRow(t *testing.T, eventType string, aggregateID uuid.UUID) measurementOutboxRow {
	t.Helper()
	var row measurementOutboxRow
	var raw []byte
	require.NoError(t, f.h.tdb.Pool().QueryRow(context.Background(), `
		SELECT aggregate_id, event_version, producer, aggregate_type, occurred_at, payload
		FROM outbox
		WHERE event_type = $1 AND aggregate_id = $2
	`, eventType, aggregateID).Scan(
		&row.AggregateID, &row.EventVersion, &row.Producer, &row.AggregateType, &row.OccurredAt, &raw,
	))
	require.NoError(t, json.Unmarshal(raw, &row.Payload))
	return row
}

func assertMeasurementOutboxPayload(t *testing.T, payload map[string]any, event measurementRow) {
	t.Helper()
	require.Equal(t, map[string]any{
		"delivery_event_id": event.ID.String(),
		"contract_id":       event.ContractID.String(),
		"target_type":       event.TargetType,
		"target_id":         event.TargetID.String(),
		"viewer_id":         event.ViewerID.String(),
		"event_type":        event.EventType,
		"exposure_id":       event.ExposureID.String(),
		"occurred_at":       event.ServerOccurredAt.UTC().Format(time.RFC3339),
	}, payload)
	require.NotContains(t, payload, "email")
	require.NotContains(t, payload, "phone")
	require.NotContains(t, payload, "evidence")
}

func TestMeasurementOutbox_AllObservationTypesPersistOneEvent(t *testing.T) {
	f := newMeasurementFixture(t)
	ctx := context.Background()
	targetID := uuid.New()

	issued, err := f.svc.RecordIncluded(ctx, []deliveryapp.DeliveryInclusion{{
		ContractID: f.contractID,
		TargetType: "for_sale",
		TargetID:   targetID,
		ViewerID:   f.viewerID,
	}})
	require.NoError(t, err)
	exposureID := issued[f.contractID]
	require.NotEqual(t, uuid.Nil, exposureID)

	included := f.eventRow(t, "included", exposureID)
	require.Equal(t, f.contractID, included.ContractID)
	require.Equal(t, f.viewerID, included.ViewerID)
	require.Equal(t, "for_sale", included.TargetType)
	require.Equal(t, targetID, included.TargetID)
	require.Equal(t, 1, f.countMeasurement(t, "included"))
	require.Equal(t, 1, f.countOutbox(t, outboxIncluded))
	includedOutbox := f.outboxRow(t, outboxIncluded, included.ID)
	require.Equal(t, 1, includedOutbox.EventVersion)
	require.Equal(t, "promotion", includedOutbox.Producer)
	require.Equal(t, "promotion", includedOutbox.AggregateType)
	require.True(t, includedOutbox.OccurredAt.Equal(included.ServerOccurredAt))
	assertMeasurementOutboxPayload(t, includedOutbox.Payload, included)
	// Payload carries the observation vocabulary, while the envelope carries
	// the catalog event type.
	require.Equal(t, "included", includedOutbox.Payload["event_type"])

	ack, err := f.svc.AcknowledgeImpression(ctx, f.viewerID, exposureID, f.contractID)
	require.NoError(t, err)
	require.True(t, ack)
	impression := f.eventRow(t, "impression", exposureID)
	require.Equal(t, f.contractID, impression.ContractID)
	require.Equal(t, 1, f.countMeasurement(t, "impression"))
	require.Equal(t, 1, f.countOutbox(t, outboxImpression))
	impressionOutbox := f.outboxRow(t, outboxImpression, impression.ID)
	assertMeasurementOutboxPayload(t, impressionOutbox.Payload, impression)
	require.Equal(t, "impression", impressionOutbox.Payload["event_type"])

	ack, err = f.svc.AcknowledgeClick(ctx, f.viewerID, exposureID)
	require.NoError(t, err)
	require.True(t, ack)
	click := f.eventRow(t, "click", exposureID)
	require.Equal(t, f.contractID, click.ContractID)
	require.Equal(t, 1, f.countMeasurement(t, "click"))
	require.Equal(t, 1, f.countOutbox(t, outboxClick))
	clickOutbox := f.outboxRow(t, outboxClick, click.ID)
	assertMeasurementOutboxPayload(t, clickOutbox.Payload, click)
	require.Equal(t, "click", clickOutbox.Payload["event_type"])

	// Idempotent repeated acknowledgements do not add event or outbox rows.
	ack, err = f.svc.AcknowledgeImpression(ctx, f.viewerID, exposureID, f.contractID)
	require.NoError(t, err)
	require.True(t, ack)
	ack, err = f.svc.AcknowledgeClick(ctx, f.viewerID, exposureID)
	require.NoError(t, err)
	require.True(t, ack)
	require.Equal(t, 1, f.countMeasurement(t, "included"))
	require.Equal(t, 1, f.countMeasurement(t, "impression"))
	require.Equal(t, 1, f.countMeasurement(t, "click"))
	require.Equal(t, 1, f.countOutbox(t, outboxIncluded))
	require.Equal(t, 1, f.countOutbox(t, outboxImpression))
	require.Equal(t, 1, f.countOutbox(t, outboxClick))
}

func TestMeasurementOutbox_DuplicateIncludedInSameRequestIsDeduplicated(t *testing.T) {
	f := newMeasurementFixture(t)
	ctx := context.Background()
	firstTarget, secondTarget := uuid.New(), uuid.New()

	issued, err := f.svc.RecordIncluded(ctx, []deliveryapp.DeliveryInclusion{
		{ContractID: f.contractID, TargetType: "for_sale", TargetID: firstTarget, ViewerID: f.viewerID},
		{ContractID: f.contractID, TargetType: "for_sale", TargetID: secondTarget, ViewerID: f.viewerID},
	})
	require.NoError(t, err)
	require.Len(t, issued, 1)
	exposureID := issued[f.contractID]
	require.Equal(t, 1, f.countMeasurement(t, "included"))
	require.Equal(t, 1, f.countOutbox(t, outboxIncluded))
	row := f.eventRow(t, "included", exposureID)
	require.Equal(t, firstTarget, row.TargetID)
}

func TestMeasurementOutbox_OutboxFailureRollsBackMeasurementMutation(t *testing.T) {
	f := newMeasurementFixture(t)
	ctx := context.Background()
	targetID := uuid.New()
	f.svc.SetOutbox(measurementFailingOutbox{})

	_, err := f.svc.RecordIncluded(ctx, []deliveryapp.DeliveryInclusion{{
		ContractID: f.contractID,
		TargetType: "for_sale",
		TargetID:   targetID,
		ViewerID:   f.viewerID,
	}})
	require.Error(t, err)
	require.Equal(t, 0, f.countMeasurement(t, "included"))
	require.Equal(t, 0, f.countOutbox(t, outboxIncluded))

	f.svc.SetOutbox(f.realOutbox)
	issued, err := f.svc.RecordIncluded(ctx, []deliveryapp.DeliveryInclusion{{
		ContractID: f.contractID,
		TargetType: "for_sale",
		TargetID:   targetID,
		ViewerID:   f.viewerID,
	}})
	require.NoError(t, err)
	exposureID := issued[f.contractID]
	require.Equal(t, 1, f.countMeasurement(t, "included"))
	require.Equal(t, 1, f.countOutbox(t, outboxIncluded))

	f.svc.SetOutbox(measurementFailingOutbox{})
	ack, err := f.svc.AcknowledgeImpression(ctx, f.viewerID, exposureID, f.contractID)
	require.Error(t, err)
	require.False(t, ack)
	require.Equal(t, 0, f.countMeasurement(t, "impression"))
	require.Equal(t, 0, f.countOutbox(t, outboxImpression))

	f.svc.SetOutbox(f.realOutbox)
	ack, err = f.svc.AcknowledgeImpression(ctx, f.viewerID, exposureID, f.contractID)
	require.NoError(t, err)
	require.True(t, ack)
	require.Equal(t, 1, f.countMeasurement(t, "impression"))
	require.Equal(t, 1, f.countOutbox(t, outboxImpression))

	f.svc.SetOutbox(measurementFailingOutbox{})
	ack, err = f.svc.AcknowledgeClick(ctx, f.viewerID, exposureID)
	require.Error(t, err)
	require.False(t, ack)
	require.Equal(t, 0, f.countMeasurement(t, "click"))
	require.Equal(t, 0, f.countOutbox(t, outboxClick))

	f.svc.SetOutbox(f.realOutbox)
	ack, err = f.svc.AcknowledgeClick(ctx, f.viewerID, exposureID)
	require.NoError(t, err)
	require.True(t, ack)
	require.Equal(t, 1, f.countMeasurement(t, "click"))
	require.Equal(t, 1, f.countOutbox(t, outboxClick))
}

func TestMeasurementOutbox_InvalidMismatchedAndUnauthorizedAcknowledgementsCreateNoEvents(t *testing.T) {
	f := newMeasurementFixture(t)
	ctx := context.Background()
	otherViewer := f.h.newViewer(t)
	targetID := uuid.New()

	ack, err := f.svc.AcknowledgeImpression(ctx, f.viewerID, uuid.New(), f.contractID)
	require.NoError(t, err)
	require.False(t, ack)
	ack, err = f.svc.AcknowledgeClick(ctx, f.viewerID, uuid.New())
	require.NoError(t, err)
	require.False(t, ack)
	require.Equal(t, 0, f.countMeasurement(t, "impression"))
	require.Equal(t, 0, f.countOutbox(t, outboxImpression))
	require.Equal(t, 0, f.countMeasurement(t, "click"))
	require.Equal(t, 0, f.countOutbox(t, outboxClick))

	issued, err := f.svc.RecordIncluded(ctx, []deliveryapp.DeliveryInclusion{{
		ContractID: f.contractID,
		TargetType: "for_sale",
		TargetID:   targetID,
		ViewerID:   f.viewerID,
	}})
	require.NoError(t, err)
	exposureID := issued[f.contractID]
	require.Equal(t, 1, f.countOutbox(t, outboxIncluded))

	ack, err = f.svc.AcknowledgeImpression(ctx, f.viewerID, exposureID, uuid.New())
	require.ErrorIs(t, err, deliveryapp.ErrExposurePromotionMismatch)
	require.False(t, ack)
	ack, err = f.svc.AcknowledgeImpression(ctx, otherViewer, exposureID, f.contractID)
	require.ErrorIs(t, err, deliveryapp.ErrExposureViewerMismatch)
	require.False(t, ack)
	ack, err = f.svc.AcknowledgeClick(ctx, otherViewer, exposureID)
	require.ErrorIs(t, err, deliveryapp.ErrExposureViewerMismatch)
	require.False(t, ack)
	require.Equal(t, 0, f.countMeasurement(t, "impression"))
	require.Equal(t, 0, f.countOutbox(t, outboxImpression))
	require.Equal(t, 0, f.countMeasurement(t, "click"))
	require.Equal(t, 0, f.countOutbox(t, outboxClick))
}

func TestMeasurementOutbox_ClickUsesIssuedExposureAttributionNotClientAuthority(t *testing.T) {
	f := newMeasurementFixture(t)
	ctx := context.Background()
	seller2 := f.h.newSeller(t, 100_000)
	contract2 := f.h.createContract(t, seller2, contractentity.KindInternal, 30_000, 3)
	target1, target2 := uuid.New(), uuid.New()

	issued, err := f.svc.RecordIncluded(ctx, []deliveryapp.DeliveryInclusion{
		{ContractID: f.contractID, TargetType: "for_sale", TargetID: target1, ViewerID: f.viewerID},
		{ContractID: contract2.ID, TargetType: "for_sale", TargetID: target2, ViewerID: f.viewerID},
	})
	require.NoError(t, err)
	exposure2 := issued[contract2.ID]
	require.NotEqual(t, uuid.Nil, exposure2)

	ack, err := f.svc.AcknowledgeClick(ctx, f.viewerID, exposure2)
	require.NoError(t, err)
	require.True(t, ack)
	click := f.eventRow(t, "click", exposure2)
	require.Equal(t, contract2.ID, click.ContractID)
	require.Equal(t, target2, click.TargetID)
	outboxRow := f.outboxRow(t, outboxClick, click.ID)
	require.Equal(t, contract2.ID.String(), outboxRow.Payload["contract_id"])
	require.Equal(t, target2.String(), outboxRow.Payload["target_id"])
	require.Equal(t, exposure2.String(), outboxRow.Payload["exposure_id"])
}

func TestMeasurementOutbox_ConcurrentDuplicateAcknowledgementsStayUnique(t *testing.T) {
	f := newMeasurementFixture(t)
	ctx := context.Background()
	issued, err := f.svc.RecordIncluded(ctx, []deliveryapp.DeliveryInclusion{{
		ContractID: f.contractID,
		TargetType: "for_sale",
		TargetID:   uuid.New(),
		ViewerID:   f.viewerID,
	}})
	require.NoError(t, err)
	exposureID := issued[f.contractID]

	runConcurrent := func(n int, call func() (bool, error)) []bool {
		var wg sync.WaitGroup
		acks := make([]bool, n)
		errs := make([]error, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				acks[idx], errs[idx] = call()
			}(i)
		}
		wg.Wait()
		for i := 0; i < n; i++ {
			require.NoError(t, errs[i])
			require.True(t, acks[i])
		}
		return acks
	}

	runConcurrent(4, func() (bool, error) {
		return f.svc.AcknowledgeImpression(ctx, f.viewerID, exposureID, f.contractID)
	})
	require.Equal(t, 1, f.countMeasurement(t, "impression"))
	require.Equal(t, 1, f.countOutbox(t, outboxImpression))

	runConcurrent(4, func() (bool, error) {
		return f.svc.AcknowledgeClick(ctx, f.viewerID, exposureID)
	})
	require.Equal(t, 1, f.countMeasurement(t, "click"))
	require.Equal(t, 1, f.countOutbox(t, outboxClick))
}
