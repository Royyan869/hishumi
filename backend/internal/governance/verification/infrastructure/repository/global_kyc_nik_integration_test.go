//go:build integration

package repository

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func newKYCUser(t *testing.T, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, role)
		VALUES ($1, $2, $3, 'active', 'user')
	`, id, "fb-"+id.String(), id.String()+"@example.test")
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func insertPendingVerification(t *testing.T, tdb *testdb.TestDB, userID uuid.UUID) {
	t.Helper()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO user_verifications (id, user_id, status, full_name)
		VALUES ($1, $2, 'pending_review', 'Budi Santoso')
	`, uuid.New(), userID)
	if err != nil {
		t.Fatalf("insert pending verification: %v", err)
	}
}

func TestGlobalKYC_MigrationSchema(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	for _, col := range []string{
		"national_id_ciphertext",
		"national_id_nonce",
		"national_id_fingerprint",
		"national_id_last4",
		"nik_verified_at",
	} {
		var exists bool
		if err := tdb.Pool().QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM information_schema.columns
				WHERE table_schema='public'
				  AND table_name='user_verifications'
				  AND column_name=$1
			)
		`, col).Scan(&exists); err != nil {
			t.Fatalf("column check %s: %v", col, err)
		}
		if !exists {
			t.Fatalf("missing user_verifications.%s", col)
		}
	}

	var hasBindings bool
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM pg_tables WHERE schemaname='public' AND tablename='verified_nik_bindings')
	`).Scan(&hasBindings); err != nil {
		t.Fatalf("binding table check: %v", err)
	}
	if !hasBindings {
		t.Fatal("missing verified_nik_bindings table")
	}

	var hasPK bool
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM pg_constraint
			WHERE conrelid = 'verified_nik_bindings'::regclass
			  AND contype = 'p'
		)
	`).Scan(&hasPK); err != nil {
		t.Fatalf("binding PK check: %v", err)
	}
	if !hasPK {
		t.Fatal("verified_nik_bindings must have a primary key on fingerprint")
	}
}

func TestCanonicalKYCSchema_FreshDatabaseFinal(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	// bank_account_status_enum must contain only the final lifecycle.
	rows, err := tdb.Pool().Query(ctx, `
		SELECT e.enumlabel
		FROM pg_enum e
		JOIN pg_type t ON t.oid = e.enumtypid
		WHERE t.typname = 'bank_account_status_enum'
		ORDER BY e.enumsortorder
	`)
	if err != nil {
		t.Fatalf("query bank_account_status_enum: %v", err)
	}
	var enumValues []string
	for rows.Next() {
		var label string
		if err := rows.Scan(&label); err != nil {
			rows.Close()
			t.Fatalf("scan enum: %v", err)
		}
		enumValues = append(enumValues, label)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("enum rows: %v", err)
	}
	wantEnum := []string{"pending_review", "approved", "rejected", "deleted"}
	if len(enumValues) != len(wantEnum) {
		t.Fatalf("bank_account_status_enum = %v, want %v", enumValues, wantEnum)
	}
	for i := range wantEnum {
		if enumValues[i] != wantEnum[i] {
			t.Fatalf("bank_account_status_enum = %v, want %v", enumValues, wantEnum)
		}
	}

	// user_verifications.full_name: NOT NULL, no default, no legacy array.
	var nullable, columnDefault string
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT is_nullable, COALESCE(column_default, '')
		FROM information_schema.columns
		WHERE table_schema='public' AND table_name='user_verifications' AND column_name='full_name'
	`).Scan(&nullable, &columnDefault); err != nil {
		t.Fatalf("full_name column metadata: %v", err)
	}
	if nullable != "NO" {
		t.Fatalf("full_name nullable = %s, want NO", nullable)
	}
	if columnDefault != "" {
		t.Fatalf("full_name default = %q, want none", columnDefault)
	}

	var hasLegacyArray bool
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM information_schema.columns
			WHERE table_schema='public' AND table_name='user_verifications'
			  AND column_name='reviewed_bank_account_ids'
		)
	`).Scan(&hasLegacyArray); err != nil {
		t.Fatalf("legacy array check: %v", err)
	}
	if hasLegacyArray {
		t.Fatal("reviewed_bank_account_ids must not exist")
	}

	// bank_accounts.status default must be pending_review.
	var bankDefault string
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT COALESCE(column_default, '')
		FROM information_schema.columns
		WHERE table_schema='public' AND table_name='bank_accounts' AND column_name='status'
	`).Scan(&bankDefault); err != nil {
		t.Fatalf("bank status default metadata: %v", err)
	}
	if !strings.Contains(bankDefault, "pending_review") {
		t.Fatalf("bank_accounts.status default = %q, want pending_review", bankDefault)
	}

	// Database default creates a new bank account as pending_review.
	bankUser := newKYCUser(t, tdb)
	var createdBankStatus string
	if err := tdb.Pool().QueryRow(ctx, `
		INSERT INTO bank_accounts (user_id, bank_name, bank_code, account_number, account_holder_name)
		VALUES ($1, 'Bank Central Asia', 'BCA', '1234567890', 'Budi Santoso')
		RETURNING status::text
	`, bankUser).Scan(&createdBankStatus); err != nil {
		t.Fatalf("insert bank account with default status: %v", err)
	}
	if createdBankStatus != "pending_review" {
		t.Fatalf("bank status default = %s, want pending_review", createdBankStatus)
	}
}

