package response

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/stretchr/testify/assert"
)

// One stable, machine-readable semantic for Buy and Bid.
func TestMapErrorToResponse_KYCRequired(t *testing.T) {
	mapping := MapErrorToResponse(fmt.Errorf("wrapped: %w", verificationEntity.ErrKYCRequired))
	assert.Equal(t, http.StatusForbidden, mapping.StatusCode)
	assert.Equal(t, "KYC_REQUIRED", mapping.Code)
	assert.NotEmpty(t, mapping.Message)
}

func TestMapErrorToResponse_KYCRequiredDoesNotLeakLifecycle(t *testing.T) {
	mapping := MapErrorToResponse(verificationEntity.ErrKYCRequired)
	for _, forbidden := range []string{
		"pending_review", "rejected", "suspended", "revoked",
		"under_investigation", "not_submitted", "national_id", "nik",
	} {
		assert.NotContains(t, mapping.Message, forbidden)
	}
}

// The sentinel must not be mistaken for any other error family.
func TestMapErrorToResponse_OrdinaryErrorIsNotKYCRequired(t *testing.T) {
	mapping := MapErrorToResponse(errors.New("database unavailable"))
	assert.NotEqual(t, "KYC_REQUIRED", mapping.Code)
}
