package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	sellerEntity "github.com/hishumi/backend/internal/commerce/seller/entity"
	sellerRepo "github.com/hishumi/backend/internal/commerce/seller/repository"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSellerRepo implements SellerRepository for unit tests.
type fakeSellerRepo struct {
	mu sync.Mutex

	// activeKeys maps store_image_url → userID.
	activeKeys map[string]uuid.UUID
	// claimedKeys tracks which keys are currently claimed.
	claimedKeys map[string]uuid.UUID

	claimCalls   int
	releaseCalls int

	// onAfterGetActiveKeys fires after the active-key snapshot is copied,
	// letting a test simulate a PATCH that commits after the snapshot (the
	// live claim must still reject the now-active key).
	onAfterGetActiveKeys func()

	// claimResult overrides the next ClaimStoreImageCleanup result.
	claimResult *bool
	claimErr    error
	releaseErr  error
}

func newFakeSellerRepo() *fakeSellerRepo {
	return &fakeSellerRepo{
		activeKeys:  make(map[string]uuid.UUID),
		claimedKeys: make(map[string]uuid.UUID),
	}
}

func (r *fakeSellerRepo) setActive(key string, userID uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.activeKeys[key] = userID
}

func (r *fakeSellerRepo) setClaimed(key string, userID uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.claimedKeys[key] = userID
}

func (r *fakeSellerRepo) isClaimed(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.claimedKeys[key]
	return ok
}

func (r *fakeSellerRepo) ClaimStoreImageCleanup(ctx context.Context, tx dbpkg.Tx, userID uuid.UUID, key string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.claimCalls++
	if r.claimErr != nil {
		return false, r.claimErr
	}
	if r.claimResult != nil {
		if *r.claimResult {
			r.claimedKeys[key] = userID
		}
		return *r.claimResult, nil
	}
	// Default: claim succeeds if key is not active and not already claimed.
	if _, isActive := r.activeKeys[key]; isActive {
		return false, nil
	}
	if _, isClaimed := r.claimedKeys[key]; isClaimed {
		return false, nil
	}
	r.claimedKeys[key] = userID
	return true, nil
}

func (r *fakeSellerRepo) ReleaseStoreImageCleanup(ctx context.Context, tx dbpkg.Tx, userID uuid.UUID, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.releaseCalls++
	if r.releaseErr != nil {
		return r.releaseErr
	}
	delete(r.claimedKeys, key)
	return nil
}

func (r *fakeSellerRepo) GetAllActiveStoreImageKeys(ctx context.Context, tx dbpkg.Tx) (map[string]uuid.UUID, error) {
	r.mu.Lock()
	result := make(map[string]uuid.UUID, len(r.activeKeys))
	for k, v := range r.activeKeys {
		result[k] = v
	}
	r.mu.Unlock()
	if r.onAfterGetActiveKeys != nil {
		r.onAfterGetActiveKeys()
	}
	return result, nil
}

func (r *fakeSellerRepo) GetClaimedStoreImageKeys(ctx context.Context, tx dbpkg.Tx) ([]sellerRepo.StoreImageClaim, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	claims := make([]sellerRepo.StoreImageClaim, 0, len(r.claimedKeys))
	for key, userID := range r.claimedKeys {
		claims = append(claims, sellerRepo.StoreImageClaim{
			UserID: userID,
			Key:    key,
		})
	}
	return claims, nil
}

