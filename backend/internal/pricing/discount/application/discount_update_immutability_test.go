package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// fakeDiscountRepo is a minimal in-memory DiscountRepository used to exercise
// DiscountService.UpdateDiscount without a database (no SetupDB, no schema
// reset). It records whether a write happened so rejection can be proven to
// leave stored data untouched.
type fakeDiscountRepo struct {
	stored      *entity.Discount
	created     *entity.Discount
	updateCalls int
	lookupCalls int
	lookupCode  string
}

func (f *fakeDiscountRepo) Create(_ context.Context, _ db.Tx, d *entity.Discount) error {
	f.created = d
	return nil
}

func (f *fakeDiscountRepo) Update(_ context.Context, _ db.Tx, d *entity.Discount) error {
	f.updateCalls++
	f.stored = d
	return nil
}

func (f *fakeDiscountRepo) GetByID(context.Context, db.Tx, uuid.UUID) (*entity.Discount, error) {
	return f.stored, nil
}

func (f *fakeDiscountRepo) GetByIDForUpdate(context.Context, db.Tx, uuid.UUID) (*entity.Discount, error) {
	return f.stored, nil
}

func (f *fakeDiscountRepo) GetByCode(_ context.Context, _ db.Tx, code string) (*entity.Discount, error) {
	f.lookupCalls++
	f.lookupCode = code
	return nil, nil
}

func (f *fakeDiscountRepo) GetBySeller(context.Context, db.Tx, uuid.UUID) ([]*entity.Discount, error) {
	return nil, nil
}

func (f *fakeDiscountRepo) ListActive(context.Context, db.Tx) ([]*entity.Discount, error) {
	return nil, nil
}

func (f *fakeDiscountRepo) Deactivate(context.Context, db.Tx, uuid.UUID) error { return nil }

func (f *fakeDiscountRepo) RecordUsage(context.Context, db.Tx, *entity.DiscountUsage) error {
	return nil
}

func (f *fakeDiscountRepo) IncrementUsageCount(context.Context, db.Tx, uuid.UUID) error {
	return nil
}

func (f *fakeDiscountRepo) GetUsageByUserAndOrder(context.Context, db.Tx, uuid.UUID, uuid.UUID) (*entity.DiscountUsage, error) {
	return nil, nil
}

