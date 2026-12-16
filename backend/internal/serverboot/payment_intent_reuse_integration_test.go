//go:build integration

package serverboot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/midtrans"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

type paymentRowState struct {
	ID              uuid.UUID
	Status          string
	PaymentURL      *string
	MidtransOrderID string
}

func loadPaymentRowsForOrder(ctx context.Context, tdb *testdb.TestDB, orderID uuid.UUID) ([]paymentRowState, error) {
	var rows []paymentRowState
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		result, err := tx.Query(ctx, `
			SELECT id, status::text, payment_url, midtrans_order_id
			FROM payments
			WHERE reference_type = 'order'
			  AND reference_id = $1
			ORDER BY created_at ASC
		`, orderID)
		if err != nil {
			return err
		}
		defer result.Close()

		for result.Next() {
			var row paymentRowState
			var paymentURL *string
			if err := result.Scan(&row.ID, &row.Status, &paymentURL, &row.MidtransOrderID); err != nil {
				return err
			}
			row.PaymentURL = paymentURL
			rows = append(rows, row)
		}
		return result.Err()
	})
	return rows, err
}

// createPaymentRecorder is the goroutine-safe form of runCreatePayment (no
// testing.T calls) used by the concurrency regression.
func (h *paymentIntentHarness) createPaymentRecorder(orderID uuid.UUID, methodCode string) (*httptest.ResponseRecorder, error) {
	body, err := json.Marshal(gin.H{
		"order_id":            orderID,
		"payment_method_code": methodCode,
	})
	if err != nil {
		return nil, err
	}

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	req := httptest.NewRequest(http.MethodPost, "/payments", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.Background())
	c.Request = req
	c.Set("user_id", h.buyerID)

	h.handler.CreatePayment(c)
	return recorder, nil
}

type failThenSucceedSnapGateway struct {
	calls    int32
	firstErr error
	url      string
}

func (g *failThenSucceedSnapGateway) IsProduction() bool { return false }

func (g *failThenSucceedSnapGateway) CreateSnapTransaction(*midtrans.SnapRequest) (*midtrans.SnapResponse, error) {
	if atomic.AddInt32(&g.calls, 1) == 1 {
		return nil, g.firstErr
	}
	return &midtrans.SnapResponse{Token: "recovered-token", RedirectURL: g.url}, nil
}

type alwaysFailSnapGateway struct {
	calls int32
	err   error
}

func (g *alwaysFailSnapGateway) IsProduction() bool { return false }

func (g *alwaysFailSnapGateway) CreateSnapTransaction(*midtrans.SnapRequest) (*midtrans.SnapResponse, error) {
	atomic.AddInt32(&g.calls, 1)
	return nil, g.err
}

type transientThenDuplicateSnapGateway struct {
	calls int32
}

func (g *transientThenDuplicateSnapGateway) IsProduction() bool { return false }

func (g *transientThenDuplicateSnapGateway) CreateSnapTransaction(*midtrans.SnapRequest) (*midtrans.SnapResponse, error) {
	if atomic.AddInt32(&g.calls, 1) == 1 {
		return nil, &midtrans.APIError{Operation: "create_snap", StatusCode: 503, Body: `{"error_messages":["upstream unavailable"]}`}
	}
	return nil, &midtrans.APIError{Operation: "create_snap", StatusCode: 406, Body: `{"error_messages":["duplicate order id"]}`}
}

type callbackSnapGateway struct {
	calls  int32
	url    string
	onSnap func()
}

func (g *callbackSnapGateway) IsProduction() bool { return false }

func (g *callbackSnapGateway) CreateSnapTransaction(*midtrans.SnapRequest) (*midtrans.SnapResponse, error) {
	atomic.AddInt32(&g.calls, 1)
	if g.onSnap != nil {
		g.onSnap()
	}
	return &midtrans.SnapResponse{Token: "callback-token", RedirectURL: g.url}, nil
}

type oneSuccessThenDuplicateSnapGateway struct {
	calls int32
	delay time.Duration
	url   string
}

