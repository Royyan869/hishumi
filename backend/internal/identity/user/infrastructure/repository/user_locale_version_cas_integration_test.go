//go:build integration

package repository

import (
	"context"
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

// Locale CAS tests. Reuses seedLocaleUser / seedBareUser / readPreferredLang
// from user_preferred_lang_integration_test.go (same package).

func readLocaleVersion(t *testing.T, testDB *testdb.TestDB, userID uuid.UUID) (*entity.UserProfile, bool) {
	t.Helper()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	var out *entity.UserProfile
	require.NoError(t, testDB.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		out, err = repo.GetProfileByID(context.Background(), tx, userID)
		return err
	}))
	if out == nil {
		return nil, false
	}
	return out, true
}

// seedEstablishedV0User creates a users row with a profile whose
// preferred_lang is already set while locale_version stays at the DEFAULT 0
// — the pre-CAS legacy shape (version 0 is the baseline, not NULL).
func seedEstablishedV0User(t *testing.T, testDB *testdb.TestDB, username, lang string) uuid.UUID {
	t.Helper()

	userID := uuid.New()
	require.NoError(t, testDB.WithTx(context.Background(), func(tx db.Tx) error {
		if _, err := tx.Exec(context.Background(), `
			INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, 'active', NOW(), NOW())
		`, userID, "firebase-"+userID.String(), username+"@example.com"); err != nil {
			return err
		}
		_, err := tx.Exec(context.Background(), `
			INSERT INTO user_profiles (user_id, username, preferred_lang, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), NOW())
		`, userID, username, lang)
		return err
	}))
	return userID
}

func casLocale(t *testing.T, testDB *testdb.TestDB, userID uuid.UUID, lang string, expected int64) (string, int64, error) {
	t.Helper()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	var effLang string
	var effVer int64
	err := testDB.WithTx(context.Background(), func(tx db.Tx) error {
		var casErr error
		effLang, effVer, casErr = repo.UpdatePreferredLangCAS(context.Background(), tx, userID, lang, expected)
		return casErr
	})
	return effLang, effVer, err
}

func requireConflict(t *testing.T, err error, wantLang *string, wantVersion int64) {
	t.Helper()
	require.Error(t, err, "stale expected version must conflict")

	var conflict *LocaleVersionConflictError
	require.True(t, errors.As(err, &conflict), "conflict must be *LocaleVersionConflictError, got %T: %v", err, err)
	require.Equal(t, wantVersion, conflict.CurrentVersion)
	if wantLang == nil {
		require.Nil(t, conflict.CurrentLang)
	} else {
		require.NotNil(t, conflict.CurrentLang)
		require.Equal(t, *wantLang, *conflict.CurrentLang)
	}
	// A CAS conflict is an application-level rejection, never a serialization
	// failure: WithTx must not retry it as a transient database error.
	require.False(t, db.IsRetryable(err), "conflict must not be classified retryable")
}

// T1: existing NULL at version 0 → CAS fills the locale, version 0 → 1.
func TestLocaleCAS_FillsNullAtVersionZero(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	userID := seedLocaleUser(t, testDB, "locale-cas-fill")

	effLang, effVer, err := casLocale(t, testDB, userID, "en", 0)
	require.NoError(t, err)
	require.Equal(t, "en", effLang)
	require.Equal(t, int64(1), effVer)

	out, found := readLocaleVersion(t, testDB, userID)
	require.True(t, found)
	require.NotNil(t, out.PreferredLang)
	require.Equal(t, "en", *out.PreferredLang)
	require.Equal(t, int64(1), out.LocaleVersion)
}

// T2: established legacy row (lang set, version still 0) → CAS with
// expected 0 succeeds; version 0 is the baseline, not "no establishment".
func TestLocaleCAS_EstablishedV0AcceptsExpectedZero(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	userID := seedEstablishedV0User(t, testDB, "locale-cas-legacy", "en")
	out, found := readLocaleVersion(t, testDB, userID)
	require.True(t, found)
	require.Equal(t, int64(0), out.LocaleVersion, "legacy row starts at baseline 0")

	effLang, effVer, err := casLocale(t, testDB, userID, "id", 0)
	require.NoError(t, err)
	require.Equal(t, "id", effLang)
	require.Equal(t, int64(1), effVer)
}

// T3: same-value CAS → success without a version bump (idempotent).
func TestLocaleCAS_SameValueNoBump(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	userID := seedEstablishedV0User(t, testDB, "locale-cas-same", "en")

	effLang, effVer, err := casLocale(t, testDB, userID, "en", 0)
	require.NoError(t, err)
	require.Equal(t, "en", effLang)
	require.Equal(t, int64(0), effVer, "idempotent write must not bump the version")

	out, found := readLocaleVersion(t, testDB, userID)
	require.True(t, found)
	require.Equal(t, int64(0), out.LocaleVersion)
}

