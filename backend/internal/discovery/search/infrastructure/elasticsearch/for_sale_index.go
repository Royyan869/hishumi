package elasticsearch

import (
	"time"

	"github.com/google/uuid"
)

// forSaleTextField is the canonical commerce text field: whole-token
// matching via hishumi_simple plus the `.ngram` infix surface (index
// analyzer commerce_ngram_index, search analyzer hishumi_simple so the
// query is never shredded into n-grams).
func forSaleTextField() map[string]interface{} {
	return map[string]interface{}{
		"type":     "text",
		"analyzer": "hishumi_simple",
		"fields": map[string]interface{}{
			"ngram": map[string]interface{}{
				"type":            "text",
				"analyzer":        "commerce_ngram_index",
				"search_analyzer": "hishumi_simple",
			},
		},
	}
}

// ForSaleIndexDefinition is the explicit mapping for the For Sale
// logical index.
//
// ANALYZERS:
//   - hishumi_simple = standard tokenizer + lowercase, the faithful port
//     of PostgreSQL tsvector 'simple' semantics (whole-token matching,
//     lowercased, no stopwords, no stemming). Koi variety names are
//     proper nouns — stemming would hurt, not help.
//   - commerce_ngram_index = standard tokenizer + lowercase + ngram
//     (2..20): infix/partial-word authority. The index side shreds each
//     token into 2..20-grams; the search side reuses hishumi_simple (the
//     query is tokenized into words but NEVER into n-grams), so a query
//     term matches any document token containing it verbatim — prefix,
//     infix, or exact. n-gram diff 18 requires index.max_ngram_diff: 18
//     (Elasticsearch default 1 rejects the mapping with a 400).
//
// Each text field carries its n-gram surface as a `.ngram` multi-field,
// so no document change is needed: the same source text feeds both
// analyzers.
//
// created_at carries the nano-capable date format so the keyset cursor
// (RFC3339Nano) round-trips at full precision through search_after.
func ForSaleIndexDefinition() map[string]interface{} {
	return map[string]interface{}{
		"settings": map[string]interface{}{
			"number_of_shards":   1,
			"number_of_replicas": 0,
			// n-gram diff 20-2=18 exceeds the engine default limit 1.
			"index.max_ngram_diff": 18,
			"analysis": map[string]interface{}{
				"analyzer": map[string]interface{}{
					"hishumi_simple": map[string]interface{}{
						"type":      "custom",
						"tokenizer": "standard",
						"filter":    []string{"lowercase"},
					},
					"commerce_ngram_index": map[string]interface{}{
						"type":      "custom",
						"tokenizer": "standard",
						"filter":    []string{"lowercase", "commerce_ngram_filter"},
					},
				},
				"filter": map[string]interface{}{
					"commerce_ngram_filter": map[string]interface{}{
						"type":     "ngram",
						"min_gram": 2,
						"max_gram": 20,
					},
				},
			},
		},
		"mappings": map[string]interface{}{
			"dynamic": false,
			"properties": map[string]interface{}{
				"title":   forSaleTextField(),
				"variety": forSaleTextField(),
				// Exact-match variety filter authority (Owner: exact-match).
				"variety_name": map[string]interface{}{"type": "keyword", "ignore_above": 256},
				"description":  forSaleTextField(),
				// Listing status keyword for ES-side eligibility pre-filter.
				// PostgreSQL remains the authority; this filter prevents
				// sold/withdrawn candidates from consuming the scan budget.
				"status": map[string]interface{}{"type": "keyword", "ignore_above": 32},
				// Location projection (canonical BPS geography codes from
				// the seller's primary address). NULL when the seller has
				// no valid primary address — the listing is excluded from
				// search by the PostgreSQL re-validation gate.
				"province_id": map[string]interface{}{"type": "keyword", "ignore_above": 16},
				"city_id":     map[string]interface{}{"type": "keyword", "ignore_above": 16},
				"created_at": map[string]interface{}{
					"type":   "date",
					"format": "strict_date_optional_time_nanos||epoch_millis",
				},
				// Sortable id mirror for the (created_at, id) keyset tie-break.
				"doc_key": map[string]interface{}{
					"type":         "keyword",
					"index":        false,
					"doc_values":   true,
					"ignore_above": 512,
				},
			},
		},
	}
}

// BuildForSaleDoc renders the thin For Sale search document: only the
// product text fields the matcher needs, the resolved variety name for
// exact-match filtering, the seller location projection, the listing
// status (used by the ES query to pre-filter the eligible status so
// sold/withdrawn candidates never consume the scan budget), the keyset
// timestamp, and the sortable id mirror.
// Price, media, seller identity and eligibility are NEVER stored here —
// they are read from PostgreSQL at response time.
func BuildForSaleDoc(id uuid.UUID, title, variety, description string, provinceID, cityID *string, status string, createdAt time.Time) map[string]interface{} {
	doc := map[string]interface{}{
		"title":        title,
		"variety":      variety,
		"variety_name": variety,
		"description":  description,
		"status":       status,
		"created_at":   createdAt.Format(time.RFC3339Nano),
		"doc_key":      id.String(),
	}
	if provinceID != nil {
		doc["province_id"] = *provinceID
	}
	if cityID != nil {
		doc["city_id"] = *cityID
	}
	return doc
}
