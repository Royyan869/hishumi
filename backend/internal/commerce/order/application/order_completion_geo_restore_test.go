package application

// GEO-2.2A-2A: focused unit tests for F1 advisory-first origin resolution and
// governed restoration branching (Cancel / CancelOverdue / Expire).
//
// Pure fakes — no DB. The fakeTx emulates the idempotency table across
// transactions the way PostgreSQL ON CONFLICT DO NOTHING does, so duplicate
// Cancel/CancelOverdue converge exactly like production.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	forsaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSalerepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	escrowApp "github.com/hishumi/backend/internal/core/escrow/application"
	escrowEntity "github.com/hishumi/backend/internal/core/escrow/entity"
	escrowrepo "github.com/hishumi/backend/internal/core/escrow/repository"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepo "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"go.uber.org/zap"
)

// f1Tx is a minimal db.Tx double. Idempotency INSERTs are emulated with a
// shared key set (survives across tx instances like the real table); every
// other Exec succeeds unless execErr is set (infrastructure failure).
type f1Tx struct {
	keys    map[string]struct{}
	execErr error

	commits   int
	rollbacks int
	outbox    int
}

func newF1Tx() *f1Tx { return &f1Tx{keys: map[string]struct{}{}} }

func (t *f1Tx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if t.execErr != nil {
		return pgconn.CommandTag{}, t.execErr
	}
	if strings.Contains(sql, "idempotency_records") {
		key, _ := args[0].(string)
		if _, seen := t.keys[key]; seen {
			return pgconn.NewCommandTag("INSERT 0 0"), nil
		}
		t.keys[key] = struct{}{}
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	}
	if strings.Contains(sql, "outbox") {
		t.outbox++
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}
func (t *f1Tx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return nil, errors.New("f1Tx: unexpected Query")
}
func (t *f1Tx) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return f1Row{err: errors.New("f1Tx: unexpected QueryRow")}
}
func (t *f1Tx) Commit(_ context.Context) error   { t.commits++; return nil }
func (t *f1Tx) Rollback(_ context.Context) error { t.rollbacks++; return nil }

type f1Row struct{ err error }

func (r f1Row) Scan(_ ...any) error { return r.err }

// f1OrderRepo stubs the order reads/writes used by F1.
type f1OrderRepo struct {
	orderrepository.OrderRepository
	order              *entity.Order
	getForUpdateOverride *entity.Order
	items              []*entity.OrderItem
	updated            *entity.Order
	updateCalls        int
}

func (r *f1OrderRepo) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.Order, error) {
	return r.order, nil
}
func (r *f1OrderRepo) GetForUpdate(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.Order, error) {
	if r.getForUpdateOverride != nil {
		return r.getForUpdateOverride, nil
	}
	return r.order, nil
}
func (r *f1OrderRepo) GetOrderItems(_ context.Context, _ db.Tx, _ uuid.UUID) ([]*entity.OrderItem, error) {
	return r.items, nil
}
func (r *f1OrderRepo) UpdateStatusTx(_ context.Context, _ db.Tx, order *entity.Order) error {
	r.updateCalls++
	r.updated = order
	return nil
}

// f1ForSaleRepo stubs the listing lock + persist used by F1.
type f1ForSaleRepo struct {
	forSalerepo.ForSaleRepository
	sale            *forsaleentity.ForSale
	updateStockCalls int
}

func (r *f1ForSaleRepo) GetForUpdate(_ context.Context, _ db.Tx, _ uuid.UUID) (*forsaleentity.ForSale, error) {
	return r.sale, nil
}
func (r *f1ForSaleRepo) UpdateStock(_ context.Context, _ db.Tx, _ *forsaleentity.ForSale) error {
	r.updateStockCalls++
	return nil
}

// f1AddressRepo stubs the address book used by origin resolution.
type f1AddressRepo struct {
	addressRepo.AddressRepository
	lockCalls  int
	lockErr    error
	primary    *addressEntity.Address
	primaryErr error
}

