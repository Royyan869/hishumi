package http

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	resolutionApp "github.com/hishumi/backend/internal/commerce/order/resolution/application"
	resolutionEntity "github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/response"
)

// Handler exposes the buyer/seller Resolution Case surface.
type Handler struct {
	service *resolutionApp.Service
}

func NewHandler(service *resolutionApp.Service) *Handler {
	return &Handler{service: service}
}

type createCaseRequest struct {
	ReasonCode   string   `json:"reason_code" binding:"required"`
	Description  *string  `json:"description,omitempty"`
	EvidenceURLs []string `json:"evidence_urls,omitempty"`
}

// Create handles POST /api/v1/orders/:id/resolution-case.
func (h *Handler) Create(c *gin.Context) {
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}
	userID, ok := userFromContext(c)
	if !ok {
		return
	}
	if c.GetHeader("Idempotency-Key") == "" {
		response.BadRequest(c, "Idempotency-Key header required")
		return
	}
	var req createCaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	reason := resolutionEntity.ReasonCode(req.ReasonCode)
	if !reason.IsValid() {
		response.BadRequest(c, "Invalid reason_code")
		return
	}
	if len(req.EvidenceURLs) == 0 {
		response.BadRequest(c, "At least one evidence media item is required")
		return
	}
	cs, err := h.service.CreateCase(c.Request.Context(), orderID, userID, resolutionApp.CreateInput{
		ReasonCode: reason, Description: req.Description,
		EvidenceURLs: req.EvidenceURLs,
	})
	if err != nil {
		writeError(c, err)
		return
	}
	response.Created(c, cs)
}

// GetByOrder handles GET /api/v1/orders/:id/resolution-case.
func (h *Handler) GetByOrder(c *gin.Context) {
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid order ID")
		return
	}
	userID, ok := userFromContext(c)
	if !ok {
		return
	}
	cs, err := h.service.GetCaseByOrder(c.Request.Context(), orderID)
	if err != nil {
		response.InternalServerError(c, "Failed to load resolution case")
		return
	}
	if cs == nil {
		response.NotFound(c, "Resolution case not found")
		return
	}
	if userID != cs.BuyerID && userID != cs.SellerID {
		response.Forbidden(c, "You are not a participant in this order")
		return
	}
	response.Success(c, cs)
}

// GetByID handles GET /api/v1/resolution-cases/:id.
func (h *Handler) GetByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid case ID")
		return
	}
	userID, ok := userFromContext(c)
	if !ok {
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
	if userID != cs.BuyerID && userID != cs.SellerID {
		response.Forbidden(c, "You are not a participant in this order")
		return
	}
	response.Success(c, cs)
}

type sellerResponseRequest struct {
	Decision     string   `json:"decision" binding:"required,oneof=accepted rejected"`
	RefundType   string   `json:"refund_type,omitempty"`
	Notes        *string  `json:"notes,omitempty"`
	EvidenceURLs []string `json:"evidence_urls,omitempty"`
}

// SellerRespond handles POST /api/v1/resolution-cases/:id/seller-response.
func (h *Handler) SellerRespond(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid case ID")
		return
	}
	userID, ok := userFromContext(c)
	if !ok {
		return
	}
	var req sellerResponseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	decision := resolutionEntity.SellerDecision(req.Decision)
	refundType := resolutionEntity.RefundType(req.RefundType)
	if decision == resolutionEntity.SellerAccepted {
		// Canonical rule: seller acceptance is always a Full Refund. An
		// explicit Product-Only acceptance is rejected; an absent or full
		// type is normalized to full before reaching the service.
		if req.RefundType != "" && refundType != resolutionEntity.RefundTypeFull {
			response.BadRequest(c, "Seller acceptance is always a full refund")
			return
		}
		refundType = resolutionEntity.RefundTypeFull
	}
	if decision == resolutionEntity.SellerRejected {
		refundType = ""
		if req.Notes == nil || *req.Notes == "" {
			response.BadRequest(c, "Seller rejection requires a reason")
			return
		}
	}
	cs, err := h.service.SellerRespond(c.Request.Context(), id, userID, resolutionApp.SellerResponseInput{
		Decision: decision, RefundType: refundType,
		Notes: req.Notes, EvidenceURLs: req.EvidenceURLs,
	})
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, cs)
}

func userFromContext(c *gin.Context) (uuid.UUID, bool) {
	raw, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return uuid.Nil, false
	}
	id, ok := raw.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return uuid.Nil, false
	}
	return id, true
}

func writeError(c *gin.Context, err error) {
	var expired *resolutionEntity.ErrSellerWindowExpired
	var decided *resolutionEntity.ErrAlreadyDecided
	switch {
	case errors.As(err, &expired):
		response.Error(c, http.StatusConflict, "SELLER_WINDOW_EXPIRED", "Seller response window has expired")
	case errors.As(err, &decided):
		response.Error(c, http.StatusConflict, "CASE_FINAL", "Resolution case is already final")
	case errors.Is(err, auth.ErrBuyerRequired):
		response.Forbidden(c, "Only the buyer can open a resolution case")
	default:
		msg := err.Error()
		switch {
		case contains(msg, "only the buyer"):
			response.Forbidden(c, "Only the buyer can open a resolution case")
		case contains(msg, "only the seller"):
			response.Forbidden(c, "Only the seller can respond to this case")
		case contains(msg, "active resolution case"):
			response.Error(c, http.StatusConflict, "CASE_ACTIVE", "Order already has an active resolution case")
		case contains(msg, "already has a resolution case"):
			response.Error(c, http.StatusConflict, "CASE_EXISTS", "Order already has a resolution case")
		case contains(msg, "at least one evidence"):
			response.BadRequest(c, "At least one evidence media item is required")
		case contains(msg, "seller rejection requires a reason"):
			response.BadRequest(c, "Seller rejection requires a reason")
		case contains(msg, "seller acceptance is always a full refund"):
			response.BadRequest(c, "Seller acceptance is always a full refund")
		case contains(msg, "requires shipped order"):
			response.Error(c, http.StatusConflict, "INVALID_STATE", "Resolution case requires a shipped order")
		case contains(msg, "escrow"):
			response.Error(c, http.StatusConflict, "INVALID_ESCROW_STATE", "Resolution case requires escrow in holding state")
		default:
			response.InternalServerError(c, "Failed to process resolution case")
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
