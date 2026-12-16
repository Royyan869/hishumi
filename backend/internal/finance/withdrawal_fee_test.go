package finance

import (
	"errors"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateWithdrawalFee_Matrix(t *testing.T) {
	cases := []struct {
		name      string
		gross     int64
		fee       int64
		wantNet   int64
		wantKind  WithdrawalFeeErrorKind
		wantError bool
	}{
		{name: "fee zero valid, net equals gross", gross: 100_000, fee: 0, wantNet: 100_000},
		{name: "fee below gross valid", gross: 100_000, fee: 5_000, wantNet: 95_000},
		{name: "net exactly at minimum valid", gross: 15_000, fee: 5_000, wantNet: 10_000},
		{name: "net above minimum valid", gross: 50_000, fee: 5_000, wantNet: 45_000},
		{name: "fee equals gross rejected", gross: 5_000, fee: 5_000, wantError: true, wantKind: WithdrawalFeeExceedsGross},
		{name: "fee greater than gross rejected", gross: 10_000, fee: 20_000, wantError: true, wantKind: WithdrawalFeeExceedsGross},
		{name: "negative fee rejected", gross: 100_000, fee: -1, wantError: true, wantKind: WithdrawalFeeNegative},
		{name: "zero gross rejected", gross: 0, fee: 0, wantError: true, wantKind: WithdrawalFeeInvalidGross},
		{name: "negative gross rejected", gross: -100, fee: 0, wantError: true, wantKind: WithdrawalFeeInvalidGross},
		{name: "net 9999 rejected", gross: 14_999, fee: 5_000, wantError: true, wantKind: WithdrawalFeeNetBelowMinimum},
		{name: "gross at request min with default fee below net floor rejected", gross: 10_000, fee: 5_000, wantError: true, wantKind: WithdrawalFeeNetBelowMinimum},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			net, err := ValidateWithdrawalFee(tc.gross, tc.fee)
			if !tc.wantError {
				require.NoError(t, err)
				require.Equal(t, tc.wantNet, net)
				require.Equal(t, tc.gross-tc.fee, net, "net must equal gross minus fee")
				return
			}
			require.Error(t, err)
			var feeErr *WithdrawalFeeError
			require.True(t, errors.As(err, &feeErr), "error must be a *WithdrawalFeeError, got %T", err)
			require.Equal(t, tc.wantKind, feeErr.Kind)
			require.Equal(t, tc.gross, feeErr.GrossAmount)
			require.Equal(t, tc.fee, feeErr.FeeAmount)
		})
	}
}

func TestValidateWithdrawalFee_IntegerBoundaries(t *testing.T) {
	// MaxInt64 gross with zero fee: net is huge but valid and must not panic.
	net, err := ValidateWithdrawalFee(math.MaxInt64, 0)
	require.NoError(t, err)
	require.Equal(t, int64(math.MaxInt64), net)

	// MaxInt64 gross with MaxInt64 fee: fee >= gross, rejected before any subtraction.
	_, err = ValidateWithdrawalFee(math.MaxInt64, math.MaxInt64)
	require.Error(t, err)
	var feeErr *WithdrawalFeeError
	require.True(t, errors.As(err, &feeErr))
	require.Equal(t, WithdrawalFeeExceedsGross, feeErr.Kind)

	// No valid input may produce a non-positive net.
	for gross := int64(1); gross <= 30_000; gross += 7_321 {
		for _, fee := range []int64{0, 1, 4_999, 5_000} {
			net, err := ValidateWithdrawalFee(gross, fee)
			if err == nil {
				require.Greater(t, net, int64(0), "gross=%d fee=%d", gross, fee)
				require.GreaterOrEqual(t, net, MinNetWithdrawalPayout, "gross=%d fee=%d", gross, fee)
			}
		}
	}
}

func TestBuildWithdrawalSettlementLegs_CanonicalJournal(t *testing.T) {
	legs, net, err := BuildWithdrawalSettlementLegs(100_000, 5_000)
	require.NoError(t, err)
	require.Equal(t, int64(95_000), net)

	require.Len(t, legs, 3)
	require.Equal(t, AccountWithdrawalCommitted, legs[0].AccountType)
	require.Equal(t, int64(100_000), legs[0].Amount)
	require.Equal(t, AccountPlatformBank, legs[1].AccountType)
	require.Equal(t, int64(-95_000), legs[1].Amount)
	require.Equal(t, AccountPlatformRevenue, legs[2].AccountType)
	require.Equal(t, int64(-5_000), legs[2].Amount)

	// Journal invariant: Σ(legs) = 0 and gross = net + fee.
	var total int64
	for _, leg := range legs {
		total += leg.Amount
	}
	require.Zero(t, total)
	require.Equal(t, int64(100_000), net+5_000)
}

func TestBuildWithdrawalSettlementLegs_ZeroFee(t *testing.T) {
	legs, net, err := BuildWithdrawalSettlementLegs(100_000, 0)
	require.NoError(t, err)
	require.Equal(t, int64(100_000), net)
	require.Equal(t, int64(100_000), legs[0].Amount)
	require.Equal(t, int64(-100_000), legs[1].Amount)
	require.Equal(t, int64(0), legs[2].Amount)
	var total int64
	for _, leg := range legs {
		total += leg.Amount
	}
	require.Zero(t, total)
}

func TestBuildWithdrawalSettlementLegs_InvalidPropagates(t *testing.T) {
	for _, tc := range [][2]int64{{5_000, 5_000}, {10_000, 20_000}, {100_000, -1}, {0, 0}, {14_999, 5_000}} {
		legs, _, err := BuildWithdrawalSettlementLegs(tc[0], tc[1])
		require.Error(t, err, "gross=%d fee=%d", tc[0], tc[1])
		require.Nil(t, legs, "no legs may be built for an invalid fee")
		var feeErr *WithdrawalFeeError
		require.True(t, errors.As(err, &feeErr))
	}
}
