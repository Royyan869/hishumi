package application

import (
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/refund/entity"
)

// ResolutionRefundInput is the execution contract from the Resolution Case
// authority. The refund row is created only after a final business decision.
type ResolutionRefundInput struct {
	OrderID        uuid.UUID
	BuyerID        uuid.UUID
	SellerID       uuid.UUID
	ReviewerID     uuid.UUID
	ProductAmount  int64
	ShippingAmount int64
	PD             int64
	S              int64
	C              int64
	Reason         entity.RefundReason
	Description    *string
	IdempotencyKey string
}

// ResolutionRefundOutcome is the verified settlement outcome returned to the
// Resolution Case authority. Unknown means the gateway could not be consulted
// or returned a non-final answer: it is NOT failure and NOT success.
type ResolutionRefundOutcome string

const (
	ResolutionRefundSucceeded ResolutionRefundOutcome = "succeeded"
	ResolutionRefundPending   ResolutionRefundOutcome = "pending"
	ResolutionRefundFailed    ResolutionRefundOutcome = "failed"
	ResolutionRefundUnknown   ResolutionRefundOutcome = "unknown"
)

// ResolutionRefundResult is the only settlement result the Resolution Case
// authority may use to close or fail a case.
type ResolutionRefundResult struct {
	RefundID      uuid.UUID
	GatewayStatus entity.GatewayRefundStatus
	Outcome       ResolutionRefundOutcome
}
