package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	bankaccountrepo "github.com/hishumi/backend/internal/finance/bankaccount/infrastructure/repository"
	"github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// captureWithdrawalAuthority records the amounts passed to the canonical
// reserve path so tests can prove which fee snapshot was used.
type captureWithdrawalAuthority struct {
	noopWithdrawalAuthority
	requestAmounts []int64
	requestFees    []int64
}

func (c *captureWithdrawalAuthority) RecordWithdrawalRequest(_ context.Context, _ db.Tx, _ uuid.UUID, amount, feeAmount int64, _ uuid.UUID) error {
	c.requestAmounts = append(c.requestAmounts, amount)
	c.requestFees = append(c.requestFees, feeAmount)
	return nil
}

// countingTx counts Exec calls and captures INSERT INTO withdrawals
// arguments so tests can prove that an invalid request wrote nothing.
type countingTx struct {
	mockTx
	execs         int
	withdrawalFee []any
}

func (c *countingTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	c.execs++
	if strings.Contains(strings.ToLower(sql), "insert into withdrawals") {
		c.withdrawalFee = append([]any(nil), args...)
	}
	if c.mockTx.ExecFunc != nil {
		return c.mockTx.ExecFunc(ctx, sql, args...)
	}
	return pgconn.NewCommandTag("1"), nil
}

func buildCountingService(t *testing.T, fee int64) (*WithdrawService, uuid.UUID, *captureWithdrawalAuthority, *countingTx) {
	t.Helper()

	sellerID := uuid.New()
	bankID := uuid.New()
	now := time.Now().UTC()

	ct := &countingTx{}
	ct.mockTx.QueryRowFunc = func(ctx context.Context, sql string, args ...any) pgx.Row {
		switch {
		case strings.Contains(sql, "FROM bank_accounts"):
			return &extendedMockRow{values: []any{
				bankID,
				sellerID,
				"BCA",
				"BCA",
				"1234567890",
				"Penjual Satu",
				true,
				"active",
				(*time.Time)(nil),
				now,
				now,
			}}
		case strings.Contains(sql, "FROM withdrawals"):
			return &extendedMockRow{err: pgx.ErrNoRows}
		default:
			return &extendedMockRow{err: errors.New("unexpected query in fee validation test")}
		}
	}

	mockedDB := &mockDB{
		WithTxFunc: func(ctx context.Context, fn func(tx db.Tx) error) error {
			return fn(ct)
		},
	}

	authority := &captureWithdrawalAuthority{}
	svc := &WithdrawService{
		db:                   mockedDB,
		ledgerRepo:           repository.NewLedgerRepository(),
		withdrawRepo:         repository.NewWithdrawRepository(),
		bankAccountRepo:      bankaccountrepo.NewBankAccountRepository(),
		roleChecker:          &mockRoleChecker{},
		accountStatusChecker: &mockAccountStatusChecker{},
		ownership:            auth.NewOwnershipValidator(),
		adminAuditLogger:     &mockAdminAuditLogger{},
		verificationService: bankReviewChecker{
			verified: true,
			reviewed: true,
		},
		outboxRepo: nil,
	}
	svc.SetCanonicalAuthority(authority)
	svc.SetWithdrawalFeeProvider(fixedWithdrawalFeeProvider{fee: fee})
	return svc, sellerID, authority, ct
}

func requireFeeError(t *testing.T, err error, kind finance.WithdrawalFeeErrorKind) {
	t.Helper()
	require.Error(t, err)
	var feeErr *finance.WithdrawalFeeError
	require.True(t, errors.As(err, &feeErr), "error must be *finance.WithdrawalFeeError, got %T: %v", err, err)
	require.Equal(t, kind, feeErr.Kind)
}

// Invalid requests must fail with the typed canonical error and must not
// create a withdrawal record or reserve funds (zero Exec calls: no INSERT,
// no ledger, no status update).
func TestRequestWithdrawal_InvalidFeeSnapshotsRejectedBeforeReserve(t *testing.T) {
	cases := []struct {
		name   string
		fee    int64
		amount int64
		kind   finance.WithdrawalFeeErrorKind
	}{
		{name: "net below minimum", fee: 5_000, amount: 10_000, kind: finance.WithdrawalFeeNetBelowMinimum},
		{name: "net 9999 rejected", fee: 5_000, amount: 14_999, kind: finance.WithdrawalFeeNetBelowMinimum},
		{name: "fee equals gross", fee: 12_000, amount: 12_000, kind: finance.WithdrawalFeeExceedsGross},
		{name: "fee exceeds gross", fee: 20_000, amount: 15_000, kind: finance.WithdrawalFeeExceedsGross},
		{name: "negative fee", fee: -100, amount: 100_000, kind: finance.WithdrawalFeeNegative},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, sellerID, authority, ct := buildCountingService(t, tc.fee)

			out, err := svc.RequestWithdrawal(context.Background(), CanonicalRequestWithdrawalInput{
				SellerID: sellerID,
				Amount:   tc.amount,
			})
			require.Nil(t, out)
			requireFeeError(t, err, tc.kind)
			require.Zero(t, ct.execs, "invalid request must issue no writes (no row, no reserve)")
			require.Empty(t, authority.requestFees, "invalid request must not reach the canonical reserve")
		})
	}
}

