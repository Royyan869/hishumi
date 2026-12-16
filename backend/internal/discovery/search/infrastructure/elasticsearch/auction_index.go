package elasticsearch

import (
	"time"

	"github.com/google/uuid"
)

// auctionTextField is the canonical auction text field: whole-token
// matching via hishumi_simple plus the `.ngram` infix surface (index
// analyzer auction_ngram_index, search analyzer hishumi_simple so the
// query is never shredded into n-grams).
func auctionTextField() map[string]interface{} {
	return map[string]interface{}{
		"type":     "text",
		"analyzer": "hishumi_simple",
		"fields": map[string]interface{}{
			"ngram": map[string]interface{}{
				"type":            "text",
				"analyzer":        "auction_ngram_index",
				"search_analyzer": "hishumi_simple",
			},
		},
	}
}

// AuctionsIndexDefinition is the explicit mapping for the Auction
// logical index.
//
// ANALYZERS:
//   - hishumi_simple: standard tokenizer + lowercase, the faithful port
//     of PostgreSQL tsvector 'simple' whole-token semantics. No stemming:
//     koi variety/bloodline names are proper nouns.
//   - auction_ngram_index: standard tokenizer + lowercase + ngram
//     (2..20): infix/partial-word authority. The search side reuses
//     hishumi_simple (the query is tokenized into words but NEVER into
//     n-grams). n-gram diff 18 requires index.max_ngram_diff: 18.
//
// title/description carry their n-gram surface as `.ngram` multi-fields,
// so no document change is needed. title/description come from the
// backing products row — the sole content authority for auctions since
// migration 000046.
//
// Sort decision: relevance mode already sorts _score-first, so tier
// boosts are effective with NO sort change; the explicit created_at and
// end_at modes intentionally ignore score (business sorts) and are
// untouched. Offset pagination stays deterministic via the unchanged
// doc_key tie-breaks.
func AuctionsIndexDefinition() map[string]interface{} {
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
					"auction_ngram_index": map[string]interface{}{
						"type":      "custom",
						"tokenizer": "standard",
						"filter":    []string{"lowercase", "auction_ngram_filter"},
					},
				},
				"filter": map[string]interface{}{
					"auction_ngram_filter": map[string]interface{}{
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
				"title":       auctionTextField(),
				"description": auctionTextField(),
				// Resolved variety name (master display_name or custom) for
				// exact-match filter — same authority as For Sale variety_name.
				"variety_name": map[string]interface{}{"type": "keyword", "ignore_above": 256},
				// Auction status keyword for ES-side eligibility pre-filter.
				// PostgreSQL remains the authority; this filter prevents
				// ended/cancelled candidates from consuming the scan budget.
				"status": map[string]interface{}{"type": "keyword", "ignore_above": 32},
				// Location projection (canonical BPS geography codes from
				// the seller's primary address). NULL when the seller has
				// no valid primary address — the auction is excluded from
				// search by the PostgreSQL re-validation gate.
				"province_id": map[string]interface{}{"type": "keyword", "ignore_above": 16},
				"city_id":     map[string]interface{}{"type": "keyword", "ignore_above": 16},
				"created_at": map[string]interface{}{
					"type":   "date",
					"format": "strict_date_optional_time_nanos||epoch_millis",
				},
				// Sortable id mirror for deterministic tie-breaks
				// (Elasticsearch refuses to sort on _id).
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

// BuildAuctionDoc renders the thin Auction search document: product text
// fields, the resolved variety name for exact-match filtering, the
// seller location projection, the auction status (used by the ES query
// to pre-filter eligible statuses so ended/cancelled candidates never
// consume the scan budget), the creation timestamp, and the sortable id
// mirror. Price, bids, seller identity and eligibility are NEVER stored
// here — PostgreSQL reads them at response time and owns every
// eligibility decision.
func BuildAuctionDoc(id uuid.UUID, title, description, varietyName string, provinceID, cityID *string, status string, createdAt time.Time) map[string]interface{} {
	doc := map[string]interface{}{
		"title":        title,
		"description":  description,
		"variety_name": varietyName,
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
