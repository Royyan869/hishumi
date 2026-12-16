package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

func (h *NotificationEventHandler) handleNegotiationStarted(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p NegotiationPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	sessionID, err := uuid.Parse(p.SessionID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid session_id: %w", err)
	}

	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	// Actor = the buyer who opened the negotiation. A payload without a real
	// buyer is corrupt (not a legacy shape) â€” acknowledge without an insert.
	actor := notificationentity.ParseUserActor(p.BuyerID)
	if !actor.IsUser() {
		h.log.Warn("negotiation.started without a real buyer actor â€” acknowledged without insert",
			zap.String("session_id", p.SessionID),
		)
		return notificationInfo{}, nil
	}

	// Enrich chatRoomId: payload has no chat_room_id at started time (room created after).
	// Try DB lookup; use payload value as fallback (empty string â†’ no deeplink).
	chatRoomID := p.ChatRoomID
	if chatRoomID == "" {
		_ = h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
			var cr string
			if scanErr := tx.QueryRow(ctx,
				`SELECT COALESCE(chat_room_id::text, '') FROM negotiation_sessions WHERE id = $1`,
				sessionID,
			).Scan(&cr); scanErr == nil {
				chatRoomID = cr
			}
			return nil // fail-soft: always succeed regardless of lookup result
		})
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"sessionId":    p.SessionID,
		"chatRoomId":   chatRoomID,
		"resourceType": p.ResourceType,
		"resourceId":   p.ResourceID,
	}

	// Notify SELLER (buyer-initiated negotiation)
	info, err := h.insertNotificationWithPolicy(ctx, sellerID, actor, notificationentity.TypeNegotiationStarted, sessionID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}
	return info, nil
}

// handleNegotiationMessageSent processes negotiation.message_sent events.
// Notifies the OTHER party (not the sender) that a counter-offer has been sent.
// Both buyer and seller can send counter-offers; recipient = the non-sender.
func (h *NotificationEventHandler) handleNegotiationMessageSent(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p NegotiationPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	sessionID, err := uuid.Parse(p.SessionID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid session_id: %w", err)
	}

	senderID, err := uuid.Parse(p.SenderID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid sender_id: %w", err)
	}

	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	buyerID, err := uuid.Parse(p.BuyerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid buyer_id: %w", err)
	}

	// Validate sender membership and compute recipient: the party who did NOT send.
	var recipientID uuid.UUID
	if senderID == sellerID {
		recipientID = buyerID
	} else if senderID == buyerID {
		recipientID = sellerID
	} else {
		h.log.Warn("negotiation.message_sent: sender is not buyer/seller, skipping notification",
			zap.String("session_id", p.SessionID),
			zap.String("sender_id", senderID.String()),
			zap.String("buyer_id", buyerID.String()),
			zap.String("seller_id", sellerID.String()),
		)
		return notificationInfo{}, nil
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"sessionId":  p.SessionID,
		"chatRoomId": p.ChatRoomID,
	}

	// Notify the other party (not the sender). Actor = the sender of the
	// counter-offer (already validated as buyer/seller above).
	info, err := h.insertNotificationWithPolicy(ctx, recipientID, notificationentity.UserActor(senderID), notificationentity.TypeNegotiationMessageSent, sessionID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}
	return info, nil
}

// handleNegotiationAccepted processes negotiation.accepted events.
// Notifies the buyer that the seller has accepted their offer.
func (h *NotificationEventHandler) handleNegotiationAccepted(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p NegotiationPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	sessionID, err := uuid.Parse(p.SessionID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid session_id: %w", err)
	}

	buyerID, err := uuid.Parse(p.BuyerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid buyer_id: %w", err)
	}

	// Actor = the participant who accepted (owner truth: both sides hold
	// Terima). Legacy events without an actor id are system-caused and still
	// delivered â€” the canonical model no longer needs a drop-the-event
	// workaround for a sentinel that could not be persisted.
	actor := notificationentity.ParseUserActor(p.ActorID)

	// Navigation data for mobile
	data := map[string]interface{}{
		"sessionId":    p.SessionID,
		"chatRoomId":   p.ChatRoomID,
		"resourceType": p.ResourceType,
		"resourceId":   p.ResourceID,
	}

	// Notify BUYER (the other party accepted the offer)
	info, err := h.insertNotificationWithPolicy(ctx, buyerID, actor, notificationentity.TypeNegotiationAccepted, sessionID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}
	return info, nil
}

