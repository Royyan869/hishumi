package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	contractEntity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepo "github.com/hishumi/backend/internal/pricing/promotion/contract/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type guardTxStub struct{}

func (t *guardTxStub) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (t *guardTxStub) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (t *guardTxStub) QueryRow(context.Context, string, ...any) pgx.Row        { return nil }
func (t *guardTxStub) Commit(context.Context) error                            { return nil }
func (t *guardTxStub) Rollback(context.Context) error                          { return nil }

func guardRecord(events *[]string, name string) {
	if events != nil {
		*events = append(*events, name)
	}
}

type fakeGuardContractRepo struct {
	contract *contractEntity.Contract
	err      error
	events   *[]string
	calls    int
	txSeen   db.Tx
	idSeen   uuid.UUID
}

func (r *fakeGuardContractRepo) Create(context.Context, db.Tx, *contractEntity.Contract) error {
	return errors.New("unexpected Create")
}
func (r *fakeGuardContractRepo) GetByID(context.Context, db.Tx, uuid.UUID) (*contractEntity.Contract, error) {
	return nil, errors.New("unexpected GetByID")
}
func (r *fakeGuardContractRepo) GetForUpdate(_ context.Context, tx db.Tx, id uuid.UUID) (*contractEntity.Contract, error) {
	r.calls++
	r.txSeen = tx
	r.idSeen = id
	guardRecord(r.events, "lock_contract")
	return r.contract, r.err
}
func (r *fakeGuardContractRepo) ListBySeller(context.Context, db.Tx, uuid.UUID) ([]*contractEntity.Contract, error) {
	return nil, errors.New("unexpected ListBySeller")
}
func (r *fakeGuardContractRepo) Update(context.Context, db.Tx, *contractEntity.Contract) error {
	return errors.New("unexpected Update")
}
func (r *fakeGuardContractRepo) Approve(context.Context, db.Tx, *contractEntity.Contract) error {
	return errors.New("unexpected Approve")
}
func (r *fakeGuardContractRepo) Reject(context.Context, db.Tx, *contractEntity.Contract) error {
	return errors.New("unexpected Reject")
}
func (r *fakeGuardContractRepo) ListByStatus(context.Context, db.Tx, contractEntity.Status, int, int) ([]*contractEntity.Contract, error) {
	return nil, errors.New("unexpected ListByStatus")
}
func (r *fakeGuardContractRepo) GetDBTime(context.Context, db.Tx) (time.Time, error) {
	return time.Time{}, errors.New("unexpected GetDBTime")
}
func (r *fakeGuardContractRepo) ListDueForFinalization(context.Context, db.Tx, time.Time, int) ([]uuid.UUID, error) {
	return nil, errors.New("unexpected ListDueForFinalization")
}
func (r *fakeGuardContractRepo) ListActiveContractIDsAfter(context.Context, db.Tx, uuid.UUID, int) ([]uuid.UUID, error) {
	return nil, errors.New("unexpected ListActiveContractIDsAfter")
}

var _ contractRepo.Repository = (*fakeGuardContractRepo)(nil)

type fakeGuardTargetRepo struct {
	targets []*contractEntity.ContractTarget
	err     error
	events  *[]string
	txSeen  db.Tx
	calls   int
}

func (r *fakeGuardTargetRepo) AddTarget(context.Context, db.Tx, *contractEntity.ContractTarget) error {
	return errors.New("unexpected AddTarget")
}
func (r *fakeGuardTargetRepo) ListTargets(_ context.Context, tx db.Tx, _ uuid.UUID) ([]*contractEntity.ContractTarget, error) {
	r.calls++
	r.txSeen = tx
	guardRecord(r.events, "list_targets")
	return r.targets, r.err
}
func (r *fakeGuardTargetRepo) RemoveTarget(context.Context, db.Tx, uuid.UUID, uuid.UUID) error {
	return errors.New("unexpected RemoveTarget")
}
func (r *fakeGuardTargetRepo) CountTargets(context.Context, db.Tx, uuid.UUID) (int, error) {
	return 0, errors.New("unexpected CountTargets")
}
func (r *fakeGuardTargetRepo) ResolveEffectiveTarget(context.Context, db.Tx, uuid.UUID, func(promoentity.TargetType, *uuid.UUID) (bool, string, error)) (*contractEntity.ContractTarget, error) {
	return nil, errors.New("unexpected ResolveEffectiveTarget")
}
func (r *fakeGuardTargetRepo) GetTargetForUpdate(context.Context, db.Tx, uuid.UUID, uuid.UUID) (*contractEntity.ContractTarget, error) {
	return nil, errors.New("unexpected GetTargetForUpdate")
}

