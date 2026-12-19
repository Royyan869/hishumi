package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	platformEvents "github.com/hishumi/backend/internal/platform/events"
	outboxPkg "github.com/hishumi/backend/internal/platform/outbox"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// AuctionCheckoutRequest is the Auction-owned checkout command payload. The
// authoritative price is supplied by the Pricing domain's persisted token
// snapshot; Auction never reads Pricing tables.
type AuctionCheckoutRequest struct {
	OrderID                uuid.UUID
	AuctionID              uuid.UUID
	ProductID              uuid.UUID
	BuyerID                uuid.UUID
	AuthoritativeUnitPrice int64
	PaymentMethodCode      *string
}

// AuctionCheckoutBinding is the authoritative fact returned by the Auction
// domain for order construction. Settlement type and price are derived from
// the locked auction, never from caller input.
type AuctionCheckoutBinding struct {
	OrderID                uuid.UUID
	AuctionID              uuid.UUID
	ProductID              uuid.UUID
	BuyerID                uuid.UUID
	SellerID               uuid.UUID
	SettlementType         string
	EffectivePrice         int64
	ShippingResolvedAt     *time.Time
	WinningBidRecordedAt   *time.Time
	WinningBidProofPresent bool
}

type auctionCheckoutPreviousState struct {
	Status               string     `json:"status"`
	SettlementMethod     string     `json:"settlement_method"`
	CurrentWinnerID      *uuid.UUID `json:"current_winner_id"`
	ShippingResolvedAt   *time.Time `json:"shipping_resolved_at"`
	SellerActionRequired bool       `json:"seller_action_required"`
	SellerQuoteProvided  bool       `json:"seller_quote_provided"`
}

// SetTransactor wires the Auction-owned local transaction runner. Checkout
// commands fail closed while unwired.
func (s *AuctionService) SetTransactor(tx db.Transactor) {
	s.transactor = tx
}

