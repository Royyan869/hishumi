package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/hishumi/backend/internal/commerce/order/entity"
	supportrepo "github.com/hishumi/backend/internal/governance/support/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
)

// ============================================================================
// TESTS: Support-ticket guard scope
// ============================================================================
//
// Owner decision:
//   - An ordinary active Support ticket MUST block Complete / auto-release.
//   - A final Resolution release MUST NOT be blocked by an ordinary Support
//     ticket. Support is an independent domain; Resolution decides the order
//     outcome and escrow releases according to that decision.
//
// These unit tests prove only the policy switch and retained pre-support
// guards. The real PostgreSQL integration test proves the full financial path.
// ============================================================================

type stubSupportRepoForCompletion struct {
	supportrepo.Repository

	count       int64
	err         error
	calls       int
	lastOrderID uuid.UUID
}

func (s *stubSupportRepoForCompletion) CountActiveTicketsByOrderID(
	_ context.Context, _ interface{}, orderID uuid.UUID,
) (int64, error) {
	s.calls++
	s.lastOrderID = orderID
	return s.count, s.err
}

func newSupportGuardCompletionService(
	t *testing.T,
	order *entity.Order,
	support *stubSupportRepoForCompletion,
	refundBlocks bool,
) (*OrderCompletionService, *stubOrderRepo) {
	t.Helper()
	repo := &stubOrderRepo{
		getForUpdateFn: func(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.Order, error) {
			return order, nil
		},
	}
	svc := &OrderCompletionService{
		repo:                 repo,
		ownership:            auth.NewOwnershipValidator(),
		accountStatusChecker: &noopAccountChecker{},
		refundReleaseGuard:   &stubRefundReleaseGuard{blocks: refundBlocks},
		resolutionGuard:      noopResolutionGuard{},
		supportRepo:          support,
		logger:               zaptest.NewLogger(t),
	}
	return svc, repo
}

// safeCompleteFromResolution recovers the expected downstream nil-dependency
// panic (paymentRepo is concrete) so the pre-payment guard behavior is
// observable. The assertions of interest are support-call count and error kind.
func safeCompleteFromResolution(svc *OrderCompletionService, orderID uuid.UUID) (retErr error) {
	defer func() {
		if r := recover(); r != nil {
			retErr = &completionHarnessPanic{value: r}
		}
	}()
	return svc.CompleteFromResolution(context.Background(), &supportGuardTx{}, orderID, uuid.New())
}

type completionHarnessPanic struct{ value any }

func (p *completionHarnessPanic) Error() string {
	return "completion harness reached downstream dependency"
}

func TestCompleteFromResolution_DoesNotConsultActiveSupportTicket(t *testing.T) {
	order := newCompletableOrder()
	support := &stubSupportRepoForCompletion{count: 1}
	svc, repo := newSupportGuardCompletionService(t, order, support, false)

	err := safeCompleteFromResolution(svc, order.ID)

	assert.Equal(t, 0, support.calls,
		"CompleteFromResolution must not consult the ordinary Support-ticket guard")
	assert.Equal(t, 0, repo.updateStatusCalls,
		"the unit harness stops at the concrete payment dependency")
	if err != nil {
		assert.NotContains(t, err.Error(), "active support ticket",
			"Resolution release must not be blocked by an active Support ticket")
	}
}

func TestComplete_BlockedByActiveSupportTicket(t *testing.T) {
	order := newCompletableOrder()
	support := &stubSupportRepoForCompletion{count: 1}
	svc, repo := newSupportGuardCompletionService(t, order, support, false)

	err := svc.Complete(context.Background(), &supportGuardTx{}, auth.SystemCallerID, order.ID, "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "active support ticket exists")
	assert.Equal(t, 1, support.calls, "ordinary completion must consult the Support guard")
	assert.Equal(t, order.ID, support.lastOrderID)
	assert.Equal(t, 0, repo.updateStatusCalls, "no order completion may be persisted")
}

func TestCompleteDueAutoRelease_BlockedByActiveSupportTicket(t *testing.T) {
	order := newCompletableOrder()
	past := time.Now().Add(-time.Minute)
	order.AutoReleaseAt = &past
	support := &stubSupportRepoForCompletion{count: 1}
	svc, repo := newSupportGuardCompletionService(t, order, support, false)

	err := svc.CompleteDueAutoRelease(context.Background(), &supportGuardTx{}, order.ID)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "active support ticket exists")
	assert.Equal(t, 1, support.calls, "auto-release must consult the Support guard")
	assert.Equal(t, 0, repo.updateStatusCalls, "no auto-release may be persisted")
}

func TestCompleteFromResolution_RetainsRefundFinalityGuard(t *testing.T) {
	order := newCompletableOrder()
	support := &stubSupportRepoForCompletion{count: 1}
	svc, repo := newSupportGuardCompletionService(t, order, support, true)

	err := safeCompleteFromResolution(svc, order.ID)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "refund still blocking release",
		"Resolution release must still respect the refund finality guard")
	assert.Equal(t, 0, support.calls, "the refund guard runs before the Support guard")
	assert.Equal(t, 0, repo.updateStatusCalls)
}

// supportGuardTx supplies the database clock used by CompleteDueAutoRelease's
// deadline authority. Other scans are no-ops.
type supportGuardTx struct{ refundGuardNoopTx }

func (t *supportGuardTx) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return supportGuardRow{}
}

type supportGuardRow struct{}

func (supportGuardRow) Scan(dest ...any) error {
	for _, d := range dest {
		if p, ok := d.(*time.Time); ok {
			*p = time.Now()
		}
	}
	return nil
}