// Unused SellerRepository methods.
func (r *fakeSellerRepo) InsertProfileTx(ctx context.Context, tx dbpkg.Tx, p *sellerEntity.SellerProfile) error {
	return nil
}
func (r *fakeSellerRepo) GetByUserID(ctx context.Context, tx dbpkg.Tx, userID uuid.UUID) (*sellerEntity.SellerProfile, error) {
	return nil, nil
}
func (r *fakeSellerRepo) GetByUserIDForUpdate(ctx context.Context, tx dbpkg.Tx, userID uuid.UUID) (*sellerEntity.SellerProfile, error) {
	return nil, nil
}
func (r *fakeSellerRepo) EnsureProfileExistsTx(ctx context.Context, tx dbpkg.Tx, userID uuid.UUID, storeName string) (*sellerEntity.SellerProfile, error) {
	return nil, nil
}
func (r *fakeSellerRepo) EnsureProfileExistsTxWithImage(ctx context.Context, tx dbpkg.Tx, userID uuid.UUID, storeName string, storeImageURL *string) (*sellerEntity.SellerProfile, error) {
	return nil, nil
}
func (r *fakeSellerRepo) UpdateSellerProfileTx(ctx context.Context, tx dbpkg.Tx, userID uuid.UUID, storeName *string, storeImageURL *string, expectedStoreImageVersion *int64) (*sellerEntity.SellerProfile, error) {
	return nil, nil
}
func (r *fakeSellerRepo) GetByIDForUpdate(ctx context.Context, tx dbpkg.Tx, id uuid.UUID) (*sellerEntity.SellerProfile, error) {
	return nil, nil
}
func (r *fakeSellerRepo) UpdateTierTx(ctx context.Context, tx dbpkg.Tx, id uuid.UUID, tier sellerEntity.Tier) error {
	return nil
}
func (r *fakeSellerRepo) UpsertReputationStateTx(ctx context.Context, tx dbpkg.Tx, state *sellerEntity.SellerReputationState) error {
	return nil
}
func (r *fakeSellerRepo) GetReputationStateForUpdate(ctx context.Context, tx dbpkg.Tx, sellerID uuid.UUID) (*sellerEntity.SellerReputationState, error) {
	return nil, nil
}
func (r *fakeSellerRepo) GetReputationState(ctx context.Context, tx dbpkg.Tx, sellerID uuid.UUID) (*sellerEntity.SellerReputationState, error) {
	return nil, nil
}

// fakeS3Server simulates S3 ListObjectsV2, DELETE, and HEAD endpoints.
type fakeS3Server struct {
	mu sync.Mutex
	// objects maps key → LastModified.
	objects map[string]time.Time
	// deleteFailures tracks keys where DELETE should fail.
	deleteFailures map[string]bool
	// headFailures tracks keys where HEAD should return an unexpected status.
	headFailures map[string]int
	// headLastModifiedOverride, when set for a key, is returned by HEAD
	// instead of the stored LastModified (simulates a re-upload that lands
	// after the worker's list snapshot).
	headLastModifiedOverride map[string]time.Time
	// onAfterList fires at the end of a ListObjectsV2 response, letting a test
	// mutate bucket state after the snapshot was taken.
	onAfterList func()
	// onBeforeDelete fires at the start of a DELETE, letting a test simulate a
	// concurrent writer (e.g. a PUT) landing just before the delete.
	onBeforeDelete func(key string)
	// listPages controls pagination: objects are returned in pages of pageSize.
	pageSize int
	// listCalls counts ListObjectsV2 invocations.
	listCalls int
}

func newFakeS3Server() *fakeS3Server {
	return &fakeS3Server{
		objects:                  make(map[string]time.Time),
		deleteFailures:           make(map[string]bool),
		headFailures:             make(map[string]int),
		headLastModifiedOverride: make(map[string]time.Time),
		pageSize:                 1000,
	}
}

func (s *fakeS3Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleRoot)
	return mux
}

