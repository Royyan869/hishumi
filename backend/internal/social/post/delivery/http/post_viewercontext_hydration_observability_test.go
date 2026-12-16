package http

// Observability + fail-closed proof for the /posts/:id supplemental overlay
// hydration path (content_viewercontext.go).
//
// Invariants pinned here:
//
//  1. A failed or PARTIAL relationship hydration leaves the overlay UNHYDRATED
//     so the evaluator emits UNKNOWN and the detail adapter 404s — a partial
//     read is NEVER attached as a hydrated "no blocks" answer (fail-OPEN).
//  2. A supplemental-hydration failure is logged at the failure point with a
//     stage label + the internal error, so ops can distinguish an
//     infrastructure failure from a valid access denial.
//  3. The log carries NO content payload / token / PII — only the stage, the
//     viewer/author/content IDs, and the error.
//
// The public 404 body being generic (unchanged) is proven end-to-end by
// post_detail_error_contract_integration_test.go against a real database;
// these unit tests prove the decision the handler maps to that 404.

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/hishumi/backend/internal/governance/evaluator"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ---- fakes -----------------------------------------------------------------

type fakeRows struct {
	ids     []uuid.UUID
	idx     int
	current uuid.UUID
	scanErr error
	rowsErr error
}

var _ pgx.Rows = (*fakeRows)(nil)

func (r *fakeRows) Close()                                       {}
func (r *fakeRows) Err() error                                   { return r.rowsErr }
func (r *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) Values() ([]any, error)                       { return nil, nil }
func (r *fakeRows) RawValues() [][]byte                          { return nil }
func (r *fakeRows) Conn() *pgx.Conn                              { return nil }

func (r *fakeRows) Next() bool {
	if r.idx >= len(r.ids) {
		return false
	}
	r.current = r.ids[r.idx]
	r.idx++
	return true
}

func (r *fakeRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	if len(dest) == 1 {
		if p, ok := dest[0].(*uuid.UUID); ok {
			*p = r.current
			return nil
		}
	}
	return errors.New("fakeRows: unexpected scan destination")
}

type errRow struct{ err error }

func (r *errRow) Scan(...any) error { return r.err }

// fakeDetailTx is a db.Tx whose Query/QueryRow behaviour is scripted so the
// hydration helpers can be driven into each failure mode without a database.
type fakeDetailTx struct {
	queryErr error
	rows     pgx.Rows
	rowErr   error
}

var _ db.Tx = (*fakeDetailTx)(nil)

func (t *fakeDetailTx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	if t.queryErr != nil {
		return nil, t.queryErr
	}
	if t.rows == nil {
		return &fakeRows{}, nil
	}
	return t.rows, nil
}

func (t *fakeDetailTx) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	if t.rowErr != nil {
		return &errRow{t.rowErr}
	}
	return &fakeRows{}
}

func (t *fakeDetailTx) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (t *fakeDetailTx) Commit(_ context.Context) error   { return nil }
func (t *fakeDetailTx) Rollback(_ context.Context) error { return nil }

// ---- builders --------------------------------------------------------------

func authedPostVC(viewerID uuid.UUID) *viewercontext.ViewerContext {
	return viewercontext.NewAuthenticated(
		viewercontext.SurfacePublicDiscovery,
		viewercontext.RequestOriginREST,
		viewercontext.IdentityOverlay{CanonicalUserID: viewerID},
		viewercontext.NewLifecycleOverlay(viewercontext.PublicLifecycleStateActive, true),
		viewercontext.CapabilityOverlay{},
		viewercontext.ModerationOverlay{},
	)
}

func hydratedTargetContext(authorID, postID uuid.UUID) *viewercontext.TargetContext {
	tc := viewercontext.NewTargetContext()
	tc.WithAuthorLifecycle(map[uuid.UUID]viewercontext.PublicLifecycleState{
		authorID: viewercontext.PublicLifecycleStateActive,
	})
	tc.WithPostModeration(map[uuid.UUID]viewercontext.PostModerationState{
		postID: viewercontext.PostModerationStateVisible,
	})
	return tc
}

func activePost(authorID, postID uuid.UUID) *postentity.Post {
	return &postentity.Post{
		ID:         postID,
		AuthorID:   authorID,
		Status:     postentity.StatusActive,
		Visibility: postentity.VisibilityPublic,
	}
}

// ---- fail-closed on failed / partial relationship hydration ----------------

func TestHydrateRelationship_QueryError_FailsClosed(t *testing.T) {
	author, viewer := uuid.New(), uuid.New()
	post := activePost(author, uuid.New())
	vc := authedPostVC(viewer)
	tx := &fakeDetailTx{queryErr: errors.New("connection reset by peer")}

	got := hydratePostDetailRelationship(context.Background(), tx, vc, post, zap.NewNop())

	require.False(t, got.Relationship().IsHydrated(),
		"a query failure must leave the relationship overlay unhydrated")
	res := evaluator.EnforcePostDetail(got, hydratedTargetContext(author, post.ID), post)
	require.False(t, res.Allow, "unhydrated relationship must not allow")
	require.Equal(t, evaluator.PostDetailDecisionReasonUnknownFailClosed, res.Reason)
}