// handleNegotiationExpired processes negotiation.expired events.
// Notifies both parties that the negotiation has expired. The expiry clock is
// platform-caused: the canonical actor is the system actor.
func (h *NotificationEventHandler) handleNegotiationExpired(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p NegotiationPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	sessionID, err := uuid.Parse(p.SessionID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid session_id: %w", err)
	}

	buyerID, err := uuid.Parse(p.BuyerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid buyer_id: %w", err)
	}

	data := map[string]interface{}{
		"sessionId":  p.SessionID,
		"chatRoomId": p.ChatRoomID,
	}

	// Notify BUYER (primary â€” returned for push dispatch)
	info, err := h.insertNotificationWithPolicy(ctx, buyerID, notificationentity.SystemActor(), notificationentity.TypeNegotiationExpired, sessionID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert buyer notification failed: %w", err)
	}

	// Notify SELLER if present and distinct from the buyer.
	if p.SellerID != "" {
		sellerID, sErr := uuid.Parse(p.SellerID)
		if sErr != nil {
			h.log.Warn("negotiation.expired: invalid seller_id, skipping seller notification",
				zap.String("session_id", p.SessionID),
			)
		} else if sellerID != buyerID {
			sellerInfo, sErr := h.insertNotificationWithPolicy(ctx, sellerID, notificationentity.SystemActor(), notificationentity.TypeNegotiationExpired, sessionID, data)
			if sErr != nil {
				h.log.Warn("negotiation.expired: failed to notify seller", zap.Error(sErr))
			} else if h.pushSender != nil && sellerInfo.inserted && sellerInfo.allowPush {
				go h.sendPushAsync(context.Background(), sellerInfo)
			}
		}
	}

	return info, nil
}

// handleNegotiationCancelled processes negotiation.cancelled events.
// Notifies both buyer AND seller that the session was cancelled.
// Self-send is prevented when buyer_id == seller_id (shouldn't happen in
// practice but guarded for safety).
func (h *NotificationEventHandler) handleNegotiationCancelled(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p NegotiationPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	sessionID, err := uuid.Parse(p.SessionID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid session_id: %w", err)
	}

	buyerID, err := uuid.Parse(p.BuyerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid buyer_id: %w", err)
	}

	// Actor = the participant who cancelled (owner truth: both sides hold
	// Tolak). Legacy events without an actor id are system-caused and still
	// delivered.
	actor := notificationentity.ParseUserActor(p.ActorID)

	data := map[string]interface{}{
		"sessionId":  p.SessionID,
		"chatRoomId": p.ChatRoomID,
	}

	// Notify BUYER (primary â€” returned for push dispatch)
	info, err := h.insertNotificationWithPolicy(ctx, buyerID, actor, notificationentity.TypeNegotiationCancelled, sessionID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert buyer notification failed: %w", err)
	}

	// Notify SELLER if seller_id present and differs from buyer (self-send guard)
	if p.SellerID != "" {
		sellerID, sErr := uuid.Parse(p.SellerID)
		if sErr != nil {
			h.log.Warn("negotiation.cancelled: invalid seller_id, skipping seller notification",
				zap.String("session_id", p.SessionID),
			)
		} else if sellerID != buyerID {
			sellerInfo, sErr := h.insertNotificationWithPolicy(ctx, sellerID, actor, notificationentity.TypeNegotiationCancelled, sessionID, data)
			if sErr != nil {
				h.log.Warn("negotiation.cancelled: failed to notify seller", zap.Error(sErr))
			} else if h.pushSender != nil && sellerInfo.inserted && sellerInfo.allowPush {
				go h.sendPushAsync(context.Background(), sellerInfo)
			}
		}
	}

	return info, nil
}

// =============================================================================
// SELLER TIER CHANGE NOTIFICATION HANDLERS â€” B1
// =============================================================================

// handleSellerTierUpgraded processes seller.tier.upgraded events.
func (h *NotificationEventHandler) handleSellerTierUpgraded(ctx context.Context, payload []byte) (notificationInfo, error) {
	return h.handleSellerTierChanged(ctx, payload, notificationentity.TypeSellerTierUpgraded)
}

// handleSellerTierDowngraded processes seller.tier.downgraded events.
func (h *NotificationEventHandler) handleSellerTierDowngraded(ctx context.Context, payload []byte) (notificationInfo, error) {
	return h.handleSellerTierChanged(ctx, payload, notificationentity.TypeSellerTierDowngraded)
}

// handleSellerTierChanged is the shared implementation for seller tier notifications.
// Notifies the seller only (system-initiated reputation evaluation).
func (h *NotificationEventHandler) handleSellerTierChanged(ctx context.Context, payload []byte, eventType notificationentity.NotificationType) (notificationInfo, error) {
	var p SellerTierChangedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	data := map[string]interface{}{
		"previousTier": p.PreviousTier,
		"newTier":      p.NewTier,
	}

	// Notify SELLER (system-initiated reputation evaluation)
	return h.insertNotificationWithPolicy(ctx, sellerID, notificationentity.SystemActor(), eventType, sellerID, data)
}

