package entity

import "testing"

func TestNormalizePreferredLocale(t *testing.T) {
	valid := map[string]string{
		"id":     "id",
		"en":     "en",
		"ID":     "id",
		"EN":     "en",
		" Id ":   "id",
		"\ten\n": "en",
	}
	for raw, want := range valid {
		got, err := NormalizePreferredLocale(raw)
		if err != nil {
			t.Errorf("NormalizePreferredLocale(%q) unexpected error: %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("NormalizePreferredLocale(%q) = %q, want %q", raw, got, want)
		}
	}

	invalid := []string{"", "   ", "fr", "en-US", "id_ID", "english", "indonesia", "e", "i", "NULL", "null"}
	for _, raw := range invalid {
		if got, err := NormalizePreferredLocale(raw); err == nil {
			t.Errorf("NormalizePreferredLocale(%q) = %q, want rejection", raw, got)
		}
	}
}
