package application

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// allowBlockAuthorityStub is a test-only commerceShared.TxBlockAuthority that
// reports no block. It exists so unit fixtures exercise their own behavior
// (pricing, negotiation binding, recipient contact, snapshots) without
// depending on the relationship authority; real enforcement is proven by
// integration tests against PostgreSQL with the canonical social repository.
type allowBlockAuthorityStub struct{}

func (allowBlockAuthorityStub) AcquireFollowLock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) error {
	return nil
}

func (allowBlockAuthorityStub) ExistsBlock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error) {
	return false, nil
}

func (allowBlockAuthorityStub) GetBlockEpisode(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (*time.Time, bool, error) {
	return nil, false, nil
}
