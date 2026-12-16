package midtrans

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"go.uber.org/zap"
)

// RefundInquiry is the canonical read-only answer for one merchant refund key.
//
// Found is true only when Midtrans GET Status returns an entry in the
// `refunds` array whose refund_key matches. Per Midtrans documentation, a
// refund attempt that appears in GET Status has already been acknowledged by
// Midtrans and/or the payment provider; an attempt that is absent was not
// acknowledged and may be retried with the same refund_key.
type RefundInquiry struct {
	Found             bool
	RefundKey         string
	ChargeID          string
	Amount            int64
	TransactionStatus string
	BankConfirmedAt   string
}

type refundStatusResponse struct {
	StatusCode        string              `json:"status_code"`
	StatusMessage     string              `json:"status_message"`
	TransactionStatus string              `json:"transaction_status"`
	OrderID           string              `json:"order_id"`
	Refunds           []refundStatusEntry `json:"refunds"`
}

type refundStatusEntry struct {
	RefundChargeID  json.RawMessage `json:"refund_chargeback_id"`
	RefundAmount    string          `json:"refund_amount"`
	RefundKey       string          `json:"refund_key"`
	CreatedAt       string          `json:"created_at"`
	Reason          string          `json:"reason"`
	RefundMethod    string          `json:"refund_method"`
	BankConfirmedAt string          `json:"bank_confirmed_at"`
}

// QueryRefundStatus asks Midtrans for the status of one refund identified by
// its merchant refund_key. It never mutates gateway state. A transport or
// non-200 response returns an error; callers MUST NOT treat that as a
// definitive failure or success. A 404 is a successful "no such transaction"
// answer (Found=false).
func (c *Client) QueryRefundStatus(ctx context.Context, orderID, refundKey string) (*RefundInquiry, error) {
	if !c.cb.allowRequest() {
		c.log.Warn("Midtrans circuit breaker is open - failing fast",
			zap.String("state", c.cb.getState().String()),
		)
		return nil, fmt.Errorf("midtrans circuit breaker is %s - service unavailable", c.cb.getState())
	}

	url := fmt.Sprintf("%s/%s/status", c.getCoreAPIURL(), orderID)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create refund status request: %w", err)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.SetBasicAuth(c.serverKey, "")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		c.cb.onFailure()
		return nil, fmt.Errorf("failed to send refund status request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.cb.onFailure()
		return nil, fmt.Errorf("failed to read refund status response: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		c.cb.onSuccess()
		return &RefundInquiry{Found: false, RefundKey: refundKey}, nil
	}
	if resp.StatusCode != http.StatusOK {
		c.cb.onFailure()
		return nil, &APIError{
			Operation:  "query_refund_status",
			StatusCode: resp.StatusCode,
			Body:       string(body),
		}
	}

	var status refundStatusResponse
	if err := json.Unmarshal(body, &status); err != nil {
		c.cb.onFailure()
		return nil, fmt.Errorf("failed to unmarshal refund status response: %w", err)
	}
	c.cb.onSuccess()

	inquiry := &RefundInquiry{
		Found:             false,
		RefundKey:         refundKey,
		TransactionStatus: status.TransactionStatus,
	}
	for _, entry := range status.Refunds {
		if !strings.EqualFold(strings.TrimSpace(entry.RefundKey), strings.TrimSpace(refundKey)) {
			continue
		}
		inquiry.Found = true
		inquiry.RefundKey = entry.RefundKey
		inquiry.ChargeID = refundChargeIDString(entry.RefundChargeID)
		inquiry.Amount = ParseGrossAmount(entry.RefundAmount)
		inquiry.BankConfirmedAt = entry.BankConfirmedAt
		break
	}
	return inquiry, nil
}

func refundChargeIDString(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	trimmed = strings.Trim(trimmed, `"`)
	return trimmed
}