func TestHydrateRelationship_PartialReadRowsErr_FailsClosed(t *testing.T) {
	author, viewer := uuid.New(), uuid.New()
	post := activePost(author, uuid.New())
	vc := authedPostVC(viewer)
	// Zero rows read, but the stream aborted: the resolver must NOT conclude
	// "no blocks". Attaching a hydrated empty set here is the fail-OPEN bug.
	tx := &fakeDetailTx{rows: &fakeRows{ids: nil, rowsErr: errors.New("stream aborted mid-read")}}

	got := hydratePostDetailRelationship(context.Background(), tx, vc, post, zap.NewNop())

	require.False(t, got.Relationship().IsHydrated(),
		"rows.Err() must leave the relationship overlay unhydrated (fail-closed)")
	res := evaluator.EnforcePostDetail(got, hydratedTargetContext(author, post.ID), post)
	require.False(t, res.Allow)
	require.Equal(t, evaluator.PostDetailDecisionReasonUnknownFailClosed, res.Reason)
}

func TestHydrateRelationship_ScanError_FailsClosed(t *testing.T) {
	author, viewer := uuid.New(), uuid.New()
	post := activePost(author, uuid.New())
	vc := authedPostVC(viewer)
	tx := &fakeDetailTx{rows: &fakeRows{ids: []uuid.UUID{author}, scanErr: errors.New("scan failed")}}

	got := hydratePostDetailRelationship(context.Background(), tx, vc, post, zap.NewNop())

	require.False(t, got.Relationship().IsHydrated(),
		"a scan failure must leave the relationship overlay unhydrated (fail-closed)")
	res := evaluator.EnforcePostDetail(got, hydratedTargetContext(author, post.ID), post)
	require.False(t, res.Allow)
	require.Equal(t, evaluator.PostDetailDecisionReasonUnknownFailClosed, res.Reason)
}

// ---- normal / block-relationship outcomes unaffected -----------------------

func TestHydrateRelationship_BlockedAuthor_Denies(t *testing.T) {
	author, viewer := uuid.New(), uuid.New()
	post := activePost(author, uuid.New())
	tx := &fakeDetailTx{rows: &fakeRows{ids: []uuid.UUID{author}}}

	got := hydratePostDetailRelationship(context.Background(), tx, authedPostVC(viewer), post, zap.NewNop())

	require.True(t, got.Relationship().IsHydrated())
	require.True(t, got.Relationship().IsBlocked(author))
	res := evaluator.EnforcePostDetail(got, hydratedTargetContext(author, post.ID), post)
	require.False(t, res.Allow)
	require.Equal(t, evaluator.PostDetailDecisionReasonDeny, res.Reason,
		"a resolved block is a valid deny, NOT a fail-closed unknown")
}

func TestHydrateRelationship_CleanRead_Allows(t *testing.T) {
	author, viewer := uuid.New(), uuid.New()
	post := activePost(author, uuid.New())
	tx := &fakeDetailTx{rows: &fakeRows{ids: []uuid.UUID{uuid.New()}}} // unrelated author

	got := hydratePostDetailRelationship(context.Background(), tx, authedPostVC(viewer), post, zap.NewNop())

	require.True(t, got.Relationship().IsHydrated())
	res := evaluator.EnforcePostDetail(got, hydratedTargetContext(author, post.ID), post)
	require.True(t, res.Allow, "normal access must still pass")
}

// ---- observability: stage + error logged, no PII ---------------------------

func TestHydrateRelationship_Failure_LogsStageAndError_NoPII(t *testing.T) {
	author, viewer := uuid.New(), uuid.New()
	post := activePost(author, uuid.New())
	core, logs := observer.New(zap.WarnLevel)
	log := zap.New(core)
	tx := &fakeDetailTx{queryErr: errors.New("connection reset by peer")}

	_ = hydratePostDetailRelationship(context.Background(), tx, authedPostVC(viewer), post, log)

	entries := logs.FilterMessage("post_detail relationship hydration failed").All()
	require.Len(t, entries, 1, "the relationship hydration failure must be logged")

	fields := entries[0].ContextMap()
	require.Equal(t, "relationship_query", fields["stage"])
	require.Equal(t, viewer.String(), fields["viewer_id"])
	require.Equal(t, post.ID.String(), fields["post_id"])
	errField, ok := fields["error"].(string)
	require.True(t, ok, "the internal error must be recorded in the structured error field")
	require.Contains(t, errField, "connection reset by peer")

	// Privacy: only the stage/IDs/error are logged — no content payload,
	// token, caption, media, or other PII field can appear.
	for k := range fields {
		require.Contains(t, []string{"stage", "viewer_id", "post_id", "error"}, k,
			"unexpected log field %q — must not leak extra data", k)
	}
	require.NotContains(t, entries[0].Message, "connection reset by peer",
		"the raw error belongs in the structured field only, not the message")
}