func (f *fakeDiscountRepo) ReleaseUsage(context.Context, db.Tx, uuid.UUID, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

func newStoredDiscount(usageCount int) *entity.Discount {
	sellerID := uuid.New()
	d, err := entity.NewDiscount(
		"SAVE10",
		entity.DiscountTypePercentage,
		decimal.NewFromInt(10),
		decimal.NewFromInt(100000),
		entity.DiscountAppliesToForSale,
		&sellerID,
		time.Now().Add(24*time.Hour),
		0,
	)
	if err != nil {
		panic(err)
	}
	d.CurrentUsageCount = usageCount
	return d
}

// inputFrom builds an UpdateDiscountInput that matches the stored discount
// exactly (a no-op edit, status untouched).
func inputFrom(d *entity.Discount) UpdateDiscountInput {
	return UpdateDiscountInput{
		ID:              d.ID,
		Code:            d.Code,
		Description:     d.Description,
		Type:            d.Type,
		Value:           d.Value,
		MinPurchase:     d.MinPurchase,
		AppliesTo:       d.AppliesTo,
		SellerID:        d.SellerID,
		ValidUntil:      d.ValidUntil,
		TotalUsageLimit: d.TotalUsageLimit,
	}
}

func TestUpdateDiscount_UsedDiscountRejectsImmutableFieldChanges(t *testing.T) {
	cases := []struct {
		name   string
		field  string
		mutate func(*UpdateDiscountInput)
	}{
		{"code", "code", func(in *UpdateDiscountInput) { in.Code = "RENAMED10" }},
		{"type", "type", func(in *UpdateDiscountInput) { in.Type = entity.DiscountTypeFlatAmount }},
		{"value", "value", func(in *UpdateDiscountInput) { in.Value = decimal.NewFromInt(25) }},
		{"applies_to", "applies_to", func(in *UpdateDiscountInput) { in.AppliesTo = entity.DiscountAppliesToAuction }},
		{"min_purchase", "min_purchase", func(in *UpdateDiscountInput) { in.MinPurchase = decimal.NewFromInt(50000) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stored := newStoredDiscount(1)
			repo := &fakeDiscountRepo{stored: stored}
			svc := &DiscountService{repo: repo}

			in := inputFrom(stored)
			tc.mutate(&in)

			_, err := svc.UpdateDiscount(context.Background(), nil, in)

			var immErr *entity.DiscountImmutableFieldError
			require.Error(t, err)
			require.True(t, errors.As(err, &immErr), "expected DiscountImmutableFieldError, got %v", err)
			require.Equal(t, tc.field, immErr.Field)
			require.Equal(t, 0, repo.updateCalls, "a rejected update must not write")
			require.Equal(t, "SAVE10", repo.stored.Code, "stored data must be unchanged after rejection")
		})
	}
}

func TestUpdateDiscount_UnusedDiscountAllowsImmutableFieldChanges(t *testing.T) {
	stored := newStoredDiscount(0)
	repo := &fakeDiscountRepo{stored: stored}
	svc := &DiscountService{repo: repo}

	in := inputFrom(stored)
	in.Code = "RENAMED10"
	in.Type = entity.DiscountTypeFlatAmount
	in.Value = decimal.NewFromInt(5000)
	in.AppliesTo = entity.DiscountAppliesToBoth
	in.MinPurchase = decimal.Zero

	_, err := svc.UpdateDiscount(context.Background(), nil, in)
	require.NoError(t, err)
	require.Equal(t, 1, repo.updateCalls)
}

func TestUpdateDiscount_UsedDiscountAllowsNonFrozenFields(t *testing.T) {
	stored := newStoredDiscount(3)
	repo := &fakeDiscountRepo{stored: stored}
	svc := &DiscountService{repo: repo}

	in := inputFrom(stored)
	in.Description = "Weekend sale extended"
	in.ValidUntil = stored.ValidUntil.Add(48 * time.Hour)
	in.TotalUsageLimit = 10

	updated, err := svc.UpdateDiscount(context.Background(), nil, in)
	require.NoError(t, err)
	require.Equal(t, 1, repo.updateCalls)
	require.Equal(t, "Weekend sale extended", updated.Description)
	require.Equal(t, 3, updated.CurrentUsageCount, "usage count must be preserved")
	require.Equal(t, 10, updated.TotalUsageLimit)
}

func TestUpdateDiscount_StatusIsTriState(t *testing.T) {
	// nil: preserve stored status
	stored := newStoredDiscount(0)
	stored.IsActive = true
	repo := &fakeDiscountRepo{stored: stored}
	svc := &DiscountService{repo: repo}

	updated, err := svc.UpdateDiscount(context.Background(), nil, inputFrom(stored))
	require.NoError(t, err)
	require.True(t, updated.IsActive, "nil is_active must preserve the stored active status")

	// explicit false: deactivate
	falseVal := false
	storedOff := newStoredDiscount(0)
	storedOff.IsActive = true
	repoOff := &fakeDiscountRepo{stored: storedOff}
	svcOff := &DiscountService{repo: repoOff}
	inOff := inputFrom(storedOff)
	inOff.IsActive = &falseVal

	updatedOff, err := svcOff.UpdateDiscount(context.Background(), nil, inOff)
	require.NoError(t, err)
	require.False(t, updatedOff.IsActive, "explicit false must deactivate")

	// explicit true: activate
	trueVal := true
	storedOn := newStoredDiscount(0)
	storedOn.IsActive = false
	repoOn := &fakeDiscountRepo{stored: storedOn}
	svcOn := &DiscountService{repo: repoOn}
	inOn := inputFrom(storedOn)
	inOn.IsActive = &trueVal

	updatedOn, err := svcOn.UpdateDiscount(context.Background(), nil, inOn)
	require.NoError(t, err)
	require.True(t, updatedOn.IsActive, "explicit true must activate")
}

func TestUpdateDiscount_NonOwnerForbidden(t *testing.T) {
	stored := newStoredDiscount(0)
	repo := &fakeDiscountRepo{stored: stored}
	svc := &DiscountService{repo: repo}

	in := inputFrom(stored)
	otherSeller := uuid.New()
	in.SellerID = &otherSeller

	_, err := svc.UpdateDiscount(context.Background(), nil, in)
	require.Error(t, err)
	require.Contains(t, err.Error(), "forbidden")
	require.Equal(t, 0, repo.updateCalls, "a non-owner update must not write")
}

func TestUpdateDiscount_NotFound(t *testing.T) {
	repo := &fakeDiscountRepo{stored: nil}
	svc := &DiscountService{repo: repo}

	_, err := svc.UpdateDiscount(context.Background(), nil, UpdateDiscountInput{
		ID:         uuid.New(),
		Code:       "SAVE10",
		Type:       entity.DiscountTypePercentage,
		Value:      decimal.NewFromInt(10),
		AppliesTo:  entity.DiscountAppliesToForSale,
		SellerID:   func() *uuid.UUID { id := uuid.New(); return &id }(),
		ValidUntil: time.Now().Add(time.Hour),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "not found")
}

// TestUpdateDiscount_ExistingValidationsStillRun proves the pre-existing
// entity validations (positive value, future valid_until) are still enforced by
// the update path and that a validation failure never writes.
func TestUpdateDiscount_ExistingValidationsStillRun(t *testing.T) {
	stored := newStoredDiscount(0)

	repo := &fakeDiscountRepo{stored: stored}
	svc := &DiscountService{repo: repo}

	in := inputFrom(stored)
	in.Value = decimal.Zero
	_, err := svc.UpdateDiscount(context.Background(), nil, in)
	require.Error(t, err)
	require.Equal(t, 0, repo.updateCalls)

	in2 := inputFrom(stored)
	in2.ValidUntil = time.Now().Add(-time.Hour)
	_, err = svc.UpdateDiscount(context.Background(), nil, in2)
	require.Error(t, err)
	require.Equal(t, 0, repo.updateCalls)
}
