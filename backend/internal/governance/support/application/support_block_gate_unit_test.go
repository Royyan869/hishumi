package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/support/entity"
	supportRepo "github.com/hishumi/backend/internal/governance/support/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TASK 4F-3B-R1: bilateral block gate on every admin ticket touchpoint.
// The pair lock is acquired before the block check, and denial precedes any
// state read or mutation (neutral ErrSupportBlockedByRelationship).

type recordingBlockChecker struct {
	blocked   bool
	lockCalls [][2]uuid.UUID
	checkArgs [][2]uuid.UUID
}

func (m *recordingBlockChecker) AcquireFollowLock(_ context.Context, _ interface{}, a, b uuid.UUID) error {
	m.lockCalls = append(m.lockCalls, [2]uuid.UUID{a, b})
	return nil
}

func (m *recordingBlockChecker) ExistsBlock(_ context.Context, _ interface{}, a, b uuid.UUID) (bool, error) {
	m.checkArgs = append(m.checkArgs, [2]uuid.UUID{a, b})
	return m.blocked, nil
}

func newGateTestService(repo *mockRepository, checker BlockChecker) *Service {
	return &Service{
		repo:         repo,
		chatService:  &mockChatService{},
		outboxRepo:   &mockOutboxInserter{},
		db:           &mockTransactor{},
		blockChecker: checker,
		log:          zap.NewNop(),
	}
}

func gateTestTicket(ownerID, adminID uuid.UUID) *entity.Ticket {
	ticket := entity.NewTicket(ownerID, uuid.New(), entity.CategoryPaymentIssue, entity.PriorityMedium)
	ticket.AssignedAdminID = &adminID
	ticket.Status = entity.StatusInProgress
	return ticket
}

func TestSupportBlockGate_ClaimDenied(t *testing.T) {
	ownerID, adminID := uuid.New(), uuid.New()
	repo := newMockRepository()
	ticketID := uuid.New()
	ticket := entity.NewTicket(ownerID, uuid.New(), entity.CategoryPaymentIssue, entity.PriorityMedium)
	ticket.ID = ticketID
	repo.tickets[ticketID] = ticket
	checker := &recordingBlockChecker{blocked: true}
	svc := newGateTestService(repo, checker)

	_, err := svc.ClaimTicket(context.Background(), &ClaimTicketRequest{TicketID: ticketID, AdminID: adminID})
	require.ErrorIs(t, err, ErrSupportBlockedByRelationship)
	assert.Nil(t, repo.tickets[ticketID].AssignedAdminID, "denied claim must not assign")
	assert.Len(t, checker.lockCalls, 1, "pair lock precedes the check")
	assert.Equal(t, [2]uuid.UUID{ownerID, adminID}, checker.checkArgs[0])
}

func TestSupportBlockGate_ClaimAllowed(t *testing.T) {
	ownerID, adminID := uuid.New(), uuid.New()
	repo := newMockRepository()
	ticketID := uuid.New()
	ticket := entity.NewTicket(ownerID, uuid.New(), entity.CategoryPaymentIssue, entity.PriorityMedium)
	ticket.ID = ticketID
	repo.tickets[ticketID] = ticket
	svc := newGateTestService(repo, &recordingBlockChecker{blocked: false})

	claimed, err := svc.ClaimTicket(context.Background(), &ClaimTicketRequest{TicketID: ticketID, AdminID: adminID})
	require.NoError(t, err)
	require.NotNil(t, claimed.AssignedAdminID)
	assert.Equal(t, adminID, *claimed.AssignedAdminID)
}

