package http

// SUPPORT SCOPE J — canonical category rename on the admin update endpoint.
//
// Proves the update binding accepts only the canonical taxonomy: the retired
// `listing_issue` value is rejected, the canonical `product_issue` is accepted,
// and unrelated canonical categories remain accepted.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	supportEntity "github.com/hishumi/backend/internal/governance/support/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type updateCategoryRecordingRepo struct {
	ownershipMockRepo
	updated *supportEntity.Category
}

func (m *updateCategoryRecordingRepo) UpdateCategory(ctx context.Context, tx interface{}, ticketID uuid.UUID, category supportEntity.Category) error {
	m.updated = &category
	return nil
}

func setupUpdateCategoryRouter(handler *Handler, adminID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", adminID)
		c.Next()
	})
	router.PUT("/support/tickets/:id/category", handler.UpdateTicketCategory)
	return router
}

func newUpdateCategoryTestHandler(repo *updateCategoryRecordingRepo) (*Handler, *supportEntity.Ticket) {
	ticket := supportEntity.NewTicket(uuid.New(), uuid.New(), supportEntity.CategoryAccountIssue, supportEntity.PriorityMedium)
	ticket.ID = uuid.New()
	repo.ticket = ticket

	handler := newCreateTicketHandler(repo, &ownershipMockOrderEscrowService{})
	handler.adminAuditLogger = noopAdminAuditLogger{}
	return handler, ticket
}

func TestHandler_UpdateTicketCategory_CanonicalTaxonomy(t *testing.T) {
	adminID := uuid.New()

	cases := []struct {
		name     string
		category string
		want     int
	}{
		{name: "retired listing_issue is rejected", category: "listing_issue", want: http.StatusBadRequest},
		{name: "canonical product_issue is accepted", category: "product_issue", want: http.StatusOK},
		{name: "other canonical category is still accepted", category: "order_issue", want: http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &updateCategoryRecordingRepo{}
			handler, ticket := newUpdateCategoryTestHandler(repo)
			router := setupUpdateCategoryRouter(handler, adminID)

			body := `{"category":"` + tc.category + `"}`
			req, _ := http.NewRequest("PUT", "/support/tickets/"+ticket.ID.String()+"/category", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			require.Equal(t, tc.want, w.Code, "response: %s", w.Body.String())
			if tc.want == http.StatusBadRequest {
				assert.Nil(t, repo.updated, "a rejected category must never reach the repository")
				return
			}

			require.NotNil(t, repo.updated)
			assert.Equal(t, supportEntity.Category(tc.category), *repo.updated)
		})
	}
}
