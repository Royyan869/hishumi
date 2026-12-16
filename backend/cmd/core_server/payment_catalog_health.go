package main

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"

	paymentmethodcatalog "github.com/hishumi/backend/internal/commerce/paymentmethod/catalog"
	subscriptionbootstrap "github.com/hishumi/backend/internal/commerce/subscription/bootstrap"
	"github.com/hishumi/backend/internal/platform/logger"
	"github.com/hishumi/backend/pkg/database"
)

// ============================================================================
// PAYMENT METHOD CATALOG — boot ensure + readiness view (PAY-REF-01)
// ============================================================================
//
// The catalog itself lives in internal/commerce/paymentmethod/catalog. This file
// only activates it at boot and reports its state through the EXISTING
// canonical readiness authority (evaluateReadiness / GET /health/ready). It
// deliberately creates no second health surface, exactly like
// payment_callback_health.go.
//
// WHY A READINESS VIEW AT ALL
//
// Before this, a missing method row was indistinguishable from a legitimately
// empty one: ListEnabled returns an empty slice with no error, so every payment
// surface rendered "no methods available" as if that were the configured truth.
// Readiness must be able to answer "is the payable capability set present?"
// separately from "has an operator enabled and priced any of it?".

const (
	catalogStateReady      = "ready"
	catalogStateIncomplete = "incomplete"
	catalogStateProbeError = "probe_error"

	// catalogEnsureTimeout bounds the boot-time ensure. It runs against a local
	// database and performs at most one small INSERT per catalog entry; a hang
	// here would block boot for no benefit.
	catalogEnsureTimeout = 10 * time.Second
)

// errCatalogDBUnavailable is reported as a probe error, never as an empty
// (and therefore apparently healthy) catalog.
var errCatalogDBUnavailable = errors.New("payment catalog probe: database unavailable")

// PaymentCatalogHealth is the readiness view of the payment method catalog.
type PaymentCatalogHealth struct {
	State string `json:"state"`
	// Degraded means the catalog is structurally incomplete: at least one
	// provider-supported method is absent, so some payment entry point cannot
	// be served at all. That is a defect, not a configuration choice.
	Degraded bool   `json:"degraded"`
	Reason   string `json:"reason,omitempty"`
	// Missing lists catalog codes that are absent from payment_methods. Empty
	// means every provider-supported capability exists as a row.
	Missing []string `json:"missing"`
	// EnabledCount is reported, never gated: zero enabled methods is a
	// legitimate operational state (an operator has not enabled anything yet),
	// not a broken runtime. Reporting it separately keeps "capability present"
	// and "capability switched on" from being confused — which is exactly the
	// confusion that produced the original empty screen.
	EnabledCount int `json:"enabled_count"`

	// SubscriptionConfig reports whether the canonical seller subscription
	// configuration row exists. Unlike the catalog, ABSENCE here is a defect:
	// without it the entire seller registration/renewal path returns
	// NO_ACTIVE_CONFIG, so it is gated rather than merely reported.
	SubscriptionConfig SellerSubscriptionConfigHealth `json:"subscription_config"`
}

// SellerSubscriptionConfigHealth is the readiness view of the singleton
// seller_subscription_configs row (the seller registration/renewal price).
type SellerSubscriptionConfigHealth struct {
	State   string   `json:"state"`
	Degraded bool    `json:"degraded"`
	Reason  string   `json:"reason,omitempty"`
	// Configured is true when an active row exists and the seller path can work.
	Configured bool `json:"configured"`
	// EnabledCount is the number of enabled rows. Canonical is exactly 1; more
	// than one is ambiguity, zero means an operator disabled the price.
	EnabledCount int `json:"enabled_count"`
}

// assessPaymentCatalogHealth is the PURE decision function: given the catalog
// manifest and the rows actually present, it produces the readiness view. No
// I/O, so the truth table is directly testable.
//
// Severity doctrine mirrors the existing readiness dimensions:
//   - An incomplete catalog sets Degraded, which fails readiness outside
//     development while development stays ready-but-visible.
//   - A probe error (could not read the table) is degraded too: "unknown" must
//     never be reported as healthy.
//   - Zero enabled methods does NOT set Degraded.
func assessPaymentCatalogHealth(catalogCodes []string, present map[string]bool, enabledCount int, probeErr error) PaymentCatalogHealth {
	if probeErr != nil {
		return PaymentCatalogHealth{
			State:        catalogStateProbeError,
			Degraded:     true,
			Reason:       "could not read payment_methods: " + probeErr.Error(),
			EnabledCount: enabledCount,
		}
	}

	missing := make([]string, 0, len(catalogCodes))
	for _, code := range catalogCodes {
		if !present[code] {
			missing = append(missing, code)
		}
	}
	if len(missing) > 0 {
		return PaymentCatalogHealth{
			State:        catalogStateIncomplete,
			Degraded:     true,
			Reason:       "payment method catalog is incomplete; some payment entry points cannot be served",
			Missing:      missing,
			EnabledCount: enabledCount,
		}
	}

	return PaymentCatalogHealth{
		State:        catalogStateReady,
		Degraded:     false,
		Missing:      []string{},
		EnabledCount: enabledCount,
	}
}

