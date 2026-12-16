package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/interaction/chat/entity"
)

// Repository defines the persistence interface for chat domain.
//
// DESIGN PRINCIPLES:
// - All mutations use db.Tx for transaction safety
// - Cursor-based pagination only (NO OFFSET)
// - Idempotent operations supported
// - No SQL in service layer
type Repository interface {
	// ========================================================================
	// ROOM OPERATIONS
	// ========================================================================

	// CreateRoom creates a new chat room.
	// Returns ErrDuplicateRoom if a room with the same participants and type exists.
	CreateRoom(ctx context.Context, tx interface{}, room *entity.ChatRoom) error

	// CreateRoomIfAbsent inserts the room unless the canonical participant-pair
	// unique index (partial, room_type <> 'support') already covers it, and
	// reports whether the row was inserted. It is implemented with
	// INSERT ... ON CONFLICT DO NOTHING, so a concurrent racing creator can
	// NEVER poison the surrounding transaction with a unique violation — the
	// caller re-fetches the winner in the SAME transaction and continues. This
	// is the room-ensure seam for atomic get-or-create flows.
	CreateRoomIfAbsent(ctx context.Context, tx interface{}, room *entity.ChatRoom) (bool, error)

	// GetRoomByID retrieves a room by ID.
	// Returns ErrRoomNotFound if not found.
	GetRoomByID(ctx context.Context, tx interface{}, roomID uuid.UUID) (*entity.ChatRoom, error)

	// GetRoomByIDForUpdate retrieves a room by ID with a FOR UPDATE lock.
	// Use this to serialize commerce-context mutations that hang off chat.
	GetRoomByIDForUpdate(ctx context.Context, tx interface{}, roomID uuid.UUID) (*entity.ChatRoom, error)

	// GetDirectRoom retrieves a direct room between two users.
	// Returns ErrRoomNotFound if not found.
	GetDirectRoom(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (*entity.ChatRoom, error)

	// ListRoomsByUser lists all rooms where the user is a participant.
	// Uses cursor-based pagination on last_message_at.
	// Returns rooms ordered by last_message_at DESC.
	ListRoomsByUser(
		ctx context.Context,
		tx interface{},
		userID uuid.UUID,
		cursorLastMessageAt *time.Time,
		cursorID *uuid.UUID,
		limit int,
	) ([]*entity.ChatRoom, error)

	// GetRoomByOrderID retrieves a room by linked order ID.
	// Returns ErrRoomNotFound if not found.
	GetRoomByOrderID(ctx context.Context, tx interface{}, orderID uuid.UUID) (*entity.ChatRoom, error)

	// UpdateRoomLastMessageAt updates the last_message_at timestamp.
	UpdateRoomLastMessageAt(ctx context.Context, tx interface{}, roomID uuid.UUID, timestamp time.Time) error

	// UpdateRoomLinkedOrderId updates the room's linked order ID for commerce continuity.
	// This links an order to a chat, enabling order↔chat alignment.
	UpdateRoomLinkedOrderId(ctx context.Context, tx interface{}, roomID uuid.UUID, linkedOrderID *uuid.UUID) error

	// ========================================================================
	// MESSAGE OPERATIONS
	// ========================================================================

	// CreateMessage creates a new chat message.
	// Returns ErrDuplicateMessage if idempotency_key already exists.
	CreateMessage(ctx context.Context, tx interface{}, message *entity.ChatMessage) error

	// GetMessageByID retrieves a message by ID.
	// Returns ErrMessageNotFound if not found.
	GetMessageByID(ctx context.Context, tx interface{}, messageID uuid.UUID) (*entity.ChatMessage, error)

	// ListMessagesByRoom lists messages in a room.
	// Uses cursor-based pagination on (created_at, id).
	// Returns messages ordered by created_at DESC, id DESC.
	ListMessagesByRoom(
		ctx context.Context,
		tx interface{},
		roomID uuid.UUID,
		cursorCreatedAt *time.Time,
		cursorID *uuid.UUID,
		limit int,
	) ([]*entity.ChatMessage, error)

	// GetMessageByIdempotencyKey retrieves a message by (sender_id, idempotency_key).
	//
	// AUTHORITY: actor-scoped. The idempotency key is only meaningful within
	// the sender's own command space — UNIQUE(sender_id, idempotency_key)
	// (migration 000032). A key used by another sender must never be returned.
	// Returns ErrMessageNotFound if not found.
	GetMessageByIdempotencyKey(ctx context.Context, tx interface{}, senderID uuid.UUID, idempotencyKey string) (*entity.ChatMessage, error)

	// ========================================================================
	// MEDIA ASSET OPERATIONS
	//
	// The chat media pipeline is register → upload → attach:
	//   1. CreateMediaAsset registers a PENDING, room-scoped asset; the HTTP
	//      layer presigns the PUT for the returned storage_key.
	//   2. FinalizeMediaAsset + LinkMediaAssetToMessage attach it inside the
	//      send transaction (pending → finalized, has_media set).
	//   3. ListMediaAssetsByMessageIDs hydrates a page of messages in ONE query.
	//   4. CleanupExpiredPendingMediaAssets sweeps uploads that were never
	//      attached — that is what makes "upload lalu batal" cost nothing.
	// ========================================================================

	// CreateMediaAsset registers a pending room-scoped media asset.
	CreateMediaAsset(ctx context.Context, tx interface{}, asset *entity.ChatMediaAsset) error

	// GetMediaAssetsByIDs fetches assets by id. Missing ids are simply absent
	// from the result — the caller decides how to report a gap.
	GetMediaAssetsByIDs(ctx context.Context, tx interface{}, ids []uuid.UUID) ([]*entity.ChatMediaAsset, error)

	// FinalizeMediaAsset flips a PENDING asset to finalized and extends its read
	// lifetime. The UPDATE is guarded by `WHERE status = 'pending'`, so the
	// pending check and the write are atomic: a concurrent attach or sweep can
	// never double-finalize. Returns ErrMediaAssetNotAttachable otherwise.
	FinalizeMediaAsset(ctx context.Context, tx interface{}, assetID uuid.UUID, finalizedAt time.Time) error

	// LinkMediaAssetToMessage records message ↔ asset with its display order.
	LinkMediaAssetToMessage(ctx context.Context, tx interface{}, messageID, assetID uuid.UUID, sortOrder int) error

	// MarkMessageHasMedia sets chat_messages.has_media — the canonical fast flag
	// a room list reads to preview "📷 Foto" without touching the join table.
	MarkMessageHasMedia(ctx context.Context, tx interface{}, messageID uuid.UUID) error

	// ListMediaAssetsByMessageIDs batch-fetches the media of a page of messages
	// and returns it keyed by message id, ordered by sort_order so the client
	// renders in the order the sender arranged them. One query, no N+1. Messages
	// without media are simply absent from the map.
	ListMediaAssetsByMessageIDs(ctx context.Context, tx interface{}, messageIDs []uuid.UUID) (map[uuid.UUID][]*entity.ChatMediaAsset, error)

	// CleanupExpiredPendingMediaAssets marks expired PENDING assets deleted
	// (deletion_reason = 'expired') and returns how many rows were swept.
	// Finalized assets are never touched.
	CleanupExpiredPendingMediaAssets(ctx context.Context, tx interface{}, now time.Time) (int64, error)

	// ========================================================================
	// MODERATION OPERATIONS
	// ========================================================================

	// SoftHideForModeration sets deleted_at/deleted_by/deletion_reason on a message.
	// Idempotent: if message already hidden, returns nil.
	SoftHideForModeration(ctx context.Context, tx interface{}, messageID uuid.UUID, deletedBy uuid.UUID, reason string) error

	// RestoreFromModeration clears deleted_at/deleted_by/deletion_reason.
	// Idempotent: if message not hidden, returns nil.
	RestoreFromModeration(ctx context.Context, tx interface{}, messageID uuid.UUID) error

	// ========================================================================
	// READ STATE OPERATIONS
	// ========================================================================

	// GetReadState retrieves the read state for a room and user.
	// Returns ErrReadStateNotFound if not found.
	GetReadState(ctx context.Context, tx interface{}, roomID, userID uuid.UUID) (*entity.ChatReadState, error)

	// AdvanceReadState is THE ONLY read-cursor writer.
	//
	// It atomically creates the row or moves it forward — never backward — as
	// a single INSERT ... ON CONFLICT DO UPDATE ... WHERE statement. The
	// comparison runs in SQL against the current row version, so two concurrent
	// readers (or a concurrent SendMessage) can never let an older boundary
	// overwrite a newer one. The RETURNING row is the state that actually won.
	// When the candidate does not advance the cursor, the currently stored
	// state is returned unchanged.
	AdvanceReadState(ctx context.Context, tx interface{}, state *entity.ChatReadState) (*entity.ChatReadState, error)

	// ListReadStatesByRoom lists all read states for a room.
	ListReadStatesByRoom(ctx context.Context, tx interface{}, roomID uuid.UUID) ([]*entity.ChatReadState, error)

	// GetUnreadCountByRoomAndUser calculates the unread count for one room and one user.
	//
	// This is a thin delegation to GetUnreadCountsByRoomIDs so that exactly ONE
	// unread-count SQL formula exists in the codebase.
	GetUnreadCountByRoomAndUser(ctx context.Context, tx interface{}, roomID, userID uuid.UUID) (int, error)

	// GetUnreadCountsByRoomIDs calculates the unread count for several rooms for
	// one viewer in a single batch query.
	//
	// CANONICAL unread-count authority: unread = visible (deleted_at IS NULL)
	// messages AFTER the viewer's canonical read boundary
	// `(last_read_at, last_read_message_id)`, excluding muted senders. Every
	// unread consumer (single-room endpoint, send/read flows, room-list badges)
	// resolves through this method.
	GetUnreadCountsByRoomIDs(ctx context.Context, tx interface{}, roomIDs []uuid.UUID, userID uuid.UUID) (map[uuid.UUID]int, error)

	// GetUnreadSummaryByUser returns the server-authoritative unread total for
	// the badge surface: the sum of every visible room's canonical unread count
	// plus how many of those rooms are non-zero.
	//
	// It reuses the SAME unread predicate as GetUnreadCountsByRoomIDs (no second
	// unread formula) and the SAME room-visibility predicate as ListRoomsByUser
	// (rooms blocked in either direction are hidden, without support or
	// order-linked exceptions). Neither number is ever derived on the client.
	GetUnreadSummaryByUser(ctx context.Context, tx interface{}, userID uuid.UUID) (totalUnread int, unreadRoomCount int, err error)
}

// ========================================================================
// DOMAIN ERRORS
// ========================================================================

var (
	// ErrRoomNotFound is returned when a room is not found.
	ErrRoomNotFound = errorString("room not found")

	// ErrDuplicateRoom is returned when a room with the same participants and type exists.
	ErrDuplicateRoom = errorString("room already exists")

	// ErrMessageNotFound is returned when a message is not found.
	ErrMessageNotFound = errorString("message not found")

	// ErrDuplicateMessage is returned when a message with the same idempotency key exists.
	ErrDuplicateMessage = errorString("message already exists")

	// ErrIdempotencyKeyConflict is returned when the same sender reuses an
	// idempotency key for a different command (different command_fingerprint).
	// Same sender + same key + same command is an idempotent replay; same
	// sender + same key + different command is a conflict.
	ErrIdempotencyKeyConflict = errorString("idempotency key already used with a different command")

	// ErrReadStateNotFound is returned when a read state is not found.
	ErrReadStateNotFound = errorString("read state not found")

	// ErrDuplicateReadState is returned when a read state with the same room_id and user_id exists.
	ErrDuplicateReadState = errorString("read state already exists")

	// ErrInvalidRoomType is returned when an invalid room type is provided.
	ErrInvalidRoomType = errorString("invalid room type")

	// ErrInvalidMessageType is returned when an invalid message type is provided.
	ErrInvalidMessageType = errorString("invalid message type")

	// ErrInvalidIdempotencyKey is returned when the idempotency key is empty.
	ErrInvalidIdempotencyKey = errorString("idempotency key cannot be empty")

	// ErrInvalidResourceOccurrence is returned when a message resource
	// occurrence reference violates the communication contract (invalid
	// operation/type, nil id, or a direct-commerce operation on a
	// non-commerce resource type).
	ErrInvalidResourceOccurrence = errorString("invalid resource occurrence")

	// ErrParticipantMismatch is returned when a user is not a participant in a room.
	ErrParticipantMismatch = errorString("user is not a participant in this room")

	// ErrSelfChat is returned when attempting to create a room with the same user twice.
	ErrSelfChat = errorString("cannot create room with same user as both participants")

	// ErrMessageBodyTooLong is returned when the message body exceeds the maximum allowed length.
	ErrMessageBodyTooLong = errorString("message body exceeds maximum allowed length")

	// ErrRateLimited is returned when a rate limit is exceeded.
	ErrRateLimited = errorString("rate limit exceeded")

	// ErrUserBlocked is returned when the recipient has blocked the sender.
	ErrUserBlocked = errorString("cannot send message: recipient has blocked you")

	// ErrAttachmentForSaleNotFound is returned when a For Sale attachment references a non-existent sale.
	ErrAttachmentForSaleNotFound = errorString("attachment For Sale not found")

	// ErrAttachmentAuctionNotFound is returned when an auction attachment references a non-existent auction.
	ErrAttachmentAuctionNotFound = errorString("attachment auction not found")

	// ErrAttachmentPostNotFound is returned when a reference attachment points to a non-existent post.
	ErrAttachmentPostNotFound = errorString("attachment post not found")

	// ErrSharePostOriginalNotPublic is the canonical rejection when a chat
	// share reference points at a Post whose visibility is not public. Being
	// allowed to read the Post (owner/follower) never grants distribution
	// rights; this mirrors the repost rule at the write boundary.
	ErrSharePostOriginalNotPublic = errorString("shared post original must be public")

	// ErrAttachmentOrderNotFound is returned when an order context attachment
	// points to a non-existent order.
	ErrAttachmentOrderNotFound = errorString("attachment order not found")

	// ErrAttachmentRequestNotFound is returned when a reference attachment points to a non-existent request.
	ErrAttachmentRequestNotFound = errorString("attachment request not found")

	// ErrAttachmentProfileNotFound is returned when a reference attachment points to a non-existent or hidden profile.
	ErrAttachmentProfileNotFound = errorString("attachment profile not found")

	// ErrOrderNotFound is returned when LinkOrderToChat references an order that does not exist.
	ErrOrderNotFound = errorString("order not found")

	// ErrOrderOwnershipMismatch is returned when the requesting user is neither
	// the buyer nor the seller of the order being linked.
	ErrOrderOwnershipMismatch = errorString("user is not the buyer or seller of this order")

	// ErrOrderRoomParticipantMismatch is returned when the chat room's two
	// participants do not exactly match the order's buyer and seller.
	ErrOrderRoomParticipantMismatch = errorString("chat room participants do not match order buyer/seller")

	// ErrOrderAlreadyLinkedElsewhere is returned when the order is already
	// linked to a different chat room (an order links to at most one room at a time).
	ErrOrderAlreadyLinkedElsewhere = errorString("order is already linked to a different chat room")

	// Resource-authority sentinels are shared across chat adapters and the
	// application layer for resource-occurrence authorization decisions.
	ErrResourceNotFound      = errorString("resource not found")
	ErrResourceNotAccessible = errorString("resource not accessible")
	ErrResourceNotPromotable = errorString("resource not promotable")

	// ------ Chat media asset sentinels (register → upload → attach) ------

	// ErrMediaAssetNotFound is returned when a referenced chat media asset does
	// not exist.
	ErrMediaAssetNotFound = errorString("chat media asset not found")

	// ErrMediaAssetForbidden is returned when a media asset belongs to another
	// room or was uploaded by another user — the ownership rule that makes
	// reusing someone else's storage_key impossible.
	ErrMediaAssetForbidden = errorString("chat media asset is not owned by this room participant")

	// ErrMediaAssetNotAttachable is returned when an asset can no longer be
	// attached: it is not pending anymore (already attached or swept) or its
	// upload window expired.
	ErrMediaAssetNotAttachable = errorString("chat media asset can no longer be attached")

	// ErrTooManyMediaAssets is returned when a message carries more media than
	// the product cap allows.
	ErrTooManyMediaAssets = errorString("message carries too many media assets")

	// ErrMediaContentTypeRejected is returned when an upload MIME type is not in
	// the canonical chat media vocabulary.
	ErrMediaContentTypeRejected = errorString("chat media content type is not allowed")

	// ErrMediaSizeExceeded is returned when a declared file size exceeds the
	// per-type ceiling.
	ErrMediaSizeExceeded = errorString("chat media file is too large")
)

// errorString is a string type that implements error.
type errorString string

func (e errorString) Error() string {
	return string(e)
}
