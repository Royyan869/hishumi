//go:build integration

package serverboot

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepo "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	paymentmethodrepo "github.com/hishumi/backend/internal/commerce/paymentmethod/infrastructure/repository"
	billingapp "github.com/hishumi/backend/internal/finance/billing/application"
	billingrepo "github.com/hishumi/backend/internal/finance/billing/infrastructure/repository"
	paymentapp "github.com/hishumi/backend/internal/integration/payment/application"
	paymenthttp "github.com/hishumi/backend/internal/integration/payment/delivery/http"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/geography"
	"github.com/hishumi/backend/internal/platform/logger"
	contractapp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	pricingtokeninfrepo "github.com/hishumi/backend/internal/pricing/token/infrastructure/repository"
	"github.com/hishumi/backend/pkg/database"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/midtrans"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

const (
	canonicalBuyerBase int64 = 110000
	canonicalShipping  int64 = 20000
)

type paymentIntentHarness struct {
	tdb                 *testdb.TestDB
	appDB               *database.DB
	orderRepo           *orderrepo.OrderRepository
	paymentRepo         *paymentrepo.PaymentRepository
	billingRepo         *billingrepo.BillingRepository
	paymentMethodRepo   *paymentmethodrepo.PaymentMethodRepository
	pricingTokenService interface {
		GetSnapshot(ctx context.Context, tx db.Tx, token uuid.UUID) (*pricingtokenentity.PricingToken, error)
	}
	billingPaymentInitiation *billingapp.BillingPaymentInitiationService
	initiation               *paymentapp.PaymentInitiationService
	query                    *paymentapp.PaymentQueryService
	log                      *logger.Logger
	handler                  *paymenthttp.PaymentHandler
	buyerID                  uuid.UUID
	sellerID                 uuid.UUID
}

type paymentSnapshot struct {
	ID                uuid.UUID
	GrossAmount       int64
	ServiceFeeAmount  int64
	Status            string
	PaymentMethodCode *string
	PaymentURL        *string
	MidtransOrderID   string
	ReferenceID       uuid.UUID
}

type orderSnapshot struct {
	ServiceFeeAmount   int64
	TotalPayableAmount int64
	BuyerFundedBase    int64
}

type paymentMethodPreview struct {
	MethodCode            string `json:"method_code"`
	DisplayName           string `json:"display_name"`
	CashAmount            int64  `json:"cash_amount"`
	BuyerPaymentFeeAmount int64  `json:"buyer_payment_fee_amount"`
	TotalPayableAmount    int64  `json:"total_payable_amount"`
}

type createPaymentEnvelope struct {
	Success bool `json:"success"`
	Data    struct {
		PaymentID          string `json:"payment_id"`
		Status             string `json:"status"`
		PaymentNumber      string `json:"payment_number"`
		PaymentURL         string `json:"payment_url"`
		PaymentMethodCode  string `json:"payment_method_code"`
		BuyerPaymentFeeAmt int64  `json:"buyer_payment_fee_amount"`
		GrossAmount        int64  `json:"gross_amount"`
		ReferenceType      string `json:"reference_type"`
		ReferenceID        any    `json:"reference_id"`
		ExpiredAt          string `json:"expired_at"`
	} `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type listPaymentMethodsEnvelope struct {
	Success bool `json:"success"`
	Data    struct {
		OrderID    string                 `json:"order_id"`
		BaseAmount int64                  `json:"base_amount"`
		Methods    []paymentMethodPreview `json:"methods"`
	} `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type recordingSnapGateway struct {
	tdb      *testdb.TestDB
	calls    int32
	response *midtrans.SnapResponse
	err      error
	inspect  func(*midtrans.SnapRequest) error
}

func (g *recordingSnapGateway) IsProduction() bool { return false }

func (g *recordingSnapGateway) CreateSnapTransaction(req *midtrans.SnapRequest) (*midtrans.SnapResponse, error) {
	atomic.AddInt32(&g.calls, 1)
	if g.err != nil {
		return nil, g.err
	}
	if g.inspect != nil {
		if err := g.inspect(req); err != nil {
			return nil, err
		}
	}
	if g.response != nil {
		return g.response, nil
	}
	return &midtrans.SnapResponse{
		Token:       "snap-token",
		RedirectURL: "https://midtrans.example/redirect",
	}, nil
}

type testPricingTokenSnapshotReader struct {
	tdb *testdb.TestDB
}

func (r *testPricingTokenSnapshotReader) GetSnapshot(ctx context.Context, _ db.Tx, token uuid.UUID) (*pricingtokenentity.PricingToken, error) {
	var pricingToken *pricingtokenentity.PricingToken
	err := r.tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		pricingToken, err = pricingtokeninfrepo.NewPricingTokenRepository().GetByToken(ctx, tx, token)
		return err
	})
	return pricingToken, err
}

