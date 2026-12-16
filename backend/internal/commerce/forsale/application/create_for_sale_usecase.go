package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/internal/platform/idempotency/repository"
	"github.com/hishumi/backend/internal/platform/mediastaging"
	"github.com/hishumi/backend/pkg/db"
)

var ErrCreateForSaleIdempotencyConflict = errors.New("idempotency conflict")

// CreateForSaleUseCase owns transactional create orchestration.
type CreateForSaleUseCase struct {
	db              *db.DB
	service         *ForSaleService
	idempotency     *repository.Repository
	failureInjector func(stage string) error
}

func NewCreateForSaleUseCase(database *db.DB, service *ForSaleService, idempotency *repository.Repository) *CreateForSaleUseCase {
	return &CreateForSaleUseCase{db: database, service: service, idempotency: idempotency}
}

// SetFailureInjector configures a test-only failure seam for transaction proof.
func (u *CreateForSaleUseCase) SetFailureInjector(injector func(stage string) error) {
	u.failureInjector = injector
}

type CreateForSaleInput struct {
	SellerID       uuid.UUID
	IdempotencyKey string
	Fingerprint    string
	Command        CreateForSaleCommand
	MediaURLs      []string
}

func (u *CreateForSaleUseCase) Execute(ctx context.Context, input CreateForSaleInput) (*entity.ForSale, error) {
	var result *entity.ForSale
	err := u.db.WithTx(ctx, func(tx db.Tx) error {
		if input.IdempotencyKey != "" {
			if u.idempotency == nil {
				return errors.New("Idempotency repository not configured")
			}
			claimKey := fmt.Sprintf("for_sale.create.%s.%s", input.SellerID.String(), input.IdempotencyKey)
			rec, created, err := u.idempotency.GetOrCreate(ctx, tx, claimKey, "for_sale.create", uuid.New(), input.Fingerprint)
			if err != nil {
				if strings.Contains(err.Error(), "different operation") || strings.Contains(err.Error(), "different payload") {
					return ErrCreateForSaleIdempotencyConflict
				}
				return err
			}
			if err := mediastaging.LockIntent(ctx, tx, input.IdempotencyKey); err != nil {
				return fmt.Errorf("media staging lock failed: %w", err)
			}
			if !created {
				result, err = u.service.GetByID(ctx, tx, rec.EntityID)
				return err
			}
			if err := mediastaging.RequireKeysLive(ctx, tx, input.IdempotencyKey, mediastaging.KeysFromReadURLs(input.MediaURLs, "", "")); err != nil {
				return err
			}
			result, err = u.service.Create(ctx, tx, input.Command)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `UPDATE idempotency_records SET entity_id = $1, user_id = $2 WHERE idempotency_key = $3`, result.ID, input.SellerID, claimKey); err != nil {
				return fmt.Errorf("idempotency entity link failed: %w", err)
			}
			if err = mediastaging.ConsumeIntent(ctx, tx, input.IdempotencyKey); err != nil {
				return fmt.Errorf("media staging consume failed: %w", err)
			}
			if u.failureInjector != nil {
				if err := u.failureInjector("after_entity_link"); err != nil {
					return err
				}
			}
			return nil
		}
		var err error
		result, err = u.service.Create(ctx, tx, input.Command)
		return err
	})
	return result, err
}
