package application

import (
	"errors"
	"fmt"

	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/jackc/pgx/v5"
)

func validateShareTargetType(targetType entity.ShareTargetType) error {
	if !targetType.IsValid() {
		return fmt.Errorf("invalid share target type: %s", targetType)
	}
	return nil
}

// ShareTargetNotFoundError is the typed contract for a share target that
// does not exist. HTTP delivery maps it to a 400 instead of leaking a 500.
type ShareTargetNotFoundError struct {
	TargetKind string
	TargetID   string
}

func (e *ShareTargetNotFoundError) Error() string {
	return fmt.Sprintf("%s not found: %s", e.TargetKind, e.TargetID)
}

func shareTargetNotFoundError(targetKind, targetID string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return &ShareTargetNotFoundError{TargetKind: targetKind, TargetID: targetID}
	}
	return fmt.Errorf("failed to validate %s: %w", targetKind, err)
}

func shareTargetDeletedError(targetKind, targetID string) error {
	return fmt.Errorf("cannot share deleted %s: %s", targetKind, targetID)
}

func shareTargetStatusError(targetKind, status, targetID string) error {
	return fmt.Errorf("cannot share %s in status %q: %s", targetKind, status, targetID)
}
