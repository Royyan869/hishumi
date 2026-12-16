package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestCanonicalDiscountCode(t *testing.T) {
	require.Equal(t, "SAVE10", entity.CanonicalDiscountCode("save10"))
	require.Equal(t, "SAVE10", entity.CanonicalDiscountCode("Save10"))
	require.Equal(t, "SAVE10", entity.CanonicalDiscountCode("SAVE10"))
	// Every one of the six trimmed ASCII whitespace characters, at both edges.
	for _, ws := range []string{" ", "\t", "\n", "\v", "\f", "\r"} {
		require.Equal(t, "SAVE10", entity.CanonicalDiscountCode(ws+"save10"+ws), "whitespace %q", ws)
	}
	require.Equal(t, "SAVE10", entity.CanonicalDiscountCode(" \t\n\v\f\rsave10 \t\n\v\f\r"))

	// ASCII-only uppercasing: non-ASCII case mapping is NOT applied.
	require.Equal(t, "ß", entity.CanonicalDiscountCode("ß"))
	require.Equal(t, "ẞ", entity.CanonicalDiscountCode("ẞ"))
	require.Equal(t, "I", entity.CanonicalDiscountCode("i"))
	require.Equal(t, "ı", entity.CanonicalDiscountCode("ı"))
	require.Equal(t, "İ", entity.CanonicalDiscountCode("İ"))

	// Non-ASCII whitespace is NOT trimmed; validation rejects it.
	require.Equal(t, "\u00A0SAVE10", entity.CanonicalDiscountCode("\u00A0save10"))
	require.Equal(t, "SAVE10\u3000", entity.CanonicalDiscountCode("SAVE10\u3000"))
}

func TestValidateDiscountCode(t *testing.T) {
	// Valid boundaries (canonical input).
	require.NoError(t, entity.ValidateDiscountCode("ABC")) // 3
	require.NoError(t, entity.ValidateDiscountCode("SAVE10"))
	require.NoError(t, entity.ValidateDiscountCode("A1B"))
	require.NoError(t, entity.ValidateDiscountCode("ABCDEFGHIJKLMNOPQRST")) // 20

	// Empty / length boundaries.
	require.Error(t, entity.ValidateDiscountCode(""))                      // 0
	require.Error(t, entity.ValidateDiscountCode("A"))                     // 1
	require.Error(t, entity.ValidateDiscountCode("AB"))                    // 2
	require.Error(t, entity.ValidateDiscountCode("ABCDEFGHIJKLMNOPQRSTU")) // 21

	// Charset: only A-Z and 0-9 are allowed (canonical input never has a-z).
	invalid := []string{
		"save10",       // lowercase is not canonical
		"SAV E10",      // internal space
		"SAVE\t10",     // internal tab
		"SAVE\n10",     // internal LF
		"SAVE-10",      // hyphen
		"SAVE_10",      // underscore
		"SAVE10!",      // symbol
		"SAVE#10",      // symbol
		"SAVE.10",      // punctuation
		"SAVE/10",      // path separator
		"SAVE%10",      // URL escape
		"\u00A0SAVE10", // NBSP edge (not trimmed)
		"SAVE10\u3000", // ideographic space edge
		"SAVE\u300010", // internal ideographic space
		"SAVE\u200B10", // zero-width space
		"ßßß",          // Unicode letter
		"ẞẞẞ",          // Unicode uppercase letter
		"ÄBC",          // Unicode letter
		"ＡＢＣ",          // fullwidth letters
		"😀😀😀",          // emoji
		"ABC😀",         // emoji suffix
	}
	for _, code := range invalid {
		require.Error(t, entity.ValidateDiscountCode(code), "code %q must be rejected", code)
	}
}

