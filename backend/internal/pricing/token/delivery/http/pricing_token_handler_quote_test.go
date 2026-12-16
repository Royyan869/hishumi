package http

import (
	"testing"

	"github.com/gin-gonic/gin"
	pricingtokenapp "github.com/hishumi/backend/internal/pricing/token/application"
	"github.com/stretchr/testify/require"
)

// The token-bound quote projection must be emitted beside the pricing token so
// checkout renders the exact offer the token was built from. Non-quote previews
// omit the key entirely.
func TestWithShippingQuote(t *testing.T) {
	quote := &pricingtokenapp.ShippingQuoteSummary{
		ID:            "quote-1",
		Status:        "ACTIVE",
		TransportType: "train",
		CourierName:   "Bus Kencana",
		Cost:          25000,
	}

	payload := withShippingQuote(gin.H{"token": "token-1"}, quote)
	require.Equal(t, quote, payload["shipping_quote"])
	require.Equal(t, "token-1", payload["token"])

	without := withShippingQuote(gin.H{"token": "token-2"}, nil)
	_, ok := without["shipping_quote"]
	require.False(t, ok, "standard previews must not invent a quote projection")
}