func (r *f1AddressRepo) LockAddressBook(_ context.Context, _ db.Tx, _ uuid.UUID) error {
	r.lockCalls++
	return r.lockErr
}
func (r *f1AddressRepo) GetPrimaryByUserID(_ context.Context, _ db.Tx, _ uuid.UUID) (*addressEntity.Address, error) {
	return r.primary, r.primaryErr
}

// f1EscrowRepo stubs escrow reads/flips used by paid F1 paths.
type f1EscrowRepo struct {
	escrowrepo.EscrowRepository
	escrow      *escrowEntity.Escrow
	updateCalls int
}

func (r *f1EscrowRepo) GetByOrderID(_ context.Context, _ db.Tx, _ uuid.UUID) (*escrowEntity.Escrow, error) {
	return r.escrow, nil
}
func (r *f1EscrowRepo) GetByOrderIDForUpdate(_ context.Context, _ db.Tx, _ uuid.UUID) (*escrowEntity.Escrow, error) {
	return r.escrow, nil
}
func (r *f1EscrowRepo) Update(_ context.Context, _ db.Tx, _ *escrowEntity.Escrow) error {
	r.updateCalls++
	return nil
}

// f1GatewayInitiator records deterministic gateway refund keys.
type f1GatewayInitiator struct {
	keys []string
}

func (f *f1GatewayInitiator) CreateAndDispatchSystemRefundFlat(_ context.Context, _ db.Tx, orderID, _, _, _ uuid.UUID, _, _, _, _, _ int64, _ string, idempotencyKey string) error {
	_ = orderID
	f.keys = append(f.keys, idempotencyKey)
	return nil
}

type f1Fixture struct {
	svc      *OrderCompletionService
	tx       *f1Tx
	orders   *f1OrderRepo
	sales    *f1ForSaleRepo
	addrs    *f1AddressRepo
	escrows  *f1EscrowRepo
	gateway  *f1GatewayInitiator
	saleID   uuid.UUID
	sellerID uuid.UUID
	buyerID  uuid.UUID
	orderID  uuid.UUID
}

func newF1Fixture(saleStatus forsaleentity.ForSaleStatus, saleQty int, orderStatus entity.Status) *f1Fixture {
	sellerID := uuid.New()
	buyerID := uuid.New()
	saleID := uuid.New()
	orderID := uuid.New()

	sale := &forsaleentity.ForSale{
		ID:                saleID,
		SellerID:          sellerID,
		PricePerUnit:      money.New(50000),
		InventoryModel:    forsaleentity.InventoryModelInventory,
		QuantityAvailable: saleQty,
		Status:            saleStatus,
		Visibility:        forsaleentity.ForSaleVisibilityPublic,
	}
	if saleStatus == forsaleentity.ForSaleStatusSold {
		now := time.Now()
		sale.SoldAt = &now
	}

	overdueBy := time.Now().Add(-10 * 24 * time.Hour)
	order := &entity.Order{
		ID:                    orderID,
		BuyerID:               buyerID,
		SellerID:              sellerID,
		SourceType:            entity.OrderSourceForSale,
		SourceID:              saleID,
		Status:                orderStatus,
		Quantity:              1,
		BuyerFundedBaseAmount: money.New(50000),
		ShippingTotal:         money.New(0),
		CommissionAmount:      money.New(0),
		ReadyToShipBy:         &overdueBy,
	}
	items := []*entity.OrderItem{
		{OrderID: orderID, ProductID: uuid.New(), Quantity: 1},
	}

	orders := &f1OrderRepo{order: order, items: items}
	sales := &f1ForSaleRepo{sale: sale}
	addrs := &f1AddressRepo{
		primary: &addressEntity.Address{ProvinceID: "31", CityID: "3171", IsPrimary: true, IsAvailableForCheckout: true},
	}
	gateway := &f1GatewayInitiator{}

	escrowSvc := escrowApp.NewEscrowService(nil, zap.NewNop())
	escrowStubs := &f1EscrowRepo{escrow: nil}
	if orderStatus == entity.StatusPaid {
		// Paid orders carry a holding escrow (gateway-funded model).
		holding, herr := escrowEntity.NewEscrow(orderID, 50000)
		if herr != nil {
			panic(herr)
		}
		escrowStubs.escrow = holding
	}
	escrowSvc.SetEscrowRepository(escrowStubs)
	paySvc := NewOrderPaymentService(escrowSvc)
	paySvc.SetGatewayRefundInitiator(gateway)

	svc := &OrderCompletionService{
		repo:            orders,
		forSaleRepo:     sales,
		ownership:       auth.NewOwnershipValidator(),
		outboxRepo:      &outboxRepo.OutboxRepository{},
		idempotencyRepo: idempotencyRepo.NewRepository(),
		paymentService:  paySvc,
		escrowService:   escrowSvc,
		addressRepo:     addrs,
		logger:          zap.NewNop(),
	}
	return &f1Fixture{
		svc: svc, tx: newF1Tx(), orders: orders, sales: sales,
		addrs: addrs, escrows: escrowStubs, gateway: gateway,
		saleID: saleID, sellerID: sellerID, buyerID: buyerID, orderID: orderID,
	}
}

