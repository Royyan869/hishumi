package elasticsearch

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
)

// SourceRow is one entity as the indexing authority sees it: the full
// search document (or a deletion marker) plus the monotonic revision
// consumed as the Elasticsearch external version. This is THE single
// definition of "what a search document is" per domain — shared by the
// reconcile workers and the reindex command, so the two can never
// drift.
type SourceRow struct {
	ID      uuid.UUID
	Deleted bool
	Doc     map[string]interface{}
	Rev     int64
}

// SourcePager reads one page of the canonical document source in id
// order, starting strictly after [after].
type SourcePager func(ctx context.Context, tx db.Tx, after uuid.UUID, limit int) ([]SourceRow, error)

// KeepSetFunc returns the subset of the given ids whose documents must
// EXIST (rows that are present and live). Ids missing from the result
// are removed by the orphan sweep.
type KeepSetFunc func(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]bool, error)

// TxRunner runs a function inside a transaction — satisfied by *db.DB
// and the test harness.
type TxRunner interface {
	WithTx(ctx context.Context, fn func(tx db.Tx) error) error
}

// UsersIndexDefinition is the explicit mapping for the Users logical
// index.
//
// MATCHING (canonical, Task 5): two-tier username matching over one
// normalized source value.
//   - username_prefix (keyword + lowercase normalizer): exact and prefix
//     authority. Unchanged from v1.
//   - username_ngram (text, keyword tokenizer + lowercase + ngram
//     2..20): infix authority. The index analyzer shreds the username
//     into 2..20-grams; the search analyzer is keyword + lowercase ONLY
//     (the query is never shredded), so a multi-char query term matches
//     any document containing it verbatim — prefix, infix, or exact.
//     max_gram 20 covers the longest realistic single-token handle while
//     keeping the term dictionary bounded; queries longer than 20 chars
//     still match via the exact/prefix clauses below.
func UsersIndexDefinition() map[string]interface{} {
	return map[string]interface{}{
		"settings": map[string]interface{}{
			"number_of_shards":   1,
			"number_of_replicas": 0,
			// The username_ngram_filter spans min_gram 2..max_gram 20
			// (diff 18). Elasticsearch rejects an n-gram diff above
			// index.max_ngram_diff (default 1) with a 400 at index
			// creation — without this setting every fresh Users index
			// fails to be created while createPhysical mistakes the 400
			// for "already exists".
			"index.max_ngram_diff": 18,
			"analysis": map[string]interface{}{
				"normalizer": map[string]interface{}{
					"lowercase_normalizer": map[string]interface{}{
						"type":   "custom",
						"filter": []string{"lowercase"},
					},
				},
				"filter": map[string]interface{}{
					"username_ngram_filter": map[string]interface{}{
						"type":     "ngram",
						"min_gram": 2,
						"max_gram": 20,
					},
				},
				"analyzer": map[string]interface{}{
					"username_ngram_index": map[string]interface{}{
						"tokenizer": "keyword",
						"filter":    []string{"lowercase", "username_ngram_filter"},
					},
					"username_ngram_search": map[string]interface{}{
						"tokenizer": "keyword",
						"filter":    []string{"lowercase"},
					},
				},
			},
		},
		"mappings": map[string]interface{}{
			"dynamic": false,
			"properties": map[string]interface{}{
				"username_prefix": map[string]interface{}{
					"type":         "keyword",
					"normalizer":   "lowercase_normalizer",
					"ignore_above": 512,
				},
				// Infix match surface. Never a display field, never an
				// eligibility signal — PostgreSQL owns both.
				"username_ngram": map[string]interface{}{
					"type":            "text",
					"analyzer":        "username_ngram_index",
					"search_analyzer": "username_ngram_search",
				},
				// Sortable id mirror: Elasticsearch refuses to sort on _id,
				// and username_prefix alone must not be the only order key.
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

// BuildUserDoc renders the thin Users search document. The username is
// lowercased here (belt) and the prefix field also carries a lowercase
// keyword normalizer (braces) so prefix matching is case-insensitive on
// both index and query side. username_ngram carries the same normalized
// value for the n-gram index analyzer. doc_key mirrors the entity id and
// exists ONLY as a sortable deterministic tie-breaker. No Indonesian
// stemming — handle names are proper nouns.
func BuildUserDoc(id uuid.UUID, username string) map[string]interface{} {
	return map[string]interface{}{
		"username_prefix": strings.ToLower(username),
		"username_ngram":  strings.ToLower(username),
		"doc_key":         id.String(),
	}
}

// UserDocSourcePager is the canonical Users document source: every user
// joined with its profile for the current searchable username, versioned
// by the trigger-maintained users.search_rev (migration 000145).
// Soft-deleted users and users without a username produce deletions.
func UserDocSourcePager(ctx context.Context, tx db.Tx, after uuid.UUID, limit int) ([]SourceRow, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := tx.Query(ctx, `
		SELECT
			u.id,
			COALESCE(p.username, ''),
			u.search_rev,
			(u.deleted_at IS NOT NULL)
		FROM users u
		LEFT JOIN user_profiles p ON p.user_id = u.id
		WHERE u.id > $1
		ORDER BY u.id
		LIMIT $2
	`, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SourceRow
	for rows.Next() {
		var (
			id       uuid.UUID
			username string
			rev      int64
			deleted  bool
		)
		if err := rows.Scan(&id, &username, &rev, &deleted); err != nil {
			return nil, err
		}
		row := SourceRow{ID: id, Rev: rev}
		if deleted || username == "" {
			row.Deleted = true
		} else {
			row.Doc = BuildUserDoc(id, username)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// UserDocKeepSet reports which of the given user ids must keep a
// document: rows that exist and are not soft-deleted. Eligibility
// (account status) is deliberately NOT part of the keep rule — it is
// enforced at query time and never leaks from the index.
func UserDocKeepSet(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT id
		FROM users
		WHERE id = ANY($1)
		  AND deleted_at IS NULL
	`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keep := make(map[uuid.UUID]bool, len(ids))
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		keep[id] = true
	}
	return keep, rows.Err()
}

// CountUserDocSourceLive reports how many rows the indexing authority
// writes as live documents — the reindex validation baseline. The rule
// is intentionally eligibility-blind (row exists, not soft-deleted,
// has a username): eligibility is enforced at query time by the search
// repository's PostgreSQL validation, never by the index contents.
func CountUserDocSourceLive(ctx context.Context, tx db.Tx) (int64, error) {
	var count int64
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM users u
		JOIN user_profiles p ON p.user_id = u.id
		WHERE u.deleted_at IS NULL
		  AND COALESCE(p.username, '') <> ''
	`).Scan(&count)
	return count, err
}

var _ SourcePager = UserDocSourcePager
var _ KeepSetFunc = UserDocKeepSet
