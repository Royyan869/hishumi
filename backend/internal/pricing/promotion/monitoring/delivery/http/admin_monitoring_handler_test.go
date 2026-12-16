package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	monitoringRepo "github.com/hishumi/backend/internal/pricing/promotion/monitoring/repository"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// ============================================================================
// Fakes and helpers
// ============================================================================

type fakeMonitoringRepository struct {
	listResult *monitoringRepo.ListResult
	listErr    error
	detail     *monitoringRepo.ContractDetail
	detailErr  error

	listCalls   int
	detailCalls int
	gotFilter   monitoringRepo.ListFilter
	gotID       uuid.UUID
}

func (f *fakeMonitoringRepository) ListContracts(
	_ context.Context,
	filter monitoringRepo.ListFilter,
) (*monitoringRepo.ListResult, error) {
	f.listCalls++
	f.gotFilter = filter
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.listResult == nil {
		return &monitoringRepo.ListResult{
			Contracts:    []monitoringRepo.ContractListItem{},
			StatusCounts: []monitoringRepo.StatusCount{},
		}, nil
	}
	return f.listResult, nil
}

func (f *fakeMonitoringRepository) GetContract(
	_ context.Context,
	contractID uuid.UUID,
) (*monitoringRepo.ContractDetail, error) {
	f.detailCalls++
	f.gotID = contractID
	if f.detailErr != nil {
		return nil, f.detailErr
	}
	return f.detail, nil
}

func newTestHandler(t *testing.T, repo monitoringRepo.AdminMonitoringRepository) *AdminMonitoringHandler {
	t.Helper()
	return NewAdminMonitoringHandler(repo, zaptest.NewLogger(t))
}

func monitoringActor(caps ...string) *capabilityEntity.Actor {
	return &capabilityEntity.Actor{
		ID:           uuid.New(),
		Role:         "admin",
		Capabilities: caps,
	}
}

func makeListContext(query string, actor *capabilityEntity.Actor) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/promotions/contracts"+query, nil)
	if actor != nil {
		req = req.WithContext(capability.WithActor(req.Context(), actor))
	}
	c.Request = req
	return c, w
}

func makeDetailContext(id string, actor *capabilityEntity.Actor) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/promotions/contracts/"+id, nil)
	if actor != nil {
		req = req.WithContext(capability.WithActor(req.Context(), actor))
	}
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: id}}
	return c, w
}

type responseEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func decodeEnvelope(t *testing.T, w *httptest.ResponseRecorder) responseEnvelope {
	t.Helper()
	var env responseEnvelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return env
}

func timePtr(t time.Time) *time.Time { return &t }

func sampleListItem() monitoringRepo.ContractListItem {
	created := time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC)
	start := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	finish := time.Date(2026, 1, 13, 9, 0, 0, 0, time.UTC)
	finalized := time.Date(2026, 1, 13, 9, 5, 0, 0, time.UTC)
	username := "seller-one"
	fundingStatus := "paid"
	return monitoringRepo.ContractListItem{
		ContractID:                            uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		SellerID:                              uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		SellerEmail:                           "seller@example.com",
		SellerUsername:                        &username,
		Kind:                                  "internal",
		Status:                                "finalized",
		CreatedAt:                             created,
		PlannedStart:                          timePtr(start),
		PlannedFinish:                         timePtr(finish),
		FinalizedAt:                           timePtr(finalized),
		BudgetRupiah:                          30_000,
		CPMRupiah:                             500,
		DurationDays:                          3,
		CreditAppliedRupiah:                   10_000,
		AmountDueRupiah:                       20_000,
		FundingStatus:                         &fundingStatus,
		DirectFundedRupiah:                    20_000,
		CreditFundedRupiah:                    10_000,
		AllocationBalanceRupiah:               0,
		AllocationAccountID:                   uuid.MustParse("33333333-3333-3333-3333-333333333333"),
		QVICount:                              2,
		QVIChargeRupiah:                       1,
		ReleasedToCreditRupiah:                9_999,
		ReleasedToRefundPendingRupiah:         20_000,
		PastPlannedFinishAwaitingFinalization: false,
	}
}