func TestCanonicalKYC_FullNameDatabaseConstraints(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	// Valid legal name is accepted.
	validUser := newKYCUser(t, tdb)
	if _, err := tdb.Pool().Exec(ctx, `
		INSERT INTO user_verifications (user_id, status, full_name)
		VALUES ($1, 'pending_review', 'Budi Santoso')
	`, validUser); err != nil {
		t.Fatalf("valid full_name rejected: %v", err)
	}

	invalid := []struct {
		name  string
		value any
	}{
		{"empty", ""},
		{"whitespace only", "   \t\n"},
		{"over 100 chars", strings.Repeat("A", 101)},
		{"null", nil},
		{"leading whitespace", " Budi Santoso"},
		{"trailing whitespace", "Budi Santoso "},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			userID := newKYCUser(t, tdb)
			_, err := tdb.Pool().Exec(ctx, `
				INSERT INTO user_verifications (user_id, status, full_name)
				VALUES ($1, 'pending_review', $2)
			`, userID, tc.value)
			if err == nil {
				t.Fatalf("full_name %q must be rejected by database constraint", tc.name)
			}
		})
	}
}

func TestNIKBinding_SurvivesUserDeletionAndBlocksSecondAccount(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserVerificationRepository()
	ctx := context.Background()
	userA := newKYCUser(t, tdb)
	userB := newKYCUser(t, tdb)
	fingerprint := strings.Repeat("a", 64)

	bound, err := bindViaTx(t, tdb, repo, fingerprint, userA)
	if err != nil {
		t.Fatalf("bind user A: %v", err)
	}
	if !bound {
		t.Fatal("user A binding must succeed")
	}

	// Hard delete user A. user_verifications cascades, the binding must not.
	if _, err := tdb.Pool().Exec(ctx, `DELETE FROM users WHERE id = $1`, userA); err != nil {
		t.Fatalf("delete user A: %v", err)
	}
	var stillBound uuid.UUID
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT user_id FROM verified_nik_bindings WHERE fingerprint = $1
	`, fingerprint).Scan(&stillBound); err != nil {
		t.Fatalf("binding did not survive user deletion: %v", err)
	}
	if stillBound != userA {
		t.Fatalf("binding user_id = %s, want original %s", stillBound, userA)
	}

	bound, err = bindViaTx(t, tdb, repo, fingerprint, userB)
	if err != nil {
		t.Fatalf("bind user B: %v", err)
	}
	if bound {
		t.Fatal("second account must not bind a fingerprint owned by a deleted account")
	}
}

func TestBindNIK_ConcurrentApprovalsAllowExactlyOneIdentity(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserVerificationRepository()
	ctx := context.Background()
	userA := newKYCUser(t, tdb)
	userB := newKYCUser(t, tdb)
	fingerprint := strings.Repeat("b", 64)

	start := make(chan struct{})
	type result struct {
		user uuid.UUID
		ok   bool
		err  error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup

	run := func(user uuid.UUID) {
		defer wg.Done()
		<-start
		var ok bool
		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			var bindErr error
			ok, bindErr = repo.BindNIKTx(ctx, tx, fingerprint, user, time.Now())
			return bindErr
		})
		results <- result{user: user, ok: ok, err: err}
	}

	wg.Add(2)
	go run(userA)
	go run(userB)
	close(start)
	wg.Wait()
	close(results)

	var wins, losses int
	for r := range results {
		if r.err != nil {
			t.Fatalf("concurrent binding error: %v", r.err)
		}
		if r.ok {
			wins++
		} else {
			losses++
		}
	}
	if wins != 1 || losses != 1 {
		t.Fatalf("concurrent binding: wins=%d losses=%d, want 1/1", wins, losses)
	}

	var owner uuid.UUID
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT user_id FROM verified_nik_bindings WHERE fingerprint = $1
	`, fingerprint).Scan(&owner); err != nil {
		t.Fatalf("read owner: %v", err)
	}
	if owner != userA && owner != userB {
		t.Fatalf("owner = %s, want one of the two contenders", owner)
	}
}

