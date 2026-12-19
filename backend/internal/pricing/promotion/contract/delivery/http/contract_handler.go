// Package http exposes the canonical Promotion Contract lifecycle over HTTP.
//
// This is the PHASE 4A production surface: it makes the already-implemented
// canonical PromotionContractService reachable from the runtime for
//
//	Create / List / Get / Preview Funding / Finalize
//
// It exposes the contract lifecycle and its funding snapshot. Payment
// settlement (webhook/discovery) is a separate boundary.
package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	"github.com/hishumi/backend/internal/finance"
	financeApp "github.com/hishumi/backend/internal/finance/application"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/response"
	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	contractEntity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepo "github.com/hishumi/backend/internal/pricing/promotion/contract/repository"
	deliveryEntity "github.com/hishumi/backend/internal/pricing/promotion/delivery/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"go.uber.org/zap"
)

// ContractAnalyticsReader is the delivery measurement projection reader the
// contract handler uses for owner-scoped analytics reads. The projection is
// NOT a financial authority Ã¢â‚¬â€ the ledger owns money truth.
type ContractAnalyticsReader interface {
	GetContractAnalytics(ctx context.Context, contractID uuid.UUID) (*deliveryEntity.DeliveryAnalytics, error)
}

// PaymentMethodReader is the canonical enabled-payment-method authority for
// the funding disclosure surface.
type PaymentMethodReader interface {
	ListEnabled(ctx context.Context, tx db.Tx) ([]paymentmethodentity.Method, error)
}

// ContractHandler owns the canonical Promotion Contract HTTP surface.
type ContractHandler struct {
	service             *contractApp.PromotionContractService
	analyticsReader     ContractAnalyticsReader
	paymentMethodReader PaymentMethodReader
	db                  db.Transactor
	log                 *zap.Logger
}

// NewContractHandler wires the canonical contract handler. analyticsReader is
// optional (nil disables the analytics endpoint with a truthful 503).
func NewContractHandler(service *contractApp.PromotionContractService, analyticsReader ContractAnalyticsReader, log *zap.Logger) *ContractHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &ContractHandler{service: service, analyticsReader: analyticsReader, log: log}
}

// SetPaymentMethodReader wires the canonical enabled-method authority for the
// contract funding payment-method disclosure.
func (h *ContractHandler) SetPaymentMethodReader(reader PaymentMethodReader) {
	h.paymentMethodReader = reader
}

// SetDB wires the transaction boundary used by read-only payment-method
// disclosure.
func (h *ContractHandler) SetDB(transactor db.Transactor) {
	h.db = transactor
}

// ============================================================================
// REQUEST DTOs
// ============================================================================

// PromotionTargetRequest is one product queue entry supplied as part of the
// promotion configuration. The queue is a prerequisite of funding/payment.
type PromotionTargetRequest struct {
	TargetType string `json:"target_type" binding:"required"`
	TargetID   string `json:"target_id" binding:"required"`
}

// parsePromotionTargets maps and parses the request target list into the
// canonical domain input. target_id must be a UUID; the domain service owns
// every queue rule (kind match, ownership, operability, duplicate, max 10).
func parsePromotionTargets(in []PromotionTargetRequest) ([]contractApp.PromotionTargetInput, error) {
	out := make([]contractApp.PromotionTargetInput, 0, len(in))
	for _, t := range in {
		id, err := uuid.Parse(t.TargetID)
		if err != nil {
			return nil, fmt.Errorf("invalid target_id %q", t.TargetID)
		}
		out = append(out, contractApp.PromotionTargetInput{TargetType: t.TargetType, TargetID: id})
	}
	return out, nil
}

// CreativeMediaRequest is one ordered, uploaded creative object. Only the
// server-owned storage key is accepted; URL/metadata are derived by validation.
type CreativeMediaRequest struct {
	StorageKey string `json:"storage_key" binding:"required"`
}

// ExternalCreativeRequest is the campaign-owned External creative payload.
type ExternalCreativeRequest struct {
	ObjectName     string                 `json:"object_name" binding:"required"`
	Headline       string                 `json:"headline" binding:"required"`
	Description    *string                `json:"description"`
	CTAType        string                 `json:"cta_type" binding:"required"`
	DestinationURL string                 `json:"destination_url" binding:"required"`
	Media          []CreativeMediaRequest `json:"media" binding:"required,min=1"`
}

func toCreativeInput(in *ExternalCreativeRequest) *contractEntity.ExternalCreativeInput {
	if in == nil {
		return nil
	}
	media := make([]contractEntity.ExternalCreativeMediaInput, 0, len(in.Media))
	for _, m := range in.Media {
		media = append(media, contractEntity.ExternalCreativeMediaInput{
			StorageKey: m.StorageKey,
		})
	}
	return &contractEntity.ExternalCreativeInput{
		ObjectName:     in.ObjectName,
		Headline:       in.Headline,
		Description:    in.Description,
		CTAType:        in.CTAType,
		DestinationURL: in.DestinationURL,
		Media:          media,
	}
}

// CreateContractRequest captures the canonical seller inputs. planned_start /
// planned_finish are deliberately NOT accepted Ã¢â‚¬â€ both derive server-side from
// duration_days. Internal requires a 1..10 target queue; External requires
// exactly one creative and never accepts client targets.
type CreateContractRequest struct {
	Kind         string   `json:"kind" binding:"required,oneof=internal external"`
	BudgetRupiah int64    `json:"budget_rupiah" binding:"required,min=1"`
	DurationDays int64    `json:"duration_days" binding:"required,min=1"`
	CityIDs      []string `json:"city_ids"`
	// Nationwide is the explicit `Seluruh Indonesia` selection (default false).
	Nationwide bool                     `json:"nationwide"`
	Targets    []PromotionTargetRequest `json:"targets"`
	Placement  string                   `json:"placement"`
	Creative   *ExternalCreativeRequest `json:"creative"`
}

