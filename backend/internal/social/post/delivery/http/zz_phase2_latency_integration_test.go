//go:build integration

package http

// PHASE 2 — REQUEST LATENCY ATTRIBUTION (measurement only; no production code
// changed). This file is a throwaway measurement harness and may be deleted.
//
// It drives the REAL handlers for GET /api/v1/feed and GET /api/v1/posts/:id
// against the isolated test database (pkg/testdb → hishumi_test), and uses a
// pgx QueryTracer on a locally-created pool to attribute:
//   - wall time of the handler call,
//   - number of DB queries per request,
//   - total time spent inside DB queries.
//
// Network time and middleware time are NOT measured (in-process handler call).
// Anonymous flows only (no auth middleware work; neither client sends a viewer
// token for the majority of public browsing).

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/config"
	feedapp "github.com/hishumi/backend/internal/social/feed/application"
	feedhttp "github.com/hishumi/backend/internal/social/feed/delivery/http"
	feedrepo "github.com/hishumi/backend/internal/social/feed/infrastructure/repository"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// ---- pgx query tracer (test-only) ------------------------------------------

type phase2TraceStartKey struct{}

type phase2Tracer struct {
	mu    sync.Mutex
	count int
	total time.Duration
	bySQL map[string]int
}

func (q *phase2Tracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	q.mu.Lock()
	q.bySQL[phase2NormSQL(data.SQL)]++
	q.mu.Unlock()
	return context.WithValue(ctx, phase2TraceStartKey{}, time.Now())
}

func (q *phase2Tracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	if s, ok := ctx.Value(phase2TraceStartKey{}).(time.Time); ok {
		q.mu.Lock()
		q.count++
		q.total += time.Since(s)
		q.mu.Unlock()
	}
}

func (q *phase2Tracer) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.count = 0
	q.total = 0
	q.bySQL = map[string]int{}
}

func (q *phase2Tracer) snapshot() (int, time.Duration, map[string]int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	cp := make(map[string]int, len(q.bySQL))
	for k, v := range q.bySQL {
		cp[k] = v
	}
	return q.count, q.total, cp
}

func phase2NormSQL(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

// ---- harness ---------------------------------------------------------------

func phase2TracedDB(t *testing.T, ctx context.Context) (*db.DB, *phase2Tracer) {
	t.Helper()
	cfg, err := config.Load()
	require.NoError(t, err)
	dsn := cfg.Database.GetTestDSN()

	pc, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	tr := &phase2Tracer{bySQL: map[string]int{}}
	pc.ConnConfig.Tracer = tr
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	return db.NewFromPool(pool), tr
}

type phase2Sample struct {
	wall    time.Duration
	queries int
	dbTime  time.Duration
	status  int
}

func phase2Report(t *testing.T, name string, samples []phase2Sample) {
	t.Helper()
	walls := make([]time.Duration, len(samples))
	var qSum, dbSum time.Duration
	for i, s := range samples {
		walls[i] = s.wall
		qSum += time.Duration(s.queries)
		dbSum += s.dbTime
	}
	sort.Slice(walls, func(i, j int) bool { return walls[i] < walls[j] })
	avg := func(d time.Duration) time.Duration { return d / time.Duration(len(samples)) }
	t.Logf("PHASE2 %s: n=%d status=%d", name, len(samples), samples[0].status)
	t.Logf("PHASE2 %s: wall avg=%s p50=%s min=%s max=%s",
		name, avg(sumDur(walls)), walls[len(walls)/2], walls[0], walls[len(walls)-1])
	t.Logf("PHASE2 %s: queries avg=%.1f total_db avg=%s",
		name, float64(qSum)/float64(len(samples)), avg(dbSum))
}

func sumDur(d []time.Duration) time.Duration {
	var t time.Duration
	for _, x := range d {
		t += x
	}
	return t
}

func phase2Run(t *testing.T, name string, invoke func() (int, *phase2Tracer), iters int) {
	t.Helper()
	// Warm-up
	for i := 0; i < 3; i++ {
		invoke()
	}
	samples := make([]phase2Sample, 0, iters)
	var lastSQL map[string]int
	var lastCount int
	for i := 0; i < iters; i++ {
		start := time.Now()
		status, tr := invoke()
		wall := time.Since(start)
		n, dt, sqls := tr.snapshot()
		samples = append(samples, phase2Sample{wall: wall, queries: n, dbTime: dt, status: status})
		lastSQL, lastCount = sqls, n
	}
	phase2Report(t, name, samples)
	t.Logf("PHASE2 %s: last-request query count=%d; by-SQL:", name, lastCount)
	for sql, c := range lastSQL {
		t.Logf("PHASE2 %s:   x%d  %s", name, c, sql)
	}
}

func TestPhase2LatencyAttribution(t *testing.T) {
	ctx := context.Background()

	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	_ = tdb

	appDB, tracer := phase2TracedDB(t, ctx)

	// Seed an active author (+ profile) and a public, visible content.
	author := seedCommentListHTTPUser(t, ctx, appDB, "phase2-author")
	postID := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)

	// ---- /api/v1/posts/:id (anonymous) ----
	postHandler := newVisibilityHTTPHandlerFromPool(appDB)
	phase2Run(t, "GET /posts/:id anon", func() (int, *phase2Tracer) {
		tracer.reset()
		w := getPostAsViewer(t, postHandler, postID, uuid.Nil)
		return w.Code, tracer
	}, 10)

	// ---- /api/v1/feed (anonymous) ----
	feedHandler := feedhttp.NewFeedHandler(
		feedapp.NewFeedService(feedrepo.NewFeedRepository()),
		appDB,
		zap.NewNop(),
		nil,
		nil,
	)
	phase2Run(t, "GET /feed anon (1 item)", func() (int, *phase2Tracer) {
		tracer.reset()
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/feed?limit=6", nil)
		feedHandler.GetFeed(c)
		return w.Code, tracer
	}, 10)

	// Seed more public posts to test whether the per-item COUNT queries in
	// feed_handler.go (comment/like counts) scale with page size (N+1).
	for i := 0; i < 11; i++ {
		seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)
	}
	phase2Run(t, "GET /feed anon (12 items, limit=6)", func() (int, *phase2Tracer) {
		tracer.reset()
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/feed?limit=6", nil)
		feedHandler.GetFeed(c)
		return w.Code, tracer
	}, 10)
}
