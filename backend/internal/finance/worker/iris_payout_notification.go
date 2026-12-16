package worker

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	midtransPayout "github.com/hishumi/backend/pkg/midtrans"
)

// IrisPayoutNotification is the verified Iris payout notification payload.
// It intentionally has no external_id/id field: Iris correlates by reference_no.
type IrisPayoutNotification struct {
	ReferenceNo  string `json:"reference_no"`
	Amount       string `json:"amount"`
	Status       string `json:"status"`
	UpdatedAt    string `json:"updated_at"`
	ErrorCode    string `json:"error_code"`
	ErrorMessage string `json:"error_message"`
}

// ParseIrisPayoutNotification parses an Iris payout notification.
//
// Unknown statuses are returned as WebhookStatusUnknown and never become
// success/failure. The raw payload is preserved for audit.
func ParseIrisPayoutNotification(payload []byte) (*WebhookCallback, error) {
	var n IrisPayoutNotification
	if err := json.Unmarshal(payload, &n); err != nil {
		return nil, fmt.Errorf("parse Iris payout notification: %w", err)
	}

	n.ReferenceNo = strings.TrimSpace(n.ReferenceNo)
	n.Status = strings.TrimSpace(n.Status)
	if n.ReferenceNo == "" {
		return nil, fmt.Errorf("Iris payout notification missing reference_no")
	}
	if n.Status == "" {
		return nil, fmt.Errorf("Iris payout notification missing status")
	}

	status := webhookStatusFromCanonical(midtransPayout.CanonicalPayoutStatus(n.Status))

	message := strings.TrimSpace(n.ErrorMessage)
	if code := strings.TrimSpace(n.ErrorCode); code != "" {
		if message == "" {
			message = "error_code=" + code
		} else {
			message = "error_code=" + code + ": " + message
		}
	}

	timestamp := time.Now().Unix()
	if n.UpdatedAt != "" {
		if parsed, err := time.Parse(time.RFC3339, n.UpdatedAt); err == nil {
			timestamp = parsed.Unix()
		}
	}

	return &WebhookCallback{
		// Iris has no external_id in the notification; correlation is by
		// reference_no via GatewayReferenceID.
		GatewayReferenceID: n.ReferenceNo,
		Status:             status,
		Message:            message,
		Timestamp:          timestamp,
		RawPayload:         string(payload),
	}, nil
}
