package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type fakeStore struct {
	m   map[string]*metadata
	err error
}

func (f *fakeStore) getForSale(_ context.Context, _ string) (*metadata, error) {
	return f.m["for_sale"], f.err
}
func (f *fakeStore) getAuction(_ context.Context, _ string) (*metadata, error) {
	return f.m["auction"], f.err
}
func (f *fakeStore) getProfile(_ context.Context, _ string) (*metadata, error) {
	return f.m["profile"], f.err
}
func (f *fakeStore) getPost(_ context.Context, _ string) (*metadata, error) {
	return f.m["post"], f.err
}

func TestForSaleOGSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &Handler{store: &fakeStore{m: map[string]*metadata{
		"for_sale": {Title: "Kohaku <A>", Description: "Nice fish", ImageURL: "https://img.example/x.jpg"},
	}}}
	r.GET("/og/for-sale/:id", h.GetForSale)

	req := httptest.NewRequest(http.MethodGet, "/og/for-sale/123", nil)
	req.Host = "hishumi.com"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want=200", w.Code)
	}
	if !strings.Contains(body, `property="og:title"`) || !strings.Contains(body, `name="twitter:card"`) {
		t.Fatalf("missing expected OG/Twitter tags: %s", body)
	}
	if !strings.Contains(body, `Kohaku &lt;A&gt;`) {
		t.Fatalf("expected escaped title, got: %s", body)
	}
}

func TestAliasRoutesSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &Handler{store: &fakeStore{m: map[string]*metadata{
		"for_sale": {Title: "ForSale 1", Description: "forSale desc"},
		"auction":  {Title: "Auction 1", Description: "auction desc"},
		"profile":  {Title: "@user", Description: "profile desc"},
		"post":     {Title: "@author", Description: "content desc"},
	}}}
	r.GET("/for-sale/:id", h.GetForSale)
	r.GET("/auction/:id", h.GetAuction)
	r.GET("/profile/:id", h.GetProfile)
	r.GET("/content/:id", h.GetPost)
	r.GET("/og/for-sale/:id", h.GetForSale)

	for _, path := range []string{
		"/for-sale/1",
		"/auction/1",
		"/profile/1",
		"/content/1",
		"/og/for-sale/1",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s status=%d want=200", path, w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, `property="og:title"`) || !strings.Contains(body, `name="twitter:card"`) {
			t.Fatalf("%s missing expected OG html tags", path)
		}
	}
}

func TestAuctionProfilePostSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &Handler{store: &fakeStore{m: map[string]*metadata{
		"auction": {Title: "Auction 1", Description: "desc"},
		"profile": {Title: "@user", Description: "bio"},
		"post":    {Title: "@author", Description: "caption"},
	}}}
	r.GET("/og/auction/:id", h.GetAuction)
	r.GET("/og/profile/:id", h.GetProfile)
	r.GET("/og/content/:id", h.GetPost)

	for _, path := range []string{"/og/auction/1", "/og/profile/1", "/og/content/1"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s status=%d want=200", path, w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, `property="og:description"`) {
			t.Fatalf("%s missing og:description", path)
		}
	}
}

func TestMissingReturnsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &Handler{store: &fakeStore{m: map[string]*metadata{}}}
	r.GET("/og/for-sale/:id", h.GetForSale)

	req := httptest.NewRequest(http.MethodGet, "/og/for-sale/missing", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// H.4.6-C: a missing resource must not be reported as a misleading
	// generic 200 — the 404 status carries the signal.
	if w.Code != http.StatusNotFound {
		t.Fatalf("status=%d want=404", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "HiShumi") {
		t.Fatalf("expected generic fallback page, got: %s", body)
	}
	// The empty fake store holds no resource data, so nothing stored may
	// appear. (og:url echoes the caller's own request path by design —
	// that is not a disclosure.)
	if strings.Contains(body, "for_sale") || strings.Contains(body, "Nice fish") {
		t.Fatalf("404 page must not leak stored resource data: %s", body)
	}
}

func TestExtractFirstURL(t *testing.T) {
	got := extractFirstURL([]byte(`["https://a.example/1.jpg","https://a.example/2.jpg"]`))
	if got != "https://a.example/1.jpg" {
		t.Fatalf("got=%q", got)
	}
}

func TestForSaleOG_StoreQueryEnforcesPublicVisibility(t *testing.T) {
	q := forSalePublicMetadataQuery()
	for _, token := range []string{
		"fps.status = 'active'",
		"fps.visibility = 'public'",
		"fps.quantity_available > 0",
		"u.account_status = 'active'",
		"u.deleted_at IS NULL",
		"seller_subscriptions",
	} {
		if !strings.Contains(q, token) {
			t.Fatalf("ForSale OG query missing public-discovery gate %q: %s", token, q)
		}
	}
	if strings.Contains(q, "published_at") {
		t.Fatal("query must not use published_at for visibility")
	}
}
