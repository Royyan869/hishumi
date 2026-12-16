//go:build integration

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	sellerrepository "github.com/hishumi/backend/internal/commerce/seller/infrastructure/repository"
	subscriptionapp "github.com/hishumi/backend/internal/commerce/subscription/application"
	subscriptionrepository "github.com/hishumi/backend/internal/commerce/subscription/infrastructure/repository"
	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	addressrepository "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	userapp "github.com/hishumi/backend/internal/identity/user/application"
	userrepoimpl "github.com/hishumi/backend/internal/identity/user/infrastructure/repository"
	paymentrepoimpl "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	outboxrepoimpl "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// ============================================================================
// SELLER ACTIVATION END-TO-END (backend + real PostgreSQL)
//
// Proves the canonical chain in ONE session against a real database:
//
//   settled subscription payment
//     -> SellerSubscriptionPaymentService.ProcessSuccessfulPayment
//        (onboarding gate + chain-end + ledger + subscription insert)
//     -> seller_subscriptions row status='active'
//     -> GET /users/me (real UserProfileService over the real DB)
//     -> has_seller_profile=true, seller_subscription_status='active',
//        has_market_authority=true
//
// Negative legs prove: never-paid (store data only) and pending/denied
// payments grant neither Seller identity nor market authority.
//
// The live Midtrans gateway/webhook is NOT exercised here (no sandbox key);
// the settled payment row is the canonical input the webhook produces.
// ============================================================================

type sellerActivationE2E struct {
	tdb      *testdb.TestDB
	handler  *UserHandler
	activate *subscriptionapp.SellerSubscriptionPaymentService
}

func setupSellerActivationE2E(t *testing.T) *sellerActivationE2E {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	cfg, err := config.Load()
	require.NoError(t, err)

	appDB, err := db.New(context.Background(), db.Config{ConnString: cfg.Database.GetTestDSN()})
	require.NoError(t, err)
	t.Cleanup(func() { appDB.Close() })

	userRepo := userrepoimpl.NewUserRepository(appDB)
	sellerRepo := sellerrepository.NewSellerRepository()
	subscriptionRepo := subscriptionrepository.NewSellerSubscriptionRepository()
	addressRepo := addressrepository.NewAddressRepository()

	profileService := userapp.NewUserProfileService(userRepo, sellerRepo, subscriptionRepo, nil, nil, appDB)
	handler := NewUserHandler(profileService, appDB, zap.NewNop())

	// Real onboarding gate (email/phone/profile/address/seller-profile) +
	// real settlement processor, both over the real repository stack.
	onboarding := subscriptionapp.NewSellerOnboardingService(userRepo, sellerRepo, addressRepo)
	activate := subscriptionapp.NewSellerSubscriptionPaymentService(
		appDB,
		paymentrepoimpl.NewPaymentRepository(),
		subscriptionRepo,
		sellerRepo,
		userRepo,
		onboarding,
		financeapp.NewFinanceService(),
		outboxrepoimpl.NewOutboxRepository(nil),
	)

	return &sellerActivationE2E{tdb: tdb, handler: handler, activate: activate}
}

// seedLedgerAccounts creates the platform+settlement accounts the subscription
// activation ledger writes against.
func (e *sellerActivationE2E) seedLedgerAccounts(t *testing.T, ctx context.Context) {
	t.Helper()
	require.NoError(t, e.tdb.WithTx(ctx, func(tx db.Tx) error {
		accounts := []struct {
			kind    string
			name    string
			balance int64
		}{
			{finance.AccountPlatformRevenue, "Platform Revenue", 0},
			{finance.AccountBankSettlement, "Bank Settlement", 1_000_000_000},
		}
		for _, a := range accounts {
			if _, err := tx.Exec(ctx, `
				INSERT INTO financial_accounts (
					id, user_id, account_type, balance, currency, name, is_active, created_at, updated_at
				) VALUES ($1, NULL, $2, $3, 'IDR', $4, true, NOW(), NOW())
				ON CONFLICT DO NOTHING
			`, uuid.New(), a.kind, a.balance, a.name); err != nil {
				return err
			}
		}
		return nil
	}))
}