func sampleDetail() *monitoringRepo.ContractDetail {
	return &monitoringRepo.ContractDetail{
		Contract: sampleListItem(),
		QVIPeriod: []monitoringRepo.QVIPeriodPoint{
			{Date: "2026-01-10", Count: 1, ChargeRupiah: 0},
			{Date: "2026-01-11", Count: 1, ChargeRupiah: 1},
		},
		QVISurfaces: []monitoringRepo.QVISurfaceBreakdown{
			{Surface: "feed", Placement: "feed_slot_1", Count: 2, ChargeRupiah: 1},
		},
		DeliveryEvents: monitoringRepo.DeliveryEventCounts{
			Included:   1,
			Impression: 1,
			Click:      0,
		},
		Tickets: []monitoringRepo.TicketStatusCount{
			{Status: "consumed", Count: 2},
			{Status: "invalidated", Count: 1},
		},
		Targets: []monitoringRepo.ContractTarget{
			{
				TargetType: "for_sale",
				TargetID:   uuid.MustParse("44444444-4444-4444-4444-444444444444"),
				Position:   0,
				AddedAt:    time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC),
			},
		},
		Geographies: []monitoringRepo.ContractGeography{
			{CityID: "3171", CityName: "Jakarta Pusat", ProvinceID: "31"},
		},
		Billing: &monitoringRepo.BillingInfo{
			ID:          uuid.MustParse("55555555-5555-5555-5555-555555555555"),
			Status:      "paid",
			GrossAmount: 20_000,
			CreatedAt:   time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC),
			UpdatedAt:   time.Date(2026, 1, 10, 8, 1, 0, 0, time.UTC),
		},
		LateCaptureRefundRupiah: 0,
		QVIChargeLedgerRupiah:   1,
	}
}

// ============================================================================
// Authorization
// ============================================================================

