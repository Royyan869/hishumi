package application

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/google/uuid"
	sellerEntity "github.com/hishumi/backend/internal/commerce/seller/entity"
	sellerRepo "github.com/hishumi/backend/internal/commerce/seller/repository"
	subscriptionEntity "github.com/hishumi/backend/internal/commerce/subscription/entity"
	financeApp "github.com/hishumi/backend/internal/finance/application"
	financeRepo "github.com/hishumi/backend/internal/finance/repository"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	userEntity "github.com/hishumi/backend/internal/identity/user/domain/entity"
	paymentRepository "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type processLedgerRepo struct {
	createCalls int
	calls       []processLedgerTxn
}

// processLedgerTxn captures one CreateTransaction invocation so PMF-02 tests
// can prove which accounts moved, by how much, and under which idempotency key.
type processLedgerTxn struct {
	idempotencyKey string
	referenceType  string
	referenceID    uuid.UUID
	orderID        *uuid.UUID
	paymentID      *uuid.UUID
	entries        []financeRepo.Entry
}

func (m *processLedgerRepo) CreateTransaction(
	_ context.Context,
	_ db.Tx,
	idempotencyKey string,
	referenceType string,
	referenceID uuid.UUID,
	orderID *uuid.UUID,
	paymentID *uuid.UUID,
	entries []financeRepo.Entry,
) (bool, uuid.UUID, error) {
	m.createCalls++
	m.calls = append(m.calls, processLedgerTxn{
		idempotencyKey: idempotencyKey,
		referenceType:  referenceType,
		referenceID:    referenceID,
		orderID:        orderID,
		paymentID:      paymentID,
		entries:        entries,
	})
	return true, uuid.New(), nil
}

func (m *processLedgerRepo) GetAccountBalance(context.Context, db.Tx, uuid.UUID) (money.Money, error) {
	return money.Zero(), nil
}

func (m *processLedgerRepo) GetAccountBalanceForUpdate(context.Context, db.Tx, uuid.UUID) (money.Money, error) {
	return money.Zero(), nil
}

// GetSystemAccountID returns a deterministic id derived from the canonical
// account name, so tests can assert exactly which account moved. It previously
// returned uuid.New() per call, which made account-level assertions impossible.
func (m *processLedgerRepo) GetSystemAccountID(_ context.Context, _ db.Tx, accountType string) (uuid.UUID, error) {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(accountType)), nil
}

func (m *processLedgerRepo) GetUserAccountID(context.Context, db.Tx, string, uuid.UUID) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (m *processLedgerRepo) GetOrCreateUserAccount(context.Context, db.Tx, string, uuid.UUID) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (m *processLedgerRepo) CountTransactionsByEntityID(context.Context, db.Tx, uuid.UUID) (int, error) {
	return 0, nil
}

func (m *processLedgerRepo) GetSellerEarningsLedger(context.Context, db.Tx, uuid.UUID) (int64, int64, error) {
	return 0, 0, nil
}

type processPaymentRepo struct {
	payment *paymentRepository.Payment
}

func (r *processPaymentRepo) GetByIDForUpdate(context.Context, db.Tx, uuid.UUID) (*paymentRepository.Payment, error) {
	return r.payment, nil
}

type processSellerRepo struct {
	profile     *sellerEntity.SellerProfile
	lockCalls   int
	ensureCalls int
}

func (r *processSellerRepo) InsertProfileTx(context.Context, db.Tx, *sellerEntity.SellerProfile) error {
	return nil
}

func (r *processSellerRepo) GetByUserID(context.Context, db.Tx, uuid.UUID) (*sellerEntity.SellerProfile, error) {
	return r.profile, nil
}

func (r *processSellerRepo) GetByUserIDForUpdate(context.Context, db.Tx, uuid.UUID) (*sellerEntity.SellerProfile, error) {
	r.lockCalls++
	return r.profile, nil
}

func (r *processSellerRepo) EnsureProfileExistsTx(context.Context, db.Tx, uuid.UUID, string) (*sellerEntity.SellerProfile, error) {
	r.ensureCalls++
	return r.profile, nil
}

func (r *processSellerRepo) EnsureProfileExistsTxWithImage(context.Context, db.Tx, uuid.UUID, string, *string) (*sellerEntity.SellerProfile, error) {
	r.ensureCalls++
	return r.profile, nil
}

func (r *processSellerRepo) UpdateSellerProfileTx(context.Context, db.Tx, uuid.UUID, *string, *string, *int64) (*sellerEntity.SellerProfile, error) {
	return r.profile, nil
}

func (r *processSellerRepo) GetByIDForUpdate(context.Context, db.Tx, uuid.UUID) (*sellerEntity.SellerProfile, error) {
	return nil, nil
}

