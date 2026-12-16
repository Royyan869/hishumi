package entity

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func ptrString(s string) *string { return &s }

func ptrInt(i int) *int { return &i }

// Gender is REQUIRED on create for both selling surfaces (owner decision).
// `unknown` is an explicit seller choice, never an auto-filled default.
func TestValidateGender_Required(t *testing.T) {
	assert.Error(t, ValidateGender(nil), "nil gender must be rejected on create")

	empty := ""
	assert.Error(t, ValidateGender(&empty), "empty gender must be rejected")

	blank := "   "
	assert.Error(t, ValidateGender(&blank), "blank gender must be rejected")

	for _, valid := range []string{"male", "female", "unknown"} {
		assert.NoError(t, ValidateGender(ptrString(valid)), "gender %q must be accepted", valid)
	}

	invalid := "jantan"
	assert.Error(t, ValidateGender(&invalid), "non-canonical gender must be rejected")

	upper := "Male"
	assert.Error(t, ValidateGender(&upper), "gender matching is exact (lowercase wire values)")
}

func TestValidateGenderOptional_PatchSemantics(t *testing.T) {
	assert.NoError(t, ValidateGenderOptional(nil), "nil means absent (no change) on update")

	empty := ""
	assert.Error(t, ValidateGenderOptional(&empty), "empty string is a provided value and must be rejected")

	assert.NoError(t, ValidateGenderOptional(ptrString("female")))
	assert.Error(t, ValidateGenderOptional(ptrString("other")))
}

// Inline-mint create contract shared by For Sale and Auction.
func TestValidateCreateProductContent(t *testing.T) {
	validID := "10000000-0000-4000-8000-000000000001"
	validCustom := "Red Arowana"

	assert.NoError(t, ValidateCreateProductContent(&validID, nil, ptrInt(50), nil, ptrString("male"), 1))
	assert.NoError(t, ValidateCreateProductContent(nil, &validCustom, ptrInt(50), ptrInt(0), ptrString("male"), 1),
		"custom variety is valid")
	assert.NoError(t, ValidateCreateProductContent(&validID, nil, ptrInt(50), ptrInt(0), ptrString("male"), 1),
		"age 0 (newborn) is valid and distinct from unknown (nil)")

	assert.Error(t, ValidateCreateProductContent(nil, nil, ptrInt(50), nil, ptrString("male"), 1),
		"missing variety source must be rejected")
	assert.Error(t, ValidateCreateProductContent(&validID, &validCustom, ptrInt(50), nil, ptrString("male"), 1),
		"variety_id + variety_custom together must be rejected")

	badID := "not-a-uuid"
	assert.Error(t, ValidateCreateProductContent(&badID, nil, ptrInt(50), nil, ptrString("male"), 1),
		"invalid variety_id UUID must be rejected")

	assert.Error(t, ValidateCreateProductContent(&validID, nil, nil, nil, ptrString("male"), 1),
		"nil size must be rejected")
	assert.Error(t, ValidateCreateProductContent(&validID, nil, ptrInt(0), nil, ptrString("male"), 1),
		"zero size must be rejected")
	assert.Error(t, ValidateCreateProductContent(&validID, nil, ptrInt(-5), nil, ptrString("male"), 1),
		"negative size must be rejected")

	assert.Error(t, ValidateCreateProductContent(&validID, nil, ptrInt(50), ptrInt(-1), ptrString("male"), 1),
		"negative age must be rejected")

	assert.Error(t, ValidateCreateProductContent(&validID, nil, ptrInt(50), nil, nil, 1),
		"nil gender must be rejected (gender is required)")
	assert.Error(t, ValidateCreateProductContent(&validID, nil, ptrInt(50), nil, ptrString("other"), 1),
		"non-canonical gender must be rejected")

	assert.Error(t, ValidateCreateProductContent(&validID, nil, ptrInt(50), nil, ptrString("female"), 0),
		"zero media must be rejected (min 1 media)")
}

func TestValidateVarietySource_XOR(t *testing.T) {
	master := "10000000-0000-4000-8000-000000000001"
	custom := "Red Arowana"

	assert.NoError(t, ValidateVarietySource(&master, nil), "master only is valid")
	assert.NoError(t, ValidateVarietySource(nil, &custom), "custom only is valid")
	assert.Error(t, ValidateVarietySource(&master, &custom), "master + custom together is rejected")
	assert.Error(t, ValidateVarietySource(nil, nil), "neither source is rejected")

	badID := "not-a-uuid"
	assert.Error(t, ValidateVarietySource(&badID, nil), "invalid UUID master id is rejected")

	blank := "   "
	assert.Error(t, ValidateVarietySource(nil, &blank), "blank custom is rejected")
}

func TestParseVarietySource(t *testing.T) {
	master := "10000000-0000-4000-8000-000000000001"
	custom := "  Red Arowana  "

	id, c, err := ParseVarietySource(&master, nil)
	assert.NoError(t, err)
	assert.NotNil(t, id)
	assert.Nil(t, c)

	id, c, err = ParseVarietySource(nil, &custom)
	assert.NoError(t, err)
	assert.Nil(t, id)
	assert.NotNil(t, c)
	assert.Equal(t, "Red Arowana", *c, "custom is trimmed")

	_, _, err = ParseVarietySource(&master, &custom)
	assert.Error(t, err, "XOR violation rejected")

	badID := "not-a-uuid"
	_, _, err = ParseVarietySource(&badID, nil)
	assert.Error(t, err, "invalid UUID rejected")
}

// Patch (relist / scheduled-update) semantics: nil preserves, provided koi
// values must be valid — no edit path may persist what create rejects.
func TestProductContentPatch_ValidateKoiOptionals(t *testing.T) {
	empty := ""
	neg := -1
	zero := 0

	valid := ProductContentPatch{
		SizeCM:    ptrInt(50),
		AgeMonths: &zero,
		Gender:    ptrString("unknown"),
	}
	assert.NoError(t, valid.Validate())

	assert.NoError(t, (&ProductContentPatch{}).Validate(), "empty patch preserves everything")

	assert.Error(t, (&ProductContentPatch{Gender: &empty}).Validate(),
		"blank gender must be rejected on patch")
	assert.Error(t, (&ProductContentPatch{Gender: ptrString("other")}).Validate(),
		"non-canonical gender must be rejected on patch")

	assert.Error(t, (&ProductContentPatch{SizeCM: &zero}).Validate(),
		"zero size must be rejected on patch")

	assert.Error(t, (&ProductContentPatch{AgeMonths: &neg}).Validate(),
		"negative age must be rejected on patch")
}
