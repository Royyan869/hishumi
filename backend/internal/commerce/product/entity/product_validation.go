package entity

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// Canonical allowed certificate values.
//
// This entity is the ONE authority for the certificate vocabulary.
// [CanonicalCertificateOrder] is what `shared.NormalizeCertificates` reads for
// validation and ordering, so product validation and the commerce wire layer
// can never drift apart again.
//
// Business truth (owner): a certificate is a plain statement the seller makes
// about the fish — contest, breeder, import, or health. It is product content
// like variety/breeder/bloodline, never a document upload.
const (
	CertificateBreeder = "breeder"
	CertificateContest = "contest"
	CertificateImport  = "import"
	CertificateHealth  = "health"
)

// CanonicalCertificateOrder lists the accepted certificate values in the order
// they are persisted and rendered to buyers.
var CanonicalCertificateOrder = []string{
	CertificateBreeder,
	CertificateContest,
	CertificateImport,
	CertificateHealth,
}

var allowedCertificates = func() map[string]struct{} {
	set := make(map[string]struct{}, len(CanonicalCertificateOrder))
	for _, value := range CanonicalCertificateOrder {
		set[value] = struct{}{}
	}
	return set
}()

// ValidateTitle validates a product title pointer for update flows.
// Nil means absent (no change). Non-nil is trimmed and must be 1..200.
func ValidateTitle(title *string) error {
	if title == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*title)
	if trimmed == "" {
		return fmt.Errorf("title is required")
	}
	if len(trimmed) < 1 || len(trimmed) > 200 {
		return fmt.Errorf("title must be between 1 and 200 characters")
	}
	return nil
}

// ValidateDescription validates description pointer (max 5000).
func ValidateDescription(desc *string) error {
	if desc == nil {
		return nil
	}
	if len(*desc) > 5000 {
		return fmt.Errorf("description must be at most 5000 characters")
	}
	return nil
}

// ValidateCertificates validates certificates slice pointer.
// Nil means absent. Empty slice means clear. Each value must be allowed.
func ValidateCertificates(certs *[]string) error {
	if certs == nil {
		return nil
	}
	for _, c := range *certs {
		if _, ok := allowedCertificates[c]; !ok {
			return fmt.Errorf(
				"invalid certificate value %q: allowed %s",
				c,
				strings.Join(CanonicalCertificateOrder, ", "),
			)
		}
	}
	return nil
}

// Canonical allowed gender values.
//
// Business truth (owner): gender is REQUIRED on create for both selling
// surfaces (For Sale and Auction). `unknown` is an EXPLICIT seller choice
// meaning "seller does not know the sex" — it must never be auto-filled for
// an untouched input. Mobile enforces selection; the backend enforces the
// closed value set so direct API callers cannot persist anything else.
const (
	GenderMale    = "male"
	GenderFemale  = "female"
	GenderUnknown = "unknown"
)

// CanonicalGenders lists the accepted gender values for product create.
var CanonicalGenders = []string{
	GenderMale,
	GenderFemale,
	GenderUnknown,
}

var allowedGenders = func() map[string]struct{} {
	set := make(map[string]struct{}, len(CanonicalGenders))
	for _, value := range CanonicalGenders {
		set[value] = struct{}{}
	}
	return set
}()

// ValidateGenderValue validates a non-empty gender string against the
// canonical closed set. Comparison is exact (lowercase wire values);
// surrounding whitespace is trimmed before comparison.
func ValidateGenderValue(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("gender is required: allowed %s", strings.Join(CanonicalGenders, ", "))
	}
	if _, ok := allowedGenders[trimmed]; !ok {
		return fmt.Errorf(
			"invalid gender value %q: allowed %s",
			value,
			strings.Join(CanonicalGenders, ", "),
		)
	}
	return nil
}

// ValidateGender validates a REQUIRED gender pointer (create flows).
// Nil means absent and is rejected — gender must be explicitly chosen.
func ValidateGender(gender *string) error {
	if gender == nil {
		return fmt.Errorf("gender is required: allowed %s", strings.Join(CanonicalGenders, ", "))
	}
	return ValidateGenderValue(*gender)
}

// ValidateGenderOptional validates an OPTIONAL gender pointer (patch/update
// flows). Nil means absent (no change) and is allowed; a provided value —
// including an empty string — must be in the canonical set.
func ValidateGenderOptional(gender *string) error {
	if gender == nil {
		return nil
	}
	return ValidateGenderValue(*gender)
}

// ValidateVarietySource enforces the canonical XOR on the wire form:
// exactly one of variety_id (master UUID) or variety_custom (name) must be
// set. Blank custom is rejected. variety_id must be a valid UUID when
// present — master is NEVER identified by display-name matching.
func ValidateVarietySource(varietyID *string, varietyCustom *string) error {
	hasMaster := varietyID != nil && strings.TrimSpace(*varietyID) != ""
	hasCustom := varietyCustom != nil && strings.TrimSpace(*varietyCustom) != ""
	if hasMaster && hasCustom {
		return fmt.Errorf("variety_id and variety_custom are mutually exclusive")
	}
	if !hasMaster && !hasCustom {
		return fmt.Errorf("variety source is required: variety_id or variety_custom")
	}
	if hasMaster {
		if _, err := uuid.Parse(strings.TrimSpace(*varietyID)); err != nil {
			return fmt.Errorf("variety_id must be a valid UUID")
		}
	}
	if hasCustom && strings.TrimSpace(*varietyCustom) == "" {
		return fmt.Errorf("variety_custom must not be blank")
	}
	return nil
}