func (s *fakeS3Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	// ListObjectsV2
	if query.Get("list-type") == "2" {
		s.handleList(w, r, query)
		if s.onAfterList != nil {
			s.onAfterList()
		}
		return
	}

	// DELETE
	if r.Method == "DELETE" {
		s.mu.Lock()
		defer s.mu.Unlock()
		key := strings.TrimPrefix(r.URL.Path, "/")
		if s.onBeforeDelete != nil {
			s.onBeforeDelete(key)
		}
		if s.deleteFailures[key] {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		lastModified, exists := s.objects[key]
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		// Enforce conditional delete like S3: If-Match must equal the current
		// object's ETag, else 412 and the object is left intact.
		if ifMatch := r.Header.Get("If-Match"); ifMatch != "" {
			if ifMatch != objectETag(key, lastModified) {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
		}
		delete(s.objects, key)
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// HEAD
	if r.Method == "HEAD" {
		s.mu.Lock()
		defer s.mu.Unlock()
		key := strings.TrimPrefix(r.URL.Path, "/")
		if status, ok := s.headFailures[key]; ok {
			w.WriteHeader(status)
			return
		}
		lastModified, exists := s.objects[key]
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if override, ok := s.headLastModifiedOverride[key]; ok {
			lastModified = override
		}
		w.Header().Set("Last-Modified", lastModified.UTC().Format(http.TimeFormat))
		w.Header().Set("ETag", objectETag(key, lastModified))
		w.WriteHeader(http.StatusOK)
		return
	}

	w.WriteHeader(http.StatusMethodNotAllowed)
}

// objectETag derives a deterministic ETag from a key and its Last-Modified, so
// replacing the object (new Last-Modified) changes the ETag.
func objectETag(key string, lastModified time.Time) string {
	sum := sha256.Sum256([]byte(key + "|" + lastModified.UTC().Format(time.RFC3339Nano)))
	return fmt.Sprintf("%q", hex.EncodeToString(sum[:]))
}

func (s *fakeS3Server) handleList(w http.ResponseWriter, r *http.Request, query map[string][]string) {
	s.mu.Lock()
	s.listCalls++
	defer s.mu.Unlock()

	prefix := ""
	if v, ok := query["prefix"]; ok && len(v) > 0 {
		prefix = v[0]
	}
	maxKeys := s.pageSize
	if v, ok := query["max-keys"]; ok && len(v) > 0 {
		fmt.Sscanf(v[0], "%d", &maxKeys)
	}
	continuationToken := ""
	if v, ok := query["continuation-token"]; ok && len(v) > 0 {
		continuationToken = v[0]
	}

	// Collect matching keys, sorted.
	var matching []S3Object
	for key, lastMod := range s.objects {
		if strings.HasPrefix(key, prefix) {
			matching = append(matching, S3Object{Key: key, LastModified: lastMod})
		}
	}
	// Sort by key for deterministic pagination.
	for i := 0; i < len(matching); i++ {
		for j := i + 1; j < len(matching); j++ {
			if matching[j].Key < matching[i].Key {
				matching[i], matching[j] = matching[j], matching[i]
			}
		}
	}

	// Apply continuation token (skip to offset).
	start := 0
	if continuationToken != "" {
		fmt.Sscanf(continuationToken, "%d", &start)
	}

	end := start + maxKeys
	if end > len(matching) {
		end = len(matching)
	}
	page := matching[start:end]

	isTruncated := end < len(matching)
	nextToken := ""
	if isTruncated {
		nextToken = fmt.Sprintf("%d", end)
	}

	// Build XML response.
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintf(w, `<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">`)
	fmt.Fprintf(w, `<IsTruncated>%t</IsTruncated>`, isTruncated)
	if nextToken != "" {
		fmt.Fprintf(w, `<NextContinuationToken>%s</NextContinuationToken>`, nextToken)
	}
	for _, obj := range page {
		fmt.Fprintf(w, `<Contents><Key>%s</Key><LastModified>%s</LastModified></Contents>`,
			obj.Key, obj.LastModified.UTC().Format(time.RFC3339))
	}
	fmt.Fprintf(w, `</ListBucketResult>`)
}

func (s *fakeS3Server) addObject(key string, lastModified time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = lastModified
}

func (s *fakeS3Server) hasObject(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.objects[key]
	return ok
}

func (s *fakeS3Server) setHeadLastModified(key string, t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.headLastModifiedOverride[key] = t
}

func (s *fakeS3Server) objectCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.objects)
}

func TestParseStorePhotoUserID(t *testing.T) {
	userID := uuid.New()
	key := "images/stores/" + userID.String() + ".jpg"

	parsed, ok := parseStorePhotoUserID(key)
	assert.True(t, ok)
	assert.Equal(t, userID, parsed)

	// Invalid keys.
	_, ok = parseStorePhotoUserID("images/stores/not-a-uuid.jpg")
	assert.False(t, ok)

	_, ok = parseStorePhotoUserID("images/stores/.jpg")
	assert.False(t, ok)

	_, ok = parseStorePhotoUserID("images/avatars/" + userID.String() + ".jpg")
	assert.False(t, ok)

	_, ok = parseStorePhotoUserID("images/stores/" + userID.String() + ".png")
	assert.False(t, ok)

	_, ok = parseStorePhotoUserID("")
	assert.False(t, ok)
}

func TestFakeS3Server_List(t *testing.T) {
	server := newFakeS3Server()
	old := time.Now().Add(-48 * time.Hour)
	server.addObject("images/stores/aaa.jpg", old)
	server.addObject("images/stores/bbb.jpg", old)
	server.addObject("images/avatars/ccc.jpg", old) // wrong prefix

	srv := httptest.NewServer(server.handler())
	defer srv.Close()

	// List with prefix.
	listURL := buildTestListURL(srv.URL, "images/stores/", 1000, "")
	objects, err := fetchList(listURL)
	require.NoError(t, err)
	assert.Len(t, objects, 2)
}

func TestFakeS3Server_Pagination(t *testing.T) {
	server := newFakeS3Server()
	server.pageSize = 2
	old := time.Now().Add(-48 * time.Hour)
	for i := 0; i < 5; i++ {
		key := fmt.Sprintf("images/stores/user%d.jpg", i)
		server.addObject(key, old)
	}

	srv := httptest.NewServer(server.handler())
	defer srv.Close()

	// Page 1.
	listURL := buildTestListURL(srv.URL, "images/stores/", 2, "")
	objects1, err := fetchList(listURL)
	require.NoError(t, err)
	assert.Len(t, objects1, 2)

	// Page 2 (continuation token).
	listURL2 := buildTestListURL(srv.URL, "images/stores/", 2, "2")
	objects2, err := fetchList(listURL2)
	require.NoError(t, err)
	assert.Len(t, objects2, 2)

	// Page 3.
	listURL3 := buildTestListURL(srv.URL, "images/stores/", 2, "4")
	objects3, err := fetchList(listURL3)
	require.NoError(t, err)
	assert.Len(t, objects3, 1)
}

func TestFakeS3Server_DeleteAndHead(t *testing.T) {
	server := newFakeS3Server()
	old := time.Now().Add(-48 * time.Hour)
	key := "images/stores/test-user.jpg"
	server.addObject(key, old)

	srv := httptest.NewServer(server.handler())
	defer srv.Close()

	// HEAD: exists.
	resp, err := http.Head(srv.URL + "/" + key)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// DELETE.
	req, _ := http.NewRequest("DELETE", srv.URL+"/"+key, nil)
	resp2, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, resp2.StatusCode)

	// HEAD after delete: gone.
	resp3, err := http.Head(srv.URL + "/" + key)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp3.StatusCode)
}