func (r *processSellerRepo) UpdateTierTx(context.Context, db.Tx, uuid.UUID, sellerEntity.Tier) error {
	return nil
}

func (r *processSellerRepo) UpsertReputationStateTx(context.Context, db.Tx, *sellerEntity.SellerReputationState) error {
	return nil
}

func (r *processSellerRepo) GetReputationStateForUpdate(context.Context, db.Tx, uuid.UUID) (*sellerEntity.SellerReputationState, error) {
	return nil, nil
}

func (r *processSellerRepo) GetReputationState(context.Context, db.Tx, uuid.UUID) (*sellerEntity.SellerReputationState, error) {
	return nil, nil
}

func (r *processSellerRepo) ClaimStoreImageCleanup(context.Context, db.Tx, uuid.UUID, string) (bool, error) {
	return false, nil
}

func (r *processSellerRepo) ReleaseStoreImageCleanup(context.Context, db.Tx, uuid.UUID, string) error {
	return nil
}

func (r *processSellerRepo) GetAllActiveStoreImageKeys(context.Context, db.Tx) (map[string]uuid.UUID, error) {
	return nil, nil
}

func (r *processSellerRepo) GetClaimedStoreImageKeys(context.Context, db.Tx) ([]sellerRepo.StoreImageClaim, error) {
	return nil, nil
}

type processSubscriptionRepo struct {
	chainEnd  *subscriptionEntity.SellerSubscription
	inserted  []*subscriptionEntity.SellerSubscription
	insertErr error
}

func (r *processSubscriptionRepo) InsertTx(_ context.Context, tx db.Tx, s *subscriptionEntity.SellerSubscription) error {
	r.inserted = append(r.inserted, s)
	if ptx, ok := tx.(*processPaymentTx); ok {
		ptx.markInserted(s.PaymentID)
	}
	return r.insertErr
}

func (r *processSubscriptionRepo) UpdateStatusTx(context.Context, db.Tx, uuid.UUID, subscriptionEntity.Status, subscriptionEntity.Status) error {
	return nil
}

func (r *processSubscriptionRepo) GetByIDForUpdate(context.Context, db.Tx, uuid.UUID) (*subscriptionEntity.SellerSubscription, error) {
	return nil, nil
}

func (r *processSubscriptionRepo) GetByID(context.Context, db.Tx, uuid.UUID) (*subscriptionEntity.SellerSubscription, error) {
	return nil, nil
}

func (r *processSubscriptionRepo) GetLatestByUserID(context.Context, db.Tx, uuid.UUID) (*subscriptionEntity.SellerSubscription, error) {
	return nil, nil
}

func (r *processSubscriptionRepo) GetMostRecentByUserID(context.Context, db.Tx, uuid.UUID) (*subscriptionEntity.SellerSubscription, error) {
	return nil, nil
}

func (r *processSubscriptionRepo) GetLatestByUserIDForUpdate(context.Context, db.Tx, uuid.UUID) (*subscriptionEntity.SellerSubscription, error) {
	return r.chainEnd, nil
}

func (r *processSubscriptionRepo) GetActiveByUserID(context.Context, db.Tx, uuid.UUID) (*subscriptionEntity.SellerSubscription, error) {
	return nil, nil
}

func (r *processSubscriptionRepo) FetchActiveExpiredBatch(context.Context, db.Tx, time.Time, int) ([]*subscriptionEntity.SellerSubscription, error) {
	return nil, nil
}

func (r *processSubscriptionRepo) FetchActiveExpiredBatchIDs(context.Context, db.Tx, time.Time, int) ([]uuid.UUID, error) {
	return nil, nil
}

func (r *processSubscriptionRepo) GetActiveConfig(context.Context, db.Tx) (*subscriptionEntity.SellerSubscriptionConfig, error) {
	return nil, nil
}

func (r *processSubscriptionRepo) UpdateConfigTx(context.Context, db.Tx, uuid.UUID, int64, int, int, bool) error {
	return nil
}

type processUserRepo struct {
	user    *userEntity.User
	profile *userEntity.UserProfile
}

func (r *processUserRepo) GetByIDForUpdate(context.Context, db.Tx, uuid.UUID) (*userEntity.User, error) {
	return r.user, nil
}

func (r *processUserRepo) GetProfileByID(context.Context, db.Tx, uuid.UUID) (*userEntity.UserProfile, error) {
	return r.profile, nil
}

type processAddressRepo struct {
	primary *addressEntity.Address
}

func (r *processAddressRepo) GetPrimaryByUserID(context.Context, db.Tx, uuid.UUID) (*addressEntity.Address, error) {
	return r.primary, nil
}

type processPaymentTx struct {
	paymentID uuid.UUID
	inserted  map[uuid.UUID]bool
}

