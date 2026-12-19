//go:build integration

package application

import (
	"context"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"sync"
	"testing"

	"github.com/google/uuid"
	supportEntity "github.com/hishumi/backend/internal/governance/support/entity"
	supportRepo "github.com/hishumi/backend/internal/governance/support/repository"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatInfraRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	socialApp "github.com/hishumi/backend/internal/social/graph/application"
	socialInfraRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/rate"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TASK 4F-3B-R1 §5/§6: real-database proof that a blocked admin cannot read,
// claim, message, or mutate the owner's ticket — in either block direction —
// while unblocked admins and the owner keep working, and unblock restores
// access. Service-level authority (not handler-only).

type blockAbsoluteSupportStack struct {
	tdb       *testdb.TestDB
	svc       *Service
	chatSvc   *chatApp.Service
	socialSvc *socialApp.SocialService
}

func newBlockAbsoluteSupportStack(t *testing.T) (*blockAbsoluteSupportStack, func()) {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	outbox := &blockAbsoluteOutbox{}
	chatSvc := chatApp.NewService(
		tdb,
		chatInfraRepo.NewChatRepository(),
		socialInfraRepo.NewSocialRepository(),
		outbox,
		rate.NewRateLimiter(),
		nil, nil, nil,
		zap.NewNop(),
	)
	svc := NewServiceWithDefaults(tdb, chatSvc, outbox, nil, zap.NewNop())
	socialSvc := socialApp.NewSocialServiceWithDefaults(db.NewFromPool(tdb.Pool()), outbox)
	return &blockAbsoluteSupportStack{tdb: tdb, svc: svc, chatSvc: chatSvc, socialSvc: socialSvc}, cleanup
}

type blockAbsoluteOutbox struct{}

func (blockAbsoluteOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	return nil
}

func blockAbsoluteInsertBlock(t *testing.T, ctx context.Context, st *blockAbsoluteSupportStack, blocker, blocked uuid.UUID) {
	t.Helper()
	require.NoError(t, st.socialSvc.Block(ctx, blocker, blocked))
}

func blockAbsoluteDeleteBlock(t *testing.T, ctx context.Context, st *blockAbsoluteSupportStack, blocker, blocked uuid.UUID) {
	t.Helper()
	require.NoError(t, st.socialSvc.Unblock(ctx, blocker, blocked))
}

func blockAbsoluteTicket(t *testing.T, ctx context.Context, st *blockAbsoluteSupportStack, ownerID uuid.UUID, subject string) uuid.UUID {
	t.Helper()
	ticket, err := st.svc.CreateTicket(ctx, &CreateTicketRequest{
		UserID:   ownerID,
		Category: supportEntity.CategoryPaymentIssue,
		Priority: supportEntity.PriorityMedium,
		Subject:  &subject,
	})
	require.NoError(t, err)
	return ticket.ID
}

func TestSupportBlockAbsolute(t *testing.T) {
	ctx := context.Background()

	setup := func(t *testing.T) (*blockAbsoluteSupportStack, func(), uuid.UUID, uuid.UUID, uuid.UUID) {
		st, cleanup := newBlockAbsoluteSupportStack(t)
		ownerID, adminBlocked, adminOK := uuid.New(), uuid.New(), uuid.New()
		insertSupportProofUser(t, ctx, st.tdb, ownerID)
		insertSupportProofAdmin(t, ctx, st.tdb, adminBlocked)
		insertSupportProofAdmin(t, ctx, st.tdb, adminOK)
		return st, cleanup, ownerID, adminBlocked, adminOK
	}

	t.Run("unassigned ticket creation and owner send succeed", func(t *testing.T) {
		st, cleanup, ownerID, _, _ := setup(t)
		defer cleanup()
		ticketID := blockAbsoluteTicket(t, ctx, st, ownerID, "unassigned queue submission")
		got, err := st.svc.GetTicket(ctx, ticketID)
		require.NoError(t, err)
		require.Nil(t, got.AssignedAdminID)
		msg, err := st.chatSvc.SendSupportMessage(ctx, got.ChatRoomID, ownerID, "tolong", uuid.NewString(), uuid.Nil)
		require.NoError(t, err)
		require.NotNil(t, msg)
	})

	t.Run("blocked admin cannot read ticket or messages", func(t *testing.T) {
		st, cleanup, ownerID, adminBlocked, adminOK := setup(t)
		defer cleanup()
		ticketID := blockAbsoluteTicket(t, ctx, st, ownerID, "blocked admin read")
		blockAbsoluteInsertBlock(t, ctx, st, ownerID, adminBlocked)

		_, err := st.svc.GetTicketForAdmin(ctx, ticketID, adminBlocked)
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)

		got, err := st.svc.GetTicketForAdmin(ctx, ticketID, adminOK)
		require.NoError(t, err)
		require.Equal(t, ticketID, got.ID)
	})

	t.Run("blocked admin cannot claim and cannot take assignment", func(t *testing.T) {
		st, cleanup, ownerID, adminBlocked, adminOK := setup(t)
		defer cleanup()
		ticketID := blockAbsoluteTicket(t, ctx, st, ownerID, "blocked admin claim")
		blockAbsoluteInsertBlock(t, ctx, st, ownerID, adminBlocked)

		_, err := st.svc.ClaimTicket(ctx, &ClaimTicketRequest{TicketID: ticketID, AdminID: adminBlocked})
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)

		claimed, err := st.svc.ClaimTicket(ctx, &ClaimTicketRequest{TicketID: ticketID, AdminID: adminOK})
		require.NoError(t, err)
		require.NotNil(t, claimed.AssignedAdminID)
	})

	t.Run("blocked admin cannot reply", func(t *testing.T) {
		st, cleanup, ownerID, adminBlocked, adminOK := setup(t)
		defer cleanup()
		ticketID := blockAbsoluteTicket(t, ctx, st, ownerID, "blocked admin reply")
		blockAbsoluteInsertBlock(t, ctx, st, ownerID, adminBlocked)

		ticket, err := st.svc.GetTicketForAdmin(ctx, ticketID, adminOK)
		require.NoError(t, err)
		_, err = st.chatSvc.SendSupportMessage(ctx, ticket.ChatRoomID, adminBlocked, "balasan", uuid.NewString(), ownerID)
		require.Error(t, err, "agent reply to a blocked owner must be denied")

		_, err = st.chatSvc.SendSupportMessage(ctx, ticket.ChatRoomID, adminOK, "balasan", uuid.NewString(), ownerID)
		require.NoError(t, err, "unblocked admin reply must succeed")
	})

	t.Run("blocked admin cannot resolve close reopen priority category waiting", func(t *testing.T) {
		st, cleanup, ownerID, adminBlocked, adminOK := setup(t)
		defer cleanup()
		ticketID := blockAbsoluteTicket(t, ctx, st, ownerID, "blocked admin mutate")
		_, err := st.svc.ClaimTicket(ctx, &ClaimTicketRequest{TicketID: ticketID, AdminID: adminOK})
		require.NoError(t, err)
		blockAbsoluteInsertBlock(t, ctx, st, ownerID, adminBlocked)

		require.ErrorIs(t, st.svc.ResolveTicket(ctx, &ResolveTicketRequest{TicketID: ticketID, AdminID: adminBlocked}), ErrSupportBlockedByRelationship)
		require.ErrorIs(t, st.svc.CloseTicket(ctx, &CloseTicketRequest{TicketID: ticketID, AdminID: adminBlocked}), ErrSupportBlockedByRelationship)
		require.ErrorIs(t, st.svc.SetWaitingForUser(ctx, ticketID, adminBlocked), ErrSupportBlockedByRelationship)
		require.ErrorIs(t, st.svc.UpdatePriority(ctx, ticketID, supportEntity.PriorityHigh, &adminBlocked), ErrSupportBlockedByRelationship)
		require.ErrorIs(t, st.svc.UpdateCategory(ctx, ticketID, supportEntity.CategoryRefundRequest, &adminBlocked), ErrSupportBlockedByRelationship)
		_, err = st.svc.ReopenTicket(ctx, &ReopenTicketRequest{TicketID: ticketID, ActorID: adminBlocked, IsAdmin: true})
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)
	})

	t.Run("blocked admin excluded from queue", func(t *testing.T) {
		st, cleanup, ownerID, adminBlocked, adminOK := setup(t)
		defer cleanup()
		subject := "queue exclusion"
		_ = blockAbsoluteTicket(t, ctx, st, ownerID, subject)
		blockAbsoluteInsertBlock(t, ctx, st, ownerID, adminBlocked)

		page, _, err := st.svc.ListTicketsForAdmin(ctx, nil, 50, 0, adminBlocked)
		require.NoError(t, err)
		for _, tk := range page {
			assert.NotEqual(t, ownerID, tk.UserID)
		}
		pageOK, _, err := st.svc.ListTicketsForAdmin(ctx, nil, 50, 0, adminOK)
		require.NoError(t, err)
		require.NotEmpty(t, pageOK)
	})

	t.Run("unblock restores access", func(t *testing.T) {
		st, cleanup, ownerID, adminBlocked, _ := setup(t)
		defer cleanup()
		ticketID := blockAbsoluteTicket(t, ctx, st, ownerID, "unblock restores")
		blockAbsoluteInsertBlock(t, ctx, st, ownerID, adminBlocked)
		_, err := st.svc.GetTicketForAdmin(ctx, ticketID, adminBlocked)
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)

		blockAbsoluteDeleteBlock(t, ctx, st, ownerID, adminBlocked)
		got, err := st.svc.GetTicketForAdmin(ctx, ticketID, adminBlocked)
		require.NoError(t, err)
		require.Equal(t, ticketID, got.ID)
		claimed, err := st.svc.ClaimTicket(ctx, &ClaimTicketRequest{TicketID: ticketID, AdminID: adminBlocked})
		require.NoError(t, err)
		require.NotNil(t, claimed.AssignedAdminID)
	})

	t.Run("reverse direction also denies", func(t *testing.T) {
		st, cleanup, ownerID, adminBlocked, _ := setup(t)
		defer cleanup()
		ticketID := blockAbsoluteTicket(t, ctx, st, ownerID, "reverse direction")
		blockAbsoluteInsertBlock(t, ctx, st, adminBlocked, ownerID)

		_, err := st.svc.GetTicketForAdmin(ctx, ticketID, adminBlocked)
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)
		_, err = st.svc.ClaimTicket(ctx, &ClaimTicketRequest{TicketID: ticketID, AdminID: adminBlocked})
		require.ErrorIs(t, err, ErrSupportBlockedByRelationship)
	})
}

