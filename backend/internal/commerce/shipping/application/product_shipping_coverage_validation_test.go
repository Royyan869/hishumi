package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/shipping/entity"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

// ============================================================================
// Stubs — option repo with configurable per-ID return
// ============================================================================

type stubOptionRepoByID struct {
	options map[uuid.UUID]*entity.ShippingSetup
	err     error
}

func (r *stubOptionRepoByID) GetByID(_ context.Context, _ db.Tx, id uuid.UUID) (*entity.ShippingSetup, error) {
	if r.err != nil {
		return nil, r.err
	}
	opt, ok := r.options[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return opt, nil
}

func (r *stubOptionRepoByID) Create(_ context.Context, _ db.Tx, _ *entity.ShippingSetup) error {
	return nil
}
func (r *stubOptionRepoByID) Update(_ context.Context, _ db.Tx, _ *entity.ShippingSetup) error {
	return nil
}
func (r *stubOptionRepoByID) GetForUpdate(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.ShippingSetup, error) {
	return nil, nil
}
func (r *stubOptionRepoByID) GetBySeller(_ context.Context, _ db.Tx, _ uuid.UUID, _ bool) ([]*entity.ShippingSetup, error) {
	return nil, nil
}
func (r *stubOptionRepoByID) GetByName(_ context.Context, _ db.Tx, _ uuid.UUID, _ string) (*entity.ShippingSetup, error) {
	return nil, nil
}
func (r *stubOptionRepoByID) Delete(_ context.Context, _ db.Tx, _ uuid.UUID) error { return nil }

// ============================================================================
// Stubs — coverage repo with configurable per-option return
// ============================================================================

type stubCoverageRepoByOption struct {
	coveragesByOption map[uuid.UUID][]*entity.ShippingCoverage
	err               error
}

func (r *stubCoverageRepoByOption) GetByShippingSetup(_ context.Context, _ db.Tx, optionID uuid.UUID) ([]*entity.ShippingCoverage, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.coveragesByOption[optionID], nil
}

func (r *stubCoverageRepoByOption) Create(_ context.Context, _ db.Tx, _ *entity.ShippingCoverage) error {
	return nil
}
func (r *stubCoverageRepoByOption) Update(_ context.Context, _ db.Tx, _ *entity.ShippingCoverage) error {
	return nil
}
func (r *stubCoverageRepoByOption) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.ShippingCoverage, error) {
	return nil, nil
}
func (r *stubCoverageRepoByOption) GetByOptionAndProvince(_ context.Context, _ db.Tx, _ uuid.UUID, _ string) (*entity.ShippingCoverage, error) {
	return nil, nil
}
func (r *stubCoverageRepoByOption) Delete(_ context.Context, _ db.Tx, _ uuid.UUID) error { return nil }
func (r *stubCoverageRepoByOption) DeleteByShippingSetup(_ context.Context, _ db.Tx, _ uuid.UUID) error {
	return nil
}

// stubLinkProductShippingRepo counts writes — proving
// ReplaceSellableShippingSelection creates no phantom links for an empty
// selection while still clearing the previous set.
type stubLinkProductShippingRepo struct {
	shippingRepo.ProductShippingSetupRepository
	deletes int
	calls   int
	created []uuid.UUID
}

func (r *stubLinkProductShippingRepo) DeleteByProduct(_ context.Context, _ db.Tx, _ uuid.UUID) error {
	r.deletes++
	return nil
}

func (r *stubLinkProductShippingRepo) CreateBulk(_ context.Context, _ db.Tx, _ uuid.UUID, ids []uuid.UUID) error {
	r.calls++
	r.created = append([]uuid.UUID(nil), ids...)
	return nil
}

// ============================================================================
// Tests
// ============================================================================

