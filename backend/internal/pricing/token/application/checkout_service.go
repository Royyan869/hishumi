package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	"github.com/hishumi/backend/pkg/db"
)

// OrderTokenRequest is the Pricing/Promotion-owned checkout command payload.
// It carries only identity/context references; prices are never accepted from
// the caller and are read from the persisted immutable token row.
type OrderTokenRequest struct {
	Token           uuid.UUID
	OrderID         uuid.UUID
	RequesterID     uuid.UUID
	ProductID       uuid.UUID
	SourceType      string
	SourceID        uuid.UUID
	Quantity        int
	AddressID       uuid.UUID
	ShippingSetupID uuid.UUID
}

func validateTokenForOrderRequest(t *pricingtokenentity.PricingToken, req OrderTokenRequest) error {
	quantity := req.Quantity
	if quantity <= 0 {
		quantity = t.Quantity
	}
	if err := t.ValidateForOrder(
		req.RequesterID,
		req.ProductID,
		req.SourceType,
		req.SourceID,
		quantity,
		req.AddressID,
		req.ShippingSetupID,
	); err != nil {
		return err
	}
	if req.SourceType == "auction" {
		if t.AuctionID == nil || *t.AuctionID != req.SourceID {
			return pricingtokenentity.NewValidationError(
				pricingtokenentity.CodeShippingMismatch,
				fmt.Sprintf("pricing token auction mismatch: token=%v auction=%s", t.AuctionID, req.SourceID),
			)
		}
	}
	return nil
}

// ValidateForOrderSnapshot reads and validates the immutable pricing token in
// its own Pricing/Promotion local transaction. It never mutates state.
func (s *PricingTokenService) ValidateForOrderSnapshot(
	ctx context.Context,
	req OrderTokenRequest,
) (*pricingtokenentity.PricingToken, error) {
	if s.transactor == nil {
		return nil, fmt.Errorf("pricing token checkout transaction not configured")
	}
	var token *pricingtokenentity.PricingToken
	err := s.transactor.WithTx(ctx, func(tx db.Tx) error {
		t, err := s.tokenRepo.GetByToken(ctx, tx, req.Token)
		if err != nil {
			if errors.Is(err, pricingtokenentity.ErrTokenNotFound) {
				return pricingtokenentity.NewValidationError(
					pricingtokenentity.CodeTokenNotFound,
					"pricing token not found",
				)
			}
			return fmt.Errorf("failed to fetch pricing token: %w", err)
		}
		if t.IsUsed {
			return pricingtokenentity.NewTokenAlreadyUsedValidationError(t.UsedAt, t.OrderID)
		}
		if err := validateTokenForOrderRequest(t, req); err != nil {
			return err
		}
		token = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return token, nil
}

// ConsumeForOrder is the idempotent Pricing/Promotion checkout command. In one
// local transaction it validates the token under lock, records discount usage,
// marks the token used with the order identity, and writes the outbox event.
// Retrying with the same order identity is a no-op success; another order
// identity is rejected.
func (s *PricingTokenService) ConsumeForOrder(
	ctx context.Context,
	req OrderTokenRequest,
) (*pricingtokenentity.PricingToken, error) {
	if s.transactor == nil {
		return nil, fmt.Errorf("pricing token checkout transaction not configured")
	}
	var token *pricingtokenentity.PricingToken
	err := s.transactor.WithTx(ctx, func(tx db.Tx) error {
		t, err := s.tokenRepo.GetByTokenForUpdate(ctx, tx, req.Token)
		if err != nil {
			if errors.Is(err, pricingtokenentity.ErrTokenNotFound) {
				return pricingtokenentity.NewValidationError(
					pricingtokenentity.CodeTokenNotFound,
					"pricing token not found",
				)
			}
			return fmt.Errorf("failed to fetch pricing token: %w", err)
		}
		if t.IsUsed {
			if t.OrderID != nil && *t.OrderID == req.OrderID {
				token = t
				return nil
			}
			return pricingtokenentity.NewTokenAlreadyUsedValidationError(t.UsedAt, t.OrderID)
		}
		if err := validateTokenForOrderRequest(t, req); err != nil {
			return err
		}
		if t.DiscountID != nil {
			if err := s.discountService.RecordUsage(ctx, tx, *t.DiscountID, t.UserID, req.OrderID); err != nil {
				return fmt.Errorf("failed to record discount usage: %w", err)
			}
		}
		if err := s.tokenRepo.MarkAsUsedTx(ctx, tx, t.ID, req.OrderID); err != nil {
			return fmt.Errorf("failed to mark token as used: %w", err)
		}
		if err := s.appendCheckoutOutbox(ctx, tx, "pricing.token.consumed", t, req.OrderID); err != nil {
			return err
		}
		// Reflect the mutation on the returned snapshot.
		now := time.Now()
		t.IsUsed = true
		t.UsedAt = &now
		t.OrderID = &req.OrderID
		token = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return token, nil
}

// ReleaseForOrder is the idempotent compensation command for a token consumed
// by a checkout that did not materialize an order. It reverses discount usage
// and token consumption in the Pricing domain's local transaction.
func (s *PricingTokenService) ReleaseForOrder(
	ctx context.Context,
	tokenID, orderID uuid.UUID,
) error {
	if s.transactor == nil {
		return fmt.Errorf("pricing token checkout transaction not configured")
	}
	return s.transactor.WithTx(ctx, func(tx db.Tx) error {
		t, err := s.tokenRepo.GetByTokenForUpdate(ctx, tx, tokenID)
		if err != nil {
			if errors.Is(err, pricingtokenentity.ErrTokenNotFound) {
				return nil
			}
			return fmt.Errorf("failed to fetch pricing token for release: %w", err)
		}
		if !t.IsUsed {
			return nil
		}
		if t.OrderID == nil || *t.OrderID != orderID {
			// This intent does not own the token consumption (for example a
			// rejected request raced with another order); never release another
			// order's token.
			return nil
		}
		if t.DiscountID != nil {
			if err := s.discountService.ReleaseUsage(ctx, tx, *t.DiscountID, t.UserID, orderID); err != nil {
				return fmt.Errorf("failed to release discount usage: %w", err)
			}
		}
		if err := s.tokenRepo.MarkAsUnusedTx(ctx, tx, t.ID, orderID); err != nil {
			return fmt.Errorf("failed to release pricing token: %w", err)
		}
		if err := s.appendCheckoutOutbox(ctx, tx, "pricing.token.released", t, orderID); err != nil {
			return err
		}
		return nil
	})
}

func (s *PricingTokenService) appendCheckoutOutbox(
	ctx context.Context,
	tx db.Tx,
	eventType string,
	token *pricingtokenentity.PricingToken,
	orderID uuid.UUID,
) error {
	if s.outboxRepo == nil {
		return fmt.Errorf("pricing checkout outbox not configured")
	}
	payload := map[string]any{
		"pricing_token_id": token.ID.String(),
		"order_id":         orderID.String(),
		"user_id":          token.UserID.String(),
		"source_type":      token.SourceType,
		"source_id":        token.SourceID.String(),
	}
	if token.DiscountID != nil {
		payload["discount_id"] = token.DiscountID.String()
	}
	env := outboxpkg.NewEnvelopeWithKey(eventType, token.ID, payload, orderID.String())
	if err := s.outboxRepo.Append(ctx, tx, env); err != nil {
		return fmt.Errorf("failed to append %s outbox event: %w", eventType, err)
	}
	return nil
}
