//go:build integration

package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/capability"
	capentity "github.com/hishumi/backend/internal/platform/capability/entity"
	"github.com/hishumi/backend/pkg/testdb"
)

// disputeAdminContext carries a server-resolved Actor holding
// finance.resolution.manage: the service boundary reads ONLY this, never the
// adminID parameter and never any user-controlled input.
func disputeAdminContext() context.Context {
	return capability.WithActor(context.Background(), &capentity.Actor{
		ID:           uuid.New(),
		Role:         "admin",
		Capabilities: []string{capability.CapFinanceResolutionManage.String()},
	})
}

// disputeIncapableContext carries a server-resolved Actor WITHOUT the dispute
// capability (same shape as a real non-privileged admin session).
func disputeIncapableContext() context.Context {
	return capability.WithActor(context.Background(), &capentity.Actor{
		ID:           uuid.New(),
		Role:         "admin",
		Capabilities: []string{"governance.alert.read"},
	})
}

// TestAdminDecide_RequiresDisputeCapability pins the service boundary:
// capable admin decides; missing actor or missing capability is rejected
// before any state changes, even when the adminID parameter names a real user.
func TestAdminDecide_RequiresDisputeCapability(t *testing.T) {
	t.Run("capable admin can decide", func(t *testing.T) {
		tdb, cleanup := testdb.SetupDB(t)
		defer cleanup()

		fx := seedExecutionCaseAmounts(t, tdb, entity.StatusAdminReview, 10000, 2000, 1000)
		refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
		svc := newExecutionService(t, tdb, fx, refunds)

		cs, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
			Decision: entity.AdminFullRefund,
		})
		require.NoError(t, err)
		require.NotNil(t, cs)
		assert.Equal(t, entity.StatusResolvedRefund, cs.Status)
	})

	t.Run("missing actor is rejected without state change", func(t *testing.T) {
		tdb, cleanup := testdb.SetupDB(t)
		defer cleanup()

		fx := seedExecutionCaseAmounts(t, tdb, entity.StatusAdminReview, 10000, 2000, 1000)
		refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
		svc := newExecutionService(t, tdb, fx, refunds)

		cs, err := svc.AdminDecide(context.Background(), fx.caseID, fx.buyerID, AdminDecisionInput{
			Decision: entity.AdminFullRefund,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, auth.ErrUnauthorized)
		assert.Nil(t, cs)
		assert.Zero(t, refunds.calls)
		assert.Equal(t, entity.StatusAdminReview, loadExecutionCase(t, tdb, fx.caseID).Status)
	})

	t.Run("adminID parameter alone confers nothing", func(t *testing.T) {
		tdb, cleanup := testdb.SetupDB(t)
		defer cleanup()

		fx := seedExecutionCaseAmounts(t, tdb, entity.StatusAdminReview, 10000, 2000, 1000)
		refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
		svc := newExecutionService(t, tdb, fx, refunds)

		// The caller names a real participant as adminID but carries no
		// capability: the service must still reject.
		cs, err := svc.AdminDecide(disputeIncapableContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
			Decision: entity.AdminFullRefund,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, auth.ErrUnauthorized)
		assert.Nil(t, cs)
		assert.Zero(t, refunds.calls)
		assert.Equal(t, entity.StatusAdminReview, loadExecutionCase(t, tdb, fx.caseID).Status)
	})
}

// TestAdminRetrySettlement_RequiresDisputeCapability pins the retry boundary:
// capable retry settles idempotently; incapable retry is rejected; and a retry
// against a case with no final decision fails without minting one.
func TestAdminRetrySettlement_RequiresDisputeCapability(t *testing.T) {
	t.Run("capable retry settles idempotently", func(t *testing.T) {
		tdb, cleanup := testdb.SetupDB(t)
		defer cleanup()

		fx := seedExecutionCaseAmounts(t, tdb, entity.StatusAdminReview, 10000, 2000, 1000)
		refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
		svc := newExecutionService(t, tdb, fx, refunds)

		decided, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
			Decision: entity.AdminFullRefund,
		})
		require.NoError(t, err)
		require.NotNil(t, decided)
		firstCalls := refunds.calls

		retried, err := svc.AdminRetrySettlement(disputeAdminContext(), fx.caseID)
		require.NoError(t, err)
		require.NotNil(t, retried)
		assert.Equal(t, firstCalls, refunds.calls, "settled case retry must not execute again")
	})

	t.Run("incapable retry is rejected", func(t *testing.T) {
		tdb, cleanup := testdb.SetupDB(t)
		defer cleanup()

		fx := seedExecutionCaseAmounts(t, tdb, entity.StatusAdminReview, 10000, 2000, 1000)
		refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
		svc := newExecutionService(t, tdb, fx, refunds)

		cs, err := svc.AdminRetrySettlement(disputeIncapableContext(), fx.caseID)
		require.Error(t, err)
		assert.ErrorIs(t, err, auth.ErrUnauthorized)
		assert.Nil(t, cs)
	})

	t.Run("retry cannot mint a decision on a non-final case", func(t *testing.T) {
		tdb, cleanup := testdb.SetupDB(t)
		defer cleanup()

		fx := seedExecutionCaseAmounts(t, tdb, entity.StatusAwaitingSeller, 10000, 2000, 1000)
		refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
		svc := newExecutionService(t, tdb, fx, refunds)

		cs, err := svc.AdminRetrySettlement(disputeAdminContext(), fx.caseID)
		require.Error(t, err, "no final decision exists to execute")
		assert.Nil(t, cs)
		assert.Equal(t, entity.StatusAwaitingSeller, loadExecutionCase(t, tdb, fx.caseID).Status)
		assert.Zero(t, refunds.calls)
	})
}

// TestExecute_InternalSettlementNeedsNoAdminCapability pins the split between
// admin authorization and internal execution: the internal executor still runs
// under trusted flows (seller-accepted settlement here) without an admin
// capability in ctx, while AdminDecide on the same case stays gated.
func TestExecute_InternalSettlementNeedsNoAdminCapability(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	fx := seedExecutionCaseAmounts(t, tdb, entity.StatusAdminReview, 10000, 2000, 1000)
	pending := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
	svc := newExecutionService(t, tdb, fx, pending)

	decided, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: entity.AdminFullRefund,
	})
	require.NoError(t, err)
	require.NotNil(t, decided)

	// Internal settlement continuation carries no admin capability (for
	// example a worker or gateway-driven retry reusing the decision ctx).
	succeeded := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
	internalSvc := newExecutionService(t, tdb, fx, succeeded)
	settled, err := internalSvc.Execute(context.Background(), fx.caseID)
	require.NoError(t, err)
	require.NotNil(t, settled)
	assert.Equal(t, 1, succeeded.calls)
}
