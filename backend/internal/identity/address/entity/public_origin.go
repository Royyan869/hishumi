package entity

import "strings"

// BuildPublicOriginSummary returns the public-safe origin summary of an
// address: "City, Province".
//
// ONE IMPLEMENTATION of the public-address redaction rule — it deliberately
// excludes street, district, village, postal code and coordinates (addresses
// carry no recipient/phone at all since the contact purge). Every surface
// that shows an address publicly (commerce detail seller cards, public
// profile) goes through this function, so the redaction
// boundary cannot drift per caller.
//
// A nil address yields "" (hide rather than fabricate).
func BuildPublicOriginSummary(address *Address) string {
	if address == nil {
		return ""
	}

	parts := make([]string, 0, 2)
	if city := strings.TrimSpace(address.CityName); city != "" {
		parts = append(parts, city)
	}
	if province := strings.TrimSpace(address.ProvinceName); province != "" {
		parts = append(parts, province)
	}

	return strings.Join(parts, ", ")
}

// PublicMapLocation is the public-safe map location of an address: the
// coordinates the owner EXPLICITLY chose to share, plus the place label the
// owner typed.
//
// It is a DIFFERENT concept from BuildPublicOriginSummary, on purpose:
//   - the origin line is redacted text ("City, Province") and never coordinates;
//   - the map location is a clickable pin, and it exists only when the owner
//     opted in (IsMapLocationShared) AND a real pinpoint exists.
//
// A stored coordinate is never consent to publish it: sharing defaults to
// false, so coordinates collected for delivery never leak through this path.
type PublicMapLocation struct {
	Label     string
	Latitude  float64
	Longitude float64
}

// BuildPublicMapLocation returns the shareable map location of an address, or
// nil when the owner did not opt in or no pinpoint exists. The label is the
// owner's own text; when it is empty the caller supplies a neutral fallback.
func BuildPublicMapLocation(address *Address) *PublicMapLocation {
	if address == nil || !address.IsMapLocationShared {
		return nil
	}
	if address.Latitude == nil || address.Longitude == nil {
		return nil
	}
	return &PublicMapLocation{
		Label:     strings.TrimSpace(address.Nickname),
		Latitude:  *address.Latitude,
		Longitude: *address.Longitude,
	}
}
