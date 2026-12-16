// Package http exposes the READ-ONLY Admin Promotion monitoring surface.
//
// These endpoints have no lifecycle or financial authority:
//   - every repository call is a SELECT
//   - no FOR UPDATE, no contract transition, no ledger movement
//   - QVI is the only billing impression; included/impression/click are
//     reported separately and never folded into a QVI metric
//   - allocation balance is read from financial_accounts.balance
//   - finalization reason is not exposed because no canonical source exists
package http

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/platform/capability"
	"github.com/hishumi/backend/internal/platform/response"
	monitoringRepo "github.com/hishumi/backend/internal/pricing/promotion/monitoring/repository"
)

const (
	defaultMonitoringPageSize = 20
	maxMonitoringPageSize     = 100
)

// canonicalContractStatuses mirrors promotion_contracts.status. A stopped
// campaign is finalized with a terminal_reason, never a `stopped` status.
var canonicalContractStatuses = []string{"prepared", "active", "paused", "finalizing", "finalized"}

var canonicalTicketStatuses = []string{"issued", "consumed", "invalidated"}

// AdminMonitoringHandler serves the read-only Admin Promotion monitoring
// endpoints. It performs its own capability check (defense-in-depth) in
// addition to the route middleware.
type AdminMonitoringHandler struct {
	repo monitoringRepo.AdminMonitoringRepository
	log  *zap.Logger
}

// NewAdminMonitoringHandler wires the read-only Admin monitoring handler.
func NewAdminMonitoringHandler(
	repo monitoringRepo.AdminMonitoringRepository,
	log *zap.Logger,
) *AdminMonitoringHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &AdminMonitoringHandler{repo: repo, log: log}
}

// ============================================================================
// RESPONSE DTOs
// ============================================================================

// ContractListItemResponse is one contract row with pre-aggregated monitoring
// facts. No audience identity (viewer_id) or QVI evidence identity is exposed.
type ContractListItemResponse struct {
	ContractID     string  `json:"contract_id"`
	SellerID       string  `json:"seller_id"`
	SellerUsername *string `json:"seller_username"`
	SellerEmail    string  `json:"seller_email"`

	Kind   string `json:"kind"`
	Status string `json:"status"`

	CreatedAt     string  `json:"created_at"`
	PlannedStart  *string `json:"planned_start"`
	PlannedFinish *string `json:"planned_finish"`
	FinalizedAt   *string `json:"finalized_at"`

	// Pause / terminal detail. Admin sees the full truth (owner decision D10):
	// sellers get friendly copy, admins get the exact reason plus timing.
	PausedAt           *string `json:"paused_at"`
	TotalPausedSeconds int64   `json:"total_paused_seconds"`
	PauseReason        *string `json:"pause_reason"`
	TerminalReason     *string `json:"terminal_reason"`

	BudgetRupiah        int64 `json:"budget_rupiah"`
	CPMRupiah           int64 `json:"cpm_rupiah"`
	DurationDays        int64 `json:"duration_days"`
	CreditAppliedRupiah int64 `json:"credit_applied_rupiah"`
	AmountDueRupiah     int64 `json:"amount_due_rupiah"`

	FundingStatus      *string `json:"funding_status"`
	DirectFundedRupiah int64   `json:"direct_funded_rupiah"`
	CreditFundedRupiah int64   `json:"credit_funded_rupiah"`

	AllocationBalanceRupiah int64 `json:"allocation_balance_rupiah"`

	QVICount        int64 `json:"qvi_count"`
	QVIChargeRupiah int64 `json:"qvi_charge_rupiah"`

	ReleasedToCreditRupiah        int64 `json:"released_to_credit_rupiah"`
	ReleasedToRefundPendingRupiah int64 `json:"released_to_refund_pending_rupiah"`

	PastPlannedFinishAwaitingFinalization bool `json:"past_planned_finish_awaiting_finalization"`
}

type statusCountResponse struct {
	Status string `json:"status"`
	Count  int64  `json:"count"`
}

type qviPeriodResponse struct {
	Date         string `json:"date"`
	Count        int64  `json:"count"`
	ChargeRupiah int64  `json:"charge_rupiah"`
}

type qviSurfaceResponse struct {
	Surface      string `json:"surface"`
	Placement    string `json:"placement"`
	Count        int64  `json:"count"`
	ChargeRupiah int64  `json:"charge_rupiah"`
}