func newPaymentIntentHarness(t *testing.T, gateway paymentapp.SnapGateway) *paymentIntentHarness {
	t.Helper()

	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	orderRepo := orderrepo.NewOrderRepository()
	paymentRepo := paymentrepo.NewPaymentRepository()
	billingRepo := billingrepo.NewBillingRepository()
	paymentMethodRepo := paymentmethodrepo.NewPaymentMethodRepository()

	err := seedCanonicalPaymentMethods(ctx, tdb)
	require.NoError(t, err)

	buyerID := uuid.New()
	sellerID := uuid.New()
	err = insertPaymentIntentUsers(ctx, tdb, buyerID, sellerID)
	require.NoError(t, err)

	pgxDB := db.NewFromPool(tdb.Pool())
	appDB := database.NewFromPgx(pgxDB)
	log, err := logger.New("error", "json", "stdout")
	require.NoError(t, err)

	contractService := contractapp.NewPromotionContractService(pgxDB, nil, nil, nil, nil, nil, geography.NewRepository(pgxDB.Pool()))
	billingPaymentInitiation := billingapp.NewBillingPaymentInitiationService(appDB, billingRepo, paymentRepo, contractService)
	pricingTokenReader := &testPricingTokenSnapshotReader{tdb: tdb}
	initiation := paymentapp.NewPaymentInitiationService(
		appDB,
		paymentRepo,
		nil,
		billingPaymentInitiation,
		orderRepo,
		paymentMethodRepo,
		pricingTokenReader,
		paymentapp.NewSnapService(gateway, ""),
		log,
	)
	query := paymentapp.NewPaymentQueryService(
		appDB,
		paymentRepo,
		orderRepo,
		paymentMethodRepo,
		pricingTokenReader,
		nil,
		log,
	)

	return &paymentIntentHarness{
		tdb:                      tdb,
		appDB:                    appDB,
		orderRepo:                orderRepo,
		paymentRepo:              paymentRepo,
		billingRepo:              billingRepo,
		paymentMethodRepo:        paymentMethodRepo,
		pricingTokenService:      pricingTokenReader,
		billingPaymentInitiation: billingPaymentInitiation,
		initiation:               initiation,
		query:                    query,
		log:                      log,
		handler:                  paymenthttp.NewPaymentHandler(initiation, query, log),
		buyerID:                  buyerID,
		sellerID:                 sellerID,
	}
}

func (h *paymentIntentHarness) setSnapGateway(gateway paymentapp.SnapGateway) {
	h.initiation = paymentapp.NewPaymentInitiationService(
		h.appDB,
		h.paymentRepo,
		nil,
		h.billingPaymentInitiation,
		h.orderRepo,
		h.paymentMethodRepo,
		h.pricingTokenService,
		paymentapp.NewSnapService(gateway, ""),
		h.log,
	)
	h.handler = paymenthttp.NewPaymentHandler(h.initiation, h.query, h.log)
}

