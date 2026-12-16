package application

import "testing"

// Canonical values for the refund examples:
//
//	PD=90000, S=20000, C=4500, F=4000
const (
	testPD = 90_000
	testS  = 20_000
	testC  = 4_500
)

func assertFields(t *testing.T, label string, b *ProportionalRefundBreakdown, wantCash, wantComm, wantSeller int64) {
	t.Helper()
	if b.CashRefund != wantCash {
		t.Errorf("%s: CashRefund=%d want %d", label, b.CashRefund, wantCash)
	}
	if b.CommissionDelta != wantComm {
		t.Errorf("%s: CommissionDelta=%d want %d", label, b.CommissionDelta, wantComm)
	}
	if b.SellerComponent != wantSeller {
		t.Errorf("%s: SellerComponent=%d want %d", label, b.SellerComponent, wantSeller)
	}
	// Accounting identity: cash == rpd + rs
	if b.CashRefund != b.Rpd+b.Rs {
		t.Errorf("%s: INVARIANT BROKEN: cash(%d) != rpd(%d)+rs(%d)",
			label, b.CashRefund, b.Rpd, b.Rs)
	}
	// Gateway cap: cumulative cash <= PD + S
	cumCashAfter := b.CumProductRefundAfter + b.CumShippingRefundAfter
	if cumCashAfter > testPD+testS {
		t.Errorf("%s: GATEWAY CAP BROKEN", label)
	}
}

func assertCumulativeCash(t *testing.T, label string, b *ProportionalRefundBreakdown, wantCumCash int64) {
	t.Helper()
	gotCumCash := b.CumProductRefundAfter + b.CumShippingRefundAfter
	if gotCumCash != wantCumCash {
		t.Errorf("%s: CumCash=%d want %d", label, gotCumCash, wantCumCash)
	}
}