var _ contractRepo.ContractTargetRepository = (*fakeGuardTargetRepo)(nil)

type fakeGuardCreativeRepo struct {
	creatives   map[uuid.UUID]*contractEntity.Creative
	media       map[uuid.UUID]bool
	creativeErr error
	mediaErr    error
	events      *[]string
	txSeen      db.Tx
	getCalls    int
	mediaCalls  int
}

func (r *fakeGuardCreativeRepo) CreateCreative(context.Context, db.Tx, *contractEntity.Creative) error {
	return errors.New("unexpected CreateCreative")
}
func (r *fakeGuardCreativeRepo) GetCreativeByContract(context.Context, db.Tx, uuid.UUID) (*contractEntity.Creative, error) {
	return nil, errors.New("unexpected GetCreativeByContract")
}
func (r *fakeGuardCreativeRepo) GetCreativeForUpdateByContract(context.Context, db.Tx, uuid.UUID) (*contractEntity.Creative, error) {
	return nil, errors.New("unexpected GetCreativeForUpdateByContract")
}
func (r *fakeGuardCreativeRepo) GetCreativeByID(_ context.Context, tx db.Tx, creativeID uuid.UUID) (*contractEntity.Creative, error) {
	r.getCalls++
	r.txSeen = tx
	guardRecord(r.events, "get_creative")
	return r.creatives[creativeID], r.creativeErr
}
func (r *fakeGuardCreativeRepo) UpdateCreativeStatus(context.Context, db.Tx, *contractEntity.Creative) error {
	return errors.New("unexpected UpdateCreativeStatus")
}
func (r *fakeGuardCreativeRepo) GetAssetByStorageKey(context.Context, db.Tx, string) (*contractEntity.CreativeMediaAsset, error) {
	return nil, errors.New("unexpected GetAssetByStorageKey")
}
func (r *fakeGuardCreativeRepo) CreateAsset(context.Context, db.Tx, *contractEntity.CreativeMediaAsset) error {
	return errors.New("unexpected CreateAsset")
}
func (r *fakeGuardCreativeRepo) AddCreativeMedia(context.Context, db.Tx, *contractEntity.CreativeMedia) error {
	return errors.New("unexpected AddCreativeMedia")
}
func (r *fakeGuardCreativeRepo) ListCreativeMedia(context.Context, db.Tx, uuid.UUID) ([]*contractEntity.CreativeMedia, error) {
	return nil, errors.New("unexpected ListCreativeMedia")
}
func (r *fakeGuardCreativeRepo) ListCreativeAssetsInOrder(context.Context, db.Tx, uuid.UUID) ([]*contractEntity.CreativeMediaAsset, error) {
	return nil, errors.New("unexpected ListCreativeAssetsInOrder")
}
func (r *fakeGuardCreativeRepo) CreativeHasActiveMedia(_ context.Context, tx db.Tx, creativeID uuid.UUID) (bool, error) {
	r.mediaCalls++
	r.txSeen = tx
	guardRecord(r.events, "creative_media")
	return r.media[creativeID], r.mediaErr
}

var _ contractRepo.CreativeRepository = (*fakeGuardCreativeRepo)(nil)

type guardFixture struct {
	service      *PromotionContractService
	contractRepo *fakeGuardContractRepo
	targetRepo   *fakeGuardTargetRepo
	creativeRepo *fakeGuardCreativeRepo
	events       *[]string
	tx           db.Tx
	now          time.Time
}

func newGuardFixture(now time.Time) *guardFixture {
	events := &[]string{}
	f := &guardFixture{
		contractRepo: &fakeGuardContractRepo{events: events},
		targetRepo:   &fakeGuardTargetRepo{events: events},
		creativeRepo: &fakeGuardCreativeRepo{events: events, creatives: map[uuid.UUID]*contractEntity.Creative{}, media: map[uuid.UUID]bool{}},
		events:       events,
		tx:           &guardTxStub{},
		now:          now,
	}
	f.service = &PromotionContractService{
		repo:      f.contractRepo,
		targets:   f.targetRepo,
		creatives: f.creativeRepo,
	}
	return f
}

