//go:build integration

// Fixture builders for legacy-shaped Promotion rows. The test database runs
// the full chain (000211 applied), so fixtures must satisfy the head CHECKs
// while carrying legacy semantics: every prepared/active contract is a
// legacy_implicit approval, funding snapshots are explicit, and external
// targets still point at external_products.
package cutover_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	billingrepo "github.com/hishumi/backend/internal/finance/billing/infrastructure/repository"
	financeRepoImpl "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

type legacyFixture struct {
	t    *testing.T
	tdb  *testdb.TestDB
	ctx  context.Context
	fin  *financeapp.FinanceService
	bill *billingrepo.BillingRepository
}

func newLegacyFixture(t *testing.T) *legacyFixture {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	bootstrap := financeapp.NewSystemAccountBootstrapFromPgx(db.NewFromPool(tdb.Pool()))
	_, err := bootstrap.EnsureSystemAccounts(ctx)
	require.NoError(t, err)

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO platform_configs (key, value_numeric, value_text, updated_by, updated_at)
		VALUES
			('promotion_cpm', 7500, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_min_daily_budget', 10000, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_delivery_enabled', NULL, 'enabled', NULL, EXTRACT(epoch FROM now())::bigint)
		ON CONFLICT (key) DO UPDATE
			SET value_numeric = EXCLUDED.value_numeric,
			    value_text = EXCLUDED.value_text,
			    updated_at = EXTRACT(epoch FROM now())::bigint
	`)
	require.NoError(t, err)

	return &legacyFixture{
		t:    t,
		tdb:  tdb,
		ctx:  ctx,
		fin:  financeapp.NewFinanceService(),
		bill: billingrepo.NewBillingRepository(),
	}
}

func (f *legacyFixture) user(role string) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	_, err := f.tdb.Pool().Exec(f.ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), $4)
		ON CONFLICT (id) DO NOTHING`,
		id, "fb-dryrun-"+id.String()[:8], id.String()+"@dryrun.test", role)
	require.NoError(f.t, err)
	return id
}

func (f *legacyFixture) credit(seller uuid.UUID, amount int64) {
	f.t.Helper()
	ledger := financeRepoImpl.NewLedgerRepository()
	require.NoError(f.t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		bankID, err := ledger.GetSystemAccountID(f.ctx, tx, finance.AccountBankSettlement)
		if err != nil {
			return err
		}
		creditID, err := ledger.GetOrCreateUserAccount(f.ctx, tx, finance.AccountPromotionCredit, seller)
		if err != nil {
			return err
		}
		_, _, err = ledger.CreateTransaction(f.ctx, tx,
			"test_dryrun_credit_"+uuid.New().String(), "test_dryrun_credit", uuid.New(), nil, nil,
			[]ledgerepo.Entry{
				{AccountID: bankID, Amount: money.New(amount)},
				{AccountID: creditID, Amount: money.New(-amount)},
			},
		)
		return err
	}))
}

func (f *legacyFixture) allocAccount(seller, contract uuid.UUID) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	_, err := f.tdb.Pool().Exec(f.ctx, `
		INSERT INTO financial_accounts (
			id, user_id, account_type, balance, currency, name, is_active,
			holder_type, holder_id
		) VALUES ($1, $2, 'PROMOTION_ALLOCATION', 0, 'IDR', 'Promotion Allocation', true,
		          'promotion', $3)`,
		id, seller, contract)
	require.NoError(f.t, err)
	return id
}

// contract inserts a legacy-shaped contract satisfying the head CHECKs with
// legacy_implicit approval semantics. expiresInHours may be negative (expired
// deadline). plannedWindow controls planned_start/finish NULL-ness.
func (f *legacyFixture) contract(seller uuid.UUID, kind, status string, budget, credit, due int64, expiresInHours int, planned bool) uuid.UUID {
	f.t.Helper()
	return f.contractAt(seller, kind, status, budget, credit, due, expiresInHours, planned, 0, 0)
}

// contractAt additionally backdates approval and creation, which is how a
// naturally expired prepared row looks (deadline elapsed after approval).
func (f *legacyFixture) contractAt(seller uuid.UUID, kind, status string, budget, credit, due int64, expiresInHours int, planned bool, approvedAgoHours, createdAgoHours int) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	alloc := f.allocAccount(seller, id)
	_, err := f.tdb.Pool().Exec(f.ctx, `
		INSERT INTO promotion_contracts (
			id, seller_id, kind, status, budget_rupiah, cpm_rupiah, duration_days,
			credit_applied_rupiah, amount_due_rupiah, funding_expires_at,
			planned_start, planned_finish, allocation_account_id,
			submitted_at, approved_at, reviewed_at, approval_source,
			created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, 7500, 3,
			$6, $7, NOW() + ($8::text || ' hours')::interval,
			CASE WHEN $9 THEN NOW() ELSE NULL END,
			CASE WHEN $9 THEN NOW() + INTERVAL '3 days' ELSE NULL END,
			$10,
			NOW() + ($12::text || ' hours')::interval,
			NOW() + ($11::text || ' hours')::interval,
			NOW() + ($11::text || ' hours')::interval, 'legacy_implicit',
			NOW() + ($12::text || ' hours')::interval, NOW()
		)`,
		id, seller, kind, status, budget, credit, due, fmt.Sprintf("%d", expiresInHours), planned, alloc,
		fmt.Sprintf("%d", -approvedAgoHours), fmt.Sprintf("%d", -createdAgoHours))
	require.NoError(f.t, err)
	return id
}

