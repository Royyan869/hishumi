package application

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ============================================================================
// AUTO-RELEASE DEADLINE AUTHORITY
//
// The worker's candidate query is only a hint. The locked order row and the
// database clock are the final authority before escrow/ledger money moves.
// ============================================================================

// autoReleaseClockTx is a db.Tx stub that answers `SELECT NOW()` with a fixed
// database time. Other queries fall back to the shared no-op transaction stub.
type autoReleaseClockTx struct {
	refundGuardNoopTx
	dbNow time.Time
}

func (t *autoReleaseClockTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "NOW()") {
		return &autoReleaseClockRow{now: t.dbNow}
	}
	return t.refundGuardNoopTx.QueryRow(ctx, sql, args...)
}

type autoReleaseClockRow struct {
	now time.Time
}

func (r *autoReleaseClockRow) Scan(dest ...any) error {
	if len(dest) != 1 {
		return fmt.Errorf("autoReleaseClockRow: expected 1 destination, got %d", len(dest))
	}
	target, ok := dest[0].(*time.Time)
	if !ok {
		return fmt.Errorf("autoReleaseClockRow: destination is %T, want *time.Time", dest[0])
	}
	*target = r.now
	return nil
}

func newAutoReleaseOrder(deadline time.Time) *entity.Order {
	return &entity.Order{
		ID:            uuid.New(),
		BuyerID:       uuid.New(),
		SellerID:      uuid.New(),
		Status:        entity.StatusShipped,
		AutoReleaseAt: &deadline,
	}
}

func newAutoReleaseCompletionService(
	t *testing.T,
	order *entity.Order,
	refundGuard RefundReleaseGuard,
	resolutionGuard ResolutionCaseGuard,
) (*OrderCompletionService, *stubOrderRepo) {
	t.Helper()
	repo := &stubOrderRepo{
		getForUpdateFn: func(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.Order, error) {
			return order, nil
		},
	}
	svc := &OrderCompletionService{
		repo:               repo,
		ownership:          nil, // system caller short-circuits ownership checks
		refundReleaseGuard: refundGuard,
		resolutionGuard:    resolutionGuard,
		logger:             zaptest.NewLogger(t),
	}
	return svc, repo
}

// TestCompleteDueAutoRelease_RejectsExtensionCommittedAfterSelection is the
// race reproduction: the worker selected the order when the OLD deadline had
// passed, then the buyer's extension committed (+72h) before completion ran.
// Completion must fail closed and must not reach the release guard.
func TestCompleteDueAutoRelease_RejectsExtensionCommittedAfterSelection(t *testing.T) {
	checkAt := time.Now()
	oldDeadline := checkAt.Add(-time.Minute)   // the deadline used by worker selection
	newDeadline := checkAt.Add(72 * time.Hour) // committed extension

	order := newAutoReleaseOrder(oldDeadline)
	order.ConfirmationExtensionUsed = true
	order.AutoReleaseAt = &newDeadline

	releaseGuard := &stubRefundReleaseGuard{blocks: false}
	svc, repo := newAutoReleaseCompletionService(t, order, releaseGuard, noopResolutionGuard{})

	err := svc.CompleteDueAutoRelease(context.Background(), &autoReleaseClockTx{dbNow: checkAt}, order.ID)

	var notDue *entity.AutoReleaseNotDueError
	require.ErrorAs(t, err, &notDue)
	assert.Equal(t, newDeadline, *order.AutoReleaseAt, "extension deadline must remain the authority")
	assert.Equal(t, entity.StatusShipped, order.Status, "order status must not move on a rejected auto-release")
	assert.Nil(t, order.CompletedAt, "completion timestamp must stay nil")
	assert.Equal(t, 0, repo.updateStatusCalls, "no order state may be persisted")
	assert.False(t, releaseGuard.called, "the release guard/escrow path must not be consulted")
}

