//go:build integration

package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	deliveryapp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryentity "github.com/hishumi/backend/internal/pricing/promotion/delivery/entity"
	deliveryRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/delivery/infrastructure/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

// pauseFixture creates a funded, ACTIVE internal contract. Credit-only funding
// activates immediately, so no billing/payment path is needed to reach active.
func pauseFixture(t *testing.T) (*contractHarness, uuid.UUID, uuid.UUID) {
	t.Helper()
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	seller := h.newSeller(t, 100_000)

	contract, err := h.createWithTargets(t, seller, entity.KindInternal, 30_000, 3,
		[]application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, contract.Status, "credit-only funding activates immediately")
	return h, seller, contract.ID
}

// Pause moves active → paused and records the pause instant.
func TestPause_ActiveToPaused(t *testing.T) {
	h, seller, contractID := pauseFixture(t)
	ctx := context.Background()

	require.NoError(t, h.svc.Pause(ctx, application.PauseInput{SellerID: seller, ContractID: contractID}))

	var (
		status      entity.Status
		pausedAtSet bool
		pauseReason *string
	)
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT status, paused_at IS NOT NULL, pause_reason
		FROM promotion_contracts WHERE id = $1
	`, contractID).Scan(&status, &pausedAtSet, &pauseReason))
	require.Equal(t, entity.StatusPaused, status)
	require.True(t, pausedAtSet, "a paused contract must record its pause instant")
	require.NotNil(t, pauseReason, "manual pause must persist its reason")
	require.Equal(t, string(entity.PauseSellerRequested), *pauseReason)

	paused, err := h.svc.Get(ctx, seller, contractID)
	require.NoError(t, err)
	require.Equal(t, entity.PauseSellerRequested, paused.PauseReason)

	list, err := h.svc.List(ctx, seller)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, entity.PauseSellerRequested, list[0].PauseReason)
}

// Pausing twice is rejected (no timestamp drift, no double pause).
func TestPause_TwiceRejected(t *testing.T) {
	h, seller, contractID := pauseFixture(t)
	ctx := context.Background()

	require.NoError(t, h.svc.Pause(ctx, application.PauseInput{SellerID: seller, ContractID: contractID}))
	err := h.svc.Pause(ctx, application.PauseInput{SellerID: seller, ContractID: contractID})
	require.ErrorIs(t, err, application.ErrPromotionNotPausable)
}

// Resuming an active contract is rejected.
func TestResume_ActiveRejected(t *testing.T) {
	h, seller, contractID := pauseFixture(t)
	err := h.svc.Resume(context.Background(), application.ResumeInput{SellerID: seller, ContractID: contractID})
	require.ErrorIs(t, err, application.ErrPromotionNotResumable)
}

// Resume restores the purchased window: planned_finish shifts forward by the
// paused duration, total_paused_seconds accrues, and paused_at is cleared.
func TestResume_ExtendsPlannedFinishByPausedTime(t *testing.T) {
	h, seller, contractID := pauseFixture(t)
	ctx := context.Background()

	var finishBefore time.Time
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT planned_finish FROM promotion_contracts WHERE id = $1`, contractID).Scan(&finishBefore))

	require.NoError(t, h.svc.Pause(ctx, application.PauseInput{SellerID: seller, ContractID: contractID}))

	// Simulate a 2-hour pause by back-dating paused_at. The service still uses
	// the DB clock for the arithmetic; the test only controls elapsed time.
	_, err := h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_contracts SET paused_at = paused_at - interval '2 hours' WHERE id = $1
	`, contractID)
	require.NoError(t, err)

	require.NoError(t, h.svc.Resume(ctx, application.ResumeInput{SellerID: seller, ContractID: contractID}))

	var (
		status      entity.Status
		pausedNil   bool
		total       int64
		finish      time.Time
		pauseReason *string
	)
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT status, paused_at IS NULL, total_paused_seconds, planned_finish, pause_reason
		FROM promotion_contracts WHERE id = $1
	`, contractID).Scan(&status, &pausedNil, &total, &finish, &pauseReason))

	require.Equal(t, entity.StatusActive, status)
	require.True(t, pausedNil, "resume must clear paused_at")
	require.Nil(t, pauseReason, "resume must clear pause_reason")
	require.GreaterOrEqual(t, total, int64(7200), "total_paused_seconds must accrue the pause")
	require.True(t, finish.After(finishBefore), "planned_finish must shift forward on resume")
}

// Ownership is enforced on the pause path.
func TestPause_OwnershipEnforced(t *testing.T) {
	h, _, contractID := pauseFixture(t)
	other := uuid.New()
	require.ErrorIs(t,
		h.svc.Pause(context.Background(), application.PauseInput{SellerID: other, ContractID: contractID}),
		application.ErrPromotionContractNotOwned)
}

// A paused contract must never issue a Delivery Ticket (D2).
func TestPause_PreventsTicketIssuance(t *testing.T) {
	h, seller, contractID := pauseFixture(t)
	ctx := context.Background()

	require.NoError(t, h.svc.Pause(ctx, application.PauseInput{SellerID: seller, ContractID: contractID}))

	deliverySvc := deliveryapp.NewDeliveryService(
		db.NewFromPool(h.tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(h.tdb.Pool())),
		h.finance,
		h.config,
		nil,
	)
	_, err := deliverySvc.IssueTicket(ctx, deliveryapp.IssueTicketInput{
		ContractID: contractID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   uuid.New(),
		ViewerID:   uuid.New(),
		Surface:    deliveryapp.SurfaceFeed,
		Placement:  deliveryapp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, deliveryapp.ErrContractNotActive,
		"a paused contract must not issue a delivery ticket")
}

// Pause invalidates every outstanding issued ticket, so no ticket can bill.
func TestPause_InvalidatesIssuedTickets(t *testing.T) {
	h, seller, contractID := pauseFixture(t)
	ctx := context.Background()
	repo := deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(h.tdb.Pool()))

	// A delivery ticket binds a REAL viewer (FK to users) who is not the
	// seller, so self-delivery rules are not what the test is exercising.
	viewer := h.newSeller(t, 0)

	ticketID := uuid.New()
	now := time.Now().UTC()
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return repo.CreateTicket(ctx, tx, &deliveryentity.DeliveryTicket{
			ID:         ticketID,
			ContractID: contractID,
			TargetType: promoentity.TargetTypeForSale,
			TargetID:   uuid.New(),
			ViewerID:   viewer,
			Surface:    deliveryapp.SurfaceFeed,
			Placement:  deliveryapp.PlacementFeedSlot1,
			Status:     deliveryentity.TicketStatusIssued,
			IssuedAt:   now,
			ExpiresAt:  now.Add(15 * time.Minute),
			CreatedAt:  now,
		})
	}))

	require.NoError(t, h.svc.Pause(ctx, application.PauseInput{SellerID: seller, ContractID: contractID}))

	var status deliveryentity.TicketStatus
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT status FROM promotion_delivery_tickets WHERE id = $1`, ticketID).Scan(&status))
	require.Equal(t, deliveryentity.TicketStatusInvalidated, status,
		"pause must invalidate outstanding tickets so they can never bill")
}
