package entity

// VARIETY SOURCE CONTRACT (Task 1.1): master is selected by variety_id
// (valid UUID), custom by variety_custom — never by display-name matching.
// Exactly one source is required on create; XOR is enforced on the wire.

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestValidateVarietySource_WireXOR(t *testing.T) {
	validID := "10000000-0000-4000-8000-000000000001"
	custom := "Red Arowana"

	assert.NoError(t, ValidateVarietySource(&validID, nil))
	assert.NoError(t, ValidateVarietySource(nil, &custom))
	assert.Error(t, ValidateVarietySource(&validID, &custom), "both sources rejected")
	assert.Error(t, ValidateVarietySource(nil, nil), "no source rejected")

	invalidID := "kohaku"
	assert.Error(t, ValidateVarietySource(&invalidID, nil), "display name is not a variety_id")
	assert.Error(t, ValidateVarietySource(&invalidID, &custom))
}

func TestParseVarietySource_MasterByUUID(t *testing.T) {
	id := "10000000-0000-4000-8000-000000000001"
	gotID, gotCustom, err := ParseVarietySource(&id, nil)
	assert.NoError(t, err)
	assert.NotNil(t, gotID)
	assert.Equal(t, "10000000-0000-4000-8000-000000000001", gotID.String())
	assert.Nil(t, gotCustom)
}

func TestParseVarietySource_CustomOnly(t *testing.T) {
	custom := "  Louhan Red  "
	gotID, gotCustom, err := ParseVarietySource(nil, &custom)
	assert.NoError(t, err)
	assert.Nil(t, gotID)
	assert.NotNil(t, gotCustom)
	assert.Equal(t, "Louhan Red", *gotCustom)
}

func TestParseVarietySource_RejectsDisplayNameAsMaster(t *testing.T) {
	// A bare name is NOT a valid variety_id — master must be selected by UUID.
	name := "Kohaku"
	_, _, err := ParseVarietySource(&name, nil)
	assert.Error(t, err, "display-name match must never identify master")
}

func TestVarietyDisplay_AuthorityOrder(t *testing.T) {
	masterID := uuid.New()
	custom := "Louhan Red"
	masterDisplay := "Kohaku"

	t.Run("master display wins when hydrated", func(t *testing.T) {
		p := &Product{VarietyID: &masterID, VarietyDisplayName: masterDisplay}
		assert.Equal(t, masterDisplay, p.VarietyDisplay())
	})

	t.Run("custom is used when product has no master source", func(t *testing.T) {
		p := &Product{VarietyCustom: &custom}
		assert.Equal(t, custom, p.VarietyDisplay())
	})

	t.Run("unresolved master never falls back to a synthetic label", func(t *testing.T) {
		p := &Product{VarietyID: &masterID}
		assert.Equal(t, "", p.VarietyDisplay())
	})

	t.Run("absent sources stay empty", func(t *testing.T) {
		assert.Equal(t, "", (&Product{}).VarietyDisplay())
	})
}
