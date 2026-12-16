package elasticsearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/discovery/search/entity"
)

// Logical index aliases — one alias in front of versioned physical
// indexes per search domain. Consumers always read/write the alias.
const (
	UsersAlias    = "hishumi-users"
	ForSaleAlias  = "hishumi-for-sale"
	AuctionsAlias = "hishumi-auctions"
)

// ErrUnavailable marks Elasticsearch transport/server failures. The
// search handler maps it to a structured 503 SEARCH_UNAVAILABLE — never
// to an empty result set and never to a SQL fallback.
var ErrUnavailable = errors.New("elasticsearch unavailable")

// ErrStaleVersion marks an external-version rejection: the write carried
// an entity revision older than what the index already holds. The
// reconciler treats it as success-with-no-op; the next sweep rewrites
// current state.
var ErrStaleVersion = errors.New("elasticsearch stale version rejected")

var physicalRe = regexp.MustCompile(`-v([0-9]+)$`)

// DocWrite is one upsert unit: the full document at a given monotonic
// entity revision (consumed as the Elasticsearch external version).
type DocWrite struct {
	ID  uuid.UUID
	Doc map[string]interface{}
	Rev int64
}

// PhysicalName renders the versioned physical index name for an alias.
func PhysicalName(alias string, version int) string {
	return alias + "-v" + strconv.Itoa(version)
}

// Index is the concrete Elasticsearch owner of the Search logical
// indexes. Constructed once in serverboot and shared by the search
// repository, the reconcile workers, and the reindex command.
type Index struct {
	client *elasticsearch.Client
	log    *zap.Logger
}

// NewIndex binds the shared client to the Search index operations.
func NewIndex(client *elasticsearch.Client, log *zap.Logger) *Index {
	if log == nil {
		log = zap.NewNop()
	}
	return &Index{client: client, log: log}
}

// Ping proves the cluster is reachable; failures wrap ErrUnavailable so
// callers can distinguish "engine down" from "no results".
func (x *Index) Ping(ctx context.Context) error {
	res, err := esapi.PingRequest{}.Do(ctx, x.client)
	if err != nil {
		return x.unavailable("ping", err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return x.unavailable(fmt.Sprintf("ping: %s", res.Status()), nil)
	}
	return nil
}

// PhysicalVersions returns the numeric versions of every existing
// <alias>-v* physical index, ascending.
func (x *Index) PhysicalVersions(ctx context.Context, alias string) ([]int, error) {
	res, err := esapi.IndicesGetRequest{
		Index: []string{alias + "-v*"},
	}.Do(ctx, x.client)
	if err != nil {
		return nil, x.unavailable("get physical indexes", err)
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return nil, nil
	}
	if res.IsError() {
		return nil, x.unavailable(fmt.Sprintf("get physical indexes: %s", res.Status()), nil)
	}
	var parsed map[string]json.RawMessage
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode physical index list: %w", err)
	}
	suffix := "-v"
	var versions []int
	for name := range parsed {
		if !strings.HasPrefix(name, alias+suffix) {
			continue
		}
		if m := physicalRe.FindStringSubmatch(name); m != nil {
			v, _ := strconv.Atoi(m[1])
			versions = append(versions, v)
		}
	}
	sort.Ints(versions)
	return versions, nil
}

// AliasExists reports whether the logical alias is wired to a physical
// index.
func (x *Index) AliasExists(ctx context.Context, alias string) (bool, error) {
	res, err := esapi.IndicesExistsAliasRequest{
		Name: []string{alias},
	}.Do(ctx, x.client)
	if err != nil {
		return false, x.unavailable("alias exists check", err)
	}
	defer res.Body.Close()
	if res.StatusCode == 200 {
		return true, nil
	}
	if res.StatusCode == 404 {
		return false, nil
	}
	return false, x.unavailable(fmt.Sprintf("alias exists check: %s", res.Status()), nil)
}