func TestF1_Cancel_ValidOrigin_ReactivatesWithGeo(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPending)

	err := fx.svc.Cancel(context.Background(), fx.tx, fx.orderID, "k1", auth.SystemCallerID, "")
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if fx.sales.sale.Status != forsaleentity.ForSaleStatusActive {
		t.Fatalf("status = %q, want active", fx.sales.sale.Status)
	}
	if fx.sales.sale.QuantityAvailable != 1 {
		t.Fatalf("qty = %d, want 1", fx.sales.sale.QuantityAvailable)
	}
	if fx.sales.sale.ProvinceID == nil || *fx.sales.sale.ProvinceID != "31" {
		t.Fatalf("province not stamped from resolved origin: %+v", fx.sales.sale.ProvinceID)
	}
	if fx.sales.sale.CityID == nil || *fx.sales.sale.CityID != "3171" {
		t.Fatalf("city not stamped from resolved origin: %+v", fx.sales.sale.CityID)
	}
	if fx.addrs.lockCalls != 1 {
		t.Fatalf("advisory lock calls = %d, want 1", fx.addrs.lockCalls)
	}
	if fx.orders.order.Status != entity.StatusCancelled {
		t.Fatalf("order status = %q, want cancelled", fx.orders.order.Status)
	}
}

func TestF1_Cancel_MissingPrimary_DetersNotFails(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPending)
	fx.addrs.primary = nil // no primary address

	err := fx.svc.Cancel(context.Background(), fx.tx, fx.orderID, "k1", auth.SystemCallerID, "")
	if err != nil {
		t.Fatalf("Cancel with business-invalid origin must still complete: %v", err)
	}
	if fx.sales.sale.Status != forsaleentity.ForSaleStatusDeferred {
		t.Fatalf("status = %q, want deferred", fx.sales.sale.Status)
	}
	if fx.sales.sale.QuantityAvailable != 1 {
		t.Fatalf("qty = %d, want restored stock 1", fx.sales.sale.QuantityAvailable)
	}
	if fx.sales.sale.ProvinceID != nil || fx.sales.sale.CityID != nil {
		t.Fatal("geo must be preserved untouched on defer")
	}
	if fx.orders.order.Status != entity.StatusCancelled {
		t.Fatalf("order status = %q, want cancelled", fx.orders.order.Status)
	}
}

func TestF1_Cancel_BlankGeo_Deters(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPending)
	fx.addrs.primary = &addressEntity.Address{ProvinceID: "", CityID: "", IsPrimary: true, IsAvailableForCheckout: true}

	if err := fx.svc.Cancel(context.Background(), fx.tx, fx.orderID, "k1", auth.SystemCallerID, ""); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if fx.sales.sale.Status != forsaleentity.ForSaleStatusDeferred {
		t.Fatalf("status = %q, want deferred", fx.sales.sale.Status)
	}
}

