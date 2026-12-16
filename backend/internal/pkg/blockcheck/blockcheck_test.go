package blockcheck

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

// fakeQuerier records the SQL and serves a single-column uuid result set.
type fakeQuerier struct {
	rows [][]any
	sql  string
	args []any
	err  error
}

func (q *fakeQuerier) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	q.sql = sql
	q.args = args
	if q.err != nil {
		return nil, q.err
	}
	return &fakeUUIDRows{rows: q.rows, idx: -1}, nil
}

type fakeUUIDRows struct {
	rows [][]any
	idx  int
}

func (r *fakeUUIDRows) Next() bool {
	r.idx++
	return r.idx < len(r.rows)
}

func (r *fakeUUIDRows) Scan(dest ...any) error {
	row := r.rows[r.idx]
	if len(dest) != len(row) {
		return pgx.ErrNoRows
	}
	for i, d := range dest {
		switch target := d.(type) {
		case *uuid.UUID:
			*target = row[i].(uuid.UUID)
		case *bool:
			*target = row[i].(bool)
		default:
			return pgx.ErrNoRows
		}
	}
	return nil
}

func (r *fakeUUIDRows) Close()                                       {}
func (r *fakeUUIDRows) Err() error                                   { return nil }
func (r *fakeUUIDRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("SELECT 0") }
func (r *fakeUUIDRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeUUIDRows) Values() ([]any, error)                       { return nil, nil }
func (r *fakeUUIDRows) RawValues() [][]byte                          { return nil }
func (r *fakeUUIDRows) Conn() *pgx.Conn                              { return nil }

// TestIneligibleSet_UsesCanonicalBlockAndMuteRules proves the single
// relationship authority encodes BOTH canonical semantics in one query:
//   - block is bidirectional (user_blocks, both directions);
//   - mute is directional (user_mutes, viewer -> candidate only).
func TestIneligibleSet_UsesCanonicalBlockAndMuteRules(t *testing.T) {
	viewer := uuid.New()
	blocked := uuid.New()
	muted := uuid.New()
	clean := uuid.New()

	q := &fakeQuerier{rows: [][]any{{blocked}, {muted}}}
	got, err := IneligibleSet(context.Background(), q, viewer, []uuid.UUID{blocked, muted, clean})
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]bool{blocked: true, muted: true}, got)
	require.NotContains(t, got, clean)

	for _, token := range []string{
		"user_blocks",
		"blocker_id = $1 AND blocked_id = ANY($2)",
		"blocked_id = $1 AND blocker_id = ANY($2)",
		"user_mutes",
		"muter_id = $1 AND muted_id = ANY($2)",
	} {
		require.Contains(t, q.sql, token, "canonical relationship query must encode %q", token)
	}
}

// TestIneligibleSet_AnonymousNeverExcluded proves anonymous viewers have no
// relationship state and never trigger a query.
func TestIneligibleSet_AnonymousNeverExcluded(t *testing.T) {
	q := &fakeQuerier{}
	got, err := IneligibleSet(context.Background(), q, uuid.Nil, []uuid.UUID{uuid.New()})
	require.NoError(t, err)
	require.Empty(t, got)
	require.Empty(t, q.sql, "anonymous viewer must not query relationship tables")
}

// TestIneligibleSet_FailsClosedOnQueryError proves the authority reports the
// infrastructure error instead of fabricating an empty (eligible) answer.
func TestIneligibleSet_FailsClosedOnQueryError(t *testing.T) {
	q := &fakeQuerier{err: pgx.ErrTxClosed}
	_, err := IneligibleSet(context.Background(), q, uuid.New(), []uuid.UUID{uuid.New()})
	require.Error(t, err)
}