func readyContract(now time.Time) *contractEntity.Contract {
	approvedAt := now.Add(-time.Minute)
	return &contractEntity.Contract{
		ID:               uuid.New(),
		Kind:             contractEntity.KindInternal,
		Status:           contractEntity.StatusPrepared,
		ApprovedAt:       &approvedAt,
		ApprovalSource:   contractEntity.ApprovalSourceAdmin,
		FundingExpiresAt: now.Add(time.Hour),
	}
}

func guardBilling(contractID uuid.UUID) *billingentity.BillingTransaction {
	return &billingentity.BillingTransaction{
		ID:       uuid.New(),
		TargetID: contractID,
		Type:     billingentity.TypePromotionContractFunding,
	}
}

func TestLockPromotionContractForPayment_PreparedStatusGate(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	for _, status := range []contractEntity.Status{
		contractEntity.StatusPendingReview,
		contractEntity.StatusRejected,
		contractEntity.StatusActive,
		contractEntity.StatusFinalized,
	} {
		t.Run(string(status), func(t *testing.T) {
			f := newGuardFixture(now)
			c := readyContract(now)
			c.Status = status
			f.contractRepo.contract = c

			_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
			require.ErrorIs(t, err, ErrPromotionNotPayable)
			require.Equal(t, 1, f.contractRepo.calls)
			require.Equal(t, f.tx, f.contractRepo.txSeen)
			require.Equal(t, c.ID, f.contractRepo.idSeen)
			require.Zero(t, f.targetRepo.calls)
			require.Zero(t, f.creativeRepo.getCalls)
		})
	}
}

func TestLockPromotionContractForPayment_ApprovalGate(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)

	t.Run("missing approved_at", func(t *testing.T) {
		f := newGuardFixture(now)
		c := readyContract(now)
		c.ApprovedAt = nil
		f.contractRepo.contract = c

		_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
		require.ErrorIs(t, err, ErrPromotionNotApproved)
	})

	t.Run("invalid approval_source", func(t *testing.T) {
		for _, source := range []contractEntity.ApprovalSource{"", "other", "ADMIN"} {
			f := newGuardFixture(now)
			c := readyContract(now)
			c.ApprovalSource = source
			f.contractRepo.contract = c

			_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
			require.ErrorIs(t, err, ErrPromotionNotApproved)
		}
	})

	t.Run("legacy_implicit accepted", func(t *testing.T) {
		f := newGuardFixture(now)
		c := readyContract(now)
		c.ApprovalSource = contractEntity.ApprovalSourceLegacyImplicit
		f.contractRepo.contract = c

		deadline, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
		require.NoError(t, err)
		require.Equal(t, c.FundingExpiresAt, deadline)
	})
}

func TestLockPromotionContractForPayment_DeadlineGate(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name     string
		deadline time.Time
	}{
		{name: "zero", deadline: time.Time{}},
		{name: "equal now", deadline: now},
		{name: "past", deadline: now.Add(-time.Second)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newGuardFixture(now)
			c := readyContract(now)
			c.FundingExpiresAt = tc.deadline
			f.contractRepo.contract = c

			_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
			require.ErrorIs(t, err, ErrPromotionNotPayable)
		})
	}

	t.Run("future deadline returned", func(t *testing.T) {
		f := newGuardFixture(now)
		c := readyContract(now)
		f.contractRepo.contract = c

		deadline, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
		require.NoError(t, err)
		require.Equal(t, c.FundingExpiresAt, deadline)
	})
}

