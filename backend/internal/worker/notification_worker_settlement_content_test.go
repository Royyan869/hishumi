package worker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	dbpkg "github.com/hishumi/backend/pkg/db"
)

type settlementNotificationCapture struct {
	recipient uuid.UUID
	nType     string
	data      map[string]interface{}
}

func captureSettlementNotifications(t *testing.T, payload map[string]any) (notificationInfo, []settlementNotificationCapture) {
	t.Helper()

	var inserts []settlementNotificationCapture
	mockDB := &mockDBForNotification{
		WithTxFunc: func(ctx context.Context, fn func(dbpkg.Tx) error) error {
			return fn(&mockTxForNotification{
				QueryRowFunc: func(_ context.Context, _ string, args ...any) pgx.Row {
					if len(args) >= 4 {
						decoded := insertArg(args)
						inserts = append(inserts, settlementNotificationCapture{
							recipient: decoded.Recipient,
							nType:     decoded.TypeString(),
							data:      decoded.Data,
						})
					}
					return &mockRowForNotification{scanValue: uuid.New()}
				},
			})
		},
	}

	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	info, err := h.handleAuctionSettlementFailed(context.Background(), body)
	if err != nil {
		t.Fatalf("handleAuctionSettlementFailed() error = %v", err)
	}
	return info, inserts
}

func TestAuctionSettlementFailed_BuyerContentIsInformativeAndSellerDataIsScoped(t *testing.T) {
	auctionID := uuid.New()
	winnerID := uuid.New()
	sellerID := uuid.New()
	restrictedUntil := time.Now().Add(7 * 24 * time.Hour).UTC().Format(time.RFC3339)

	info, inserts := captureSettlementNotifications(t, map[string]any{
		"auction_id":       auctionID.String(),
		"violated_user_id": winnerID.String(),
		"violation_type":   "buyer_shipping_timeout",
		"seller_id":        sellerID.String(),
		"winner_id":        winnerID.String(),
		"violation_id":     uuid.New().String(),
		"restricted_until": restrictedUntil,
	})

	if info.title != "Aktivitas Commerce Dibatasi" {
		t.Errorf("buyer title = %q", info.title)
	}
	if !strings.Contains(info.body, "checkout dalam batas waktu") || !strings.Contains(info.body, "WIB") {
		t.Errorf("buyer body must be informative and include the deadline: %q", info.body)
	}

	if len(inserts) != 2 {
		t.Fatalf("expected buyer + seller notifications, got %d", len(inserts))
	}

	buyer := inserts[0]
	if buyer.recipient != winnerID || buyer.nType != string(notificationentity.TypeAuctionSettlementFailedBuyer) {
		t.Errorf("buyer insert = %+v", buyer)
	}
	if buyer.data["violationType"] != "buyer_shipping_timeout" || buyer.data["restrictedUntil"] != restrictedUntil {
		t.Errorf("buyer data must carry its own restriction facts: %+v", buyer.data)
	}

	seller := inserts[1]
	if seller.recipient != sellerID || seller.nType != string(notificationentity.TypeAuctionSettlementFailedRelistable) {
		t.Errorf("seller insert = %+v", seller)
	}
	if _, ok := seller.data["violationType"]; ok {
		t.Errorf("seller relist data must not expose the buyer's violation type: %+v", seller.data)
	}
	if _, ok := seller.data["restrictedUntil"]; ok {
		t.Errorf("seller relist data must not expose the buyer's restriction deadline: %+v", seller.data)
	}
}

func TestAuctionSettlementFailed_SellerDefaultContentIsInformative(t *testing.T) {
	auctionID := uuid.New()
	sellerID := uuid.New()
	restrictedUntil := time.Now().Add(7 * 24 * time.Hour).UTC().Format(time.RFC3339)

	info, inserts := captureSettlementNotifications(t, map[string]any{
		"auction_id":       auctionID.String(),
		"violated_user_id": sellerID.String(),
		"violation_type":   "seller_shipping_default",
		"seller_id":        sellerID.String(),
		"winner_id":        uuid.New().String(),
		"violation_id":     uuid.New().String(),
		"restricted_until": restrictedUntil,
	})

	if info.title != "Aktivitas Commerce Dibatasi" {
		t.Errorf("seller title = %q", info.title)
	}
	if !strings.Contains(info.body, "estimasi biaya pengiriman") || !strings.Contains(info.body, "WIB") {
		t.Errorf("seller body must be informative and include the deadline: %q", info.body)
	}

	if len(inserts) != 1 {
		t.Fatalf("seller default must produce exactly one notification, got %d", len(inserts))
	}
	if inserts[0].recipient != sellerID || inserts[0].nType != string(notificationentity.TypeAuctionSettlementFailedSellerDefault) {
		t.Errorf("seller insert = %+v", inserts[0])
	}
	if inserts[0].data["violationType"] != "seller_shipping_default" || inserts[0].data["restrictedUntil"] != restrictedUntil {
		t.Errorf("seller data must carry its own restriction facts: %+v", inserts[0].data)
	}
}