func TestF1_NilAddressRepo_IsInfraErrorNeverDefer(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPending)
	fx.svc.addressRepo = nil

	err := fx.svc.Cancel(context.Background(), fx.tx, fx.orderID, "k1", auth.SystemCallerID, "")
	if err == nil {
		t.Fatal("nil address repo must fail the transaction")
	}
	if errors.Is(err, commerceshared.ErrListingOriginNotConfigured) {
		t.Fatal("nil repo must not be classified as business-invalid origin")
	}
	if fx.sales.updateStockCalls != 0 {
		t.Fatal("no stock write may happen on infrastructure failure")
	}
	if fx.orders.updateCalls != 0 {
		t.Fatal("no order write may happen on infrastructure failure")
	}
	if fx.sales.sale.Status != forsaleentity.ForSaleStatusSold {
		t.Fatalf("listing must stay sold, got %q", fx.sales.sale.Status)
	}
}

func TestF1_AddressQueryFailure_RollsBack(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPending)
	fx.addrs.primaryErr = errors.New("connection refused")

	err := fx.svc.Cancel(context.Background(), fx.tx, fx.orderID, "k1", auth.SystemCallerID, "")
	if err == nil {
		t.Fatal("address query failure must abort")
	}
	if fx.sales.updateStockCalls != 0 || fx.orders.updateCalls != 0 {
		t.Fatal("no writes may happen on infrastructure failure")
	}
}

func TestF1_IdentityMismatch_Aborts(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPending)
	// Pre-read (GetByID) sees the fixture identity; the locked row
	// (GetForUpdate) carries a different seller → must abort.
	changed := *fx.orders.order
	changed.SellerID = uuid.New()
	fx.orders.getForUpdateOverride = &changed

	err := fx.svc.Cancel(context.Background(), fx.tx, fx.orderID, "k1", auth.SystemCallerID, "")
	if !errors.Is(err, ErrOrderIdentityChanged) {
		t.Fatalf("want ErrOrderIdentityChanged, got %v", err)
	}
	if fx.sales.updateStockCalls != 0 {
		t.Fatal("no stock write may happen on identity mismatch")
	}
}

func TestF1_DuplicateCancel_NoDoubleRestore(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPending)

	if err := fx.svc.Cancel(context.Background(), fx.tx, fx.orderID, "k1", auth.SystemCallerID, ""); err != nil {
		t.Fatalf("first Cancel: %v", err)
	}
	// Second attempt reuses the SHARED idempotency key set (as a committed
	// row would), with a fresh tx object.
	fx.tx = &f1Tx{keys: fx.tx.keys}
	if err := fx.svc.Cancel(context.Background(), fx.tx, fx.orderID, "k1", auth.SystemCallerID, ""); err != nil {
		t.Fatalf("duplicate Cancel must be a nil no-op, got %v", err)
	}
	if fx.sales.updateStockCalls != 1 {
		t.Fatalf("UpdateStock calls = %d, want exactly 1", fx.sales.updateStockCalls)
	}
	if fx.sales.sale.QuantityAvailable != 1 {
		t.Fatalf("qty = %d, want 1 (no double restore)", fx.sales.sale.QuantityAvailable)
	}
}

func TestF1_DuplicateCancelOverdue_NoDoubleRestore(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPaid)

	if err := fx.svc.CancelOverdue(context.Background(), fx.tx, fx.orderID, "worker_overdue_cancel_"+fx.orderID.String(), auth.SystemCallerID, ""); err != nil {
		t.Fatalf("first CancelOverdue: %v", err)
	}
	wantKey := "system_refund_buyer_overdue_" + fx.orderID.String()
	if len(fx.gateway.keys) != 1 || fx.gateway.keys[0] != wantKey {
		t.Fatalf("gateway keys = %v, want [%s]", fx.gateway.keys, wantKey)
	}

	fx.tx = &f1Tx{keys: fx.tx.keys}
	if err := fx.svc.CancelOverdue(context.Background(), fx.tx, fx.orderID, "worker_overdue_cancel_"+fx.orderID.String(), auth.SystemCallerID, ""); err != nil {
		t.Fatalf("duplicate CancelOverdue must be a nil no-op, got %v", err)
	}
	if fx.sales.updateStockCalls != 1 {
		t.Fatalf("UpdateStock calls = %d, want exactly 1", fx.sales.updateStockCalls)
	}
	if len(fx.gateway.keys) != 1 {
		t.Fatalf("gateway dispatches = %d, want exactly 1 (no duplicate refund)", len(fx.gateway.keys))
	}
}