type deliveryEventCountsResponse struct {
	Included   int64 `json:"included_count"`
	Impression int64 `json:"impression_count"`
	Click      int64 `json:"click_count"`
}

type ticketStatusResponse struct {
	Status string `json:"status"`
	Count  int64  `json:"count"`
}

type targetResponse struct {
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	Position   int    `json:"position"`
	AddedAt    string `json:"added_at"`
}

type geographyResponse struct {
	CityID     string `json:"city_id"`
	CityName   string `json:"city_name"`
	ProvinceID string `json:"province_id"`
}

type billingResponse struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	GrossAmount int64  `json:"gross_amount"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// ContractDetailResponse extends the list row with the 1:N monitoring
// projections. finalization_reason is intentionally absent.
type ContractDetailResponse struct {
	ContractListItemResponse

	AllocationAccountID string `json:"allocation_account_id"`

	QVIPeriod      []qviPeriodResponse         `json:"qvi_period"`
	QVISurfaces    []qviSurfaceResponse        `json:"qvi_by_surface"`
	DeliveryEvents deliveryEventCountsResponse `json:"delivery_events"`
	TicketCounts   []ticketStatusResponse      `json:"ticket_counts"`

	Targets     []targetResponse    `json:"targets"`
	Geographies []geographyResponse `json:"geographies"`

	Billing *billingResponse `json:"billing"`

	LateCaptureRefundRupiah int64 `json:"late_capture_refund_rupiah"`
	QVIChargeLedgerRupiah   int64 `json:"qvi_charge_ledger_rupiah"`
}

// ============================================================================
// LIST
// ============================================================================

// ListContracts handles GET /api/v1/admin/promotions/contracts.
func (h *AdminMonitoringHandler) ListContracts(c *gin.Context) {
	if !h.authorize(c) {
		return
	}

	filter, err := parseListFilter(c)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	result, err := h.repo.ListContracts(c.Request.Context(), filter)
	if err != nil {
		h.log.Error("Failed to list promotion contracts", zap.Error(err))
		response.InternalServerError(c, "Failed to read promotion contracts")
		return
	}

	contracts := make([]ContractListItemResponse, 0, len(result.Contracts))
	for _, item := range result.Contracts {
		contracts = append(contracts, toContractListItemResponse(item))
	}

	response.Success(c, gin.H{
		"contracts":     contracts,
		"total_count":   result.TotalCount,
		"status_counts": toStatusCountResponses(result.StatusCounts),
		"page":          filter.Page,
		"page_size":     filter.PageSize,
	})
}

// ============================================================================
// DETAIL
// ============================================================================

// GetContract handles GET /api/v1/admin/promotions/contracts/:id.
func (h *AdminMonitoringHandler) GetContract(c *gin.Context) {
	if !h.authorize(c) {
		return
	}

	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}

	detail, err := h.repo.GetContract(c.Request.Context(), contractID)
	if err != nil {
		if errors.Is(err, monitoringRepo.ErrContractNotFound) {
			response.Error(c, http.StatusNotFound, "CONTRACT_NOT_FOUND", "Promotion contract not found")
			return
		}
		h.log.Error("Failed to read promotion contract", zap.Error(err), zap.String("contract_id", contractID.String()))
		response.InternalServerError(c, "Failed to read promotion contract")
		return
	}

	response.Success(c, gin.H{"contract": toContractDetailResponse(detail)})
}

// ============================================================================
// AUTHORIZATION
// ============================================================================

// authorize enforces the read-only finance visibility capability at the
// handler layer, mirroring the AdminFinanceHandler surface (the route also has
// RequireCapability, so this is defense-in-depth).
func (h *AdminMonitoringHandler) authorize(c *gin.Context) bool {
	actor := capability.GetActor(c.Request.Context())
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return false
	}
	if !actor.HasCapability(capability.CapFinanceWithdrawRead.String()) {
		response.Forbidden(c, "finance.withdraw.read capability required")
		return false
	}
	return true
}

// ============================================================================
// FILTER PARSING
// ============================================================================

func parseListFilter(c *gin.Context) (monitoringRepo.ListFilter, error) {
	filter := monitoringRepo.ListFilter{
		Page:     parsePositiveInt(c.DefaultQuery("page", "1"), 1),
		PageSize: parsePositiveInt(c.DefaultQuery("page_size", strconv.Itoa(defaultMonitoringPageSize)), defaultMonitoringPageSize),
	}
	if filter.PageSize > maxMonitoringPageSize {
		filter.PageSize = maxMonitoringPageSize
	}

	if status := strings.TrimSpace(c.Query("status")); status != "" {
		if !contains(canonicalContractStatuses, status) {
			return filter, fmt.Errorf("invalid status %q (allowed: %s)", status, strings.Join(canonicalContractStatuses, ", "))
		}
		filter.Status = status
	}

	if kind := strings.TrimSpace(c.Query("kind")); kind != "" {
		if kind != "internal" && kind != "external" {
			return filter, fmt.Errorf("invalid kind %q (allowed: internal, external)", kind)
		}
		filter.Kind = kind
	}

	if raw := strings.TrimSpace(c.Query("seller_id")); raw != "" {
		sellerID, err := uuid.Parse(raw)
		if err != nil {
			return filter, fmt.Errorf("invalid seller_id")
		}
		filter.SellerID = &sellerID
	}

	createdFrom, err := parseOptionalTime(c.Query("created_from"), false)
	if err != nil {
		return filter, fmt.Errorf("invalid created_from: %s", err.Error())
	}
	createdTo, err := parseOptionalTime(c.Query("created_to"), true)
	if err != nil {
		return filter, fmt.Errorf("invalid created_to: %s", err.Error())
	}
	if createdFrom != nil && createdTo != nil && createdFrom.After(*createdTo) {
		return filter, fmt.Errorf("created_from must not be after created_to")
	}
	filter.CreatedFrom = createdFrom
	filter.CreatedTo = createdTo

	return filter, nil
}

func parsePositiveInt(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

// parseOptionalTime accepts RFC3339 or a date-only value. Date-only values are
// interpreted as UTC, with endOfDay extending `created_to` through 23:59:59.999…
// so a calendar-day filter is inclusive.
func parseOptionalTime(raw string, endOfDay bool) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return &t, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return nil, fmt.Errorf("must be RFC3339 or YYYY-MM-DD")
	}
	if endOfDay {
		t = t.Add(24*time.Hour - time.Nanosecond)
	}
	return &t, nil
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// ============================================================================
// DTO MAPPING
// ============================================================================

func toContractListItemResponse(item monitoringRepo.ContractListItem) ContractListItemResponse {
	return ContractListItemResponse{
		ContractID:     item.ContractID.String(),
		SellerID:       item.SellerID.String(),
		SellerUsername: item.SellerUsername,
		SellerEmail:    item.SellerEmail,
		Kind:           item.Kind,
		Status:         item.Status,
		CreatedAt:      formatTime(item.CreatedAt),
		PlannedStart:   formatOptionalTime(item.PlannedStart),
		PlannedFinish:  formatOptionalTime(item.PlannedFinish),
		FinalizedAt:    formatOptionalTime(item.FinalizedAt),

		PausedAt:           formatOptionalTime(item.PausedAt),
		TotalPausedSeconds: item.TotalPausedSeconds,
		PauseReason:        item.PauseReason,
		TerminalReason:     item.TerminalReason,

		BudgetRupiah:        item.BudgetRupiah,
		CPMRupiah:           item.CPMRupiah,
		DurationDays:        item.DurationDays,
		CreditAppliedRupiah: item.CreditAppliedRupiah,
		AmountDueRupiah:     item.AmountDueRupiah,

		FundingStatus:      item.FundingStatus,
		DirectFundedRupiah: item.DirectFundedRupiah,
		CreditFundedRupiah: item.CreditFundedRupiah,

		AllocationBalanceRupiah: item.AllocationBalanceRupiah,

		QVICount:        item.QVICount,
		QVIChargeRupiah: item.QVIChargeRupiah,

		ReleasedToCreditRupiah:        item.ReleasedToCreditRupiah,
		ReleasedToRefundPendingRupiah: item.ReleasedToRefundPendingRupiah,

		PastPlannedFinishAwaitingFinalization: item.PastPlannedFinishAwaitingFinalization,
	}
}

func toContractDetailResponse(detail *monitoringRepo.ContractDetail) ContractDetailResponse {
	out := ContractDetailResponse{
		ContractListItemResponse: toContractListItemResponse(detail.Contract),
		AllocationAccountID:      detail.Contract.AllocationAccountID.String(),
		QVIPeriod:                make([]qviPeriodResponse, 0, len(detail.QVIPeriod)),
		QVISurfaces:              make([]qviSurfaceResponse, 0, len(detail.QVISurfaces)),
		DeliveryEvents: deliveryEventCountsResponse{
			Included:   detail.DeliveryEvents.Included,
			Impression: detail.DeliveryEvents.Impression,
			Click:      detail.DeliveryEvents.Click,
		},
		TicketCounts:            toTicketStatusResponses(detail.Tickets),
		Targets:                 make([]targetResponse, 0, len(detail.Targets)),
		Geographies:             make([]geographyResponse, 0, len(detail.Geographies)),
		LateCaptureRefundRupiah: detail.LateCaptureRefundRupiah,
		QVIChargeLedgerRupiah:   detail.QVIChargeLedgerRupiah,
	}

	for _, point := range detail.QVIPeriod {
		out.QVIPeriod = append(out.QVIPeriod, qviPeriodResponse{
			Date:         point.Date,
			Count:        point.Count,
			ChargeRupiah: point.ChargeRupiah,
		})
	}
	for _, surface := range detail.QVISurfaces {
		out.QVISurfaces = append(out.QVISurfaces, qviSurfaceResponse{
			Surface:      surface.Surface,
			Placement:    surface.Placement,
			Count:        surface.Count,
			ChargeRupiah: surface.ChargeRupiah,
		})
	}
	for _, target := range detail.Targets {
		out.Targets = append(out.Targets, targetResponse{
			TargetType: target.TargetType,
			TargetID:   target.TargetID.String(),
			Position:   target.Position,
			AddedAt:    formatTime(target.AddedAt),
		})
	}
	for _, geo := range detail.Geographies {
		out.Geographies = append(out.Geographies, geographyResponse{
			CityID:     geo.CityID,
			CityName:   geo.CityName,
			ProvinceID: geo.ProvinceID,
		})
	}
	if detail.Billing != nil {
		out.Billing = &billingResponse{
			ID:          detail.Billing.ID.String(),
			Status:      detail.Billing.Status,
			GrossAmount: detail.Billing.GrossAmount,
			CreatedAt:   formatTime(detail.Billing.CreatedAt),
			UpdatedAt:   formatTime(detail.Billing.UpdatedAt),
		}
	}

	return out
}

// toStatusCountResponses emits every canonical contract status, including zero
// counts, so the Admin always sees the real distribution. It never invents a
// new status (there is no `expired`).
func toStatusCountResponses(counts []monitoringRepo.StatusCount) []statusCountResponse {
	byStatus := make(map[string]int64, len(counts))
	for _, item := range counts {
		byStatus[item.Status] = item.Count
	}

	out := make([]statusCountResponse, 0, len(canonicalContractStatuses))
	seen := make(map[string]bool, len(canonicalContractStatuses))
	for _, status := range canonicalContractStatuses {
		out = append(out, statusCountResponse{Status: status, Count: byStatus[status]})
		seen[status] = true
	}
	for _, item := range counts {
		if !seen[item.Status] {
			out = append(out, statusCountResponse{Status: item.Status, Count: item.Count})
		}
	}
	return out
}

// toTicketStatusResponses emits every canonical ticket status, including zero
// counts.
func toTicketStatusResponses(counts []monitoringRepo.TicketStatusCount) []ticketStatusResponse {
	byStatus := make(map[string]int64, len(counts))
	for _, item := range counts {
		byStatus[item.Status] = item.Count
	}

	out := make([]ticketStatusResponse, 0, len(canonicalTicketStatuses))
	seen := make(map[string]bool, len(canonicalTicketStatuses))
	for _, status := range canonicalTicketStatuses {
		out = append(out, ticketStatusResponse{Status: status, Count: byStatus[status]})
		seen[status] = true
	}
	for _, item := range counts {
		if !seen[item.Status] {
			out = append(out, ticketStatusResponse{Status: item.Status, Count: item.Count})
		}
	}
	return out
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func formatOptionalTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	formatted := formatTime(*t)
	return &formatted
}
