package entity

import "testing"

func TestIsValidPhoneNumber_CanonicalIndonesianFormats(t *testing.T) {
	valid := []string{
		"081234567890",
		"0812-3456-7890",
		"0812 3456 7890",
		"6281234567890",
		"+6281234567890",
	}
	for _, phone := range valid {
		if !IsValidPhoneNumber(phone) {
			t.Errorf("IsValidPhoneNumber(%q) = false, want true", phone)
		}
	}

	invalid := []string{
		"",
		"   ",
		"81234567890",
		"081234567",
		"081234567890123",
		"phone",
		"+62812",
	}
	for _, phone := range invalid {
		if IsValidPhoneNumber(phone) {
			t.Errorf("IsValidPhoneNumber(%q) = true, want false", phone)
		}
	}
}

func TestSamePhoneNumber_CanonicalRepresentations(t *testing.T) {
	same := [][2]string{
		{"081234567890", "+6281234567890"},
		{"0812-3456-7890", "6281234567890"},
		{"+62 812 3456 7890", "081234567890"},
	}
	for _, pair := range same {
		if !SamePhoneNumber(pair[0], pair[1]) {
			t.Errorf("SamePhoneNumber(%q, %q) = false, want true", pair[0], pair[1])
		}
	}

	if SamePhoneNumber("081234567890", "081298765432") {
		t.Error("different numbers must not compare equal")
	}
}

func TestPhoneNumberChanged(t *testing.T) {
	stored := func(value string) *string { return &value }

	cases := []struct {
		name     string
		stored   *string
		incoming string
		want     bool
	}{
		{"no stored number, empty incoming", nil, "", false},
		{"no stored number, new incoming", nil, "081234567890", true},
		{"empty stored, empty incoming", stored(""), "", false},
		{"empty stored, new incoming", stored(""), "081234567890", true},
		{"same exact number", stored("081234567890"), "081234567890", false},
		{"same number, different representation", stored("+6281234567890"), "0812-3456-7890", false},
		{"different number", stored("081234567890"), "081298765432", true},
		{"clear stored number", stored("081234567890"), "", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := PhoneNumberChanged(tc.stored, tc.incoming); got != tc.want {
				t.Fatalf("PhoneNumberChanged(%v, %q) = %v, want %v", tc.stored, tc.incoming, got, tc.want)
			}
		})
	}
}