// EnsureAlias is the idempotent bootstrap: when the alias is missing it
// creates the next physical index (v1 on a fresh cluster, v{n+1} after a
// purge) with the given explicit definition and points the alias at it.
// It never leaves the alias dangling: the alias is only created after
// the physical index exists, and an existing alias is never touched.
func (x *Index) EnsureAlias(ctx context.Context, alias string, definition map[string]interface{}) error {
	exists, err := x.AliasExists(ctx, alias)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	versions, err := x.PhysicalVersions(ctx, alias)
	if err != nil {
		return err
	}
	next := 1
	if len(versions) > 0 {
		next = versions[len(versions)-1] + 1
	}
	physical := PhysicalName(alias, next)
	if err := x.createPhysical(ctx, physical, definition); err != nil {
		return err
	}
	if err := x.pointAlias(ctx, alias, physical, nil); err != nil {
		return err
	}
	x.log.Info("search alias activated", zap.String("alias", alias), zap.String("physical", physical))
	return nil
}

// CreateFreshPhysical creates the next physical index for a full
// rebuild and returns its name plus the previous physical names. The
// alias is NOT moved here — the caller flips it only after the rebuild
// has been written and validated.
func (x *Index) CreateFreshPhysical(ctx context.Context, alias string, definition map[string]interface{}) (string, []string, error) {
	versions, err := x.PhysicalVersions(ctx, alias)
	if err != nil {
		return "", nil, err
	}
	next := 1
	if len(versions) > 0 {
		next = versions[len(versions)-1] + 1
	}
	physical := PhysicalName(alias, next)
	if err := x.createPhysical(ctx, physical, definition); err != nil {
		return "", nil, err
	}
	var old []string
	for _, v := range versions {
		old = append(old, PhysicalName(alias, v))
	}
	return physical, old, nil
}

func (x *Index) createPhysical(ctx context.Context, name string, definition map[string]interface{}) error {
	body, _ := json.Marshal(definition)
	res, err := esapi.IndicesCreateRequest{
		Index: name,
		Body:  bytes.NewReader(body),
	}.Do(ctx, x.client)
	if err != nil {
		return x.unavailable("create physical index", err)
	}
	defer res.Body.Close()
	if res.IsError() {
		if res.StatusCode == 400 && x.physicalExists(ctx, name) {
			return nil // idempotent re-run: another process created it first
		}
		// Any other 400 (e.g. an illegal mapping) must fail loudly with
		// the server reason — swallowing it as "already exists" leaves
		// the alias flip to die later with a misleading 404.
		raw, _ := io.ReadAll(res.Body)
		return x.unavailable(fmt.Sprintf("create physical index %s: %s: %s", name, res.Status(), strings.TrimSpace(string(raw))), nil)
	}
	return nil
}

// physicalExists reports whether a concrete index exists. Used only to
// disambiguate a 400 from index creation (already-exists vs rejected
// mapping); transport failures resolve to false so the caller surfaces
// the original creation error.
func (x *Index) physicalExists(ctx context.Context, name string) bool {
	res, err := esapi.IndicesExistsRequest{
		Index: []string{name},
	}.Do(ctx, x.client)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == 200
}

