//go:build integration

package application

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	resolutionEntity "github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	"github.com/hishumi/backend/internal/commerce/order/resolution/repository"
	"github.com/hishumi/backend/pkg/testdb"
)

// Admin decision is final. A repeated or stale decision must never create a
// second financial execution or overwrite the first outcome.
func TestAdminDecide_DuplicateDecisionDoesNotExecuteTwice(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAdminReview, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
	svc := newExecutionService(t, tdb, fx, refunds)

	first, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: resolutionEntity.AdminFullRefund,
	})
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, resolutionEntity.StatusResolvedRefund, first.Status)
	assert.Equal(t, 1, refunds.calls)

	eventsAfterFirst := countCaseEvents(t, tdb, fx.caseID)

	second, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: resolutionEntity.AdminProductPriceRefund,
	})
	require.Error(t, err)
	var alreadyFinal *resolutionEntity.ErrAlreadyDecided
	require.True(t, errors.As(err, &alreadyFinal), "want ErrAlreadyDecided, got %v", err)
	assert.Nil(t, second)
	assert.Equal(t, 1, refunds.calls, "duplicate decision must not execute again")
	assert.Equal(t, eventsAfterFirst, countCaseEvents(t, tdb, fx.caseID),
		"duplicate decision must not append another decision event")

	persisted := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.StatusResolvedRefund, persisted.Status,
		"the first decision remains authoritative")
}

func TestAdminDecide_RejectsStaleCaseStatus(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	for _, status := range []resolutionEntity.Status{
		resolutionEntity.StatusAwaitingSeller,
		resolutionEntity.StatusResolvedRefund,
		resolutionEntity.StatusResolvedProductRefund,
		resolutionEntity.StatusResolvedRelease,
	} {
		t.Run(string(status), func(t *testing.T) {
			fx := seedExecutionCaseAmounts(t, tdb, status, 10000, 2000, 1000)
			refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundPending}}
			svc := newExecutionService(t, tdb, fx, refunds)

			cs, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
				Decision: resolutionEntity.AdminFullRefund,
			})
			require.Error(t, err)
			var alreadyFinal *resolutionEntity.ErrAlreadyDecided
			require.True(t, errors.As(err, &alreadyFinal), "want ErrAlreadyDecided, got %v", err)
			assert.Nil(t, cs)
			assert.Zero(t, refunds.calls)
			assert.Equal(t, status, loadExecutionCase(t, tdb, fx.caseID).Status)
		})
	}
}

func TestAdminResolutionList_ReturnsEscalatedCase(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	adminReview := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAdminReview, 10000, 2000, 1000)
	awaitingSeller := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	// Give the model a usable service; List reads the canonical repository.
	svc := newExecutionService(t, tdb, adminReview, &scriptedRefundExecutor{})

	status := string(resolutionEntity.StatusAdminReview)
	cases, total, err := svc.List(context.Background(), repository.ListFilters{
		Status: &status,
		Limit:  50,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, cases, 1)
	assert.Equal(t, adminReview.caseID, cases[0].ID)
	assert.Equal(t, adminReview.orderID, cases[0].OrderID)
	assert.Equal(t, resolutionEntity.StatusAdminReview, cases[0].Status)
	assert.NotEqual(t, awaitingSeller.caseID, cases[0].ID)

	detail, err := svc.GetCase(context.Background(), adminReview.caseID)
	require.NoError(t, err)
	require.NotNil(t, detail)
	assert.Equal(t, adminReview.caseID, detail.ID)
	assert.Equal(t, resolutionEntity.ReasonItemDamaged, detail.ReasonCode)
}
