package entity

import (
	"regexp"
	"strings"
)

// Phone number contract for the identity/user domain.
//
// Owner canonical (Batch 06): phone verification is OPTIONAL. The stored phone
// number is user-editable at any time; changing it always invalidates the
// previous verification. Only an OTP success for the stored number may set
// PhoneVerified=true.
//
// FORMAT: the canonical Indonesian shape already used by the mobile authority
// (shared/helpers/canonical_phone_validator.dart) and the order contact
// authority:
//
//	^(?:\+62|62|0)([0-9]{9,12})$
//
// Whitespace and hyphens between digits are tolerated (stripped only for
// validation/comparison, never used to rewrite the stored value).
var (
	identityPhonePattern    = regexp.MustCompile(`^(?:\+62|62|0)([0-9]{9,12})$`)
	identityPhoneSeparators = regexp.MustCompile(`[\s-]`)
)

// canonicalPhoneIdentity returns the comparable digit identity for an
// Indonesian phone number: the same number written as `62` + national digits.
// The second result is false when the input does not satisfy the canonical
// format. This function is for comparison only — it never rewrites the value
// persisted in users.phone_number.
func canonicalPhoneIdentity(raw string) (string, bool) {
	cleaned := identityPhoneSeparators.ReplaceAllString(strings.TrimSpace(raw), "")
	matches := identityPhonePattern.FindStringSubmatch(cleaned)
	if matches == nil {
		return "", false
	}
	return "62" + matches[1], true
}

// IsValidPhoneNumber reports whether raw satisfies the canonical Indonesian
// phone format. Empty input is not a phone number (clearing is handled by the
// caller as an explicit empty value).
func IsValidPhoneNumber(raw string) bool {
	_, ok := canonicalPhoneIdentity(raw)
	return ok
}

// SamePhoneNumber reports whether two phone values represent the same number,
// tolerating the canonical `+62`, `62`, and `0` representations plus spaces and
// hyphens. Invalid values fall back to exact trimmed equality so a broken
// legacy value is never silently treated as another number.
func SamePhoneNumber(a, b string) bool {
	trimmedA := strings.TrimSpace(a)
	trimmedB := strings.TrimSpace(b)
	if trimmedA == "" || trimmedB == "" {
		return trimmedA == trimmedB
	}

	canonicalA, okA := canonicalPhoneIdentity(trimmedA)
	canonicalB, okB := canonicalPhoneIdentity(trimmedB)
	if okA && okB {
		return canonicalA == canonicalB
	}
	return trimmedA == trimmedB
}

// PhoneNumberChanged reports whether an incoming profile value changes the
// number currently stored. nil and the empty string both mean "no number".
// A change requires the backend to clear PhoneVerified/PhoneVerifiedAt.
func PhoneNumberChanged(stored *string, incoming string) bool {
	incoming = strings.TrimSpace(incoming)
	if stored == nil || strings.TrimSpace(*stored) == "" {
		return incoming != ""
	}
	if incoming == "" {
		return true
	}
	return !SamePhoneNumber(*stored, incoming)
}