// AliasFlip atomically moves an alias from the old physical indexes to
// the rebuilt one (remove-old + add-new in one _aliases call).
func (x *Index) AliasFlip(ctx context.Context, alias, newPhysical string, oldPhysical []string) error {
	actions := make([]map[string]interface{}, 0, len(oldPhysical)+1)
	for _, old := range oldPhysical {
		actions = append(actions, map[string]interface{}{
			"remove": map[string]interface{}{"index": old, "alias": alias},
		})
	}
	actions = append(actions, map[string]interface{}{
		"add": map[string]interface{}{"index": newPhysical, "alias": alias},
	})
	body, _ := json.Marshal(map[string]interface{}{"actions": actions})
	res, err := esapi.IndicesUpdateAliasesRequest{
		Body: bytes.NewReader(body),
	}.Do(ctx, x.client)
	if err != nil {
		return x.unavailable("alias flip", err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return x.unavailable(fmt.Sprintf("alias flip: %s", res.Status()), nil)
	}
	return nil
}

// DeleteIndex removes a physical index. A missing index is success
// (idempotent cleanup).
func (x *Index) DeleteIndex(ctx context.Context, name string) error {
	res, err := esapi.IndicesDeleteRequest{
		Index: []string{name},
	}.Do(ctx, x.client)
	if err != nil {
		return x.unavailable("delete index", err)
	}
	defer res.Body.Close()
	if res.IsError() && res.StatusCode != 404 {
		return x.unavailable(fmt.Sprintf("delete index %s: %s", name, res.Status()), nil)
	}
	return nil
}

// BulkUpsertDocs writes full documents with external_gte versioning on
// target (alias at runtime, physical during rebuild). It returns the
// number of stale-version rejections; any other item failure is an
// error and the caller must NOT treat the batch as applied. Writes wait
// for refresh so read-after-write can never observe a stale page.
func (x *Index) BulkUpsertDocs(ctx context.Context, target string, writes []DocWrite) (stale int, err error) {
	if len(writes) == 0 {
		return 0, nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, w := range writes {
		if err := enc.Encode(map[string]interface{}{
			"index": map[string]interface{}{
				"_index":       target,
				"_id":          w.ID.String(),
				"version":      w.Rev,
				"version_type": "external_gte",
			},
		}); err != nil {
			return 0, err
		}
		if err := enc.Encode(w.Doc); err != nil {
			return 0, err
		}
	}
	res, err := esapi.BulkRequest{
		Body:    &buf,
		Refresh: "wait_for",
	}.Do(ctx, x.client)
	if err != nil {
		return 0, x.unavailable("bulk upsert docs", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return 0, fmt.Errorf("read bulk response: %w", err)
	}
	if res.IsError() {
		return 0, x.unavailable(fmt.Sprintf("bulk upsert docs: %s", res.Status()), nil)
	}
	var parsed struct {
		Errors bool `json:"errors"`
		Items  []struct {
			Index struct {
				ID     string `json:"_id"`
				Status int    `json:"status"`
				Error  *struct {
					Type   string `json:"type"`
					Reason string `json:"reason"`
				} `json:"error"`
			} `json:"index"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return 0, fmt.Errorf("decode bulk response: %w", err)
	}
	if !parsed.Errors {
		return 0, nil
	}
	var failures []string
	for _, item := range parsed.Items {
		if item.Index.Error == nil {
			continue
		}
		if item.Index.Status == 409 ||
			item.Index.Error.Type == "version_conflict_engine_exception" {
			stale++
			continue
		}
		failures = append(failures, fmt.Sprintf("%s: %s (%s)", item.Index.ID, item.Index.Error.Reason, item.Index.Error.Type))
	}
	if len(failures) > 0 {
		return stale, fmt.Errorf("bulk upsert item failures: %s", strings.Join(failures, "; "))
	}
	return stale, nil
}

// BulkDeleteDocs removes documents. Missing documents are success
// (idempotent). Deletes are intentionally version-less: a delete racing
// a newer upsert self-heals on the next reconcile sweep, which rewrites
// every live row.
func (x *Index) BulkDeleteDocs(ctx context.Context, target string, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, id := range ids {
		if err := enc.Encode(map[string]interface{}{
			"delete": map[string]interface{}{"_index": target, "_id": id.String()},
		}); err != nil {
			return err
		}
	}
	res, err := esapi.BulkRequest{
		Body:    &buf,
		Refresh: "wait_for",
	}.Do(ctx, x.client)
	if err != nil {
		return x.unavailable("bulk delete docs", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("read bulk response: %w", err)
	}
	if res.IsError() {
		return x.unavailable(fmt.Sprintf("bulk delete docs: %s", res.Status()), nil)
	}
	var parsed struct {
		Errors bool `json:"errors"`
		Items  []struct {
			Delete struct {
				Status int `json:"status"`
				Error  *struct {
					Type   string `json:"type"`
					Reason string `json:"reason"`
				} `json:"error"`
			} `json:"delete"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fmt.Errorf("decode bulk response: %w", err)
	}
	if !parsed.Errors {
		return nil
	}
	var failures []string
	for _, item := range parsed.Items {
		if item.Delete.Error == nil {
			continue
		}
		if item.Delete.Status == 404 {
			continue
		}
		failures = append(failures, fmt.Sprintf("%s (%s)", item.Delete.Error.Reason, item.Delete.Error.Type))
	}
	if len(failures) > 0 {
		return fmt.Errorf("bulk delete item failures: %s", strings.Join(failures, "; "))
	}
	return nil
}

// ListDocIDs scans document IDs ordered by doc_key (the sortable id
// mirror — Elasticsearch forbids sorting on _id) after the given
// cursor — the orphan sweep's read side. An empty after starts at the
// first document.
func (x *Index) ListDocIDs(ctx context.Context, target, after string, size int) ([]string, error) {
	if size <= 0 {
		size = 500
	}
	bodyMap := map[string]interface{}{
		"query":   map[string]interface{}{"match_all": map[string]interface{}{}},
		"sort":    []interface{}{map[string]interface{}{"doc_key": map[string]interface{}{"order": "asc"}}},
		"size":    size,
		"_source": false,
	}
	// search_after must match the sort arity — an empty cursor omits the
	// key entirely (ES rejects `search_after: []` against a 1-key sort).
	if after != "" {
		bodyMap["search_after"] = []interface{}{after}
	}
	body, _ := json.Marshal(bodyMap)
	res, err := esapi.SearchRequest{
		Index: []string{target},
		Body:  bytes.NewReader(body),
	}.Do(ctx, x.client)
	if err != nil {
		return nil, x.unavailable("list doc ids", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("read doc id scan response: %w", err)
	}
	if res.IsError() {
		if res.StatusCode == 404 {
			return nil, nil // index not created yet — nothing to sweep
		}
		return nil, x.unavailable(fmt.Sprintf("list doc ids: %s", res.Status()), nil)
	}
	var parsed struct {
		Hits struct {
			Hits []struct {
				ID string `json:"_id"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode doc id scan response: %w", err)
	}
	ids := make([]string, 0, len(parsed.Hits.Hits))
	for _, hit := range parsed.Hits.Hits {
		ids = append(ids, hit.ID)
	}
	return ids, nil
}

// CountDocs reports the document count on a target (alias/physical).
// Used by the reindex path as its validation step.
func (x *Index) CountDocs(ctx context.Context, target string) (int64, error) {
	res, err := esapi.CountRequest{
		Index: []string{target},
	}.Do(ctx, x.client)
	if err != nil {
		return 0, x.unavailable("count docs", err)
	}
	defer res.Body.Close()
	if res.IsError() {
		if res.StatusCode == 404 {
			return 0, nil
		}
		return 0, x.unavailable(fmt.Sprintf("count docs: %s", res.Status()), nil)
	}
	var parsed struct {
		Count int64 `json:"count"`
	}
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return 0, fmt.Errorf("decode count response: %w", err)
	}
	return parsed.Count, nil
}

// SearchUserCandidates runs the two-tier query for Search Users and
// returns the matching document IDs in deterministic ranked order
// (_score desc, username_prefix asc, doc_key asc) plus the
// pre-validation candidate total.
//
// Tiers (bool.should, minimum_should_match 1):
//   - term username_prefix (boost 10): exact handle match.
//   - prefix username_prefix (boost 5): prefix match (exact also matches
//     here, stacking above pure-prefix rows).
//   - match username_ngram (boost 1, only for queries of 3+ chars):
//     infix/substring match. Gated on length because bigrams match too
//     broadly (scan-bound exhaustion → spurious QUERY_TOO_BROAD on
//     legitimate 2-char queries); 2-char behavior stays exactly
//     prefix-only as before.
//
// No fuzziness: edit-distance matching is explicitly out of scope.
func (x *Index) SearchUserCandidates(ctx context.Context, query string, size int) ([]uuid.UUID, int64, error) {
	if size <= 0 {
		size = 20
	}
	q := strings.ToLower(strings.TrimSpace(query))
	should := []interface{}{
		map[string]interface{}{"term": map[string]interface{}{"username_prefix": map[string]interface{}{"value": q, "boost": 10}}},
		map[string]interface{}{"prefix": map[string]interface{}{"username_prefix": map[string]interface{}{"value": q, "boost": 5}}},
	}
	if len([]rune(q)) >= 3 {
		should = append(should, map[string]interface{}{"match": map[string]interface{}{"username_ngram": map[string]interface{}{"query": q, "boost": 1}}})
	}
	body, _ := json.Marshal(map[string]interface{}{
		"query": map[string]interface{}{
			"bool": map[string]interface{}{
				"should":               should,
				"minimum_should_match": 1,
			},
		},
		"sort": []interface{}{
			map[string]interface{}{"_score": map[string]interface{}{"order": "desc"}},
			map[string]interface{}{"username_prefix": map[string]interface{}{"order": "asc"}},
			map[string]interface{}{"doc_key": map[string]interface{}{"order": "asc"}},
		},
		"size":             size,
		"from":             0,
		"track_total_hits": true,
		"_source":          false,
	})
	res, err := esapi.SearchRequest{
		Index: []string{UsersAlias},
		Body:  bytes.NewReader(body),
	}.Do(ctx, x.client)
	if err != nil {
		return nil, 0, x.unavailable("search users candidates", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("read search response: %w", err)
	}
	if res.IsError() {
		// An index-level 404 means the alias was never bootstrapped —
		// that is an unavailable search surface, not an empty result.
		return nil, 0, x.unavailable(fmt.Sprintf("search users candidates: %s", res.Status()), nil)
	}
	var parsed struct {
		Hits struct {
			Total struct {
				Value int64 `json:"value"`
			} `json:"total"`
			Hits []struct {
				ID string `json:"_id"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, 0, fmt.Errorf("decode search response: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(parsed.Hits.Hits))
	for _, hit := range parsed.Hits.Hits {
		id, err := uuid.Parse(hit.ID)
		if err != nil {
			continue // never-uuid doc ids cannot be validated against PostgreSQL
		}
		ids = append(ids, id)
	}
	return ids, parsed.Hits.Total.Value, nil
}

// SearchForSaleCandidates runs the tiered text query for Search For Sale
// over title/variety/description and returns up to [size] candidates in
// deterministic ranked order (_score desc, created_at desc, doc_key desc)
// starting after [after]. The (score, created_at, id) triple is the exact
// pre-Elasticsearch keyset contract extended with relevance: whole-token
// matching moved to Elasticsearch, and partial-word matching was added
// without weakening pagination semantics. _source.created_at is returned
// so the caller can build the next cursor at full timestamp precision
// (sort values alone are millisecond truncated).
//
// Tiers (bool.should, minimum_should_match 1):
//   - multi_match whole-token, operator AND (boost 3): exact and
//     whole-token matches, always present (2-char queries stay exactly
//     this — prior behavior preserved).
//   - multi_match phrase_prefix (boost 2, queries of 3+ chars): prefix
//     matches, including multi-word ("koi koh" requires the phrase with
//     a prefix tail).
//   - multi_match on the .ngram subfields, operator AND (boost 1,
//     queries of 3+ chars): infix/partial-word matches. Gated on length
//     because bigrams match too broadly (scan-bound exhaustion).
//
// No fuzziness: edit-distance matching is explicitly out of scope.
//
// varietyName, when non-nil, is applied as an exact-match filter on the
// variety_name keyword field (master display_name or custom text). It is
// a filter, not a text-match — "Kohaku" never matches "Shiro Utsuri".
func (x *Index) SearchForSaleCandidates(ctx context.Context, query string, varieties []string, locationProvinceID, locationCityID *string, after *entity.ForSaleCursor, size int) ([]entity.ForSaleCandidate, error) {
	if size <= 0 {
		size = 20
	}
	var filters []interface{}
	q := strings.TrimSpace(query)
	should := []interface{}{
		map[string]interface{}{
			"multi_match": map[string]interface{}{
				"query":    q,
				"fields":   []string{"title^3", "variety^3", "description^2"},
				"operator": "and",
			},
		},
	}
	// Partial-word tiers only for queries of 3+ chars: bigram n-grams and
	// 2-char prefix expansions match too broadly (scan-bound exhaustion),
	// and 2-char behavior stays exactly whole-token as before.
	if len([]rune(q)) >= 3 {
		should = append(should,
			map[string]interface{}{
				"multi_match": map[string]interface{}{
					"query":          q,
					"type":           "phrase_prefix",
					"fields":         []string{"title^2", "variety^2", "description"},
					"max_expansions": 50,
				},
			},
			map[string]interface{}{
				"multi_match": map[string]interface{}{
					"query":    q,
					"fields":   []string{"title.ngram", "variety.ngram", "description.ngram"},
					"operator": "and",
					"boost":    1,
				},
			},
		)
	}
	textQuery := map[string]interface{}{
		"bool": map[string]interface{}{
			"should":               should,
			"minimum_should_match": 1,
		},
	}
	filters = append(filters, map[string]interface{}{
		"exists": map[string]interface{}{
			"field": "province_id",
		},
	})
	// Eligibility pre-filter: only active for-sale listings are searchable.
	// PostgreSQL re-validates; this filter prevents sold/withdrawn
	// candidates from consuming the keyset scan budget.
	filters = append(filters, map[string]interface{}{
		"term": map[string]interface{}{
			"status": "active",
		},
	})
	if varieties = normalizeVarietyValues(varieties); len(varieties) == 1 {
		filters = append(filters, map[string]interface{}{
			"term": map[string]interface{}{
				"variety_name": varieties[0],
			},
		})
	} else if len(varieties) > 1 {
		filters = append(filters, map[string]interface{}{
			"terms": map[string]interface{}{
				"variety_name": varieties,
			},
		})
	}
	if locationProvinceID != nil && strings.TrimSpace(*locationProvinceID) != "" {
		filters = append(filters, map[string]interface{}{
			"term": map[string]interface{}{
				"province_id": strings.TrimSpace(*locationProvinceID),
			},
		})
	}
	if locationCityID != nil && strings.TrimSpace(*locationCityID) != "" {
		filters = append(filters, map[string]interface{}{
			"term": map[string]interface{}{
				"city_id": strings.TrimSpace(*locationCityID),
			},
		})
	}
	queryClause := map[string]interface{}{
		"bool": map[string]interface{}{
			"must":   []interface{}{textQuery},
			"filter": filters,
		},
	}
	bodyMap := map[string]interface{}{
		"query": queryClause,
		"sort": []interface{}{
			map[string]interface{}{"_score": map[string]interface{}{"order": "desc"}},
			map[string]interface{}{"created_at": map[string]interface{}{"order": "desc"}},
			map[string]interface{}{"doc_key": map[string]interface{}{"order": "desc"}},
		},
		"size":    size,
		"from":    0,
		"_source": []string{"created_at"},
	}
	if after != nil {
		// search_after arity must match the sort arity exactly:
		// (score, created_at, id).
		bodyMap["search_after"] = []interface{}{
			after.Score,
			after.CreatedAt.Format(time.RFC3339Nano),
			after.ID.String(),
		}
	}
	body, _ := json.Marshal(bodyMap)
	res, err := esapi.SearchRequest{
		Index: []string{ForSaleAlias},
		Body:  bytes.NewReader(body),
	}.Do(ctx, x.client)
	if err != nil {
		return nil, x.unavailable("search for-sale candidates", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("read search response: %w", err)
	}
	if res.IsError() {
		// An index-level 404 means the alias was never bootstrapped —
		// that is an unavailable search surface, not an empty result.
		return nil, x.unavailable(fmt.Sprintf("search for-sale candidates: %s", res.Status()), nil)
	}
	var parsed struct {
		Hits struct {
			Hits []struct {
				Score  float64 `json:"_score"`
				ID     string  `json:"_id"`
				Source struct {
					CreatedAt string `json:"created_at"`
				} `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode search response: %w", err)
	}
	out := make([]entity.ForSaleCandidate, 0, len(parsed.Hits.Hits))
	for _, hit := range parsed.Hits.Hits {
		id, err := uuid.Parse(hit.ID)
		if err != nil {
			continue // never-uuid doc ids cannot be validated against PostgreSQL
		}
		createdAt, err := time.Parse(time.RFC3339Nano, hit.Source.CreatedAt)
		if err != nil {
			continue // a doc without a parseable created_at cannot continue a keyset
		}
		out = append(out, entity.ForSaleCandidate{Score: hit.Score, ID: id, CreatedAt: createdAt})
	}
	return out, nil
}

// SearchAuctionCandidates runs the tiered text query for Search Auctions
// over title/description and returns up to [size] candidate IDs plus the
// exact engine total via track_total_hits.
//
// Tiers (bool.should, minimum_should_match 1):
//   - multi_match whole-token, operator AND (boost 3): exact and
//     whole-token matches, always present (2-char queries stay exactly
//     whole-token as before).
//   - multi_match phrase_prefix (boost 2, queries of 3+ chars): prefix
//     matches, including multi-word.
//   - multi_match on the .ngram subfields, operator AND (boost 1,
//     queries of 3+ chars): infix/partial-word matches. Gated on length
//     because bigrams match too broadly (scan-bound exhaustion).
//
// No fuzziness: edit-distance matching is explicitly out of scope.
//
// Deterministic order (unchanged — relevance mode already sorts
// _score-first, so tier boosts are effective with no sort change):
//   - relevance (default): _score desc, created_at <dir>, doc_key asc;
//   - created_at: created_at <dir>, doc_key asc (explicit business sort,
//     ignores score by design);
//   - end_at: the auctions index deliberately does NOT store end_at (it
//     mutates on anti-snipe bids); candidates come in relevance order
//     and the repository re-sorts the validated sequence by the
//     PostgreSQL end_at truth.
func (x *Index) SearchAuctionCandidates(ctx context.Context, query, sort, sortDir string, varieties []string, locationProvinceID, locationCityID *string, size int) ([]uuid.UUID, int64, error) {
	if size <= 0 {
		size = 20
	}
	if sortDir != "asc" && sortDir != "desc" {
		sortDir = "desc"
	}
	var sortSpec []interface{}
	switch sort {
	case "created_at":
		sortSpec = []interface{}{
			map[string]interface{}{"created_at": map[string]interface{}{"order": sortDir}},
			map[string]interface{}{"doc_key": map[string]interface{}{"order": "asc"}},
		}
	case "end_at":
		fallthrough // end_at is not indexed — candidate order = relevance
	default: // "relevance" and empty
		sortSpec = []interface{}{
			map[string]interface{}{"_score": map[string]interface{}{"order": "desc"}},
			map[string]interface{}{"created_at": map[string]interface{}{"order": sortDir}},
			map[string]interface{}{"doc_key": map[string]interface{}{"order": "asc"}},
		}
	}
	q := strings.TrimSpace(query)
	should := []interface{}{
		map[string]interface{}{
			"multi_match": map[string]interface{}{
				"query":    q,
				"fields":   []string{"title^3", "description^2"},
				"operator": "and",
			},
		},
	}
	// Partial-word tiers only for queries of 3+ chars: bigram n-grams and
	// 2-char prefix expansions match too broadly (scan-bound exhaustion),
	// and 2-char behavior stays exactly whole-token as before.
	if len([]rune(q)) >= 3 {
		should = append(should,
			map[string]interface{}{
				"multi_match": map[string]interface{}{
					"query":          q,
					"type":           "phrase_prefix",
					"fields":         []string{"title^2", "description"},
					"max_expansions": 50,
				},
			},
			map[string]interface{}{
				"multi_match": map[string]interface{}{
					"query":    q,
					"fields":   []string{"title.ngram", "description.ngram"},
					"operator": "and",
					"boost":    1,
				},
			},
		)
	}
	textQuery := map[string]interface{}{
		"bool": map[string]interface{}{
			"should":               should,
			"minimum_should_match": 1,
		},
	}
	var filters []interface{}
	filters = append(filters, map[string]interface{}{
		"exists": map[string]interface{}{
			"field": "province_id",
		},
	})
	// Eligibility pre-filter: only scheduled and active auctions are
	// searchable (owner decision). PostgreSQL re-validates; this filter
	// prevents ended/cancelled candidates from consuming the scan budget
	// and skewing pagination totals.
	filters = append(filters, map[string]interface{}{
		"terms": map[string]interface{}{
			"status": []string{"scheduled", "active"},
		},
	})
	if varieties = normalizeVarietyValues(varieties); len(varieties) == 1 {
		filters = append(filters, map[string]interface{}{
			"term": map[string]interface{}{
				"variety_name": varieties[0],
			},
		})
	} else if len(varieties) > 1 {
		filters = append(filters, map[string]interface{}{
			"terms": map[string]interface{}{
				"variety_name": varieties,
			},
		})
	}
	if locationProvinceID != nil && strings.TrimSpace(*locationProvinceID) != "" {
		filters = append(filters, map[string]interface{}{
			"term": map[string]interface{}{
				"province_id": strings.TrimSpace(*locationProvinceID),
			},
		})
	}
	if locationCityID != nil && strings.TrimSpace(*locationCityID) != "" {
		filters = append(filters, map[string]interface{}{
			"term": map[string]interface{}{
				"city_id": strings.TrimSpace(*locationCityID),
			},
		})
	}
	queryClause := map[string]interface{}{
		"bool": map[string]interface{}{
			"must":   []interface{}{textQuery},
			"filter": filters,
		},
	}
	body, _ := json.Marshal(map[string]interface{}{
		"query":            queryClause,
		"sort":             sortSpec,
		"size":             size,
		"from":             0,
		"track_total_hits": true,
		"_source":          false,
	})
	res, err := esapi.SearchRequest{
		Index: []string{AuctionsAlias},
		Body:  bytes.NewReader(body),
	}.Do(ctx, x.client)
	if err != nil {
		return nil, 0, x.unavailable("search auctions candidates", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("read search response: %w", err)
	}
	if res.IsError() {
		// An index-level 404 means the alias was never bootstrapped —
		// that is an unavailable search surface, not an empty result.
		return nil, 0, x.unavailable(fmt.Sprintf("search auctions candidates: %s", res.Status()), nil)
	}
	var parsed struct {
		Hits struct {
			Total struct {
				Value int64 `json:"value"`
			} `json:"total"`
			Hits []struct {
				ID string `json:"_id"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, 0, fmt.Errorf("decode search response: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(parsed.Hits.Hits))
	for _, hit := range parsed.Hits.Hits {
		id, err := uuid.Parse(hit.ID)
		if err != nil {
			continue // never-uuid doc ids cannot be validated against PostgreSQL
		}
		ids = append(ids, id)
	}
	return ids, parsed.Hits.Total.Value, nil
}

func (x *Index) pointAlias(ctx context.Context, alias, physical string, removePhysical []string) error {
	actions := make([]map[string]interface{}, 0, len(removePhysical)+1)
	for _, old := range removePhysical {
		actions = append(actions, map[string]interface{}{
			"remove": map[string]interface{}{"index": old, "alias": alias},
		})
	}
	actions = append(actions, map[string]interface{}{
		"add": map[string]interface{}{"index": physical, "alias": alias},
	})
	body, _ := json.Marshal(map[string]interface{}{"actions": actions})
	res, err := esapi.IndicesUpdateAliasesRequest{
		Body: bytes.NewReader(body),
	}.Do(ctx, x.client)
	if err != nil {
		return x.unavailable("point alias", err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return x.unavailable(fmt.Sprintf("point alias: %s", res.Status()), nil)
	}
	return nil
}

func (x *Index) unavailable(op string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w: %w", op, ErrUnavailable, err)
	}
	return fmt.Errorf("%s: %w", op, ErrUnavailable)
}

// normalizeVarietyValues trims variety values and drops blanks so an empty
// selection never becomes an empty terms match.
func normalizeVarietyValues(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, v := range values {
		trimmed := strings.TrimSpace(v)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