func (g *oneSuccessThenDuplicateSnapGateway) IsProduction() bool { return false }

func (g *oneSuccessThenDuplicateSnapGateway) CreateSnapTransaction(*midtrans.SnapRequest) (*midtrans.SnapResponse, error) {
	if atomic.AddInt32(&g.calls, 1) == 1 {
		time.Sleep(g.delay)
		return &midtrans.SnapResponse{Token: "concurrent-token", RedirectURL: g.url}, nil
	}
	return nil, &midtrans.APIError{Operation: "create_snap", StatusCode: 406, Body: `{"error_messages":["duplicate order id"]}`}
}

func TestCreatePayment_RetryAfterTransientGatewayFailure_RecoversSameIntent(t *testing.T) {
	const recoveredURL = "https://midtrans.example/recovered"
	gateway := &failThenSucceedSnapGateway{
		firstErr: &midtrans.APIError{Operation: "create_snap", StatusCode: 503, Body: `{"error_messages":["upstream unavailable"]}`},
		url:      recoveredURL,
	}
	h := newPaymentIntentHarness(t, gateway)
	orderID := h.createOrder(t)

	first := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusInternalServerError, first.Code)

	rows, err := loadPaymentRowsForOrder(context.Background(), h.tdb, orderID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, paymentrepo.PaymentStatusPending, rows[0].Status)
	require.Nil(t, rows[0].PaymentURL)
	intentID := rows[0].ID

	second := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusOK, second.Code)

	var envelope createPaymentEnvelope
	require.NoError(t, json.Unmarshal(second.Body.Bytes(), &envelope))
	require.True(t, envelope.Success)
	require.Equal(t, recoveredURL, envelope.Data.PaymentURL)
	require.Equal(t, intentID.String(), envelope.Data.PaymentID)
	require.Equal(t, int32(2), atomic.LoadInt32(&gateway.calls), "retry must re-drive the SAME intent through the gateway")

	rows, err = loadPaymentRowsForOrder(context.Background(), h.tdb, orderID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, intentID, rows[0].ID)
	require.Equal(t, paymentrepo.PaymentStatusPending, rows[0].Status)
	require.NotNil(t, rows[0].PaymentURL)
	require.Equal(t, recoveredURL, *rows[0].PaymentURL)
}

func TestCreatePayment_RetryWhileGatewayUnavailable_NeverReturnsEmptyURLSuccess(t *testing.T) {
	gateway := &alwaysFailSnapGateway{err: &midtrans.APIError{Operation: "create_snap", StatusCode: 503, Body: `{"error_messages":["upstream unavailable"]}`}}
	h := newPaymentIntentHarness(t, gateway)
	orderID := h.createOrder(t)

	first := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusInternalServerError, first.Code)

	second := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusInternalServerError, second.Code)
	require.NotContains(t, second.Body.String(), `"success":true`, "a pending intent without a URL must never be reported as success")
	require.NotContains(t, second.Body.String(), `"payment_url":""`)

	rows, err := loadPaymentRowsForOrder(context.Background(), h.tdb, orderID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, paymentrepo.PaymentStatusPending, rows[0].Status)
	require.Nil(t, rows[0].PaymentURL)
	require.Equal(t, int32(2), atomic.LoadInt32(&gateway.calls))
}

func TestCreatePayment_RetryWhenGatewaySaysExistingTransaction_FailsHonestly(t *testing.T) {
	gateway := &transientThenDuplicateSnapGateway{}
	h := newPaymentIntentHarness(t, gateway)
	orderID := h.createOrder(t)

	first := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusInternalServerError, first.Code)

	second := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusInternalServerError, second.Code)
	require.NotContains(t, second.Body.String(), `"success":true`, "an ambiguous gateway transaction must not be claimed as success")
	require.Contains(t, second.Body.String(), "already in progress")

	rows, err := loadPaymentRowsForOrder(context.Background(), h.tdb, orderID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, paymentrepo.PaymentStatusPending, rows[0].Status)
	require.Nil(t, rows[0].PaymentURL)
	require.Equal(t, int32(2), atomic.LoadInt32(&gateway.calls))
}