// T4: stale expected version → conflict, no data change.
func TestLocaleCAS_StaleExpectedConflicts(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	userID := seedLocaleUser(t, testDB, "locale-cas-stale")
	_, ver, err := casLocale(t, testDB, userID, "en", 0)
	require.NoError(t, err)
	require.Equal(t, int64(1), ver)

	en := "en"
	_, _, err = casLocale(t, testDB, userID, "id", 0)
	requireConflict(t, err, &en, 1)

	out, found := readLocaleVersion(t, testDB, userID)
	require.True(t, found)
	require.Equal(t, "en", *out.PreferredLang, "conflict must not change the language")
	require.Equal(t, int64(1), out.LocaleVersion, "conflict must not change the version")
}

// T5: missing profile + expected 0 → creates the row at version 1.
func TestLocaleCAS_MissingRowExpectedZeroCreates(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	userID := uuid.New()
	require.NoError(t, testDB.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, 'active', NOW(), NOW())
		`, userID, "firebase-"+userID.String(), "locale-cas-bare@example.com")
		return err
	}))

	effLang, effVer, err := casLocale(t, testDB, userID, "id", 0)
	require.NoError(t, err)
	require.Equal(t, "id", effLang)
	require.Equal(t, int64(1), effVer)

	_ = repo
	out, found := readLocaleVersion(t, testDB, userID)
	require.True(t, found, "CAS must create the missing row")
	require.Equal(t, "id", *out.PreferredLang)
	require.Equal(t, int64(1), out.LocaleVersion)
}

// T6: missing profile + expected non-zero → conflict, row stays missing.
func TestLocaleCAS_MissingRowExpectedNonZeroConflicts(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	userID := seedBareUser(t, testDB, "locale-cas-bare-conflict")

	_, _, err := casLocale(t, testDB, userID, "en", 5)
	requireConflict(t, err, nil, 0)

	_, found := readLocaleVersion(t, testDB, userID)
	require.False(t, found, "conflict must not create a row")
}

// T7: missing row, 8 concurrent CAS with expected 0 → exactly one winner,
// no unique-violation leak, winner at version 1.
func TestLocaleCAS_MissingRowConcurrentExactlyOneWinner(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()
	userID := seedBareUser(t, testDB, "locale-cas-race-missing")

	const racers = 8
	type outcome struct {
		lang string
		ver  int64
		err  error
	}
	outcomes := make([]outcome, racers)
	start := make(chan struct{})
	var ready sync.WaitGroup
	ready.Add(racers)
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ready.Done()
			<-start
			lang := "id"
			if i%2 == 1 {
				lang = "en"
			}
			var o outcome
			casErr := testDB.WithTx(ctx, func(tx db.Tx) error {
				var inner error
				o.lang, o.ver, inner = repo.UpdatePreferredLangCAS(ctx, tx, userID, lang, 0)
				return inner
			})
			o.err = casErr
			outcomes[i] = o
		}(i)
	}
	ready.Wait()
	close(start)
	wg.Wait()

	wins, conflicts := 0, 0
	var winnerLang string
	var winnerVer int64
	for i := 0; i < racers; i++ {
		if outcomes[i].err == nil {
			wins++
			winnerLang, winnerVer = outcomes[i].lang, outcomes[i].ver
			continue
		}
		var conflict *LocaleVersionConflictError
		require.True(t, errors.As(outcomes[i].err, &conflict), "racer %d: only conflict errors allowed, got %v", i, outcomes[i].err)
		conflicts++
	}
	require.Equal(t, 1, wins, "exactly one racer must win")
	require.Equal(t, racers-1, conflicts, "all other racers must conflict")
	require.Equal(t, int64(1), winnerVer, "winner creates the row at version 1")

	out, found := readLocaleVersion(t, testDB, userID)
	require.True(t, found)
	require.Equal(t, winnerLang, *out.PreferredLang)
	require.Equal(t, int64(1), out.LocaleVersion)
}

// T8: missing row, concurrent CAS (expected 0) vs initial sync — no error
// may leak (in particular no unique violation); the explicit value wins
// after at most one versioned retry.
func TestLocaleCAS_MissingRowCASVsSync(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	const rounds = 3
	const racers = 8
	for round := 0; round < rounds; round++ {
		userID := seedBareUser(t, testDB, fmt.Sprintf("locale-cas-vs-sync-%d", round))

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
				require.NoError(t, errs[i], "round %d sync racer %d must never fail", round, i)
				require.NotEmpty(t, syncEffs[i])
				continue
			}
			if errs[i] != nil {
				var conflict *LocaleVersionConflictError
				require.True(t, errors.As(errs[i], &conflict), "round %d CAS racer %d: only conflict allowed, got %v", round, i, errs[i])
			}
		}

		// Explicit value converges: if the first CAS lost to the sync, one
		// versioned retry with the current version must succeed.
		out, found := readLocaleVersion(t, testDB, userID)
		require.True(t, found, "round %d", round)
		if out.PreferredLang == nil || *out.PreferredLang != "en" {
			effLang, effVer, retryErr := casLocale(t, testDB, userID, "en", out.LocaleVersion)
			require.NoError(t, retryErr, "round %d: versioned retry must succeed", round)
			require.Equal(t, "en", effLang)
			_ = effVer
		}
		final, found := readLocaleVersion(t, testDB, userID)
		require.True(t, found, "round %d", round)
		require.Equal(t, "en", *final.PreferredLang, "round %d: explicit value must win", round)
	}
}

// T9: existing row, 8 concurrent CAS with the same expected version →
// exactly one winner, loser sees the winner's language and version.
func TestLocaleCAS_ExistingRowConcurrentExactlyOneWinner(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()
	userID := seedLocaleUser(t, testDB, "locale-cas-race-existing")

	const racers = 8
	type outcome struct {
		lang string
		ver  int64
		err  error
	}
	outcomes := make([]outcome, racers)
	start := make(chan struct{})
	var ready sync.WaitGroup
	ready.Add(racers)
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ready.Done()
			<-start
			lang := "id"
			if i%2 == 1 {
				lang = "en"
			}
			var o outcome
			casErr := testDB.WithTx(ctx, func(tx db.Tx) error {
				var inner error
				o.lang, o.ver, inner = repo.UpdatePreferredLangCAS(ctx, tx, userID, lang, 0)
				return inner
			})
			o.err = casErr
			outcomes[i] = o
		}(i)
	}
	ready.Wait()
	close(start)
	wg.Wait()

	wins, conflicts := 0, 0
	var winnerLang string
	for i := 0; i < racers; i++ {
		if outcomes[i].err == nil {
			wins++
			winnerLang = outcomes[i].lang
			require.Equal(t, int64(1), outcomes[i].ver)
			continue
		}
		var conflict *LocaleVersionConflictError
		require.True(t, errors.As(outcomes[i].err, &conflict), "racer %d: only conflict allowed, got %v", i, outcomes[i].err)
		conflicts++
	}
	require.Equal(t, 1, wins, "exactly one racer must win")
	require.Equal(t, racers-1, conflicts)

	out, found := readLocaleVersion(t, testDB, userID)
	require.True(t, found)
	require.Equal(t, winnerLang, *out.PreferredLang, "persisted value must equal the winner")
	require.Equal(t, int64(1), out.LocaleVersion)
}

// T10: sync on an established preference changes neither version nor updated_at.
func TestLocaleCAS_SyncEstablishedPreservesVersionAndUpdatedAt(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	userID := seedLocaleUser(t, testDB, "locale-cas-sync-noop")
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.SyncPreferredLangIfNull(ctx, tx, userID, "en")
		return err
	}))
	before, found := readLocaleVersion(t, testDB, userID)
	require.True(t, found)
	require.Equal(t, int64(1), before.LocaleVersion)

	var effective string
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		var syncErr error
		effective, syncErr = repo.SyncPreferredLangIfNull(ctx, tx, userID, "id")
		return syncErr
	}))
	require.Equal(t, "en", effective)

	after, found := readLocaleVersion(t, testDB, userID)
	require.True(t, found)
	require.Equal(t, "en", *after.PreferredLang)
	require.Equal(t, int64(1), after.LocaleVersion, "sync must not bump the version on established value")
	require.True(t, after.UpdatedAt.Equal(before.UpdatedAt), "sync must not touch updated_at on established value")
}

// T11: sync filling NULL bumps the version exactly once (insert + NULL-row paths).
func TestLocaleCAS_SyncFillBumpsVersionOnce(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserRepository(db.NewFromPool(testDB.Pool()))
	ctx := context.Background()

	// Missing row path.
	bareID := seedBareUser(t, testDB, "locale-cas-sync-bare")
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.SyncPreferredLangIfNull(ctx, tx, bareID, "id")
		return err
	}))
	out, found := readLocaleVersion(t, testDB, bareID)
	require.True(t, found)
	require.Equal(t, "id", *out.PreferredLang)
	require.Equal(t, int64(1), out.LocaleVersion, "sync insert must establish version 1")

	// NULL-row path.
	userID := seedLocaleUser(t, testDB, "locale-cas-sync-null")
	require.NoError(t, testDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := repo.SyncPreferredLangIfNull(ctx, tx, userID, "en")
		return err
	}))
	out, found = readLocaleVersion(t, testDB, userID)
	require.True(t, found)
	require.Equal(t, "en", *out.PreferredLang)
	require.Equal(t, int64(1), out.LocaleVersion, "sync fill must bump version exactly once")
}
