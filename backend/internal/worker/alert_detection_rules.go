package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	alertentity "github.com/hishumi/backend/internal/platform/alert/entity"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// Constants for detection thresholds
const (
	// PaymentFailureSpikeThreshold is the number of payment failures in a window to trigger an alert
	PaymentFailureSpikeThreshold = 10
	// PaymentFailureSpikeWindowMinutes is the time window to check for payment failures
	PaymentFailureSpikeWindowMinutes = 15

	// PaymentStuckThresholdMinutes is how long a payment can be pending before alerting
	PaymentStuckThresholdMinutes = 30

	// SellerRiskResolutionThreshold is the number of active resolution cases to flag a seller as risky
	SellerRiskResolutionThreshold = 3
	// SellerRiskResolutionWindowHours is the time window to check for seller resolution cases
	SellerRiskResolutionWindowHours = 24

	// WithdrawalAnomalyThreshold is the amount threshold for suspicious withdrawals, in Rupiah
	WithdrawalAnomalyThreshold = 1000000 // Rp1,000,000
	// WithdrawalAnomalyWindowHours is the time window to check for withdrawal anomalies
	WithdrawalAnomalyWindowHours = 1
)

// PaymentFailureSpikeRule detects sudden increases in payment failures.
type PaymentFailureSpikeRule struct {
	db  db.Transactor
	log *zap.Logger
}

// NewPaymentFailureSpikeRule creates a new payment failure spike rule.
func NewPaymentFailureSpikeRule(db db.Transactor, log *zap.Logger) *PaymentFailureSpikeRule {
	return &PaymentFailureSpikeRule{db: db, log: log}
}

func (r *PaymentFailureSpikeRule) Name() string {
	return "payment_failure_spike"
}