func newProcessPaymentTx(paymentID uuid.UUID) *processPaymentTx {
	return &processPaymentTx{
		paymentID: paymentID,
		inserted:  map[uuid.UUID]bool{},
	}
}

func (t *processPaymentTx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "SELECT id FROM payments WHERE id = $1 FOR UPDATE"):
		return &processRow{values: []any{t.paymentID}}
	case strings.Contains(sql, "SELECT COUNT(*) FROM seller_subscriptions WHERE payment_id = $1"):
		count := 0
		if len(args) > 0 {
			if paymentID, ok := args[0].(uuid.UUID); ok && t.inserted[paymentID] {
				count = 1
			}
		}
		return &processRow{values: []any{count}}
	default:
		return &processRow{err: fmt.Errorf("unexpected query: %s", sql)}
	}
}

func (t *processPaymentTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, fmt.Errorf("unexpected query")
}

func (t *processPaymentTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (t *processPaymentTx) Commit(context.Context) error   { return nil }
func (t *processPaymentTx) Rollback(context.Context) error { return nil }

func (t *processPaymentTx) markInserted(paymentID uuid.UUID) {
	t.inserted[paymentID] = true
}

type processRow struct {
	values []any
	err    error
}

func (r *processRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != len(r.values) {
		return fmt.Errorf("scan arity mismatch: got %d want %d", len(dest), len(r.values))
	}
	for i, value := range r.values {
		switch d := dest[i].(type) {
		case *uuid.UUID:
			*d = value.(uuid.UUID)
		case *int:
			*d = value.(int)
		case *int64:
			*d = value.(int64)
		case *time.Time:
			*d = value.(time.Time)
		case *string:
			*d = value.(string)
		case *bool:
			*d = value.(bool)
		default:
			return fmt.Errorf("unsupported scan destination %T", dest[i])
		}
	}
	return nil
}

func newProcessFinanceService(t *testing.T, ledger *processLedgerRepo) *financeApp.FinanceService {
	t.Helper()

	svc := financeApp.NewFinanceService()
	field := reflect.ValueOf(svc).Elem().FieldByName("ledgerRepo")
	require.True(t, field.IsValid(), "ledgerRepo field should exist")
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(reflect.ValueOf(ledger))
	return svc
}

func newProcessOnboardingService(userRepo *processUserRepo, sellerRepo *processSellerRepo, addressRepo *processAddressRepo) *SellerOnboardingService {
	return NewSellerOnboardingService(userRepo, sellerRepo, addressRepo)
}

func newProcessServiceForStacking(
	t *testing.T,
	paidAt time.Time,
	chainEnd time.Time,
) (*SellerSubscriptionPaymentService, *processSubscriptionRepo, *processLedgerRepo, *processPaymentTx) {
	t.Helper()

	userID := uuid.New()
	paymentID := uuid.New()

	userPhone := "+628123456789"
	username := "seller-001"
	bio := "seller bio"

	onboardingSellerProfile := &sellerEntity.SellerProfile{
		ID:        uuid.New(),
		UserID:    userID,
		StoreName: "Toko HiShumi",
	}

	onboardingService := newProcessOnboardingService(
		&processUserRepo{
			user: &userEntity.User{
				ID:            userID,
				PhoneNumber:   &userPhone,
				EmailVerified: true,
			},
			profile: &userEntity.UserProfile{
				UserID:   userID,
				Username: &username,
				Bio:      &bio,
			},
		},
		&processSellerRepo{profile: onboardingSellerProfile},
		&processAddressRepo{
			primary: &addressEntity.Address{
				ID:        uuid.New(),
				UserID:    userID,
				IsPrimary: true,
			},
		},
	)

	durationDays := 365
	payment := &paymentRepository.Payment{
		ID:                       paymentID,
		UserID:                   userID,
		Status:                   paymentRepository.PaymentStatusSettlement,
		ReferenceType:            paymentRepository.ReferenceTypeSubscription,
		PaidAt:                   &paidAt,
		ExpiredAt:                paidAt.Add(24 * time.Hour),
		MidtransOrderID:          "LAB-SUB-STACK",
		GrossAmount:              money.New(70000),
		ServiceFeeAmount:         money.Zero(),
		SubscriptionDurationDays: &durationDays,
	}

	subRepo := &processSubscriptionRepo{
		chainEnd: &subscriptionEntity.SellerSubscription{
			UserID:    userID,
			ExpiresAt: chainEnd,
		},
	}
	sellerRepo := &processSellerRepo{
		profile: &sellerEntity.SellerProfile{
			ID:        uuid.New(),
			UserID:    userID,
			StoreName: "Toko HiShumi",
		},
	}
	ledger := &processLedgerRepo{}
	financeService := newProcessFinanceService(t, ledger)

	svc := NewSellerSubscriptionPaymentService(
		nil,
		&processPaymentRepo{payment: payment},
		subRepo,
		sellerRepo,
		nil,
		onboardingService,
		financeService,
		&mockOutboxRepo{},
	)

	return svc, subRepo, ledger, newProcessPaymentTx(paymentID)
}

func TestProcessSuccessfulPaymentTx_StacksAtChainEnd(t *testing.T) {
	type testCase struct {
		name          string
		paidAt        time.Time
		chainEnd      time.Time
		wantStart     time.Time
		wantExpiresAt time.Time
	}

	cases := []testCase{
		{
			name:          "chain end dominates earlier payment activation",
			paidAt:        time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
			chainEnd:      time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
			wantStart:     time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
			wantExpiresAt: time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:          "payment activation dominates when it is later than chain end",
			paidAt:        time.Date(2027, 3, 10, 10, 0, 0, 0, time.UTC),
			chainEnd:      time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
			wantStart:     time.Date(2027, 3, 10, 10, 0, 0, 0, time.UTC),
			wantExpiresAt: time.Date(2028, 3, 9, 10, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, subRepo, ledger, tx := newProcessServiceForStacking(t, tc.paidAt, tc.chainEnd)
			userID := subRepo.chainEnd.UserID
			paymentID := uuid.New()
			tx.paymentID = paymentID
			durationDays := 365
			svc.paymentRepo = &processPaymentRepo{
				payment: &paymentRepository.Payment{
					ID:                       paymentID,
					UserID:                   userID,
					Status:                   paymentRepository.PaymentStatusSettlement,
					ReferenceType:            paymentRepository.ReferenceTypeSubscription,
					PaidAt:                   &tc.paidAt,
					ExpiredAt:                tc.paidAt.Add(24 * time.Hour),
					MidtransOrderID:          "LAB-SUB-STACK",
					GrossAmount:              money.New(70000),
					ServiceFeeAmount:         money.Zero(),
					SubscriptionDurationDays: &durationDays,
				},
			}
			subRepo.chainEnd = &subscriptionEntity.SellerSubscription{
				UserID:    userID,
				ExpiresAt: tc.chainEnd,
			}
			tx.inserted = map[uuid.UUID]bool{}

			err := svc.ProcessSuccessfulPaymentTx(context.Background(), tx, paymentID, userID, "provider-event-1")
			require.NoError(t, err)

			require.Len(t, subRepo.inserted, 1)
			inserted := subRepo.inserted[0]
			assert.Equal(t, tc.wantStart, inserted.StartedAt)
			assert.Equal(t, tc.wantExpiresAt, inserted.ExpiresAt)
			assert.Equal(t, int64(70000), inserted.AmountPaid.Int64()) // principal only (fee=0)
			assert.Equal(t, 365, inserted.DurationDays)
			assert.Equal(t, paymentID, inserted.PaymentID)
			assert.Equal(t, 1, ledger.createCalls) // subscription revenue only (fee=0 → no-op)
		})
	}
}

func TestProcessSuccessfulPaymentTx_ReplaySkipsSecondInterval(t *testing.T) {
	paidAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	chainEnd := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

	svc, subRepo, ledger, tx := newProcessServiceForStacking(t, paidAt, chainEnd)
	userID := subRepo.chainEnd.UserID
	paymentID := uuid.New()
	tx.paymentID = paymentID
	durationDays := 365
	svc.paymentRepo = &processPaymentRepo{
		payment: &paymentRepository.Payment{
			ID:                       paymentID,
			UserID:                   userID,
			Status:                   paymentRepository.PaymentStatusSettlement,
			ReferenceType:            paymentRepository.ReferenceTypeSubscription,
			PaidAt:                   &paidAt,
			ExpiredAt:                paidAt.Add(24 * time.Hour),
			MidtransOrderID:          "LAB-SUB-REPLAY",
			GrossAmount:              money.New(70000),
			ServiceFeeAmount:         money.Zero(),
			SubscriptionDurationDays: &durationDays,
		},
	}

	err := svc.ProcessSuccessfulPaymentTx(context.Background(), tx, paymentID, userID, "provider-event-1")
	require.NoError(t, err)
	require.Len(t, subRepo.inserted, 1)
	require.Equal(t, 1, ledger.createCalls) // subscription revenue only (fee=0 → no-op)

	err = svc.ProcessSuccessfulPaymentTx(context.Background(), tx, paymentID, userID, "provider-event-1")
	require.NoError(t, err)
	require.Len(t, subRepo.inserted, 1, "duplicate replay must not mint a second interval")
	require.Equal(t, 1, ledger.createCalls, "duplicate replay must not book revenue twice")
}
