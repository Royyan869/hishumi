package application

import (
	"context"
	"encoding/base64"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/nikcrypto"
	"github.com/hishumi/backend/pkg/db"
)

func testNIKCipher(t *testing.T) *nikcrypto.Cipher {
	t.Helper()
	enc := make([]byte, 32)
	fp := make([]byte, 32)
	for i := range enc {
		enc[i] = byte(i + 1)
		fp[i] = byte(i + 101)
	}
	c, err := nikcrypto.New(
		base64.StdEncoding.EncodeToString(enc),
		base64.StdEncoding.EncodeToString(fp),
	)
	if err != nil {
		t.Fatalf("test NIK cipher: %v", err)
	}
	return c
}

type alwaysEvidence struct{}

func (alwaysEvidence) HasRequiredKYCEvidenceTx(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return true, nil
}

type stubNIKSubmitGuard struct {
	bound bool
	calls int
}

func (s *stubNIKSubmitGuard) IsNIKBoundToOtherUserTx(context.Context, db.Tx, string, uuid.UUID) (bool, error) {
	s.calls++
	return s.bound, nil
}

type stubNIKApproval struct {
	fingerprint string
	bound       bool
	verifiedAt  *time.Time
}

func (s *stubNIKApproval) GetNIKStateTx(context.Context, db.Tx, uuid.UUID) (*entity.NIKState, error) {
	fp := s.fingerprint
	return &entity.NIKState{Fingerprint: &fp, VerifiedAt: s.verifiedAt}, nil
}

func (s *stubNIKApproval) BindNIKTx(context.Context, db.Tx, string, uuid.UUID, time.Time) (bool, error) {
	if s.bound {
		s.verifiedAt = timePtr(time.Now())
	}
	return s.bound, nil
}

func (s *stubNIKApproval) MarkNIKVerifiedTx(context.Context, db.Tx, uuid.UUID, time.Time) error {
	return nil
}

func timePtr(t time.Time) *time.Time { return &t }
