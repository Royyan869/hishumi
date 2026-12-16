package application

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hishumi/backend/pkg/migration"
	"github.com/stretchr/testify/require"
)

const baselineShapeFile = "000001_canonical_schema.up.sql"

// TestBaselineDiscountShapeRunnerSafe pins the canonical baseline's runner
// safety and final discount-code authorities. This test needs no database: it
// pins the file shape that makes atomicity guaranteeable.
func TestBaselineDiscountShapeRunnerSafe(t *testing.T) {
	dir, err := migration.ResolveDir(".")
	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(dir, baselineShapeFile))
	require.NoError(t, err)
	sql := string(data)
	upper := strings.ToUpper(sql)

	// The runner's non-transactional path triggers on this token.
	require.NotContains(t, upper, "ADD VALUE")
	// CREATE INDEX CONCURRENTLY would break per-file atomicity.
	require.NotContains(t, upper, "CONCURRENTLY")

	// Canonical expression and final authorities are present.
	require.Contains(t, sql, "translate(code, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789'")
	require.Contains(t, sql, "CREATE UNIQUE INDEX discounts_code_canonical_key")
	require.Contains(t, sql, "discounts_code_canonical_check")
	require.Contains(t, sql, "char_length(code) >= 3")
}