func TestValidateSellableShippingSelection_EmptyIDs_Passes(t *testing.T) {
	t.Parallel()

	// Optional shipping: an empty selection validates without touching any
	// option repo and clears the previous product set deterministically.
	_, err := ValidateSellableShippingSelection(
		context.Background(), nil,
		&stubOptionRepoByID{options: map[uuid.UUID]*entity.ShippingSetup{}},
		&stubCoverageRepoByOption{},
		uuid.New(),
		nil, // empty list — no options to validate
	)
	if err != nil {
		t.Fatalf("expected nil error for empty option list, got: %v", err)
	}

	repo := &stubLinkProductShippingRepo{}
	if err := ReplaceSellableShippingSelection(
		context.Background(), nil,
		repo,
		uuid.New(),
		nil,
	); err != nil {
		t.Fatalf("expected nil error replacing empty option list, got: %v", err)
	}
	if repo.deletes != 1 || repo.calls != 0 {
		t.Fatalf("empty replace must delete once and insert nothing; deletes=%d inserts=%d", repo.deletes, repo.calls)
	}
}

func TestReplaceSellableShippingSelection_DedupesAndOverwrites(t *testing.T) {
	t.Parallel()

	first := uuid.New()
	second := uuid.New()
	repo := &stubLinkProductShippingRepo{}
	if err := ReplaceSellableShippingSelection(
		context.Background(),
		nil,
		repo,
		uuid.New(),
		[]uuid.UUID{first, first, uuid.Nil, second},
	); err != nil {
		t.Fatalf("replace failed: %v", err)
	}
	if repo.deletes != 1 || repo.calls != 1 {
		t.Fatalf("expected one delete and one insert, got deletes=%d inserts=%d", repo.deletes, repo.calls)
	}
	if len(repo.created) != 2 || repo.created[0] != first || repo.created[1] != second {
		t.Fatalf("expected deduplicated order [%s %s], got %v", first, second, repo.created)
	}
}

func TestValidateSellableShippingSelection_OptionNotFound_Errors(t *testing.T) {
	t.Parallel()

	sellerID := uuid.New()
	optionID := uuid.New()

	_, err := ValidateSellableShippingSelection(
		context.Background(), nil,
		&stubOptionRepoByID{options: map[uuid.UUID]*entity.ShippingSetup{}}, // not found
		&stubCoverageRepoByOption{},
		sellerID,
		[]uuid.UUID{optionID},
	)
	if err == nil {
		t.Fatal("expected error for missing option, got nil")
	}
	if !errors.Is(err, ErrInvalidSellableCreateShippingSelection) {
		t.Fatalf("expected ErrInvalidSellableCreateShippingSelection, got: %v", err)
	}
}

func TestValidateSellableShippingSelection_WrongSeller_Errors(t *testing.T) {
	t.Parallel()

	sellerID := uuid.New()
	otherSellerID := uuid.New()
	optionID := uuid.New()

	_, err := ValidateSellableShippingSelection(
		context.Background(), nil,
		&stubOptionRepoByID{options: map[uuid.UUID]*entity.ShippingSetup{
			optionID: {ID: optionID, SellerID: otherSellerID}, // belongs to another seller
		}},
		&stubCoverageRepoByOption{},
		sellerID,
		[]uuid.UUID{optionID},
	)
	if err == nil {
		t.Fatal("expected error for wrong seller, got nil")
	}
	if !errors.Is(err, ErrInvalidSellableCreateShippingSelection) {
		t.Fatalf("expected ErrInvalidSellableCreateShippingSelection, got: %v", err)
	}
}