// TestNewDiscount_RejectsNonCanonicalCode proves the entity constructor is not
// a bypass: an internal writer cannot build a Discount with an invalid code.
func TestNewDiscount_RejectsNonCanonicalCode(t *testing.T) {
	sellerID := uuid.New()
	for _, code := range []string{"SAVE-10", "save10", "ßßß", "AB"} {
		_, err := entity.NewDiscount(
			code,
			entity.DiscountTypePercentage,
			decimal.NewFromInt(10),
			decimal.Zero,
			entity.DiscountAppliesToForSale,
			&sellerID,
			time.Now().Add(time.Hour),
			0,
		)
		var invalid *entity.InvalidDiscountCodeError
		require.Error(t, err, "code %q", code)
		require.True(t, errors.As(err, &invalid), "code %q must fail with InvalidDiscountCodeError, got %v", code, err)
	}
}

// TestGetDiscountByCode_RejectsInvalidBeforeQuery proves lookup applies the
// same contract and never queries for a contract violation.
func TestGetDiscountByCode_RejectsInvalidBeforeQuery(t *testing.T) {
	repo := &fakeDiscountRepo{}
	svc := &DiscountService{repo: repo}

	for _, code := range []string{
		"AB",
		"SAV E10",
		"SAVE-10",
		"\u00A0SAVE10",
		"ßßß",
		strings.Repeat("A", 10000), // length is bounded before any query
	} {
		_, err := svc.GetDiscountByCode(context.Background(), nil, code)
		var invalid *entity.InvalidDiscountCodeError
		require.Error(t, err, "code %q", code)
		require.True(t, errors.As(err, &invalid), "code %q must be invalid input, got %v", code, err)
		require.Zero(t, repo.lookupCalls, "invalid input must not reach the repository")
	}

	// A canonical-equivalent input is normalized, then queried exactly once.
	_, err := svc.GetDiscountByCode(context.Background(), nil, "  save10  ")
	var notFound *entity.DiscountNotFoundError
	require.Error(t, err)
	require.True(t, errors.As(err, &notFound))
	require.Equal(t, 1, repo.lookupCalls)
	require.Equal(t, "SAVE10", repo.lookupCode)
}

// TestValidateDiscount_RejectsInvalidBeforeQuery proves the buyer validation
// path reports invalid input (not "not found") without touching the database.
func TestValidateDiscount_RejectsInvalidBeforeQuery(t *testing.T) {
	repo := &fakeDiscountRepo{}
	svc := &DiscountService{repo: repo}
	sellerID := uuid.New()

	for _, code := range []string{
		"AB",
		"SAV E10",
		"SAVE-10",
		"ßßß",
		"SAVE10!",
		strings.Repeat("A", 10000), // length is bounded before any query
	} {
		result, err := svc.ValidateDiscount(context.Background(), nil, ValidateDiscountInput{
			UserID:      uuid.New(),
			Code:        code,
			Subtotal:    10000,
			ContextType: entity.DiscountContextForSale,
			SellerID:    &sellerID,
		})
		require.NoError(t, err, "invalid input is a business result, not an internal error")
		require.NotNil(t, result)
		require.False(t, result.Valid)
		var invalid *entity.InvalidDiscountCodeError
		require.True(t, errors.As(result.ValidationError, &invalid), "code %q must map to invalid input", code)
		require.Zero(t, repo.lookupCalls, "invalid input must not reach the repository")
	}

	// Lowercase + surrounding whitespace is canonicalized, then queried once.
	_, err := svc.ValidateDiscount(context.Background(), nil, ValidateDiscountInput{
		UserID:      uuid.New(),
		Code:        "  save10  ",
		Subtotal:    10000,
		ContextType: entity.DiscountContextForSale,
		SellerID:    &sellerID,
	})
	require.NoError(t, err)
	require.Equal(t, 1, repo.lookupCalls)
	require.Equal(t, "SAVE10", repo.lookupCode)
}