func TestPendingNIK_And_EvidenceState(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewUserVerificationRepository()
	docRepo := NewVerificationDocumentRepository()
	ctx := context.Background()
	userID := newKYCUser(t, tdb)
	insertPendingVerification(t, tdb, userID)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return repo.SetPendingNIKTx(
			ctx, tx, userID,
			[]byte("ciphertext"), []byte("123456789012"),
			"fingerprint-value", "3456", time.Now(),
		)
	})
	if err != nil {
		t.Fatalf("SetPendingNIKTx: %v", err)
	}

	state, err := getNIKStateViaTx(t, tdb, repo, userID)
	if err != nil {
		t.Fatalf("GetNIKStateTx: %v", err)
	}
	if state == nil || state.Fingerprint == nil || *state.Fingerprint != "fingerprint-value" {
		t.Fatalf("unexpected NIK state: %#v", state)
	}
	if state.Last4 == nil || *state.Last4 != "3456" {
		t.Fatalf("last4 = %#v, want 3456", state.Last4)
	}

	// Evidence starts incomplete.
	has, err := evidenceViaTx(t, tdb, docRepo, userID)
	if err != nil {
		t.Fatalf("evidence check: %v", err)
	}
	if has {
		t.Fatal("evidence must be incomplete before documents exist")
	}

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO verification_documents (id, user_id, document_type, document_name, storage_key)
		VALUES ($1, $2, 'identity_ktp', 'KTP_Test', $3)
	`, uuid.New(), userID, "kyc/"+userID.String()+"/identity_ktp/test.jpg")
	if err != nil {
		t.Fatalf("insert KTP: %v", err)
	}
	has, err = evidenceViaTx(t, tdb, docRepo, userID)
	if err != nil {
		t.Fatalf("evidence check after KTP: %v", err)
	}
	if has {
		t.Fatal("evidence must remain incomplete with KTP only")
	}

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO verification_documents (id, user_id, document_type, document_name, storage_key)
		VALUES ($1, $2, 'identity_selfie', 'Selfie_Test', $3)
	`, uuid.New(), userID, "kyc/"+userID.String()+"/identity_selfie/test.jpg")
	if err != nil {
		t.Fatalf("insert selfie: %v", err)
	}
	has, err = evidenceViaTx(t, tdb, docRepo, userID)
	if err != nil {
		t.Fatalf("evidence check after selfie: %v", err)
	}
	if !has {
		t.Fatal("evidence must be complete with KTP + selfie")
	}
}

func bindViaTx(t *testing.T, tdb *testdb.TestDB, repo *UserVerificationRepository, fingerprint string, userID uuid.UUID) (bool, error) {
	t.Helper()
	var bound bool
	err := tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var bindErr error
		bound, bindErr = repo.BindNIKTx(context.Background(), tx, fingerprint, userID, time.Now())
		return bindErr
	})
	return bound, err
}

func getNIKStateViaTx(t *testing.T, tdb *testdb.TestDB, repo *UserVerificationRepository, userID uuid.UUID) (*entity.NIKState, error) {
	t.Helper()
	var state *entity.NIKState
	err := tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var stateErr error
		state, stateErr = repo.GetNIKStateTx(context.Background(), tx, userID)
		return stateErr
	})
	return state, err
}

func evidenceViaTx(t *testing.T, tdb *testdb.TestDB, repo *VerificationDocumentRepository, userID uuid.UUID) (bool, error) {
	t.Helper()
	var has bool
	err := tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var checkErr error
		has, checkErr = repo.HasRequiredKYCEvidenceTx(context.Background(), tx, userID)
		return checkErr
	})
	return has, err
}
