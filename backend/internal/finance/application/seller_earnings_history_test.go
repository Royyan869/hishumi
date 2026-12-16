package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	ledgerrepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type fakeSellerEarningsHistoryRepo struct {
	rows         []ledgerrepo.SellerEarningsHistoryRow
	byOrder      map[uuid.UUID]*ledgerrepo.SellerEarningsHistoryRow
	listCalls    int
	listArgs     []int
	listSellerID uuid.UUID
	detailCalls  int
}

func (f *fakeSellerEarningsHistoryRepo) ListSellerEarningsByOrder(
	_ context.Context,
	_ db.Tx,
	sellerID uuid.UUID,
	limit int,
	offset int,
) ([]ledgerrepo.SellerEarningsHistoryRow, error) {
	f.listCalls++
	f.listArgs = []int{limit, offset}
	f.listSellerID = sellerID
	if len(f.rows) > offset {
		end := offset + limit
		if end > len(f.rows) {
			end = len(f.rows)
		}
		return append([]ledgerrepo.SellerEarningsHistoryRow(nil), f.rows[offset:end]...), nil
	}
	return nil, nil
}

func (f *fakeSellerEarningsHistoryRepo) GetSellerEarningByOrder(
	_ context.Context,
	_ db.Tx,
	sellerID uuid.UUID,
	orderID uuid.UUID,
) (*ledgerrepo.SellerEarningsHistoryRow, error) {
	f.detailCalls++
	row, ok := f.byOrder[orderID]
	if !ok {
		// The fake only holds one seller's orders — a cross-seller lookup sees nothing.
		if sellerID != uuid.Nil {
			return nil, nil
		}
	}
	return row, nil
}

func newSellerEarningsHistoryService(repo ledgerrepo.SellerEarningsHistoryRepository) *FinanceService {
	return &FinanceService{
		earningsHistoryRepo: repo,
		logger:              zap.NewNop(),
	}
}

func rowFixture(orderID uuid.UUID, creditedAt int64, netAmount int64, hasRefund bool, subtotal, shipping, base int64) ledgerrepo.SellerEarningsHistoryRow {
	num := "ORD-" + orderID.String()[:4]
	return ledgerrepo.SellerEarningsHistoryRow{
		OrderID:               orderID,
		OrderNumber:           &num,
		SourceType:            "for_sale",
		OrderStatus:           "completed",
		CreditedAt:            creditedAt,
		NetAmount:             netAmount,
		ServiceFee:            5_000,
		HasRefundAdjustment:   hasRefund,
		Subtotal:              subtotal,
		ShippingTotal:         shipping,
		BuyerFundedBaseAmount: base,
	}
}

func TestListSellerEarningsHistory_RequiresSellerID(t *testing.T) {
	_, err := newSellerEarningsHistoryService(&fakeSellerEarningsHistoryRepo{}).
		ListSellerEarningsHistory(context.Background(), nil, uuid.Nil, 20, 0)
	require.Error(t, err)
}

func TestListSellerEarningsHistory_NotConfiguredFailsClosed(t *testing.T) {
	_, err := (&FinanceService{}).ListSellerEarningsHistory(
		context.Background(), nil, uuid.New(), 20, 0)
	require.Error(t, err)
}

func TestListSellerEarningsHistory_PagesUntilExhausted(t *testing.T) {
	sellerID := uuid.New()
	repo := &fakeSellerEarningsHistoryRepo{}
	for i := 0; i < 25; i++ {
		created := int64(1_700_000_000 + int64(i))
		repo.rows = append(repo.rows,
			rowFixture(uuid.New(), created, 100_000, false, 100_000, 20_000, 120_000))
	}

	svc := newSellerEarningsHistoryService(repo)

	first, err := svc.ListSellerEarningsHistory(context.Background(), nil, sellerID, 20, 0)
	require.NoError(t, err)
	require.Len(t, first.Items, 20)
	require.NotNil(t, first.NextOffset)
	require.Equal(t, 20, *first.NextOffset)
	// Fetch one row beyond the page: limit+1 proves has-more.
	require.Equal(t, []int{21, 0}, repo.listArgs)

	second, err := svc.ListSellerEarningsHistory(context.Background(), nil, sellerID, 20, 20)
	require.NoError(t, err)
	require.Len(t, second.Items, 5)
	require.Nil(t, second.NextOffset)

	total := int64(0)
	for _, item := range append(first.Items, second.Items...) {
		total += item.NetAmount
	}
	require.Equal(t, int64(2_500_000), total)
}

