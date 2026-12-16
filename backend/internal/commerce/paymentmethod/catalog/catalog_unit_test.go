package catalog

import (
	"testing"

	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	"github.com/hishumi/backend/pkg/money"
)

// TestCatalog_RestoredFeeCalculatesThroughCanonicalAuthority proves a restored
// row feeds entity.CalculateFee — the single fee authority — so a rebuilt
// database can charge a buyer without any admin intervention.
func TestCatalog_RestoredFeeCalculatesThroughCanonicalAuthority(t *testing.T) {
	cases := []struct {
		code    string
		base    int64
		wantFee int64
	}{
		{"bank_transfer", 100000, 4000},     // flat 4.000
		{"qris", 100000, 700},               // 70 bps
		{"credit_card", 100000, 4900},       // 2.000 + 290 bps
		{"convenience_store", 100000, 5000}, // flat 5.000
		{"gopay", 100000, 1500},             // 150 bps
	}
	byCode := map[string]entry{}
	for _, e := range Entries() {
		byCode[e.MethodCode] = e
	}

	for _, tc := range cases {
		e := byCode[tc.code]
		m := paymentmethodentity.Method{
			Code:        e.MethodCode,
			DisplayName: e.DisplayName,
			Enabled:     true,
			FeeType:     paymentmethodentity.FeeType(e.FeeType),
			FlatAmount:  money.New(e.FlatAmount),
			PercentBps:  e.PercentBps,
			MinFee:      toMoney(e.MinFee),
			MaxFee:      toMoney(e.MaxFee),
		}
		fee, err := paymentmethodentity.CalculateFee(money.New(tc.base), m)
		if err != nil {
			t.Fatalf("%s: CalculateFee: %v", tc.code, err)
		}
		if fee.Int64() != tc.wantFee {
			t.Errorf("%s: fee = %d, want %d", tc.code, fee.Int64(), tc.wantFee)
		}
	}
}

// TestCatalog_QrisHonoursMinimumFee proves the min-fee clamp survives a restore.
func TestCatalog_QrisHonoursMinimumFee(t *testing.T) {
	var qris entry
	for _, e := range Entries() {
		if e.MethodCode == "qris" {
			qris = e
		}
	}
	m := paymentmethodentity.Method{
		Code:       qris.MethodCode,
		FeeType:    paymentmethodentity.FeeType(qris.FeeType),
		PercentBps: qris.PercentBps,
		MinFee:     toMoney(qris.MinFee),
	}
	// 70 bps of 1.000 = 7, clamped up to the canonical Rp 500 minimum.
	fee, err := paymentmethodentity.CalculateFee(money.New(1000), m)
	if err != nil {
		t.Fatalf("CalculateFee: %v", err)
	}
	if fee.Int64() != 500 {
		t.Errorf("qris fee = %d, want the Rp 500 minimum", fee.Int64())
	}
}

func toMoney(v *int64) *money.Money {
	if v == nil {
		return nil
	}
	m := money.New(*v)
	return &m
}

// TestCatalog_ChannelsAreWithinProviderAllowlist proves no catalog entry points
// at a channel the provider layer would reject. A code whose channel is outside
// the allowlist would present a payable method Snap cannot process, and
// entity.ValidateConfig would reject the very row the catalog created.
func TestCatalog_ChannelsAreWithinProviderAllowlist(t *testing.T) {
	for _, e := range Entries() {
		if len(e.Channels) == 0 {
			t.Errorf("%s: catalog entry has no channels", e.MethodCode)
		}
		for _, ch := range e.Channels {
			if !paymentmethodentity.AllowedMidtransChannels[ch] {
				t.Errorf("%s: channel %q is not in entity.AllowedMidtransChannels", e.MethodCode, ch)
			}
		}
	}
}

// TestCatalog_CodesAreUniqueAndOrdered proves display order is deterministic and
// no code is declared twice (a duplicate would make Ensure order-dependent).
func TestCatalog_CodesAreUniqueAndOrdered(t *testing.T) {
	seen := map[string]bool{}
	lastSort := -1
	for _, e := range Entries() {
		if seen[e.MethodCode] {
			t.Errorf("catalog declares %q more than once", e.MethodCode)
		}
		seen[e.MethodCode] = true
		if e.SortOrder <= lastSort {
			t.Errorf("catalog entry %q has non-increasing sort_order %d", e.MethodCode, e.SortOrder)
		}
		lastSort = e.SortOrder
	}
}