// ============================================================================
// RESPONSE DTO
// ============================================================================

// ContractResponse is the owner-facing canonical contract projection.
type ContractResponse struct {
	ID                  string  `json:"id"`
	SellerID            string  `json:"seller_id"`
	Kind                string  `json:"kind"`
	Status              string  `json:"status"`
	BudgetRupiah        int64   `json:"budget_rupiah"`
	CPMRupiah           int64   `json:"cpm_rupiah"`
	DurationDays        int64   `json:"duration_days"`
	CreditAppliedRupiah int64   `json:"credit_applied_rupiah"`
	AmountDueRupiah     int64   `json:"amount_due_rupiah"`
	FundingExpiresAt    *string `json:"funding_expires_at"`
	PlannedStart        *string `json:"planned_start"`
	PlannedFinish       *string `json:"planned_finish"`
	AllocationAccountID string  `json:"allocation_account_id"`
	FinalizedAt         *string `json:"finalized_at"`
	// Review lifecycle timestamps and decision metadata.
	SubmittedAt    string  `json:"submitted_at"`
	ApprovedAt     *string `json:"approved_at"`
	RejectedAt     *string `json:"rejected_at"`
	ReviewedAt     *string `json:"reviewed_at"`
	ReviewReason   *string `json:"review_reason"`
	ApprovalSource *string `json:"approval_source"`
	// Placement optionally binds the campaign configuration to one V1 placement.
	Placement string `json:"placement,omitempty"`
	// Derived seller-facing action flags.
	CanPay            bool `json:"can_pay"`
	CanCancel         bool `json:"can_cancel"`
	IsPendingReview   bool `json:"is_pending_review"`
	IsRejected        bool `json:"is_rejected"`
	IsCreativeInvalid bool `json:"is_creative_invalid"`
	// Creative is the campaign-owned External creative projection.
	Creative *CreativeResponse `json:"creative,omitempty"`
	// PausedAt is when the CURRENT pause began. Non-null only while paused.
	PausedAt *string `json:"paused_at"`
	// TotalPausedSeconds is the accumulated paused duration across every
	// completed pause. Because a pause never consumes purchased duration,
	// planned_finish already includes this time.
	TotalPausedSeconds int64 `json:"total_paused_seconds"`
	// PauseReason is why the contract most recently entered paused. Null when
	// not paused and for historical paused rows created before the reason
	// existed. It is never derived from terminal_reason.
	PauseReason *string `json:"pause_reason"`
	// TerminalReason is why a finalized contract ended. Null for non-terminal
	// contracts and for historical rows finalized before the feature existed.
	TerminalReason *string  `json:"terminal_reason"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
	CityIDs        []string `json:"city_ids"`
	// EstimatedImpressions is an informational-only projection of how many
	// Qualified Impressions the seller's budget can approximately buy at the
	// contract's immutable CPM snapshot. It is NOT a guarantee, NOT a
	// financial authority, and NOT a billing unit Ã¢â‚¬â€ purely informational
	// (Owner truth: estimated impressions are informational only).
	EstimatedImpressions int64 `json:"estimated_impressions"`
}

// CreativeMediaResponse is one ordered campaign creative media association.
type CreativeMediaResponse struct {
	MediaType    string  `json:"media_type"`
	StorageKey   string  `json:"storage_key"`
	URL          string  `json:"url"`
	ThumbnailURL *string `json:"thumbnail_url,omitempty"`
	SortOrder    int     `json:"sort_order"`
}

// CreativeResponse is the campaign-owned External creative projection.
type CreativeResponse struct {
	ID                       string                  `json:"id"`
	ContractID               string                  `json:"contract_id"`
	ObjectName               string                  `json:"object_name"`
	Headline                 string                  `json:"headline"`
	Description              *string                 `json:"description,omitempty"`
	CTAType                  string                  `json:"cta_type"`
	DestinationURL           string                  `json:"destination_url"`
	NormalizedDestinationURL string                  `json:"normalized_destination_url"`
	ContentHash              string                  `json:"content_hash"`
	Status                   string                  `json:"status"`
	InvalidReason            *string                 `json:"invalid_reason,omitempty"`
	Media                    []CreativeMediaResponse `json:"media"`
}

func toCreativeResponse(c *contractEntity.Creative, assets []*contractEntity.CreativeMediaAsset) *CreativeResponse {
	if c == nil {
		return nil
	}
	out := &CreativeResponse{
		ID:                       c.ID.String(),
		ContractID:               c.ContractID.String(),
		ObjectName:               c.ObjectName,
		Headline:                 c.Headline,
		Description:              c.Description,
		CTAType:                  string(c.CTAType),
		DestinationURL:           c.DestinationURL,
		NormalizedDestinationURL: c.NormalizedDestinationURL,
		ContentHash:              c.ContentHash,
		Status:                   string(c.Status),
		InvalidReason:            c.InvalidReason,
		Media:                    make([]CreativeMediaResponse, 0, len(assets)),
	}
	for i, a := range assets {
		out.Media = append(out.Media, CreativeMediaResponse{
			MediaType:    string(a.MediaType),
			StorageKey:   a.StorageKey,
			URL:          a.URL,
			ThumbnailURL: a.ThumbnailURL,
			SortOrder:    i,
		})
	}
	return out
}

// contractResponse fetches the creative projection for External campaigns and
// returns the canonical seller/admin projection.
func (h *ContractHandler) contractResponse(ctx context.Context, c *contractEntity.Contract) ContractResponse {
	cityIDs, _ := h.service.GetGeographyCityIDs(ctx, c.ID)
	resp := toContractResponseWithGeography(c, cityIDs)
	if c.Kind == contractEntity.KindExternal {
		creative, assets, err := h.service.GetCreative(ctx, c.ID)
		if err == nil && creative != nil {
			resp.Creative = toCreativeResponse(creative, assets)
			resp.IsCreativeInvalid = creative.Status == contractEntity.CreativeStatusInvalid
			resp.CanPay = resp.CanPay && creative.Status == contractEntity.CreativeStatusActive
		}
	}
	return resp
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func optionalTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// optionalTimeValue renders the prepared-window sentinel (zero time) as NULL
// while preserving a real timestamp once the contract is active.
func optionalTimeValue(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func toContractResponse(c *contractEntity.Contract) ContractResponse {
	return toContractResponseWithGeography(c, nil)
}

func toContractResponseWithGeography(c *contractEntity.Contract, cityIDs []string) ContractResponse {
	if c == nil {
		return ContractResponse{}
	}
	if cityIDs == nil {
		cityIDs = []string{}
	}
	// Informational-only estimated impression count (canonical estimator Ã¢â‚¬â€
	// no second calculator). Zero on error (config-dependent CPM).
	est, _ := finance.PromotionEstimatedImpressions(c.BudgetRupiah, c.CPMRupiah)
	return ContractResponse{
		ID:                   c.ID.String(),
		SellerID:             c.SellerID.String(),
		Kind:                 string(c.Kind),
		Status:               string(c.Status),
		BudgetRupiah:         c.BudgetRupiah,
		CPMRupiah:            c.CPMRupiah,
		DurationDays:         c.DurationDays,
		CreditAppliedRupiah:  c.CreditAppliedRupiah,
		AmountDueRupiah:      c.AmountDueRupiah,
		FundingExpiresAt:     optionalTimeValue(c.FundingExpiresAt),
		PlannedStart:         optionalTimeValue(c.PlannedStart),
		PlannedFinish:        optionalTimeValue(c.PlannedFinish),
		AllocationAccountID:  c.AllocationAccountID.String(),
		FinalizedAt:          optionalTime(c.FinalizedAt),
		SubmittedAt:          formatTime(c.SubmittedAt),
		ApprovedAt:           optionalTime(c.ApprovedAt),
		RejectedAt:           optionalTime(c.RejectedAt),
		ReviewedAt:           optionalTime(c.ReviewedAt),
		ReviewReason:         c.ReviewReason,
		ApprovalSource:       optionalApprovalSource(c.ApprovalSource),
		Placement:            c.Placement,
		CanPay:               c.Status == contractEntity.StatusPrepared && c.AmountDueRupiah > 0,
		CanCancel:            c.Status == contractEntity.StatusPendingReview || c.Status == contractEntity.StatusPrepared,
		IsPendingReview:      c.Status == contractEntity.StatusPendingReview,
		IsRejected:           c.Status == contractEntity.StatusRejected,
		IsCreativeInvalid:    false,
		PausedAt:             optionalTime(c.PausedAt),
		TotalPausedSeconds:   c.TotalPausedSeconds,
		PauseReason:          optionalPauseReason(c.PauseReason),
		TerminalReason:       optionalTerminalReason(c.TerminalReason),
		CreatedAt:            formatTime(c.CreatedAt),
		UpdatedAt:            formatTime(c.UpdatedAt),
		CityIDs:              cityIDs,
		EstimatedImpressions: est,
	}
}

// optionalApprovalSource projects the approval source. Pending rows are null;
// legacy rows expose legacy_implicit truthfully.
func optionalApprovalSource(a contractEntity.ApprovalSource) *string {
	if a == "" {
		return nil
	}
	s := string(a)
	return &s
}

// optionalPauseReason projects the typed pause reason onto the wire. Empty
// (not paused, resumed, or historical paused row with no reason) renders as
// JSON null. It never falls back to terminal_reason.
func optionalPauseReason(r contractEntity.PauseReason) *string {
	if r == "" {
		return nil
	}
	s := string(r)
	return &s
}

// optionalTerminalReason projects the typed reason onto the wire. An empty
// value (contract not terminal, or a historical row finalized before the
// feature existed) is rendered as JSON null rather than an empty string, so
// clients can distinguish "no reason recorded" from a real value.
func optionalTerminalReason(r contractEntity.TerminalReason) *string {
	if r == "" {
		return nil
	}
	s := string(r)
	return &s
}

// ============================================================================
// CREATE Ã¢â‚¬â€ authenticated, eligible seller
// ============================================================================

// CreateContract handles POST /api/v1/promotions/contracts.
// Ownership: the contract is bound to the authenticated caller; no seller id
// is accepted from the request body. The request is a SUBMISSION for Admin
// review: it creates no billing, moves no credit, and never activates.
func (h *ContractHandler) CreateContract(c *gin.Context) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempotencyKey == "" {
		response.Error(c, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED",
			"Idempotency-Key header is required to submit a promotion campaign")
		return
	}

	var req CreateContractRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	targets, err := parsePromotionTargets(req.Targets)
	if err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	result, err := h.service.Submit(c.Request.Context(), contractApp.CreatePromotionInput{
		SellerID:       callerID,
		Kind:           contractEntity.Kind(req.Kind),
		BudgetRupiah:   req.BudgetRupiah,
		DurationDays:   req.DurationDays,
		CityIDs:        req.CityIDs,
		Nationwide:     req.Nationwide,
		Placement:      req.Placement,
		Targets:        targets,
		Creative:       toCreativeInput(req.Creative),
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		h.writeError(c, "submit promotion campaign", err)
		return
	}
	payload := gin.H{
		"message":  "Promotion campaign submitted for review",
		"contract": h.contractResponse(c.Request.Context(), result.Contract),
	}
	if result.Created {
		response.Created(c, payload)
		return
	}
	response.Success(c, payload)
}

// ============================================================================
// PREVIEW FUNDING Ã¢â‚¬â€ read-only shortage projection
// ============================================================================

// PreviewFundingRequest mirrors CreateContractRequest for the preview endpoint.
// The seller supplies the same inputs they would for creation; the system
// returns the funding sufficiency projection without creating anything.
type PreviewFundingRequest struct {
	Kind         string   `json:"kind" binding:"required,oneof=internal external"`
	BudgetRupiah int64    `json:"budget_rupiah" binding:"required,min=1"`
	DurationDays int64    `json:"duration_days" binding:"required,min=1"`
	CityIDs      []string `json:"city_ids"`
	// Nationwide mirrors CreateContractRequest exactly so preview and create
	// share one geography semantic (canonical Ã‚Â§8.4).
	Nationwide bool                     `json:"nationwide"`
	Targets    []PromotionTargetRequest `json:"targets"`
	Placement  string                   `json:"placement"`
	Creative   *ExternalCreativeRequest `json:"creative"`
}

// PreviewFunding handles POST /api/v1/promotions/contracts/preview-funding.
//
// It returns a read-only FundingPreview with the exact shortage the seller
// would face if they attempted to create this promotion. No contract, no
// allocation, and no financial mutation occurs.
//
// AUTHORITY: single canonical funding projection endpoint. There is no
// second calculation path.
func (h *ContractHandler) PreviewFunding(c *gin.Context) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	var req PreviewFundingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	targets, err := parsePromotionTargets(req.Targets)
	if err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	preview, err := h.service.PreviewFunding(c.Request.Context(), contractApp.CreatePromotionInput{
		SellerID:     callerID,
		Kind:         contractEntity.Kind(req.Kind),
		BudgetRupiah: req.BudgetRupiah,
		DurationDays: req.DurationDays,
		CityIDs:      req.CityIDs,
		Nationwide:   req.Nationwide,
		Placement:    req.Placement,
		Targets:      targets,
		Creative:     toCreativeInput(req.Creative),
	})
	if err != nil {
		h.writeError(c, "preview promotion funding", err)
		return
	}

	response.Success(c, gin.H{
		"preview": preview,
	})
}

// ============================================================================
// LIST / GET Ã¢â‚¬â€ owner-scoped reads
// ============================================================================

// ListContracts handles GET /api/v1/promotions/contracts.
// Seller scoping is enforced by the service query on the authenticated caller.
func (h *ContractHandler) ListContracts(c *gin.Context) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	contracts, err := h.service.List(c.Request.Context(), callerID)
	if err != nil {
		h.writeError(c, "list promotion contracts", err)
		return
	}

	out := make([]ContractResponse, 0, len(contracts))
	for _, contract := range contracts {
		out = append(out, h.contractResponse(c.Request.Context(), contract))
	}
	response.Success(c, gin.H{
		"contracts": out,
		"count":     len(out),
	})
}

// GetContract handles GET /api/v1/promotions/contracts/:id.
// Ownership is enforced by the canonical service (SellerID must match caller).
func (h *ContractHandler) GetContract(c *gin.Context) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}

	contract, err := h.service.Get(c.Request.Context(), callerID, contractID)
	if err != nil {
		h.writeError(c, "get promotion contract", err)
		return
	}
	response.Success(c, gin.H{"contract": h.contractResponse(c.Request.Context(), contract)})
}

// GetCredit handles GET /api/v1/promotions/credit.
func (h *ContractHandler) GetCredit(c *gin.Context) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	balance, err := h.service.GetCreditBalance(c.Request.Context(), callerID)
	if err != nil {
		h.writeError(c, "get promotion credit", err)
		return
	}
	response.Success(c, gin.H{"balance": balance})
}

// FundingBillingResponse is the owner-facing funding obligation projection.
type FundingBillingResponse struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	GrossAmount int64  `json:"gross_amount"`
}

// FundingPaymentMethodResponse is one selectable method with the backend-owned
// fee and final payable amount.
type FundingPaymentMethodResponse struct {
	MethodCode       string                                   `json:"method_code"`
	DisplayName      string                                   `json:"display_name"`
	ServiceFeeAmount int64                                    `json:"service_fee_amount"`
	GrossAmount      int64                                    `json:"gross_amount"`
	FeeDisclosure    paymentmethodentity.PaymentFeeDisclosure `json:"fee_disclosure"`
}

// FundingResponse is the canonical funding/payment disclosure for one contract.
type FundingResponse struct {
	ContractID          string                         `json:"contract_id"`
	Status              string                         `json:"status"`
	CreditAppliedRupiah int64                          `json:"credit_applied_rupiah"`
	AmountDueRupiah     int64                          `json:"amount_due_rupiah"`
	FundingExpiresAt    *string                        `json:"funding_expires_at"`
	Billing             *FundingBillingResponse        `json:"billing"`
	Methods             []FundingPaymentMethodResponse `json:"methods"`
}

// GetFunding handles GET /api/v1/promotions/contracts/:id/funding.
// It is the single read-only funding disclosure for payment initiation.
func (h *ContractHandler) GetFunding(c *gin.Context) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	contract, err := h.service.Get(c.Request.Context(), callerID, contractID)
	if err != nil {
		h.writeError(c, "get promotion funding", err)
		return
	}
	billing, err := h.service.GetFundingBilling(c.Request.Context(), callerID, contractID)
	if err != nil {
		h.writeError(c, "get promotion funding billing", err)
		return
	}

	out := FundingResponse{
		ContractID:          contract.ID.String(),
		Status:              string(contract.Status),
		CreditAppliedRupiah: contract.CreditAppliedRupiah,
		AmountDueRupiah:     contract.AmountDueRupiah,
		FundingExpiresAt:    optionalTimeValue(contract.FundingExpiresAt),
		Methods:             []FundingPaymentMethodResponse{},
	}
	if billing == nil {
		response.Success(c, gin.H{"funding": out})
		return
	}
	out.Billing = &FundingBillingResponse{
		ID:          billing.ID.String(),
		Status:      string(billing.Status),
		GrossAmount: billing.GrossAmount.Int64(),
	}
	if h.paymentMethodReader == nil || h.db == nil {
		response.Error(c, http.StatusServiceUnavailable, "PAYMENT_METHODS_UNAVAILABLE", "Payment method authority is not configured")
		return
	}
	var methods []paymentmethodentity.Method
	err = h.db.WithTx(c.Request.Context(), func(tx db.Tx) error {
		var listErr error
		methods, listErr = h.paymentMethodReader.ListEnabled(c.Request.Context(), tx)
		return listErr
	})
	if err != nil {
		h.writeError(c, "list promotion funding payment methods", err)
		return
	}
	base := money.New(billing.GrossAmount.Int64())
	for _, m := range methods {
		fee, feeErr := paymentmethodentity.CalculateFee(base, m)
		if feeErr != nil {
			h.log.Warn("skipping payment method with invalid fee formula",
				zap.String("method_code", m.Code), zap.Error(feeErr))
			continue
		}
		out.Methods = append(out.Methods, FundingPaymentMethodResponse{
			MethodCode:       m.Code,
			DisplayName:      m.DisplayName,
			ServiceFeeAmount: fee.Int64(),
			GrossAmount:      base.Add(fee).Int64(),
			FeeDisclosure:    paymentmethodentity.NewPaymentFeeDisclosure(base, m),
		})
	}
	response.Success(c, gin.H{"funding": out})
}

// ============================================================================
// ANALYTICS Ã¢â‚¬â€ owner-scoped delivery measurement projection (contract authority)
// ============================================================================

// DeliveryAnalyticsResponse is the seller-visible delivery measurement
// summary keyed by contract_id. included_count, impression_count and
// click_count are SEPARATE truthful counts over persisted canonical events
// (canonical_promotion_delivery_events). No derived metrics (CTR), no
// fabricated dimensions.
type DeliveryAnalyticsResponse struct {
	ContractID      string `json:"contract_id"`
	IncludedCount   int    `json:"included_count"`
	ImpressionCount int    `json:"impression_count"`
	ClickCount      int    `json:"click_count"`
}

// GetContractAnalytics handles GET /api/v1/promotions/contracts/:id/analytics.
// Ownership is enforced by the canonical contract service (SellerID must
// match the caller) before the projection is read Ã¢â‚¬â€ a caller can never read
// another seller's delivery measurement.
func (h *ContractHandler) GetContractAnalytics(c *gin.Context) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}

	// Ownership gate first: another seller's contract id is indistinguishable
	// from a missing one (CONTRACT_NOT_FOUND).
	if _, err := h.service.Get(c.Request.Context(), callerID, contractID); err != nil {
		h.writeError(c, "get promotion contract analytics", err)
		return
	}
	if h.analyticsReader == nil {
		response.Error(c, http.StatusServiceUnavailable, "ANALYTICS_UNAVAILABLE", "delivery measurement authority not configured")
		return
	}
	a, err := h.analyticsReader.GetContractAnalytics(c.Request.Context(), contractID)
	if err != nil {
		h.log.Error("get promotion contract analytics failed", zap.Error(err))
		response.Error(c, http.StatusInternalServerError, "ANALYTICS_FAILED", "Failed to read promotion contract analytics")
		return
	}
	response.Success(c, DeliveryAnalyticsResponse{
		ContractID:      contractID.String(),
		IncludedCount:   a.IncludedCount,
		ImpressionCount: a.ImpressionCount,
		ClickCount:      a.ClickCount,
	})
}

// ============================================================================
// FINALIZE Ã¢â‚¬â€ owner-scoped lifecycle action (Stop)
// ============================================================================

// FinalizeContract handles POST /api/v1/promotions/contracts/:id/finalize.
func (h *ContractHandler) FinalizeContract(c *gin.Context) {
	h.ownerAction(c, func(callerID, contractID uuid.UUID) error {
		return h.service.Finalize(c.Request.Context(), contractApp.FinalizePromotionInput{SellerID: callerID, ContractID: contractID})
	})
}

// PauseContract handles POST /api/v1/promotions/contracts/:id/pause.
//
// Pausing freezes delivery: every issued ticket is invalidated in the same
// transaction, so no impression can be billed while paused. The purchased
// delivery window is NOT consumed by the pause.
func (h *ContractHandler) PauseContract(c *gin.Context) {
	h.ownerAction(c, func(callerID, contractID uuid.UUID) error {
		return h.service.Pause(c.Request.Context(), contractApp.PauseInput{SellerID: callerID, ContractID: contractID})
	})
}

// ResumeContract handles POST /api/v1/promotions/contracts/:id/resume.
//
// Resuming restores the remaining purchased duration (planned_finish shifts by
// the total paused time) and re-validates every delivery precondition. It
// never moves money, so it cannot double-charge or overspend.
func (h *ContractHandler) ResumeContract(c *gin.Context) {
	h.ownerAction(c, func(callerID, contractID uuid.UUID) error {
		return h.service.Resume(c.Request.Context(), contractApp.ResumeInput{SellerID: callerID, ContractID: contractID})
	})
}

// AdminStopContract handles POST /api/v1/admin/promotions/contracts/:id/stop.
//
// An admin stop runs the same canonical finalization boundary as a seller stop
// and records ADMIN_STOPPED, so the seller sees "dihentikan oleh HiShumi" and
// the allocation is released exactly once.
func (h *ContractHandler) AdminStopContract(c *gin.Context) {
	adminID, _ := middleware.GetUserIDFromContext(c)
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	if err := h.service.StopByAdmin(c.Request.Context(), contractApp.AdminStopInput{ContractID: contractID, AdminID: adminID}); err != nil {
		h.writeError(c, "admin stop promotion contract", err)
		return
	}
	response.Success(c, gin.H{
		"message":     "Promotion contract stopped",
		"contract_id": contractID.String(),
	})
}

// ListReviews handles GET /api/v1/admin/promotions/reviews.
// It is a read-only projection of pending_review campaigns.
func (h *ContractHandler) ListReviews(c *gin.Context) {
	limit := 50
	offset := 0
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	if v := c.Query("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	contracts, err := h.service.ListPendingReviews(c.Request.Context(), limit, offset)
	if err != nil {
		h.writeError(c, "list promotion reviews", err)
		return
	}
	out := make([]ContractResponse, 0, len(contracts))
	for _, contract := range contracts {
		out = append(out, h.contractResponse(c.Request.Context(), contract))
	}
	response.Success(c, gin.H{"reviews": out, "count": len(out)})
}

// ApproveContract handles POST /api/v1/admin/promotions/contracts/:id/approve.
func (h *ContractHandler) ApproveContract(c *gin.Context) {
	adminID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	contract, err := h.service.Approve(c.Request.Context(), adminID, contractID)
	if err != nil {
		h.writeError(c, "approve promotion campaign", err)
		return
	}
	response.Success(c, gin.H{
		"message":  "Promotion campaign approved",
		"contract": h.contractResponse(c.Request.Context(), contract),
	})
}

// RejectContractRequest requires a seller-visible rejection reason.
type RejectContractRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// RejectContract handles POST /api/v1/admin/promotions/contracts/:id/reject.
func (h *ContractHandler) RejectContract(c *gin.Context) {
	adminID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	var req RejectContractRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "PROMOTION_REVIEW_REASON_REQUIRED", "Rejection reason is required")
		return
	}
	contract, err := h.service.Reject(c.Request.Context(), adminID, contractID, req.Reason)
	if err != nil {
		h.writeError(c, "reject promotion campaign", err)
		return
	}
	response.Success(c, gin.H{
		"message":  "Promotion campaign rejected",
		"contract": h.contractResponse(c.Request.Context(), contract),
	})
}

// CreativeGovernanceRequest requires a reason for invalidation.
type CreativeGovernanceRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// InvalidateCreative handles POST /api/v1/admin/promotions/contracts/:id/creative/invalidate.
func (h *ContractHandler) InvalidateCreative(c *gin.Context) {
	adminID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	var req CreativeGovernanceRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Reason == "" {
		response.Error(c, http.StatusBadRequest, "PROMOTION_REVIEW_REASON_REQUIRED", "Creative invalidation reason is required")
		return
	}
	if err := h.service.InvalidateCreative(c.Request.Context(), adminID, contractID, req.Reason); err != nil {
		h.writeError(c, "invalidate promotion creative", err)
		return
	}
	response.Success(c, gin.H{"message": "Promotion creative invalidated", "contract_id": contractID.String()})
}

// RestoreCreative handles POST /api/v1/admin/promotions/contracts/:id/creative/restore.
func (h *ContractHandler) RestoreCreative(c *gin.Context) {
	adminID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	if err := h.service.RestoreCreative(c.Request.Context(), adminID, contractID); err != nil {
		h.writeError(c, "restore promotion creative", err)
		return
	}
	response.Success(c, gin.H{"message": "Promotion creative restored", "contract_id": contractID.String()})
}

// GetReviewHistory handles GET /api/v1/admin/promotions/contracts/:id/review-history.
func (h *ContractHandler) GetReviewHistory(c *gin.Context) {
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	entries, err := h.service.ReviewHistory(c.Request.Context(), contractID)
	if err != nil {
		h.writeError(c, "get promotion review history", err)
		return
	}
	response.Success(c, gin.H{"history": entries, "count": len(entries)})
}

// CancelContract handles POST /api/v1/promotions/contracts/:id/cancel.
// It is the seller-facing name for the canonical seller stop boundary.
func (h *ContractHandler) CancelContract(c *gin.Context) {
	h.ownerAction(c, func(callerID, contractID uuid.UUID) error {
		return h.service.Finalize(c.Request.Context(), contractApp.FinalizePromotionInput{SellerID: callerID, ContractID: contractID})
	})
}

// ownerAction runs a seller-scoped lifecycle action: it resolves the
// authenticated caller and the :id path param, then invokes the action. The
// canonical service enforces ownership (SellerID must match the contract row),
// so a caller can never finalize another seller's contract.
func (h *ContractHandler) ownerAction(c *gin.Context, action func(callerID, contractID uuid.UUID) error) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	if err := action(callerID, contractID); err != nil {
		h.writeError(c, "promotion contract action", err)
		return
	}
	response.Success(c, gin.H{
		"message":     "Promotion contract updated",
		"contract_id": contractID.String(),
	})
}

// ============================================================================
// ERROR MAPPING
// ============================================================================

type AddTargetRequest struct {
	TargetType string `json:"target_type" binding:"required"`
	TargetID   string `json:"target_id" binding:"required"`
}

func (h *ContractHandler) AddTarget(c *gin.Context) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	var req AddTargetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	tid, err := uuid.Parse(req.TargetID)
	if err != nil {
		response.BadRequest(c, "Invalid target_id")
		return
	}
	ct, err := h.service.AddTarget(c.Request.Context(), contractApp.AddTargetInput{
		SellerID:   callerID,
		ContractID: contractID,
		TargetType: req.TargetType,
		TargetID:   tid,
	})
	if err != nil {
		h.writeError(c, "add promotion target", err)
		return
	}
	response.Created(c, gin.H{"target": ct})
}

func (h *ContractHandler) RemoveTarget(c *gin.Context) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	targetID, err := uuid.Parse(c.Param("target_id"))
	if err != nil {
		response.BadRequest(c, "Invalid target id")
		return
	}
	if err := h.service.RemoveTarget(c.Request.Context(), contractApp.RemoveTargetInput{SellerID: callerID, ContractID: contractID, TargetID: targetID}); err != nil {
		h.writeError(c, "remove promotion target", err)
		return
	}
	response.Success(c, gin.H{"message": "target removed"})
}

func (h *ContractHandler) ListTargets(c *gin.Context) {
	callerID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}
	contractID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid contract id")
		return
	}
	list, err := h.service.ListTargets(c.Request.Context(), callerID, contractID)
	if err != nil {
		h.writeError(c, "list promotion targets", err)
		return
	}
	response.Success(c, gin.H{"targets": list, "count": len(list)})
}

func (h *ContractHandler) writeError(c *gin.Context, op string, err error) {
	// Struct-typed domain errors need errors.As with pointer targets, so they
	// are handled before the switch over the sentinel errors.
	var slotErr *contractApp.ErrPromotionSellerSlotOccupied
	if errors.As(err, &slotErr) {
		response.Error(c, http.StatusConflict, "PROMOTION_SLOT_OCCUPIED",
			"You already have an active promotion contract of this kind")
		return
	}
	var budgetErr *contractApp.ErrPromotionBudgetBelowMinimum
	if errors.As(err, &budgetErr) {
		response.Error(c, http.StatusBadRequest, "PROMOTION_BUDGET_BELOW_MINIMUM",
			"Promotion budget is below the minimum required for the chosen duration")
		return
	}
	var preconditionErr *contractApp.ErrPromotionApprovalPreconditionFailed
	if errors.As(err, &preconditionErr) {
		response.Error(c, http.StatusConflict, "PROMOTION_APPROVAL_PRECONDITION_FAILED",
			"Promotion cannot be approved: "+preconditionErr.Reason)
		return
	}

	switch {
	case errors.Is(err, contractApp.ErrPromotionIdempotencyKeyRequired):
		response.Error(c, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Idempotency-Key header is required")
	case errors.Is(err, contractApp.ErrPromotionIdempotencyConflict):
		response.Error(c, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "This idempotency key was already used with different data")
	case errors.Is(err, contractApp.ErrPromotionNotPendingReview):
		response.Error(c, http.StatusConflict, "PROMOTION_NOT_PENDING_REVIEW", "Promotion is not pending review")
	case errors.Is(err, contractApp.ErrPromotionReviewReasonRequired):
		response.Error(c, http.StatusBadRequest, "PROMOTION_REVIEW_REASON_REQUIRED", "Review reason is required")
	case errors.Is(err, contractApp.ErrPromotionNotApproved):
		response.Error(c, http.StatusConflict, "PROMOTION_NOT_APPROVED", "Promotion is not approved")
	case errors.Is(err, contractApp.ErrPromotionNotPayable):
		response.Error(c, http.StatusConflict, "PROMOTION_NOT_PAYABLE", "Promotion is not payable")
	case errors.Is(err, contractApp.ErrPromotionTargetMutationBeforeActive):
		response.Error(c, http.StatusConflict, "PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE",
			"Promotion targets cannot be changed before the campaign is active")
	case errors.Is(err, contractApp.ErrPromotionCreativeInvalidated):
		response.Error(c, http.StatusConflict, "PROMOTION_CREATIVE_INVALIDATED", "Promotion creative is invalidated")
	case errors.Is(err, contractApp.ErrPromotionCreativeRequired):
		response.Error(c, http.StatusBadRequest, "PROMOTION_CREATIVE_REQUIRED", "External promotion requires a creative and media")
	case errors.Is(err, contractApp.ErrPromotionCreativeInvalid):
		response.Error(c, http.StatusBadRequest, "PROMOTION_CREATIVE_INVALID", "External promotion creative is invalid")
	case errors.Is(err, contractApp.ErrPromotionStorageKeyImmutable):
		response.Error(c, http.StatusConflict, "PROMOTION_STORAGE_KEY_IMMUTABLE", "Storage key is already attached to a creative asset")
	case errors.Is(err, contractApp.ErrPromotionMediaValidationUnavailable):
		response.Error(c, http.StatusServiceUnavailable, "MEDIA_PROCESSING_STATUS_UNAVAILABLE", "Media validation authority is unavailable")
	case errors.Is(err, auth.ErrCommerceRestricted):
		response.Error(c, http.StatusForbidden, "COMMERCE_RESTRICTED",
			"Your account has an active commerce restriction. Please wait for the restriction to expire.")
	case errors.Is(err, auth.ErrMarketAuthorityRequired):
		response.MarketAuthorityRequired(c, "Active seller subscription required to create a promotion contract")
	case errors.Is(err, contractApp.ErrPromotionDisabled):
		response.Error(c, http.StatusForbidden, "PROMOTION_DISABLED", "Promotion is disabled by platform policy")
	case errors.Is(err, contractApp.ErrPromotionBillingNotConfig):
		response.Error(c, http.StatusServiceUnavailable, "PROMOTION_BILLING_UNAVAILABLE", "Promotion billing authority is not configured")
	case errors.Is(err, financeApp.ErrPromotionCreditInsufficient):
		response.Error(c, http.StatusBadRequest, "PROMOTION_CREDIT_INSUFFICIENT", "Insufficient Kredit Promosi for this application")
	case errors.Is(err, contractRepo.ErrContractNotFound),
		errors.Is(err, contractApp.ErrPromotionContractNotFound):
		response.Error(c, http.StatusNotFound, "CONTRACT_NOT_FOUND", "Promotion contract not found")
	case errors.Is(err, contractApp.ErrPromotionContractNotOwned):
		response.Error(c, http.StatusForbidden, "CONTRACT_NOT_OWNED", "You do not own this promotion contract")
	case errors.Is(err, contractApp.ErrPromotionAlreadyFinalized):
		response.Error(c, http.StatusConflict, "PROMOTION_ALREADY_FINALIZED", "Promotion contract is already finalized")
	case errors.Is(err, contractApp.ErrPromotionKindInvalid):
		response.Error(c, http.StatusBadRequest, "INVALID_PROMOTION_KIND", "Promotion kind must be internal or external")
	case errors.Is(err, contractApp.ErrPromotionBudgetInvalid):
		response.Error(c, http.StatusBadRequest, "INVALID_PROMOTION_BUDGET", "Promotion budget must be a positive Rupiah integer")
	case errors.Is(err, contractApp.ErrQueueEmpty):
		response.Error(c, http.StatusBadRequest, "PROMOTION_QUEUE_REQUIRED", "A promotion must have at least one target before funding")
	case errors.Is(err, contractApp.ErrQueueFull):
		response.Error(c, http.StatusConflict, "QUEUE_FULL", "Promotion target queue is full (max 10)")
	case errors.Is(err, contractApp.ErrQueueDuplicate):
		response.Error(c, http.StatusConflict, "QUEUE_DUPLICATE", "Target already in queue")
	case errors.Is(err, contractApp.ErrQueueExternalMismatch):
		response.Error(c, http.StatusBadRequest, "QUEUE_KIND_MISMATCH", "Target type does not match contract kind")
	case errors.Is(err, contractApp.ErrExternalSingleTarget):
		response.Error(c, http.StatusBadRequest, "EXTERNAL_SINGLE_TARGET",
			"An external promotion promotes exactly one object")
	case errors.Is(err, contractApp.ErrExternalNoTargetMutation):
		response.Error(c, http.StatusConflict, "EXTERNAL_TARGET_IMMUTABLE",
			"An external promotion's object cannot be changed after creation")
	case errors.Is(err, contractApp.ErrPromotionPlacementInvalid):
		response.Error(c, http.StatusBadRequest, "INVALID_PROMOTION_PLACEMENT",
			"Promotion placement must be feed_slot_1, feed_slot_2, marketplace_for_sale, or marketplace_auction")
	case errors.Is(err, contractApp.ErrPromotionGeographyRequired):
		response.Error(c, http.StatusBadRequest, "PROMOTION_GEOGRAPHY_REQUIRED", "Select at least one city/regency or explicitly choose Seluruh Indonesia")
	case errors.Is(err, contractApp.ErrPromotionGeographyContradictory):
		response.Error(c, http.StatusBadRequest, "PROMOTION_GEOGRAPHY_CONFLICT", "Seluruh Indonesia cannot be combined with selected cities/regencies")
	case errors.Is(err, contractApp.ErrPromotionDurationInvalid):
		response.Error(c, http.StatusBadRequest, "INVALID_PROMOTION_DURATION", "Promotion duration is invalid or out of representable range")
	case errors.Is(err, contractApp.ErrPromotionNotPausable):
		response.Error(c, http.StatusConflict, "PROMOTION_NOT_PAUSABLE", "Only an active promotion can be paused")
	case errors.Is(err, contractApp.ErrPromotionNotResumable):
		response.Error(c, http.StatusConflict, "PROMOTION_NOT_RESUMABLE", "Only a paused promotion can be resumed")
	case errors.Is(err, contractApp.ErrPromotionResumeIneligible):
		response.Error(c, http.StatusConflict, "PROMOTION_RESUME_INELIGIBLE",
			"This promotion cannot resume yet: its delivery requirements are not met. You may stop it instead.")
	case errors.Is(err, contractApp.ErrPromotionPauseClockSkew):
		response.Error(c, http.StatusConflict, "PROMOTION_PAUSE_STATE_INVALID", "Promotion pause state is inconsistent")
	default:
		h.log.Error(op+" failed", zap.Error(err))
		response.Error(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to "+op)
	}
}
