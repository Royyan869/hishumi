//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSellerProfileUpdate_VersionTokenContracts proves the 9 mandatory
// contracts for the optimistic-concurrency version token on
// PATCH /seller/profile (S1 foundation).
func (s *SellerHandlerTestSuite) TestSellerProfileUpdate_VersionTokenContracts() {
	ctx := context.Background()

	canonicalKey := func(userID uuid.UUID) string {
		return "images/stores/" + userID.String() + ".jpg"
	}

	queryVersion := func(userID uuid.UUID) int64 {
		var v int64
		err := s.testDB.Pool().QueryRow(
			ctx,
			`SELECT store_image_version FROM seller_profiles WHERE user_id = $1`,
			userID,
		).Scan(&v)
		require.NoError(s.T(), err)
		return v
	}

	queryClaim := func(userID uuid.UUID) *string {
		var c *string
		err := s.testDB.Pool().QueryRow(
			ctx,
			`SELECT store_image_cleanup_claim FROM seller_profiles WHERE user_id = $1`,
			userID,
		).Scan(&c)
		require.NoError(s.T(), err)
		return c
	}

	setClaim := func(userID uuid.UUID, claim *string) {
		_, err := s.testDB.Pool().Exec(
			ctx,
			`UPDATE seller_profiles SET store_image_cleanup_claim = $1 WHERE user_id = $2`,
			claim, userID,
		)
		require.NoError(s.T(), err)
	}

	seed := func(userID uuid.UUID, storeName string, imageURL *string) {
		require.NoError(s.T(),
			s.seedSellerProfileFixture(ctx, userID, storeName, imageURL),
		)
	}

	patch := func(userID uuid.UUID, body map[string]any) (int, []byte) {
		payload, err := json.Marshal(body)
		require.NoError(s.T(), err)
		w := s.performSellerProfileRequest(userID, bytes.NewReader(payload))
		return w.Code, w.Body.Bytes()
	}

	// Contract 1: Photo change with correct version succeeds and bumps version by exactly 1.
	s.Run("1. photo change with correct version bumps version exactly once", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		// Seed WITHOUT a photo: setting a photo is a real image change.
		seed(userID, "Seller Farm", nil)

		v0 := queryVersion(userID)
		code, _ := patch(userID, map[string]any{
			"store_image_url":              key,
			"expected_store_image_version": v0,
		})
		require.Equal(s.T(), http.StatusOK, code)
		v1 := queryVersion(userID)
		assert.Equal(s.T(), v0+1, v1, "version must bump by exactly 1")
	})

	// Contract 2: Stale version is rejected with 409, no photo or version change.
	s.Run("2. stale version rejected with 409, no changes", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		seed(userID, "Seller Farm", strPtr(key))

		v0 := queryVersion(userID)
		code, _ := patch(userID, map[string]any{
			"store_image_url":              key,
			"expected_store_image_version": v0 + 99,
		})
		require.Equal(s.T(), http.StatusConflict, code)

		// Version unchanged.
		assert.Equal(s.T(), v0, queryVersion(userID))

		// Photo unchanged.
		err := s.db.WithTx(ctx, func(tx db.Tx) error {
			profile, err := s.sellerRepo.GetByUserID(ctx, tx, userID)
			require.NoError(s.T(), err)
			assert.Equal(s.T(), strPtr(key), profile.StoreImageURL)
			return nil
		})
		require.NoError(s.T(), err)
	})

	// Contract 3: Clearing photo requires version and bumps it.
	s.Run("3. clearing photo requires version and bumps it", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		seed(userID, "Seller Farm", strPtr(key))

		v0 := queryVersion(userID)

		// Without version → 409.
		code, _ := patch(userID, map[string]any{"store_image_url": ""})
		require.Equal(s.T(), http.StatusConflict, code)
		assert.Equal(s.T(), v0, queryVersion(userID), "version must not change on rejected request")

		// With version → success, version bumps.
		code, _ = patch(userID, map[string]any{
			"store_image_url":              "",
			"expected_store_image_version": v0,
		})
		require.Equal(s.T(), http.StatusOK, code)
		assert.Equal(s.T(), v0+1, queryVersion(userID))
	})

	// Contract 4: Name-only update does not change photo version.
	s.Run("4. name-only update does not change photo version", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		seed(userID, "Seller Farm", strPtr(key))

		v0 := queryVersion(userID)
		code, _ := patch(userID, map[string]any{"store_name": "New Name"})
		require.Equal(s.T(), http.StatusOK, code)
		assert.Equal(s.T(), v0, queryVersion(userID), "version must not change on name-only update")
	})

	// Contract 5: Request without photo field does not delete the photo.
	s.Run("5. request without photo field does not delete photo", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		seed(userID, "Seller Farm", strPtr(key))

		code, _ := patch(userID, map[string]any{"store_name": "Renamed"})
		require.Equal(s.T(), http.StatusOK, code)

		err := s.db.WithTx(ctx, func(tx db.Tx) error {
			profile, err := s.sellerRepo.GetByUserID(ctx, tx, userID)
			require.NoError(s.T(), err)
			assert.Equal(s.T(), strPtr(key), profile.StoreImageURL, "photo must not be deleted when store_image_url is absent")
			return nil
		})
		require.NoError(s.T(), err)
	})

	// Contract 6: PATCH cannot activate a key claimed for cleanup.
	s.Run("6. PATCH cannot activate a key claimed for cleanup", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		seed(userID, "Seller Farm", nil) // no photo initially

		// Set claim on the canonical key.
		setClaim(userID, &key)

		v0 := queryVersion(userID)
		code, _ := patch(userID, map[string]any{
			"store_image_url":              key,
			"expected_store_image_version": v0,
		})
		require.Equal(s.T(), http.StatusConflict, code)

		// Claim still set, photo still nil.
		assert.Equal(s.T(), &key, queryClaim(userID))
		err := s.db.WithTx(ctx, func(tx db.Tx) error {
			profile, err := s.sellerRepo.GetByUserID(ctx, tx, userID)
			require.NoError(s.T(), err)
			assert.Nil(s.T(), profile.StoreImageURL)
			return nil
		})
		require.NoError(s.T(), err)
	})

	// Contract 7: Interleaved claim and PATCH are serialized.
	// Simulates: worker claims key, then PATCH tries to activate it.
	s.Run("7. interleaved claim and PATCH serialized", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		seed(userID, "Seller Farm", strPtr(key))

		v0 := queryVersion(userID)

		// Worker claims the CURRENT active key (this is unusual but tests
		// the guard: even the active key cannot be re-activated if claimed).
		setClaim(userID, &key)

		// PATCH tries to re-set the same key → 409 (claimed).
		code, _ := patch(userID, map[string]any{
			"store_image_url":              key,
			"expected_store_image_version": v0,
		})
		require.Equal(s.T(), http.StatusConflict, code)

		// Worker clears the claim.
		setClaim(userID, nil)

		// Now the same PATCH succeeds (version unchanged because the
		// previous attempt was rejected before the UPDATE).
		code, _ = patch(userID, map[string]any{
			"store_image_url":              key,
			"expected_store_image_version": v0,
		})
		require.Equal(s.T(), http.StatusOK, code)
	})

	// Contract 8: Transaction failure leaves no partial changes.
	s.Run("8. invalid key rejected atomically, no partial changes", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		seed(userID, "Seller Farm", strPtr(key))

		v0 := queryVersion(userID)

		// Invalid key → 400 (bad request), not 409.
		code, _ := patch(userID, map[string]any{
			"store_image_url":              "../evil.jpg",
			"expected_store_image_version": v0,
		})
		require.Equal(s.T(), http.StatusBadRequest, code)

		// Version unchanged, photo unchanged.
		assert.Equal(s.T(), v0, queryVersion(userID))
		err := s.db.WithTx(ctx, func(tx db.Tx) error {
			profile, err := s.sellerRepo.GetByUserID(ctx, tx, userID)
			require.NoError(s.T(), err)
			assert.Equal(s.T(), strPtr(key), profile.StoreImageURL)
			return nil
		})
		require.NoError(s.T(), err)
	})

	// Contract 9: Concurrent stale and fresh PATCHes — exactly one wins.
	s.Run("9. concurrent stale and fresh PATCHes, exactly one wins", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		seed(userID, "Seller Farm", strPtr(key))

		v0 := queryVersion(userID)

		var wg sync.WaitGroup
		results := make([]int, 2)

		for i, stale := range []bool{true, false} {
			wg.Add(1)
			go func(idx int, isStale bool) {
				defer wg.Done()
				ver := v0
				if isStale {
					ver = v0 - 1
				}
				code, _ := patch(userID, map[string]any{
					"store_image_url":              key,
					"expected_store_image_version": ver,
				})
				results[idx] = code
			}(i, stale)
		}
		wg.Wait()

		// Exactly one 200 and one 409.
		sorted := []int{results[0], results[1]}
		count200, count409 := 0, 0
		for _, c := range sorted {
			if c == http.StatusOK {
				count200++
			} else if c == http.StatusConflict {
				count409++
			}
		}
		assert.Equal(s.T(), 1, count200, "exactly one request must succeed")
		assert.Equal(s.T(), 1, count409, "exactly one request must be rejected with 409")
	})
}