func TestRequestWithdrawal_NetExactlyMinimumAccepted(t *testing.T) {
	svc, sellerID, authority, _ := buildCountingService(t, 5_000)

	out, err := svc.RequestWithdrawal(context.Background(), CanonicalRequestWithdrawalInput{
		SellerID: sellerID,
		Amount:   15_000,
	})
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Equal(t, int64(5_000), out.FeeAmount)
	require.Equal(t, int64(15_000), out.Amount)
	require.Len(t, authority.requestFees, 1)
	require.Equal(t, int64(5_000), authority.requestFees[0])
}

func TestRequestWithdrawal_ZeroFeeAcceptedNetEqualsGross(t *testing.T) {
	svc, sellerID, _, ct := buildCountingService(t, 0)

	out, err := svc.RequestWithdrawal(context.Background(), CanonicalRequestWithdrawalInput{
		SellerID: sellerID,
		Amount:   10_000,
	})
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Equal(t, int64(0), out.FeeAmount)
	require.Equal(t, int64(10_000), out.TotalDebitAmount)
	require.NotEmpty(t, ct.withdrawalFee, "row insert must carry the snapshot")
	// INSERT column order: id, seller_id, amount, fee_amount, ...
	require.Equal(t, int64(10_000), ct.withdrawalFee[2])
	require.Equal(t, int64(0), ct.withdrawalFee[3])
}

// A config change applies to new withdrawals only: the earlier request keeps
// its snapshot, the later request carries the new one. Settlement always uses
// the persisted snapshot (Q2).
func TestRequestWithdrawal_FeeSnapshotIsolatedAcrossConfigChanges(t *testing.T) {
	svc, sellerID, authority, _ := buildCountingService(t, 5_000)

	out1, err := svc.RequestWithdrawal(context.Background(), CanonicalRequestWithdrawalInput{
		SellerID: sellerID,
		Amount:   100_000,
	})
	require.NoError(t, err)
	require.Equal(t, int64(5_000), out1.FeeAmount)

	svc.SetWithdrawalFeeProvider(fixedWithdrawalFeeProvider{fee: 8_000})
	out2, err := svc.RequestWithdrawal(context.Background(), CanonicalRequestWithdrawalInput{
		SellerID: sellerID,
		Amount:   100_000,
	})
	require.NoError(t, err)
	require.Equal(t, int64(8_000), out2.FeeAmount)

	require.Equal(t, []int64{5_000, 8_000}, authority.requestFees,
		"each request must snapshot the config in force at its own request time")
	require.Equal(t, int64(5_000), out1.FeeAmount, "earlier snapshot must not change")
}

// FinanceService.RecordWithdrawalComplete must emit exactly the canonical
// journal from finance.BuildWithdrawalSettlementLegs — same accounts, signs,
// amounts, and order as the gateway webhook path.
func TestRecordWithdrawalComplete_EntriesMatchCanonicalBuilder(t *testing.T) {
	sellerID := uuid.New()
	withdrawalID := uuid.New()
	repo := newFeeLedgerRepo(10_000_000)
	svc := &FinanceService{ledgerRepo: repo, logger: zap.NewNop()}

	wantLegs, wantNet, err := finance.BuildWithdrawalSettlementLegs(100_000, 5_000)
	require.NoError(t, err)

	err = svc.RecordWithdrawalComplete(context.Background(), nil, sellerID, 100_000, 5_000, withdrawalID)
	require.NoError(t, err)
	require.Len(t, repo.transactions, 1)
	got := repo.transactions[0].entries
	require.Len(t, got, len(wantLegs))
	for i, leg := range wantLegs {
		require.Equal(t, leg.Amount, got[i].Amount.Int64(), "leg %d amount", i)
		require.Equal(t, repo.systemAccounts[leg.AccountType], got[i].AccountID, "leg %d account", i)
	}
	require.Equal(t, int64(95_000), wantNet)

	// Zero fee settles the full gross to the bank.
	withdrawalID2 := uuid.New()
	err = svc.RecordWithdrawalComplete(context.Background(), nil, sellerID, 100_000, 0, withdrawalID2)
	require.NoError(t, err)
	require.Len(t, repo.transactions, 2)
	require.Equal(t, int64(-100_000), repo.transactions[1].entries[1].Amount.Int64())
	require.Equal(t, int64(0), repo.transactions[1].entries[2].Amount.Int64())

	// Invalid snapshots post nothing.
	for _, tc := range [][2]int64{{5_000, 5_000}, {15_000, 20_000}, {100_000, -1}, {14_999, 5_000}, {0, 0}} {
		before := len(repo.transactions)
		err = svc.RecordWithdrawalComplete(context.Background(), nil, sellerID, tc[0], tc[1], uuid.New())
		require.Error(t, err, "gross=%d fee=%d", tc[0], tc[1])
		var feeErr *finance.WithdrawalFeeError
		require.True(t, errors.As(err, &feeErr))
		require.Len(t, repo.transactions, before, "invalid settlement must post no ledger transaction")
	}
}
