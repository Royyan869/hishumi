//go:build integration

package http

import (
	"context"
	"github.com/hishumi/backend/internal/audit"

	"github.com/hishumi/backend/pkg/db"
)

// fakeAdminAuditLogger implements AdminAuditLogger (defined in report_handler.go)
// for handler tests that do not exercise audit logging.
type fakeAdminAuditLogger struct{}

func (fakeAdminAuditLogger) Record(ctx context.Context, entry audit.Entry) error { return nil }

func (fakeAdminAuditLogger) RecordTx(ctx context.Context, tx db.Tx, entry audit.Entry) error {
	return nil
}
