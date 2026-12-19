package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	auctionapp "github.com/hishumi/backend/internal/commerce/auction/application"
	forsaleapp "github.com/hishumi/backend/internal/commerce/forsale/application"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// IdentityAddressChangedHandler consumes Identity's explicit address-change
// events and projects the seller's primary geography into Commerce listing
// rows. Identity never writes Commerce tables; the projection runs in its own
// Commerce-local transaction and is idempotent (at-least-once outbox).
type IdentityAddressChangedHandler struct {
	db      *db.DB
	forSale *forsaleapp.ForSaleService
	auction *auctionapp.AuctionService
	log     *zap.Logger
}

func NewIdentityAddressChangedHandler(
	database *db.DB,
	forSale *forsaleapp.ForSaleService,
	auction *auctionapp.AuctionService,
	log *zap.Logger,
) *IdentityAddressChangedHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &IdentityAddressChangedHandler{db: database, forSale: forSale, auction: auction, log: log}
}

type identityAddressChangedPayload struct {
	UserID     string `json:"user_id"`
	HasPrimary bool   `json:"has_primary"`
	ProvinceID string `json:"province_id"`
	CityID     string `json:"city_id"`
}

func (h *IdentityAddressChangedHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	if h == nil || h.db == nil {
		return fmt.Errorf("identity address changed handler is not configured")
	}
	var payload identityAddressChangedPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("parse identity.address.changed payload: %w", err)
	}
	sellerID, err := uuid.Parse(payload.UserID)
	if err != nil || sellerID == uuid.Nil {
		return fmt.Errorf("identity.address.changed payload has invalid user_id")
	}
	provinceID, cityID := payload.ProvinceID, payload.CityID
	if !payload.HasPrimary {
		provinceID, cityID = "", ""
	}
	return h.db.WithTx(ctx, func(tx db.Tx) error {
		if h.forSale != nil {
			if err := h.forSale.ApplySellerOriginChanged(ctx, tx, sellerID, provinceID, cityID); err != nil {
				return fmt.Errorf("project seller origin to for_sales: %w", err)
			}
		}
		if h.auction != nil {
			if err := h.auction.ApplySellerOriginChanged(ctx, tx, sellerID, provinceID, cityID); err != nil {
				return fmt.Errorf("project seller origin to auctions: %w", err)
			}
		}
		return nil
	})
}

var _ EventHandler = (*IdentityAddressChangedHandler)(nil)

// SetupIdentityAddressChangedHandler wires the single Commerce consumer for
// identity.address.changed.
func (w *OutboxWorker) SetupIdentityAddressChangedHandler(
	database *db.DB,
	forSale *forsaleapp.ForSaleService,
	auction *auctionapp.AuctionService,
) *OutboxWorker {
	handler := NewIdentityAddressChangedHandler(database, forSale, auction, w.log)
	w.dispatcher.Register(events.EventIdentityAddressChanged, handler)
	w.log.Info("Identity address-changed Commerce projection handler registered")
	return w
}
