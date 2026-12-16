// DOMAIN: PAYMENT METHOD CATALOG
//
// The ONE authority for WHICH payment method codes may exist in HiShumi.
//
// Separation of concerns (owner-mandated):
//
//   - Provider capability (this file) — the fixed set of method_codes and the
//     Midtrans Snap channel codes each one may map to. Code-owned. An admin
//     can never invent a method_code, because a code with no valid provider
//     channel would present a payable method the gateway cannot process.
//   - Operational configuration (payment_methods rows) — enabled, fee formula,
//     rate_source, sort_order, display_name, and the channel SUBSET actually
//     offered. Admin-managed through PUT /admin/payment-methods/:code, subject
//     to entity.ValidateConfig.
//
// WHY THIS EXISTS
//
// The canonical method rows used to exist ONLY as migration INSERTs (000006,
// 000007, 000088). A migration ledger records a version as applied and never
// replays it, so once those rows were removed the database could never regain
// them: `cmd/migrate` reported itself up to date while payment_methods held
// zero rows, and every payment surface silently rendered that as "no methods
// available". Reference data must be re-ensurable at runtime, not only at the
// instant a migration first ran.
//
// ENSURE SEMANTICS (deliberately non-destructive)
//
//   INSERT ... ON CONFLICT (method_code) DO NOTHING
//
// Ensure only creates MISSING entries. It never updates an existing row, so it
// cannot silently reset admin-managed fees, display names, sort order, channel
// selection, or disabled state on every boot.
//
// A restored row is created in EXACTLY the canonical seed state that migrations
// 000006 / 000007 / 000088 define: enabled, with the canonical public-baseline
// fee formula. That parity is the point. Ensure previously created restored rows
// DISABLED, which made a repaired database permanently different from a fresh
// one: the migration chain says "all eight methods are available", Ensure said
// "capability exists, availability pending", and every payment surface therefore
// rendered "no payment method available" on a database that had merely lost its
// rows. Two states for the same canonical fact is the defect this closes.
//
// Non-destruction is preserved because enabling happens only on INSERT: a row an
// operator has since disabled is an existing row, and ON CONFLICT DO NOTHING
// never touches it. Ensure cannot resurrect a deliberate disable.
package catalog

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// entry is one provider-supported payment method capability together with the
// canonical PUBLIC-BASELINE fee formula that the migration chain defines for it.
//
// The fee fields are reference data, not a business decision by this package:
// they reproduce exactly what migrations 000006 / 000007 / 000088 seed, all
// tagged rate_source = 'public_baseline' (Midtrans public pricing, NOT a
// merchant-contract rate). Carrying them here is what makes a database reset
// converge on a WORKING baseline instead of on eight unusable zero-fee rows.
// An operator may override any of them through Admin; Ensure never does.
type entry struct {
	MethodCode  string
	DisplayName string
	// Enabled is the canonical seed availability, copied from the migration that
	// owns this method (000006 / 000007 / 000088 all seed true). It is what
	// Ensure writes when it recreates a missing row, so a repaired database
	// converges on the same availability a fresh migration defines.
	Enabled bool
	// Channels are the Midtrans Snap enabled_payments codes this method is
	// allowed to map to. They are drawn from
	// paymentmethodentity.AllowedMidtransChannels and must stay within it; an
	// entry that points outside that allowlist is a programming error, not a
	// runtime condition, so it is reported rather than silently dropped.
	Channels  []string
	SortOrder int

	// Canonical public-baseline formula (migrations 000006 / 000007 / 000088).
	FeeType    string
	FlatAmount int64
	PercentBps int64
	MinFee     *int64
	MaxFee     *int64
}

// entries is the canonical, ordered catalog of provider-supported methods.
//
// The set, availability, and fee formulas reproduce EXACTLY what the migration
// chain seeds (000006 + 000007 + 000088, ordering finalized by 000089). Every one
// of those migrations seeds its methods with enabled = true, so Enabled is true
// here for all eight: a repaired database must converge on the same availability
// a fresh migration defines. That is deliberate: the migrations are the
// repository's authoritative record of a fresh database's canonical state, and
// Ensure exists so a reset database converges back onto it rather than onto eight
// invisible, unusable rows. None of these values is invented by this package —
// each one is copied from the migration that owns it, and every row is tagged
// rate_source = 'public_baseline' (Midtrans public pricing, explicitly NOT a
// merchant-contract rate). An operator overrides any of them through Admin;
// Ensure never overwrites an existing row.
//
// PROVIDER CHANNEL EVIDENCE: the channel codes below are the canonical seed and
// all live inside entity.AllowedMidtransChannels. Note that Snap token creation
// accepts ARBITRARY strings for enabled_payments (proven: a negative control
// with 'totally_bogus_channel' and 'kredivo' is accepted), so that API cannot
// confirm or refute a channel code. Actual per-channel validity remains
// UNPROVEN pending a measured merchant-dashboard/transaction check; do not
// widen or "fix" this list from documentation alone.
var entries = []entry{
	{MethodCode: "bank_transfer", DisplayName: "Transfer Bank", Enabled: true, SortOrder: 10,
		Channels: []string{"bca_va", "bni_va", "bri_va", "permata_va", "other_va"},
		FeeType: "flat", FlatAmount: 4000},
	{MethodCode: "qris", DisplayName: "QRIS", Enabled: true, SortOrder: 20,
		Channels: []string{"other_qris"},
		FeeType: "percent", PercentBps: 70, MinFee: ptr(500)},
	{MethodCode: "credit_card", DisplayName: "Kartu Kredit/Debit", Enabled: true, SortOrder: 30,
		Channels: []string{"credit_card"},
		FeeType: "percent_plus_flat", FlatAmount: 2000, PercentBps: 290},
	{MethodCode: "dana", DisplayName: "DANA", Enabled: true, SortOrder: 40,
		Channels: []string{"dana"},
		FeeType: "percent", PercentBps: 150},
	{MethodCode: "gopay", DisplayName: "GoPay", Enabled: true, SortOrder: 50,
		Channels: []string{"gopay"},
		FeeType: "percent", PercentBps: 150},
	{MethodCode: "ovo", DisplayName: "OVO", Enabled: true, SortOrder: 60,
		Channels: []string{"ovo"},
		FeeType: "percent", PercentBps: 150},
	{MethodCode: "shopeepay", DisplayName: "ShopeePay", Enabled: true, SortOrder: 70,
		Channels: []string{"shopeepay"},
		FeeType: "percent", PercentBps: 150},
	{MethodCode: "convenience_store", DisplayName: "Indomaret / Alfamart", Enabled: true, SortOrder: 80,
		Channels: []string{"alfamart", "indomaret"},
		FeeType: "flat", FlatAmount: 5000},
}

