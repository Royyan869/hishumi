package application_test

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/pkg/db"
)

type testEvidenceChecker struct {
	ok bool
}

func (c testEvidenceChecker) HasRequiredKYCEvidenceTx(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return c.ok, nil
}

type testNIKGuard struct {
	fingerprint string
	bound       bool
	verifiedAt  *time.Time
}

func (g *testNIKGuard) GetNIKStateTx(context.Context, db.Tx, uuid.UUID) (*entity.NIKState, error) {
	fp := g.fingerprint
	return &entity.NIKState{Fingerprint: &fp, VerifiedAt: g.verifiedAt}, nil
}

func (g *testNIKGuard) BindNIKTx(context.Context, db.Tx, string, uuid.UUID, time.Time) (bool, error) {
	if g.bound {
		now := time.Now()
		g.verifiedAt = &now
	}
	return g.bound, nil
}

func (g *testNIKGuard) MarkNIKVerifiedTx(context.Context, db.Tx, uuid.UUID, time.Time) error {
	return nil
}

func defaultTestNIKGuard() *testNIKGuard {
	return &testNIKGuard{fingerprint: "fingerprint-for-existing-tests", bound: true}
}
