// Package repository provides the admin repository implementation.
package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	paymentRepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/admin/repository"
	"github.com/hishumi/backend/internal/platform/capability/invariant"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// AdminRepositoryImpl handles admin data persistence using pgx-based DB layer.
type AdminRepositoryImpl struct{}

// NewAdminRepository creates a new AdminRepository.
func NewAdminRepository() repository.AdminRepository {
	return &AdminRepositoryImpl{}
}

// ListUsers returns a paginated list of users with filters applied.
func (r *AdminRepositoryImpl) ListUsers(
	ctx context.Context,
	tx interface{},
	filters repository.UserListFilters,
) ([]repository.UserSummary, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	// Build base query
	baseQuery := `
		SELECT
			u.id, u.email, u.phone_number,
			(u.email_verified_at IS NOT NULL) AS email_verified, u.phone_verified, u.account_status,
			u.role, u.created_at, u.updated_at,
			up.username, up.avatar_url, up.is_verified
		FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		WHERE u.deleted_at IS NULL
	`

	args := []interface{}{}
	argNum := 1

	// Build filters
	whereClauses := r.buildWhereClauses(filters, &argNum, &args)

	// Apply WHERE clause
	if len(whereClauses) > 0 {
		whereSQL := ""
		for i, clause := range whereClauses {
			if i > 0 {
				whereSQL += " AND "
			}
			whereSQL += clause
		}
		baseQuery += " AND " + whereSQL
	}

	// Add sorting and pagination
	sortBy := r.validateSortField(filters.SortBy)
	sortOrder := r.validateSortOrder(filters.SortOrder)
	orderClause := fmt.Sprintf(" ORDER BY u.%s %s", sortBy, sortOrder)
	baseQuery += orderClause + fmt.Sprintf(" LIMIT $%d OFFSET $%d", argNum, argNum+1)
	args = append(args, filters.PageSize, (filters.Page-1)*filters.PageSize)

	// Execute query
	rows, err := dbTx.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query users: %w", err)
	}
	defer rows.Close()

	users := []repository.UserSummary{}
	for rows.Next() {
		u, err := r.scanUserSummary(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan user row: %w", err)
		}
		users = append(users, *u)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("list users scan failed: %w", rows.Err())
	}

	// Derived full-access authority needs each listed user's active capability
	// set. Load it for the whole page in ONE batch query so the list endpoint
	// never degrades to a per-user (N+1) lookup.
	if err := r.attachActiveCapabilities(ctx, dbTx, users); err != nil {
		return nil, err
	}

	return users, nil
}

// attachActiveCapabilities loads the active (revoked_at IS NULL) capability set
// for every user in the page with a single batch query and attaches it to each
// summary. It deliberately returns raw capability strings: full access is a
// derived state whose single authority remains capability.IsFullAccessAdmin.
func (r *AdminRepositoryImpl) attachActiveCapabilities(
	ctx context.Context,
	tx db.Tx,
	users []repository.UserSummary,
) error {
	if len(users) == 0 {
		return nil
	}

	ids := make([]uuid.UUID, len(users))
	for i := range users {
		ids[i] = users[i].ID
	}

	rows, err := tx.Query(ctx, `
		SELECT user_id, capability
		FROM user_capabilities
		WHERE user_id = ANY($1) AND revoked_at IS NULL
	`, ids)
	if err != nil {
		return fmt.Errorf("failed to query active capabilities: %w", err)
	}
	defer rows.Close()

	byUser := make(map[uuid.UUID][]string, len(users))
	for rows.Next() {
		var userID uuid.UUID
		var capability string
		if err := rows.Scan(&userID, &capability); err != nil {
			return fmt.Errorf("failed to scan active capability row: %w", err)
		}
		byUser[userID] = append(byUser[userID], capability)
	}
	if rows.Err() != nil {
		return fmt.Errorf("active capabilities scan failed: %w", rows.Err())
	}

	for i := range users {
		users[i].ActiveCapabilities = byUser[users[i].ID]
	}

	return nil
}

