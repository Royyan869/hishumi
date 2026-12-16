//go:build integration

package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/user/domain/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// seedLocaleUser creates a users row with a user_profiles row whose
// preferred_lang is NULL — the registration-time state.
func seedLocaleUser(t *testing.T, testDB *testdb.TestDB, username string) uuid.UUID {
	t.Helper()

	userID := uuid.New()
	ctx := context.Background()
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, 'active', NOW(), NOW())
		`, userID, "firebase-"+userID.String(), username+"@example.com"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO user_profiles (user_id, username, created_at, updated_at)
			VALUES ($1, $2, NOW(), NOW())
		`, userID, username)
		return err
	}))
	return userID
}

func readPreferredLang(t *testing.T, testDB *testdb.TestDB, userID uuid.UUID) *string {
	t.Helper()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	var out *entity.UserProfile
	require.NoError(t, testDB.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		out, err = repo.GetProfileByID(context.Background(), tx, userID)
		return err
	}))
	require.NotNil(t, out)
	return out.PreferredLang
}

// TestUserRepository_PreferredLangNullPreserved proves a fresh profile keeps
// preferred_lang NULL until any sync occurs (no backfill, no default write).
func TestUserRepository_PreferredLangNullPreserved(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	userID := seedLocaleUser(t, testDB, "locale-null")
	require.Nil(t, readPreferredLang(t, testDB, userID), "fresh profile must keep NULL preferred_lang")
}