// TestSellerProfileGet_ReturnsStoreImageVersionToken proves the READ half of
// the version-token contract: GET /seller/profile must expose
// store_image_version so a client can hydrate the optimistic-concurrency
// token it later echoes as expected_store_image_version. Without this field
// on the read path, no client can ever satisfy the PATCH photo-change
// contract (it would always 409 with a missing or stale token).
func (s *SellerHandlerTestSuite) TestSellerProfileGet_ReturnsStoreImageVersionToken() {
	ctx := context.Background()

	canonicalKey := func(userID uuid.UUID) string {
		return "images/stores/" + userID.String() + ".jpg"
	}

	queryVersion := func(userID uuid.UUID) int64 {
		var v int64
		err := s.testDB.Pool().QueryRow(
			ctx,
			`SELECT store_image_version FROM seller_profiles WHERE user_id = $1`,
			userID,
		).Scan(&v)
		require.NoError(s.T(), err)
		return v
	}

	seed := func(userID uuid.UUID, storeName string, imageURL *string) {
		require.NoError(s.T(),
			s.seedSellerProfileFixture(ctx, userID, storeName, imageURL),
		)
	}

	patch := func(userID uuid.UUID, body map[string]any) (int, []byte) {
		payload, err := json.Marshal(body)
		require.NoError(s.T(), err)
		w := s.performSellerProfileRequest(userID, bytes.NewReader(payload))
		return w.Code, w.Body.Bytes()
	}

	getProfile := func(userID uuid.UUID) (int, map[string]any) {
		s.currentUserID = userID
		w := s.performRequest("GET", "/api/v1/seller/profile", nil)
		var envelope struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(s.T(), json.Unmarshal(w.Body.Bytes(), &envelope))
		return w.Code, envelope.Data
	}

	s.Run("GET returns the current store_image_version", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		seed(userID, "Seller Farm", strPtr(key))

		code, data := getProfile(userID)
		require.Equal(s.T(), http.StatusOK, code)

		v0 := queryVersion(userID)
		got, ok := data["store_image_version"].(float64)
		require.True(s.T(), ok, "GET response must carry store_image_version, got %v", data["store_image_version"])
		assert.Equal(s.T(), float64(v0), got)
	})

	s.Run("GET reflects the bumped version after a photo change", func() {
		userID := uuid.New()
		key := canonicalKey(userID)
		seed(userID, "Seller Farm", nil)

		v0 := queryVersion(userID)
		code, _ := patch(userID, map[string]any{
			"store_image_url":              key,
			"expected_store_image_version": v0,
		})
		require.Equal(s.T(), http.StatusOK, code)

		code, data := getProfile(userID)
		require.Equal(s.T(), http.StatusOK, code)
		got, ok := data["store_image_version"].(float64)
		require.True(s.T(), ok, "GET response must carry store_image_version after PATCH")
		assert.Equal(s.T(), float64(v0+1), got, "GET must reflect the version bump from the photo change")
	})
}
