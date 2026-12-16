package application

import "fmt"

// ProportionalRefundBreakdown is the canonical per-refund split.
//
// CANONICAL FORMULA:
//
//	CashRefund = Rpd + Rs
//	CommissionDelta = floor(C * cumProductAfter / PD) - floor(C * cumProductBefore / PD)
//	SellerComponent = Rpd + Rs - CommissionDelta
//
// KEY INVARIANT:
//
//	CashRefund == Rpd + Rs
//	cumCash == cumProduct + cumShipping  (accounting identity)
//	cumCash <= PD + S                          (gateway cap)
//
// Shipping has NO commission component.
// F is non-refundable and never included.
// C is seller-side and never in buyer CashRefund.
type ProportionalRefundBreakdown struct {
	PD, S, C                                                int64
	Rpd, Rs                                                 int64
	CumProductRefundBefore, CumProductRefundAfter           int64
	CumShippingRefundBefore, CumShippingRefundAfter         int64
	CumCommissionReversedBefore, CumCommissionReversedAfter int64
	CashRefund, CommissionDelta                             int64
	SellerComponent                                         int64
	RoundingAdjustment                                      int64
}

func CalculateProportionalRefundBreakdown(
	pd, s, c int64, rpd, rs int64,
	cumProductBefore, cumShippingBefore, cumCommissionBefore int64,
) (*ProportionalRefundBreakdown, error) {
	if pd <= 0 {
		return nil, fmt.Errorf("PD must be positive")
	}
	if s < 0 {
		return nil, fmt.Errorf("S must be non-negative")
	}
	if c < 0 || c > pd {
		return nil, fmt.Errorf("C must be in [0, PD]")
	}
	if rpd < 0 || rs < 0 {
		return nil, fmt.Errorf("Rpd and Rs must be non-negative")
	}
	if rpd == 0 && rs == 0 {
		return nil, fmt.Errorf("refund must have non-zero product or shipping")
	}
	if cumProductBefore < 0 || cumProductBefore > pd {
		return nil, fmt.Errorf("cumProductBefore out of range")
	}
	if cumShippingBefore < 0 || cumShippingBefore > s {
		return nil, fmt.Errorf("cumShippingBefore out of range")
	}
	expectedCommissionBefore := proportionalFloor(cumProductBefore, c, pd)
	if cumCommissionBefore != expectedCommissionBefore {
		return nil, fmt.Errorf("cumCommissionBefore %d does not match canonical commission total %d derived from cumProductBefore=%d",
			cumCommissionBefore, expectedCommissionBefore, cumProductBefore)
	}

	cumProductAfter := cumProductBefore + rpd
	cumShippingAfter := cumShippingBefore + rs
	if cumProductAfter > pd {
		return nil, fmt.Errorf("cumProductAfter %d > PD %d", cumProductAfter, pd)
	}
	if cumShippingAfter > s {
		return nil, fmt.Errorf("cumShippingAfter %d > S %d", cumShippingAfter, s)
	}

	// Commission delta: product-proportional, floor-based.
	commissionBefore := expectedCommissionBefore
	commissionAfter := proportionalFloor(cumProductAfter, c, pd)
	commissionDelta := commissionAfter - commissionBefore

	cumCommissionAfter := commissionAfter

	// CANONICAL: gateway cash refund = Rpd + Rs.
	cashRefund := rpd + rs

	// Canonical cap: cumulative gateway cash after this refund must never exceed PD + S.
	cumCashAfter := cumProductAfter + cumShippingAfter
	if cumCashAfter > pd+s {
		return nil, fmt.Errorf("cumulative gateway cash %d exceeds cap PD+S=%d",
			cumCashAfter, pd+s)
	}

	// Accounting identity: cash == product + shipping for this event.
	if cashRefund != rpd+rs {
		return nil, fmt.Errorf("accounting identity broken: cash(%d) != rpd(%d)+rs(%d)",
			cashRefund, rpd, rs)
	}

	// Seller component: what the seller gives up economically.
	// Seller receives Rpd+Rs minus the commission they owe on the product portion.
	sellerComponent := rpd + rs - commissionDelta
	if sellerComponent < 0 {
		return nil, fmt.Errorf("sellerComponent negative: rpd+rs=%d commissionDelta=%d", rpd+rs, commissionDelta)
	}

	return &ProportionalRefundBreakdown{
		PD: pd, S: s, C: c, Rpd: rpd, Rs: rs,
		CumProductRefundBefore:      cumProductBefore,
		CumProductRefundAfter:       cumProductAfter,
		CumShippingRefundBefore:     cumShippingBefore,
		CumShippingRefundAfter:      cumShippingAfter,
		CumCommissionReversedBefore: cumCommissionBefore,
		CumCommissionReversedAfter:  cumCommissionAfter,
		CashRefund:                  cashRefund,
		CommissionDelta:             commissionDelta,
		SellerComponent:             sellerComponent,
		RoundingAdjustment:          0,
	}, nil
}

func proportionalFloor(amount, numerator, denominator int64) int64 {
	if amount <= 0 || numerator <= 0 || denominator <= 0 {
		return 0
	}
	return (amount * numerator) / denominator
}

func parseMidtransRefundAmount(raw string) (int64, error) {
	if raw == "" {
		return 0, fmt.Errorf("empty amount")
	}
	var amount float64
	if _, err := fmt.Sscanf(raw, "%f", &amount); err != nil {
		return 0, fmt.Errorf("invalid amount %q: %w", raw, err)
	}
	if amount < 0 {
		return 0, fmt.Errorf("invalid amount %q", raw)
	}
	return int64(amount), nil
}
