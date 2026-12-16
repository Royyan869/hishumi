package http

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/response"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	"go.uber.org/zap"
)

// QualificationRequest carries ONLY client evidence. Contract, target,
// viewer, surface, and placement are derived from the server-issued ticket.
type QualificationRequest struct {
	TicketID           uuid.UUID `json:"ticket_id" binding:"required"`
	EvidenceID         uuid.UUID `json:"evidence_id" binding:"required"`
	MinVisibleFraction float64   `json:"min_visible_fraction" binding:"required"`
	ContinuousMS       int64     `json:"continuous_ms" binding:"required"`
	SampleCount        int       `json:"sample_count" binding:"required"`
}

// QualificationHandler owns the single financial QVI command surface.
type QualificationHandler struct {
	recorder deliveryApp.QviRecorder
	log      *zap.Logger
}

func NewQualificationHandler(recorder deliveryApp.QviRecorder, log *zap.Logger) *QualificationHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &QualificationHandler{recorder: recorder, log: log}
}

// RecordQualifiedView handles POST /api/v1/promotions/qualifications.
func (h *QualificationHandler) RecordQualifiedView(c *gin.Context) {
	viewerID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	var req QualificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_REQUEST",
			"ticket_id, evidence_id, min_visible_fraction, continuous_ms and sample_count are required")
		return
	}

	if h.recorder == nil {
		response.Error(c, http.StatusInternalServerError, "QVI_UNAVAILABLE", "qualification authority not configured")
		return
	}

	qi, duplicate, err := h.recorder.RecordQualifiedView(c.Request.Context(), deliveryApp.RecordQualifiedViewInput{
		TicketID:           req.TicketID,
		ViewerID:           viewerID,
		EvidenceID:         req.EvidenceID,
		MinVisibleFraction: req.MinVisibleFraction,
		ContinuousMS:       req.ContinuousMS,
		SampleCount:        req.SampleCount,
	})
	if err != nil {
		h.writeError(c, req.TicketID, err)
		return
	}

	response.Success(c, gin.H{
		"qualified_impression_id": qi.ID.String(),
		"duplicate":               duplicate,
	})
}

func (h *QualificationHandler) writeError(c *gin.Context, ticketID uuid.UUID, err error) {
	switch {
	case errors.Is(err, deliveryApp.ErrEvidenceInsufficient):
		response.Error(c, http.StatusUnprocessableEntity, "EVIDENCE_INSUFFICIENT", err.Error())
	case errors.Is(err, deliveryApp.ErrEvidenceReplay):
		response.Error(c, http.StatusConflict, "EVIDENCE_REPLAY", err.Error())
	case errors.Is(err, deliveryApp.ErrTicketNotFound):
		response.Error(c, http.StatusNotFound, "TICKET_NOT_FOUND", err.Error())
	case errors.Is(err, deliveryApp.ErrTicketViewerMismatch),
		errors.Is(err, deliveryApp.ErrViewerIneligible),
		errors.Is(err, deliveryApp.ErrTicketSelfDelivery),
		errors.Is(err, deliveryApp.ErrGeoIneligible):
		response.Error(c, http.StatusForbidden, "TICKET_FORBIDDEN", err.Error())
	case errors.Is(err, deliveryApp.ErrTicketExpired):
		response.Error(c, http.StatusGone, "TICKET_EXPIRED", err.Error())
	case errors.Is(err, deliveryApp.ErrTicketNotIssued),
		errors.Is(err, deliveryApp.ErrContractNotActive),
		errors.Is(err, deliveryApp.ErrPlacementNotBillable),
		errors.Is(err, deliveryApp.ErrTargetTypeNotBillable):
		response.Error(c, http.StatusConflict, "NOT_QUALIFIABLE", err.Error())
	case errors.Is(err, deliveryApp.ErrDeliveryDisabled):
		response.Error(c, http.StatusServiceUnavailable, "DELIVERY_DISABLED", err.Error())
	default:
		var target *deliveryApp.ErrTargetIneligible
		if errors.As(err, &target) {
			response.Error(c, http.StatusConflict, "TARGET_INELIGIBLE", err.Error())
			return
		}
		h.log.Error("promotion qualified view failed",
			zap.String("ticket_id", ticketID.String()),
			zap.Error(err),
		)
		response.Error(c, http.StatusInternalServerError, "QVI_FAILED", err.Error())
	}
}
