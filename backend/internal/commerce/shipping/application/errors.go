package application

import "errors"

// Phase 0 honesty errors.
//
// These sentinel errors carry the machine-readable codes that the HTTP
// handler boundary surfaces to clients (`SHIPPING_NOT_CONFIGURED`,
// `NO_SHIPPING_OPTIONS`, `SHIPPING_OPTION_UNAVAILABLE`). Internal services
// wrap them with `%w` when adding context so handlers can branch via
// `errors.Is` instead of brittle string matching.
//
// Usage doctrine:
//   - ErrShippingNotConfigured: a selling surface has linked options but none
//     has active coverage. Returned by the Auction schedule/activation gate.
//   - ErrNoShippingSetups: for_sale has zero linked options at ORDER
//     CREATE time. Returned by OrderCreationService when the buyer is on
//     the for_sale but the seller never linked any options.
//   - ErrShippingSetupUnavailable: the buyer-selected option is not
//     covered for the buyer's province/city, or coverage exists but is
//     marked unavailable. Returned by OrderCreationService.
//   - ErrShippingPackageInvalid: the seller-supplied package content violates
//     a domain rule (e.g. a non-positive city override rate, or a city that is
//     excluded while also carrying a rate override). Handlers map it to 400.
var (
	ErrShippingNotConfigured                  = errors.New("SHIPPING_NOT_CONFIGURED: linked shipping options have no active coverage")
	ErrNoShippingSetups                       = errors.New("NO_SHIPPING_OPTIONS: for_sale has no shipping options configured")
	ErrShippingSetupUnavailable               = errors.New("SHIPPING_OPTION_UNAVAILABLE: shipping option not available for buyer address")
	ErrInvalidSellableCreateShippingSelection = errors.New("INVALID_SHIPPING_SELECTION: shipping option does not exist or does not belong to seller")
	ErrShippingPackageIncomplete              = errors.New("SHIPPING_PACKAGE_INCOMPLETE: shipping option requires at least one destination with a rate")
	ErrShippingPackageInvalid                 = errors.New("SHIPPING_PACKAGE_INVALID: shipping package validation failed")
	ErrShippingLinkedOptionUndeletable        = errors.New("SHIPPING_OPTION_LINKED: shipping option is linked to a For Sale and can only be deactivated, not deleted")
	// ErrShippingNotEditable means the owning selling surface is in a lifecycle
	// state where product shipping selection is no longer seller-editable.
	// Shipping is editable on For Sale active and on Auction
	// scheduled/active/waiting_settlement (winner present) while no order exists.
	ErrShippingNotEditable = errors.New("SHIPPING_NOT_EDITABLE: shipping configuration is not editable in the current lifecycle state")
	// ErrShippingLockedByTransaction means a transaction/order already exists
	// for the product, so changing shipping selection could affect an in-flight
	// sale. Existing orders keep their checkout snapshot.
	ErrShippingLockedByTransaction = errors.New("SHIPPING_LOCKED: shipping configuration is locked by an active transaction")
)
