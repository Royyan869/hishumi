package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// UserVerificationRepository handles user verification persistence operations.
// All mutations use FOR UPDATE to prevent race conditions.
// No soft delete - records are permanent.
type UserVerificationRepository struct{}

func NewUserVerificationRepository() *UserVerificationRepository {
	return &UserVerificationRepository{}
}

// GetByUserID retrieves a verification record by user ID.
// Returns nil if not found (treat as not_submitted).
func (r *UserVerificationRepository) GetByUserID(
	ctx context.Context,
	tx db.Tx,
	UserID uuid.UUID,
) (*entity.UserVerification, error) {
	var v entity.UserVerification
	var submittedAt, reviewedAt *time.Time
	var reason *string
	var reviewedBy *uuid.UUID

	err := tx.QueryRow(ctx, `
		SELECT id, user_id, status, full_name, submitted_at, reviewed_at, reviewed_by,
		       reason, created_at, updated_at
		FROM user_verifications
		WHERE user_id = $1
	`, UserID).Scan(
		&v.ID, &v.UserID, &v.Status, &v.FullName, &submittedAt, &reviewedAt, &reviewedBy,
		&reason, &v.CreatedAt, &v.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("verification: get by user failed: %w", err)
	}

	v.SubmittedAt = submittedAt
	v.ReviewedAt = reviewedAt
	v.ReviewedBy = reviewedBy
	v.Reason = reason

	return &v, nil
}

// GetForUpdate retrieves a verification record by user ID with FOR UPDATE lock.
// Returns nil if not found.
func (r *UserVerificationRepository) GetForUpdate(
	ctx context.Context,
	tx db.Tx,
	UserID uuid.UUID,
) (*entity.UserVerification, error) {
	var v entity.UserVerification
	var submittedAt, reviewedAt *time.Time
	var reason *string
	var reviewedBy *uuid.UUID

	err := tx.QueryRow(ctx, `
		SELECT id, user_id, status, full_name, submitted_at, reviewed_at, reviewed_by,
		       reason, created_at, updated_at
		FROM user_verifications
		WHERE user_id = $1
		FOR UPDATE
	`, UserID).Scan(
		&v.ID, &v.UserID, &v.Status, &v.FullName, &submittedAt, &reviewedAt, &reviewedBy,
		&reason, &v.CreatedAt, &v.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("verification: get for update failed: %w", err)
	}

	v.SubmittedAt = submittedAt
	v.ReviewedAt = reviewedAt
	v.ReviewedBy = reviewedBy
	v.Reason = reason

	return &v, nil
}

// Create creates a new verification record.
// Fails if user_id already exists (UNIQUE constraint).
func (r *UserVerificationRepository) Create(
	ctx context.Context,
	tx db.Tx,
	v *entity.UserVerification,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO user_verifications (
			id, user_id, status, full_name, submitted_at, reviewed_at, reviewed_by,
			reason, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, v.ID, v.UserID, v.Status, v.FullName, v.SubmittedAt, v.ReviewedAt, v.ReviewedBy,
		v.Reason, v.CreatedAt, v.UpdatedAt)

	if err != nil {
		return fmt.Errorf("verification: create failed: %w", err)
	}
	return nil
}