// ptr returns a pointer to v, for the nullable min/max fee columns.
func ptr(v int64) *int64 { return &v }

// executor is the minimal database surface Ensure needs. Both *pgxpool.Pool
// (cmd/migrate) and db.Tx (cmd/core_server bootstrap, tests) satisfy it, so the
// catalog has exactly one implementation and no per-caller variant.
type executor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, arguments ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, arguments ...any) pgx.Row
}

// Codes returns every catalog method code in display order. This is the
// authority readiness compares the database against.
func Codes() []string {
	codes := make([]string, 0, len(entries))
	for _, e := range entries {
		codes = append(codes, e.MethodCode)
	}
	return codes
}

// Entries exposes the catalog for contract tests that must prove the manifest
// agrees with the provider channel allowlist and that a restored row is priced
// with the canonical baseline formula rather than a zero placeholder.
func Entries() []entry {
	out := make([]entry, len(entries))
	for i, e := range entries {
		out[i] = entry{
			MethodCode:  e.MethodCode,
			DisplayName: e.DisplayName,
			Enabled:     e.Enabled,
			Channels:    e.Channels,
			SortOrder:   e.SortOrder,
			FeeType:     e.FeeType,
			FlatAmount:  e.FlatAmount,
			PercentBps:  e.PercentBps,
			MinFee:      e.MinFee,
			MaxFee:      e.MaxFee,
		}
	}
	return out
}

// Ensure creates every catalog entry that is missing, and nothing else.
//
// It is idempotent: a second call against the same database creates 0 rows.
// It is non-destructive: it never updates an existing row, so admin-managed
// fees, display names, channel selection, ordering, and disabled state survive
// unconditionally.
//
// A restored row is created in the canonical seed state — enabled, carrying the
// PUBLIC-BASELINE formula from the migration chain — so a repaired database is
// indistinguishable from a freshly migrated one. Enabling happens only on
// INSERT, so a row an operator later disabled is never re-enabled by a boot.
//
// Returns the number of rows created.
func Ensure(ctx context.Context, ex executor) (int, error) {
	created := 0
	for _, e := range entries {
		channels := e.Channels
		if channels == nil {
			channels = []string{}
		}
		tag, err := ex.Exec(ctx, `
			INSERT INTO payment_methods
			    (method_code, display_name, enabled, fee_type,
			     flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah,
			     midtrans_channels, sort_order, rate_source, rate_source_note)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'public_baseline', $11)
			ON CONFLICT (method_code) DO NOTHING
		`, e.MethodCode, e.DisplayName, e.Enabled, e.FeeType, e.FlatAmount, e.PercentBps,
			e.MinFee, e.MaxFee, channels, e.SortOrder, restoredNote)
		if err != nil {
			return created, fmt.Errorf("ensure payment method %q: %w", e.MethodCode, err)
		}
		created += int(tag.RowsAffected())
	}
	return created, nil
}

// restoredNote explains, in the row itself, how a restored entry came to be, so
// an operator reading the admin page knows both facts: the fee is the canonical
// public baseline (not a merchant contract), and the row was recreated by the
// runtime catalog repair rather than by a migration.
const restoredNote = "Restored by the canonical payment method catalog in its canonical seed state (enabled, public-baseline fee formula) after the row was missing. Fee is Midtrans public pricing, not HiShumi's merchant-contract rate."

// Present reports which catalog codes currently exist in payment_methods,
// regardless of enabled state. Used by readiness so a missing row is a visible,
// gated fact instead of a silent empty list.
func Present(ctx context.Context, ex executor) (map[string]bool, error) {
	rows, err := ex.Query(ctx, `
		SELECT method_code FROM payment_methods WHERE method_code = ANY($1)
	`, Codes())
	if err != nil {
		return nil, fmt.Errorf("probe payment method catalog: %w", err)
	}
	defer rows.Close()

	present := make(map[string]bool, len(entries))
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, fmt.Errorf("scan payment method code: %w", err)
		}
		present[code] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate payment method codes: %w", err)
	}
	return present, nil
}