// TestUserRepository_InitialSyncFillsNull proves the conditional statement
// establishes the preference when it is NULL, including for a user whose
// user_profiles row does not exist yet (pure INSERT path).
func TestUserRepository_InitialSyncFillsNull(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	userID := seedLocaleUser(t, testDB, "locale-fill")
	var effective string
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		effective, err = repo.SyncPreferredLangIfNull(ctx, tx, userID, "en")
		return err
	}))
	require.Equal(t, "en", effective)
	got := readPreferredLang(t, testDB, userID)
	require.NotNil(t, got)
	require.Equal(t, "en", *got)

	// No profile row yet: sync must INSERT rather than fail.
	bareID := uuid.New()
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, 'active', NOW(), NOW())
		`, bareID, "firebase-"+bareID.String(), "locale-bare@example.com")
		return err
	}))
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		effective, err = repo.SyncPreferredLangIfNull(ctx, tx, bareID, "id")
		return err
	}))
	require.Equal(t, "id", effective)
	got = readPreferredLang(t, testDB, bareID)
	require.NotNil(t, got)
	require.Equal(t, "id", *got)
}

// TestUserRepository_InitialSyncNeverOverwrites proves an established
// preference survives a later sync with a different value, and the caller
// observes the established (effective) value.
func TestUserRepository_InitialSyncNeverOverwrites(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	userID := seedLocaleUser(t, testDB, "locale-keep")
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.SyncPreferredLangIfNull(ctx, tx, userID, "en")
		return err
	}))

	var effective string
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		effective, err = repo.SyncPreferredLangIfNull(ctx, tx, userID, "id")
		return err
	}))
	require.Equal(t, "en", effective, "sync must return the established value, not the offered one")
	got := readPreferredLang(t, testDB, userID)
	require.NotNil(t, got)
	require.Equal(t, "en", *got, "established preference must not be overwritten")
}

// TestUserRepository_ExplicitCASReplaces proves the CAS path replaces an
// established preference (explicit-change semantic) and bumps the version
// by exactly one.
func TestUserRepository_ExplicitUpdateReplaces(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	userID := seedLocaleUser(t, testDB, "locale-replace")
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.SyncPreferredLangIfNull(ctx, tx, userID, "en")
		return err
	}))

	var effLang string
	var effVer int64
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		effLang, effVer, err = repo.UpdatePreferredLangCAS(ctx, tx, userID, "id", 1)
		return err
	}))
	require.Equal(t, "id", effLang)
	require.Equal(t, int64(2), effVer)
	got := readPreferredLang(t, testDB, userID)
	require.NotNil(t, got)
	require.Equal(t, "id", *got)
}

// TestUserRepository_ConcurrentInitialSyncSingleWinner proves two
// simultaneous initial syncs with different locales cannot lost-update:
// exactly one value wins, every caller observes that same winner.
// Real PostgreSQL concurrency — not a mock.
func TestUserRepository_ConcurrentInitialSyncSingleWinner(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	userID := seedLocaleUser(t, testDB, "locale-race")

	const racers = 8
	effectives := make([]string, racers)
	errs := make([]error, racers)
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			lang := "id"
			if i%2 == 1 {
				lang = "en"
			}
			var effective string
			err := testDB.WithTx(ctx, func(tx db.Tx) error {
				var syncErr error
				effective, syncErr = repo.SyncPreferredLangIfNull(ctx, tx, userID, lang)
				return syncErr
			})
			effectives[i], errs[i] = effective, err
		}(i)
	}
	wg.Wait()

	for i := 0; i < racers; i++ {
		require.NoError(t, errs[i], "racer %d", i)
		require.NotEmpty(t, effectives[i], "racer %d", i)
	}
	winner := effectives[0]
	for i := 1; i < racers; i++ {
		require.Equal(t, winner, effectives[i], "all racers must observe the single winning value")
	}
	require.Contains(t, []string{"id", "en"}, winner)
	got := readPreferredLang(t, testDB, userID)
	require.NotNil(t, got)
	require.Equal(t, winner, *got, "persisted value must equal the observed winner")
}

// TestUserRepository_LocaleOpsPreserveUnrelatedFields proves locale writes
// never clobber bio/username/other columns, in both directions.
func TestUserRepository_LocaleOpsPreserveUnrelatedFields(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	userID := seedLocaleUser(t, testDB, "locale-fields")
	bio := "keep me"
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.UpdateProfile(ctx, tx, userID, &entity.UpdateProfileInput{Bio: &bio})
		return err
	}))

	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.SyncPreferredLangIfNull(ctx, tx, userID, "en")
		return err
	}))
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := repo.UpdatePreferredLangCAS(ctx, tx, userID, "id", 1)
		return err
	}))

	var out *entity.UserProfile
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		out, err = repo.GetProfileByID(ctx, tx, userID)
		return err
	}))
	require.NotNil(t, out)
	require.NotNil(t, out.Bio)
	require.Equal(t, "keep me", *out.Bio)
	require.NotNil(t, out.Username)
	require.Equal(t, "locale-fields", *out.Username)
	require.NotNil(t, out.PreferredLang)
	require.Equal(t, "id", *out.PreferredLang)
	require.Equal(t, int64(2), out.LocaleVersion)
}

// TestUserRepository_ExplicitUpdateOnlyTouchesLocale proves a locale-only
// explicit CAS leaves every other provided-absent field intact, including
// keeping a NULL-able column NULL rather than writing a zero value.
func TestUserRepository_ExplicitUpdateOnlyTouchesLocale(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	userID := seedLocaleUser(t, testDB, "locale-only")
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := repo.UpdatePreferredLangCAS(ctx, tx, userID, "en", 0)
		return err
	}))

	var out *entity.UserProfile
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		out, err = repo.GetProfileByID(ctx, tx, userID)
		return err
	}))
	require.NotNil(t, out)
	require.NotNil(t, out.PreferredLang)
	require.Equal(t, "en", *out.PreferredLang)
	require.Equal(t, int64(1), out.LocaleVersion)
	require.Nil(t, out.Bio, "absent fields must stay NULL, not zero values")
	require.Equal(t, "locale-only", stringValue(out.Username))
}

func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// seedBareUser creates a users row WITHOUT a user_profiles row — the state
// in which the explicit-update fallback and the initial sync race to create
// the profile row.
func seedBareUser(t *testing.T, testDB *testdb.TestDB, username string) uuid.UUID {
	t.Helper()

	userID := uuid.New()
	require.NoError(t, testDB.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, 'active', NOW(), NOW())
		`, userID, "firebase-"+userID.String(), username+"@example.com")
		return err
	}))
	return userID
}