// seedOnboardedSeller creates a user that passes the canonical onboarding gate:
// verified email+phone, profile username, a primary address, and a seller
// profile (store DATA). It does NOT create any subscription.
func (e *sellerActivationE2E) seedOnboardedSeller(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	phone := "+628123456789"

	require.NoError(t, e.tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_number, phone_verified, account_status, role, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), $4, true, 'active', 'user', NOW(), NOW())
		`, userID, "fb-"+userID.String(), userID.String()+"@e2e.test", phone); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_profiles (user_id, username, followers_count, following_count, created_at, updated_at)
			VALUES ($1, $2, 0, 0, NOW(), NOW())
		`, userID, "e2e_"+userID.String()[:8]); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO seller_profiles (id, user_id, store_name, tier, created_at, updated_at)
			VALUES ($1, $2, 'E2E Store', 'basic', NOW(), NOW())
		`, uuid.New(), userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO addresses (
				id, user_id, nickname,
				province_id, province_name, city_id, city_name,
				district_id, district_name, village_id, village_name,
				street_address, postal_code, latitude, longitude, notes,
				is_primary, is_available_for_checkout, created_at, updated_at
			) VALUES (
				$1, $2, 'Rumah',
				'34', 'DI Yogyakarta', '3404', 'Kabupaten Sleman',
				'340412', 'Ngaglik', '3404122002', 'Minomartani',
				'Jl E2E No. 1', '55581', -7.7956, 110.3695, '',
				true, true, NOW(), NOW()
			)
		`, uuid.New(), userID); err != nil {
			return err
		}
		return nil
	}))
	return userID
}

// createSubscriptionPayment inserts a subscription payment row and returns its
// id. status is applied verbatim (settlement/pending/deny); paidAt is only set
// when provided (a settled payment requires it).
func (e *sellerActivationE2E) createSubscriptionPayment(
	t *testing.T, ctx context.Context, userID uuid.UUID, status string, paidAt *time.Time,
) uuid.UUID {
	t.Helper()
	var paymentID uuid.UUID
	require.NoError(t, e.tdb.WithTx(ctx, func(tx db.Tx) error {
		referenceID := uuid.New()
		durationDays := 365
		p, err := paymentrepoimpl.NewPaymentRepository().CreatePayment(ctx, tx, paymentrepoimpl.CreatePaymentInput{
			UserID:                   userID,
			PaymentNumber:            "E2E-" + uuid.NewString(),
			MidtransOrderID:          "e2e-" + uuid.NewString(),
			GrossAmount:              money.New(70000),
			ServiceFeeAmount:         money.Zero(),
			ReferenceType:            paymentrepoimpl.ReferenceTypeSubscription,
			ReferenceID:              &referenceID,
			ExpiredAt:                time.Now().Add(24 * time.Hour),
			SubscriptionDurationDays: &durationDays,
		})
		if err != nil {
			return err
		}
		paymentID = p.ID

		q := `UPDATE payments SET status = $1, transaction_id = $2, payment_type = 'settlement', updated_at = NOW()`
		args := []any{status, "txn-" + uuid.NewString()}
		if paidAt != nil {
			q += ", paid_at = $3 WHERE id = $4"
			args = append(args, *paidAt, paymentID)
		} else {
			q += " WHERE id = $3"
			args = append(args, paymentID)
		}
		_, err = tx.Exec(ctx, q, args...)
		return err
	}))
	return paymentID
}

