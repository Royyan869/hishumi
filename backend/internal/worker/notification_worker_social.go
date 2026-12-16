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

func (h *NotificationEventHandler) handleUserFollowed(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p NotificationPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	actorID, err := uuid.Parse(p.ActorID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid actor_id: %w", err)
	}

	recipientID, err := uuid.Parse(p.RecipientID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid recipient_id: %w", err)
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"userId": actorID.String(), // For navigation to user profile
	}

	// Use policy-based insertion (handles account status, block filtering)
	return h.insertNotificationWithPolicy(
		ctx,
		recipientID,
		notificationentity.UserActor(actorID),
		notificationentity.TypeUserFollowed,
		actorID, // For follow, entity_id is the actor
		data,
	)
}

// handlePostLiked processes post.liked events.
// Social governance: applyPolicyLayer via insertNotificationWithPolicy.
// shouldFilterNotification removed; recipient lifecycle, actor lifecycle, block, and account
// status are all enforced at delivery time. Push and in-app governed by the same policy result.
//
// LIKE-OCCURRENCE GUARD: before inserting, re-confirm the like row still
// exists for (post_id, actor_id) inside the same transaction. An UNLIKE
// that raced this event (row removed, notification scrubbed) therefore never
// resurrects a stale like notification; a LIKE after an UNLIKE carries a new
// occurrence and is delivered normally.
func (h *NotificationEventHandler) handlePostLiked(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p PostLikedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	actorID, err := uuid.Parse(p.ActorID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid actor_id: %w", err)
	}

	recipientID, err := uuid.Parse(p.RecipientID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid recipient_id: %w", err)
	}

	postID, err := uuid.Parse(p.PostID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid post_id: %w", err)
	}

	// Don't notify self (user liking their own content)
	if actorID == recipientID {
		h.log.Debug("Skipping self-notification for content like",
			zap.String("user_id", actorID.String()),
		)
		return notificationInfo{}, nil
	}

	data := map[string]interface{}{
		"targetId":   postID.String(),
		"targetType": "post",
	}

	likeActive := func(tx dbpkg.Tx) (bool, error) {
		query := `SELECT EXISTS(SELECT 1 FROM post_likes WHERE post_id = $1 AND user_id = $2`
		args := []any{postID, actorID}
		if p.OccurrenceAt != "" {
			// Match the CURRENT occurrence: only the like row for this exact
			// occurrence may deliver a notification. A stale event whose
			// occurrence was unliked-and-replaced never matches and is skipped.
			query += ` AND created_at = $3`
			args = append(args, p.OccurrenceAt)
		}
		query += `)`
		var exists bool
		err := tx.QueryRow(ctx, query, args...).Scan(&exists)
		if err != nil {
			return false, fmt.Errorf("check like state failed: %w", err)
		}
		return exists, nil
	}

	return h.insertNotificationWithPolicy(
		ctx,
		recipientID,
		notificationentity.UserActor(actorID),
		notificationentity.TypePostLiked,
		postID,
		data,
		likeActive,
	)
}

// handleCommentCreated processes comment.created events.
// Social governance: applyPolicyLayer via insertNotificationWithPolicy.
// shouldFilterNotification removed; recipient lifecycle, actor lifecycle, block, and account
// status are all enforced at delivery time. Push and in-app governed by the same policy result.
// Recipient is resolved from DB (not present in outbox payload); SQL enrichment precedes policy gate.
func (h *NotificationEventHandler) handleCommentCreated(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p CommentCreatedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	authorID, err := uuid.Parse(p.AuthorID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid author_id: %w", err)
	}

	commentID, err := uuid.Parse(p.CommentID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid comment_id: %w", err)
	}

	postID, err := uuid.Parse(p.PostID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid post_id: %w", err)
	}

	// Resolve recipient from DB; not present in outbox payload.
	var recipientID uuid.UUID
	if err := h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		return tx.QueryRow(ctx, `SELECT author_id FROM posts WHERE id = $1`, postID).
			Scan(&recipientID)
	}); err != nil {
		return notificationInfo{}, fmt.Errorf("get content owner failed: %w", err)
	}

	// Don't notify self (additional safety check)
	if authorID == recipientID {
		h.log.Debug("Skipping self-notification for comment created",
			zap.String("user_id", authorID.String()),
		)
		return notificationInfo{}, nil
	}

	data := map[string]interface{}{
		"targetId":   postID.String(),
		"targetType": "post",
		"commentId":  commentID.String(),
	}

	return h.insertNotificationWithPolicy(
		ctx,
		recipientID,
		notificationentity.UserActor(authorID),
		notificationentity.TypeComment,
		postID,
		data,
	)
}

