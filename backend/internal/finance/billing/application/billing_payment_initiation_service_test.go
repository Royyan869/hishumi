package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type fakeIntentRow struct {
	scan func(dest ...any) error
	err  error
}

func (r fakeIntentRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if r.scan != nil {
		return r.scan(dest...)
	}
	return errors.New("unexpected Scan")
}

type fakeIntentTx struct {
	now    time.Time
	events *[]string
}

func recordIntentEvent(events *[]string, name string) {
	if events != nil {
		*events = append(*events, name)
	}
}

func (t *fakeIntentTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "pg_advisory_xact_lock_shared") {
		recordIntentEvent(t.events, "cutover_assert")
		return pgconn.CommandTag{}, nil
	}
	return pgconn.CommandTag{}, fmt.Errorf("unexpected Exec: %s", sql)
}

func (t *fakeIntentTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	return nil, fmt.Errorf("unexpected Query: %s", sql)
}

func (t *fakeIntentTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "promotion_cutover_freeze"):
		recordIntentEvent(t.events, "cutover_read")
		return fakeIntentRow{scan: func(dest ...any) error {
			*(dest[0].(*bool)) = false
			*(dest[1].(*int64)) = 0
			return nil
		}}
	case strings.Contains(sql, "clock_timestamp"):
		recordIntentEvent(t.events, "db_clock")
		return fakeIntentRow{scan: func(dest ...any) error {
			*(dest[0].(*time.Time)) = t.now
			return nil
		}}
	default:
		return fakeIntentRow{err: fmt.Errorf("unexpected QueryRow: %s", sql)}
	}
}

func (t *fakeIntentTx) Commit(context.Context) error   { return nil }
func (t *fakeIntentTx) Rollback(context.Context) error { return nil }

type fakeIntentTransactor struct {
	tx       *fakeIntentTx
	events   *[]string
	attempts int
}

func (t *fakeIntentTransactor) WithTx(ctx context.Context, fn func(tx db.Tx) error) error {
	t.attempts++
	recordIntentEvent(t.events, "begin_tx")
	err := fn(t.tx)
	if err != nil {
		recordIntentEvent(t.events, "rollback_tx")
		return err
	}
	recordIntentEvent(t.events, "commit_tx")
	return nil
}

type fakeBillingPaymentBillingRepository struct {
	billing *billingentity.BillingTransaction
	err     error
	events  *[]string
	txSeen  db.Tx
	calls   int
}

func (r *fakeBillingPaymentBillingRepository) GetForUpdate(_ context.Context, tx db.Tx, _ uuid.UUID) (*billingentity.BillingTransaction, error) {
	r.calls++
	r.txSeen = tx
	recordIntentEvent(r.events, "lock_billing")
	return r.billing, r.err
}

type fakeBillingPaymentRepository struct {
	active         *paymentrepo.Payment
	activeErr      error
	lockedPayment  *paymentrepo.Payment
	lockErr        error
	pending        *paymentrepo.Payment
	pendingErr     error
	markErr        error
	createErr      error
	createdPayment *paymentrepo.Payment
	events         *[]string
	inputs         []paymentrepo.CreatePaymentInput
	markedStatuses []string
	activeCalls    int
	lockCalls      int
	createCalls    int
}

func (r *fakeBillingPaymentRepository) FindActiveBillingPayment(_ context.Context, _ db.Tx, _ uuid.UUID) (*paymentrepo.Payment, error) {
	r.activeCalls++
	recordIntentEvent(r.events, "find_active")
	return r.active, r.activeErr
}

func (r *fakeBillingPaymentRepository) GetByIDForUpdate(_ context.Context, _ db.Tx, _ uuid.UUID) (*paymentrepo.Payment, error) {
	r.lockCalls++
	recordIntentEvent(r.events, "lock_payment")
	return r.lockedPayment, r.lockErr
}

func (r *fakeBillingPaymentRepository) FindPendingBillingPayment(_ context.Context, _ db.Tx, _ uuid.UUID) (*paymentrepo.Payment, error) {
	recordIntentEvent(r.events, "find_pending")
	return r.pending, r.pendingErr
}

