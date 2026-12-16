package entity

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestToSnapshot_CopiesNotes proves the delivery instruction written on the
// address book row (Address.Notes) is frozen into the order snapshot, for
// both the buyer destination and the seller origin (both use ToSnapshot).
func TestToSnapshot_CopiesNotes(t *testing.T) {
	addr, err := NewAddress(
		uuid.New(), "Rumah",
		"32", "Jawa Barat", "3204", "Bandung",
		"320401", "Coblong", "3204011001", "Dago",
		"Jl. Mawar No. 1", "40135",
		nil, nil,
		"Titip di satpam, jangan diketuk",
		false, false,
	)
	require.NoError(t, err)

	snap := addr.ToSnapshot()
	require.Equal(t, "Titip di satpam, jangan diketuk", snap.Notes)

	// Mutating the source row after the snapshot must not rewrite history.
	addr.Notes = "Diubah setelah order"
	require.Equal(t, "Titip di satpam, jangan diketuk", snap.Notes,
		"snapshot must be a value copy, not a reference to the address row")
}

// TestToSnapshot_EmptyNotesBehavior proves the consistent empty behavior:
// empty notes freeze as "" (not NULL, not an error), and the JSON key is
// omitted so pre-notes snapshots decode identically.
func TestToSnapshot_EmptyNotesBehavior(t *testing.T) {
	addr, err := NewAddress(
		uuid.New(), "",
		"32", "Jawa Barat", "3204", "Bandung",
		"320401", "Coblong", "3204011001", "Dago",
		"Jl. Test", "40135",
		nil, nil, "",
		false, false,
	)
	require.NoError(t, err)

	snap := addr.ToSnapshot()
	require.Equal(t, "", snap.Notes)

	data, err := json.Marshal(snap)
	require.NoError(t, err)

	var raw map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &raw))
	require.NotContains(t, raw, "notes",
		"empty notes must be omitted so old readers see no shape change")

	// A pre-notes snapshot (key absent) decodes to empty notes.
	var decoded AddressSnapshot
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, "", decoded.Notes)
}

// TestAddressSnapshot_NotesRoundTrip proves a non-empty note survives the
// JSONB marshal/unmarshal cycle the order repository performs.
func TestAddressSnapshot_NotesRoundTrip(t *testing.T) {
	original := AddressSnapshot{
		ProvinceID:    "32",
		ProvinceName:  "Jawa Barat",
		CityID:        "3204",
		CityName:      "Bandung",
		StreetAddress: "Jl. Ganeca No. 10",
		PostalCode:    "40132",
		Notes:         "Hubungi dulu sebelum kirim",
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var raw map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &raw))
	require.Equal(t, "Hubungi dulu sebelum kirim", raw["notes"])

	var decoded AddressSnapshot
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original.Notes, decoded.Notes)
}