func TestValidateSellableShippingSelection_ZeroCoverages_Errors(t *testing.T) {
	t.Parallel()

	sellerID := uuid.New()
	optionID := uuid.New()

	_, err := ValidateSellableShippingSelection(
		context.Background(), nil,
		&stubOptionRepoByID{options: map[uuid.UUID]*entity.ShippingSetup{
			optionID: {ID: optionID, SellerID: sellerID},
		}},
		&stubCoverageRepoByOption{
			coveragesByOption: map[uuid.UUID][]*entity.ShippingCoverage{
				optionID: {}, // zero coverages
			},
		},
		sellerID,
		[]uuid.UUID{optionID},
	)
	if err == nil {
		t.Fatal("expected error for option with zero coverages, got nil")
	}
	if !errors.Is(err, ErrInvalidSellableCreateShippingSelection) {
		t.Fatalf("expected ErrInvalidSellableCreateShippingSelection, got: %v", err)
	}
}

func TestValidateSellableShippingSelection_AllCoveragesInactive_Errors(t *testing.T) {
	t.Parallel()

	sellerID := uuid.New()
	optionID := uuid.New()

	_, err := ValidateSellableShippingSelection(
		context.Background(), nil,
		&stubOptionRepoByID{options: map[uuid.UUID]*entity.ShippingSetup{
			optionID: {ID: optionID, SellerID: sellerID},
		}},
		&stubCoverageRepoByOption{
			coveragesByOption: map[uuid.UUID][]*entity.ShippingCoverage{
				optionID: {
					{ID: uuid.New(), ShippingSetupID: optionID, IsAvailable: false},
					{ID: uuid.New(), ShippingSetupID: optionID, IsAvailable: false},
				},
			},
		},
		sellerID,
		[]uuid.UUID{optionID},
	)
	if err == nil {
		t.Fatal("expected error for option with only inactive coverages, got nil")
	}
	if !errors.Is(err, ErrInvalidSellableCreateShippingSelection) {
		t.Fatalf("expected ErrInvalidSellableCreateShippingSelection, got: %v", err)
	}
}

func TestValidateSellableShippingSelection_HasActiveCoverage_Passes(t *testing.T) {
	t.Parallel()

	sellerID := uuid.New()
	optionID := uuid.New()

	ids, err := ValidateSellableShippingSelection(
		context.Background(), nil,
		&stubOptionRepoByID{options: map[uuid.UUID]*entity.ShippingSetup{
			optionID: {ID: optionID, SellerID: sellerID},
		}},
		&stubCoverageRepoByOption{
			coveragesByOption: map[uuid.UUID][]*entity.ShippingCoverage{
				optionID: {
					{ID: uuid.New(), ShippingSetupID: optionID, IsAvailable: false},
					{ID: uuid.New(), ShippingSetupID: optionID, IsAvailable: true}, // one active
				},
			},
		},
		sellerID,
		[]uuid.UUID{optionID},
	)
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if len(ids) != 1 || ids[0] != optionID {
		t.Fatalf("expected validated ids %v, got %v", []uuid.UUID{optionID}, ids)
	}
}

func TestValidateSellableShippingSelection_MultipleOptions_AllNeedActiveCoverage(t *testing.T) {
	t.Parallel()

	sellerID := uuid.New()
	opt1 := uuid.New()
	opt2 := uuid.New()

	// opt1 has active coverage, opt2 does not
	_, err := ValidateSellableShippingSelection(
		context.Background(), nil,
		&stubOptionRepoByID{options: map[uuid.UUID]*entity.ShippingSetup{
			opt1: {ID: opt1, SellerID: sellerID},
			opt2: {ID: opt2, SellerID: sellerID},
		}},
		&stubCoverageRepoByOption{
			coveragesByOption: map[uuid.UUID][]*entity.ShippingCoverage{
				opt1: {{ID: uuid.New(), ShippingSetupID: opt1, IsAvailable: true}},
				opt2: {}, // zero coverages — should fail
			},
		},
		sellerID,
		[]uuid.UUID{opt1, opt2},
	)
	if err == nil {
		t.Fatal("expected error when one option has no active coverage, got nil")
	}
	if !errors.Is(err, ErrInvalidSellableCreateShippingSelection) {
		t.Fatalf("expected ErrInvalidSellableCreateShippingSelection, got: %v", err)
	}
}