func TestListContracts_RequiresActorAndCapability(t *testing.T) {
	h := newTestHandler(t, &fakeMonitoringRepository{})

	c, w := makeListContext("", nil)
	h.ListContracts(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	c, w = makeListContext("", monitoringActor("config.view"))
	h.ListContracts(c)
	assert.Equal(t, http.StatusForbidden, w.Code)

	c, w = makeListContext("", monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.ListContracts(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestGetContract_RequiresActorAndCapability(t *testing.T) {
	repo := &fakeMonitoringRepository{detail: sampleDetail()}
	h := newTestHandler(t, repo)
	id := sampleListItem().ContractID.String()

	c, w := makeDetailContext(id, nil)
	h.GetContract(c)
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	c, w = makeDetailContext(id, monitoringActor("config.view"))
	h.GetContract(c)
	assert.Equal(t, http.StatusForbidden, w.Code)

	c, w = makeDetailContext(id, monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.GetContract(c)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ============================================================================
// List response
// ============================================================================

func TestListContracts_Success(t *testing.T) {
	item := sampleListItem()
	repo := &fakeMonitoringRepository{
		listResult: &monitoringRepo.ListResult{
			Contracts:  []monitoringRepo.ContractListItem{item},
			TotalCount: 3,
			StatusCounts: []monitoringRepo.StatusCount{
				{Status: "active", Count: 1},
				{Status: "finalized", Count: 2},
			},
		},
	}
	h := newTestHandler(t, repo)

	c, w := makeListContext("", monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.ListContracts(c)
	require.Equal(t, http.StatusOK, w.Code)

	env := decodeEnvelope(t, w)
	require.True(t, env.Success)

	var data struct {
		Contracts []struct {
			ContractID                            string  `json:"contract_id"`
			SellerID                              string  `json:"seller_id"`
			SellerUsername                        *string `json:"seller_username"`
			Kind                                  string  `json:"kind"`
			Status                                string  `json:"status"`
			BudgetRupiah                          int64   `json:"budget_rupiah"`
			CPMRupiah                             int64   `json:"cpm_rupiah"`
			FundingStatus                         *string `json:"funding_status"`
			DirectFundedRupiah                    int64   `json:"direct_funded_rupiah"`
			CreditFundedRupiah                    int64   `json:"credit_funded_rupiah"`
			AllocationBalanceRupiah               int64   `json:"allocation_balance_rupiah"`
			QVICount                              int64   `json:"qvi_count"`
			QVIChargeRupiah                       int64   `json:"qvi_charge_rupiah"`
			ReleasedToCreditRupiah                int64   `json:"released_to_credit_rupiah"`
			ReleasedToRefundPendingRupiah         int64   `json:"released_to_refund_pending_rupiah"`
			PastPlannedFinishAwaitingFinalization bool    `json:"past_planned_finish_awaiting_finalization"`
		} `json:"contracts"`
		TotalCount   int64 `json:"total_count"`
		StatusCounts []struct {
			Status string `json:"status"`
			Count  int64  `json:"count"`
		} `json:"status_counts"`
		Page     int `json:"page"`
		PageSize int `json:"page_size"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &data))

	require.Len(t, data.Contracts, 1)
	got := data.Contracts[0]
	assert.Equal(t, item.ContractID.String(), got.ContractID)
	assert.Equal(t, item.SellerID.String(), got.SellerID)
	assert.Equal(t, "internal", got.Kind)
	assert.Equal(t, "finalized", got.Status)
	assert.Equal(t, int64(30_000), got.BudgetRupiah)
	assert.Equal(t, int64(500), got.CPMRupiah)
	assert.Equal(t, "paid", *got.FundingStatus)
	assert.Equal(t, int64(20_000), got.DirectFundedRupiah)
	assert.Equal(t, int64(10_000), got.CreditFundedRupiah)
	assert.Equal(t, int64(0), got.AllocationBalanceRupiah)
	assert.Equal(t, int64(2), got.QVICount)
	assert.Equal(t, int64(1), got.QVIChargeRupiah)
	assert.Equal(t, int64(9_999), got.ReleasedToCreditRupiah)
	assert.Equal(t, int64(20_000), got.ReleasedToRefundPendingRupiah)
	assert.False(t, got.PastPlannedFinishAwaitingFinalization)

	assert.Equal(t, int64(3), data.TotalCount)
	assert.Equal(t, 1, data.Page)
	assert.Equal(t, 20, data.PageSize)

	// Every canonical status is present (zero-filled), and no `expired` status
	// is invented.
	statusCounts := map[string]int64{}
	for _, sc := range data.StatusCounts {
		statusCounts[sc.Status] = sc.Count
	}
	assert.Equal(t, map[string]int64{
		"prepared":   0,
		"active":     1,
		"paused":     0,
		"finalizing": 0,
		"finalized":  2,
	}, statusCounts)

	body := w.Body.String()
	assert.NotContains(t, body, "viewer_id")
	assert.NotContains(t, body, "evidence_id")
}

// Paused and terminal lifecycle facts are backend-owned and must survive the
// admin monitoring wire projection without deriving a pause cause.
func TestListContracts_ProjectsPausedAndTerminalLifecycleFacts(t *testing.T) {
	pausedAt := time.Date(2026, 1, 12, 8, 0, 0, 0, time.UTC)
	pauseReason := "TARGET_INELIGIBLE"
	terminalReason := "ADMIN_STOPPED"
	paused := sampleListItem()
	paused.Status = "paused"
	paused.PausedAt = timePtr(pausedAt)
	paused.TotalPausedSeconds = 7_200
	paused.PauseReason = &pauseReason
	paused.FinalizedAt = nil
	paused.TerminalReason = nil

	stopped := sampleListItem()
	stopped.TerminalReason = &terminalReason

	repo := &fakeMonitoringRepository{
		listResult: &monitoringRepo.ListResult{
			Contracts:  []monitoringRepo.ContractListItem{paused, stopped},
			TotalCount: 2,
		},
	}
	h := newTestHandler(t, repo)

	c, w := makeListContext("", monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.ListContracts(c)
	require.Equal(t, http.StatusOK, w.Code)

	var data struct {
		Contracts []struct {
			Status             string  `json:"status"`
			PausedAt           *string `json:"paused_at"`
			TotalPausedSeconds int64   `json:"total_paused_seconds"`
			PauseReason        *string `json:"pause_reason"`
			TerminalReason     *string `json:"terminal_reason"`
		} `json:"contracts"`
	}
	require.NoError(t, json.Unmarshal(decodeEnvelope(t, w).Data, &data))
	require.Len(t, data.Contracts, 2)

	assert.Equal(t, "paused", data.Contracts[0].Status)
	require.NotNil(t, data.Contracts[0].PausedAt)
	assert.Equal(t, "2026-01-12T08:00:00Z", *data.Contracts[0].PausedAt)
	assert.Equal(t, int64(7_200), data.Contracts[0].TotalPausedSeconds)
	require.NotNil(t, data.Contracts[0].PauseReason)
	assert.Equal(t, "TARGET_INELIGIBLE", *data.Contracts[0].PauseReason)
	assert.Nil(t, data.Contracts[0].TerminalReason)

	require.NotNil(t, data.Contracts[1].TerminalReason)
	assert.Equal(t, "ADMIN_STOPPED", *data.Contracts[1].TerminalReason)
	assert.Nil(t, data.Contracts[1].PauseReason, "terminal reason must not be reused as pause reason")
}

func TestListContracts_ParsesFiltersAndPagination(t *testing.T) {
	repo := &fakeMonitoringRepository{}
	h := newTestHandler(t, repo)
	sellerID := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	c, w := makeListContext(
		"?page=2&page_size=10&status=active&kind=internal&seller_id="+sellerID.String()+
			"&created_from=2026-01-01&created_to=2026-01-31",
		monitoringActor(capability.CapFinanceWithdrawRead.String()),
	)
	h.ListContracts(c)
	require.Equal(t, http.StatusOK, w.Code)

	assert.Equal(t, 1, repo.listCalls)
	assert.Equal(t, 2, repo.gotFilter.Page)
	assert.Equal(t, 10, repo.gotFilter.PageSize)
	assert.Equal(t, "active", repo.gotFilter.Status)
	assert.Equal(t, "internal", repo.gotFilter.Kind)
	require.NotNil(t, repo.gotFilter.SellerID)
	assert.Equal(t, sellerID, *repo.gotFilter.SellerID)

	require.NotNil(t, repo.gotFilter.CreatedFrom)
	assert.True(t, repo.gotFilter.CreatedFrom.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)))
	require.NotNil(t, repo.gotFilter.CreatedTo)
	assert.True(t, repo.gotFilter.CreatedTo.Equal(time.Date(2026, 1, 31, 23, 59, 59, 999999999, time.UTC)))
}

// A paused campaign is a canonical lifecycle status and must be filterable,
// not only visible in an unfiltered page.
func TestListContracts_AcceptsPausedStatusFilter(t *testing.T) {
	repo := &fakeMonitoringRepository{}
	h := newTestHandler(t, repo)

	c, w := makeListContext("?status=paused", monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.ListContracts(c)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "paused", repo.gotFilter.Status)
}

func TestListContracts_ClampsPageSize(t *testing.T) {
	repo := &fakeMonitoringRepository{}
	h := newTestHandler(t, repo)

	c, w := makeListContext("?page_size=500", monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.ListContracts(c)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, maxMonitoringPageSize, repo.gotFilter.PageSize)
}

func TestListContracts_RejectsInvalidFilters(t *testing.T) {
	cases := map[string]string{
		"status":       "?status=expired",
		"kind":         "?kind=package",
		"seller_id":    "?seller_id=not-a-uuid",
		"created_from": "?created_from=yesterday",
		"created_to":   "?created_to=not-a-date",
		"range":        "?created_from=2026-02-01&created_to=2026-01-01",
	}

	for name, query := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &fakeMonitoringRepository{}
			h := newTestHandler(t, repo)
			c, w := makeListContext(query, monitoringActor(capability.CapFinanceWithdrawRead.String()))
			h.ListContracts(c)
			assert.Equal(t, http.StatusBadRequest, w.Code, "query: %s", query)
			assert.Equal(t, 0, repo.listCalls)
		})
	}
}

// ============================================================================
// Detail response
// ============================================================================

func TestGetContract_Success(t *testing.T) {
	detail := sampleDetail()
	repo := &fakeMonitoringRepository{detail: detail}
	h := newTestHandler(t, repo)

	c, w := makeDetailContext(detail.Contract.ContractID.String(), monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.GetContract(c)
	require.Equal(t, http.StatusOK, w.Code)

	env := decodeEnvelope(t, w)
	require.True(t, env.Success)
	assert.Equal(t, detail.Contract.ContractID, repo.gotID)

	var data struct {
		Contract struct {
			ContractID                    string  `json:"contract_id"`
			Status                        string  `json:"status"`
			BudgetRupiah                  int64   `json:"budget_rupiah"`
			FundingStatus                 *string `json:"funding_status"`
			AllocationBalanceRupiah       int64   `json:"allocation_balance_rupiah"`
			QVICount                      int64   `json:"qvi_count"`
			QVIChargeRupiah               int64   `json:"qvi_charge_rupiah"`
			ReleasedToCreditRupiah        int64   `json:"released_to_credit_rupiah"`
			ReleasedToRefundPendingRupiah int64   `json:"released_to_refund_pending_rupiah"`
			AllocationAccountID           string  `json:"allocation_account_id"`
			QVIPeriod                     []struct {
				Date         string `json:"date"`
				Count        int64  `json:"count"`
				ChargeRupiah int64  `json:"charge_rupiah"`
			} `json:"qvi_period"`
			QVIBySurface []struct {
				Surface      string `json:"surface"`
				Placement    string `json:"placement"`
				Count        int64  `json:"count"`
				ChargeRupiah int64  `json:"charge_rupiah"`
			} `json:"qvi_by_surface"`
			DeliveryEvents struct {
				Included   int64 `json:"included_count"`
				Impression int64 `json:"impression_count"`
				Click      int64 `json:"click_count"`
			} `json:"delivery_events"`
			TicketCounts []struct {
				Status string `json:"status"`
				Count  int64  `json:"count"`
			} `json:"ticket_counts"`
			Targets []struct {
				TargetType string `json:"target_type"`
			} `json:"targets"`
			Geographies []struct {
				CityID string `json:"city_id"`
			} `json:"geographies"`
			Billing *struct {
				Status      string `json:"status"`
				GrossAmount int64  `json:"gross_amount"`
			} `json:"billing"`
			LateCaptureRefundRupiah int64 `json:"late_capture_refund_rupiah"`
			QVIChargeLedgerRupiah   int64 `json:"qvi_charge_ledger_rupiah"`
		} `json:"contract"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &data))

	got := data.Contract
	assert.Equal(t, detail.Contract.ContractID.String(), got.ContractID)
	assert.Equal(t, "finalized", got.Status)
	assert.Equal(t, int64(30_000), got.BudgetRupiah)
	assert.Equal(t, "paid", *got.FundingStatus)
	assert.Equal(t, int64(0), got.AllocationBalanceRupiah)
	assert.Equal(t, int64(2), got.QVICount)
	assert.Equal(t, int64(1), got.QVIChargeRupiah)
	assert.Equal(t, int64(9_999), got.ReleasedToCreditRupiah)
	assert.Equal(t, int64(20_000), got.ReleasedToRefundPendingRupiah)
	assert.Equal(t, detail.Contract.AllocationAccountID.String(), got.AllocationAccountID)

	require.Len(t, got.QVIPeriod, 2)
	assert.Equal(t, "2026-01-10", got.QVIPeriod[0].Date)
	require.Len(t, got.QVIBySurface, 1)
	assert.Equal(t, "feed", got.QVIBySurface[0].Surface)
	assert.Equal(t, "feed_slot_1", got.QVIBySurface[0].Placement)
	assert.Equal(t, int64(1), got.DeliveryEvents.Included)
	assert.Equal(t, int64(1), got.DeliveryEvents.Impression)
	assert.Equal(t, int64(0), got.DeliveryEvents.Click)

	ticketCounts := map[string]int64{}
	for _, tc := range got.TicketCounts {
		ticketCounts[tc.Status] = tc.Count
	}
	assert.Equal(t, int64(0), ticketCounts["issued"])
	assert.Equal(t, int64(2), ticketCounts["consumed"])
	assert.Equal(t, int64(1), ticketCounts["invalidated"])

	assert.Len(t, got.Targets, 1)
	assert.Len(t, got.Geographies, 1)
	require.NotNil(t, got.Billing)
	assert.Equal(t, "paid", got.Billing.Status)
	assert.Equal(t, int64(20_000), got.Billing.GrossAmount)
	assert.Equal(t, int64(0), got.LateCaptureRefundRupiah)
	assert.Equal(t, int64(1), got.QVIChargeLedgerRupiah)

	body := w.Body.String()
	assert.NotContains(t, body, "viewer_id")
	assert.NotContains(t, body, "evidence_id")
	assert.NotContains(t, body, "finalization_reason")
}

func TestGetContract_ProjectsPauseReasonSeparatelyFromTerminalReason(t *testing.T) {
	detail := sampleDetail()
	reason := "SELLER_REQUESTED"
	detail.Contract.Status = "paused"
	detail.Contract.FinalizedAt = nil
	detail.Contract.PauseReason = &reason
	detail.Contract.TerminalReason = nil

	repo := &fakeMonitoringRepository{detail: detail}
	h := newTestHandler(t, repo)

	c, w := makeDetailContext(detail.Contract.ContractID.String(), monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.GetContract(c)
	require.Equal(t, http.StatusOK, w.Code)

	var data struct {
		Contract struct {
			Status         string  `json:"status"`
			PauseReason    *string `json:"pause_reason"`
			TerminalReason *string `json:"terminal_reason"`
		} `json:"contract"`
	}
	require.NoError(t, json.Unmarshal(decodeEnvelope(t, w).Data, &data))
	require.Equal(t, "paused", data.Contract.Status)
	require.NotNil(t, data.Contract.PauseReason)
	assert.Equal(t, "SELLER_REQUESTED", *data.Contract.PauseReason)
	assert.Nil(t, data.Contract.TerminalReason, "pause_reason must not populate terminal_reason")
}

func TestGetContract_NotFound(t *testing.T) {
	repo := &fakeMonitoringRepository{detailErr: monitoringRepo.ErrContractNotFound}
	h := newTestHandler(t, repo)

	c, w := makeDetailContext(uuid.New().String(), monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.GetContract(c)
	require.Equal(t, http.StatusNotFound, w.Code)

	env := decodeEnvelope(t, w)
	require.NotNil(t, env.Error)
	assert.Equal(t, "CONTRACT_NOT_FOUND", env.Error.Code)
}

func TestGetContract_InternalError(t *testing.T) {
	repo := &fakeMonitoringRepository{detailErr: assert.AnError}
	h := newTestHandler(t, repo)

	c, w := makeDetailContext(uuid.New().String(), monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.GetContract(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestGetContract_InvalidID(t *testing.T) {
	repo := &fakeMonitoringRepository{}
	h := newTestHandler(t, repo)

	c, w := makeDetailContext("not-a-uuid", monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.GetContract(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, 0, repo.detailCalls)
}

func TestSensitiveFieldsNeverSerialized(t *testing.T) {
	repo := &fakeMonitoringRepository{detail: sampleDetail()}
	h := newTestHandler(t, repo)

	c, w := makeDetailContext(sampleListItem().ContractID.String(), monitoringActor(capability.CapFinanceWithdrawRead.String()))
	h.GetContract(c)
	require.Equal(t, http.StatusOK, w.Code)

	body := strings.ToLower(w.Body.String())
	assert.NotContains(t, body, "viewer_id")
	assert.NotContains(t, body, "evidence_id")
}
