package entity

import (
	"fmt"
	"strings"
)

// Canonical account-level locale values stored in user_profiles.preferred_lang.
const (
	PreferredLangIndonesian = "id"
	PreferredLangEnglish    = "en"
)

// NormalizePreferredLocale canonicalizes a raw locale input to the stored
// form: trimmed, lowercased, exactly "id" or "en". Anything else is rejected
// — unsupported values are never silently converted into a valid preference,
// and NULL (no preference established) is represented by absence, never by a
// fallback value written to the database. Read-side fallback to "id" lives
// with the readers, not here.
func NormalizePreferredLocale(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	switch normalized {
	case PreferredLangIndonesian, PreferredLangEnglish:
		return normalized, nil
	default:
		return "", fmt.Errorf("unsupported preferred_lang %q: must be %q or %q", raw, PreferredLangIndonesian, PreferredLangEnglish)
	}
}
