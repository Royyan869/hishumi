package http

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	addressApp "github.com/hishumi/backend/internal/identity/address/application"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/geography"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// AddressHandler handles address CRUD endpoints.
type AddressHandler struct {
	service     *addressApp.AddressService
	roleChecker auth.RoleChecker
	db          *db.DB
	log         *zap.Logger
}

// NewAddressHandler creates a new AddressHandler.
func NewAddressHandler(
	service *addressApp.AddressService,
	roleChecker auth.RoleChecker,
	database *db.DB,
	log *zap.Logger,
) *AddressHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &AddressHandler{
		service:     service,
		roleChecker: roleChecker,
		db:          database,
		log:         log,
	}
}

// ============================================================================
// DTOs
// ============================================================================

// Create/Update requests carry ONLY identity codes plus street/notes. Region
// names and the postal code are never accepted from the client: the server
// resolves them from the canonical Geography Master, so a client label can
// never become stored geography.
//
// is_primary is deliberately NOT part of this request either. Primary-ness is
// a server-side invariant: the first active address is primary, later
// addresses are not, and an explicit switch uses POST /:id/primary.
type createAddressRequest struct {
	Nickname      string   `json:"nickname"`
	ProvinceID    string   `json:"province_id" binding:"required"`
	CityID        string   `json:"city_id" binding:"required"`
	DistrictID    string   `json:"district_id" binding:"required"`
	VillageID     string   `json:"village_id" binding:"required"`
	StreetAddress string   `json:"street_address" binding:"required"`
	Notes         string   `json:"notes"`
	Latitude      *float64 `json:"latitude"`
	Longitude     *float64 `json:"longitude"`
	// IsMapLocationShared is the EXPLICIT publication opt-in. Defaults to
	// false: a pinpoint saved for delivery is never published implicitly.
	IsMapLocationShared bool `json:"is_map_location_shared"`
}

type updateAddressRequest struct {
	Nickname      *string  `json:"nickname"`
	ProvinceID    *string  `json:"province_id"`
	CityID        *string  `json:"city_id"`
	DistrictID    *string  `json:"district_id"`
	VillageID     *string  `json:"village_id"`
	StreetAddress *string  `json:"street_address"`
	Notes         *string  `json:"notes"`
	Latitude      *float64 `json:"latitude"`
	Longitude     *float64 `json:"longitude"`
	// Tri-state publication flag: nil = unchanged, true/false = explicit set.
	IsMapLocationShared *bool `json:"is_map_location_shared"`
}