// CountUsers returns the total count of users matching filters.
func (r *AdminRepositoryImpl) CountUsers(
	ctx context.Context,
	tx interface{},
	filters repository.UserListFilters,
) (int, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return 0, fmt.Errorf("invalid transaction type")
	}

	countQuery := `
		SELECT COUNT(*)
		FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		WHERE u.deleted_at IS NULL
	`

	args := []interface{}{}
	argNum := 1

	// Build filters
	whereClauses := r.buildWhereClauses(filters, &argNum, &args)

	// Apply WHERE clause
	if len(whereClauses) > 0 {
		whereSQL := ""
		for i, clause := range whereClauses {
			if i > 0 {
				whereSQL += " AND "
			}
			whereSQL += clause
		}
		countQuery += " AND " + whereSQL
	}

	var total int
	err := dbTx.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("failed to count users: %w", err)
	}

	return total, nil
}

// GetUserDetails returns detailed information about a specific user.
func (r *AdminRepositoryImpl) GetUserDetails(
	ctx context.Context,
	tx interface{},
	userID uuid.UUID,
) (*repository.UserDetails, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	query := `
		SELECT
			u.id, u.email, u.phone_number,
			(u.email_verified_at IS NOT NULL) AS email_verified, u.phone_verified, u.account_status,
			u.role, u.created_at, u.updated_at,
			up.username, up.bio, up.avatar_url,
			up.is_verified,
			COALESCE((
				SELECT COUNT(*)
				FROM user_follows uf
				WHERE uf.following_id = u.id
			), 0) AS followers_count,
			COALESCE((
				SELECT COUNT(*)
				FROM user_follows uf
				WHERE uf.follower_id = u.id
			), 0) AS following_count,
			up.city, up.province,
			-- Seller identity/status come from seller_subscriptions. A user may
			-- own MORE THAN ONE subscription row (renewals; the schema only
			-- forbids overlapping ACTIVE intervals), so these are correlated
			-- scalar reads — never a JOIN — to keep exactly one result row per
			-- user and a deterministic "most recent row" status (mirrors
			-- SellerSubscriptionRepository.GetMostRecentByUserID).
			EXISTS(
				SELECT 1 FROM seller_subscriptions s WHERE s.user_id = u.id
			) AS is_seller,
			(SELECT s.status
			 FROM seller_subscriptions s
			 WHERE s.user_id = u.id
			 ORDER BY s.created_at DESC
			 LIMIT 1) AS subscription_status,
			sv.status AS verification_status,
			fa.balance AS seller_payable,
			(SELECT p.id
			 FROM payments p
			 WHERE p.user_id = u.id
			   AND p.reference_type = 'subscription'
			   -- Canonical settled set injected from paymentRepo.SettledPaymentStatuses() ($2);
			   -- never restated as SQL literals.
			   AND p.status::text = ANY($2::text[])
			   AND NOT EXISTS (SELECT 1 FROM seller_subscriptions ss2 WHERE ss2.payment_id = p.id)
			 ORDER BY p.created_at DESC LIMIT 1
			) AS recoverable_subscription_payment_id,
			srs.current_tier AS seller_tier,
			(SELECT COUNT(*) FROM user_warnings uw WHERE uw.user_id = u.id) AS warning_count,
			(SELECT COUNT(*) FROM user_warnings uw
			 WHERE uw.user_id = u.id
			   AND uw.is_active = true
			   AND (uw.expires_at IS NULL OR uw.expires_at > now())
			) AS active_warning_count,
			(SELECT COUNT(*) FROM user_warnings uw
			 WHERE uw.user_id = u.id
			   AND uw.is_active = true
			   AND (uw.expires_at IS NULL OR uw.expires_at > now())
			   AND uw.level = 'severe'
			) AS severe_warning_count
		FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		LEFT JOIN user_verifications sv ON sv.user_id = u.id
		LEFT JOIN financial_accounts fa ON fa.user_id = u.id AND fa.account_type = 'SELLER_PAYABLE'
		LEFT JOIN seller_reputation_state srs ON srs.seller_id = u.id
		WHERE u.id = $1 AND u.deleted_at IS NULL
	`

	var userDetails repository.UserDetails
	var phoneNumber, username, bio, avatarURL, city, province pgtype.Text
	var subscriptionStatus, verificationStatus pgtype.Text
	var followersCount, followingCount, sellerPayable pgtype.Int8
	var recoverablePaymentID pgtype.Text
	var sellerTier pgtype.Text
	// up.is_verified is NOT NULL on user_profiles itself, but this is a
	// LEFT JOIN — a user with no profile row yields NULL for every up.*
	// column, so it must be scanned as nullable.
	var isVerified pgtype.Bool

	err := dbTx.QueryRow(ctx, query, userID, paymentRepo.SettledPaymentStatuses()).Scan(
		&userDetails.ID, &userDetails.Email, &phoneNumber,
		&userDetails.EmailVerified, &userDetails.PhoneVerified, &userDetails.AccountStatus,
		&userDetails.Role, &userDetails.CreatedAt, &userDetails.UpdatedAt,
		&username, &bio, &avatarURL,
		&isVerified,
		&followersCount, &followingCount,
		&city, &province,
		&userDetails.IsSeller,
		&subscriptionStatus,
		&verificationStatus,
		&sellerPayable,
		&recoverablePaymentID,
		&sellerTier,
		&userDetails.WarningCount,
		&userDetails.ActiveWarningCount,
		&userDetails.SevereWarningCount,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("user not found: %s", userID)
		}
		return nil, fmt.Errorf("failed to query user: %w", err)
	}

	// Populate nullable fields
	userDetails.IsVerified = isVerified.Valid && isVerified.Bool
	userDetails.PhoneNumber = stringPtrFromPgtypeText(phoneNumber)
	userDetails.Username = stringPtrFromPgtypeText(username)
	userDetails.Bio = stringPtrFromPgtypeText(bio)
	userDetails.AvatarURL = stringPtrFromPgtypeText(avatarURL)
	userDetails.FollowersCount = intPtrFromPgtypeInt8(followersCount)
	userDetails.FollowingCount = intPtrFromPgtypeInt8(followingCount)
	userDetails.City = stringPtrFromPgtypeText(city)
	userDetails.Province = stringPtrFromPgtypeText(province)
	userDetails.SubscriptionStatus = stringPtrFromPgtypeText(subscriptionStatus)
	userDetails.VerificationStatus = stringPtrFromPgtypeText(verificationStatus)
	userDetails.SellerPayable = int64PtrFromPgtypeInt8(sellerPayable)
	userDetails.SellerTier = stringPtrFromPgtypeText(sellerTier)
	if recoverablePaymentID.Valid {
		id, err := uuid.Parse(recoverablePaymentID.String)
		if err == nil {
			userDetails.RecoverableSubscriptionPaymentID = &id
		}
	}

	return &userDetails, nil
}