// Update updates an existing verification record.
// Use GetForUpdate before calling to prevent race conditions.
func (r *UserVerificationRepository) Update(
	ctx context.Context,
	tx db.Tx,
	v *entity.UserVerification,
) error {
	result, err := tx.Exec(ctx, `
		UPDATE user_verifications
		SET status = $1,
		    full_name = $2,
		    submitted_at = $3,
		    reviewed_at = $4,
		    reviewed_by = $5,
		    reason = $6,
		    updated_at = $7
		WHERE id = $8
	`, v.Status, v.FullName, v.SubmittedAt, v.ReviewedAt, v.ReviewedBy,
		v.Reason, v.UpdatedAt, v.ID)

	if err != nil {
		return fmt.Errorf("verification: update failed: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("verification: update failed, record not found")
	}
	return nil
}

// PendingVerificationRow carries the canonical verification fields plus the
// user's public username (from user_profiles).
type PendingVerificationRow struct {
	entity.UserVerification
	Username  *string
	StoreName *string
}

// VerificationIdentityRow carries the canonical verification lifecycle row
// plus the user's public username and farm/store name for admin display.
// HasVerification is false when the users row exists but no
// user_verifications lifecycle row exists yet (canonical not_submitted).
type VerificationIdentityRow struct {
	entity.UserVerification
	HasVerification bool
	Username        *string
	StoreName       *string
	NIKLast4        *string
}

func (r *UserVerificationRepository) ListPendingWithUsername(
	ctx context.Context,
	tx db.Tx,
) ([]PendingVerificationRow, error) {
	rows, err := tx.Query(ctx, `
		SELECT sv.id, sv.user_id, sv.status, sv.full_name, sv.submitted_at, sv.reviewed_at,
		       sv.reviewed_by, sv.reason, sv.created_at, sv.updated_at,
		       up.username, sp.store_name
		FROM user_verifications sv
		LEFT JOIN user_profiles up ON up.user_id = sv.user_id
		LEFT JOIN seller_profiles sp ON sp.user_id = sv.user_id
		WHERE sv.status = 'pending_review'
		ORDER BY sv.created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("verification: list pending with username failed: %w", err)
	}
	defer rows.Close()

	var result []PendingVerificationRow
	for rows.Next() {
		var v entity.UserVerification
		var submittedAt, reviewedAt *time.Time
		var reason *string
		var reviewedBy *uuid.UUID
		var username, farmName *string

		if err := rows.Scan(
			&v.ID, &v.UserID, &v.Status, &v.FullName, &submittedAt, &reviewedAt,
			&reviewedBy, &reason, &v.CreatedAt, &v.UpdatedAt,
			&username, &farmName,
		); err != nil {
			return nil, fmt.Errorf("verification: scan pending row failed: %w", err)
		}

		v.SubmittedAt = submittedAt
		v.ReviewedAt = reviewedAt
		v.ReviewedBy = reviewedBy
		v.Reason = reason

		result = append(result, PendingVerificationRow{
			UserVerification: v,
			Username:         username,
			StoreName:        farmName,
		})
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("verification: scan failed: %w", rows.Err())
	}
	return result, nil
}

func (r *UserVerificationRepository) ListByStatusWithUsername(
	ctx context.Context,
	tx db.Tx,
	status entity.Status,
	limit, offset int,
) ([]PendingVerificationRow, error) {
	query := `
		SELECT sv.id, sv.user_id, sv.status, sv.full_name, sv.submitted_at, sv.reviewed_at,
		       sv.reviewed_by, sv.reason, sv.created_at, sv.updated_at,
		       up.username, sp.store_name
		FROM user_verifications sv
		LEFT JOIN user_profiles up ON up.user_id = sv.user_id
		LEFT JOIN seller_profiles sp ON sp.user_id = sv.user_id
		WHERE sv.status = $1
		ORDER BY sv.created_at DESC
	`
	args := []interface{}{status}
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", len(args)+1)
		args = append(args, limit)
	}
	if offset > 0 {
		query += fmt.Sprintf(" OFFSET $%d", len(args)+1)
		args = append(args, offset)
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("verification: list by status with username failed: %w", err)
	}
	defer rows.Close()

	var result []PendingVerificationRow
	for rows.Next() {
		var v entity.UserVerification
		var submittedAt, reviewedAt *time.Time
		var reason *string
		var reviewedBy *uuid.UUID
		var username, farmName *string

		if err := rows.Scan(
			&v.ID, &v.UserID, &v.Status, &v.FullName, &submittedAt, &reviewedAt,
			&reviewedBy, &reason, &v.CreatedAt, &v.UpdatedAt,
			&username, &farmName,
		); err != nil {
			return nil, fmt.Errorf("verification: scan row with username failed: %w", err)
		}

		v.SubmittedAt = submittedAt
		v.ReviewedAt = reviewedAt
		v.ReviewedBy = reviewedBy
		v.Reason = reason

		result = append(result, PendingVerificationRow{
			UserVerification: v,
			Username:         username,
			StoreName:        farmName,
		})
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("verification: scan failed: %w", rows.Err())
	}
	return result, nil
}

// CountByStatus returns the truthful total number of verifications with the
// given status (mirrors the predicate of ListByStatusWithUsername).
func (r *UserVerificationRepository) CountByStatus(
	ctx context.Context,
	tx db.Tx,
	status entity.Status,
) (int, error) {
	var total int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM user_verifications WHERE status = $1`, status).Scan(&total); err != nil {
		return 0, fmt.Errorf("verification: count by status failed: %w", err)
	}
	return total, nil
}

func (r *UserVerificationRepository) GetByUserIDWithUsername(
	ctx context.Context,
	tx db.Tx,
	UserID uuid.UUID,
) (*VerificationIdentityRow, error) {
	var svID, svUserID *uuid.UUID
	var status, fullName *string
	var submittedAt, reviewedAt, createdAt, updatedAt *time.Time
	var reason, username, farmName, nikLast4 *string
	var reviewedBy *uuid.UUID

	err := tx.QueryRow(ctx, `
		SELECT sv.id, sv.user_id, sv.status::text, sv.full_name,
		       sv.submitted_at, sv.reviewed_at, sv.reviewed_by, sv.reason,
		       sv.created_at, sv.updated_at,
		       up.username, sp.store_name, sv.national_id_last4
		FROM users u
		LEFT JOIN user_verifications sv ON sv.user_id = u.id
		LEFT JOIN user_profiles up ON up.user_id = u.id
		LEFT JOIN seller_profiles sp ON sp.user_id = u.id
		WHERE u.id = $1
	`, UserID).Scan(
		&svID, &svUserID, &status, &fullName,
		&submittedAt, &reviewedAt, &reviewedBy, &reason,
		&createdAt, &updatedAt,
		&username, &farmName, &nikLast4,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("verification: get by user with username failed: %w", err)
	}

	row := &VerificationIdentityRow{
		Username:  username,
		StoreName: farmName,
		NIKLast4:  nikLast4,
	}
	if svID != nil {
		row.HasVerification = true
		row.UserVerification.ID = *svID
		row.UserVerification.UserID = UserID
		if svUserID != nil {
			row.UserVerification.UserID = *svUserID
		}
		if status != nil {
			row.UserVerification.Status = entity.Status(*status)
		}
		if fullName != nil {
			row.UserVerification.FullName = *fullName
		}
		row.UserVerification.SubmittedAt = submittedAt
		row.UserVerification.ReviewedAt = reviewedAt
		row.UserVerification.ReviewedBy = reviewedBy
		row.UserVerification.Reason = reason
		if createdAt != nil {
			row.UserVerification.CreatedAt = *createdAt
		}
		if updatedAt != nil {
			row.UserVerification.UpdatedAt = *updatedAt
		}
	}
	return row, nil
}

func (r *UserVerificationRepository) ListByStatus(
	ctx context.Context,
	tx db.Tx,
	status entity.Status,
) ([]*entity.UserVerification, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, user_id, status, full_name, submitted_at, reviewed_at, reviewed_by,
		       reason, created_at, updated_at
		FROM user_verifications
		WHERE status = $1
		ORDER BY created_at DESC
	`, status)
	if err != nil {
		return nil, fmt.Errorf("verification: list by status failed: %w", err)
	}
	defer rows.Close()

	var verifications []*entity.UserVerification
	for rows.Next() {
		v, scanErr := r.scanRow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		verifications = append(verifications, v)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("verification: scan failed: %w", rows.Err())
	}
	return verifications, nil
}

func (r *UserVerificationRepository) scanRow(rows pgx.Rows) (*entity.UserVerification, error) {
	var v entity.UserVerification
	var submittedAt, reviewedAt *time.Time
	var reason *string
	var reviewedBy *uuid.UUID

	err := rows.Scan(
		&v.ID, &v.UserID, &v.Status, &v.FullName, &submittedAt, &reviewedAt, &reviewedBy,
		&reason, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("verification: scan row failed: %w", err)
	}

	v.SubmittedAt = submittedAt
	v.ReviewedAt = reviewedAt
	v.ReviewedBy = reviewedBy
	v.Reason = reason

	return &v, nil
}

// GetNIKStateTx reads the NIK binding fields for the approval path. It does
// not change the verification lifecycle authority.
func (r *UserVerificationRepository) GetNIKStateTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (*entity.NIKState, error) {
	var fingerprint, last4 *string
	var verifiedAt *time.Time
	err := tx.QueryRow(ctx, `
		SELECT national_id_fingerprint, national_id_last4, nik_verified_at
		FROM user_verifications
		WHERE user_id = $1
	`, userID).Scan(&fingerprint, &last4, &verifiedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("verification: get NIK state failed: %w", err)
	}
	return &entity.NIKState{
		Fingerprint: fingerprint,
		Last4:       last4,
		VerifiedAt:  verifiedAt,
	}, nil
}

// SetPendingNIKTx stores encrypted NIK and deterministic fingerprint while the
// row is pending_review. The status guard makes the write impossible after
// approval, so NIK evidence cannot be replaced by a late submission.
func (r *UserVerificationRepository) SetPendingNIKTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	ciphertext, nonce []byte,
	fingerprint, last4 string,
	now time.Time,
) error {
	result, err := tx.Exec(ctx, `
		UPDATE user_verifications
		SET national_id_ciphertext = $2,
		    national_id_nonce = $3,
		    national_id_fingerprint = $4,
		    national_id_last4 = $5,
		    updated_at = $6
		WHERE user_id = $1
		  AND status = 'pending_review'
		  AND nik_verified_at IS NULL
	`, userID, ciphertext, nonce, fingerprint, last4, now)
	if err != nil {
		return fmt.Errorf("verification: set pending NIK failed: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("verification: set pending NIK failed, row is not pending_review or already verified")
	}
	return nil
}

// IdentityBinding is the canonical read model of verified_nik_bindings: the
// permanent one-identity-to-one-account mapping. It carries the original
// account id, never the NIK value. Callers must treat it as personal data:
// do not log it, do not expose it to other users, and only resolve it for
// operational needs (admin review, sanction enforcement).
type IdentityBinding struct {
	Fingerprint string
	UserID      uuid.UUID
	VerifiedAt  time.Time
}

// FindBindingByFingerprint returns the permanent identity binding for a NIK
// fingerprint, or nil when the fingerprint was never verified. This is the
// single supported read path for identity-to-account resolution: it is how a
// verified identity remains recognizable after its original account is
// deleted, and how that account's user_id-keyed sanction records stay
// reachable for enforcement. It never returns NIK plaintext.
func (r *UserVerificationRepository) FindBindingByFingerprint(
	ctx context.Context,
	tx db.Tx,
	fingerprint string,
) (*IdentityBinding, error) {
	var b IdentityBinding
	err := tx.QueryRow(ctx, `
		SELECT fingerprint, user_id, verified_at
		FROM verified_nik_bindings
		WHERE fingerprint = $1
	`, fingerprint).Scan(&b.Fingerprint, &b.UserID, &b.VerifiedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("verification: find identity binding failed: %w", err)
	}
	return &b, nil
}

// IsNIKBoundToOtherUserTx performs the early duplicate check. The final
// guarantee remains BindNIKTx at approval inside the approval transaction.
func (r *UserVerificationRepository) IsNIKBoundToOtherUserTx(
	ctx context.Context,
	tx db.Tx,
	fingerprint string,
	userID uuid.UUID,
) (bool, error) {
	var bound bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM verified_nik_bindings
			WHERE fingerprint = $1 AND user_id <> $2
		)
	`, fingerprint, userID).Scan(&bound)
	if err != nil {
		return false, fmt.Errorf("verification: check NIK binding failed: %w", err)
	}
	return bound, nil
}

