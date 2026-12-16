package application

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/entity"
	"go.uber.org/zap"
)

// PromotionService owns the shared promotion media-validation authority.
//
// External campaign review/funding/lifecycle now lives in the canonical
// PromotionContractService. External Product CRUD/review is removed from the
// runtime; its tables remain a read-only archive.
type PromotionService struct {
	log            *zap.Logger
	mediaValidator *ExternalProductMediaValidator
}

// NewPromotionService creates the promotion media service.
func NewPromotionService() *PromotionService {
	return &PromotionService{log: zap.NewNop()}
}

// SetMediaValidator wires the canonical final-byte media inspector.
// When unset, media validation fails closed.
func (s *PromotionService) SetMediaValidator(v *ExternalProductMediaValidator) {
	s.mediaValidator = v
}

// ValidateExternalProductMedia inspects the exact owned object the caller wants
// to attach. It performs no persistence and no client URL/metadata trust.
func (s *PromotionService) ValidateExternalProductMedia(
	ctx context.Context,
	userID uuid.UUID,
	storageKey string,
	mediaType entity.ExternalProductMediaType,
) (*ValidatedExternalProductMedia, error) {
	if s.mediaValidator == nil {
		return nil, ErrExternalProductMediaValidationUnavailable
	}
	return s.mediaValidator.Validate(ctx, userID, storageKey, mediaType)
}