func TestSupportBlockGate_ReadPaths(t *testing.T) {
	ownerID, adminID := uuid.New(), uuid.New()
	newRepo := func() *mockRepository {
		repo := newMockRepository()
		ticketID := uuid.New()
		ticket := gateTestTicket(ownerID, adminID)
		ticket.ID = ticketID
		repo.tickets[ticketID] = ticket
		return repo
	}
	ticketID := func(repo *mockRepository) uuid.UUID {
		for id := range repo.tickets {
			return id
		}
		return uuid.Nil
	}

	t.Run("GetTicketForAdmin denied and allowed", func(t *testing.T) {
		repo := newRepo()
		denied := newGateTestService(repo, &recordingBlockChecker{blocked: true})
		_, err := denied.GetTicketForAdmin(context.Background(), ticketID(repo), adminID)
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)

		allowed := newGateTestService(repo, allowAllBlockChecker{})
		got, err := allowed.GetTicketForAdmin(context.Background(), ticketID(repo), adminID)
		require.NoError(t, err)
		assert.Equal(t, ownerID, got.UserID)
	})

	t.Run("ListTicketsForAdmin filters blocked owners", func(t *testing.T) {
		otherOwner := uuid.New()
		repo := newMockRepository()
		blockedID := uuid.New()
		blockedTicket := gateTestTicket(ownerID, adminID)
		blockedTicket.ID = blockedID
		repo.tickets[blockedID] = blockedTicket
		openID := uuid.New()
		openTicket := gateTestTicket(otherOwner, adminID)
		openTicket.ID = openID
		repo.tickets[openID] = openTicket

		// Deny only the first owner: emulate per-pair answers.
		pairBlocked := map[[2]uuid.UUID]bool{{ownerID, adminID}: true}
		selective := &selectiveBlockChecker{blocked: pairBlocked}
		selectiveSvc := newGateTestService(repo, selective)

		page, total, err := selectiveSvc.ListTicketsForAdmin(context.Background(), &supportRepo.TicketFilter{}, 50, 0, adminID)
		require.NoError(t, err)
		assert.Equal(t, int64(2), total, "total reflects the unfiltered queue")
		require.Len(t, page, 1, "blocked owner's ticket is excluded")
		assert.Equal(t, otherOwner, page[0].UserID)
	})

	t.Run("Resolve denied", func(t *testing.T) {
		repo := newRepo()
		svc := newGateTestService(repo, &recordingBlockChecker{blocked: true})
		err := svc.ResolveTicket(context.Background(), &ResolveTicketRequest{TicketID: ticketID(repo), AdminID: adminID})
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)
	})

	t.Run("Close denied", func(t *testing.T) {
		repo := newRepo()
		svc := newGateTestService(repo, &recordingBlockChecker{blocked: true})
		err := svc.CloseTicket(context.Background(), &CloseTicketRequest{TicketID: ticketID(repo), AdminID: adminID})
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)
	})

	t.Run("Reopen by admin denied", func(t *testing.T) {
		repo := newRepo()
		svc := newGateTestService(repo, &recordingBlockChecker{blocked: true})
		_, err := svc.ReopenTicket(context.Background(), &ReopenTicketRequest{TicketID: ticketID(repo), ActorID: adminID, IsAdmin: true})
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)
	})

	t.Run("UpdatePriority and UpdateCategory denied", func(t *testing.T) {
		repo := newRepo()
		svc := newGateTestService(repo, &recordingBlockChecker{blocked: true})
		require.ErrorIs(t, svc.UpdatePriority(context.Background(), ticketID(repo), entity.PriorityHigh, &adminID), ErrSupportBlockedByRelationship)
		require.ErrorIs(t, svc.UpdateCategory(context.Background(), ticketID(repo), entity.CategoryPaymentIssue, &adminID), ErrSupportBlockedByRelationship)
	})

	t.Run("SetWaitingForUser denied", func(t *testing.T) {
		repo := newRepo()
		svc := newGateTestService(repo, &recordingBlockChecker{blocked: true})
		require.ErrorIs(t, svc.SetWaitingForUser(context.Background(), ticketID(repo), adminID), ErrSupportBlockedByRelationship)
	})

	t.Run("nil checker fails closed", func(t *testing.T) {
		repo := newRepo()
		svc := newGateTestService(repo, nil)
		_, err := svc.GetTicketForAdmin(context.Background(), ticketID(repo), adminID)
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)
	})
}

// selectiveBlockChecker denies exactly the configured owner/admin pairs.
type selectiveBlockChecker struct {
	blocked map[[2]uuid.UUID]bool
}

func (m *selectiveBlockChecker) AcquireFollowLock(context.Context, interface{}, uuid.UUID, uuid.UUID) error {
	return nil
}

func (m *selectiveBlockChecker) ExistsBlock(_ context.Context, _ interface{}, a, b uuid.UUID) (bool, error) {
	return m.blocked[[2]uuid.UUID{a, b}] || m.blocked[[2]uuid.UUID{b, a}], nil
}

var _ = db.Tx(nil)