func TestListSellerEarningsHistory_LimitAndOffsetAreBounded(t *testing.T) {
	repo := &fakeSellerEarningsHistoryRepo{rows: []ledgerrepo.SellerEarningsHistoryRow{
		rowFixture(uuid.New(), 1_700_000_000, 1, false, 100_000, 20_000, 120_000),
	}}
	svc := newSellerEarningsHistoryService(repo)

	page, err := svc.ListSellerEarningsHistory(context.Background(), nil, uuid.New(), 500, -3)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	// 500 is capped at 50; a negative offset is clamped to 0.
	require.Equal(t, []int{51, 0}, repo.listArgs)
}

func TestListSellerEarningsHistory_FinancialStatusLifecycle(t *testing.T) {
	sellerID := uuid.New()
	released := uuid.New()
	partial := uuid.New()
	refunded := uuid.New()
	repo := &fakeSellerEarningsHistoryRepo{rows: []ledgerrepo.SellerEarningsHistoryRow{
		rowFixture(released, 1_700_000_003, 115_000, false, 100_000, 20_000, 120_000),
		rowFixture(partial, 1_700_000_002, 9_600, true, 30_000, 10_000, 40_000),
		rowFixture(refunded, 1_700_000_001, 0, true, 50_000, 0, 50_000),
	}}
	svc := newSellerEarningsHistoryService(repo)

	page, err := svc.ListSellerEarningsHistory(context.Background(), nil, sellerID, 20, 0)
	require.NoError(t, err)
	byID := map[uuid.UUID]string{}
	for _, item := range page.Items {
		byID[item.OrderID] = item.FinancialStatus
	}
	require.Equal(t, "released", byID[released])
	require.Equal(t, "refund_adjusted", byID[partial])
	require.Equal(t, "refunded", byID[refunded])
}

func TestListSellerEarningsHistory_DiscountDerivedFromCanonicalBase(t *testing.T) {
	orderID := uuid.New()
	// P = 100_000, S = 20_000, base (PD+S) = 105_000 → PD = 85_000, D = 15_000.
	repo := &fakeSellerEarningsHistoryRepo{rows: []ledgerrepo.SellerEarningsHistoryRow{
		rowFixture(orderID, 1_700_000_000, 100_600, false, 100_000, 20_000, 105_000),
	}}
	svc := newSellerEarningsHistoryService(repo)

	page, err := svc.ListSellerEarningsHistory(context.Background(), nil, uuid.New(), 20, 0)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	item := page.Items[0]
	require.Equal(t, int64(100_000), item.ProductPrice)
	require.Equal(t, int64(85_000), item.DiscountedProductAmount)
	require.Equal(t, int64(15_000), item.DiscountAmount)
	require.Equal(t, int64(20_000), item.ShippingTotal)
}

func TestGetSellerEarningDetail_NotFound(t *testing.T) {
	repo := &fakeSellerEarningsHistoryRepo{byOrder: map[uuid.UUID]*ledgerrepo.SellerEarningsHistoryRow{}}
	svc := newSellerEarningsHistoryService(repo)

	_, err := svc.GetSellerEarningDetail(context.Background(), nil, uuid.New(), uuid.New())
	require.True(t, errors.Is(err, ErrSellerEarningNotFound))
}

func TestGetSellerEarningDetail_ReturnsMappedItem(t *testing.T) {
	orderID := uuid.New()
	row := rowFixture(orderID, 1_700_000_000, 115_000, false, 100_000, 20_000, 120_000)
	repo := &fakeSellerEarningsHistoryRepo{byOrder: map[uuid.UUID]*ledgerrepo.SellerEarningsHistoryRow{
		orderID: &row,
	}}
	svc := newSellerEarningsHistoryService(repo)

	item, err := svc.GetSellerEarningDetail(context.Background(), nil, uuid.New(), orderID)
	require.NoError(t, err)
	require.Equal(t, orderID, item.OrderID)
	require.Equal(t, int64(115_000), item.NetAmount)
	require.Equal(t, int64(5_000), item.SellerServiceFee)
	require.Equal(t, "released", item.FinancialStatus)
}