func TestF1_Expire_Repeated_NoDoubleRestore(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPending)

	if err := fx.svc.Expire(context.Background(), fx.tx, fx.orderID); err != nil {
		t.Fatalf("first Expire: %v", err)
	}
	if fx.orders.order.Status != entity.StatusExpired {
		t.Fatalf("order status = %q, want expired", fx.orders.order.Status)
	}
	if fx.sales.sale.Status != forsaleentity.ForSaleStatusActive {
		t.Fatalf("listing status = %q, want active (valid origin)", fx.sales.sale.Status)
	}

	if err := fx.svc.Expire(context.Background(), newF1Tx(), fx.orderID); err == nil {
		t.Fatal("second Expire on an expired order must fail closed")
	}
	if fx.sales.updateStockCalls != 1 {
		t.Fatalf("UpdateStock calls = %d, want exactly 1", fx.sales.updateStockCalls)
	}
	if fx.sales.sale.QuantityAvailable != 1 {
		t.Fatalf("qty = %d, want 1 (no double restore)", fx.sales.sale.QuantityAvailable)
	}
}

func TestF1_Expire_WithEscrow_RefundKeyDeterministic(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPending)
	holding, err := escrowEntity.NewEscrow(fx.orderID, 50000)
	if err != nil {
		t.Fatalf("NewEscrow: %v", err)
	}
	fx.escrows.escrow = holding

	if err := fx.svc.Expire(context.Background(), fx.tx, fx.orderID); err != nil {
		t.Fatalf("Expire with escrow: %v", err)
	}
	wantKey := "system_refund_payment_expired_" + fx.orderID.String()
	if len(fx.gateway.keys) != 1 || fx.gateway.keys[0] != wantKey {
		t.Fatalf("gateway keys = %v, want [%s]", fx.gateway.keys, wantKey)
	}
	if fx.sales.sale.Status != forsaleentity.ForSaleStatusActive {
		t.Fatalf("listing status = %q, want active", fx.sales.sale.Status)
	}
}

func TestF1_CancelOverdue_UnavailablePrimary_Deters(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusSold, 0, entity.StatusPaid)
	fx.addrs.primary = nil // primary unavailable → GetPrimaryByUserID finds none

	if err := fx.svc.CancelOverdue(context.Background(), fx.tx, fx.orderID, "worker_overdue_cancel_"+fx.orderID.String(), auth.SystemCallerID, ""); err != nil {
		t.Fatalf("CancelOverdue with business-invalid origin must still complete: %v", err)
	}
	if fx.sales.sale.Status != forsaleentity.ForSaleStatusDeferred {
		t.Fatalf("status = %q, want deferred", fx.sales.sale.Status)
	}
	if fx.sales.sale.ProvinceID != nil || fx.sales.sale.CityID != nil {
		t.Fatal("geo must be preserved untouched on defer")
	}
	if fx.orders.order.Status != entity.StatusCancelledTimeout {
		t.Fatalf("order status = %q, want cancelled_timeout", fx.orders.order.Status)
	}
}

func TestF1_AuctionOrder_OriginResolvedIdentityOnly(t *testing.T) {
	fx := newF1Fixture(forsaleentity.ForSaleStatusActive, 5, entity.StatusPending)
	fx.orders.order.SourceType = entity.OrderSourceAuction
	fx.orders.order.SourceID = uuid.New()

	// Advisory-first resolution runs for auction orders too (seller identity
	// is order-level), but the auction release binding below never consults
	// the origin outcome — verified by the unchanged releaseAuctionOrderBinding
	// diff. Here we prove resolve + revalidate accept the auction identity.
	origin, err := fx.svc.resolveRestoreOrigin(context.Background(), fx.tx, fx.orderID)
	if err != nil {
		t.Fatalf("resolveRestoreOrigin: %v", err)
	}
	if !origin.valid {
		t.Fatal("valid primary must resolve valid for auction orders too")
	}
	if err := revalidateRestoreIdentity(fx.orders.order, origin); err != nil {
		t.Fatalf("revalidate: %v", err)
	}
}
