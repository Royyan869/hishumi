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
	CreativeHeadlineMaxRunes    = 60
	CreativeDescriptionMaxRunes = 120
)

// CreativeValidationError is a typed creative validation failure.
type CreativeValidationError struct {
	Code    string
	Message string
}

func (e *CreativeValidationError) Error() string { return e.Message }

const (
	ErrCodeHeadlineRequired   = "HEADLINE_REQUIRED"
	ErrCodeHeadlineTooLong    = "HEADLINE_TOO_LONG"
	ErrCodeDescriptionTooLong = "DESCRIPTION_TOO_LONG"
)

// ValidateTitle validates and normalizes a headline/object name.
func ValidateTitle(title string) (string, error) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return "", &CreativeValidationError{Code: ErrCodeHeadlineRequired, Message: "headline is required"}
	}
	if utf8.RuneCountInString(trimmed) > CreativeHeadlineMaxRunes {
		return "", &CreativeValidationError{
			Code:    ErrCodeHeadlineTooLong,
			Message: fmt.Sprintf("headline must be %d characters or fewer", CreativeHeadlineMaxRunes),
		}
	}
	return trimmed, nil
}

// ValidateDescription validates the optional creative description.
func ValidateDescription(description *string) (*string, error) {
	if description == nil {
		return nil, nil
	}
	if utf8.RuneCountInString(strings.TrimSpace(*description)) > CreativeDescriptionMaxRunes {
		return nil, &CreativeValidationError{
			Code:    ErrCodeDescriptionTooLong,
			Message: fmt.Sprintf("description must be %d characters or fewer", CreativeDescriptionMaxRunes),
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
func ValidateMediaType(mediaType CreativeMediaType) error {
	if !mediaType.IsValid() {
		return fmt.Errorf("invalid media type: %s", mediaType)
	}
	return nil
}