func seedCanonicalPaymentMethods(ctx context.Context, tdb *testdb.TestDB) error {
	return tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO payment_methods
				(method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah,
				 midtrans_channels, sort_order, rate_source, rate_source_note)
			VALUES
				('bank_transfer', 'Transfer Bank (Virtual Account)', true, 'flat', 4000, 0, NULL, NULL,
					ARRAY['bca_va', 'bni_va', 'bri_va', 'permata_va', 'other_va'], 10,
					'public_baseline', 'test seed'),
				('qris', 'QRIS', true, 'percent', 0, 70, 500, NULL,
					ARRAY['other_qris'], 20,
					'public_baseline', 'test seed')
			ON CONFLICT (method_code) DO NOTHING
		`)
		return err
	})
}

func insertPaymentIntentUsers(ctx context.Context, tdb *testdb.TestDB, buyerID, sellerID uuid.UUID) error {
	return tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, role)
			VALUES
				($1, $2, $3, 'user'),
				($4, $5, $6, 'user')
			ON CONFLICT (id) DO NOTHING
		`, sellerID, "fb-"+sellerID.String()[:8], sellerID.String()+"@test.local",
			buyerID, "fb-"+buyerID.String()[:8], buyerID.String()+"@test.local")
		return err
	})
}

func createCanonicalOrder(t *testing.T, ctx context.Context, tdb *testdb.TestDB, orderRepo *orderrepo.OrderRepository, buyerID, sellerID uuid.UUID) uuid.UUID {
	t.Helper()
	orderID, _ := createPaymentIntentOrderWithToken(t, ctx, tdb, orderRepo, buyerID, sellerID, canonicalShipping, canonicalBuyerBase)
	return orderID
}

func (h *paymentIntentHarness) createOrder(t *testing.T) uuid.UUID {
	t.Helper()
	return createCanonicalOrder(t, context.Background(), h.tdb, h.orderRepo, h.buyerID, h.sellerID)
}

func (h *paymentIntentHarness) runCreatePayment(t *testing.T, orderID uuid.UUID, methodCode string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(gin.H{
		"order_id":            orderID,
		"payment_method_code": methodCode,
	})
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	req := httptest.NewRequest(http.MethodPost, "/payments", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.Background())
	c.Request = req
	c.Set("user_id", h.buyerID)

	h.handler.CreatePayment(c)
	return recorder
}

func (h *paymentIntentHarness) runListPaymentMethods(t *testing.T, orderID uuid.UUID) listPaymentMethodsEnvelope {
	t.Helper()

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	req := httptest.NewRequest(http.MethodGet, "/payments/methods?order_id="+orderID.String(), nil)
	req = req.WithContext(context.Background())
	c.Request = req
	c.Set("user_id", h.buyerID)

	h.handler.ListPaymentMethods(c)

	require.Equal(t, http.StatusOK, recorder.Code)

	var envelope listPaymentMethodsEnvelope
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
	require.True(t, envelope.Success)
	return envelope
}