// handleCommentReply processes comment.reply events.
// Social governance: applyPolicyLayer via insertNotificationWithPolicy.
// shouldFilterNotification removed; recipient lifecycle, actor lifecycle, block, and account
// status are all enforced at delivery time. Push and in-app governed by the same policy result.
// Content-type SQL enrichment removed; navigation now uses canonical content targets.
func (h *NotificationEventHandler) handleCommentReply(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p CommentReplyPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	authorID, err := uuid.Parse(p.AuthorID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid author_id: %w", err)
	}

	commentID, err := uuid.Parse(p.CommentID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid comment_id: %w", err)
	}

	parentID, err := uuid.Parse(p.ParentID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid parent_id: %w", err)
	}

	parentAuthorID, err := uuid.Parse(p.ParentAuthorID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid parent_author_id: %w", err)
	}

	postID, err := uuid.Parse(p.PostID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid post_id: %w", err)
	}

	// Don't notify self (additional safety check - replying to own comment)
	if authorID == parentAuthorID {
		h.log.Debug("Skipping self-notification for comment reply",
			zap.String("user_id", authorID.String()),
		)
		return notificationInfo{}, nil
	}

	data := map[string]interface{}{
		"targetId":   postID.String(),
		"targetType": "post",
		"commentId":  commentID.String(),
		"parentId":   parentID.String(),
	}

	return h.insertNotificationWithPolicy(
		ctx,
		parentAuthorID,
		notificationentity.UserActor(authorID),
		notificationentity.TypeCommentReply,
		postID,
		data,
	)
}

// handleCommentMentioned processes comment.mentioned events.
// Each event is per-mentioned-user; recipient = mentioned_user_id, actor =
// comment author. The entity is the comment (not the post) so two comments on
// the same post mentioning the same user are distinct notifications.
func (h *NotificationEventHandler) handleCommentMentioned(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p CommentMentionedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}
	authorID, err := uuid.Parse(p.AuthorID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid author_id: %w", err)
	}
	mentionedID, err := uuid.Parse(p.MentionedUserID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid mentioned_user_id: %w", err)
	}
	commentID, err := uuid.Parse(p.CommentID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid comment_id: %w", err)
	}
	postID, err := uuid.Parse(p.PostID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid post_id: %w", err)
	}
	if authorID == mentionedID {
		h.log.Debug("Skipping self-mention notification",
			zap.String("user_id", authorID.String()),
		)
		return notificationInfo{}, nil
	}
	data := map[string]interface{}{
		"targetId":   postID.String(),
		"targetType": "post",
		"commentId":  commentID.String(),
	}
	return h.insertNotificationWithPolicy(
		ctx,
		mentionedID,
		notificationentity.UserActor(authorID),
		notificationentity.TypeCommentMentioned,
		commentID,
		data,
	)
}

// handleSellerResponse processes seller.response / auction.response events.
// Canonical payload (Phase 2A): comment_id, post_id, seller_id, request_creator_id,
// resource_id + resource_type discriminate for_sale vs auction. Supports both event
// names via same handler. Social category; no CommerceCritical reclassification.
func (h *NotificationEventHandler) handleSellerResponse(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p SellerResponsePayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	commentID, err := uuid.Parse(p.CommentID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid comment_id: %w", err)
	}

	requestCreatorID, err := uuid.Parse(p.RequestCreatorID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid request_creator_id: %w", err)
	}

	postID, err := uuid.Parse(p.PostID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid post_id: %w", err)
	}

	if p.ResourceID == "" {
		return notificationInfo{}, fmt.Errorf("invalid resource_id: missing")
	}
	resourceID, err := uuid.Parse(p.ResourceID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid resource_id: %w", err)
	}
	if p.ResourceType != "for_sale" && p.ResourceType != "auction" {
		return notificationInfo{}, fmt.Errorf("invalid resource_type: %s", p.ResourceType)
	}
	resourceType := p.ResourceType

	// Don't notify self (seller responding to own request - edge case)
	if sellerID == requestCreatorID {
		h.log.Debug("Skipping self-notification for seller response",
			zap.String("user_id", sellerID.String()),
		)
		return notificationInfo{}, nil
	}

	data := map[string]interface{}{
		"targetId":     postID.String(),
		"targetType":   "request",
		"commentId":    commentID.String(),
		"resourceId":   resourceID.String(),
		"resourceType": resourceType,
	}

	// Preserve notification type as seller.response / auction.response.
	// Both are Social; auction.response stays distinct for routing parity.
	notifyType := notificationentity.TypeSellerResponse
	if resourceType == "auction" {
		// Keep auction.response distinct for routing parity; policy treats both as Social.
		notifyType = notificationentity.TypeAuctionResponse
	}

	return h.insertNotificationWithPolicy(
		ctx,
		requestCreatorID,
		notificationentity.UserActor(sellerID),
		notifyType,
		postID,
		data,
	)
}