func (r *PaymentFailureSpikeRule) Detect(ctx context.Context, tx db.Tx) (bool, *AnomalyFinding, error) {
	windowStart := time.Now().Add(-time.Duration(PaymentFailureSpikeWindowMinutes) * time.Minute)

	var failureCount int
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM audit_events
		WHERE event_type = $1
		AND created_at >= $2
	`, "payment.failed", windowStart).Scan(&failureCount)

	if err != nil {
		return false, nil, fmt.Errorf("query payment failures: %w", err)
	}

	if failureCount >= PaymentFailureSpikeThreshold {
		groupKey := fmt.Sprintf("payment_failure_spike:%d", PaymentFailureSpikeWindowMinutes)

		metadata := alertentity.AlertMetadata{
			"failure_count":  failureCount,
			"window_minutes": PaymentFailureSpikeWindowMinutes,
			"threshold":      PaymentFailureSpikeThreshold,
			"detected_at":    time.Now(),
		}

		severity := alertentity.SeverityMedium
		if failureCount > PaymentFailureSpikeThreshold*2 {
			severity = alertentity.SeverityHigh
		}
		if failureCount > PaymentFailureSpikeThreshold*5 {
			severity = alertentity.SeverityCritical
		}

		return true, &AnomalyFinding{
			AlertType:  alertentity.AlertTypePaymentFailureSpike,
			Severity:   severity,
			EntityType: "system",
			EntityID:   uuid.Nil,
			Message: fmt.Sprintf("Payment failure spike detected: %d failures in %d minutes (threshold: %d)",
				failureCount, PaymentFailureSpikeWindowMinutes, PaymentFailureSpikeThreshold),
			Metadata: metadata,
			GroupKey: &groupKey,
		}, nil
	}

	return false, nil, nil
}

// PaymentStuckRule detects payments stuck in pending state.
type PaymentStuckRule struct {
	db  db.Transactor
	log *zap.Logger
}

// NewPaymentStuckRule creates a new payment stuck rule.
func NewPaymentStuckRule(db db.Transactor, log *zap.Logger) *PaymentStuckRule {
	return &PaymentStuckRule{db: db, log: log}
}

func (r *PaymentStuckRule) Name() string {
	return "payment_stuck"
}

func (r *PaymentStuckRule) Detect(ctx context.Context, tx db.Tx) (bool, *AnomalyFinding, error) {
	stuckThreshold := time.Now().Add(-time.Duration(PaymentStuckThresholdMinutes) * time.Minute)

	// Check for stuck payments
	rows, err := tx.Query(ctx, `
		SELECT p.id, p.created_at
		FROM payments p
		WHERE p.status = 'pending'
		AND p.created_at < $1
		ORDER BY p.created_at ASC
		LIMIT 10
	`, stuckThreshold)

	if err != nil {
		return false, nil, fmt.Errorf("query stuck payments: %w", err)
	}
	defer rows.Close()

	var stuckPayments []struct {
		ID        uuid.UUID
		CreatedAt time.Time
	}

	for rows.Next() {
		var p struct {
			ID        uuid.UUID
			CreatedAt time.Time
		}
		if err := rows.Scan(&p.ID, &p.CreatedAt); err != nil {
			continue
		}
		stuckPayments = append(stuckPayments, p)
	}

	if len(stuckPayments) > 0 {
		groupKey := fmt.Sprintf("payment_stuck:%d", PaymentStuckThresholdMinutes)

		metadata := alertentity.AlertMetadata{
			"stuck_count":            len(stuckPayments),
			"threshold_minutes":      PaymentStuckThresholdMinutes,
			"sample_payment_ids":     getPaymentIDs(stuckPayments),
			"oldest_payment_minutes": int(time.Since(stuckPayments[0].CreatedAt).Minutes()),
			"detected_at":            time.Now(),
		}

		return true, &AnomalyFinding{
			AlertType:  alertentity.AlertTypePaymentStuck,
			Severity:   alertentity.SeverityHigh,
			EntityType: "payment",
			EntityID:   stuckPayments[0].ID,
			Message: fmt.Sprintf("%d payments stuck in pending state for > %d minutes",
				len(stuckPayments), PaymentStuckThresholdMinutes),
			Metadata: metadata,
			GroupKey: &groupKey,
		}, nil
	}

	return false, nil, nil
}

func getPaymentIds(payments []struct {
	ID        uuid.UUID
	CreatedAt time.Time
}) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(payments))
	for _, p := range payments {
		ids = append(ids, p.ID)
	}
	return ids
}

// SellerRiskRule detects sellers with high risk metrics.
type SellerRiskRule struct {
	db  db.Transactor
	log *zap.Logger
}

// NewSellerRiskRule creates a new seller risk rule.
func NewSellerRiskRule(db db.Transactor, log *zap.Logger) *SellerRiskRule {
	return &SellerRiskRule{db: db, log: log}
}

func (r *SellerRiskRule) Name() string {
	return "seller_risk"
}

func (r *SellerRiskRule) Detect(ctx context.Context, tx db.Tx) (bool, *AnomalyFinding, error) {
	// Dispute domain purged: the disputes table no longer exists. The
	// canonical order-problem authority is resolution_cases (active =
	// closed_at IS NULL). Flag sellers with repeated ACTIVE resolution
	// cases in the window.
	windowStart := time.Now().Add(-time.Duration(SellerRiskResolutionWindowHours) * time.Hour)

	// Find sellers with high active resolution-case count
	rows, err := tx.Query(ctx, `
		SELECT rc.seller_id, COUNT(rc.id) as case_count
		FROM resolution_cases rc
		WHERE rc.opened_at >= $1
		GROUP BY rc.seller_id
		HAVING COUNT(rc.id) >= $2
		ORDER BY case_count DESC
		LIMIT 5
	`, windowStart, SellerRiskResolutionThreshold)

	if err != nil {
		return false, nil, fmt.Errorf("query seller resolution cases: %w", err)
	}
	defer rows.Close()

	type sellerRisk struct {
		SellerID  uuid.UUID
		CaseCount int
	}

	var riskySellers []sellerRisk
	for rows.Next() {
		var sr sellerRisk
		if err := rows.Scan(&sr.SellerID, &sr.CaseCount); err != nil {
			continue
		}
		riskySellers = append(riskySellers, sr)
	}

	if len(riskySellers) > 0 {
		// Alert for the highest risk seller
		seller := riskySellers[0]
		groupKey := fmt.Sprintf("seller_risk:%s", seller.SellerID.String())

		metadata := alertentity.AlertMetadata{
			"seller_id":         seller.SellerID.String(),
			"case_count":        seller.CaseCount,
			"window_hours":      SellerRiskResolutionWindowHours,
			"threshold":         SellerRiskResolutionThreshold,
			"all_risky_sellers": riskySellers,
			"detected_at":       time.Now(),
		}

		return true, &AnomalyFinding{
			AlertType:  alertentity.AlertTypeSellerRisk,
			Severity:   alertentity.SeverityHigh,
			EntityType: "seller",
			EntityID:   seller.SellerID,
			Message: fmt.Sprintf("Seller risk detected: %d resolution cases in %d hours (threshold: %d)",
				seller.CaseCount, SellerRiskResolutionWindowHours, SellerRiskResolutionThreshold),
			Metadata: metadata,
			GroupKey: &groupKey,
		}, nil
	}

	return false, nil, nil
}

// WithdrawalAnomalyRule detects suspicious withdrawal patterns.
type WithdrawalAnomalyRule struct {
	db  db.Transactor
	log *zap.Logger
}

// NewWithdrawalAnomalyRule creates a new withdrawal anomaly rule.
func NewWithdrawalAnomalyRule(db db.Transactor, log *zap.Logger) *WithdrawalAnomalyRule {
	return &WithdrawalAnomalyRule{db: db, log: log}
}

func (r *WithdrawalAnomalyRule) Name() string {
	return "withdrawal_anomaly"
}

func (r *WithdrawalAnomalyRule) Detect(ctx context.Context, tx db.Tx) (bool, *AnomalyFinding, error) {
	windowStart := time.Now().Add(-time.Duration(WithdrawalAnomalyWindowHours) * time.Hour)

	// Find unusual withdrawal patterns by tracing the current ledger authority:
	// ledger_transactions.reference_type -> ledger_entries.account_id -> financial_accounts.user_id.
	//
	// We aggregate per user because the alert entity and consumers are user-level.
	// Only withdrawal_request transactions on the user-owned SELLER_PAYABLE account
	// are counted, which excludes system accounts and reversal/restore entries.
	rows, err := tx.Query(ctx, `
		WITH withdrawal_rows AS (
			SELECT DISTINCT
				lt.id AS transaction_id,
				fa.user_id,
				le.amount
			FROM ledger_transactions lt
			JOIN ledger_entries le ON le.transaction_id = lt.id
			JOIN financial_accounts fa ON fa.id = le.account_id
			WHERE lt.reference_type = $1
			  AND lt.created_at >= $2
			  AND fa.account_type = $3
			  AND fa.user_id IS NOT NULL
			  AND le.entry_type = 'credit'
		)
		SELECT user_id, COUNT(*) AS withdrawal_count, COALESCE(SUM(amount), 0) AS total_amount
		FROM withdrawal_rows
		GROUP BY user_id
		HAVING COALESCE(SUM(amount), 0) >= $4
		ORDER BY total_amount DESC
		LIMIT 5
	`, "withdrawal_request", windowStart.Unix(), finance.AccountSellerPayable, WithdrawalAnomalyThreshold)

	if err != nil {
		return false, nil, fmt.Errorf("query withdrawals: %w", err)
	}
	defer rows.Close()

	type withdrawalAnomaly struct {
		UserID          uuid.UUID
		WithdrawalCount int
		TotalAmount     int64
	}

	var anomalies []withdrawalAnomaly
	for rows.Next() {
		var wa withdrawalAnomaly
		if err := rows.Scan(&wa.UserID, &wa.WithdrawalCount, &wa.TotalAmount); err != nil {
			continue
		}
		anomalies = append(anomalies, wa)
	}

	if len(anomalies) > 0 {
		anomaly := anomalies[0]
		groupKey := fmt.Sprintf("withdrawal_anomaly:%s", anomaly.UserID.String())

		absAmount := anomaly.TotalAmount
		if absAmount < 0 {
			absAmount = -absAmount
		}

		metadata := alertentity.AlertMetadata{
			"user_id":          anomaly.UserID.String(),
			"account_type":     finance.AccountSellerPayable,
			"reference_type":   "withdrawal_request",
			"withdrawal_count": anomaly.WithdrawalCount,
			"total_amount":     absAmount,
			"window_hours":     WithdrawalAnomalyWindowHours,
			"threshold":        WithdrawalAnomalyThreshold,
			"all_anomalies":    anomalies,
			"detected_at":      time.Now(),
		}

		return true, &AnomalyFinding{
			AlertType:  alertentity.AlertTypeWithdrawalAnomaly,
			Severity:   alertentity.SeverityHigh,
			EntityType: "user",
			EntityID:   anomaly.UserID,
			Message: fmt.Sprintf("Withdrawal anomaly detected: %d withdrawals totaling Rp%d in %d hours",
				anomaly.WithdrawalCount, absAmount, WithdrawalAnomalyWindowHours),
			Metadata: metadata,
			GroupKey: &groupKey,
		}, nil
	}

	return false, nil, nil
}

// getPaymentIDs extracts payment IDs from stuck payments slice.
func getPaymentIDs(payments []struct {
	ID        uuid.UUID
	CreatedAt time.Time
}) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(payments))
	for _, p := range payments {
		ids = append(ids, p.ID)
	}
	return ids
}
