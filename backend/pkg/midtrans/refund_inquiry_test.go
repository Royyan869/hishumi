package midtrans

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/hishumi/backend/internal/platform/logger"
	"go.uber.org/zap"
)

type refundStatusTransport struct {
	statusCode int
	body       string
	err        error
	lastURL    string
}

func (t *refundStatusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.lastURL = req.URL.String()
	if t.err != nil {
		return nil, t.err
	}
	return &http.Response{
		StatusCode: t.statusCode,
		Body:       io.NopCloser(bytes.NewReader([]byte(t.body))),
		Header:     make(http.Header),
	}, nil
}

func newRefundInquiryClient(statusCode int, body string) (*Client, *refundStatusTransport) {
	transport := &refundStatusTransport{statusCode: statusCode, body: body}
	client := &Client{
		serverKey:    "test-server-key",
		isProduction: false,
		httpClient:   &http.Client{Transport: transport},
		cb:           newCircuitBreaker(),
		log:          &logger.Logger{Logger: zap.NewNop()},
	}
	return client, transport
}

func TestQueryRefundStatus_FindsMatchingRefundKey(t *testing.T) {
	body := `{
		"status_code": "200",
		"status_message": "Success",
		"transaction_status": "refund",
		"order_id": "ORD-1",
		"refunds": [
			{
				"refund_chargeback_id": 183700,
				"refund_amount": "10000.00",
				"refund_key": "resolution_case_abc",
				"bank_confirmed_at": "2022-08-23 11:16:16"
			},
			{
				"refund_chargeback_id": "183701",
				"refund_amount": "5000.00",
				"refund_key": "other-key"
			}
		]
	}`
	client, transport := newRefundInquiryClient(http.StatusOK, body)

	inquiry, err := client.QueryRefundStatus(context.Background(), "ORD-1", "resolution_case_abc")
	if err != nil {
		t.Fatalf("QueryRefundStatus error: %v", err)
	}
	if !inquiry.Found {
		t.Fatal("expected refund entry to be found")
	}
	if inquiry.ChargeID != "183700" {
		t.Fatalf("charge id = %q, want 183700", inquiry.ChargeID)
	}
	if inquiry.Amount != 10_000 {
		t.Fatalf("amount = %d, want 10000", inquiry.Amount)
	}
	if inquiry.TransactionStatus != "refund" {
		t.Fatalf("transaction status = %q, want refund", inquiry.TransactionStatus)
	}
	if inquiry.BankConfirmedAt == "" {
		t.Fatal("expected bank_confirmed_at to be parsed")
	}
	if transport.lastURL != "https://api.sandbox.midtrans.com/v2/ORD-1/status" {
		t.Fatalf("unexpected inquiry URL: %s", transport.lastURL)
	}
}

func TestQueryRefundStatus_NotFoundWhenKeyAbsent(t *testing.T) {
	body := `{
		"status_code": "200",
		"transaction_status": "settlement",
		"order_id": "ORD-2",
		"refunds": [
			{"refund_chargeback_id": 1, "refund_amount": "1000.00", "refund_key": "different-key"}
		]
	}`
	client, _ := newRefundInquiryClient(http.StatusOK, body)

	inquiry, err := client.QueryRefundStatus(context.Background(), "ORD-2", "wanted-key")
	if err != nil {
		t.Fatalf("QueryRefundStatus error: %v", err)
	}
	if inquiry.Found {
		t.Fatal("expected no matching refund entry")
	}
}

func TestQueryRefundStatus_NotFoundOn404(t *testing.T) {
	client, _ := newRefundInquiryClient(http.StatusNotFound, `{"status_code":"404"}`)

	inquiry, err := client.QueryRefundStatus(context.Background(), "ORD-3", "wanted-key")
	if err != nil {
		t.Fatalf("404 must be a successful not-found answer, got %v", err)
	}
	if inquiry.Found {
		t.Fatal("expected no refund entry on 404")
	}
}

func TestQueryRefundStatus_GatewayErrorIsError(t *testing.T) {
	client, _ := newRefundInquiryClient(http.StatusInternalServerError, `{"status_code":"500"}`)

	if _, err := client.QueryRefundStatus(context.Background(), "ORD-4", "wanted-key"); err == nil {
		t.Fatal("expected gateway error")
	}
}