func TestCreateDiscount_CanonicalizesCode(t *testing.T) {
	repo := &fakeDiscountRepo{}
	svc := &DiscountService{repo: repo}
	sellerID := uuid.New()

	_, err := svc.CreateDiscount(context.Background(), nil, CreateDiscountInput{
		Code:            "save10",
		Description:     "",
		Type:            entity.DiscountTypePercentage,
		Value:           decimal.NewFromInt(10),
		MinPurchase:     decimal.Zero,
		AppliesTo:       entity.DiscountAppliesToForSale,
		SellerID:        &sellerID,
		ValidUntil:      time.Now().Add(time.Hour),
		TotalUsageLimit: 0,
	})
	require.NoError(t, err)
	require.NotNil(t, repo.created)
	require.Equal(t, "SAVE10", repo.created.Code)
}

func TestCreateDiscount_TrimsSurroundingWhitespace(t *testing.T) {
	repo := &fakeDiscountRepo{}
	svc := &DiscountService{repo: repo}
	sellerID := uuid.New()

	_, err := svc.CreateDiscount(context.Background(), nil, CreateDiscountInput{
		Code:            "  save10  ",
		Type:            entity.DiscountTypePercentage,
		Value:           decimal.NewFromInt(10),
		AppliesTo:       entity.DiscountAppliesToForSale,
		SellerID:        &sellerID,
		ValidUntil:      time.Now().Add(time.Hour),
		TotalUsageLimit: 0,
	})
	require.NoError(t, err)
	require.NotNil(t, repo.created)
	require.Equal(t, "SAVE10", repo.created.Code, "canonical form is UPPER(TRIM(code))")
}

func TestCreateDiscount_RejectsInvalidCode(t *testing.T) {
	sellerID := uuid.New()
	cases := []struct {
		name string
		code string
	}{
		{"empty", "   "},
		{"too_short", "AB"},
		{"too_long", "ABCDEFGHIJKLMNOPQRSTU"},
		{"internal_space", "SAV E10"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeDiscountRepo{}
			svc := &DiscountService{repo: repo}
			_, err := svc.CreateDiscount(context.Background(), nil, CreateDiscountInput{
				Code:            tc.code,
				Type:            entity.DiscountTypePercentage,
				Value:           decimal.NewFromInt(10),
				AppliesTo:       entity.DiscountAppliesToForSale,
				SellerID:        &sellerID,
				ValidUntil:      time.Now().Add(time.Hour),
				TotalUsageLimit: 0,
			})
			var invalid *entity.InvalidDiscountCodeError
			require.Error(t, err)
			require.True(t, errors.As(err, &invalid), "expected InvalidDiscountCodeError, got %v", err)
			require.Nil(t, repo.created, "invalid code must not be persisted")
		})
	}
}

// A capitalization/whitespace-only variant of the stored code is the SAME
// canonical code, so updating a used discount with it is a no-op.
func TestUpdateDiscount_CanonicalVariantIsNoOp(t *testing.T) {
	stored := newStoredDiscount(3) // Code "SAVE10", used
	repo := &fakeDiscountRepo{stored: stored}
	svc := &DiscountService{repo: repo}

	for _, variant := range []string{"save10", " SAVE10 ", "  save10  "} {
		in := inputFrom(stored)
		in.Code = variant
		updated, err := svc.UpdateDiscount(context.Background(), nil, in)
		require.NoError(t, err, "variant %q", variant)
		require.Equal(t, "SAVE10", updated.Code, "stored code must stay canonical")
	}
}

func TestUpdateDiscount_DifferentCanonicalCodeRejectedWhenUsed(t *testing.T) {
	stored := newStoredDiscount(3)
	repo := &fakeDiscountRepo{stored: stored}
	svc := &DiscountService{repo: repo}

	in := inputFrom(stored)
	in.Code = "other"

	_, err := svc.UpdateDiscount(context.Background(), nil, in)
	var immErr *entity.DiscountImmutableFieldError
	require.Error(t, err)
	require.True(t, errors.As(err, &immErr))
	require.Equal(t, "code", immErr.Field)
	require.Equal(t, 0, repo.updateCalls)
}