// =============================================================================
// WITHDRAWAL NOTIFICATION HANDLERS
// =============================================================================

// handleWithdrawalRequested processes withdrawal.requested events.
// Notifies the seller that their withdrawal request was received, then fans out
// to all admins holding finance.withdraw.review so the approval queue is visible.
func (h *NotificationEventHandler) handleAuctionBidPlaced(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p AuctionBidPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	auctionID, err := uuid.Parse(p.AuctionID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid auction_id: %w", err)
	}

	bidderID, err := uuid.Parse(p.BidderID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid bidder_id: %w", err)
	}

	// Resolve seller from auction table (not present in bid payload).
	var sellerID uuid.UUID
	if err := h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		return tx.QueryRow(ctx, "SELECT seller_id FROM auctions WHERE id = $1", auctionID).
			Scan(&sellerID)
	}); err != nil {
		return notificationInfo{}, fmt.Errorf("get auction seller failed: %w", err)
	}

	// Don't notify self (seller bidding on own auction â€” shouldn't happen but guard anyway)
	if bidderID == sellerID {
		return notificationInfo{}, nil
	}

	data := map[string]interface{}{
		"auctionId": auctionID.String(),
		"bidId":     p.BidID,
	}

	sellerInfo, err := h.insertNotificationWithPolicy(
		ctx,
		sellerID, notificationentity.UserActor(bidderID),
		notificationentity.TypeAuctionBidPlaced,
		auctionID,
		data,
	)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("auction.bid.placed: seller notification failed: %w", err)
	}

	// CANONICAL OUTBID TRANSITION: the producer captured the previous leader
	// under the auction row lock before PlaceBid overwrote the winner. Only a
	// non-nil, different previous leader lost the leading position; a bidder
	// raising their own bid is not outbid.
	if p.PreviousWinnerID != "" {
		previousWinnerID, parseErr := uuid.Parse(p.PreviousWinnerID)
		if parseErr != nil {
			return notificationInfo{}, fmt.Errorf("auction.bid.placed: invalid previous_winner_id: %w", parseErr)
		}
		if previousWinnerID != uuid.Nil && previousWinnerID != bidderID && previousWinnerID != sellerID {
			bidID, bidErr := uuid.Parse(p.BidID)
			if bidErr != nil {
				return notificationInfo{}, fmt.Errorf("auction.bid.placed: invalid bid_id for outbid notification: %w", bidErr)
			}

			// entity_id is the causing bid, NOT the auction: the notifications
			// unique key is (recipient, actor, type, entity_id), so this keeps
			// two legitimate outbids of the same bidder on the same auction
			// distinct while a retry of this same bid deduplicates.
			outbidInfo, outbidErr := h.insertNotificationWithPolicy(
				ctx,
				previousWinnerID,
				notificationentity.AnonymizedActor("Penawar lain"),
				notificationentity.TypeAuctionBidOutbid,
				bidID,
				map[string]interface{}{"auctionId": auctionID.String()},
			)
			if outbidErr != nil {
				return notificationInfo{}, fmt.Errorf("auction.bid.placed: outbid notification failed: %w", outbidErr)
			}
			if h.pushSender != nil && outbidInfo.inserted && outbidInfo.allowPush {
				go h.sendPushAsync(context.Background(), outbidInfo)
			}
		}
	}

	return sellerInfo, nil
}