func loadPaymentSnapshotByMidtransOrderID(ctx context.Context, tdb *testdb.TestDB, midtransOrderID string) (*paymentSnapshot, error) {
	var payment paymentSnapshot
	var paymentMethodCode sql.NullString
	var paymentURL sql.NullString
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, gross_amount, service_fee_amount,
			       status, payment_method_code, payment_url, midtrans_order_id, reference_id
			FROM payments
			WHERE midtrans_order_id = $1
		`, midtransOrderID).Scan(
			&payment.ID,
			&payment.GrossAmount,
			&payment.ServiceFeeAmount,
			&payment.Status,
			&paymentMethodCode,
			&paymentURL,
			&payment.MidtransOrderID,
			&payment.ReferenceID,
		)
	})
	if err != nil {
		return nil, err
	}
	if paymentMethodCode.Valid {
		payment.PaymentMethodCode = &paymentMethodCode.String
	}
	if paymentURL.Valid {
		payment.PaymentURL = &paymentURL.String
	}
	return &payment, nil
}

func loadPaymentSnapshotByOrderID(ctx context.Context, tdb *testdb.TestDB, orderID uuid.UUID) (*paymentSnapshot, error) {
	var payment paymentSnapshot
	var paymentMethodCode sql.NullString
	var paymentURL sql.NullString
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, gross_amount, service_fee_amount,
			       status, payment_method_code, payment_url, midtrans_order_id, reference_id
			FROM payments
			WHERE reference_type = 'order'
			  AND reference_id = $1
		`, orderID).Scan(
			&payment.ID,
			&payment.GrossAmount,
			&payment.ServiceFeeAmount,
			&payment.Status,
			&paymentMethodCode,
			&paymentURL,
			&payment.MidtransOrderID,
			&payment.ReferenceID,
		)
	})
	if err != nil {
		return nil, err
	}
	if paymentMethodCode.Valid {
		payment.PaymentMethodCode = &paymentMethodCode.String
	}
	if paymentURL.Valid {
		payment.PaymentURL = &paymentURL.String
	}
	return &payment, nil
}

type pricingTokenSnapshot struct {
	Subtotal                int64
	ShippingTotal           int64
	DiscountAmount          int64
	DiscountedProductAmount int64
}

func loadPricingTokenSnapshotByTokenID(ctx context.Context, tdb *testdb.TestDB, tokenID uuid.UUID) (*pricingTokenSnapshot, error) {
	var token pricingTokenSnapshot
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT subtotal, shipping_total, discount_amount, discounted_product_amount
			FROM pricing_tokens
			WHERE token = $1
		`, tokenID).Scan(
			&token.Subtotal,
			&token.ShippingTotal,
			&token.DiscountAmount,
			&token.DiscountedProductAmount,
		)
	})
	if err != nil {
		return nil, err
	}
	return &token, nil
}

func loadOrderSnapshotByID(ctx context.Context, tdb *testdb.TestDB, orderID uuid.UUID) (*orderSnapshot, error) {
	var order orderSnapshot
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `		SELECT service_fee_amount, total_payable_amount,
		       buyer_funded_base_amount
		FROM orders
		WHERE id = $1
	`, orderID).Scan(
			&order.ServiceFeeAmount,
			&order.TotalPayableAmount,
			&order.BuyerFundedBase,
		)
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func countPaymentsForOrder(ctx context.Context, tdb *testdb.TestDB, orderID uuid.UUID) (int64, error) {
	var count int64
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM payments
			WHERE reference_type = 'order'
			  AND reference_id = $1
		`, orderID).Scan(&count)
	})
	return count, err
}

func seedPaymentIntentPricingToken(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	buyerID uuid.UUID,
	shippingTotal int64,
	totalBeforeCoins int64,
) uuid.UUID {
	t.Helper()

	pricingTokenRepo := pricingtokeninfrepo.NewPricingTokenRepository()
	token := pricingtokenentity.NewPricingToken(
		buyerID,
		uuid.New(),
		"for_sale",
		uuid.New(),
		1,
		money.New(100000),
		money.New(shippingTotal),
		5,
		money.New(4500),
		money.New(totalBeforeCoins),
		money.New(0),
		uuid.New(),
		"JNE Reguler",
		"reguler",
		uuid.New(),
		[]byte(`{}`),
		nil,
		nil,
		nil,
		nil,
		money.New(10000),
		nil,
		90000,
	)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return pricingTokenRepo.CreateTx(ctx, tx, token)
	})
	require.NoError(t, err)

	return token.Token
}

