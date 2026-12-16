package entity

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Creative content limits (technical reuse of the Owner-approved headline
// bound; no new marketing policy).
const (
	ExternalProductHeadlineMaxRunes    = 60
	ExternalProductDescriptionMaxRunes = 120
)

// ExternalProductValidationError is a typed creative validation failure.
type ExternalProductValidationError struct {
	Code    string
	Message string
}

func (e *ExternalProductValidationError) Error() string { return e.Message }

const (
	ErrCodeHeadlineRequired   = "HEADLINE_REQUIRED"
	ErrCodeHeadlineTooLong    = "HEADLINE_TOO_LONG"
	ErrCodeDescriptionTooLong = "DESCRIPTION_TOO_LONG"
)

// ValidateTitle validates and normalizes a headline/object name.
func ValidateTitle(title string) (string, error) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return "", &ExternalProductValidationError{Code: ErrCodeHeadlineRequired, Message: "headline is required"}
	}
	if utf8.RuneCountInString(trimmed) > ExternalProductHeadlineMaxRunes {
		return "", &ExternalProductValidationError{
			Code:    ErrCodeHeadlineTooLong,
			Message: fmt.Sprintf("headline must be %d characters or fewer", ExternalProductHeadlineMaxRunes),
		}
	}
	return trimmed, nil
}

// ValidateDescription validates the optional creative description.
func ValidateDescription(description *string) (*string, error) {
	if description == nil {
		return nil, nil
	}
	if utf8.RuneCountInString(strings.TrimSpace(*description)) > ExternalProductDescriptionMaxRunes {
		return nil, &ExternalProductValidationError{
			Code:    ErrCodeDescriptionTooLong,
			Message: fmt.Sprintf("description must be %d characters or fewer", ExternalProductDescriptionMaxRunes),
		}
	}
	return description, nil
}

// ValidateExternalURL validates a basic http/https URL and returns a normalized value.
func ValidateExternalURL(raw string) (string, error) { return NormalizeExternalURL(raw) }

// NormalizeExternalURL trims and canonicalizes a URL for storage.
func NormalizeExternalURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("external_url is required")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid external_url: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("external_url must use http or https")
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("external_url must include a host")
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Fragment = ""
	return parsed.String(), nil
}

// ValidateMediaType validates the canonical media type.
func ValidateMediaType(mediaType ExternalProductMediaType) error {
	if !mediaType.IsValid() {
		return fmt.Errorf("invalid media type: %s", mediaType)
	}
	return nil
}