func TestSupportBlockAbsoluteConcurrency(t *testing.T) {
	ctx := context.Background()

	newPair := func(t *testing.T) (*blockAbsoluteSupportStack, func(), uuid.UUID, uuid.UUID, uuid.UUID) {
		st, cleanup := newBlockAbsoluteSupportStack(t)
		ownerID, adminBlocked, adminOK := uuid.New(), uuid.New(), uuid.New()
		insertSupportProofUser(t, ctx, st.tdb, ownerID)
		insertSupportProofAdmin(t, ctx, st.tdb, adminBlocked)
		insertSupportProofAdmin(t, ctx, st.tdb, adminOK)
		return st, cleanup, ownerID, adminBlocked, adminOK
	}

	t.Run("unblock vs claim converges to assignment", func(t *testing.T) {
		st, cleanup, ownerID, adminBlocked, _ := newPair(t)
		defer cleanup()
		ticketID := blockAbsoluteTicket(t, ctx, st, ownerID, "unblock vs claim")
		blockAbsoluteInsertBlock(t, ctx, st, ownerID, adminBlocked)

		var wg sync.WaitGroup
		wg.Add(2)
		start := make(chan struct{})
		var claimErr, unblockErr error
		go func() {
			defer wg.Done()
			<-start
			_, claimErr = st.svc.ClaimTicket(ctx, &ClaimTicketRequest{TicketID: ticketID, AdminID: adminBlocked})
		}()
		go func() {
			defer wg.Done()
			<-start
			unblockErr = st.socialSvc.Unblock(ctx, ownerID, adminBlocked)
		}()
		close(start)
		wg.Wait()
		require.NoError(t, unblockErr)
		if claimErr != nil {
			require.ErrorIs(t, claimErr, ErrSupportBlockedByRelationship)
			claimed, err := st.svc.ClaimTicket(ctx, &ClaimTicketRequest{TicketID: ticketID, AdminID: adminBlocked})
			require.NoError(t, err, "claim must succeed after unblock")
			require.NotNil(t, claimed.AssignedAdminID)
		} else {
			got, err := st.svc.GetTicketForAdmin(ctx, ticketID, adminBlocked)
			require.NoError(t, err)
			require.NotNil(t, got.AssignedAdminID)
		}
	})
	t.Run("claim vs block converges to a valid episode state", func(t *testing.T) {
		st, cleanup, ownerID, adminBlocked, _ := newPair(t)
		defer cleanup()
		ticketID := blockAbsoluteTicket(t, ctx, st, ownerID, "claim vs block")

		var wg sync.WaitGroup
		wg.Add(2)
		start := make(chan struct{})
		var claimErr, blockErr error
		go func() {
			defer wg.Done()
			<-start
			_, claimErr = st.svc.ClaimTicket(ctx, &ClaimTicketRequest{TicketID: ticketID, AdminID: adminBlocked})
		}()
		go func() {
			defer wg.Done()
			<-start
			blockErr = st.socialSvc.Block(ctx, ownerID, adminBlocked)
		}()
		close(start)
		wg.Wait()
		require.NoError(t, blockErr)

		// Either the claim won (assigned) or the block won (denied): both
		// are serially valid. Steady state must be coherent afterwards.
		if claimErr != nil {
			require.ErrorIs(t, claimErr, ErrSupportBlockedByRelationship)
		}
		blockAbsoluteDeleteBlock(t, ctx, st, ownerID, adminBlocked)
		claimed, err := st.svc.ClaimTicket(ctx, &ClaimTicketRequest{TicketID: ticketID, AdminID: adminBlocked})
		if err == nil {
			require.NotNil(t, claimed.AssignedAdminID)
		} else {
			require.ErrorIs(t, err, supportRepo.ErrTicketAlreadyClaimed)
		}
	})
}