func TestCreatePayment_ExpiredPendingIntent_IsExpiredAndReplaced(t *testing.T) {
	const recoveredURL = "https://midtrans.example/replacement"
	gateway := &failThenSucceedSnapGateway{
		firstErr: &midtrans.APIError{Operation: "create_snap", StatusCode: 503, Body: `{"error_messages":["upstream unavailable"]}`},
		url:      recoveredURL,
	}
	h := newPaymentIntentHarness(t, gateway)
	orderID := h.createOrder(t)

	first := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusInternalServerError, first.Code)

	rows, err := loadPaymentRowsForOrder(context.Background(), h.tdb, orderID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	expiredIntentID := rows[0].ID

	// The payment row's own window closes while the order's window stays open.
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			UPDATE payments
			SET expired_at = NOW() - INTERVAL '1 minute'
			WHERE id = $1
		`, expiredIntentID)
		return err
	}))

	second := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusOK, second.Code)

	var envelope createPaymentEnvelope
	require.NoError(t, json.Unmarshal(second.Body.Bytes(), &envelope))
	require.True(t, envelope.Success)
	require.Equal(t, recoveredURL, envelope.Data.PaymentURL)
	require.NotEqual(t, expiredIntentID.String(), envelope.Data.PaymentID, "an expired intent must never be revived")

	rows, err = loadPaymentRowsForOrder(context.Background(), h.tdb, orderID)
	require.NoError(t, err)
	require.Len(t, rows, 2, "the expired intent is terminalized before a replacement is inserted")

	var expiredRow, replacementRow *paymentRowState
	for i := range rows {
		switch rows[i].Status {
		case paymentrepo.PaymentStatusExpire:
			expiredRow = &rows[i]
		case paymentrepo.PaymentStatusPending:
			replacementRow = &rows[i]
		}
	}
	require.NotNil(t, expiredRow, "the unusable intent must be terminalized as expire")
	require.Equal(t, expiredIntentID, expiredRow.ID)
	require.NotNil(t, replacementRow)
	require.NotEqual(t, expiredIntentID, replacementRow.ID)
	require.NotNil(t, replacementRow.PaymentURL)
	require.Equal(t, recoveredURL, *replacementRow.PaymentURL)
	require.Equal(t, int32(2), atomic.LoadInt32(&gateway.calls))
}

func TestCreatePayment_ExistingChallenge_ReturnsConflictWithoutDuplicate(t *testing.T) {
	gateway := &alwaysFailSnapGateway{err: errors.New("gateway must not be called for a challenge intent")}
	h := newPaymentIntentHarness(t, gateway)
	orderID := h.createOrder(t)

	methodCode := "bank_transfer"
	var challengeID uuid.UUID
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		p, err := h.paymentRepo.CreatePayment(context.Background(), tx, paymentrepo.CreatePaymentInput{
			UserID:            h.buyerID,
			PaymentNumber:     "PAY-CHALLENGE-TEST",
			MidtransOrderID:   "LAB-CHALLENGE-" + uuid.New().String(),
			GrossAmount:       money.New(114_000),
			ServiceFeeAmount:  money.New(4_000),
			ReferenceType:     paymentrepo.ReferenceTypeOrder,
			ReferenceID:       &orderID,
			ExpiredAt:         time.Now().Add(30 * time.Minute),
			PaymentMethodCode: &methodCode,
		})
		if err != nil {
			return err
		}
		challengeID = p.ID
		_, err = tx.Exec(context.Background(),
			`UPDATE payments SET status = $1, updated_at = NOW() WHERE id = $2`,
			paymentrepo.PaymentStatusChallenge, p.ID,
		)
		return err
	}))

	resp := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusConflict, resp.Code)
	require.Contains(t, resp.Body.String(), "INVALID_PAYMENT_STATUS")
	require.NotContains(t, resp.Body.String(), `"success":true`)
	require.Equal(t, int32(0), atomic.LoadInt32(&gateway.calls),
		"a challenge intent must never be re-driven through the gateway")

	// A challenge hold is method-independent: no payment action is offered for
	// ANY method while the active intent is under review.
	mismatchResp := h.runCreatePayment(t, orderID, "qris")
	require.Equal(t, http.StatusConflict, mismatchResp.Code)
	require.Contains(t, mismatchResp.Body.String(), "INVALID_PAYMENT_STATUS")
	require.Equal(t, int32(0), atomic.LoadInt32(&gateway.calls))

	rows, err := loadPaymentRowsForOrder(context.Background(), h.tdb, orderID)
	require.NoError(t, err)
	require.Len(t, rows, 1, "no duplicate intent may be inserted against the unique index")
	require.Equal(t, challengeID, rows[0].ID)
	require.Equal(t, paymentrepo.PaymentStatusChallenge, rows[0].Status)
}

func TestCreatePayment_URLCannotBeAttachedAfterPaymentLeavesPending(t *testing.T) {
	const gatewayURL = "https://midtrans.example/late-url"
	gateway := &callbackSnapGateway{url: gatewayURL}
	h := newPaymentIntentHarness(t, gateway)
	orderID := h.createOrder(t)

	// Simulate a webhook settling the payment while Snap is creating the page.
	gateway.onSnap = func() {
		require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
			_, err := tx.Exec(context.Background(), `
				UPDATE payments
				SET status = 'settlement', updated_at = NOW()
				WHERE reference_type = 'order'
				  AND reference_id = $1
				  AND status = 'pending'
			`, orderID)
			return err
		}))
	}

	resp := h.runCreatePayment(t, orderID, "bank_transfer")
	require.Equal(t, http.StatusInternalServerError, resp.Code)
	require.NotContains(t, resp.Body.String(), `"success":true`)
	require.Contains(t, resp.Body.String(), "Failed to persist payment URL")

	rows, err := loadPaymentRowsForOrder(context.Background(), h.tdb, orderID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, paymentrepo.PaymentStatusSettlement, rows[0].Status)
	require.Nil(t, rows[0].PaymentURL, "a URL must never be attached to a payment that already left pending")
}

func TestCreatePayment_ConcurrentRequests_ProduceOneActiveIntent(t *testing.T) {
	const gatewayURL = "https://midtrans.example/concurrent"
	gateway := &oneSuccessThenDuplicateSnapGateway{delay: 50 * time.Millisecond, url: gatewayURL}
	h := newPaymentIntentHarness(t, gateway)
	orderID := h.createOrder(t)

	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			recorder, err := h.createPaymentRecorder(orderID, "bank_transfer")
			if err != nil {
				results <- nil
				return
			}
			results <- recorder
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	rows, err := loadPaymentRowsForOrder(context.Background(), h.tdb, orderID)
	require.NoError(t, err)
	require.Len(t, rows, 1, "concurrent requests must converge on ONE payable intent")
	require.Equal(t, paymentrepo.PaymentStatusPending, rows[0].Status)
	require.NotNil(t, rows[0].PaymentURL)
	require.Equal(t, gatewayURL, *rows[0].PaymentURL)

	successes := 0
	var successURLs []string
	for recorder := range results {
		require.NotNil(t, recorder)
		if recorder.Code != http.StatusOK {
			continue
		}
		successes++
		var envelope createPaymentEnvelope
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
		require.True(t, envelope.Success)
		require.NotEmpty(t, envelope.Data.PaymentURL, "a 200 response must carry a usable payment URL")
		require.Equal(t, rows[0].ID.String(), envelope.Data.PaymentID)
		successURLs = append(successURLs, envelope.Data.PaymentURL)
	}
	require.GreaterOrEqual(t, successes, 1)
	for _, url := range successURLs {
		require.Equal(t, gatewayURL, url)
	}
	require.LessOrEqual(t, atomic.LoadInt32(&gateway.calls), int32(2))
}
