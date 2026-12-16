package http

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The Bid preflight is a read-only GET that must receive the proposed bid
// amount (the candidate purchase) and delegate to the same canonical Buy/Bid
// accumulation authority. It must never create or mutate a bid/auction.
func TestBidPreflight_ReadOnlyAmountContract(t *testing.T) {
	b, err := os.ReadFile("auction_handler.go")
	require.NoError(t, err)
	src := strings.ReplaceAll(string(b), "\r\n", "\n")

	assert.Contains(t, src, `form:"amount" binding:"required,min=1"`,
		"bid preflight must require the proposed bid amount")

	idx := strings.Index(src, "func (h *AuctionHandler) BidPreflight(")
	require.GreaterOrEqual(t, idx, 0)
	rest := src[idx:]
	if next := strings.Index(rest[1:], "\nfunc "); next >= 0 {
		rest = rest[:next+1]
	}
	body := rest

	assert.Contains(t, body, "EvaluateBidderKYC(ctx, tx, bidderID, req.Amount)",
		"the handler must pass the backend-parsed candidate amount to the canonical rule")

	assert.NotContains(t, body, "CreateTx",
		"preflight must not write a bid")
	assert.NotContains(t, body, "UpdateTx",
		"preflight must not mutate the auction")
	assert.NotContains(t, body, "PlaceBid(",
		"preflight must not invoke the mutation boundary")
}
