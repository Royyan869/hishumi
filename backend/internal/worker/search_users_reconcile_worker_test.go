package worker

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	esclient "github.com/elastic/go-elasticsearch/v8"
	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	"github.com/hishumi/backend/pkg/db"
)

func newLifecyleStubClient(t *testing.T) *esclient.Client {
	t.Helper()
	client, err := esclient.NewClient(esclient.Config{
		Addresses: []string{"http://lifecycle.stub"},
		Transport: lifecycleStubTransport{},
	})
	if err != nil {
		t.Fatalf("stub client: %v", err)
	}
	return client
}

// lifecycleStubTransport answers every request with an empty,
// product-valid 200 so a concrete *searchES.Index can be constructed
// without a cluster. The lifecycle test only exercises Start/IsRunning/
// Stop — sweep behaviour is covered by the Elasticsearch integration
// battery.
type lifecycleStubTransport struct{}

func (lifecycleStubTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(bytes.NewReader([]byte(`{}`))),
		Header:     http.Header{"X-Elastic-Product": []string{"Elasticsearch"}},
	}, nil
}

// lifecycleFakeDB completes a cycle without touching SQL: WithTx
// succeeds without invoking the callback, so every sweep page is empty.
type lifecycleFakeDB struct{}

func (lifecycleFakeDB) WithTx(ctx context.Context, fn func(tx db.Tx) error) error { return nil }

func newLifecycleIndex(t *testing.T) *searchES.Index {
	t.Helper()
	client := newLifecyleStubClient(t)
	return searchES.NewIndex(client, nil)
}

func TestSearchUsersReconcileWorker_StartStopLifecycle(t *testing.T) {
	w := NewSearchUsersReconcileWorker(lifecycleFakeDB{}, newLifecycleIndex(t), nil, time.Hour)
	if w.IsRunning() {
		t.Fatal("worker must not be running before Start")
	}
	w.Stop() // Stop before Start is a no-op

	w.Start()
	if !w.IsRunning() {
		t.Fatal("worker must report running after Start")
	}
	w.Start() // double Start is a no-op, not a second loop
	w.Stop()
	if w.IsRunning() {
		t.Fatal("worker must report stopped after Stop")
	}
	w.Stop() // Stop again is a no-op
}

func TestSearchForSaleReconcileWorker_StartStopLifecycle(t *testing.T) {
	w := NewSearchForSaleReconcileWorker(lifecycleFakeDB{}, newLifecycleIndex(t), nil, time.Hour)
	if w.IsRunning() {
		t.Fatal("worker must not be running before Start")
	}
	w.Stop()

	w.Start()
	if !w.IsRunning() {
		t.Fatal("worker must report running after Start")
	}
	w.Start()
	w.Stop()
	if w.IsRunning() {
		t.Fatal("worker must report stopped after Stop")
	}
	w.Stop()
}

func TestSearchAuctionsReconcileWorker_StartStopLifecycle(t *testing.T) {
	w := NewSearchAuctionsReconcileWorker(lifecycleFakeDB{}, newLifecycleIndex(t), nil, time.Hour)
	if w.IsRunning() {
		t.Fatal("worker must not be running before Start")
	}
	w.Stop() // Stop before Start is a no-op

	w.Start()
	if !w.IsRunning() {
		t.Fatal("worker must report running after Start")
	}
	w.Start() // double Start is a no-op, not a second loop
	w.Stop()
	if w.IsRunning() {
		t.Fatal("worker must report stopped after Stop")
	}
	w.Stop() // Stop again is a no-op
}