func TestLockPromotionContractForPayment_ExternalCreativeGate(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	creativeID := uuid.New()

	setupExternal := func(t *testing.T) (*guardFixture, *contractEntity.Contract, *contractEntity.Creative) {
		t.Helper()
		f := newGuardFixture(now)
		c := readyContract(now)
		c.Kind = contractEntity.KindExternal
		f.contractRepo.contract = c
		target := &contractEntity.ContractTarget{
			ID:         uuid.New(),
			ContractID: c.ID,
			TargetType: promoentity.TargetTypeExternalCreative,
			TargetID:   creativeID,
		}
		f.targetRepo.targets = []*contractEntity.ContractTarget{target}
		creative := &contractEntity.Creative{
			ID:                       creativeID,
			ContractID:               c.ID,
			Status:                   contractEntity.CreativeStatusActive,
			NormalizedDestinationURL: "https://example.test/offer",
		}
		f.creativeRepo.creatives[creativeID] = creative
		f.creativeRepo.media[creativeID] = true
		return f, c, creative
	}

	t.Run("no external target", func(t *testing.T) {
		f, c, _ := setupExternal(t)
		f.targetRepo.targets = nil

		_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
		require.ErrorIs(t, err, ErrPromotionCreativeInvalidated)
		require.Equal(t, f.tx, f.targetRepo.txSeen)
	})

	t.Run("non-external target only", func(t *testing.T) {
		f, c, _ := setupExternal(t)
		f.targetRepo.targets[0].TargetType = promoentity.TargetTypeForSale
		f.targetRepo.targets[0].TargetID = uuid.New()

		_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
		require.ErrorIs(t, err, ErrPromotionCreativeInvalidated)
	})

	t.Run("creative missing", func(t *testing.T) {
		f, c, _ := setupExternal(t)
		delete(f.creativeRepo.creatives, creativeID)

		_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
		require.ErrorIs(t, err, ErrPromotionCreativeInvalidated)
	})

	t.Run("creative inactive", func(t *testing.T) {
		f, c, creative := setupExternal(t)
		creative.Status = contractEntity.CreativeStatusInvalid

		_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
		require.ErrorIs(t, err, ErrPromotionCreativeInvalidated)
	})

	t.Run("normalized destination URL empty", func(t *testing.T) {
		f, c, creative := setupExternal(t)
		creative.NormalizedDestinationURL = ""

		_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
		require.ErrorIs(t, err, ErrPromotionCreativeInvalidated)
	})

	t.Run("no active image or video media", func(t *testing.T) {
		f, c, _ := setupExternal(t)
		f.creativeRepo.media[creativeID] = false

		_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
		require.ErrorIs(t, err, ErrPromotionCreativeInvalidated)
	})

	t.Run("valid external creative passes and forwards caller tx", func(t *testing.T) {
		f, c, creative := setupExternal(t)
		deadline, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
		require.NoError(t, err)
		require.Equal(t, c.FundingExpiresAt, deadline)
		require.Equal(t, f.tx, f.contractRepo.txSeen)
		require.Equal(t, f.tx, f.targetRepo.txSeen)
		require.Equal(t, f.tx, f.creativeRepo.txSeen)
		require.Equal(t, creative.ID, f.creativeRepo.creatives[creativeID].ID)
		require.GreaterOrEqual(t, f.creativeRepo.mediaCalls, 1)
	})
}

func TestLockPromotionContractForPayment_InternalContractSkipsCreativeQueries(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	f := newGuardFixture(now)
	c := readyContract(now)
	f.contractRepo.contract = c

	deadline, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(c.ID), now)
	require.NoError(t, err)
	require.Equal(t, c.FundingExpiresAt, deadline)
	require.Equal(t, f.tx, f.contractRepo.txSeen)
	require.Zero(t, f.targetRepo.calls)
	require.Zero(t, f.creativeRepo.getCalls)
	require.Zero(t, f.creativeRepo.mediaCalls)
}

func TestLockPromotionContractForPayment_RepositoryErrorsPropagate(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	f := newGuardFixture(now)
	repoErr := errors.New("db unavailable")
	f.contractRepo.err = repoErr

	_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, guardBilling(uuid.New()), now)
	require.ErrorIs(t, err, repoErr)
	require.Contains(t, err.Error(), "lock promotion contract for payment")
}

func TestLockPromotionContractForPayment_RejectsNonPromotionBilling(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	f := newGuardFixture(now)

	_, err := f.service.LockPromotionContractForPayment(context.Background(), f.tx, &billingentity.BillingTransaction{
		ID:       uuid.New(),
		TargetID: uuid.New(),
		Type:     billingentity.Type("other"),
	}, now)
	require.Error(t, err)
	require.Zero(t, f.contractRepo.calls)
}
