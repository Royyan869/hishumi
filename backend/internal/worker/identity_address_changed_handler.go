package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	auctionapp "github.com/hishumi/backend/internal/commerce/auction/application"
	forsaleapp "github.com/hishumi/backend/internal/commerce/forsale/application"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// IdentityAddressChangedHandler consumes Identity's explicit address-change
// events and projects the seller's primary geography into Commerce listing
// rows. Identity never writes Commerce tables; the projection runs in its own
// Commerce-local transaction and is idempotent (at-least-once outbox).
//
// The event is a trigger: the handler resolves the current primary address
// geography through the Identity owner query contract inside the projection
// transaction. That makes retries and out-of-order delivery converge on the
// current address state instead of regressing to an older event snapshot.
type IdentityAddressChangedHandler struct {
	db       *db.DB
	forSale  *forsaleapp.ForSaleService
	auction  *auctionapp.AuctionService
	identity identityquery.Reader
	log      *zap.Logger
}

func NewIdentityAddressChangedHandler(
	database *db.DB,
	forSale *forsaleapp.ForSaleService,
	auction *auctionapp.AuctionService,
	identity identityquery.Reader,
	log *zap.Logger,
) *IdentityAddressChangedHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &IdentityAddressChangedHandler{
		db:       database,
		forSale:  forSale,
		auction:  auction,
		identity: identity,
		log:      log,
	}
}

type identityAddressChangedPayload struct {
	UserID     string `json:"user_id"`
	HasPrimary bool   `json:"has_primary"`
	ProvinceID string `json:"province_id"`
	CityID     string `json:"city_id"`
}

func (h *IdentityAddressChangedHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	if h == nil || h.db == nil || h.identity == nil {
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
	return h.db.WithTx(ctx, func(tx db.Tx) error {
		current, err := h.identity.GetPrimaryAddressGeography(ctx, tx, sellerID)
		if err != nil {
			return fmt.Errorf("resolve current identity address geography: %w", err)
		}
		var provinceID, cityID string
		if current != nil {
			provinceID, cityID = current.ProvinceID, current.CityID
		}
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
	identity identityquery.Reader,
) *OutboxWorker {
	handler := NewIdentityAddressChangedHandler(database, forSale, auction, identity, w.log)
	w.dispatcher.Register(events.EventIdentityAddressChanged, handler)
	w.log.Info("Identity address-changed Commerce projection handler registered")
	return w
}