func createPaymentIntentOrderWithToken(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	orderRepo *orderrepo.OrderRepository,
	buyerID, sellerID uuid.UUID,
	shippingTotal int64,
	totalBeforeCoins int64,
) (uuid.UUID, uuid.UUID) {
	t.Helper()

	tokenID := seedPaymentIntentPricingToken(t, ctx, tdb, buyerID, shippingTotal, totalBeforeCoins)

	order := orderentity.NewOrderFromSource(
		buyerID,
		sellerID,
		orderentity.OrderSourceForSale,
		uuid.New(),
		nil,
		1,
		money.New(100000),
		money.New(100000),
		money.New(shippingTotal),
		5,
		money.New(4500),
		money.New(0),
		money.New(totalBeforeCoins),
		nil,
		"JNE Reguler",
		"reguler",
		"1_3_days", // preparationTimeSnapshot
		nil,        // shippingSource
		nil,        // shippingQuoteID
		nil,        // shippingQuotePrice
		&tokenID,   // pricingTokenID
		time.Now().Add(1*time.Hour),
	)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return orderRepo.CreateOrderTx(ctx, tx, order)
	})
	require.NoError(t, err)
	return order.ID, tokenID
}

func TestCreatePayment_BasicFlowAndPreviewAuthority(t *testing.T) {
	ctx := context.Background()
	previewGateway := &recordingSnapGateway{response: &midtrans.SnapResponse{Token: "tok-preview", RedirectURL: "https://pay.example.com/preview"}}
	h := newPaymentIntentHarness(t, previewGateway)

	previewOrderID := h.createOrder(t)
	previewOrder, err := loadOrderSnapshotByID(ctx, h.tdb, previewOrderID)
	require.NoError(t, err)
	require.Equal(t, canonicalBuyerBase, previewOrder.BuyerFundedBase)

	preview := h.runListPaymentMethods(t, previewOrderID)
	require.Equal(t, previewOrderID.String(), preview.Data.OrderID)
	require.Equal(t, canonicalBuyerBase, preview.Data.BaseAmount)

	var bankTransfer paymentMethodPreview
	for i := range preview.Data.Methods {
		m := preview.Data.Methods[i]
		if m.MethodCode == "bank_transfer" {
			bankTransfer = m
			break
		}
	}
	require.Equal(t, "bank_transfer", bankTransfer.MethodCode, "bank_transfer should be listed")
	require.Equal(t, canonicalBuyerBase, bankTransfer.CashAmount)
	require.Equal(t, int64(4000), bankTransfer.BuyerPaymentFeeAmount)
	require.Equal(t, canonicalBuyerBase+4000, bankTransfer.TotalPayableAmount)

	paymentOrderID := h.createOrder(t)
	successGateway := &recordingSnapGateway{tdb: h.tdb}
	successGateway.inspect = func(req *midtrans.SnapRequest) error {
		if got := int64(math.Round(req.TransactionDetails.GrossAmount)); got != canonicalBuyerBase+4000 {
			return fmt.Errorf("snap gross mismatch: got %d want %d", got, canonicalBuyerBase+4000)
		}
		return nil
	}
	successGateway.response = &midtrans.SnapResponse{Token: "tok-success", RedirectURL: "https://midtrans.example/redirect"}
	h.setSnapGateway(successGateway)

	resp := h.runCreatePayment(t, paymentOrderID, "bank_transfer")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, int32(1), atomic.LoadInt32(&successGateway.calls))

	orderAfterPayment, err := loadOrderSnapshotByID(ctx, h.tdb, paymentOrderID)
	require.NoError(t, err)
	require.Equal(t, int64(4000), orderAfterPayment.ServiceFeeAmount)
	require.Equal(t, canonicalBuyerBase+4000, orderAfterPayment.TotalPayableAmount)
	require.Equal(t, canonicalBuyerBase, orderAfterPayment.BuyerFundedBase)

	firstPayment, err := loadPaymentSnapshotByOrderID(ctx, h.tdb, paymentOrderID)
	require.NoError(t, err)
	require.NotNil(t, firstPayment.PaymentMethodCode)
	require.Equal(t, "bank_transfer", *firstPayment.PaymentMethodCode)

	reuseResp := h.runCreatePayment(t, paymentOrderID, "bank_transfer")
	require.Equal(t, http.StatusOK, reuseResp.Code)
	require.Equal(t, int32(1), atomic.LoadInt32(&successGateway.calls), "reused payment must not call Midtrans again")

	reusedPayment, err := loadPaymentSnapshotByOrderID(ctx, h.tdb, paymentOrderID)
	require.NoError(t, err)
	require.NotNil(t, reusedPayment.PaymentMethodCode)
	require.Equal(t, "bank_transfer", *reusedPayment.PaymentMethodCode)
	require.Equal(t, firstPayment.ID, reusedPayment.ID)

	orderAfterReuse, err := loadOrderSnapshotByID(ctx, h.tdb, paymentOrderID)
	require.NoError(t, err)
	require.Equal(t, canonicalBuyerBase, orderAfterReuse.BuyerFundedBase, "same-intent reuse must not restamp the canonical buyer base")

	conflictMethodResp := h.runCreatePayment(t, paymentOrderID, "qris")
	require.Equal(t, http.StatusConflict, conflictMethodResp.Code)
	require.Equal(t, int32(1), atomic.LoadInt32(&successGateway.calls))

	orderAfterConflictMethod, err := loadOrderSnapshotByID(ctx, h.tdb, paymentOrderID)
	require.NoError(t, err)
	require.Equal(t, canonicalBuyerBase, orderAfterConflictMethod.BuyerFundedBase, "payment-method conflict must not restamp the canonical buyer base")
}

