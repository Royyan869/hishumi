package application

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// S-1 negative proof (static): every production refund row must flow through
// RefundRepository.Create — the single canonical writer that enforces
// ux_refunds_one_per_order. No alternate INSERT path may exist.
func TestRefundCreatePath_Canonical(t *testing.T) {
	backendRoot := filepath.Join("..", "..", "..", "..")

	t.Run("all four creation paths call repo.Create", func(t *testing.T) {
		callers := map[string]string{
			"buyer intake":      filepath.Join("internal", "finance", "refund", "application", "refund_service.go"),
			"system dispatch":   filepath.Join("internal", "finance", "refund", "application", "refund_gateway.go"),
			"resolution recov.": filepath.Join("internal", "finance", "refund", "application", "resolution_refund_recovery.go"),
		}
		for name, rel := range callers {
			src, err := os.ReadFile(filepath.Join(backendRoot, rel))
			require.NoError(t, err, name)
			assert.Contains(t, string(src), "refundRepo.Create(ctx, tx,", "%s must persist via the canonical repository", name)
		}
		// REC-6 intent lives in refund_gateway.go (covered above); assert the
		// symbol exists exactly once per creation path file is overkill —
		// count total production call sites instead.
		var total int
		for _, rel := range []string{
			filepath.Join("internal", "finance", "refund", "application", "refund_service.go"),
			filepath.Join("internal", "finance", "refund", "application", "refund_gateway.go"),
			filepath.Join("internal", "finance", "refund", "application", "resolution_refund_recovery.go"),
		} {
			src, err := os.ReadFile(filepath.Join(backendRoot, rel))
			require.NoError(t, err)
			total += strings.Count(string(src), "refundRepo.Create(ctx, tx,")
		}
		assert.Equal(t, 4, total, "exactly the 4 canonical creation paths (buyer, system, resolution, REC-6) may call Create")
	})

	t.Run("no raw INSERT INTO refunds outside canonical impl", func(t *testing.T) {
		var offenders []string
		err := filepath.WalkDir(backendRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(src), "INSERT INTO refunds") {
				rel, _ := filepath.Rel(backendRoot, path)
				offenders = append(offenders, filepath.ToSlash(rel))
			}
			return nil
		})
		require.NoError(t, err)
		assert.Equal(t,
			[]string{"internal/finance/refund/infrastructure/repository/refund_repository_impl.go"},
			offenders,
			"only the canonical repository may INSERT INTO refunds in production code",
		)
	})

	// Canonical baseline convergence: migrations 000001-000225 were
	// consolidated into migrations/000001_canonical_schema.up.sql, so the
	// proof targets the single canonical schema. The guard is scoped to the
	// constraint's own statement because the baseline legitimately contains
	// partial indexes elsewhere.
	t.Run("canonical baseline keeps ux_refunds_one_per_order unconditional", func(t *testing.T) {
		up, err := os.ReadFile(filepath.Join(backendRoot, "migrations", "000001_canonical_schema.up.sql"))
		require.NoError(t, err)
		body := string(up)
		assert.Contains(t, body, "ux_refunds_one_per_order")
		assert.Contains(t, body, "UNIQUE (order_id)")
		var stmts []string
		for _, stmt := range strings.Split(body, ";") {
			if strings.Contains(stmt, "ux_refunds_one_per_order") {
				stmts = append(stmts, stmt)
			}
		}
		require.NotEmpty(t, stmts, "canonical baseline must define ux_refunds_one_per_order")
		for _, stmt := range stmts {
			var ddl strings.Builder
			for _, line := range strings.Split(stmt, "\n") {
				if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "--") || trimmed == "" {
					continue
				}
				ddl.WriteString(line + "\n")
			}
			ddlBody := strings.ToUpper(ddl.String())
			assert.NotContains(t, ddlBody, "WHERE", "must not be a partial unique")
			assert.NotContains(t, ddlBody, "PARTIAL", "must not be a partial unique")
		}
	})
}
