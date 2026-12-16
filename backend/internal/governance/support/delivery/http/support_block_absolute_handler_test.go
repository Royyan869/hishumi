package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	supportApp "github.com/hishumi/backend/internal/governance/support/application"
	supportEntity "github.com/hishumi/backend/internal/governance/support/entity"
	supportRepo "github.com/hishumi/backend/internal/governance/support/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TASK 4F-3B-R1: handler-level proof that a blocked admin receives neutral
// 404 (not 403/500, not content) on every admin ticket touchpoint, and that
// unblocked admins keep working. Fully self-contained (no DB, no tagged
// helpers): the service is real except for the repository and block checker.

type blockAbsoluteFakeTx struct{ db.Tx }

type blockAbsoluteFakeTransactor struct{}

func (blockAbsoluteFakeTransactor) WithTx(_ context.Context, fn func(db.Tx) error) error {
	return fn(blockAbsoluteFakeTx{})
}

type blockAbsoluteFakeRepo struct {
	supportRepo.Repository
	ticket *supportEntity.Ticket
	page   []*supportEntity.Ticket
}

func (r *blockAbsoluteFakeRepo) GetTicketByID(context.Context, interface{}, uuid.UUID) (*supportEntity.Ticket, error) {
	if r.ticket != nil {
		return r.ticket, nil
	}
	return nil, supportRepo.ErrTicketNotFound
}

func (r *blockAbsoluteFakeRepo) ListTicketsForOrdering(context.Context, interface{}, *supportRepo.TicketFilter) ([]*supportEntity.Ticket, error) {
	return r.page, nil
}

func (r *blockAbsoluteFakeRepo) ClaimTicket(_ context.Context, _ interface{}, _, adminID uuid.UUID) (*supportEntity.Ticket, error) {
	if r.ticket == nil {
		return nil, supportRepo.ErrTicketNotFound
	}
	if r.ticket.IsAssigned() {
		return nil, supportRepo.ErrTicketAlreadyClaimed
	}
	r.ticket.AssignedAdminID = &adminID
	r.ticket.Status = supportEntity.StatusInProgress
	return r.ticket, nil
}

func (r *blockAbsoluteFakeRepo) ListStatusEventsForTickets(context.Context, interface{}, []uuid.UUID) (map[uuid.UUID][]*supportEntity.Event, error) {
	return map[uuid.UUID][]*supportEntity.Event{}, nil
}

func (r *blockAbsoluteFakeRepo) ListFirstAdminResponsesByTicketIDs(context.Context, interface{}, []uuid.UUID) (map[uuid.UUID]*time.Time, error) {
	return map[uuid.UUID]*time.Time{}, nil
}

func blockAbsoluteFakeService(repo *blockAbsoluteFakeRepo, checker supportApp.BlockChecker) *supportApp.Service {
	return supportApp.NewService(
		blockAbsoluteFakeTransactor{},
		repo,
		nil,
		nil,
		nil,
		checker,
		nil,
	)
}

type blockAbsoluteDenyChecker struct{}

func (blockAbsoluteDenyChecker) ExistsBlock(context.Context, interface{}, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

func (blockAbsoluteDenyChecker) AcquireFollowLock(context.Context, interface{}, uuid.UUID, uuid.UUID) error {
	return nil
}

func blockAbsoluteRouterForAdmin(svc *supportApp.Service, adminID uuid.UUID, caps ...string) *gin.Engine {
	actor := &capabilityEntity.Actor{ID: adminID, Role: "admin", Capabilities: caps}
	handler := &Handler{supportService: svc, adminAuditLogger: noopAdminAuditLogger{}}
	router := setupCapabilityTestRouterLike(handler, actor)
	router.GET("/admin/support/tickets/:id", handler.AdminGetTicket)
	router.GET("/admin/support/tickets", handler.ListAllTickets)
	router.PUT("/admin/support/tickets/:id/claim", handler.ClaimTicket)
	router.PUT("/admin/support/tickets/:id/resolve", handler.ResolveTicket)
	return router
}

// setupCapabilityTestRouterLike mirrors the shared capability-test router
// (actor + user_id injection) without depending on the integration-tagged
// helper file.
func setupCapabilityTestRouterLike(handler *Handler, actor *capabilityEntity.Actor) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if actor != nil {
			ctx := capability.WithActor(c.Request.Context(), actor)
			c.Request = c.Request.WithContext(ctx)
			c.Set("user_id", actor.ID)
		}
		c.Next()
	})
	return router
}

func blockAbsoluteAdminCaps() []string {
	return []string{
		capability.CapSupportTicketRead.String(),
		capability.CapSupportTicketClaim.String(),
		capability.CapSupportTicketResolve.String(),
	}
}

func TestSupportBlockAbsoluteHandlerMapping(t *testing.T) {
	userID := uuid.New()
	adminID := uuid.New()
	newTicket := func() *supportEntity.Ticket {
		ticket := supportEntity.NewTicket(userID, uuid.New(), supportEntity.CategoryPaymentIssue, supportEntity.PriorityMedium)
		ticket.ID = uuid.New()
		return ticket
	}

	t.Run("blocked admin gets 404 on ticket detail", func(t *testing.T) {
		svc := blockAbsoluteFakeService(&blockAbsoluteFakeRepo{ticket: newTicket()}, blockAbsoluteDenyChecker{})
		router := blockAbsoluteRouterForAdmin(svc, adminID, blockAbsoluteAdminCaps()...)
		req, _ := http.NewRequest(http.MethodGet, "/admin/support/tickets/"+uuid.New().String(), nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("blocked admin sees no blocked tickets in queue", func(t *testing.T) {
		ticket := newTicket()
		repo := &blockAbsoluteFakeRepo{ticket: ticket, page: []*supportEntity.Ticket{ticket}}
		svc := blockAbsoluteFakeService(repo, blockAbsoluteDenyChecker{})
		router := blockAbsoluteRouterForAdmin(svc, adminID, blockAbsoluteAdminCaps()...)
		req, _ := http.NewRequest(http.MethodGet, "/admin/support/tickets", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		data, _ := body["data"].([]any)
		assert.Empty(t, data, "blocked owner's ticket must be filtered from the queue")
	})

	t.Run("unblocked admin keeps working", func(t *testing.T) {
		ticket := newTicket()
		svc := blockAbsoluteFakeService(&blockAbsoluteFakeRepo{ticket: ticket}, allowAllBlockChecker{})
		router := blockAbsoluteRouterForAdmin(svc, adminID, blockAbsoluteAdminCaps()...)
		req, _ := http.NewRequest(http.MethodGet, "/admin/support/tickets/"+ticket.ID.String(), nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	})

	t.Run("blocked admin claim is denied as 404", func(t *testing.T) {
		svc := blockAbsoluteFakeService(&blockAbsoluteFakeRepo{ticket: newTicket()}, blockAbsoluteDenyChecker{})
		router := blockAbsoluteRouterForAdmin(svc, adminID, blockAbsoluteAdminCaps()...)
		req, _ := http.NewRequest(http.MethodPut, "/admin/support/tickets/"+uuid.New().String()+"/claim", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}
