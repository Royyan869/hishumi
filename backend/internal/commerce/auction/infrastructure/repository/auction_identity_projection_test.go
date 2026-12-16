package repository

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Auction read paths (detail, locked detail, worker scan, discovery list)
// share one Product identity projection: master varieties.display_name first,
// custom text otherwise. No auction response may lose a master variety.
func TestAuctionColumnsProjectCanonicalVarietyIdentity(t *testing.T) {
	const displayExpr = "COALESCE(v.display_name, p.variety_custom, '')"
	const varietyJoin = "LEFT JOIN varieties v ON v.id = p.variety_id"

	require.Contains(t, joinedAuctionColumns, displayExpr)

	source, err := os.ReadFile("auction_repository.go")
	require.NoError(t, err)
	require.GreaterOrEqual(t, strings.Count(string(source), varietyJoin), 4,
		"every joined auction read query must include the master variety source")
}