// TestCompleteDueAutoRelease_RejectsBeforeCurrentDeadline proves an order that
// is not yet due cannot auto-release even if a caller asks directly.
func TestCompleteDueAutoRelease_RejectsBeforeCurrentDeadline(t *testing.T) {
	checkAt := time.Now()
	deadline := checkAt.Add(time.Hour)

	order := newAutoReleaseOrder(deadline)
	releaseGuard := &stubRefundReleaseGuard{blocks: false}
	svc, repo := newAutoReleaseCompletionService(t, order, releaseGuard, noopResolutionGuard{})

	err := svc.CompleteDueAutoRelease(context.Background(), &autoReleaseClockTx{dbNow: checkAt}, order.ID)

	var notDue *entity.AutoReleaseNotDueError
	require.ErrorAs(t, err, &notDue)
	assert.Equal(t, entity.StatusShipped, order.Status)
	assert.Nil(t, order.CompletedAt)
	assert.Equal(t, 0, repo.updateStatusCalls)
	assert.False(t, releaseGuard.called, "no escrow/ledger path before the deadline")
}

// TestCompleteDueAutoRelease_RejectsMissingDeadline proves corrupt state fails
// closed instead of guessing an old selection time.
func TestCompleteDueAutoRelease_RejectsMissingDeadline(t *testing.T) {
	order := newAutoReleaseOrder(time.Now().Add(time.Hour))
	order.AutoReleaseAt = nil
	svc, repo := newAutoReleaseCompletionService(t, order, &stubRefundReleaseGuard{}, noopResolutionGuard{})

	err := svc.CompleteDueAutoRelease(context.Background(), &autoReleaseClockTx{dbNow: time.Now()}, order.ID)

	var missing *entity.AutoReleaseDeadlineMissingError
	require.ErrorAs(t, err, &missing)
	assert.Equal(t, 0, repo.updateStatusCalls)
}

// TestValidateAutoReleaseDue_NoExtensionPassedAndExtendedPassed locks the pure
// entity decision for both canonical due states:
//   - 5-day deadline passed without extension;
//   - one-time +3-day extension used and its new deadline passed.
func TestValidateAutoReleaseDue_NoExtensionPassedAndExtendedPassed(t *testing.T) {
	now := time.Now()

	noExtension := newAutoReleaseOrder(now.Add(-time.Minute))
	require.NoError(t, noExtension.ValidateAutoReleaseDue(now))

	extended := newAutoReleaseOrder(now.Add(-time.Minute))
	extended.ConfirmationExtensionUsed = true
	require.NoError(t, extended.ValidateAutoReleaseDue(now))
}

// TestValidateAutoReleaseDue_ExactDeadlineIsDue pins the boundary: at the
// deadline instant the order is due (not before).
func TestValidateAutoReleaseDue_ExactDeadlineIsDue(t *testing.T) {
	now := time.Now()
	order := newAutoReleaseOrder(now)
	require.NoError(t, order.ValidateAutoReleaseDue(now))
}

// TestCompleteDueAutoRelease_ActiveResolutionCaseStillBlocks proves the
// existing canonical guard remains in force on the auto-release path.
func TestCompleteDueAutoRelease_ActiveResolutionCaseStillBlocks(t *testing.T) {
	now := time.Now()
	order := newAutoReleaseOrder(now.Add(-time.Minute))
	releaseGuard := &stubRefundReleaseGuard{blocks: false}
	svc, repo := newAutoReleaseCompletionService(t, order, releaseGuard, activeResolutionGuard{})

	err := svc.CompleteDueAutoRelease(context.Background(), &autoReleaseClockTx{dbNow: now}, order.ID)

	require.ErrorIs(t, err, ErrResolutionCaseActive)
	assert.Equal(t, 0, repo.updateStatusCalls)
	assert.False(t, releaseGuard.called)
	assert.Equal(t, entity.StatusShipped, order.Status)
}

// TestExtendConfirmationPeriod_SecondExtensionRejected keeps the one-time
// extension invariant that protects the deadline authority.
func TestExtendConfirmationPeriod_SecondExtensionRejected(t *testing.T) {
	now := time.Now()
	order := newAutoReleaseOrder(now.Add(time.Hour))

	require.NoError(t, order.ExtendConfirmationPeriod())
	firstDeadline := *order.AutoReleaseAt
	require.True(t, order.ConfirmationExtensionUsed)

	err := order.ExtendConfirmationPeriod()
	require.Error(t, err)
	assert.Equal(t, firstDeadline, *order.AutoReleaseAt, "a rejected second extension must not move the deadline")
}