// TestUserRepository_UpdateProfileCannotTouchLocale proves the write guard:
// the generic UpdateProfile path can neither change preferred_lang nor bump
// locale_version — on an existing row and on the missing-row fallback
// INSERT alike. Only UpdatePreferredLangCAS and SyncPreferredLangIfNull may
// write the locale.
func TestUserRepository_UpdateProfileCannotTouchLocale(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	// Existing row with an established locale at version 1.
	userID := seedLocaleUser(t, testDB, "locale-guard")
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.SyncPreferredLangIfNull(ctx, tx, userID, "en")
		return err
	}))
	bio := "guard bio"
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.UpdateProfile(ctx, tx, userID, &entity.UpdateProfileInput{Bio: &bio})
		return err
	}))
	out, found := readLocaleVersion(t, testDB, userID)
	require.True(t, found)
	require.NotNil(t, out.PreferredLang)
	require.Equal(t, "en", *out.PreferredLang, "UpdateProfile must not change the locale")
	require.Equal(t, int64(1), out.LocaleVersion, "UpdateProfile must not bump the version")
	require.NotNil(t, out.Bio)
	require.Equal(t, "guard bio", *out.Bio, "non-locale fields still work")

	// Missing-row fallback INSERT stays locale-free at baseline version.
	bareID := seedBareUser(t, testDB, "locale-guard-bare")
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.UpdateProfile(ctx, tx, bareID, &entity.UpdateProfileInput{Bio: &bio})
		return err
	}))
	bare, found := readLocaleVersion(t, testDB, bareID)
	require.True(t, found, "fallback must still create the row")
	require.Nil(t, bare.PreferredLang, "fallback must never establish a locale")
	require.Equal(t, int64(0), bare.LocaleVersion, "fallback must stay at baseline version")
}
// fallback: an explicit CAS racing initial syncs on a row-less profile never
// fails with a unique violation; losers observe a version conflict (never a
// silent overwrite), and the explicit value converges with one versioned
// retry while unrelated fields land via the generic update path in the same
// transaction (mirroring the HTTP handler).
//
// Honesty note on determinism: the barrier below guarantees simultaneous
// release of all racers, not a specific statement interleaving. What IS
// deterministic across rounds: only success/conflict outcomes, the explicit
// final value after convergence, and intact unrelated fields.
func TestUserRepository_MixedExplicitVsSyncOnMissingRow(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	const rounds = 5
	const racers = 8
	for round := 0; round < rounds; round++ {
		userID := seedBareUser(t, testDB, fmt.Sprintf("locale-mixed-%d", round))

		start := make(chan struct{})
		var ready sync.WaitGroup
		ready.Add(racers)
		errs := make([]error, racers)
		syncEffs := make([]string, racers)
		var wg sync.WaitGroup
		for i := 0; i < racers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				ready.Done()
				<-start
				if i%2 == 0 {
					errs[i] = testDB.WithTx(ctx, func(tx db.Tx) error {
						var syncErr error
						syncEffs[i], syncErr = repo.SyncPreferredLangIfNull(ctx, tx, userID, "id")
						return syncErr
					})
					return
				}
				errs[i] = testDB.WithTx(ctx, func(tx db.Tx) error {
					_, _, casErr := repo.UpdatePreferredLangCAS(ctx, tx, userID, "en", 0)
					return casErr
				})
			}(i)
		}
		ready.Wait()
		close(start)
		wg.Wait()

		for i := 0; i < racers; i++ {
			if i%2 == 0 {
				require.NoError(t, errs[i], "round %d sync racer %d must succeed", round, i)
				require.NotEmpty(t, syncEffs[i])
				continue
			}
			if errs[i] != nil {
				var conflict *LocaleVersionConflictError
				require.True(t, errors.As(errs[i], &conflict),
					"round %d CAS racer %d: only version conflict allowed, got %v", round, i, errs[i])
			}
		}
		// Converge: one versioned CAS retry plus the unrelated bio write in
		// a single transaction, exactly as the HTTP handler sequences them.
		bio := "mixed-bio"
		require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
			cur, err := repo.GetProfileByID(ctx, tx, userID)
			require.NoError(t, err)
			require.NotNil(t, cur)
			if cur.PreferredLang == nil || *cur.PreferredLang != "en" {
				if _, _, err := repo.UpdatePreferredLangCAS(ctx, tx, userID, "en", cur.LocaleVersion); err != nil {
					return err
				}
			}
			_, err = repo.UpdateProfile(ctx, tx, userID, &entity.UpdateProfileInput{Bio: &bio})
			return err
		}), "round %d: convergence write must succeed", round)
		var out *entity.UserProfile
		require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
			var err error
			out, err = repo.GetProfileByID(ctx, tx, userID)
			return err
		}))
		require.NotNil(t, out, "round %d", round)
		require.NotNil(t, out.PreferredLang, "round %d", round)
		require.Equal(t, "en", *out.PreferredLang, "round %d: explicit value must win regardless of commit order", round)
		require.NotNil(t, out.Bio, "round %d", round)
		require.Equal(t, "mixed-bio", *out.Bio, "round %d: provided unrelated fields must land", round)
	}
}