// handleAuctionWaitingSettlement processes auction.waiting_settlement events.
// Notifies:
//   - WINNER (primary): they won the auction and must complete checkout within 24 hours.
//   - SELLER (secondary): their auction has a winner waiting to check out / pay.
func (h *NotificationEventHandler) handleAuctionWaitingSettlement(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p AuctionLifecyclePayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	if p.CurrentWinner == nil || *p.CurrentWinner == "" {
		// No winner â€” nothing to notify. This shouldn't happen for waiting_settlement
		// but guard defensively.
		return notificationInfo{}, nil
	}

	auctionID, err := uuid.Parse(p.AuctionID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid auction_id: %w", err)
	}

	winnerID, err := uuid.Parse(*p.CurrentWinner)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid current_winner: %w", err)
	}

	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	data := map[string]interface{}{
		"auctionId": auctionID.String(),
	}

	// Notify WINNER â€” must complete checkout within 24 hours (primary obligation).
	winnerInfo, wErr := h.insertNotificationWithPolicy(
		ctx,
		winnerID, notificationentity.UserActor(sellerID),
		notificationentity.TypeAuctionWaitingSettlement,
		auctionID,
		data,
	)

	// Notify SELLER â€” auction has a winner; wait for buyer to complete the order.
	// Distinct type so seller copy ("Ada Pemenang Lelang") differs from winner copy.
	_, sErr := h.insertNotificationWithPolicy(
		ctx,
		sellerID, notificationentity.UserActor(winnerID),
		notificationentity.TypeAuctionSellerHasWinner,
		auctionID,
		data,
	)
	if sErr != nil {
		h.log.Error("Failed to insert seller auction.seller_has_winner notification",
			zap.String("auction_id", auctionID.String()),
			zap.Error(sErr),
		)
	}

	// Return error if either insert failed â€” outbox will retry; both inserts are
	// idempotent (ON CONFLICT DO NOTHING), so retry is safe.
	if wErr != nil && sErr != nil {
		return notificationInfo{}, fmt.Errorf("auction.waiting_settlement: winner insert failed: %v; seller insert failed: %w", wErr, sErr)
	}
	if wErr != nil {
		return notificationInfo{}, fmt.Errorf("auction.waiting_settlement: winner insert failed: %w", wErr)
	}
	if sErr != nil {
		return notificationInfo{}, fmt.Errorf("auction.waiting_settlement: seller insert failed: %w", sErr)
	}

	return winnerInfo, nil
}

