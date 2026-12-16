package entity

import "errors"

// ErrKYCRequired is the one canonical business error returned when a
// transaction action is blocked because the user's global KYC status is not
// `approved`.
//
// Both transaction gates (Buy purchase completion and Auction bid placement)
// return this exact sentinel. The HTTP layer maps it to the stable
// machine-readable code `KYC_REQUIRED` so clients can send the user to the
// existing global verification route.
//
// It is intentionally a pure sentinel: no KYC lifecycle state, NIK, reviewer,
// or review reason is exposed through it.
var ErrKYCRequired = errors.New("global KYC approval required")