func (r *fakeBillingPaymentRepository) MarkAsFailed(_ context.Context, _ db.Tx, _ uuid.UUID, status string) error {
	r.markedStatuses = append(r.markedStatuses, status)
	recordIntentEvent(r.events, "mark_failed_"+status)
	return r.markErr
}

func (r *fakeBillingPaymentRepository) CreatePayment(_ context.Context, _ db.Tx, input paymentrepo.CreatePaymentInput) (*paymentrepo.Payment, error) {
	r.createCalls++
	r.inputs = append(r.inputs, input)
	recordIntentEvent(r.events, "create_payment")
	if r.createErr != nil {
		return nil, r.createErr
	}
	if r.createdPayment != nil {
		return r.createdPayment, nil
	}
	return &paymentrepo.Payment{
		ID:                uuid.New(),
		UserID:            input.UserID,
		PaymentNumber:     input.PaymentNumber,
		MidtransOrderID:   input.MidtransOrderID,
		GrossAmount:       input.GrossAmount,
		ServiceFeeAmount:  input.ServiceFeeAmount,
		Status:            paymentrepo.PaymentStatusPending,
		ReferenceType:     input.ReferenceType,
		ReferenceID:       input.ReferenceID,
		PriceSnapshotID:   input.PriceSnapshotID,
		ExpiredAt:         input.ExpiredAt,
		PaymentMethodCode: input.PaymentMethodCode,
	}, nil
}

type fakePromotionFundingGuard struct {
	deadline    time.Time
	err         error
	events      *[]string
	calls       int
	txSeen      db.Tx
	billingSeen *billingentity.BillingTransaction
	nowSeen     time.Time
}

func (g *fakePromotionFundingGuard) LockPromotionContractForPayment(
	_ context.Context,
	tx db.Tx,
	billing *billingentity.BillingTransaction,
	now time.Time,
) (time.Time, error) {
	g.calls++
	g.txSeen = tx
	g.billingSeen = billing
	g.nowSeen = now
	recordIntentEvent(g.events, "guard_lock_contract")
	if g.err != nil {
		return time.Time{}, g.err
	}
	if g.deadline.IsZero() {
		return now.Add(2 * time.Hour), nil
	}
	return g.deadline, nil
}

type billingIntentFixture struct {
	service     *BillingPaymentInitiationService
	transactor  *fakeIntentTransactor
	billingRepo *fakeBillingPaymentBillingRepository
	paymentRepo *fakeBillingPaymentRepository
	guard       *fakePromotionFundingGuard
	events      *[]string
	now         time.Time
}

func newBillingIntentFixture(now time.Time) *billingIntentFixture {
	events := &[]string{}
	tx := &fakeIntentTx{now: now, events: events}
	guard := &fakePromotionFundingGuard{events: events, deadline: now.Add(2 * time.Hour)}
	f := &billingIntentFixture{
		transactor:  &fakeIntentTransactor{tx: tx, events: events},
		billingRepo: &fakeBillingPaymentBillingRepository{events: events},
		paymentRepo: &fakeBillingPaymentRepository{events: events},
		guard:       guard,
		events:      events,
		now:         now,
	}
	f.service = &BillingPaymentInitiationService{
		db:             f.transactor,
		billingRepo:    f.billingRepo,
		paymentRepo:    f.paymentRepo,
		promotionGuard: guard,
	}
	return f
}

func testBillingMethod() *paymentmethodentity.Method {
	return &paymentmethodentity.Method{
		Code:       "bank_transfer",
		Enabled:    true,
		FeeType:    paymentmethodentity.FeeTypeFlat,
		FlatAmount: money.New(4000),
	}
}

func testPendingBilling(userID uuid.UUID, gross int64) *billingentity.BillingTransaction {
	return &billingentity.BillingTransaction{
		ID:          uuid.New(),
		PayerID:     userID,
		TargetID:    uuid.New(),
		Type:        billingentity.TypePromotionContractFunding,
		GrossAmount: money.New(gross),
		Status:      billingentity.StatusPending,
	}
}

