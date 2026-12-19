package http

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/audit"
	resolutionApp "github.com/hishumi/backend/internal/commerce/order/resolution/application"
	resolutionEntity "github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	"github.com/hishumi/backend/internal/commerce/order/resolution/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/response"
)

// AdminHandler exposes the canonical admin review surface.
type AdminHandler struct {
	service *resolutionApp.Service
	audit   audit.Port
}

func NewAdminHandler(service *resolutionApp.Service, auditLogger audit.Port) *AdminHandler {
	return &AdminHandler{service: service, audit: auditLogger}
}

// List handles GET /api/v1/admin/resolution-cases.
func (h *AdminHandler) List(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	var f repository.ListFilters
	if s := c.Query("status"); s != "" {
		f.Status = &s
	}
	if raw := c.Query("order_id"); raw != "" {
		if id, err := uuid.Parse(raw); err == nil {
			f.OrderID = &id
		}
	}
	f.Limit, f.Offset = limit, offset
	cases, total, err := h.service.List(c.Request.Context(), f)
	if err != nil {
		response.InternalServerError(c, "Failed to list resolution cases")
		return
	}
	response.Success(c, gin.H{"cases": cases, "total": total})
}

// Detail handles GET /api/v1/admin/resolution-cases/:id.
func (h *AdminHandler) Detail(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid case ID")
		return
	}
	cs, err := h.service.GetCase(c.Request.Context(), id)
	if err != nil {
		response.InternalServerError(c, "Failed to load resolution case")
		return
	}
	if cs == nil {
		response.NotFound(c, "Resolution case not found")
		return
	}
	resolveAdminEvidenceURLs(cs)
	events, _ := h.service.ListEvents(c.Request.Context(), id)
	response.Success(c, gin.H{"case": cs, "events": events})
}

// resolveAdminEvidenceURLs projects persisted evidence references onto fresh
// readable URLs through the canonical media authority. This does not mutate the
// stored case: S3 presigned read URLs expire, so an Admin reviewing a case days
// later would otherwise receive dead links. CDN and external absolute URLs pass
// through unchanged.
func resolveAdminEvidenceURLs(cs *resolutionEntity.Case) {
	for i, evidenceURL := range cs.EvidenceURLs {
		cs.EvidenceURLs[i] = mediaresolve.ResolveOptionalValue(evidenceURL)
	}
	for i, evidenceURL := range cs.SellerEvidenceURLs {
		cs.SellerEvidenceURLs[i] = mediaresolve.ResolveOptionalValue(evidenceURL)
	}
}

// requireResolutionCapability is handler-level defense-in-depth mirroring the
// route middleware: the admin decision surface requires
// finance.resolution.manage even if the middleware chain is miswired.
func requireResolutionCapability(c *gin.Context) bool {
	actor := middleware.GetActorFromContext(c)
	if actor == nil {
		response.Unauthorized(c, "Authentication required")
		return false
	}
	if !actor.HasCapability("finance.resolution.manage") {
		response.Forbidden(c, "Insufficient permissions: finance.resolution.manage required")
		return false
	}
	return true
}

// mapDecisionError classifies service errors: capability denials are 403,
// finality conflicts are 409, everything else is 500.
func mapDecisionError(c *gin.Context, err error) {
	var decided *resolutionEntity.ErrAlreadyDecided
	switch {
	case errors.Is(err, auth.ErrUnauthorized):
		response.Forbidden(c, "Insufficient permissions: finance.resolution.manage required")
	case errors.As(err, &decided):
		response.Error(c, http.StatusConflict, "CASE_FINAL", "Resolution case is already final")
	default:
		response.InternalServerError(c, "Failed to decide resolution case")
	}
}

type decisionRequest struct {
	Decision string  `json:"decision" binding:"required,oneof=full_refund product_price_refund release"`
	Notes    *string `json:"notes,omitempty"`
}

// Decide handles POST /api/v1/admin/resolution-cases/:id/decision.
func (h *AdminHandler) Decide(c *gin.Context) {
	if !requireResolutionCapability(c) {
		return
	}
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid case ID")
		return
	}
	var req decisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	decision := resolutionEntity.AdminDecision(req.Decision)
	cs, err := h.service.AdminDecide(c.Request.Context(), id, adminID, resolutionApp.AdminDecisionInput{
		Decision: decision, Notes: req.Notes,
	})
	if err != nil {
		mapDecisionError(c, err)
		return
	}
	if h.audit != nil {
		if err := h.audit.Record(c.Request.Context(), audit.AdminEntry(adminID, audit.ActionResolutionDecided, audit.TargetTypeResolutionCase, id, map[string]interface{}{
			"decision":          string(decision),
			"amount":            cs.AdminDecisionAmount,
			"settlement_status": cs.SettlementStatus,
		})); err != nil {
			response.InternalServerError(c, "Failed to record audit")
			return
		}
	}
	response.Success(c, cs)
}

// RetrySettlement handles POST /api/v1/admin/resolution-cases/:id/retry-settlement.
func (h *AdminHandler) RetrySettlement(c *gin.Context) {
	if !requireResolutionCapability(c) {
		return
	}
	adminID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid case ID")
		return
	}
	cs, err := h.service.AdminRetrySettlement(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, auth.ErrUnauthorized) {
			response.Forbidden(c, "Insufficient permissions: finance.resolution.manage required")
			return
		}
		response.InternalServerError(c, "Failed to retry resolution settlement")
		return
	}
	if h.audit != nil {
		if err := h.audit.Record(c.Request.Context(), audit.AdminEntry(adminID, audit.ActionResolutionSettlementRetried, audit.TargetTypeResolutionCase, id, map[string]interface{}{
			"settlement_status": cs.SettlementStatus,
		})); err != nil {
			response.InternalServerError(c, "Failed to record audit")
			return
		}
	}
	response.Success(c, cs)
}