func (s *AuctionService) previewOrBindAuctionCheckoutTx(
	ctx context.Context,
	tx db.Tx,
	req AuctionCheckoutRequest,
	requireUnbound bool,
) (*auctionEntity.Auction, *AuctionCheckoutBinding, *auctionCheckoutPreviousState, error) {
	if s.productRepo == nil {
		return nil, nil, nil, fmt.Errorf("auction product repository not configured")
	}
	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, req.AuctionID)
	if err != nil {
		if errors.Is(err, auctionEntity.ErrAuctionNotFound) {
			return nil, nil, nil, fmt.Errorf("auction not found: %s", req.AuctionID)
		}
		return nil, nil, nil, fmt.Errorf("failed to lock auction for settlement obligation: %w", err)
	}
	if auction == nil {
		return nil, nil, nil, fmt.Errorf("auction not found: %s", req.AuctionID)
	}
	if auction.OrderID != nil && *auction.OrderID != req.OrderID {
		return nil, nil, nil, fmt.Errorf("%w: order_id=%s", auctionEntity.ErrAlreadySettled, *auction.OrderID)
	}
	if requireUnbound && auction.OrderID != nil {
		return nil, nil, nil, fmt.Errorf("%w: order_id=%s", auctionEntity.ErrAlreadySettled, *auction.OrderID)
	}
	product, err := s.productRepo.GetByID(ctx, tx, req.ProductID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to load auction product: %w", err)
	}
	if product == nil {
		return nil, nil, nil, fmt.Errorf("auction product not found: %s", req.ProductID)
	}
	if auction.ID != req.AuctionID || auction.ProductID != product.ID || auction.ProductID != req.ProductID || auction.SellerID != product.SellerID {
		return nil, nil, nil, fmt.Errorf("auction product or seller mismatch: auction_id=%s input_auction=%s auction_product=%s product=%s auction_seller=%s product_seller=%s",
			auction.ID, req.AuctionID, auction.ProductID, product.ID, auction.SellerID, product.SellerID)
	}

	binding := &AuctionCheckoutBinding{
		OrderID:            req.OrderID,
		AuctionID:          auction.ID,
		ProductID:          product.ID,
		BuyerID:            req.BuyerID,
		SellerID:           auction.SellerID,
		ShippingResolvedAt: auction.ShippingResolvedAt,
	}
	prev := &auctionCheckoutPreviousState{
		Status:               string(auction.Status),
		SettlementMethod:     string(auction.SettlementMethod),
		CurrentWinnerID:      auction.CurrentWinnerID,
		ShippingResolvedAt:   auction.ShippingResolvedAt,
		SellerActionRequired: auction.SellerActionRequired,
		SellerQuoteProvided:  auction.SellerQuoteProvided,
	}

	// Idempotent replay of a binding already owned by this order id.
	if auction.OrderID != nil && *auction.OrderID == req.OrderID {
		method := auction.SettlementMethod
		switch method {
		case auctionEntity.SettlementMethodBuyNow:
			if auction.BuyNowPrice == nil {
				return nil, nil, nil, fmt.Errorf("auction buy-now price missing: auction_id=%s", auction.ID)
			}
			binding.SettlementType = string(orderEntity.AuctionSettlementBuyNow)
			binding.EffectivePrice = *auction.BuyNowPrice
		case auctionEntity.SettlementMethodBidWin:
			if auction.WinningBid() == nil {
				return nil, nil, nil, fmt.Errorf("auction has no winning bid amount: auction_id=%s", auction.ID)
			}
			if s.bidRepo == nil {
				return nil, nil, nil, fmt.Errorf("winning bid authority not configured; refusing bid-win checkout")
			}
			bid, err := s.bidRepo.GetUserLastBidForAuction(ctx, tx, req.BuyerID, auction.ID)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("resolve winning bid proof failed: %w", err)
			}
			if bid == nil {
				return nil, nil, nil, fmt.Errorf("winning bid proof missing: auction_id=%s bidder=%s", auction.ID, req.BuyerID)
			}
			if bid.AuctionID != auction.ID || bid.BidderID != req.BuyerID || bid.Amount != *auction.WinningBid() {
				return nil, nil, nil, fmt.Errorf("winning bid proof mismatch: auction_id=%s bidder=%s amount=%d expected=%d",
					auction.ID, req.BuyerID, bid.Amount, *auction.WinningBid())
			}
			binding.SettlementType = string(orderEntity.AuctionSettlementBidWin)
			binding.EffectivePrice = *auction.WinningBid()
			binding.WinningBidRecordedAt = bid.RecordedAt
			binding.WinningBidProofPresent = true
			binding.ShippingResolvedAt = auction.ShippingResolvedAt
		default:
			return nil, nil, nil, fmt.Errorf("auction is not available for checkout: status=%s", auction.Status)
		}
		if req.AuthoritativeUnitPrice != binding.EffectivePrice {
			return nil, nil, nil, fmt.Errorf("auction price mismatch: pricing_token=%d auction=%d", req.AuthoritativeUnitPrice, binding.EffectivePrice)
		}
		return auction, binding, prev, nil
	}

	mutate := true

	switch {
	case auction.Status == auctionEntity.StatusEnded || auction.Status == auctionEntity.StatusWaitingSettlement:
		if auction.SettlementMethod != auctionEntity.SettlementMethodBidWin {
			return nil, nil, nil, fmt.Errorf("auction settlement method mismatch: auction_id=%s method=%q", auction.ID, auction.SettlementMethod)
		}
		if !auction.HasWinner() || auction.WinnerID() == nil || *auction.WinnerID() != req.BuyerID {
			return nil, nil, nil, auctionEntity.ErrNotWinner
		}
		if req.PaymentMethodCode != nil && *req.PaymentMethodCode != "" {
			return nil, nil, nil, fmt.Errorf("payment_method_code must be omitted for auction bid-win orders")
		}
		winningBid := auction.WinningBid()
		if winningBid == nil {
			return nil, nil, nil, fmt.Errorf("auction has no winning bid amount: auction_id=%s", auction.ID)
		}
		if s.bidRepo == nil {
			return nil, nil, nil, fmt.Errorf("winning bid authority not configured; refusing bid-win checkout")
		}
		bid, err := s.bidRepo.GetUserLastBidForAuction(ctx, tx, req.BuyerID, auction.ID)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("resolve winning bid proof failed: %w", err)
		}
		if bid == nil {
			return nil, nil, nil, fmt.Errorf("winning bid proof missing: auction_id=%s bidder=%s", auction.ID, req.BuyerID)
		}
		if bid.AuctionID != auction.ID || bid.BidderID != req.BuyerID || bid.Amount != *winningBid {
			return nil, nil, nil, fmt.Errorf("winning bid proof mismatch: auction_id=%s bidder=%s amount=%d expected=%d",
				auction.ID, req.BuyerID, bid.Amount, *winningBid)
		}
		if auction.SettlementDeadlinePassed(time.Now()) {
			return nil, nil, nil, auctionEntity.ErrSettlementDeadlinePassed
		}
		if req.AuthoritativeUnitPrice != *winningBid {
			return nil, nil, nil, fmt.Errorf("auction price mismatch: pricing_token=%d auction=%d", req.AuthoritativeUnitPrice, *winningBid)
		}
		binding.SettlementType = string(orderEntity.AuctionSettlementBidWin)
		binding.EffectivePrice = *winningBid
		binding.WinningBidRecordedAt = bid.RecordedAt
		binding.WinningBidProofPresent = true
		if mutate && auction.OrderID == nil {
			if auction.ShippingResolvedAt == nil {
				if err := auction.ResolveShipping(time.Now()); err != nil {
					return nil, nil, nil, fmt.Errorf("shipping resolution failed: %w", err)
				}
			}
			binding.ShippingResolvedAt = auction.ShippingResolvedAt
		}
	case auction.Status == auctionEntity.StatusActive && auction.BuyNowPrice != nil:
		if req.PaymentMethodCode == nil || *req.PaymentMethodCode == "" {
			return nil, nil, nil, fmt.Errorf("payment_method_code is required for auction buy-now orders")
		}
		if req.AuthoritativeUnitPrice != *auction.BuyNowPrice {
			return nil, nil, nil, fmt.Errorf("auction price mismatch: pricing_token=%d auction=%d", req.AuthoritativeUnitPrice, *auction.BuyNowPrice)
		}
		binding.SettlementType = string(orderEntity.AuctionSettlementBuyNow)
		binding.EffectivePrice = *auction.BuyNowPrice
		if mutate && auction.OrderID == nil {
			if err := auction.BeginBuyNowCommitment(); err != nil {
				return nil, nil, nil, fmt.Errorf("auction buy-now commitment failed: %w", err)
			}
		}
	default:
		return nil, nil, nil, fmt.Errorf("auction is not available for checkout: status=%s", auction.Status)
	}
	return auction, binding, prev, nil
}

