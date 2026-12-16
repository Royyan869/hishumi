package http

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/middleware"
	outboxApp "github.com/hishumi/backend/internal/platform/outbox/application"
	"github.com/hishumi/backend/internal/platform/response"
)

// OutboxDeadLetterManager exposes terminal outbox events and controlled replay.
// Replay is a backend operation that returns the event to the existing outbox
// worker; the HTTP handler never runs a domain handler directly.
type OutboxDeadLetterManager interface {
	ListDeadLetters(ctx context.Context, page, pageSize int) ([]outboxApp.DeadLetterEvent, int, error)
	ReplayDeadLetter(ctx context.Context, actorID, eventID uuid.UUID) (*outboxApp.DeadLetterEvent, error)
}

// SetOutboxDeadLetterManager wires the manual dead-letter replay authority.
func (h *AdminHandler) SetOutboxDeadLetterManager(m OutboxDeadLetterManager) {
	h.outboxDeadLetters = m
}

type OutboxDeadLetterResponse struct {
	ID             uuid.UUID  `json:"id"`
	AggregateType  string     `json:"aggregate_type"`
	AggregateID    uuid.UUID  `json:"aggregate_id"`
	EventType      string     `json:"event_type"`
	Status         string     `json:"status"`
	RetryCount     int        `json:"retry_count"`
	IdempotencyKey string     `json:"idempotency_key"`
	LastError      string     `json:"last_error"`
	DeadLetterAt   *time.Time `json:"dead_letter_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func outboxDeadLetterResponse(e outboxApp.DeadLetterEvent) OutboxDeadLetterResponse {
	return OutboxDeadLetterResponse{
		ID:             e.ID,
		AggregateType:  e.AggregateType,
		AggregateID:    e.AggregateID,
		EventType:      e.EventType,
		Status:         e.Status,
		RetryCount:     e.RetryCount,
		IdempotencyKey: e.IdempotencyKey,
		LastError:      e.LastError,
		DeadLetterAt:   e.DeadLetterAt,
		CreatedAt:      e.CreatedAt,
		UpdatedAt:      e.UpdatedAt,
	}
}

// GetOutboxDeadLetters handles GET /api/v1/admin/outbox/dead-letters.
// Payload is deliberately excluded from the operator view.
func (h *AdminHandler) GetOutboxDeadLetters(c *gin.Context) {
	if h.outboxDeadLetters == nil {
		response.InternalServerError(c, "Outbox dead-letter monitoring not configured")
		return
	}
	if _, ok := middleware.MustGetUserIDFromContext(c); !ok {
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	records, total, err := h.outboxDeadLetters.ListDeadLetters(c.Request.Context(), page, pageSize)
	if err != nil {
		response.InternalServerError(c, "Failed to fetch outbox dead letters")
		return
	}

	out := make([]OutboxDeadLetterResponse, len(records))
	for i, record := range records {
		out[i] = outboxDeadLetterResponse(record)
	}

	response.SuccessWithMeta(c, gin.H{
		"dead_letters": out,
	}, &response.Meta{
		Page:       page,
		PerPage:    pageSize,
		Total:      total,
		TotalPages: (total + pageSize - 1) / pageSize,
	})
}

// ReplayOutboxDeadLetter handles POST
// /api/v1/admin/outbox/dead-letters/:id/replay.
//
// The replay only moves a terminal dead-letter row back to pending. It never
// creates a new event, changes payload/idempotency identity, or executes a
// handler in this request.
func (h *AdminHandler) ReplayOutboxDeadLetter(c *gin.Context) {
	if h.outboxDeadLetters == nil {
		response.InternalServerError(c, "Outbox dead-letter replay not configured")
		return
	}
	actorID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid outbox event ID")
		return
	}

	replayed, err := h.outboxDeadLetters.ReplayDeadLetter(c.Request.Context(), actorID, id)
	switch {
	case errors.Is(err, outboxApp.ErrDeadLetterNotFound):
		response.NotFound(c, "Outbox event not found")
		return
	case errors.Is(err, outboxApp.ErrDeadLetterNotReplayable):
		response.Conflict(c, "Outbox event is not dead_letter or has already been replayed")
		return
	case err != nil:
		response.InternalServerError(c, "Failed to replay outbox dead letter")
		return
	}

	response.Success(c, gin.H{
		"id":              replayed.ID,
		"event_type":      replayed.EventType,
		"idempotency_key": replayed.IdempotencyKey,
		"status":          "pending",
		"replayed":        true,
	})
}