func TestCreatePayment_CreateSnapDuplicateOrderID_StaysProtected(t *testing.T) {
	ctx := context.Background()
	gateway := &recordingSnapGateway{
		err: &midtrans.APIError{
			Operation:  "create_snap",
			StatusCode: 406,
			Body:       `{"error_messages":["transaction_details.order_id has been paid and utilized, please use another order ID"]}`,
		},
	}
	h := newPaymentIntentHarness(t, gateway)

	orderID := h.createOrder(t)
	resp := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusInternalServerError, resp.Code)
	require.Equal(t, int32(1), atomic.LoadInt32(&gateway.calls))

	payment, err := loadPaymentSnapshotByOrderID(ctx, h.tdb, orderID)
	require.NoError(t, err)
	require.Equal(t, paymentrepo.PaymentStatusPending, payment.Status)
	require.Nil(t, payment.PaymentURL)
}

func TestCreatePayment_CreateSnapUnknown4xx_StaysProtected(t *testing.T) {
	ctx := context.Background()
	gateway := &recordingSnapGateway{
		err: &midtrans.APIError{
			Operation:  "create_snap",
			StatusCode: 429,
			Body:       `{"error_messages":["too many requests"]}`,
		},
	}
	h := newPaymentIntentHarness(t, gateway)

	orderID := h.createOrder(t)
	resp := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusInternalServerError, resp.Code)
	require.Equal(t, int32(1), atomic.LoadInt32(&gateway.calls))

	payment, err := loadPaymentSnapshotByOrderID(ctx, h.tdb, orderID)
	require.NoError(t, err)
	require.Equal(t, paymentrepo.PaymentStatusPending, payment.Status)
	require.Nil(t, payment.PaymentURL)
}

func TestCreatePayment_CreateSnap5xx_StaysProtected(t *testing.T) {
	ctx := context.Background()
	gateway := &recordingSnapGateway{
		err: &midtrans.APIError{
			Operation:  "create_snap",
			StatusCode: 503,
			Body:       `{"error_messages":["Bank/partner is experiencing connection issue."]}`,
		},
	}
	h := newPaymentIntentHarness(t, gateway)

	orderID := h.createOrder(t)
	resp := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusInternalServerError, resp.Code)
	require.Equal(t, int32(1), atomic.LoadInt32(&gateway.calls))

	payment, err := loadPaymentSnapshotByOrderID(ctx, h.tdb, orderID)
	require.NoError(t, err)
	require.Equal(t, paymentrepo.PaymentStatusPending, payment.Status)
	require.Nil(t, payment.PaymentURL)
}

