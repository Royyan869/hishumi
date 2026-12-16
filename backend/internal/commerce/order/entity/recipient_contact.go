package entity

import (
	"errors"
	"regexp"
	"strings"
)

// Recipient contact contract (Owner canonical).
//
// NAME: always explicit. The checkout field starts empty, is never seeded from
// user_profiles.username / the account name / the address, and the buyer must
// fill it on every checkout. There is NO username fallback.
//
// PHONE: always explicit. The checkout field is seeded from users.phone_number
// only as an initial value; the buyer may change or clear it, and the resolved
// value is what the order freezes. There is NO profile fallback. The value must
// match the SAME canonical Indonesian phone format the mobile app uses:
//
//	^(?:\+62|62|0)([0-9]{9,12})$
//
// Whitespace and hyphens between digits are tolerated (stripped before
// matching), exactly like shared/helpers/canonical_phone_validator.dart.
var (
	ErrRecipientNameRequired  = errors.New("recipient contact: name is required")
	ErrRecipientPhoneRequired = errors.New("recipient contact: phone is required")
	ErrRecipientPhoneInvalid  = errors.New("recipient contact: phone format is invalid")
)

// recipientPhonePattern is the ONE order-contact phone format authority. It
// mirrors the canonical mobile contract exactly; do not fork it.
var recipientPhonePattern = regexp.MustCompile(`^(?:\+62|62|0)([0-9]{9,12})$`)

// recipientPhoneSeparators mirrors the mobile validator's tolerance for
// spaces and hyphens between digits.
var recipientPhoneSeparators = regexp.MustCompile(`[\s-]`)

// canonicalRecipientPhone digits are the value the format rule is evaluated
// against (trimmed, separators removed).
func canonicalRecipientPhone(raw string) string {
	return recipientPhoneSeparators.ReplaceAllString(strings.TrimSpace(raw), "")
}

// IsValidRecipientPhone reports whether raw satisfies the canonical phone
// contract (format only — no normalization, no OTP / network checks).
func IsValidRecipientPhone(raw string) bool {
	return recipientPhonePattern.MatchString(canonicalRecipientPhone(raw))
}
