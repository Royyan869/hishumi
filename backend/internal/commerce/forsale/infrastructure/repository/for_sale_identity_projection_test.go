package repository

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Every For Sale read path resolves Product variety identity through the same
// canonical expression: master display_name first, custom text otherwise.
// Detail, list, public seller, seller inventory, and product-id lookups all
// carry the projection so no path can silently drop a master variety.
func TestForSaleQueriesProjectCanonicalVarietyIdentity(t *testing.T) {
	const displayExpr = "COALESCE(v.display_name, p.variety_custom, '')"
	const varietyJoin = "LEFT JOIN varieties v ON v.id = p.variety_id"

	require.Contains(t, joinedSaleSelectColumns(), displayExpr)

	source, err := os.ReadFile("for_sale_repository_impl.go")
	require.NoError(t, err)
	require.GreaterOrEqual(t, strings.Count(string(source), varietyJoin), 5,
		"every joined For Sale read query must include the master variety source")
}
