package worker

import (
	"context"
	"os"
	"strings"
	"testing"

	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Negative contract: the seller.subscription.expired worker must NOT mutate
// the auctions aggregate directly. It must delegate to the Commerce/Auction
// application service which owns the scheduled→lapsed entity transition.
func TestSellerSubscriptionExpiredHandler_NoDirectAuctionMutation(t *testing.T) {
	b, err := os.ReadFile("seller_subscription_expired_handler.go")
	require.NoError(t, err)
	src := strings.ReplaceAll(string(b), "\r\n", "\n")

	assert.NotContains(t, src, "UPDATE auctions", "worker must not execute direct Auction SQL")
	assert.NotContains(t, src, "FROM auctions", "worker must not read Auction rows directly")
	assert.Contains(t, src, "LapseScheduledAuctionsForSellerTx", "worker must delegate to the Auction application authority")
}

func TestSellerSubscriptionExpiredHandler_MissingAuthorityFailsClosed(t *testing.T) {
	h := NewSellerSubscriptionExpiredHandler(nil, nil, nil)
	err := h.Handle(context.Background(), platformevent.OutboxEvent{
		Payload: []byte(`{"subscription_id":"11111111-1111-1111-1111-111111111111","user_id":"22222222-2222-2222-2222-222222222222"}`),
	})
	require.Error(t, err, "missing Commerce/Auction authority must fail closed, not silently succeed")
}