// BindNIKTx inserts the permanent fingerprint binding. It returns true when
// the fingerprint is now bound to userID (new insert or already this user) and
// false when another identity already owns it.
//
// The PRIMARY KEY on fingerprint is the race-proof authority: concurrent
// approvals block on the insert, one commits, and the loser receives zero
// rows affected and sees the winner's identity.
func (r *UserVerificationRepository) BindNIKTx(
	ctx context.Context,
	tx db.Tx,
	fingerprint string,
	userID uuid.UUID,
	verifiedAt time.Time,
) (bool, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO verified_nik_bindings (fingerprint, user_id, verified_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (fingerprint) DO NOTHING
	`, fingerprint, userID, verifiedAt)
	if err != nil {
		return false, fmt.Errorf("verification: bind NIK failed: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return true, nil
	}

	var existing uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT user_id FROM verified_nik_bindings WHERE fingerprint = $1
	`, fingerprint).Scan(&existing); err != nil {
		return false, fmt.Errorf("verification: read existing NIK binding failed: %w", err)
	}
	return existing == userID, nil
}

// MarkNIKVerifiedTx stamps the verification row only after the binding insert
// succeeds. A zero-row update means the row is not pending anymore.
func (r *UserVerificationRepository) MarkNIKVerifiedTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	verifiedAt time.Time,
) error {
	result, err := tx.Exec(ctx, `
		UPDATE user_verifications
		SET nik_verified_at = $2,
		    updated_at = $2
		WHERE user_id = $1
		  AND status = 'pending_review'
		  AND nik_verified_at IS NULL
	`, userID, verifiedAt)
	if err != nil {
		return fmt.Errorf("verification: mark NIK verified failed: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("verification: mark NIK verified failed, row is not pending_review or already verified")
	}
	return nil
}