func TestCanonical_FullRefund(t *testing.T) {
	// Rpd=90000, Rs=20000
	b, err := CalculateProportionalRefundBreakdown(
		testPD, testS, testC, 90_000, 20_000,
		0, 0, 0,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// CashRefund = 90000+20000 = 110000
	// CommissionDelta = floor(4500*90000/90000) - 0 = 4500
	// SellerComponent = 90000+20000-4500 = 105500
	assertFields(t, "full", b, 110_000, 4_500, 105_500)
	assertCumulativeCash(t, "full", b, 110_000)
	if b.CumProductRefundAfter != 90_000 {
		t.Errorf("cumProductAfter=%d want 90000", b.CumProductRefundAfter)
	}
	if b.CumShippingRefundAfter != 20_000 {
		t.Errorf("cumShippingAfter=%d want 20000", b.CumShippingRefundAfter)
	}
}

func TestCanonical_ProductOnlyFullRefund(t *testing.T) {
	// Rpd=90000, Rs=0
	b, err := CalculateProportionalRefundBreakdown(
		testPD, testS, testC, 90_000, 0,
		0, 0, 0,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// CashRefund = 90000
	assertFields(t, "product_only", b, 90_000, 4_500, 85_500)
	assertCumulativeCash(t, "product_only", b, 90_000)
}

func TestCanonical_FiftyPercentProduct(t *testing.T) {
	// Rpd=45000, Rs=0
	b, err := CalculateProportionalRefundBreakdown(
		testPD, testS, testC, 45_000, 0,
		0, 0, 0,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// CashRefund = 45000
	// CommissionDelta = floor(4500*45000/90000) = 2250
	assertFields(t, "50pct_product", b, 45_000, 2_250, 42_750)
	assertCumulativeCash(t, "50pct_product", b, 45_000)
}

func TestCanonical_ShippingOnly(t *testing.T) {
	// Rpd=0, Rs=20000
	b, err := CalculateProportionalRefundBreakdown(
		testPD, testS, testC, 0, 20_000,
		0, 0, 0,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// CashRefund = 20000
	// CommissionDelta = 0 (product refund is 0)
	assertFields(t, "shipping_only", b, 20_000, 0, 20_000)
	assertCumulativeCash(t, "shipping_only", b, 20_000)
}

func TestCanonical_TwoFiftyPercentPartials(t *testing.T) {
	// Event 1: Rpd=45000, Rs=0
	b1, err := CalculateProportionalRefundBreakdown(
		testPD, testS, testC, 45_000, 0,
		0, 0, 0,
	)
	if err != nil {
		t.Fatalf("event1: %v", err)
	}
	assertFields(t, "event1", b1, 45_000, 2_250, 42_750)
	assertCumulativeCash(t, "event1", b1, 45_000)

	// Event 2: Rpd=45000, Rs=0, cumulative state from event1
	b2, err := CalculateProportionalRefundBreakdown(
		testPD, testS, testC, 45_000, 0,
		b1.CumProductRefundAfter, 0, b1.CumCommissionReversedAfter,
	)
	if err != nil {
		t.Fatalf("event2: %v", err)
	}
	assertFields(t, "event2", b2, 45_000, 2_250, 42_750)
	assertCumulativeCash(t, "event2", b2, 90_000)

	// Cumulative
	if b2.CumProductRefundAfter != 90_000 {
		t.Errorf("cumProduct total=%d want 90000", b2.CumProductRefundAfter)
	}
	if b2.CumCommissionReversedAfter != 4_500 {
		t.Errorf("cumCommission total=%d want 4500", b2.CumCommissionReversedAfter)
	}
	// Total cash: 45000+45000 = 90000 = PD
}

func TestCanonical_OverRefundRejected(t *testing.T) {
	// Rpd=91000 exceeds PD
	if _, err := CalculateProportionalRefundBreakdown(
		testPD, testS, testC, 91_000, 0,
		0, 0, 0,
	); err == nil {
		t.Fatal("expected over-refund error")
	}

	// Rs=21000 exceeds S
	if _, err := CalculateProportionalRefundBreakdown(
		testPD, testS, testC, 0, 21_000,
		0, 0, 0,
	); err == nil {
		t.Fatal("expected over-shipping-refund error")
	}

	// Cumulative exceeds PD
	if _, err := CalculateProportionalRefundBreakdown(
		testPD, testS, testC, 50_000, 0,
		50_000, 0, 2_500,
	); err == nil {
		t.Fatal("expected cumulative over-refund error")
	}
}

func TestCanonical_CorruptedCumulativeCommissionRejected(t *testing.T) {
	if _, err := CalculateProportionalRefundBreakdown(
		testPD, testS, testC, 45_000, 0,
		45_000, 0, 2_249,
	); err == nil {
		t.Fatal("expected corrupted cumulative commission state to be rejected")
	}
}

func TestCanonical_RoundingAcrossPartials(t *testing.T) {
	// Small numbers to test rounding: PD=100, C=33
	// Event 1: Rpd=33
	b1, err := CalculateProportionalRefundBreakdown(100, 0, 33, 33, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("event1: %v", err)
	}
	if b1.CashRefund != 33 {
		t.Errorf("cash1=%d want 33", b1.CashRefund)
	}
	if b1.CommissionDelta != 10 {
		t.Errorf("comm1=%d want 10", b1.CommissionDelta)
	}

	// Event 2: Rpd=33
	b2, err := CalculateProportionalRefundBreakdown(100, 0, 33, 33, 0,
		b1.CumProductRefundAfter, 0, b1.CumCommissionReversedAfter)
	if err != nil {
		t.Fatalf("event2: %v", err)
	}
	if b2.CommissionDelta != 11 {
		t.Errorf("comm2=%d want 11", b2.CommissionDelta)
	}

	// Event 3: Rpd=34 (final)
	b3, err := CalculateProportionalRefundBreakdown(100, 0, 33, 34, 0,
		b2.CumProductRefundAfter, 0, b2.CumCommissionReversedAfter)
	if err != nil {
		t.Fatalf("event3: %v", err)
	}
	// Cumulative commission: 10+10+13=33=C exactly
	if b3.CumCommissionReversedAfter != 33 {
		t.Errorf("totalCommission=%d want 33", b3.CumCommissionReversedAfter)
	}
	assertCumulativeCash(t, "rounding", b3, 100)
}

func TestParseMidtransRefundAmount(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
	}{
		{raw: "100000.00", want: 100_000},
		{raw: "10000.00", want: 10_000},
		{raw: "123", want: 123},
		{raw: "7", want: 7},
	}
	for _, tc := range cases {
		got, err := parseMidtransRefundAmount(tc.raw)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("%s: got %d want %d", tc.raw, got, tc.want)
		}
	}
}

func TestParseMidtransRefundAmount_RejectsNegativeAndInvalid(t *testing.T) {
	for _, raw := range []string{"", "-100.00", "not-a-number"} {
		if _, err := parseMidtransRefundAmount(raw); err == nil {
			t.Errorf("%q: expected error, got nil", raw)
		}
	}
}
