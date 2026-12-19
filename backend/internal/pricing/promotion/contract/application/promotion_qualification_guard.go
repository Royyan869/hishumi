package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
)

// ensureNoPendingQualificationChargesTx prevents finalization from releasing
// an allocation while a durable Qualified Impression charge process is still
// pending. The QVI charge is a committed financial fact of the Promotion
// domain; finalization must let the Finance-local charge settle first.
func (s *PromotionContractService) ensureNoPendingQualificationChargesTx(
	ctx context.Context,
	tx db.Tx,
	contractID uuid.UUID,
) error {
	var pending int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM promotion_qualification_processes
		WHERE contract_id = $1 AND status = 'pending'
	`, contractID).Scan(&pending); err != nil {
		return fmt.Errorf("check pending qualification charge processes: %w", err)
	}
	if pending > 0 {
		return fmt.Errorf("promotion finalization blocked: %d qualification charge process(es) pending for contract %s", pending, contractID)
	}
	return nil
}
