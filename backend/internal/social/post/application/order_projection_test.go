package application

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
)

// The order context card is assembled from the ORDER ROW verbatim and is
// visible ONLY to the order's buyer and seller. These proofs lock:
//   - the payload fields come from the row (identity/media/total/status),
//   - an unrelated or unauthenticated viewer gets a TOMBSTONE,
//   - a missing row gets a TOMBSTONE,
//   - the wire envelope carries an `order` payload.
func TestBuildOrderProjection_ViewerScoped(t *testing.T) {
	buyerID := uuid.New()
	sellerID := uuid.New()
	orderID := uuid.New()
	row := orderTargetRow{
		found:              true,
		buyerID:            buyerID,
		sellerID:           sellerID,
		orderNumber:        "ORD-20260101-ABCDEF12",
		totalPayableAmount: 1250000,
		mediaSnapshot:      []productentity.ProductMedia{{URL: "images/commerce/order-product.jpg"}},
	}

	for _, viewer := range []uuid.UUID{buyerID, sellerID} {
		proj, err := buildOrderProjection(viewer, orderID, row)
		if err != nil {
			t.Fatalf("buildOrderProjection(%s): %v", viewer, err)
		}
		if proj.State != commerceshared.ProjectionStateLive {
			t.Fatalf("party viewer state = %q, want LIVE", proj.State)
		}
		if proj.ResourceType != commerceshared.ProjectionResourceTypeOrder {
			t.Fatalf("resource type = %q, want order", proj.ResourceType)
		}
		if proj.Order == nil {
			t.Fatal("LIVE order projection has nil payload")
		}
		if proj.Order.OrderNumber != row.orderNumber {
			t.Fatalf("order number = %q, want %q", proj.Order.OrderNumber, row.orderNumber)
		}
		if proj.Order.Total.Amount != 1250000 || proj.Order.Total.Currency != "IDR" {
			t.Fatalf("total = %+v, want 1250000 IDR", proj.Order.Total)
		}
		if proj.Order.ThumbnailURL == nil || !strings.HasSuffix(*proj.Order.ThumbnailURL, "images/commerce/order-product.jpg") {
			t.Fatalf("thumbnail_url = %v, want the original image (no synthesized variant)", proj.Order.ThumbnailURL)
		}

		wire, err := json.Marshal(proj)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if !strings.Contains(string(wire), `"resource_type":"order"`) {
			t.Fatalf("wire missing order resource_type: %s", wire)
		}
		if !strings.Contains(string(wire), `"order":{`) {
			t.Fatalf("wire missing order payload: %s", wire)
		}
	}

	for name, viewer := range map[string]uuid.UUID{
		"unrelated":       uuid.New(),
		"unauthenticated": uuid.Nil,
	} {
		proj, err := buildOrderProjection(viewer, orderID, row)
		if err != nil {
			t.Fatalf("%s: buildOrderProjection: %v", name, err)
		}
		if proj.State != commerceshared.ProjectionStateTombstone {
			t.Fatalf("%s viewer state = %q, want TOMBSTONE", name, proj.State)
		}
	}

	missing, err := buildOrderProjection(buyerID, orderID, orderTargetRow{})
	if err != nil {
		t.Fatalf("missing: buildOrderProjection: %v", err)
	}
	if missing.State != commerceshared.ProjectionStateTombstone {
		t.Fatalf("missing order state = %q, want TOMBSTONE", missing.State)
	}
}
