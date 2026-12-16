package application

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/projection"
	"github.com/stretchr/testify/require"
)

// TestConvertToListItem_CarriesSourceIdentity proves the GET /orders list item
// carries the order's source identity on the wire.
//
// ROOT CAUSE GUARD: the mobile order mapper parses source_type STRICTLY — a
// missing/null value is a contract violation (FormatException), never defaulted
// to for_sale. Omitting source_type from OrderListItem made both My Orders and
// Incoming Orders fail to parse as soon as any order existed.
func TestConvertToListItem_CarriesSourceIdentity(t *testing.T) {
	svc := NewOrderQueryService(&stubProjectionLister{}, false)
	sourceID := uuid.New()
	summary := &projection.OrderSummary{
		ID:         uuid.New(),
		BuyerID:    uuid.New(),
		SellerID:   uuid.New(),
		SourceType: "auction",
		SourceID:   &sourceID,
		Status:     "paid",
		UpdatedAt:  time.Now(),
	}

	item := svc.convertToListItem(summary, summary.BuyerID, "buyer", nil, orderDecisionFacts{})

	require.Equal(t, "auction", item.SourceType)
	require.NotNil(t, item.SourceID)
	require.Equal(t, sourceID, *item.SourceID)

	raw, err := json.Marshal(item)
	require.NoError(t, err)

	var wire map[string]any
	require.NoError(t, json.Unmarshal(raw, &wire))
	require.Equal(t, "auction", wire["source_type"])
	require.Equal(t, sourceID.String(), wire["source_id"])
}
