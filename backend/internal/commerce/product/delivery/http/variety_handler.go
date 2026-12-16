package http

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/hishumi/backend/internal/commerce/product/entity"
	"github.com/hishumi/backend/internal/commerce/product/repository"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
)

// VarietyHandler serves the active master Variety catalog.
type VarietyHandler struct {
	productRepo repository.ProductRepository
	db          *db.DB
}

// NewVarietyHandler creates a VarietyHandler.
func NewVarietyHandler(productRepo repository.ProductRepository, database *db.DB) *VarietyHandler {
	return &VarietyHandler{productRepo: productRepo, db: database}
}

// ListActiveVarieties handles GET /api/v1/varieties.
//
// Returns the active master catalog ordered by sort_order then
// display_name: [{id, slug, display_name}]. Public browse surface —
// mobile uses this to send variety_id on create/relist.
func (h *VarietyHandler) ListActiveVarieties(c *gin.Context) {
	ctx := context.Background()
	var varieties []entity.VarietyMaster
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		varieties, err = h.productRepo.ListActiveVarieties(ctx, tx)
		return err
	})
	if err != nil {
		response.InternalServerError(c, "Failed to list varieties")
		return
	}
	if varieties == nil {
		varieties = []entity.VarietyMaster{}
	}
	response.Success(c, gin.H{"varieties": varieties})
}