type addressResponse struct {
	ID                     string   `json:"id"`
	UserID                 string   `json:"user_id"`
	Nickname               string   `json:"nickname"`
	ProvinceID             string   `json:"province_id"`
	ProvinceName           string   `json:"province_name"`
	CityID                 string   `json:"city_id"`
	CityName               string   `json:"city_name"`
	DistrictID             string   `json:"district_id"`
	DistrictName           string   `json:"district_name"`
	VillageID              string   `json:"village_id"`
	VillageName            string   `json:"village_name"`
	StreetAddress          string   `json:"street_address"`
	PostalCode             string   `json:"postal_code"`
	Notes                  string   `json:"notes"`
	IsPrimary              bool     `json:"is_primary"`
	IsAvailableForCheckout bool     `json:"is_available_for_checkout"`
	Latitude               *float64 `json:"latitude"`
	Longitude              *float64 `json:"longitude"`
	HasCoordinates         bool     `json:"has_coordinates"`
	// IsMapLocationShared is the owner's explicit publication decision. The
	// coordinates travel here only to the OWNER (this endpoint is self-scoped);
	// other users never receive them from this contract.
	IsMapLocationShared bool   `json:"is_map_location_shared"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
}

type addressListResponse struct {
	Data  []addressResponse `json:"data"`
	Total int               `json:"total"`
}

type addressCountResponse struct {
	Total int64 `json:"total"`
}

// ============================================================================
// HELPERS
// ============================================================================

// respondAddressError maps address-domain errors to stable API codes. Mobile
// branches on the code, never on backend prose.
func respondAddressError(c *gin.Context, err error) {
	switch {
	case addressApp.IsMaxAddressesReachedError(err):
		response.Error(c, http.StatusConflict, "ADDRESS_LIMIT_REACHED", err.Error())
	case addressApp.IsPrimaryAddressCannotBeDeletedError(err):
		response.Error(c, http.StatusConflict, "PRIMARY_ADDRESS_CANNOT_BE_DELETED", err.Error())
	case addressApp.IsAddressNotOwnedError(err):
		response.Error(c, http.StatusForbidden, "ADDRESS_NOT_OWNED", "Address not owned by user")
	case addressApp.IsAddressUnavailableError(err):
		response.Error(c, http.StatusConflict, "ADDRESS_UNAVAILABLE", "Address is no longer available")
	case addressApp.IsAddressNotFoundError(err):
		response.Error(c, http.StatusNotFound, "ADDRESS_NOT_FOUND", "Address not found")
	case errors.Is(err, geography.ErrInvalidGeography):
		response.Error(c, http.StatusBadRequest, "INVALID_GEOGRAPHY", err.Error())
	default:
		response.Error(c, http.StatusBadRequest, "INVALID_ADDRESS", err.Error())
	}
}

func toAddressResponse(a *addressEntity.Address) addressResponse {
	return addressResponse{
		ID:                     a.ID.String(),
		UserID:                 a.UserID.String(),
		Nickname:               a.Nickname,
		ProvinceID:             a.ProvinceID,
		ProvinceName:           a.ProvinceName,
		CityID:                 a.CityID,
		CityName:               a.CityName,
		DistrictID:             a.DistrictID,
		DistrictName:           a.DistrictName,
		VillageID:              a.VillageID,
		VillageName:            a.VillageName,
		StreetAddress:          a.StreetAddress,
		PostalCode:             a.PostalCode,
		Notes:                  a.Notes,
		IsPrimary:              a.IsPrimary,
		IsAvailableForCheckout: a.IsAvailableForCheckout,
		Latitude:               a.Latitude,
		Longitude:              a.Longitude,
		HasCoordinates:         a.Latitude != nil && a.Longitude != nil,
		IsMapLocationShared:    a.IsMapLocationShared,
		CreatedAt:              a.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:              a.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// ============================================================================
// HANDLERS
// ============================================================================

// CreateAddress handles POST /addresses
func (h *AddressHandler) CreateAddress(c *gin.Context) {
	ctx := c.Request.Context()

	userID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	var req createAddressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	tx, err := h.db.BeginTx(ctx)
	if err != nil {
		response.InternalError(c, "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	address, err := h.service.CreateAddress(ctx, tx, addressApp.CreateAddressInput{
		UserID:        userID,
		Nickname:      req.Nickname,
		ProvinceID:    req.ProvinceID,
		CityID:        req.CityID,
		DistrictID:    req.DistrictID,
		VillageID:     req.VillageID,
		StreetAddress: req.StreetAddress,
		Latitude:      req.Latitude,
		Longitude:     req.Longitude,
		Notes:         req.Notes,

		IsMapLocationShared: req.IsMapLocationShared,
	})
	if err != nil {
		respondAddressError(c, err)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.InternalError(c, "Failed to commit transaction")
		return
	}

	response.Created(c, toAddressResponse(address))
}

// ListAddresses handles GET /addresses
func (h *AddressHandler) ListAddresses(c *gin.Context) {
	ctx := c.Request.Context()

	userID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	tx, err := h.db.BeginTx(ctx)
	if err != nil {
		response.InternalError(c, "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	addresses, err := h.service.ListUserAddresses(ctx, tx, userID)
	if err != nil {
		response.InternalError(c, "Failed to list addresses")
		return
	}

	_ = tx.Commit(ctx)

	data := make([]addressResponse, len(addresses))
	for i, a := range addresses {
		data[i] = toAddressResponse(a)
	}

	response.Success(c, addressListResponse{
		Data:  data,
		Total: len(data),
	})
}

// GetPrimary handles GET /addresses/primary
func (h *AddressHandler) GetPrimary(c *gin.Context) {
	ctx := c.Request.Context()

	userID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	tx, err := h.db.BeginTx(ctx)
	if err != nil {
		response.InternalError(c, "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	address, err := h.service.GetPrimaryFiltered(ctx, tx, userID)
	if err != nil {
		response.InternalError(c, "Failed to get primary address")
		return
	}

	_ = tx.Commit(ctx)

	if address == nil {
		response.NotFound(c, "No primary address set")
		return
	}

	response.Success(c, toAddressResponse(address))
}

// GetCount handles GET /addresses/count
func (h *AddressHandler) GetCount(c *gin.Context) {
	ctx := c.Request.Context()

	userID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	tx, err := h.db.BeginTx(ctx)
	if err != nil {
		response.InternalError(c, "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	count, err := h.service.CountByUserID(ctx, tx, userID)
	if err != nil {
		response.InternalError(c, "Failed to count addresses")
		return
	}

	_ = tx.Commit(ctx)

	response.Success(c, addressCountResponse{
		Total: count.Total,
	})
}

// GetAddress handles GET /addresses/:id
func (h *AddressHandler) GetAddress(c *gin.Context) {
	ctx := c.Request.Context()

	userID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	addressID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid address ID")
		return
	}

	tx, err := h.db.BeginTx(ctx)
	if err != nil {
		response.InternalError(c, "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	address, err := h.service.GetAddress(ctx, tx, addressID, userID)
	if err != nil {
		respondAddressError(c, err)
		return
	}

	_ = tx.Commit(ctx)

	response.Success(c, toAddressResponse(address))
}

// UpdateAddress handles PUT /addresses/:id
func (h *AddressHandler) UpdateAddress(c *gin.Context) {
	ctx := c.Request.Context()

	userID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	addressID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid address ID")
		return
	}

	var req updateAddressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	tx, err := h.db.BeginTx(ctx)
	if err != nil {
		response.InternalError(c, "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	// Get existing address to merge partial updates
	existing, err := h.service.GetAddress(ctx, tx, addressID, userID)
	if err != nil {
		respondAddressError(c, err)
		return
	}

	// Build update input: merge existing with partial request
	input := addressApp.UpdateAddressInput{
		AddressID:     addressID,
		UserID:        userID,
		Nickname:      existing.Nickname,
		ProvinceID:    existing.ProvinceID,
		CityID:        existing.CityID,
		DistrictID:    existing.DistrictID,
		VillageID:     existing.VillageID,
		StreetAddress: existing.StreetAddress,
		Latitude:      existing.Latitude,
		Longitude:     existing.Longitude,
		Notes:         existing.Notes,

		IsMapLocationShared: existing.IsMapLocationShared,
	}

	if req.Nickname != nil {
		input.Nickname = *req.Nickname
	}
	if req.ProvinceID != nil {
		input.ProvinceID = *req.ProvinceID
	}
	if req.CityID != nil {
		input.CityID = *req.CityID
	}
	if req.DistrictID != nil {
		input.DistrictID = *req.DistrictID
	}
	if req.VillageID != nil {
		input.VillageID = *req.VillageID
	}
	if req.StreetAddress != nil {
		input.StreetAddress = *req.StreetAddress
	}
	if req.Notes != nil {
		input.Notes = *req.Notes
	}
	if req.Latitude != nil {
		input.Latitude = req.Latitude
	}
	if req.Longitude != nil {
		input.Longitude = req.Longitude
	}
	if req.IsMapLocationShared != nil {
		input.IsMapLocationShared = *req.IsMapLocationShared
	}

	address, err := h.service.UpdateAddress(ctx, tx, input)
	if err != nil {
		respondAddressError(c, err)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.InternalError(c, "Failed to commit transaction")
		return
	}

	response.Success(c, toAddressResponse(address))
}

// DeleteAddress handles DELETE /addresses/:id
func (h *AddressHandler) DeleteAddress(c *gin.Context) {
	ctx := c.Request.Context()

	userID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	addressID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid address ID")
		return
	}

	tx, err := h.db.BeginTx(ctx)
	if err != nil {
		response.InternalError(c, "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	if err := h.service.DeleteAddress(ctx, tx, addressID, userID); err != nil {
		respondAddressError(c, err)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.InternalError(c, "Failed to commit transaction")
		return
	}

	response.NoContent(c)
}

// SetPrimary handles POST /addresses/:id/primary
func (h *AddressHandler) SetPrimary(c *gin.Context) {
	ctx := c.Request.Context()

	userID, err := middleware.GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "Authentication required")
		return
	}

	addressID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid address ID")
		return
	}

	tx, err := h.db.BeginTx(ctx)
	if err != nil {
		response.InternalError(c, "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	if err := h.service.SetPrimary(ctx, tx, addressID, userID); err != nil {
		respondAddressError(c, err)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.InternalError(c, "Failed to commit transaction")
		return
	}

	response.Success(c, gin.H{"message": "Primary address updated"})
}