// GetUserStatus returns the current account_status of a user.
func (r *AdminRepositoryImpl) GetUserStatus(
	ctx context.Context,
	tx interface{},
	userID uuid.UUID,
) (string, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return "", fmt.Errorf("invalid transaction type")
	}

	var status string
	err := dbTx.QueryRow(ctx, "SELECT account_status FROM users WHERE id = $1", userID).Scan(&status)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", fmt.Errorf("user not found: %s", userID)
		}
		return "", fmt.Errorf("failed to query user status: %w", err)
	}

	return status, nil
}

// UpdateUserStatus updates the account_status of a user.
func (r *AdminRepositoryImpl) UpdateUserStatus(
	ctx context.Context,
	tx interface{},
	userID uuid.UUID,
	status string,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	query := `UPDATE users SET account_status = $1, updated_at = NOW() WHERE id = $2`
	result, err := dbTx.Exec(ctx, query, status, userID)
	if err != nil {
		return fmt.Errorf("failed to update user status: %w", err)
	}

	rowsAffected := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("user not found: %s", userID)
	}

	return nil
}

// UpdateUserStatusGuarded applies an account-status mutation that can reduce the
// number of active full-access admins (suspend/ban), serialized against the
// canonical full-access admin invariant.
//
// The canonical sequence is Lock → mutate → Verify, all inside the caller's
// transaction. Because the advisory lock is transaction-scoped and the count is
// recomputed from this transaction's visible state after the UPDATE, concurrent
// suspend/ban attempts cannot each observe the other as "still there" and
// together drop the count to zero. A Verify failure returns
// invariant.ErrLastFullAccessAdmin and rolls the caller's transaction back,
// leaving account_status unchanged.
func (r *AdminRepositoryImpl) UpdateUserStatusGuarded(
	ctx context.Context,
	tx interface{},
	userID uuid.UUID,
	status string,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	if err := invariant.Lock(ctx, dbTx); err != nil {
		return err
	}

	if err := r.UpdateUserStatus(ctx, dbTx, userID, status); err != nil {
		return err
	}

	return invariant.Verify(ctx, dbTx)
}

