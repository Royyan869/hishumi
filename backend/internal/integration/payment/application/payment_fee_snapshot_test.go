package application

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	"github.com/hishumi/backend/pkg/money"
)

func snapshotTestOrder(boundMethod *string, fee, total int64) *orderEntity.Order {
	base := money.New(110_000)
	order := orderEntity.NewOrderFromSource(
		uuid.New(),
		uuid.New(),
		orderEntity.OrderSourceForSale,
		uuid.New(),
		nil,
		1,
		money.New(110_000),
		money.New(110_000),
		money.New(0),
		5,
		money.New(0),
		money.New(fee),
		base,
		nil,
		"JNE Reguler",
		"reguler",
		"1_3_days",
		nil,
		nil,
		nil,
		nil,
		time.Now().Add(time.Hour),
	)
	order.PaymentMethodCode = boundMethod
	if total >= 0 {
		order.TotalPayableAmount = money.New(total)
	}
	return order
}

func snapshotTestMethod(code string, feeType paymentmethodentity.FeeType, flat, bps int64) paymentmethodentity.Method {
	m := paymentmethodentity.Method{
		Code:        code,
		DisplayName: code,
		Enabled:     true,
		FeeType:     feeType,
		FlatAmount:  money.New(flat),
		PercentBps:  bps,
	}
	return m
}

// A bound order already agreed on its fee at creation. A later payment-method
// config edit must not reprice it.
func TestResolveOrderPaymentAmounts_BoundSnapshotWinsOverCurrentConfig(t *testing.T) {
	code := "bank_transfer"
	order := snapshotTestOrder(&code, 4_000, 114_000)
	// Current config now says 9.999; the order snapshot must still win.
	method := snapshotTestMethod(code, paymentmethodentity.FeeTypeFlat, 9_999, 0)

	got, err := resolveOrderPaymentAmounts(order, method)
	if err != nil {
		t.Fatalf("resolve bound snapshot: %v", err)
	}
	if !got.BoundSnapshot {
		t.Fatal("a bound order must be marked BoundSnapshot")
	}
	if got.ServiceFee.Int64() != 4_000 || got.GrossAmount.Int64() != 114_000 {
		t.Fatalf("bound fee/total = %d/%d, want snapshot 4000/114000",
			got.ServiceFee.Int64(), got.GrossAmount.Int64())
	}
}

// An unbound order (auction bid-win) has no agreed fee yet: the first payment
// computes F from the current canonical config on the immutable buyer base.
func TestResolveOrderPaymentAmounts_UnboundUsesCurrentConfig(t *testing.T) {
	order := snapshotTestOrder(nil, 0, 110_000)
	method := snapshotTestMethod("qris", paymentmethodentity.FeeTypePercent, 0, 150)

	got, err := resolveOrderPaymentAmounts(order, method)
	if err != nil {
		t.Fatalf("resolve unbound: %v", err)
	}
	if got.BoundSnapshot {
		t.Fatal("an unbound order must not be marked BoundSnapshot")
	}
	if got.ServiceFee.Int64() != 1_650 || got.GrossAmount.Int64() != 111_650 {
		t.Fatalf("unbound fee/total = %d/%d, want 1650/111650",
			got.ServiceFee.Int64(), got.GrossAmount.Int64())
	}
}

// A bound order with an inconsistent snapshot must fail closed; never fall back
// to the current config.
func TestResolveOrderPaymentAmounts_InvalidBoundSnapshotFailsClosed(t *testing.T) {
	code := "bank_transfer"
	order := snapshotTestOrder(&code, 4_000, 999_999) // total != base + fee
	method := snapshotTestMethod(code, paymentmethodentity.FeeTypeFlat, 4_000, 0)

	_, err := resolveOrderPaymentAmounts(order, method)
	if !errors.Is(err, ErrOrderPaymentSnapshotInvalid) {
		t.Fatalf("error = %v, want ErrOrderPaymentSnapshotInvalid", err)
	}
}

// Zero-fee snapshots are valid and distinguishable from a missing snapshot by
// the base + total invariant.
func TestResolveOrderPaymentAmounts_ZeroFeeBoundSnapshotIsValid(t *testing.T) {
	code := "zero_fee"
	order := snapshotTestOrder(&code, 0, 110_000)
	method := snapshotTestMethod(code, paymentmethodentity.FeeTypeFlat, 0, 0)

	got, err := resolveOrderPaymentAmounts(order, method)
	if err != nil {
		t.Fatalf("resolve zero-fee bound snapshot: %v", err)
	}
	if !got.BoundSnapshot || got.ServiceFee.Int64() != 0 || got.GrossAmount.Int64() != 110_000 {
		t.Fatalf("zero-fee snapshot = %+v, want bound 0/110000", got)
	}
}

func TestResolveOrderPaymentAmounts_MissingBaseFailsClosed(t *testing.T) {
	code := "bank_transfer"
	order := snapshotTestOrder(&code, 4_000, 4_000)
	order.BuyerFundedBaseAmount = money.Zero()
	method := snapshotTestMethod(code, paymentmethodentity.FeeTypeFlat, 4_000, 0)

	_, err := resolveOrderPaymentAmounts(order, method)
	if !errors.Is(err, ErrOrderPaymentSnapshotInvalid) {
		t.Fatalf("error = %v, want ErrOrderPaymentSnapshotInvalid", err)
	}
}

// The persistence guard is the second line of defense: even if a future caller
// forgets the BoundSnapshot branch, a bound order's fee/total can never be
// overwritten. Only an unbound order may be bound.
func TestUpdatePaymentSelectionTx_OnlyBindsUnboundOrders(t *testing.T) {
	src, err := os.ReadFile("../../../commerce/order/infrastructure/repository/order_repository.go")
	if err != nil {
		t.Fatalf("read order repository: %v", err)
	}
	code := string(src)
	start := strings.Index(code, "func (r *OrderRepository) UpdatePaymentSelectionTx(")
	if start < 0 {
		t.Fatal("UpdatePaymentSelectionTx not found")
	}
	body := code[start:]
	if next := strings.Index(body, "\nfunc "); next >= 0 {
		body = body[:next]
	}
	if !strings.Contains(body, "AND payment_method_code IS NULL") {
		t.Fatal("bound snapshot guard missing: UPDATE must only target unbound orders")
	}
	if strings.Contains(body, "COALESCE(payment_method_code") {
		t.Fatal("bound orders must not be silently re-bound by a later payment")
	}
	if strings.Contains(body, "buyer_funded_base_amount =") {
		t.Fatal("payment selection must never rewrite the canonical buyer base")
	}
}

func TestCreatePayment_SkipsSnapshotWriteForBoundOrders(t *testing.T) {
	src, err := os.ReadFile("payment_initiation_service.go")
	if err != nil {
		t.Fatalf("read payment_initiation_service.go: %v", err)
	}
	code := string(src)
	if !strings.Contains(code, "resolveOrderPaymentAmounts(order, *method)") {
		t.Fatal("CreatePayment must resolve the order snapshot before charging")
	}
	guard := strings.Index(code, "if !amounts.BoundSnapshot {")
	update := strings.Index(code, "UpdatePaymentSelectionTx(")
	if guard < 0 || update < 0 || guard > update {
		t.Fatal("CreatePayment must guard UpdatePaymentSelectionTx with !amounts.BoundSnapshot")
	}
}