func TestHydrateViewerLifecycle_Failure_LogsStageAndError(t *testing.T) {
	viewer := uuid.New()
	core, logs := observer.New(zap.WarnLevel)
	tx := &fakeDetailTx{rowErr: errors.New("viewer lifecycle query failed")}

	lc := hydratePostDetailViewerLifecycle(context.Background(), tx, viewer, zap.New(core))

	require.False(t, lc.IsHydrated(), "failed viewer lifecycle must be UNKNOWN → fail-closed")
	entries := logs.FilterMessage("post_detail viewer lifecycle hydration failed").All()
	require.Len(t, entries, 1)
	require.Equal(t, "viewer_lifecycle", entries[0].ContextMap()["stage"])
}

func TestHydrateAuthorLifecycle_Failure_LogsStageAndError_FailsClosed(t *testing.T) {
	author, viewer := uuid.New(), uuid.New()
	post := activePost(author, uuid.New())
	core, logs := observer.New(zap.WarnLevel)

	tc := hydratePostDetailTargetContext(context.Background(), &fakeDetailTx{rowErr: errors.New("author lifecycle query failed")}, post, zap.New(core))

	require.True(t, tc.AuthorLifecycleHydrated())
	_, ok := tc.AuthorLifecycle(post.AuthorID)
	require.False(t, ok, "failed author lookup must leave the per-row key absent → UNKNOWN")

	entries := logs.FilterMessage("post_detail author lifecycle hydration failed").All()
	require.Len(t, entries, 1)
	require.Equal(t, "author_lifecycle", entries[0].ContextMap()["stage"])

	// End-to-end: absent author overlay → evaluator UNKNOWN → fail-closed.
	res := evaluator.EnforcePostDetail(authedPostVC(viewer), tc, post)
	require.False(t, res.Allow)
	require.Equal(t, evaluator.PostDetailDecisionReasonUnknownFailClosed, res.Reason)
}

// ---- moderation fallback preserves the authorization decision ---------------

// When the canonical moderation query fails, the helper falls back to the
// already-loaded entity flag (`content.IsHidden`). Both the query and the
// fallback read the SAME persisted column of the SAME row, so the evaluator
// decision is unchanged. This proves the fallback is not a silent policy
// change (hidden → deny, visible → allow) and the per-row key is still
// hydrated (the evaluator never falls through to UNKNOWN for moderation).
func TestHydratePostModeration_QueryError_FallsBackPreservingAuthz(t *testing.T) {
	author, viewer := uuid.New(), uuid.New()

	tcWithModeration := func(authorID uuid.UUID, out map[uuid.UUID]viewercontext.PostModerationState) *viewercontext.TargetContext {
		tc := viewercontext.NewTargetContext()
		tc.WithAuthorLifecycle(map[uuid.UUID]viewercontext.PublicLifecycleState{authorID: viewercontext.PublicLifecycleStateActive})
		tc.WithPostModeration(out)
		return tc
	}
	hydrated := func(viewerID uuid.UUID) *viewercontext.ViewerContext {
		return authedPostVC(viewerID).WithRelationship(viewercontext.NewHydratedRelationshipOverlay(nil))
	}

	t.Run("hidden row -> fallback keeps the DENY", func(t *testing.T) {
		post := activePost(author, uuid.New())
		post.IsHidden = true
		core, _ := observer.New(zap.WarnLevel)

		out := hydratePostDetailPostModeration(context.Background(), &fakeDetailTx{rowErr: errors.New("moderation query failed")}, post, zap.New(core))

		require.Equal(t, viewercontext.PostModerationStateHidden, out[post.ID],
			"fallback must mirror the loaded row's is_hidden flag")
		res := evaluator.EnforcePostDetail(hydrated(viewer), tcWithModeration(author, out), post)
		require.False(t, res.Allow)
		require.Equal(t, evaluator.PostDetailDecisionReasonDeny, res.Reason)
	})

	t.Run("visible row -> fallback keeps the ALLOW", func(t *testing.T) {
		post := activePost(author, uuid.New())
		post.IsHidden = false
		core, _ := observer.New(zap.WarnLevel)

		out := hydratePostDetailPostModeration(context.Background(), &fakeDetailTx{rowErr: errors.New("moderation query failed")}, post, zap.New(core))

		require.Equal(t, viewercontext.PostModerationStateVisible, out[post.ID])
		res := evaluator.EnforcePostDetail(hydrated(viewer), tcWithModeration(author, out), post)
		require.True(t, res.Allow, "a visible row must still be allowed when the supplemental moderation query fails")
	})
}