// GetDashboardMetrics returns platform metrics.
func (r *AdminRepositoryImpl) GetDashboardMetrics(
	ctx context.Context,
	tx interface{},
) (*repository.DashboardMetrics, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	var metrics repository.DashboardMetrics

	// Operational day boundary: Asia/Jakarta (WIB) calendar day.
	// DB timestamps are UTC, so convert WIB midnight to UTC for comparisons.
	// Fall back to UTC midnight only if the IANA zone is unavailable.
	today := time.Now().UTC().Truncate(24 * time.Hour)
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		nowWIB := time.Now().In(loc)
		today = time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, loc).UTC()
	}

	// Total users: all non-deleted accounts, including suspended and banned.
	// The label must not imply active-only.
	err := dbTx.QueryRow(ctx, "SELECT COUNT(*) FROM users WHERE deleted_at IS NULL").Scan(&metrics.TotalUsers)
	if err != nil {
		return nil, fmt.Errorf("failed to query total users: %w", err)
	}

	// New signups today: accounts created since WIB midnight.
	// Semantics are signups only, not user activity (no event tracking exists).
	err = dbTx.QueryRow(ctx,
		"SELECT COUNT(*) FROM users WHERE created_at >= $1 AND deleted_at IS NULL",
		today,
	).Scan(&metrics.ActiveUsersToday)
	if err != nil {
		return nil, fmt.Errorf("failed to query new signups today: %w", err)
	}

	// Active sellers
	err = dbTx.QueryRow(ctx,
		`SELECT COUNT(*)
		FROM users u
		WHERE u.account_status = 'active'
		  AND u.deleted_at IS NULL
		  AND EXISTS (
			  SELECT 1
			  FROM seller_profiles sp
			  WHERE sp.user_id = u.id
		  )
		  AND EXISTS (
			  SELECT 1
			  FROM seller_subscriptions ss
			  WHERE ss.user_id = u.id
			    AND ss.status = 'active'
			    AND ss.started_at <= CURRENT_TIMESTAMP
			    AND CURRENT_TIMESTAMP < ss.expires_at
		  )`,
	).Scan(&metrics.ActiveSellers)
	if err != nil {
		return nil, fmt.Errorf("failed to query active sellers: %w", err)
	}

	// All orders: every order row regardless of status. Label must read "All Orders".
	err = dbTx.QueryRow(ctx, "SELECT COUNT(*) FROM orders").Scan(&metrics.TotalOrders)
	if err != nil {
		return nil, fmt.Errorf("failed to query all orders: %w", err)
	}

	// Orders today: orders created since WIB midnight.
	err = dbTx.QueryRow(ctx,
		"SELECT COUNT(*) FROM orders WHERE created_at >= $1",
		today,
	).Scan(&metrics.OrdersToday)
	if err != nil {
		return nil, fmt.Errorf("failed to query orders today: %w", err)
	}

	// Open cases (canonical moderation: cases with status 'open').
	// The legacy moderation_cases table was dropped in migration 000056;
	// the canonical replacement is cases.status = 'open'.
	// Scope is intentionally cases only: appeals, warnings, and support
	// tickets are separate queues and must not be merged here.
	err = dbTx.QueryRow(ctx,
		"SELECT COUNT(*) FROM cases WHERE status = 'open'",
	).Scan(&metrics.PendingReports)
	if err != nil {
		return nil, fmt.Errorf("failed to query open cases: %w", err)
	}

	// Total revenue: single authority is the PLATFORM_REVENUE ledger account
	// balance (stored as a non-negative rupiah amount). Do not compute a
	// second revenue figure from orders.commission_amount here; the finance
	// summary owns the breakdown. Missing row means zero revenue recorded.
	err = dbTx.QueryRow(ctx,
		"SELECT COALESCE((SELECT balance FROM financial_accounts WHERE account_type = 'PLATFORM_REVENUE' AND user_id IS NULL), 0)",
	).Scan(&metrics.TotalRevenue)
	if err != nil {
		return nil, fmt.Errorf("failed to query total revenue: %w", err)
	}

	return &metrics, nil
}

