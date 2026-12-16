package dto

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/stretchr/testify/require"
)

// TestOrderDetailResponse_ExposesCancelReason proves the buyer's stored
// cancellation reason (orders.cancel_reason, owner canonical 3C-2) reaches
// the wire on GET /orders/:id so buyer/seller detail screens can render it.
func TestOrderDetailResponse_ExposesCancelReason(t *testing.T) {
	reason := "found a cheaper fish"
	order := &entity.Order{
		ID:           uuid.New(),
		BuyerID:      uuid.New(),
		SellerID:     uuid.New(),
		Status:       entity.StatusCancelled,
		CancelReason: &reason,
		CreatedAt:    time.Now().Add(-time.Hour),
		UpdatedAt:    time.Now(),
	}

	resp := OrderToDetailResponseWithIdentity(
		order,
		order.BuyerID,
		"", "", "",
		"", "", "",
		nil, nil, false, nil, nil, nil, nil, nil,
	)

	require.NotNil(t, resp.CancelReason)
	require.Equal(t, "found a cheaper fish", *resp.CancelReason)

	raw, err := json.Marshal(resp)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"cancel_reason":"found a cheaper fish"`)
}

// TestOrderDetailResponse_OmitsNullCancelReason proves automatic/system
// cancellations (no user reason) omit the field instead of emitting an
// empty-string lie.
func TestOrderDetailResponse_OmitsNullCancelReason(t *testing.T) {
	order := &entity.Order{
		ID:        uuid.New(),
		BuyerID:   uuid.New(),
		SellerID:  uuid.New(),
		Status:    entity.StatusCancelledTimeout,
		CreatedAt: time.Now().Add(-time.Hour),
		UpdatedAt: time.Now(),
	}

	resp := OrderToDetailResponseWithIdentity(
		order,
		order.BuyerID,
		"", "", "",
		"", "", "",
		nil, nil, false, nil, nil, nil, nil, nil,
	)

	require.Nil(t, resp.CancelReason)

	raw, err := json.Marshal(resp)
	require.NoError(t, err)
	require.NotContains(t, string(raw), `"cancel_reason"`,
		"NULL reason must be omitted from the wire, never rendered as empty text")
}
