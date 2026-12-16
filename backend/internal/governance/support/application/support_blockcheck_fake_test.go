package application

import (
	"context"

	"github.com/google/uuid"
)

// Shared block-check fakes for support service tests.
//
// allowAllBlockChecker reports no block for any pair (existing behavior
// baseline). denyAllBlockChecker reports a block for any pair (denial
// paths). recordBlockChecker captures the pair it was asked about.
type allowAllBlockChecker struct{}

func (allowAllBlockChecker) ExistsBlock(context.Context, interface{}, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

func (allowAllBlockChecker) AcquireFollowLock(context.Context, interface{}, uuid.UUID, uuid.UUID) error {
	return nil
}

type denyAllBlockChecker struct{}

func (denyAllBlockChecker) ExistsBlock(context.Context, interface{}, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

func (denyAllBlockChecker) AcquireFollowLock(context.Context, interface{}, uuid.UUID, uuid.UUID) error {
	return nil
}