// ListAuditLogs returns a paginated list of audit logs with filters applied.
func (r *AdminRepositoryImpl) ListAuditLogs(
	ctx context.Context,
	tx interface{},
	filters repository.AuditLogFilters,
) ([]repository.AuditLogEntry, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	baseQuery := `
		SELECT id, COALESCE(actor_id, '00000000-0000-0000-0000-000000000000'::uuid) AS actor_id,
		       action AS action_type, target_type, target_id, metadata,
		       occurred_at AS created_at
		FROM audit_records
		WHERE 1=1
	`

	args := []interface{}{}
	argNum := 1

	// Build filters
	if filters.AdminID != nil {
		baseQuery += fmt.Sprintf(" AND actor_id = $%d", argNum)
		args = append(args, *filters.AdminID)
		argNum++
	}

	if filters.Action != "" {
		baseQuery += fmt.Sprintf(" AND action = $%d", argNum)
		args = append(args, filters.Action)
		argNum++
	}

	if filters.TargetType != "" {
		baseQuery += fmt.Sprintf(" AND target_type = $%d", argNum)
		args = append(args, filters.TargetType)
		argNum++
	}

	if filters.TargetID != nil {
		baseQuery += fmt.Sprintf(" AND target_id = $%d", argNum)
		args = append(args, *filters.TargetID)
		argNum++
	}

	// Add sorting and pagination (always sort by created_at DESC)
	baseQuery += " ORDER BY occurred_at DESC, id DESC"
	baseQuery += fmt.Sprintf(" LIMIT $%d OFFSET $%d", argNum, argNum+1)
	args = append(args, filters.PageSize, (filters.Page-1)*filters.PageSize)

	// Execute query
	rows, err := dbTx.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query audit logs: %w", err)
	}
	defer rows.Close()

	logs := []repository.AuditLogEntry{}
	for rows.Next() {
		log, err := r.scanAuditLogEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan audit log row: %w", err)
		}
		logs = append(logs, *log)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("list audit logs scan failed: %w", rows.Err())
	}

	return logs, nil
}

// CountAuditLogs returns the total count of audit logs matching filters.
func (r *AdminRepositoryImpl) CountAuditLogs(
	ctx context.Context,
	tx interface{},
	filters repository.AuditLogFilters,
) (int, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return 0, fmt.Errorf("invalid transaction type")
	}

	countQuery := `SELECT COUNT(*) FROM audit_records WHERE 1=1`

	args := []interface{}{}
	argNum := 1

	// Build filters
	if filters.AdminID != nil {
		countQuery += fmt.Sprintf(" AND actor_id = $%d", argNum)
		args = append(args, *filters.AdminID)
		argNum++
	}

	if filters.Action != "" {
		countQuery += fmt.Sprintf(" AND action = $%d", argNum)
		args = append(args, filters.Action)
		argNum++
	}

	if filters.TargetType != "" {
		countQuery += fmt.Sprintf(" AND target_type = $%d", argNum)
		args = append(args, filters.TargetType)
		argNum++
	}

	if filters.TargetID != nil {
		countQuery += fmt.Sprintf(" AND target_id = $%d", argNum)
		args = append(args, *filters.TargetID)
		argNum++
	}

	var total int
	err := dbTx.QueryRow(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("failed to count audit logs: %w", err)
	}

	return total, nil
}