// handlePostMentioned processes post.mentioned events.
// Each event is per-mentioned-user; recipient = mentioned_user_id, actor = content author.
func (h *NotificationEventHandler) handlePostMentioned(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p PostMentionedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}
	authorID, err := uuid.Parse(p.AuthorID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid author_id: %w", err)
	}
	mentionedID, err := uuid.Parse(p.MentionedUserID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid mentioned_user_id: %w", err)
	}
	postID, err := uuid.Parse(p.PostID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid post_id: %w", err)
	}
	if authorID == mentionedID {
		h.log.Debug("Skipping self-mention notification",
			zap.String("user_id", authorID.String()),
		)
		return notificationInfo{}, nil
	}
	data := map[string]interface{}{
		"targetId":   postID.String(),
		"targetType": "post",
	}
	return h.insertNotificationWithPolicy(
		ctx,
		mentionedID,
		notificationentity.UserActor(authorID),
		notificationentity.TypePostMentioned,
		postID,
		data,
	)
}

// handlePostTagged processes post.tagged events.
// Each event is per-tagged-user; recipient = tagged_user_id, actor = post author.
// Tag People is independent from Mention and uses its own notification type.
func (h *NotificationEventHandler) handlePostTagged(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p PostTaggedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}
	authorID, err := uuid.Parse(p.AuthorID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid author_id: %w", err)
	}
	taggedID, err := uuid.Parse(p.TaggedUserID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid tagged_user_id: %w", err)
	}
	postID, err := uuid.Parse(p.PostID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid post_id: %w", err)
	}
	if authorID == taggedID {
		h.log.Debug("Skipping self-tag notification",
			zap.String("user_id", authorID.String()),
		)
		return notificationInfo{}, nil
	}
	data := map[string]interface{}{
		"targetId":   postID.String(),
		"targetType": "post",
	}
	return h.insertNotificationWithPolicy(
		ctx,
		taggedID,
		notificationentity.UserActor(authorID),
		notificationentity.TypePostTagged,
		postID,
		data,
	)
}

// handleChatMessage processes chat.message.notification events — the durable
// notification effect of a sent chat message. The WebSocket realtime effect is a
// separate outbox event handled by the realtime effect on the same canonical
// outbox consumer lifecycle.
// CHAT-4: Canonical delivery-time governance via applyPolicyLayer.
// - Sender/recipient lifecycle evaluated at delivery time (not at enqueue time).
// - Block is bidirectional; suspended/banned/deleted lifecycle gates delivery.
// - Push and in-app use the same policy decision.
func (h *NotificationEventHandler) handleChatMessage(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ChatMessagePayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	senderID, err := uuid.Parse(p.SenderID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid sender_id: %w", err)
	}

	messageID, err := uuid.Parse(p.MessageID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid message_id: %w", err)
	}

	recipientID, err := uuid.Parse(p.RecipientID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid recipient_id: %w", err)
	}

	roomID, err := uuid.Parse(p.RoomID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid room_id: %w", err)
	}

	// Don't notify self (shouldn't happen due to service validation, but safety check)
	if senderID == recipientID {
		h.log.Debug("Skipping self-notification for chat message",
			zap.String("user_id", senderID.String()),
		)
		return notificationInfo{}, nil
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"chatId":    roomID.String(),
		"messageId": messageID.String(),
	}

	// Canonical policy-based insertion: applyPolicyLayer evaluates sender/recipient
	// lifecycle, block (bidirectional), and account status at delivery time.
	// Push and in-app both consume the same policy decision from insertNotificationWithPolicy.
	return h.insertNotificationWithPolicy(
		ctx,
		recipientID,
		notificationentity.UserActor(senderID),
		notificationentity.TypeChatMessage,
		roomID,
		data,
	)
}

