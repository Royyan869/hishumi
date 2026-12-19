// Package sensitive provides defensive detection/validation for secret and
// sensitive data that must never be persisted into event payloads or audit
// records (Owner decisions B-13, B-14, B-03).
package sensitive

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrSensitiveData is returned when a value contains a field or literal that
// is forbidden in event payloads or audit records. The error deliberately does
// not include the offending value.
var ErrSensitiveData = errors.New("sensitive data is forbidden")

var (
	nikDigits16 = regexp.MustCompile(`(^|[^0-9])[0-9]{16}([^0-9]|$)`)
	fullNumeric = regexp.MustCompile(`^[0-9]{10,19}$`)
	jwtLike     = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`)
	bearerLike  = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._-]{8,}`)
)

// forbiddenKeyWords are normalized key fragments that identify secret or
// sensitive data. Reference keys such as bank_account_id are allowed.
var forbiddenKeyWords = []string{
	"password",
	"passwd",
	"passphrase",
	"token",
	"secret",
	"authorization",
	"cookie",
	"credential",
	"privatekey",
	"apikey",
	"cvv",
	"otp",
	"nik",
	"ktp",
	"selfie",
	"evidence",
	"accountnumber",
	"bankaccountnumber",
	"cardnumber",
	"iban",
}

func normalizeKey(key string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(key) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ValidateKey rejects keys that identify secrets, credentials, KYC evidence,
// raw NIK, or full bank account/card numbers. Explicit ID/reference fields
// (for example bank_account_id or pricing_token_id) are allowed.
func ValidateKey(key string) error {
	normalized := normalizeKey(key)
	if normalized == "" {
		return nil
	}
	// A reference/identifier key is an opaque pointer, not the sensitive value.
	if strings.HasSuffix(normalized, "id") ||
		strings.HasSuffix(normalized, "ids") ||
		strings.HasSuffix(normalized, "ref") ||
		strings.HasSuffix(normalized, "reference") {
		// Exact "nik_id" is still a reference; exact "password_id" is odd but
		// also only an identifier. Keep the allowlist narrow.
		return nil
	}
	if normalized == "pin" {
		return fmt.Errorf("%w: forbidden field %q", ErrSensitiveData, key)
	}
	// Boolean/provenance flags about NIK binding do not contain the NIK value.
	if normalized == "nikbound" || normalized == "hasnik" || normalized == "nikverified" {
		return nil
	}
	for _, word := range forbiddenKeyWords {
		if strings.Contains(normalized, word) {
			return fmt.Errorf("%w: forbidden field %q", ErrSensitiveData, key)
		}
	}
	return nil
}

// ValidateText checks a free-text value (reason, outcome, actor_ref, etc.) for
// forbidden secret/PII shapes. It returns ErrSensitiveData without echoing the
// value.
func ValidateText(field, value string) error {
	if value == "" {
		return nil
	}
	lower := strings.ToLower(value)
	if strings.Contains(lower, "password=") ||
		strings.Contains(lower, "passwd=") ||
		strings.Contains(lower, "token=") ||
		strings.Contains(lower, "secret=") ||
		strings.Contains(lower, "authorization:") {
		return fmt.Errorf("%w: forbidden credential literal in %s", ErrSensitiveData, field)
	}
	if jwtLike.MatchString(value) || bearerLike.MatchString(value) {
		return fmt.Errorf("%w: forbidden token literal in %s", ErrSensitiveData, field)
	}
	if nikDigits16.MatchString(value) || fullNumeric.MatchString(strings.TrimSpace(value)) {
		return fmt.Errorf("%w: forbidden long numeric identifier in %s", ErrSensitiveData, field)
	}
	return nil
}

// ValidateJSON validates an arbitrary JSON-like value. Keys are checked
// recursively and string leaves are checked for sensitive literals.
func ValidateJSON(value any, root string) error {
	if value == nil {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("%s is not JSON-serializable: %w", root, err)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return fmt.Errorf("%s is not valid JSON: %w", root, err)
	}
	return validateDecoded(decoded, root)
}

func validateDecoded(v any, path string) error {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if err := ValidateKey(k); err != nil {
				return fmt.Errorf("%s.%s: %w", path, k, err)
			}
			if err := validateDecoded(child, path+"."+k); err != nil {
				return err
			}
		}
	case []any:
		for i, child := range x {
			if err := validateDecoded(child, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	case string:
		if err := validateJSONString(path, x); err != nil {
			return err
		}
	}
	return nil
}

func validateJSONString(field, value string) error {
	if value == "" {
		return nil
	}
	lower := strings.ToLower(value)
	if strings.Contains(lower, "password=") ||
		strings.Contains(lower, "passwd=") ||
		strings.Contains(lower, "token=") ||
		strings.Contains(lower, "secret=") ||
		strings.Contains(lower, "authorization:") {
		return fmt.Errorf("%w: forbidden credential literal in %s", ErrSensitiveData, field)
	}
	if jwtLike.MatchString(value) || bearerLike.MatchString(value) || nikDigits16.MatchString(value) {
		return fmt.Errorf("%w: forbidden sensitive literal in %s", ErrSensitiveData, field)
	}
	return nil
}
