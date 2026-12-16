// Package elasticsearch is the SINGLE Elasticsearch integration for the
// Search domain. Today it owns the Users logical index (alias + versioned
// physical indexes, document writes with external revision versioning,
// candidate queries); later search domains plug in beside it — never
// through a second client or wrapper layer.
//
// PostgreSQL stays the source of truth for data and eligibility. This
// package stores search documents only; it never decides who is allowed
// to appear in results.
package elasticsearch

import (
	"fmt"

	"github.com/elastic/go-elasticsearch/v8"
)

// NewClient builds the one Elasticsearch client used by the search
// repository, the reconcile worker, and the reindex command.
//
// username and password enable HTTP Basic Authentication. Both empty
// means no authentication (local development with security disabled).
// Providing only one of the two is a configuration error and fails fast.
func NewClient(url, username, password string) (*elasticsearch.Client, error) {
	if url == "" {
		return nil, fmt.Errorf("elasticsearch url is empty")
	}
	if (username == "") != (password == "") {
		return nil, fmt.Errorf("elasticsearch auth misconfigured: provide both username and password, or neither")
	}
	cfg := elasticsearch.Config{
		Addresses: []string{url},
	}
	if username != "" {
		cfg.Username = username
		cfg.Password = password
	}
	client, err := elasticsearch.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("create elasticsearch client: %w", err)
	}
	return client, nil
}
