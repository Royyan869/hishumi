package serverboot

import (
	"context"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
)

// queryCountingTracer counts queries executed through a pgxpool. Shared test
// infrastructure for the projection query-count / query-budget proofs.
//
// It lives here (untagged) because BOTH the tagged integration proofs and any
// future untagged proof install it on a traced pool; it was previously owned by
// a per-resolver integration file, which made the shared helper disappear with
// that file. A tracer is not an authority — it observes queries.
type queryCountingTracer struct {
	count atomic.Int64
}

func (t *queryCountingTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	t.count.Add(1)
	return ctx
}

func (t *queryCountingTracer) TraceQueryEnd(_ context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
}

func (t *queryCountingTracer) reset()       { t.count.Store(0) }
func (t *queryCountingTracer) value() int64 { return t.count.Load() }