// assessSellerSubscriptionConfigHealth is the PURE decision function for the
// singleton seller subscription configuration row.
//
// Severity doctrine: absence is a DEFECT (the entire seller registration and
// renewal path returns NO_ACTIVE_CONFIG and no seller can subscribe), so it
// gates readiness outside development exactly like an incomplete catalog. More
// than one enabled row is ambiguity — pricing would be non-deterministic — and
// is also degraded.
func assessSellerSubscriptionConfigHealth(probeErr error, totalRows, enabledRows int) SellerSubscriptionConfigHealth {
	if probeErr != nil {
		return SellerSubscriptionConfigHealth{
			State:    catalogStateProbeError,
			Degraded: true,
			Reason:   "could not read seller_subscription_configs: " + probeErr.Error(),
		}
	}
	if totalRows == 0 {
		return SellerSubscriptionConfigHealth{
			State:        catalogStateIncomplete,
			Degraded:     true,
			Reason:       "seller subscription configuration is missing; the seller registration and renewal path cannot price a subscription",
			Configured:   false,
			EnabledCount: 0,
		}
	}
	if enabledRows == 0 {
		// Configuration exists but an operator disabled it. That is an explicit
		// operational decision (e.g. pause seller signups), not missing data.
		return SellerSubscriptionConfigHealth{
			State:        catalogStateReady,
			Degraded:     false,
			Configured:   false,
			EnabledCount: 0,
		}
	}
	if enabledRows > 1 {
		return SellerSubscriptionConfigHealth{
			State:        catalogStateIncomplete,
			Degraded:     true,
			Reason:       "more than one enabled seller subscription configuration exists; pricing is ambiguous",
			Configured:   true,
			EnabledCount: enabledRows,
		}
	}
	return SellerSubscriptionConfigHealth{
		State:        catalogStateReady,
		Degraded:     false,
		Configured:   true,
		EnabledCount: enabledRows,
	}
}

// ensurePaymentMethodCatalog restores missing catalog entries at boot.
//
// Non-fatal by design (see the call site): a missing method must be visible and
// recoverable, not a boot blocker. Every outcome is logged with enough detail
// to diagnose which entries were missing.
func ensurePaymentMethodCatalog(database *database.DB, log *logger.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), catalogEnsureTimeout)
	defer cancel()

	created, err := paymentmethodcatalog.Ensure(ctx, database.Pool())
	if err != nil {
		log.Error("payment_method_catalog_ensure_failed",
			zap.Error(err),
			zap.String("consequence", "payment methods may be missing; readiness will report payment_catalog.incomplete"),
		)
	} else if created > 0 {
		log.Warn("payment_method_catalog_restored",
			zap.Int("created", created),
			zap.String("state", "restored methods carry the canonical seed state: enabled with the public-baseline fee formula"),
		)
	} else {
		log.Info("payment_method_catalog_ready", zap.Int("catalog_size", len(paymentmethodcatalog.Codes())))
	}

	// The seller subscription price had the identical unrecoverable-on-reset
	// defect (seeded only by migration 000001). Restore the Owner-approved
	// baseline when the table is completely empty.
	cfgCreated, cfgErr := subscriptionbootstrap.EnsureActiveConfig(ctx, database.Pool())
	if cfgErr != nil {
		log.Error("seller_subscription_config_ensure_failed",
			zap.Error(cfgErr),
			zap.String("consequence", "seller registration and renewal may return NO_ACTIVE_CONFIG; readiness reports payment_catalog.subscription_config"),
		)
	} else if cfgCreated {
		log.Warn("seller_subscription_config_restored",
			zap.Int64("yearly_fee_rupiah", subscriptionbootstrap.CanonicalYearlyFeeRupiah),
			zap.Int("duration_days", subscriptionbootstrap.CanonicalDurationDays),
		)
	}
}

// probePaymentCatalogHealth reads the catalog AND the seller subscription config
// state for one readiness request.
//
// A failure to read is reported as probe_error rather than as empty (and
// therefore apparently healthy) data.
func probePaymentCatalogHealth(ctx context.Context, database *database.DB, catalogCodes []string) PaymentCatalogHealth {
	if database == nil {
		return assessPaymentCatalogHealth(catalogCodes, nil, 0, errCatalogDBUnavailable)
	}

	health, probeErr := probeCatalogRows(ctx, database, catalogCodes)
	if probeErr != nil {
		return health
	}

	// Seller subscription configuration — the seller registration/renewal price.
	var totalRows, enabledRows int
	if err := database.Pool().QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE enabled)
		FROM seller_subscription_configs
	`).Scan(&totalRows, &enabledRows); err != nil {
		health.SubscriptionConfig = assessSellerSubscriptionConfigHealth(err, 0, 0)
		return health
	}
	health.SubscriptionConfig = assessSellerSubscriptionConfigHealth(nil, totalRows, enabledRows)
	return health
}

// probeCatalogRows reads the payment method rows themselves. Split out so a
// catalog read failure and a subscription-config read failure are reported
// against the dimension that actually failed.
func probeCatalogRows(ctx context.Context, database *database.DB, catalogCodes []string) (PaymentCatalogHealth, error) {
	rows, err := database.Pool().Query(ctx, `
		SELECT method_code, enabled FROM payment_methods WHERE method_code = ANY($1)
	`, catalogCodes)
	if err != nil {
		return assessPaymentCatalogHealth(catalogCodes, nil, 0, err), err
	}
	defer rows.Close()

	present := make(map[string]bool, len(catalogCodes))
	enabled := 0
	for rows.Next() {
		var code string
		var isEnabled bool
		if err := rows.Scan(&code, &isEnabled); err != nil {
			return assessPaymentCatalogHealth(catalogCodes, nil, 0, err), err
		}
		present[code] = true
		if isEnabled {
			enabled++
		}
	}
	if err := rows.Err(); err != nil {
		return assessPaymentCatalogHealth(catalogCodes, nil, 0, err), err
	}

	return assessPaymentCatalogHealth(catalogCodes, present, enabled, nil), nil
}
