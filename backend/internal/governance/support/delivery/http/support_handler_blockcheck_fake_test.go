package http

import (
	"context"

	"github.com/google/uuid"
)

// allowAllBlockChecker is the permissive BlockChecker for handler tests that
// exercise non-block behavior: no pair is ever reported blocked, and the
// pair lock is a no-op. Tests that prove denial use a denying fake instead.
type allowAllBlockChecker struct{}

func (allowAllBlockChecker) ExistsBlock(context.Context, interface{}, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

func (allowAllBlockChecker) AcquireFollowLock(context.Context, interface{}, uuid.UUID, uuid.UUID) error {
	return nil
}