func testPendingPayment(billingID uuid.UUID, methodCode string, expiredAt time.Time) *paymentrepo.Payment {
	refID := billingID
	return &paymentrepo.Payment{
		ID:                uuid.New(),
		Status:            paymentrepo.PaymentStatusPending,
		ReferenceType:     paymentrepo.ReferenceTypeBilling,
		ReferenceID:       &refID,
		PaymentMethodCode: &methodCode,
		ExpiredAt:         expiredAt,
	}
}

func assertIntentEventsInOrder(t *testing.T, events []string, want ...string) {
	t.Helper()
	pos := 0
	for _, event := range events {
		if pos < len(want) && event == want[pos] {
			pos++
		}
	}
	if pos != len(want) {
		t.Fatalf("event order missing %q at index %d; got %v", want[pos], pos, events)
	}
}

func assertNoIntentEvent(t *testing.T, events []string, forbidden ...string) {
	t.Helper()
	for _, event := range events {
		for _, ban := range forbidden {
			if event == ban {
				t.Fatalf("unexpected event %q in %v", ban, events)
			}
		}
	}
}

func TestRunBoundedPaymentIntent_RestartsThenSucceeds(t *testing.T) {
	attempts := 0
	want := &paymentrepo.Payment{}
	got, err := runBoundedPaymentIntent(func() (*paymentrepo.Payment, error) {
		attempts++
		if attempts < 3 {
			return nil, errPaymentIntentRestart
		}
		return want, nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Fatal("expected the successful attempt result")
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
}

func TestRunBoundedPaymentIntent_Exhaustion(t *testing.T) {
	attempts := 0
	_, err := runBoundedPaymentIntent(func() (*paymentrepo.Payment, error) {
		attempts++
		return nil, errPaymentIntentRestart
	})
	if !errors.Is(err, ErrPaymentIntentContention) {
		t.Fatalf("err = %v, want ErrPaymentIntentContention", err)
	}
	if attempts != maxPaymentIntentAttempts {
		t.Fatalf("attempts = %d, want %d", attempts, maxPaymentIntentAttempts)
	}
}

func TestRunBoundedPaymentIntent_NonRestartError(t *testing.T) {
	sentinel := errors.New("billing is not pending")
	attempts := 0
	_, err := runBoundedPaymentIntent(func() (*paymentrepo.Payment, error) {
		attempts++
		return nil, sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want sentinel", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

func TestClaimBillingPaymentWithoutActive_CreatesPaymentAndPreservesLockOrder(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	method := testBillingMethod()
	f := newBillingIntentFixture(now)
	f.billingRepo.billing = billing
	f.paymentRepo.active = nil

	payment, deadline, err := f.service.claimBillingPaymentWithoutActive(context.Background(), billing.ID, userID, method)
	require.NoError(t, err)
	require.NotNil(t, payment)
	require.Equal(t, now.Add(2*time.Hour), deadline)
	require.Equal(t, deadline, payment.ExpiredAt)

	assertIntentEventsInOrder(t, *f.events,
		"cutover_assert", "cutover_read", "lock_billing", "find_active",
		"db_clock", "guard_lock_contract", "create_payment")
	assertNoIntentEvent(t, *f.events, "lock_payment", "mark_failed_expire", "mark_failed_cancel")
	require.Equal(t, 1, f.guard.calls)
	require.Equal(t, f.billingRepo.txSeen, f.guard.txSeen)
	require.Equal(t, billing, f.guard.billingSeen)
	require.Equal(t, now, f.guard.nowSeen)
	require.Len(t, f.paymentRepo.inputs, 1)
	require.Equal(t, paymentrepo.ReferenceTypeBilling, f.paymentRepo.inputs[0].ReferenceType)
	require.NotNil(t, f.paymentRepo.inputs[0].ReferenceID)
	require.Equal(t, billing.ID, *f.paymentRepo.inputs[0].ReferenceID)
}

func TestClaimBillingPaymentIntent_NewPaymentContractAndCreationFields(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	method := testBillingMethod()
	f := newBillingIntentFixture(now)
	f.billingRepo.billing = billing

	claim, err := f.service.ClaimBillingPaymentIntent(context.Background(), billing.ID, userID, method)
	require.NoError(t, err)
	require.NotNil(t, claim)
	require.NotNil(t, claim.Payment)
	require.Equal(t, now.Add(2*time.Hour), claim.Deadline)
	require.Equal(t, 1, f.paymentRepo.createCalls)
	require.Equal(t, 1, f.guard.calls)

	expectedFee, err := paymentmethodentity.CalculateFee(billing.GrossAmount, *method)
	require.NoError(t, err)
	in := f.paymentRepo.inputs[0]
	require.Equal(t, userID, in.UserID)
	require.Equal(t, expectedFee, in.ServiceFeeAmount)
	require.Equal(t, billing.GrossAmount.Add(expectedFee), in.GrossAmount)
	require.Equal(t, paymentrepo.ReferenceTypeBilling, in.ReferenceType)
	require.Equal(t, billing.ID, *in.ReferenceID)
	require.Nil(t, in.PriceSnapshotID)
	require.Equal(t, claim.Deadline, in.ExpiredAt)
	require.NotNil(t, in.PaymentMethodCode)
	require.Equal(t, "bank_transfer", *in.PaymentMethodCode)
	require.True(t, strings.HasPrefix(in.PaymentNumber, "PAY-BILL-"))
	require.True(t, strings.HasPrefix(in.MidtransOrderID, "LAB-BILL-"))
}

func TestClaimBillingPaymentWithActive_LockOrderAndPendingReuse(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	method := testBillingMethod()
	f := newBillingIntentFixture(now)
	f.billingRepo.billing = billing
	active := testPendingPayment(billing.ID, "bank_transfer", now.Add(time.Hour))
	f.paymentRepo.lockedPayment = active
	f.paymentRepo.pending = active

	payment, deadline, err := f.service.claimBillingPaymentWithActive(
		context.Background(), billing.ID, userID, method, active.ID,
	)
	require.NoError(t, err)
	require.Same(t, active, payment)
	require.Equal(t, now.Add(2*time.Hour), deadline)
	require.Empty(t, f.paymentRepo.markedStatuses)
	require.Zero(t, f.paymentRepo.createCalls)
	assertIntentEventsInOrder(t, *f.events,
		"cutover_assert", "cutover_read", "lock_payment", "lock_billing",
		"db_clock", "guard_lock_contract", "find_pending")
	require.Equal(t, 1, f.paymentRepo.lockCalls)
	require.Equal(t, 1, f.billingRepo.calls)
}

func TestClaimBillingPaymentWithoutActive_PayerOwnershipAndStatusValidation(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	method := testBillingMethod()

	t.Run("payer mismatch", func(t *testing.T) {
		f := newBillingIntentFixture(now)
		billing := testPendingBilling(uuid.New(), 20_000)
		f.billingRepo.billing = billing

		_, _, err := f.service.claimBillingPaymentWithoutActive(context.Background(), billing.ID, userID, method)
		require.ErrorIs(t, err, auth.ErrOwnerRequired)
		require.Zero(t, f.guard.calls)
		require.Zero(t, f.paymentRepo.createCalls)
	})

	t.Run("billing not pending", func(t *testing.T) {
		f := newBillingIntentFixture(now)
		billing := testPendingBilling(userID, 20_000)
		billing.Status = billingentity.StatusFailed
		f.billingRepo.billing = billing

		_, _, err := f.service.claimBillingPaymentWithoutActive(context.Background(), billing.ID, userID, method)
		require.Error(t, err)
		require.Contains(t, err.Error(), "billing is not pending")
		require.Zero(t, f.guard.calls)
		require.Zero(t, f.paymentRepo.createCalls)
	})
}

func TestClaimBillingPaymentWithActive_ReferenceIdentityMustMatchBilling(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	method := testBillingMethod()

	cases := []struct {
		name   string
		mutate func(*paymentrepo.Payment)
	}{
		{name: "wrong reference type", mutate: func(p *paymentrepo.Payment) { p.ReferenceType = paymentrepo.ReferenceTypeOrder }},
		{name: "wrong reference id", mutate: func(p *paymentrepo.Payment) { other := uuid.New(); p.ReferenceID = &other }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newBillingIntentFixture(now)
			f.billingRepo.billing = billing
			active := testPendingPayment(billing.ID, "bank_transfer", now.Add(time.Hour))
			tc.mutate(active)
			f.paymentRepo.lockedPayment = active

			_, _, err := f.service.claimBillingPaymentWithActive(context.Background(), billing.ID, userID, method, active.ID)
			require.ErrorIs(t, err, errPaymentIntentRestart)
			require.Zero(t, f.guard.calls)
			require.Zero(t, f.paymentRepo.createCalls)
		})
	}
}

func TestClaimBillingPaymentWithActive_CaptureAndChallengeRejected(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	method := testBillingMethod()

	for _, tc := range []struct {
		status  string
		wantErr error
	}{
		{paymentrepo.PaymentStatusCapture, ErrPaymentIntentProcessing},
		{paymentrepo.PaymentStatusChallenge, ErrPaymentIntentUnderReview},
	} {
		t.Run(tc.status, func(t *testing.T) {
			f := newBillingIntentFixture(now)
			f.billingRepo.billing = billing
			active := testPendingPayment(billing.ID, "bank_transfer", now.Add(time.Hour))
			active.Status = tc.status
			f.paymentRepo.lockedPayment = active

			_, _, err := f.service.claimBillingPaymentWithActive(context.Background(), billing.ID, userID, method, active.ID)
			require.ErrorIs(t, err, tc.wantErr)
			require.Zero(t, f.guard.calls)
			require.Zero(t, f.paymentRepo.createCalls)
			require.Empty(t, f.paymentRepo.markedStatuses)
		})
	}
}

func TestClaimBillingPaymentWithActive_DifferentMethodSupersedesPending(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	method := testBillingMethod()
	f := newBillingIntentFixture(now)
	f.billingRepo.billing = billing
	active := testPendingPayment(billing.ID, "qris", now.Add(time.Hour))
	f.paymentRepo.lockedPayment = active
	f.paymentRepo.pending = active

	payment, deadline, err := f.service.claimBillingPaymentWithActive(context.Background(), billing.ID, userID, method, active.ID)
	require.NoError(t, err)
	require.NotSame(t, active, payment)
	require.Equal(t, now.Add(2*time.Hour), deadline)
	require.Equal(t, []string{paymentrepo.PaymentStatusCancel}, f.paymentRepo.markedStatuses)
	require.Equal(t, 1, f.paymentRepo.createCalls)
	require.Equal(t, "bank_transfer", *f.paymentRepo.inputs[0].PaymentMethodCode)
	assertIntentEventsInOrder(t, *f.events, "mark_failed_cancel", "create_payment")
}

func TestClaimBillingPaymentWithActive_ExpiredOrNonContinuablePendingSupersedes(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	method := testBillingMethod()

	t.Run("expired", func(t *testing.T) {
		f := newBillingIntentFixture(now)
		f.billingRepo.billing = billing
		active := testPendingPayment(billing.ID, "bank_transfer", now.Add(-time.Second))
		f.paymentRepo.lockedPayment = active
		f.paymentRepo.pending = active

		payment, _, err := f.service.claimBillingPaymentWithActive(context.Background(), billing.ID, userID, method, active.ID)
		require.NoError(t, err)
		require.NotSame(t, active, payment)
		require.Equal(t, []string{paymentrepo.PaymentStatusExpire}, f.paymentRepo.markedStatuses)
		require.Equal(t, 1, f.paymentRepo.createCalls)
		assertIntentEventsInOrder(t, *f.events, "mark_failed_expire", "create_payment")
	})

	t.Run("pending continuation mismatch", func(t *testing.T) {
		f := newBillingIntentFixture(now)
		f.billingRepo.billing = billing
		active := testPendingPayment(billing.ID, "bank_transfer", now.Add(time.Hour))
		f.paymentRepo.lockedPayment = active
		f.paymentRepo.pending = nil

		payment, _, err := f.service.claimBillingPaymentWithActive(context.Background(), billing.ID, userID, method, active.ID)
		require.NoError(t, err)
		require.NotSame(t, active, payment)
		require.Equal(t, []string{paymentrepo.PaymentStatusExpire}, f.paymentRepo.markedStatuses)
		require.Equal(t, 1, f.paymentRepo.createCalls)
	})
}

func TestClaimBillingPaymentWithoutActive_DiscoveredActiveRestartsWithoutLockingPayment(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	method := testBillingMethod()
	f := newBillingIntentFixture(now)
	f.billingRepo.billing = billing
	f.paymentRepo.active = testPendingPayment(billing.ID, "bank_transfer", now.Add(time.Hour))

	_, _, err := f.service.claimBillingPaymentWithoutActive(context.Background(), billing.ID, userID, method)
	require.ErrorIs(t, err, errPaymentIntentRestart)
	assertNoIntentEvent(t, *f.events, "lock_payment", "guard_lock_contract", "create_payment")
	require.Zero(t, f.paymentRepo.lockCalls)
	require.Zero(t, f.guard.calls)
	require.Zero(t, f.paymentRepo.createCalls)
}

func TestClaimBillingPaymentIntent_UniqueViolationRetriesBoundedAndExhausts(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	method := testBillingMethod()
	f := newBillingIntentFixture(now)
	f.billingRepo.billing = billing
	f.paymentRepo.createErr = errors.New("duplicate key value violates unique constraint (23505)")

	claim, err := f.service.ClaimBillingPaymentIntent(context.Background(), billing.ID, userID, method)
	require.Nil(t, claim)
	require.ErrorIs(t, err, ErrPaymentIntentContention)
	require.Equal(t, 3, f.paymentRepo.createCalls, "only the bounded restart loop may retry unique-violation races")
}

func TestClaimBillingPaymentIntent_PromotionGuardErrorPropagates(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	method := testBillingMethod()
	guardErr := errors.New("promotion campaign is not approved")
	f := newBillingIntentFixture(now)
	f.billingRepo.billing = billing
	f.guard.err = guardErr

	claim, err := f.service.ClaimBillingPaymentIntent(context.Background(), billing.ID, userID, method)
	require.Nil(t, claim)
	require.ErrorIs(t, err, guardErr)
	require.Equal(t, 1, f.guard.calls)
	require.Zero(t, f.paymentRepo.createCalls)
}

func TestClaimBillingPaymentWithoutActive_NonPromotionDeadlineUses24HoursWithoutGuard(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	billing := testPendingBilling(userID, 20_000)
	billing.Type = billingentity.Type("other_billing")
	method := testBillingMethod()
	f := newBillingIntentFixture(now)
	f.billingRepo.billing = billing

	payment, deadline, err := f.service.claimBillingPaymentWithoutActive(context.Background(), billing.ID, userID, method)
	require.NoError(t, err)
	require.NotNil(t, payment)
	require.Equal(t, now.Add(24*time.Hour), deadline)
	require.Equal(t, deadline, f.paymentRepo.inputs[0].ExpiredAt)
	require.Zero(t, f.guard.calls, "non-promotion billing must not consult promotion guard")
}

func TestCurrentDBTime_UsesDatabaseClock(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	f := newBillingIntentFixture(now)

	got, err := f.service.CurrentDBTime(context.Background())
	require.NoError(t, err)
	require.Equal(t, now, got)
	require.Equal(t, 1, f.transactor.attempts)
	require.Len(t, *f.events, 3)
	assertIntentEventsInOrder(t, *f.events, "begin_tx", "db_clock", "commit_tx")
}
