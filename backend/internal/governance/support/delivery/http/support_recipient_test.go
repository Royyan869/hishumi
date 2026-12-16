package http

import (
	"testing"

	"github.com/google/uuid"
	supportEntity "github.com/hishumi/backend/internal/governance/support/entity"
	"github.com/stretchr/testify/assert"
)

// TASK 4F-3B §3E/§5C: the other-human resolution for owner sends.
// Assigned tickets resolve to the assigned admin; unassigned tickets (and a
// nil ticket) resolve to uuid.Nil — no identity is invented.
func TestSupportRecipientForOwner(t *testing.T) {
	adminID := uuid.New()

	assigned := &supportEntity.Ticket{AssignedAdminID: &adminID}
	assert.Equal(t, adminID, supportRecipientForOwner(assigned))

	unassigned := &supportEntity.Ticket{}
	assert.Equal(t, uuid.Nil, supportRecipientForOwner(unassigned))

	nilUUID := uuid.Nil
	explicitNil := &supportEntity.Ticket{AssignedAdminID: &nilUUID}
	assert.Equal(t, uuid.Nil, supportRecipientForOwner(explicitNil))

	assert.Equal(t, uuid.Nil, supportRecipientForOwner(nil))
}