// PreviewOrderCheckout validates the auction obligation without mutating the
// auction. It runs in its own Auction local transaction.
func (s *AuctionService) PreviewOrderCheckout(
	ctx context.Context,
	req AuctionCheckoutRequest,
) (*AuctionCheckoutBinding, error) {
	if s.transactor == nil {
		return nil, fmt.Errorf("auction checkout transaction not configured")
	}
	var out *AuctionCheckoutBinding
	err := s.transactor.WithTx(ctx, func(tx db.Tx) error {
		_, binding, _, err := s.previewOrBindAuctionCheckoutTx(ctx, tx, req, true)
		if err != nil {
			return err
		}
		out = binding
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// BindOrderForCheckout reserves the auction for the pre-generated order id in
// the Auction domain's local transaction. It snapshots the prior auction state
// so a failed checkout can be compensated without fabricating another run.
// The outbox event is emitted only after the order transaction confirms.
func (s *AuctionService) BindOrderForCheckout(
	ctx context.Context,
	req AuctionCheckoutRequest,
) (*AuctionCheckoutBinding, error) {
	if s.transactor == nil {
		return nil, fmt.Errorf("auction checkout transaction not configured")
	}
	var out *AuctionCheckoutBinding
	err := s.transactor.WithTx(ctx, func(tx db.Tx) error {
		auction, binding, prev, err := s.previewOrBindAuctionCheckoutTx(ctx, tx, req, false)
		if err != nil {
			return err
		}
		// Idempotent replay: binding row already written by the first call.
		if auction.OrderID != nil && *auction.OrderID == req.OrderID {
			var existing AuctionCheckoutBinding
			err := tx.QueryRow(ctx, `
				SELECT order_id, auction_id, buyer_id, seller_id, effective_price, settlement_type
				FROM auction_checkout_bindings WHERE order_id = $1
			`, req.OrderID).Scan(
				&existing.OrderID, &existing.AuctionID, &existing.BuyerID,
				&existing.SellerID, &existing.EffectivePrice, &existing.SettlementType,
			)
			if err == nil {
				binding.SellerID = existing.SellerID
				binding.SettlementType = existing.SettlementType
				binding.EffectivePrice = existing.EffectivePrice
			}
			out = binding
			return nil
		}
		prevBytes, err := json.Marshal(prev)
		if err != nil {
			return fmt.Errorf("marshal auction checkout previous state: %w", err)
		}
		auction.OrderID = &req.OrderID
		if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
			return fmt.Errorf("failed to persist auction settlement: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO auction_checkout_bindings
				(order_id, auction_id, buyer_id, seller_id, effective_price, settlement_type, previous_state)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, req.OrderID, req.AuctionID, req.BuyerID, binding.SellerID, binding.EffectivePrice, binding.SettlementType, prevBytes); err != nil {
			return fmt.Errorf("failed to persist auction checkout binding: %w", err)
		}
		out = binding
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ConfirmOrderCheckout emits the canonical auction.order.created event in the
// Auction domain's transaction after the Order domain has committed. It is
// idempotent (binding row + outbox idempotency key).
func (s *AuctionService) ConfirmOrderCheckout(ctx context.Context, orderID uuid.UUID) error {
	if s.transactor == nil {
		return fmt.Errorf("auction checkout transaction not configured")
	}
	return s.transactor.WithTx(ctx, func(tx db.Tx) error {
		var (
			auctionID  uuid.UUID
			buyerID    uuid.UUID
			sellerID   uuid.UUID
			effective  int64
			settlement string
			confirmed  bool
		)
		err := tx.QueryRow(ctx, `
			SELECT auction_id, buyer_id, seller_id, effective_price, settlement_type, confirmed
			FROM auction_checkout_bindings
			WHERE order_id = $1
			FOR UPDATE
		`, orderID).Scan(&auctionID, &buyerID, &sellerID, &effective, &settlement, &confirmed)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				// No binding means this was not an auction checkout, or it was
				// already released; nothing to confirm.
				return nil
			}
			return fmt.Errorf("load auction checkout binding failed: %w", err)
		}
		if s.outboxRepo == nil {
			return fmt.Errorf("auction outbox not configured")
		}
		payload := map[string]any{
			"order_id":    orderID.String(),
			"buyer_id":    buyerID.String(),
			"seller_id":   sellerID.String(),
			"auction_id":  auctionID.String(),
			"winning_bid": effective,
		}
		payloadBytes, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal auction.order.created payload: %w", err)
		}
		if err := s.outboxRepo.Append(ctx, tx, outboxPkg.NewEnvelope(platformEvents.EventAuctionOrderCreated, orderID, payloadBytes)); err != nil {
			return fmt.Errorf("failed to insert auction.order.created event: %w", err)
		}
		if !confirmed {
			if _, err := tx.Exec(ctx, `
				UPDATE auction_checkout_bindings
				SET confirmed = true, updated_at = NOW()
				WHERE order_id = $1
			`, orderID); err != nil {
				return fmt.Errorf("confirm auction checkout binding failed: %w", err)
			}
		}
		return nil
	})
}

// ReleaseOrderCheckout compensates an unconfirmed auction binding when the
// order transaction did not commit. It restores the exact prior auction state.
func (s *AuctionService) ReleaseOrderCheckout(ctx context.Context, orderID uuid.UUID) error {
	if s.transactor == nil {
		return fmt.Errorf("auction checkout transaction not configured")
	}
	return s.transactor.WithTx(ctx, func(tx db.Tx) error {
		var (
			auctionID uuid.UUID
			prevJSON  []byte
			confirmed bool
		)
		err := tx.QueryRow(ctx, `
			SELECT auction_id, previous_state, confirmed
			FROM auction_checkout_bindings
			WHERE order_id = $1
			FOR UPDATE
		`, orderID).Scan(&auctionID, &prevJSON, &confirmed)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return fmt.Errorf("load auction checkout binding for release failed: %w", err)
		}
		if confirmed {
			return fmt.Errorf("cannot release confirmed auction checkout binding for order %s", orderID)
		}
		auction, err := s.auctionRepo.GetForUpdate(ctx, tx, auctionID)
		if err != nil {
			return fmt.Errorf("lock auction for checkout release failed: %w", err)
		}
		if auction.OrderID == nil {
			_, _ = tx.Exec(ctx, `DELETE FROM auction_checkout_bindings WHERE order_id = $1`, orderID)
			return nil
		}
		if *auction.OrderID != orderID {
			return auctionEntity.ErrOrderBindingMismatch
		}
		var prev auctionCheckoutPreviousState
		if err := json.Unmarshal(prevJSON, &prev); err != nil {
			return fmt.Errorf("decode auction previous state: %w", err)
		}
		auction.OrderID = nil
		auction.Status = auctionEntity.Status(prev.Status)
		auction.SettlementMethod = auctionEntity.SettlementMethod(prev.SettlementMethod)
		auction.CurrentWinnerID = prev.CurrentWinnerID
		auction.ShippingResolvedAt = prev.ShippingResolvedAt
		auction.SellerActionRequired = prev.SellerActionRequired
		auction.SellerQuoteProvided = prev.SellerQuoteProvided
		auction.UpdatedAt = time.Now()
		if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
			return fmt.Errorf("restore auction state failed: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM auction_checkout_bindings WHERE order_id = $1`, orderID); err != nil {
			return fmt.Errorf("delete auction checkout binding failed: %w", err)
		}
		return nil
	})
}

// SettleOrderPaid settles a bound auction after payment succeeded. Idempotent.
func (s *AuctionService) SettleOrderPaid(ctx context.Context, orderID, auctionID uuid.UUID) error {
	if s.transactor == nil {
		return fmt.Errorf("auction checkout transaction not configured")
	}
	return s.transactor.WithTx(ctx, func(tx db.Tx) error {
		auction, err := s.auctionRepo.GetForUpdate(ctx, tx, auctionID)
		if err != nil {
			return fmt.Errorf("failed to lock auction for payment settlement: %w", err)
		}
		if auction.OrderID == nil || *auction.OrderID != orderID {
			return nil
		}
		if auction.Status != auctionEntity.StatusWaitingSettlement {
			return nil
		}
		if err := auction.Settle(); err != nil {
			return fmt.Errorf("failed to settle auction on payment success: %w", err)
		}
		if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
			return fmt.Errorf("failed to persist auction settlement: %w", err)
		}
		return nil
	})
}

// ReleaseUnpaidOrder releases the auction binding for an order that was
// cancelled/expired before payment. Idempotent on duplicate events.
func (s *AuctionService) ReleaseUnpaidOrder(
	ctx context.Context,
	orderID, auctionID, buyerID uuid.UUID,
) error {
	if s.transactor == nil {
		return fmt.Errorf("auction checkout transaction not configured")
	}
	return s.transactor.WithTx(ctx, func(tx db.Tx) error {
		auction, err := s.auctionRepo.GetForUpdate(ctx, tx, auctionID)
		if err != nil {
			return fmt.Errorf("failed to lock auction for order release: %w", err)
		}
		if auction.OrderID == nil || *auction.OrderID != orderID {
			return nil
		}
		if err := auction.ReleaseUnpaidOrder(orderID); err != nil {
			return fmt.Errorf("failed to release auction order binding: %w", err)
		}
		if auction.Status == auctionEntity.StatusWaitingSettlement {
			if auction.SettlementMethod != auctionEntity.SettlementMethodBuyNow {
				if s.commerceGovRepo == nil {
					return fmt.Errorf("commerce violation repo not wired; cannot auto-reschedule auction %s safely", auction.ID)
				}
				if _, _, err := commercegov.RecordViolationAndRestrict(
					ctx, tx, s.commerceGovRepo, commercegov.RecordInput{
						UserID:        buyerID,
						ViolationType: commercegov.ViolationBuyerBNR,
						SourceType:    commercegov.SourceTypeAuction,
						SourceID:      auction.ID,
						Reason:        "buyer failed to pay after shipping was resolved (payment window elapsed)",
						Metadata: map[string]any{
							"order_id":             orderID.String(),
							"shipping_resolved_at": auction.ShippingResolvedAt,
						},
					},
				); err != nil {
					return fmt.Errorf("failed to record buyer violation for expired auction order: %w", err)
				}
			}
			if err := auction.RescheduleAfterSettlementFailure(); err != nil {
				return fmt.Errorf("failed to auto-reschedule auction on payment failure: %w", err)
			}
			if s.shippingQuoteInvalidator != nil {
				if err := s.shippingQuoteInvalidator.InvalidateQuotesBySource(ctx, tx, auction.ProductID, "auction", auction.ID); err != nil {
					return fmt.Errorf("failed to invalidate shipping quotes on settlement failure: %w", err)
				}
			}
		}
		if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
			return fmt.Errorf("failed to persist auction order release: %w", err)
		}
		return nil
	})
}