// buildWhereClauses constructs WHERE clauses for user queries.
func (r *AdminRepositoryImpl) buildWhereClauses(
	filters repository.UserListFilters,
	argNum *int,
	args *[]interface{},
) []string {
	whereClauses := []string{}

	if filters.SearchQuery != "" {
		whereClauses = append(whereClauses, fmt.Sprintf(
			"(u.email ILIKE $%d OR up.username ILIKE $%d)",
			*argNum, *argNum+1,
		))
		searchPattern := "%" + filters.SearchQuery + "%"
		*args = append(*args, searchPattern, searchPattern)
		*argNum += 2
	}

	if filters.Status != "" {
		whereClauses = append(whereClauses, fmt.Sprintf("u.account_status = $%d", *argNum))
		*args = append(*args, filters.Status)
		*argNum++
	}

	if filters.Role != "" {
		whereClauses = append(whereClauses, fmt.Sprintf("u.role = $%d", *argNum))
		*args = append(*args, filters.Role)
		*argNum++
	}

	if filters.IsAdmin != nil {
		if *filters.IsAdmin {
			whereClauses = append(whereClauses, "u.role = 'admin'")
		} else {
			whereClauses = append(whereClauses, "u.role != 'admin'")
		}
	}

	if filters.IsSuspended != nil {
		if *filters.IsSuspended {
			whereClauses = append(whereClauses, "u.account_status = 'suspended'")
		} else {
			whereClauses = append(whereClauses, "u.account_status != 'suspended'")
		}
	}

	return whereClauses
}

// validateSortField validates the sort field.
func (r *AdminRepositoryImpl) validateSortField(sortBy string) string {
	validSortFields := map[string]bool{
		"created_at": true, "updated_at": true, "email": true,
		"username": true, "account_status": true,
	}
	if !validSortFields[sortBy] {
		return "created_at"
	}
	return sortBy
}

// validateSortOrder validates the sort order.
func (r *AdminRepositoryImpl) validateSortOrder(sortOrder string) string {
	if sortOrder != "asc" && sortOrder != "desc" {
		return "desc"
	}
	return sortOrder
}

// scanUserSummary scans a UserSummary from a database row.
func (r *AdminRepositoryImpl) scanUserSummary(rows pgx.Rows) (*repository.UserSummary, error) {
	var u repository.UserSummary
	var username pgtype.Text
	var avatarURL pgtype.Text
	var phoneNumber pgtype.Text
	var isVerified pgtype.Bool

	// up.is_verified is NOT NULL on user_profiles itself, but this is a
	// LEFT JOIN — a user with no profile row at all (e.g. a directly
	// seeded/bootstrapped admin account) yields NULL for every up.*
	// column, so it must be scanned as nullable like username/phoneNumber.
	err := rows.Scan(
		&u.ID, &u.Email, &phoneNumber,
		&u.EmailVerified, &u.PhoneVerified, &u.AccountStatus,
		&u.Role, &u.CreatedAt, &u.UpdatedAt,
		&username, &avatarURL, &isVerified,
	)

	if err != nil {
		return nil, err
	}

	u.Username = stringPtrFromPgtypeText(username)
	u.AvatarURL = stringPtrFromPgtypeText(avatarURL)
	u.PhoneNumber = stringPtrFromPgtypeText(phoneNumber)
	u.IsVerified = isVerified.Valid && isVerified.Bool

	return &u, nil
}

// scanAuditLogEntry scans an AuditLogEntry from a database row.
func (r *AdminRepositoryImpl) scanAuditLogEntry(rows pgx.Rows) (*repository.AuditLogEntry, error) {
	var log repository.AuditLogEntry
	var metadata []byte

	err := rows.Scan(
		&log.ID, &log.ActorID, &log.ActionType, &log.TargetType, &log.TargetID,
		&metadata, &log.CreatedAt,
	)

	if err != nil {
		return nil, err
	}

	// Parse JSONB metadata - for now leave as nil
	// The handler/service layer will handle JSON unmarshaling if needed
	log.Metadata = nil

	return &log, nil
}

// Helper functions for null handling

func stringPtrFromPgtypeText(t pgtype.Text) *string {
	if t.Valid {
		return &t.String
	}
	return nil
}

func intPtrFromPgtypeInt8(i pgtype.Int8) *int {
	if i.Valid {
		val := int(i.Int64)
		return &val
	}
	return nil
}

func int64PtrFromPgtypeInt8(i pgtype.Int8) *int64 {
	if i.Valid {
		return &i.Int64
	}
	return nil
}