// handleAuctionSettlementFailed processes auction.settlement_failed events.
// Notifies the affected party when an auction's settlement fails and the
// auction AUTO-RESCHEDULES (same record, start=now â€” no draft detour):
//   - seller violation (seller_shipping_default): notify the SELLER.
//   - buyer violation (buyer_shipping_timeout / buyer_bnr): notify the WINNER
//     (violating buyer) AND the seller that the auction is live again.
//
// Payload shape (from AuctionSettlementWorker.emitSettlementFailedEvent):
//
//	{ "auction_id", "violated_user_id", "violation_type", "seller_id",
//	  "winner_id", "violation_id", "restricted_until", "timestamp" }
//
// Idempotency: insertNotificationWithPolicy uses ON CONFLICT (recipient_id, actor_id, type, entity_id)
// DO NOTHING, so replays are safe for each (recipient, type, auction) tuple.
func (h *NotificationEventHandler) handleAuctionSettlementFailed(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p struct {
		AuctionID       string `json:"auction_id"`
		ViolatedUserID  string `json:"violated_user_id"`
		ViolationType   string `json:"violation_type"`
		SellerID        string `json:"seller_id"`
		WinnerID        string `json:"winner_id"`
		ViolationID     string `json:"violation_id"`
		RestrictedUntil string `json:"restricted_until"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	auctionID, err := uuid.Parse(p.AuctionID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid auction_id: %w", err)
	}
	violatedUserID, err := uuid.Parse(p.ViolatedUserID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid violated_user_id: %w", err)
	}
	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	// Recipient-scoped data: only the party that owns the restriction receives
	// its deadline/reason. The seller's relistable notification must never
	// carry the buyer's restriction details.
	baseData := map[string]interface{}{
		"auctionId": auctionID.String(),
	}
	restrictionData := map[string]interface{}{
		"auctionId": auctionID.String(),
	}
	if p.ViolationType != "" {
		restrictionData["violationType"] = p.ViolationType
	}
	if p.RestrictedUntil != "" {
		restrictionData["restrictedUntil"] = p.RestrictedUntil
	}

	// SELLER violation â€” the seller defaulted (failed to provide a required
	// private quote). Notify the seller of the restriction.
	if p.ViolationType == "seller_shipping_default" {
		info, sErr := h.insertNotificationWithPolicy(
			ctx,
			sellerID, notificationentity.UserActor(sellerID), // the seller's own default
			notificationentity.TypeAuctionSettlementFailedSellerDefault,
			auctionID,
			restrictionData,
		)
		if sErr != nil {
			h.log.Error("Failed to insert seller settlement-failure notification",
				zap.String("auction_id", auctionID.String()),
				zap.Error(sErr),
			)
			return notificationInfo{}, fmt.Errorf("auction.settlement_failed: seller insert failed: %w", sErr)
		}
		return info, nil
	}

	// BUYER violation â€” notify the violating winner (primary; returned for push).
	winnerInfo, wErr := h.insertNotificationWithPolicy(
		ctx,
		violatedUserID, notificationentity.UserActor(violatedUserID), // the winner's own default
		notificationentity.TypeAuctionSettlementFailedBuyer,
		auctionID,
		restrictionData,
	)
	if wErr != nil {
		h.log.Error("Failed to insert buyer settlement-failure notification",
			zap.String("auction_id", auctionID.String()),
			zap.Error(wErr),
		)
		return notificationInfo{}, fmt.Errorf("auction.settlement_failed: buyer insert failed: %w", wErr)
	}

	// Notify the SELLER that the auction auto-rescheduled: the same record is
	// back on the market (republish â€” no manual relist step needed).
	if sellerID != violatedUserID {
		sellerInfo, sErr := h.insertNotificationWithPolicy(
			ctx,
			sellerID, notificationentity.UserActor(violatedUserID), // the winner's default cancelled the deal
			notificationentity.TypeAuctionSettlementFailedRelistable,
			auctionID,
			baseData,
		)
		if sErr != nil {
			h.log.Warn("Failed to insert seller relist notification after settlement failure",
				zap.String("auction_id", auctionID.String()),
				zap.Error(sErr),
			)
		} else if h.pushSender != nil && sellerInfo.inserted && sellerInfo.allowPush {
			go h.sendPushAsync(context.Background(), sellerInfo)
		}
	}

	h.log.Debug("Auction settlement-failure notifications created",
		zap.String("auction_id", auctionID.String()),
		zap.String("violated_user_id", violatedUserID.String()),
		zap.String("violation_type", p.ViolationType),
	)

	return winnerInfo, nil
}

// handleAuctionEndedNoWinner processes auction.ended events where no bid was placed.
// Notifies the SELLER that their auction ended without a winner.
// This handler is composed via fanout with the promotion handler so that
// promotion auto-stop (P4C1) still fires on the same event.
//
// NOTE: auction.waiting_settlement covers the with-winner path. This handler
// is ONLY reached when auction.ended is emitted (status="ended", no current_winner).
func (h *NotificationEventHandler) handleAuctionEndedNoWinner(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p AuctionLifecyclePayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	auctionID, err := uuid.Parse(p.AuctionID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid auction_id: %w", err)
	}

	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	data := map[string]interface{}{
		"auctionId": auctionID.String(),
	}

	return h.insertNotificationWithPolicy(
		ctx,
		sellerID, notificationentity.SystemActor(), // auction clock — no human actor
		notificationentity.TypeAuctionEndedNoWinner,
		auctionID,
		data,
	)
}

// =============================================================================
// EXTERNAL PRODUCT REVIEW NOTIFICATION HANDLERS
// =============================================================================

// =============================================================================
// PROMOTION CAMPAIGN REVIEW NOTIFICATION HANDLERS
// =============================================================================

// handlePromotionCampaignLifecycle notifies the seller about a campaign review
// lifecycle event. Title/body come from the ONE canonical content authority
// keyed by (type, data); this function only enriches the persisted data map
// with the dynamic fields the copy needs (funding deadline, rejection
// reason, payment flag). Navigation is keyed by promotionContractId.
func (h *NotificationEventHandler) handlePromotionCampaignLifecycle(
	ctx context.Context,
	payload []byte,
	notifyType notificationentity.NotificationType,
) (notificationInfo, error) {
	var p PromotionCampaignPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal promotion campaign payload failed: %w", err)
	}
	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}
	contractID, err := uuid.Parse(p.ContractID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid contract_id: %w", err)
	}

	data := map[string]interface{}{
		"promotionContractId": p.ContractID,
		"kind":                p.Kind,
		"status":              p.Status,
	}
	switch notifyType {
	case notificationentity.TypePromotionCampaignApproved:
		if p.RequiresPayment {
			data["requiresPayment"] = true
			data["amountDueRupiah"] = p.AmountDueRupiah
			data["fundingExpiresAt"] = p.FundingExpiresAt
		} else {
			data["activated"] = true
		}
	case notificationentity.TypePromotionCampaignRejected:
		data["reason"] = p.RejectionReason
	case notificationentity.TypePromotionCampaignSubmitted,
		notificationentity.TypePromotionCampaignActivated,
		notificationentity.TypePromotionCampaignFundingExpired,
		notificationentity.TypePromotionCampaignAdminStopped,
		notificationentity.TypePromotionCampaignCompleted,
		notificationentity.TypePromotionCampaignAutoPaused:
		// No dynamic fields.
	default:
		return notificationInfo{}, fmt.Errorf("unsupported promotion campaign event %q", notifyType)
	}

	return h.insertNotificationWithPolicy(
		ctx, sellerID, notificationentity.SystemActor(), notifyType, contractID, data,
	)
}

// =============================================================================
// SELLER SUBSCRIPTION NOTIFICATION HANDLERS
// =============================================================================