func setOrderFeeSnapshot(t *testing.T, h *paymentIntentHarness, orderID uuid.UUID, fee, total int64) {
	t.Helper()
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			UPDATE orders
			SET service_fee_amount = $2,
			    total_payable_amount = $3
			WHERE id = $1
		`, orderID, fee, total)
		return err
	}))
}

func setPaymentMethodFlatFee(t *testing.T, h *paymentIntentHarness, code string, fee int64) {
	t.Helper()
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			UPDATE payment_methods
			SET fee_type = 'flat', flat_amount_rupiah = $2, percent_bps = 0,
			    min_fee_rupiah = NULL, max_fee_rupiah = NULL
			WHERE method_code = $1
		`, code, fee)
		return err
	}))
}

// TestCreatePayment_BoundOrderKeepsAgreedFeeAfterAdminEdit is the owner
// invariant: the fee disclosed/agreed on the order is the fee charged, even if
// payment_methods changes before POST /payments. A new unbound order must still
// use the latest config.
func TestCreatePayment_BoundOrderKeepsAgreedFeeAfterAdminEdit(t *testing.T) {
	ctx := context.Background()
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})

	boundMethod := "bank_transfer"
	orderID := createBoundOrder(t, h, &boundMethod)
	// The checkout/order-creation snapshot agreed F=4000, total=base+4000.
	setOrderFeeSnapshot(t, h, orderID, 4_000, canonicalBuyerBase+4_000)

	// Admin changes the method after the order was agreed.
	setPaymentMethodFlatFee(t, h, "bank_transfer", 9_999)

	resp := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())

	orderAfter, err := loadOrderSnapshotByID(ctx, h.tdb, orderID)
	require.NoError(t, err)
	require.Equal(t, int64(4_000), orderAfter.ServiceFeeAmount,
		"payment creation must not overwrite the bound order snapshot")
	require.Equal(t, canonicalBuyerBase+4_000, orderAfter.TotalPayableAmount)

	payment, err := loadPaymentSnapshotByOrderID(ctx, h.tdb, orderID)
	require.NoError(t, err)
	require.Equal(t, int64(4_000), payment.ServiceFeeAmount,
		"charged fee must equal the agreed order snapshot")
	require.Equal(t, canonicalBuyerBase+4_000, payment.GrossAmount)

	// A new unbound order has no agreed snapshot and therefore uses the latest
	// admin config.
	newOrderID := h.createOrder(t)
	respNew := h.runCreatePayment(t, newOrderID, "bank_transfer")
	require.Equal(t, http.StatusOK, respNew.Code, respNew.Body.String())
	newOrderAfter, err := loadOrderSnapshotByID(ctx, h.tdb, newOrderID)
	require.NoError(t, err)
	require.Equal(t, int64(9_999), newOrderAfter.ServiceFeeAmount,
		"a new unbound order must use the latest canonical config")
	require.Equal(t, canonicalBuyerBase+9_999, newOrderAfter.TotalPayableAmount)
}

// TestCreatePayment_InvalidBoundSnapshotFailsClosed proves a bound order with a
// missing/inconsistent snapshot cannot fall back to current config.
func TestCreatePayment_InvalidBoundSnapshotFailsClosed(t *testing.T) {
	ctx := context.Background()
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})
	boundMethod := "bank_transfer"
	orderID := createBoundOrder(t, h, &boundMethod)
	setOrderFeeSnapshot(t, h, orderID, 4_000, 999_999) // total != base + fee

	resp := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusConflict, resp.Code, resp.Body.String())
	require.Contains(t, resp.Body.String(), "INVALID_PAYMENT_SNAPSHOT")

	count, err := countPaymentsForOrder(ctx, h.tdb, orderID)
	require.NoError(t, err)
	require.Equal(t, int64(0), count, "an invalid snapshot must not create a payment")
}
