package application

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Persisted JSONB metadata decodes numbers as float64, while in-memory test
// doubles use int. Dedup occurrence counting must normalize both forms.
func TestOccurrenceCount_NormalizesPersistedNumericRepresentations(t *testing.T) {
	assert.Equal(t, 1, occurrenceCount(1))
	assert.Equal(t, 2, occurrenceCount(int64(2)))
	assert.Equal(t, 3, occurrenceCount(float64(3)))
	assert.Equal(t, 4, occurrenceCount(json.Number("4")))
	assert.Equal(t, 0, occurrenceCount(nil))
	assert.Equal(t, 0, occurrenceCount("not-a-number"))
}