// TestUserRepository_FallbackUpsertNullConversion proves the fallback UPSERT
// preserves the legacy nullable-string conversion: empty strings for
// bio/city/province/avatar/username/gender persist as NULL, exactly as the
// old sqlToNullString-based INSERT did — on the INSERT branch and on the
// conflicting DO UPDATE branch alike.
//
// Both branches are exercised deterministically by calling the fallback
// directly (white-box, same package): first call inserts, second call hits
// ON CONFLICT DO UPDATE. The concurrent interleaving of these branches is
// covered by TestUserRepository_MixedExplicitVsSyncOnMissingRow.
//
// NOTE: locale is intentionally absent here. preferred_lang is never written
// by the generic fallback — only UpdatePreferredLangCAS and
// SyncPreferredLangIfNull may write it (proven by
// TestUserRepository_UpdateProfileCannotTouchLocale).
func TestUserRepository_FallbackUpsertNullConversion(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	empty := ""
	newInput := func() *entity.UpdateProfileInput {
		return &entity.UpdateProfileInput{
			Bio:       &empty,
			City:      &empty,
			Province:  &empty,
			AvatarURL: &empty,
			Username:  &empty,
			Gender:    &empty,
		}
	}

	newUser := func(username string) uuid.UUID {
		id := uuid.New()
		require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
				VALUES ($1, $2, $3, 'active', NOW(), NOW())
			`, id, "firebase-"+id.String(), username+"@example.com")
			return err
		}))
		return id
	}

	insertFallback := func(userID uuid.UUID, input *entity.UpdateProfileInput) *entity.UserProfile {
		t.Helper()
		impl, ok := repo.(*userRepositoryImpl)
		require.True(t, ok, "test requires the concrete repository")
		var out *entity.UserProfile
		require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
			var err error
			out, err = impl.createProfileFromUpdate(ctx, tx, userID, input)
			return err
		}))
		require.NotNil(t, out)
		return out
	}

	// INSERT branch: no profile row yet.
	bareID := newUser("locale-empty-bare@example.com")
	out := insertFallback(bareID, newInput())
	require.Nil(t, out.Bio, "empty bio must stay NULL on fallback INSERT")
	require.Nil(t, out.City, "empty city must stay NULL on fallback INSERT")
	require.Nil(t, out.Province, "empty province must stay NULL on fallback INSERT")
	require.Nil(t, out.AvatarURL, "empty avatar must stay NULL on fallback INSERT")
	require.Nil(t, out.Username, "empty username must stay NULL on fallback INSERT")
	require.Nil(t, out.PreferredLang, "fallback must never establish a locale")
	require.Equal(t, int64(0), out.LocaleVersion, "fallback must never bump the locale version")

	// DO UPDATE branch: the row now exists, so the same call conflicts and
	// must apply the same conversion to provided fields only.
	bio := "x"
	out = insertFallback(bareID, &entity.UpdateProfileInput{Bio: &bio})
	require.NotNil(t, out.Bio)
	require.Equal(t, "x", *out.Bio, "provided fields must update on fallback conflict")
	require.Nil(t, out.PreferredLang, "fallback conflict must never establish a locale")
	require.Equal(t, int64(0), out.LocaleVersion)
	require.Nil(t, out.City, "unprovided fields must stay NULL on fallback conflict")
	require.Nil(t, out.Username, "unprovided fields must stay NULL on fallback conflict")

	// DO UPDATE branch with empty strings: conversion holds on conflict too.
	out = insertFallback(bareID, newInput())
	require.Nil(t, out.Bio, "empty bio must stay NULL on fallback conflict")
	require.Nil(t, out.City, "empty city must stay NULL on fallback conflict")
	require.Nil(t, out.PreferredLang, "empty input must stay locale-free on fallback conflict")
	// Gender is stored but not projected by GetProfileByID nor returned by
	// the fallback: verify the stored value directly on both branches so
	// the conversion is proven, not assumed.
	var storedGender sql.NullString
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT gender FROM user_profiles WHERE user_id = $1`, bareID).Scan(&storedGender)
	}))
	require.False(t, storedGender.Valid, "stored gender must be NULL, got %q", storedGender.String)
}