func (e *sellerActivationE2E) activeSubscriptionCount(t *testing.T, ctx context.Context, userID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, e.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM seller_subscriptions WHERE user_id = $1 AND status = 'active'`,
		userID).Scan(&n))
	return n
}

// fetchMyProfile invokes the real GET /users/me handler and returns the parsed
// `data` object.
func (e *sellerActivationE2E) fetchMyProfile(t *testing.T, userID uuid.UUID) map[string]any {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, err := http.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	require.NoError(t, err)
	c.Request = req
	c.Set("user_id", userID)

	e.handler.GetMyProfile(c)
	require.Equal(t, http.StatusOK, w.Code, "body=%s", w.Body.String())

	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data, ok := body["data"].(map[string]any)
	require.True(t, ok, "response shape: %v", body)
	return data
}

func userField(t *testing.T, data map[string]any) map[string]any {
	t.Helper()
	user, ok := data["user"].(map[string]any)
	require.True(t, ok, "response data: %v", data)
	return user
}

func TestSellerActivationE2E_SettledPaymentGrantsMarketAuthority(t *testing.T) {
	e := setupSellerActivationE2E(t)
	ctx := context.Background()

	e.seedLedgerAccounts(t, ctx)
	userID := e.seedOnboardedSeller(t, ctx)

	// Before activation: store data saved, but plain user.
	before := userField(t, e.fetchMyProfile(t, userID))
	assert.Equal(t, false, before["has_seller_profile"], "never-paid user must not be a Seller")
	assert.Equal(t, "none", before["seller_subscription_status"])
	assert.Equal(t, false, before["has_market_authority"])
	assert.Nil(t, before["store_name"], "store data must not surface before activation")

	// Settled payment -> canonical activation.
	paidAt := time.Now().UTC().Add(-time.Minute)
	paymentID := e.createSubscriptionPayment(t, ctx, userID, paymentrepoimpl.PaymentStatusSettlement, &paidAt)
	require.NoError(t, e.activate.ProcessSuccessfulPayment(ctx, paymentID, userID, "e2e-provider-event"))

	// Subscription row persisted as active.
	require.Equal(t, 1, e.activeSubscriptionCount(t, ctx, userID), "active subscription must be persisted")

	// /users/me now reports Seller identity + market authority.
	after := userField(t, e.fetchMyProfile(t, userID))
	assert.Equal(t, true, after["has_seller_profile"])
	assert.Equal(t, "active", after["seller_subscription_status"])
	assert.Equal(t, true, after["has_market_authority"])
	assert.Equal(t, "E2E Store", after["store_name"], "store identity surfaces once activated")

	// Canonical market-authority predicate agrees (the gate For Sale/Auction use).
	checker := auth.NewRoleCheckerDB(db.NewFromPool(e.tdb.Pool()), nil)
	ok, err := checker.HasActiveSellerCapability(ctx, userID)
	require.NoError(t, err)
	assert.True(t, ok, "activated seller must hold market capability")
}

func TestSellerActivationE2E_PendingAndDeniedPaymentsGrantNothing(t *testing.T) {
	statuses := []string{paymentrepoimpl.PaymentStatusPending, paymentrepoimpl.PaymentStatusDeny}

	for _, status := range statuses {
		t.Run(status, func(t *testing.T) {
			e := setupSellerActivationE2E(t)
			ctx := context.Background()

			e.seedLedgerAccounts(t, ctx)
			userID := e.seedOnboardedSeller(t, ctx)

			paymentID := e.createSubscriptionPayment(t, ctx, userID, status, nil)
			// A non-settled payment must not activate: processing errors and
			// writes no subscription.
			require.Error(t, e.activate.ProcessSuccessfulPayment(ctx, paymentID, userID, "e2e-"+status))
			assert.Equal(t, 0, e.activeSubscriptionCount(t, ctx, userID))

			user := userField(t, e.fetchMyProfile(t, userID))
			assert.Equal(t, false, user["has_seller_profile"])
			assert.Equal(t, "none", user["seller_subscription_status"])
			assert.Equal(t, false, user["has_market_authority"])

			checker := auth.NewRoleCheckerDB(db.NewFromPool(e.tdb.Pool()), nil)
			ok, err := checker.HasActiveSellerCapability(ctx, userID)
			require.NoError(t, err)
			assert.False(t, ok, "unsettled payment must not grant market capability")
		})
	}
}

func TestSellerActivationE2E_ExpiredSellerKeepsIdentityWithoutAuthority(t *testing.T) {
	e := setupSellerActivationE2E(t)
	ctx := context.Background()

	userID := e.seedOnboardedSeller(t, ctx)
	now := time.Now().UTC()
	require.NoError(t, e.tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO seller_subscriptions (
				id, user_id, status, started_at, expires_at,
				duration_days, amount_paid, currency, payment_id, created_at, updated_at
			) VALUES ($1, $2, 'expired', $3, $4, 365, 70000, 'IDR', $5, $3, $3)
		`, uuid.New(), userID, now.Add(-400*24*time.Hour), now.Add(-35*24*time.Hour), uuid.New())
		return err
	}))

	user := userField(t, e.fetchMyProfile(t, userID))
	assert.Equal(t, true, user["has_seller_profile"], "expired seller keeps Seller identity")
	assert.Equal(t, "expired", user["seller_subscription_status"])
	assert.Equal(t, false, user["has_market_authority"], "expired seller has no market authority")
}