func TestFakeS3Server_DeleteFailure(t *testing.T) {
	server := newFakeS3Server()
	old := time.Now().Add(-48 * time.Hour)
	key := "images/stores/fail-user.jpg"
	server.addObject(key, old)
	server.deleteFailures[key] = true

	srv := httptest.NewServer(server.handler())
	defer srv.Close()

	req, _ := http.NewRequest("DELETE", srv.URL+"/"+key, nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)

	// Object still exists.
	assert.Equal(t, 1, server.objectCount())
}

// buildTestListURL constructs a list URL against the fake server.
func buildTestListURL(baseURL, prefix string, maxKeys int, continuationToken string) string {
	params := fmt.Sprintf("list-type=2&max-keys=%d&prefix=%s", maxKeys, prefix)
	if continuationToken != "" {
		params += "&continuation-token=" + continuationToken
	}
	return baseURL + "/?" + params
}

// fetchList fetches and parses a ListObjectsV2 XML response.
func fetchList(url string) ([]S3Object, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list returned %d", resp.StatusCode)
	}

	var result listObjectsV2Result
	if err := xml.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	var objects []S3Object
	for _, c := range result.Contents {
		lm, _ := time.Parse(time.RFC3339, c.LastModified)
		objects = append(objects, S3Object{Key: c.Key, LastModified: lm})
	}
	return objects, nil
}