func (f *legacyFixture) target(contract uuid.UUID, targetType string, targetID uuid.UUID, position int) {
	f.t.Helper()
	_, err := f.tdb.Pool().Exec(f.ctx, `
		INSERT INTO promotion_contract_targets (contract_id, target_type, target_id, position)
		VALUES ($1, $2, $3, $4)`,
		contract, targetType, targetID, position)
	require.NoError(f.t, err)
}

func (f *legacyFixture) product(owner uuid.UUID, title, reviewStatus string, deleted bool) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	_, err := f.tdb.Pool().Exec(f.ctx, `
		INSERT INTO external_products (
			id, owner_user_id, title, external_url, normalized_external_url,
			review_status, deleted_at
		) VALUES ($1, $2, $3, 'https://example.com/promo', 'https://example.com/promo', $4,
			CASE WHEN $5 THEN NOW() ELSE NULL END)`,
		id, owner, title, reviewStatus, deleted)
	require.NoError(f.t, err)
	return id
}

func (f *legacyFixture) media(product uuid.UUID, key, url, mediaType string, deleted bool, sort int) {
	f.t.Helper()
	_, err := f.tdb.Pool().Exec(f.ctx, `
		INSERT INTO external_product_media (
			external_product_id, media_type, storage_key, url, sort_order, deleted_at
		) VALUES ($1, $2, $3, $4, $5, CASE WHEN $6 THEN NOW() ELSE NULL END)`,
		product, mediaType, key, url, sort, deleted)
	require.NoError(f.t, err)
}

func (f *legacyFixture) billing(contract, payer uuid.UUID, amount int64, status string) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	require.NoError(f.t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		bt, err := billingentity.NewBillingTransaction(
			payer, contract, billingentity.TypePromotionContractFunding, money.New(amount), 0)
		if err != nil {
			return err
		}
		if status != "" && status != string(billingentity.StatusPending) {
			switch billingentity.Status(status) {
			case billingentity.StatusPaid:
				if err := bt.MarkPaid(); err != nil {
					return err
				}
			case billingentity.StatusFailed:
				if err := bt.MarkFailed(); err != nil {
					return err
				}
			default:
				return fmt.Errorf("unsupported fixture billing status %s", status)
			}
		}
		if err := f.bill.CreateBillingTransaction(f.ctx, tx, bt); err != nil {
			return err
		}
		id = bt.ID
		return nil
	}))
	return id
}

func (f *legacyFixture) payment(billing, user uuid.UUID, status string, expiredPast bool) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	expired := "NOW() + INTERVAL '24 hours'"
	if expiredPast {
		expired = "NOW() - INTERVAL '1 hour'"
	}
	_, err := f.tdb.Pool().Exec(f.ctx, `
		INSERT INTO payments (
			id, user_id, payment_number, midtrans_order_id, gross_amount,
			status, reference_type, reference_id, expired_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, 20000, $5, 'billing', $6, `+expired+`, NOW() - INTERVAL '2 hours', NOW() - INTERVAL '2 hours')`,
		id, user, "PAY-DRYRUN-"+id.String()[:8], "LAB-DRYRUN-"+id.String()[:8], status, billing)
	require.NoError(f.t, err)
	return id
}

func (f *legacyFixture) ticket(contract uuid.UUID, targetType string, target, viewer uuid.UUID, status string) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	_, err := f.tdb.Pool().Exec(f.ctx, `
		INSERT INTO promotion_delivery_tickets (
			id, contract_id, target_type, target_id, viewer_id, status,
			issued_at, expires_at, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '1 hour', NOW() - INTERVAL '1 hour')`,
		id, contract, targetType, target, viewer, status)
	require.NoError(f.t, err)
	return id
}

func (f *legacyFixture) qvi(ticket, contract, alloc uuid.UUID, targetType string, target uuid.UUID, seq, charge int64, seller uuid.UUID) {
	f.t.Helper()
	qiID := uuid.New()
	_, err := f.tdb.Pool().Exec(f.ctx, `
		INSERT INTO promotion_qualified_impressions (
			id, ticket_id, contract_id, allocation_account_id, target_type, target_id,
			sequence_n, charge_rupiah, server_occurred_at, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW(), NOW())`,
		qiID, ticket, contract, alloc, targetType, target, seq, charge)
	require.NoError(f.t, err)
	if charge > 0 {
		require.NoError(f.t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
			return f.fin.RecordQualifiedImpression(f.ctx, tx, qiID, contract, seller, charge)
		}))
	}
}

func (f *legacyFixture) creditLedger(contract, seller uuid.UUID, amount int64) {
	f.t.Helper()
	require.NoError(f.t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := f.fin.RecordPromotionCreditAllocation(f.ctx, tx, contract, seller, amount)
		return err
	}))
}

func (f *legacyFixture) allocOf(contract uuid.UUID) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	require.NoError(f.t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT allocation_account_id FROM promotion_contracts WHERE id = $1`, contract).Scan(&id))
	return id
}