// =============================================================================
// ORDER EVENT HANDLERS
// =============================================================================

// handleOrderCreated processes order.created events.
// Buyer creates order -> Both buyer and seller get notified.
// Seller: "Order Baru" (new order to fulfill)
// =============================================================================
// SOCIAL GRAPH CLEANUP HANDLERS
// =============================================================================

// socialNotificationTypes lists notification types that belong to the Social category.
// These are removed on block; commerce/moderation/support notifications are preserved.
//
// SOURCE OF TRUTH: policy/category.go GetCategory() Social case list.
var socialNotificationTypes = []string{
	"user.followed",
	"post.liked",
	"comment",
	"comment_reply",
	"comment.mentioned",
	"chat_message",
	"seller.response",
	"auction.response",
	"post.mentioned",
	"post.tagged",
}

// handleUserBlocked removes all SOCIAL-category notification history between two users
// (bidirectional) when a block relationship is created.
//
// PRESERVES: order.*, withdrawal.*, verification.*, negotiation.*,
// moderation.*, support.* — these are obligation/legal records.
//
// REMOVES: user.followed, post.liked, comment, comment_reply, chat_message,
// seller.response — these are social interactions that a block should erase.
//
// This handler does NOT create a new notification (block is silent to the blocked party).
func (h *NotificationEventHandler) handleUserBlocked(ctx context.Context, payload []byte) error {
	var p NotificationPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return fmt.Errorf("handleUserBlocked: unmarshal payload failed: %w", err)
	}

	blockerID, err := uuid.Parse(p.ActorID)
	if err != nil {
		return fmt.Errorf("handleUserBlocked: invalid actor_id: %w", err)
	}

	blockedID, err := uuid.Parse(p.RecipientID)
	if err != nil {
		return fmt.Errorf("handleUserBlocked: invalid recipient_id: %w", err)
	}

	// Delete social notifications bidirectionally (A→B and B→A).
	// Commerce/moderation/support notifications are intentionally preserved.
	err = h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		query := `
			DELETE FROM notifications
			WHERE ((actor_id = $1 AND recipient_id = $2) OR (actor_id = $2 AND recipient_id = $1))
			  AND type = ANY($3)
		`
		_, execErr := tx.Exec(ctx, query, blockerID, blockedID, socialNotificationTypes)
		return execErr
	})
	if err != nil {
		return fmt.Errorf("handleUserBlocked: delete social notifications failed: %w", err)
	}

	h.log.Info("Block notification cleanup: social notifications removed",
		zap.String("blocker_id", blockerID.String()),
		zap.String("blocked_id", blockedID.String()),
		zap.Int("social_types_count", len(socialNotificationTypes)),
	)

	return nil
}

// handleUserUnfollowed removes the specific "user.followed" notification that was
// created when the follow relationship was established.
//
// Only removes notifications in the actor→recipient direction (unfollow is directional,
// unlike block which is bidirectional).
//
// This handler does NOT create a new notification (unfollow is silent).
func (h *NotificationEventHandler) handleUserUnfollowed(ctx context.Context, payload []byte) error {
	var p NotificationPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return fmt.Errorf("handleUserUnfollowed: unmarshal payload failed: %w", err)
	}

	// actor_id = the user who unfollowed (was the follower)
	// recipient_id = the user who was followed (received the original notification)
	followerID, err := uuid.Parse(p.ActorID)
	if err != nil {
		return fmt.Errorf("handleUserUnfollowed: invalid actor_id: %w", err)
	}

	followedID, err := uuid.Parse(p.RecipientID)
	if err != nil {
		return fmt.Errorf("handleUserUnfollowed: invalid recipient_id: %w", err)
	}

	// Delete only the "user.followed" notification from follower→followed direction.
	err = h.db.WithTx(ctx, func(tx dbpkg.Tx) error {
		query := `
			DELETE FROM notifications
			WHERE actor_id = $1 AND recipient_id = $2 AND type = $3
		`
		_, execErr := tx.Exec(ctx, query, followerID, followedID, "user.followed")
		return execErr
	})
	if err != nil {
		return fmt.Errorf("handleUserUnfollowed: delete follow notification failed: %w", err)
	}

	h.log.Info("Unfollow notification cleanup: user.followed notification removed",
		zap.String("follower_id", followerID.String()),
		zap.String("followed_id", followedID.String()),
	)

	return nil
}
