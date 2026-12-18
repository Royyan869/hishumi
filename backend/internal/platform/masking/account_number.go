// Package masking owns canonical display-only masking rules for sensitive
// identifiers exposed by read APIs.
package masking

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaskAccountNumber returns the canonical display form of a bank account
// number: only the last four digits remain visible, every earlier digit is
// replaced by '*', and separators/non-digit characters are dropped so they
// cannot leak or shift digit positions.
//
// Policy:
//   - more than four digits: stars for all leading digits + last four digits
//     (e.g. "1234567890" -> "******7890")
//   - four digits or fewer: every digit is masked ("1234" -> "****")
//   - no digits: every rune is masked (never echo raw non-digit input)
//   - empty input: empty string
//
// The full account number is never returned by this function; storage and
// payout snapshots remain unmasked in the database and internal payloads.
func MaskAccountNumber(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	digits := make([]rune, 0, utf8.RuneCountInString(trimmed))
	for _, r := range trimmed {
		if unicode.IsDigit(r) {
			digits = append(digits, r)
		}
	}

	if len(digits) == 0 {
		return strings.Repeat("*", utf8.RuneCountInString(trimmed))
	}
	if len(digits) <= 4 {
		return strings.Repeat("*", len(digits))
	}
	return strings.Repeat("*", len(digits)-4) + string(digits[len(digits)-4:])
}