// ParseVarietySource converts the wire XOR pair into typed optional values.
// Returns nil/nil only when both inputs are absent (caller decides whether
// that is allowed for the operation).
func ParseVarietySource(varietyID *string, varietyCustom *string) (*uuid.UUID, *string, error) {
	if err := ValidateVarietySource(varietyID, varietyCustom); err != nil {
		return nil, nil, err
	}
	if varietyID != nil && strings.TrimSpace(*varietyID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(*varietyID))
		if err != nil {
			return nil, nil, fmt.Errorf("variety_id must be a valid UUID")
		}
		return &id, nil, nil
	}
	if varietyCustom != nil {
		custom := strings.TrimSpace(*varietyCustom)
		return nil, &custom, nil
	}
	return nil, nil, nil
}

// ValidateCreateProductContent enforces the required product-content contract
// for inline-mint create flows (both For Sale and Auction when no existing
// product_id is reused). A variety source, size, gender, and at least one
// media item are required; age/breeder/bloodline/certificates stay optional.
// Media is counted, not inspected — shape validation lives in the media
// request layer (ResolveProductMedia).
//
// Variety source is the explicit XOR pair (variety_id XOR variety_custom).
// Master existence is verified by the service against the varieties table.
func ValidateCreateProductContent(varietyID *string, varietyCustom *string, sizeCM *int, ageMonths *int, gender *string, mediaCount int) error {
	if err := ValidateVarietySource(varietyID, varietyCustom); err != nil {
		return err
	}
	if sizeCM == nil || *sizeCM <= 0 {
		return fmt.Errorf("size_cm is required and must be more than 0")
	}
	if err := ValidateAgeMonthsOptional(ageMonths); err != nil {
		return err
	}
	if err := ValidateGender(gender); err != nil {
		return err
	}
	if mediaCount <= 0 {
		return fmt.Errorf("at least 1 media is required")
	}
	return nil
}

// ValidatePreparationTime validates preparation time pointer via canonical enum.
func ValidatePreparationTime(pt *string) error {
	if pt == nil {
		return nil
	}
	// Use string check against canonical values to avoid import cycle with forsale entity.
	switch *pt {
	case "1_3_days", "4_7_days", "8_15_days":
		return nil
	default:
		return fmt.Errorf("invalid preparation_time %q: allowed 1_3_days, 4_7_days, 8_15_days", *pt)
	}
}

// ProductContentPatch holds the canonical seller-editable Product content
// (title/description/media/koi attributes/preparation).
// Nil means absent (preserve), non-nil means set (including empty slice for clear).
// SellerID, ID, SellingSurface are intentionally absent (creation-only/immutable).
type ProductContentPatch struct {
	Title           *string
	Description     *string
	MediaURLs       *[]ProductMedia
	SizeCM          *int
	AgeMonths       *int
	Gender          *string
	Breeder         *string
	Bloodline       *string
	Certificates    *[]string
	PreparationTime *string
}

// ValidateSizeCMOptional validates an OPTIONAL size pointer (patch flows).
// Nil means absent (preserve). A provided value must be more than 0 cm.
func ValidateSizeCMOptional(sizeCM *int) error {
	if sizeCM == nil {
		return nil
	}
	if *sizeCM <= 0 {
		return fmt.Errorf("size_cm must be more than 0")
	}
	return nil
}

// ValidateAgeMonthsOptional validates an OPTIONAL age pointer (patch flows
// and create). Nil means unknown (preserve). A provided value must not be
// negative — 0 is a real age (newborn), distinct from unknown.
func ValidateAgeMonthsOptional(ageMonths *int) error {
	if ageMonths == nil {
		return nil
	}
	if *ageMonths < 0 {
		return fmt.Errorf("age_months must be 0 or more")
	}
	return nil
}

// Validate validates the patch using canonical rules.
//
// Nil means absent (preserve) for every field; provided koi values must be
// valid — in particular a provided gender is allowlist-checked, so no edit
// path (relist, scheduled update) can persist an invalid gender that create
// would reject.
func (p *ProductContentPatch) Validate() error {
	if err := ValidateTitle(p.Title); err != nil {
		return err
	}
	if err := ValidateDescription(p.Description); err != nil {
		return err
	}
	if err := ValidateCertificates(p.Certificates); err != nil {
		return err
	}
	if err := ValidatePreparationTime(p.PreparationTime); err != nil {
		return err
	}
	if err := ValidateSizeCMOptional(p.SizeCM); err != nil {
		return err
	}
	if err := ValidateAgeMonthsOptional(p.AgeMonths); err != nil {
		return err
	}
	if err := ValidateGenderOptional(p.Gender); err != nil {
		return err
	}
	return nil
}

// ApplyTo applies patch to product (mutates in place). Caller must have validated.
func (p *ProductContentPatch) ApplyTo(product *Product) {
	if p.Title != nil {
		product.Title = strings.TrimSpace(*p.Title)
	}
	if p.Description != nil {
		product.Description = *p.Description
	}
	if p.MediaURLs != nil {
		product.MediaURLs = *p.MediaURLs
	}
	if p.SizeCM != nil {
		product.SizeCm = p.SizeCM
	}
	if p.AgeMonths != nil {
		product.AgeMonths = p.AgeMonths
	}
	if p.Gender != nil {
		product.Gender = p.Gender
	}
	if p.Breeder != nil {
		product.Breeder = p.Breeder
	}
	if p.Bloodline != nil {
		product.Bloodline = p.Bloodline
	}
	if p.Certificates != nil {
		product.Certificates = *p.Certificates
	}
	if p.PreparationTime != nil {
		product.PreparationTime = *p.PreparationTime
	}
}
