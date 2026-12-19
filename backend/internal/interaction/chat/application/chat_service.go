package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"time"

	"github.com/google/uuid"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	infraRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/realtime"
	socialRepo "github.com/hishumi/backend/internal/social/graph"
	infraSocialRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/rate"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

const (
	// MaxMessageBodyLength is the maximum allowed length for a message body.
	MaxMessageBodyLength = 5000
)

// AccountStatusChecker is the service-layer interface for account status enforcement.
// The service re-checks independently of middleware — neither layer alone is sufficient.
type AccountStatusChecker interface {
	EnsureActive(ctx context.Context, userID uuid.UUID) error
}

// ChatModerationRoomUpdater is the moderation-facing service contract.
//
// The moderation worker calls into this service so hide/restore mutations can
// keep room-list projections in sync with a single transaction boundary.
type ChatModerationRoomUpdater interface {
	SoftHideForModeration(ctx context.Context, tx db.Tx, messageID uuid.UUID, deletedBy uuid.UUID, reason, moderationKey string) error
	RestoreFromModeration(ctx context.Context, tx db.Tx, messageID uuid.UUID, moderationKey string) error
}

// ChatMetrics defines the interface for chat-related metrics.
type ChatMetrics interface {
	RecordChatMessage()
	RecordChatRateLimited()
}

// OrderOwnershipReader is the minimal order-domain contract needed to
// validate order/room ownership before a manual order-link mutation
// (LinkOrderToChat). Kept narrow — buyer/seller IDs only — to preserve the
// chat/order domain boundary described in STRICT BOUNDARY RULES above.
type OrderOwnershipReader interface {
	GetOrderParticipants(ctx context.Context, tx db.Tx, orderID uuid.UUID) (buyerID, sellerID uuid.UUID, err error)
}

// ChatNotificationReadSyncer is the minimal notification-domain contract
// needed so marking a room read ALSO completes the chat notifications that
// represent unread chat activity for that room — in the SAME transaction as
// the chat read-state upsert.
//
// SCOPE INVARIANT: the implementation must only affect chat-message
// notifications belonging to (recipient, room). It must never touch other
// notification types or other rooms. Chat and Notification keep their
// separate unread authorities; this sync only makes one user action
// (reading a room) converge both domains atomically.
// ChatNotificationReadSyncer completes the chat notifications that are
// COVERED by one canonical read boundary. It must never mark a notification
// for a message that lies after the boundary.
type ChatNotificationReadSyncer interface {
	MarkChatRoomNotificationsRead(
		ctx context.Context,
		tx db.Tx,
		recipientID, roomID uuid.UUID,
		readAt time.Time,
		readMessageID *uuid.UUID,
	) error
}

// Service handles chat domain business logic.
//
// STRICT BOUNDARY RULES:
// - NO direct financial mutations
// - NO ledger modifications
// - NO trade/offer/withdraw mutations
// - Emits outbox events for notification delivery
// - Idempotent message sending
// - Cursor-based pagination only (NO OFFSET)
type Service struct {
	db                     Transactor
	repo                   chatRepo.Repository
	socialRepo             socialRepo.SocialRepository
	outboxRepo             OutboxInserter
	rateLimiter            *rate.RateLimiter
	metrics                ChatMetrics                             // Optional metrics collector
	statusChecker          AccountStatusChecker                    // Account status enforcement (service-layer authority)
	orderReader            OrderOwnershipReader                    // Order buyer/seller lookup for LinkOrderToChat authorization
	log                    *zap.Logger                             // Optional logger for warnings
	commerceRefValidator   commerceResponse.Validator              // Validates commerce resource references for display
	chatReferenceValidator commerceResponse.ChatReferenceValidator // Enforces persisted Chat audience for For Sale references
	// occurrenceFallbacks builds the server-side display fallback snapshot
	// persisted alongside a message resource occurrence. It is a
	// communication-surface representation only — never business authority.
	occurrenceFallbacks *OccurrenceFallbackBuilders
	// postShareVisibilityReader is the canonical read authority used to reject
	// chat shares of non-public Posts. Narrow on purpose; see the interface.
	postShareVisibilityReader PostShareVisibilityReader
	// chatNotificationReadSyncer completes the room's chat notifications
	// inside the MarkAsRead transaction (optional; nil keeps chat-only
	// behavior for tests that do not exercise notification sync).
	chatNotificationReadSyncer ChatNotificationReadSyncer
}

// OutboxInserter defines the interface for inserting outbox events.
type OutboxInserter interface {
	Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error
}

// Transactor represents the ability to execute functions within transactions.
type Transactor interface {
	WithTx(ctx context.Context, fn func(tx db.Tx) error) error
}

// NewService creates a new chat service.
func NewService(
	db Transactor,
	repo chatRepo.Repository,
	socialRepo socialRepo.SocialRepository,
	outboxRepo OutboxInserter,
	rateLimiter *rate.RateLimiter,
	metrics ChatMetrics,
	statusChecker AccountStatusChecker,
	orderReader OrderOwnershipReader,
	log *zap.Logger,
) *Service {
	return &Service{
		db:                        db,
		repo:                      repo,
		socialRepo:                socialRepo,
		outboxRepo:                outboxRepo,
		rateLimiter:               rateLimiter,
		metrics:                   metrics,
		statusChecker:             statusChecker,
		orderReader:               orderReader,
		log:                       log,
		postShareVisibilityReader: dbPostShareVisibilityReader{},
	}
}

// SetCommerceReferenceValidator injects the canonical Commerce Response resource
// reference validator. Must be called before any SendMessage requests that may
// include commerce attachment references.
func (s *Service) SetCommerceReferenceValidator(v interface{}) {
	if validator, ok := v.(commerceResponse.Validator); ok {
		s.commerceRefValidator = validator
	}
	if chatValidator, ok := v.(commerceResponse.ChatReferenceValidator); ok {
		s.chatReferenceValidator = chatValidator
	}
}

// SetOccurrenceFallbackBuilders injects the server-side display fallback
// builders used when persisting a message resource occurrence. The builders
// produce communication-surface snapshots only — no Commerce business state.
func (s *Service) SetOccurrenceFallbackBuilders(b *OccurrenceFallbackBuilders) {
	s.occurrenceFallbacks = b
}

// SetPostShareVisibilityReader injects the Post visibility authority used by
// the public-only chat-share gate. Production wiring gets the DB reader from
// NewService; this setter exists for tests and alternate compositions.
func (s *Service) SetPostShareVisibilityReader(r PostShareVisibilityReader) {
	s.postShareVisibilityReader = r
}

// SetChatNotificationReadSyncer injects the notification-domain sync used by
// MarkAsRead so one room-read action atomically completes the room's chat
// notifications. Must be called during boot wiring (production); tests that
// do not exercise notification sync may leave it nil.
func (s *Service) SetChatNotificationReadSyncer(syncer ChatNotificationReadSyncer) {
	s.chatNotificationReadSyncer = syncer
}

// NewServiceWithDefaults creates a chat service with the default repository.
func NewServiceWithDefaults(
	db Transactor,
	outboxRepo OutboxInserter,
	rateLimiter *rate.RateLimiter,
	metrics ChatMetrics,
	statusChecker AccountStatusChecker,
	orderReader OrderOwnershipReader,
	log *zap.Logger,
) *Service {
	service := NewService(
		db,
		infraRepo.NewChatRepository(),
		infraSocialRepo.NewSocialRepository(),
		outboxRepo,
		rateLimiter,
		metrics,
		statusChecker,
		orderReader,
		log,
	)
	// The default fallback builders are self-contained SQL builders (no
	// injected domain dependencies), so the production/default wiring can
	// always supply server-built display snapshots.
	service.occurrenceFallbacks = NewDefaultOccurrenceFallbackBuilders()
	return service
}

// ========================================================================
// ROOM OPERATIONS
// ========================================================================

// GetOrCreateDirectRoom gets or creates a direct room between two users.
//
// Transaction flow:
// 1. BEGIN
// 2. Try to get existing direct room
// 3. If not found, create new room
// 4. COMMIT
//
// Business rules:
//   - Users must be different (no self-chat)
//   - One room per user pair for direct type
//   - Participants are stored in sorted order
//   - Room-level commerce context is NOT stored (commerce/resource references
//     live at the message level); order ↔ chat continuity is carried by
//     linked_order_id only.
//   - BLOCK ENFORCEMENT: If creating room and target user has blocked requester, return error
func (s *Service) GetOrCreateDirectRoom(
	ctx context.Context,
	userA, userB uuid.UUID,
) (*chatEntity.ChatRoom, error) {
	if userA == userB {
		return nil, chatRepo.ErrSelfChat
	}

	// Account status enforcement: requester must be active.
	// Service re-checks independently of RequireActiveAccount middleware.
	if s.statusChecker != nil {
		if err := s.statusChecker.EnsureActive(ctx, userA); err != nil {
			return nil, err
		}
	}

	// Rate limit: 10 room creations per minute per user
	key := fmt.Sprintf("chat:room:%s", userA.String())
	if !s.rateLimiter.Allow(key, 10, 1*time.Minute) {
		return nil, chatRepo.ErrRateLimited
	}

	// Block enforcement: bilateral, no exceptions. If either user has blocked
	// the other, room creation is denied — including For Sale-initiated rooms.
	// The pair lock is acquired first and the check and the creation share one
	// transaction, so a block committing concurrently cannot slip between them.
	var room *chatEntity.ChatRoom
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		if err := s.socialRepo.AcquireFollowLock(ctx, tx, userA, userB); err != nil {
			return fmt.Errorf("failed to acquire block check lock: %w", err)
		}
		blocked, err := s.socialRepo.ExistsBlock(ctx, tx, userA, userB)
		if err != nil {
			return fmt.Errorf("failed to check block: %w", err)
		}
		if blocked {
			return chatRepo.ErrUserBlocked
		}

		var created bool
		room, created, err = s.getOrCreateDirectRoomTx(ctx, tx, userA, userB)
		if err != nil {
			return err
		}
		if created {
			if err := s.emitChatRoomCreatedEvents(ctx, tx, room); err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	return room, nil
}

// getOrCreateDirectRoomTx is the internal transaction-aware version of GetOrCreateDirectRoom.
// This allows external services to call this method within their own transaction.
//
// IMPORTANT: This method does NOT manage its own transaction.
// The caller must provide a valid tx from an ongoing transaction.
func (s *Service) getOrCreateDirectRoomTx(
	ctx context.Context,
	tx db.Tx,
	userA, userB uuid.UUID,
) (*chatEntity.ChatRoom, bool, error) {
	// Try to get existing room first
	existingRoom, err := s.repo.GetDirectRoom(ctx, tx, userA, userB)
	if err == nil {
		return existingRoom, false, nil
	}
	if err != chatRepo.ErrRoomNotFound {
		return nil, false, fmt.Errorf("failed to get direct room: %w", err)
	}

	// Room doesn't exist, create new one. CreateRoomIfAbsent absorbs a
	// concurrent racing creator via ON CONFLICT DO NOTHING (a raised unique
	// violation would abort this transaction and make recovery impossible),
	// so on a lost race we simply re-fetch the winner and continue.
	newRoom := chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, userA, userB)

	created, err := s.repo.CreateRoomIfAbsent(ctx, tx, newRoom)
	if err != nil {
		return nil, false, fmt.Errorf("failed to create room: %w", err)
	}
	if !created {
		existingRoom, fetchErr := s.repo.GetDirectRoom(ctx, tx, userA, userB)
		if fetchErr != nil {
			return nil, false, fmt.Errorf("room created by another request but fetch failed: %w", fetchErr)
		}
		return existingRoom, false, nil
	}

	return newRoom, true, nil
}

// FindDirectRoom resolves the EXISTING direct room between two users. It is
// strictly READ-ONLY: a missing pair yields ErrRoomNotFound and NEVER creates
// a room. This is the conversation-open resolution authority for clients that
// enter chat by user id (profile, new-chat picker, commerce opener): opening a
// conversation must not, by itself, persist anything.
func (s *Service) FindDirectRoom(ctx context.Context, userA, userB uuid.UUID) (*chatEntity.ChatRoom, error) {
	if userA == userB {
		return nil, chatRepo.ErrSelfChat
	}

	var room *chatEntity.ChatRoom
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		room, err = s.repo.GetDirectRoom(ctx, tx, userA, userB)
		return err
	})
	if err != nil {
		return nil, err
	}
	return room, nil
}

// SendDirectMessage is the CANONICAL first-message path for a direct
// conversation addressed by user id instead of room id.
//
// LIFECYCLE CONTRACT: a direct conversation becomes persistent exactly when
// its first message is accepted — never when a chat surface is opened. Inside
// ONE transaction this method get-or-creates the direct room (if absent),
// emits chat.room.created when the room was provisioned, and persists the
// message through the SAME canonical persistMessage body used by room-scoped
// sends (idempotency, block enforcement, media, resource occurrences, outbox
// effects). Either both the room and the message commit, or neither does —
// a failed or abandoned send can never leave a phantom empty conversation.
//
// Concurrency: concurrent first sends between the same pair converge on ONE
// room through the (participant_a, participant_b, room_type) unique index
// (getOrCreateDirectRoomTx's ErrDuplicateRoom recovery), and converge on ONE
// message through the actor-scoped (sender_id, idempotency_key) authority.
func (s *Service) SendDirectMessage(
	ctx context.Context,
	senderID, recipientID uuid.UUID,
	messageType chatEntity.MessageType,
	body *string,
	attachmentJSON map[string]interface{},
	idempotencyKey string,
	mediaAssetIDs []uuid.UUID,
	resourceOccurrence *chatEntity.ResourceOccurrenceIdentity,
) (*chatEntity.ChatMessage, *chatEntity.ChatRoom, error) {
	if senderID == recipientID {
		return nil, nil, chatRepo.ErrSelfChat
	}

	if err := s.validateMessageSend(ctx, senderID, messageType, body, attachmentJSON, mediaAssetIDs, resourceOccurrence, idempotencyKey); err != nil {
		return nil, nil, err
	}

	var message *chatEntity.ChatMessage
	var room *chatEntity.ChatRoom
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Resolve the pair's room. The room-creation rate limit applies ONLY
		// when this send would provision a new room — messaging through
		// existing rooms is governed by the message rate limits alone.
		existing, findErr := s.repo.GetDirectRoom(ctx, tx, senderID, recipientID)
		created := false
		switch {
		case findErr == nil:
			room = existing
		case findErr == chatRepo.ErrRoomNotFound:
			// Same 10/min per-sender creation budget as the explicit
			// get-or-create endpoint, so the atomic path cannot become a
			// room-provisioning rate-limit bypass.
			rateKey := fmt.Sprintf("chat:room:%s", senderID.String())
			if !s.rateLimiter.Allow(rateKey, 10, 1*time.Minute) {
				return chatRepo.ErrRateLimited
			}
			var err error
			room, created, err = s.getOrCreateDirectRoomTx(ctx, tx, senderID, recipientID)
			if err != nil {
				return err
			}
			if created {
				if err := s.emitChatRoomCreatedEvents(ctx, tx, room); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("failed to get direct room: %w", findErr)
		}

		var err error
		message, err = s.persistMessage(ctx, tx, room.ID, senderID, messageType, body, attachmentJSON, idempotencyKey, mediaAssetIDs, resourceOccurrence, true, recipientID)
		return err
	})
	if err != nil {
		return nil, nil, err
	}

	if s.metrics != nil {
		s.metrics.RecordChatMessage()
	}
	return message, room, nil
}

// NOTE: GetOrCreateNegotiationRoom (and its private helper
// getOrCreateNegotiationRoomTx) were removed in PASS_12B. As of PASS_8A,
// negotiation proposal/counter messages route directly into the buyer/seller's
// existing direct room via chat_room_id persisted on the negotiation session
// (see negotiation_service.go) — no separate room_type='negotiation' room is
// ever created anymore. The removed methods had zero production callers.
// RoomTypeNegotiation and the Postgres 'negotiation' enum value are
// intentionally retained to correctly read back any pre-existing rows.

// CreateSupportTicketRoom creates a NEW support conversation for exactly one
// support ticket.
//
// CANONICAL INVARIANT: one ticket = one support room. There is no
// get-or-create and no per-user coalescing — every ticket creation provisions
// its own room.
//
// SUPPORT BOUNDARY: support rooms have a single human participant (the ticket
// owner). Agent-side read/write is authorized by the Support domain and flows
// through the bounded support message seam below, so no agent is modelled as a
// chat participant.
func (s *Service) CreateSupportTicketRoom(ctx context.Context, ownerID uuid.UUID) (*chatEntity.ChatRoom, error) {
	var room *chatEntity.ChatRoom
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		room = chatEntity.NewSupportRoom(ownerID)
		if err := s.repo.CreateRoom(ctx, tx, room); err != nil {
			return fmt.Errorf("failed to create support room: %w", err)
		}
		if err := s.emitChatRoomCreatedEvents(ctx, tx, room); err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	return room, nil
}

// SystemMessageNotification selects the durable notification effect emitted in
// the SAME transaction as a system message. It lets a caller use an existing
// business notification contract (for example negotiation.cancelled) instead
// of the default chat_message notification, whose dedupe is per room rather
// than per obligation.
type SystemMessageNotification struct {
	EventType      string
	Payload        any
	IdempotencyKey string
}

// SendSystemMessage sends a system message to a room on behalf of a REAL
// actor. The caller MUST supply a deterministic idempotency key that is stable
// across retries of the same delivery obligation. A duplicate delivery (same
// sender + key) is treated as success: the message is already persisted.
//
// ROOT-CAUSE FIX (for_sale.sold wiring): the previous contract used
// sender_id = uuid.Nil for system messages, but chat_messages.sender_id is
// NOT NULL with an FK to users — every call failed at FK enforcement, which
// is why the sole caller (the negotiation lifecycle consumer) never worked
// end to end.
//
// Transaction flow (ONE transaction):
// 1. BEGIN
// 2. Verify room exists
// 3. Create system message (message_type = 'system', sender = actor)
// 4. Update room's last_message_at + sender read state
// 5. Emit the canonical realtime effect (per-viewer chat.room.updated)
// 6. Emit the caller-selected notification event (or default chat notification)
// 7. COMMIT
//
// FANOUT RECOVERY: steps 3-6 commit together. Realtime and push are then
// delivered by their own canonical outbox consumers. A crash before either
// consumer runs leaves the durable event rows in place; a crash after message
// commit cannot delete the message.
//
// IDEMPOTENCY: chat_messages has UNIQUE(sender_id, idempotency_key) (migration
// 000032). CreateMessage uses ON CONFLICT DO NOTHING and returns
// ErrDuplicateMessage when the row already exists; this method converts that
// outcome to success because it means the exact obligation was already
// delivered. On the duplicate path the fanout events are NOT re-emitted,
// because the original transaction already emitted them atomically.
//
// Business rules:
//   - No rate limit (system messages)
//   - Bilateral block enforcement: a system message attributed to a real
//     participant is communication on that party's behalf and must not
//     bypass human block enforcement (truth 4F-3B #12). Denial rolls back
//     the message and its notification atomically; the outbox consumer
//     retries per the established retry/DLQ policy.
//   - senderID is the real participant the system speaks for (message
//     attribution for the reader); message_type='system' is the authoritative
//     system-authored signal for renderers, never sender_id.
//   - message_type is always 'system'
func (s *Service) SendSystemMessage(
	ctx context.Context,
	roomID uuid.UUID,
	senderID uuid.UUID,
	body string,
	idempotencyKey string,
	notification *SystemMessageNotification,
) error {
	// Validate body
	if body == "" {
		return fmt.Errorf("system message body cannot be empty")
	}
	if len(body) > MaxMessageBodyLength {
		return chatRepo.ErrMessageBodyTooLong
	}
	if idempotencyKey == "" {
		return fmt.Errorf("system message idempotency key cannot be empty")
	}
	if notification != nil {
		if notification.EventType == "" {
			return fmt.Errorf("system message notification event type cannot be empty")
		}
		if notification.IdempotencyKey == "" {
			return fmt.Errorf("system message notification idempotency key cannot be empty")
		}
	}

	return s.db.WithTx(ctx, func(tx db.Tx) error {
		// Verify room exists
		room, err := s.repo.GetRoomByID(ctx, tx, roomID)
		if err != nil {
			return fmt.Errorf("room not found: %w", err)
		}

		// Block enforcement: bilateral, no exceptions. A system message
		// speaks for a real participant; it must not become a bypass for
		// communication denied to that party directly.
		otherID := room.OtherParticipant(senderID)
		if err := s.socialRepo.AcquireFollowLock(ctx, tx, senderID, otherID); err != nil {
			return fmt.Errorf("failed to acquire block check lock: %w", err)
		}
		blocked, err := s.socialRepo.ExistsBlock(ctx, tx, senderID, otherID)
		if err != nil {
			return fmt.Errorf("failed to check block: %w", err)
		}
		if blocked {
			return chatRepo.ErrUserBlocked
		}

		systemMessage := chatEntity.NewSystemMessage(roomID, senderID, body, idempotencyKey)

		if err := s.repo.CreateMessage(ctx, tx, systemMessage); err != nil {
			if errors.Is(err, chatRepo.ErrDuplicateMessage) {
				// The same delivery obligation was already committed. This is
				// the idempotent success path; the original tx already emitted
				// the realtime and notification events.
				return nil
			}
			return fmt.Errorf("failed to create system message: %w", err)
		}

		// Update room's last_message_at
		if err := s.repo.UpdateRoomLastMessageAt(ctx, tx, roomID, systemMessage.CreatedAt); err != nil {
			return fmt.Errorf("failed to update room last_message_at: %w", err)
		}

		// The system message is attributed to a real participant; mark it read
		// for that participant exactly like a normal send (same monotonic
		// writer, so it can never lower a newer cursor).
		readState := chatEntity.NewChatReadState(roomID, senderID, systemMessage.CreatedAt, &systemMessage.ID)
		if _, err := s.repo.AdvanceReadState(ctx, tx, readState); err != nil {
			return fmt.Errorf("failed to advance system message read state: %w", err)
		}

		if err := s.emitChatMessageRealtimeEffects(ctx, tx, room, systemMessage); err != nil {
			return err
		}

		if notification != nil {
			if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(notification.EventType, uuid.Nil, notification.Payload, notification.IdempotencyKey)); err != nil {
				return fmt.Errorf("insert system message notification event failed: %w", err)
			}
		} else {
			if err := s.emitChatMessageNotification(ctx, tx, room, systemMessage, senderID); err != nil {
				return err
			}
		}

		return nil
	})
}

// SendSupportMessage persists a support conversation message on behalf of an
// authenticated actor (the ticket owner or an authorized support agent).
//
// SUPPORT BOUNDARY: unlike SendMessage it does NOT require chat participation,
// because support-room authorization is owned by the Support domain and is
// enforced there (ticket ownership for users, capability + assignment for
// agents) before this method is ever called. The real actor ID is always
// persisted as the message sender — human replies are never represented as
// system messages.
//
// BLOCK ENFORCEMENT: bilateral between sender and recipientID. The caller
// (Support domain) passes the other human explicitly: the ticket owner for
// agent sends, the assigned admin for owner sends. uuid.Nil preserves the
// documented residual that an owner send on an unassigned ticket has no
// fixed counterpart — no identity is invented. Pair lock + check share the
// send transaction.
//
// Routing: messages are ordinary chat_messages in a support room, so the
// canonical Chat transport (realtime fanout, ordering, pagination) is reused.
// Support rooms emit no chat notifications; Support owns notification.
func (s *Service) SendSupportMessage(
	ctx context.Context,
	roomID, senderID uuid.UUID,
	body string,
	idempotencyKey string,
	// recipientID is the other human in the support conversation.
	recipientID uuid.UUID,
) (*chatEntity.ChatMessage, error) {
	return s.sendMessage(
		ctx,
		roomID,
		senderID,
		chatEntity.MessageTypeText,
		&body,
		nil,
		idempotencyKey,
		nil, // support replies carry no media attachments
		nil,
		false,
		recipientID,
	)
}

// ListSupportMessages lists messages in a support room for an authorized
// support actor (ticket owner or support agent).
//
// SUPPORT BOUNDARY: chat participation is intentionally NOT checked here.
// Support-room authorization is owned by the Support domain, which calls this
// only after verifying ticket ownership (user) or capability + assignment
// (agent). Standard rooms must use ListMessages, which enforces participation.
func (s *Service) ListSupportMessages(
	ctx context.Context,
	roomID uuid.UUID,
	cursorCreatedAt *time.Time,
	cursorID *uuid.UUID,
	limit int,
) ([]*chatEntity.ChatMessage, error) {
	var messages []*chatEntity.ChatMessage
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Verify the room exists and is a support room — never let this seam
		// read a non-support conversation by accident.
		room, err := s.repo.GetRoomByID(ctx, tx, roomID)
		if err != nil {
			return fmt.Errorf("room not found: %w", err)
		}
		if room.RoomType != chatEntity.RoomTypeSupport {
			return chatRepo.ErrParticipantMismatch
		}

		messages, err = s.repo.ListMessagesByRoom(ctx, tx, roomID, cursorCreatedAt, cursorID, limit)
		return err
	})

	if err != nil {
		return nil, err
	}

	return messages, nil
}

// GetRoom retrieves a room by ID.
func (s *Service) GetRoom(ctx context.Context, roomID uuid.UUID) (*chatEntity.ChatRoom, error) {
	var room *chatEntity.ChatRoom
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		room, err = s.repo.GetRoomByID(ctx, tx, roomID)
		return err
	})

	if err != nil {
		return nil, err
	}

	return room, nil
}

// GetRoomByOrderID retrieves a room by linked order ID.
func (s *Service) GetRoomByOrderID(ctx context.Context, orderID uuid.UUID) (*chatEntity.ChatRoom, error) {
	var room *chatEntity.ChatRoom
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		room, err = s.repo.GetRoomByOrderID(ctx, tx, orderID)
		return err
	})

	if err != nil {
		return nil, err
	}

	return room, nil
}

// IsBlockedPair reports whether a bidirectional block exists between two
// users. Read-path enforcement (room/message/list visibility) goes through
// this single authority so handler tests can stub the social repository
// instead of requiring a database.
func (s *Service) IsBlockedPair(ctx context.Context, userA, userB uuid.UUID) (bool, error) {
	var blocked bool
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		blocked, err = s.socialRepo.ExistsBlock(ctx, tx, userA, userB)
		return err
	})
	if err != nil {
		return false, err
	}
	return blocked, nil
}

// ListRoomsByUser lists all rooms where the user is a participant.
//
// Uses cursor-based pagination on (last_message_at, id).
// Returns rooms ordered by last_message_at DESC.
func (s *Service) ListRoomsByUser(
	ctx context.Context,
	userID uuid.UUID,
	cursorLastMessageAt *time.Time,
	cursorID *uuid.UUID,
	limit int,
) ([]*chatEntity.ChatRoom, error) {
	var rooms []*chatEntity.ChatRoom
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		rooms, err = s.repo.ListRoomsByUser(ctx, tx, userID, cursorLastMessageAt, cursorID, limit)
		return err
	})

	if err != nil {
		return nil, err
	}

	return rooms, nil
}

// AutoLinkOrderToDirectRoom ensures the canonical buyer↔seller direct room
// exists and sets its linked_order_id to the new order (LATEST ACTIVE ORDER
// RULE). This is the consumer-side counterpart of the
// order.chat_link_requested outbox event — see
// internal/commerce/order/application/order_creation_service.go.
//
// CONTRACT:
//   - Idempotent end-state. Replaying the same event produces the same row
//     state. UNIQUE (participant_a, participant_b, room_type) prevents
//     duplicate rooms; setting linked_order_id to the same value is a no-op.
//   - Single internal transaction. Either both room ensure + link succeed, or
//     neither. Caller (consumer handler) does NOT need to wrap this in its own
//     tx.
//   - Returns nil on success. On error, the outbox worker treats it as a
//     retryable failure and re-delivers per the retry / DLQ policy.
//
// NOTE: This is the ONLY entry point for order-driven direct-room linkage.
// Order creation MUST NOT mutate chat_rooms directly; doing so would cross
// the commerce/chat domain authority boundary (RUNTIME-INVARIANTS §1.2).
func (s *Service) AutoLinkOrderToDirectRoom(
	ctx context.Context,
	buyerID, sellerID, orderID uuid.UUID,
) (*chatEntity.ChatRoom, error) {
	if buyerID == sellerID {
		return nil, chatRepo.ErrSelfChat
	}

	var room *chatEntity.ChatRoom
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Block enforcement: order-driven linkage must not create or link a
		// room for a blocked pair (truth 4F-3B #5/#8). Denial surfaces as a
		// retryable outbox error so the link lands after unblock.
		if err := s.socialRepo.AcquireFollowLock(ctx, tx, buyerID, sellerID); err != nil {
			return fmt.Errorf("failed to acquire block check lock: %w", err)
		}
		blocked, err := s.socialRepo.ExistsBlock(ctx, tx, buyerID, sellerID)
		if err != nil {
			return fmt.Errorf("failed to check block: %w", err)
		}
		if blocked {
			return chatRepo.ErrUserBlocked
		}

		// Step 1: Ensure the canonical direct room exists. Room-level commerce
		// context is not stored; the room carries only linked_order_id.
		ensured, created, err := s.getOrCreateDirectRoomTx(ctx, tx, buyerID, sellerID)
		if err != nil {
			return fmt.Errorf("ensure direct room: %w", err)
		}

		// Step 2: Set linked_order_id. Idempotent: same orderID → same state.
		// LATEST ACTIVE ORDER RULE is preserved because this overwrites any
		// previous linkage; that is the same semantics the inline path had.
		if err := s.repo.UpdateRoomLinkedOrderId(ctx, tx, ensured.ID, &orderID); err != nil {
			return fmt.Errorf("update linked_order_id: %w", err)
		}

		// Reload to return the post-update state.
		reloaded, err := s.repo.GetRoomByID(ctx, tx, ensured.ID)
		if err != nil {
			return fmt.Errorf("reload room: %w", err)
		}
		room = reloaded

		if created {
			if err := s.emitChatRoomCreatedEvents(ctx, tx, room); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return room, nil
}

func (s *Service) emitChatRoomCreatedEvents(ctx context.Context, tx db.Tx, room *chatEntity.ChatRoom) error {
	cards := s.roomEventParticipantCards(ctx, tx, room)
	for _, recipientID := range []uuid.UUID{room.ParticipantA, room.ParticipantB} {
		if recipientID == uuid.Nil {
			continue
		}

		payload := buildChatRoomCreatedOutboxPayload(
			room,
			recipientID,
			recipientID,
			roomEventOtherUserCard(cards, room, recipientID),
		)
		idempotencyKey := fmt.Sprintf("chat.room.created.%s.%s", room.ID.String(), recipientID.String())
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(realtime.EventTypeChatRoomCreated, uuid.Nil, payload, idempotencyKey)); err != nil {
			return fmt.Errorf("insert room.created outbox event failed: %w", err)
		}
	}
	return nil
}

// LinkOrderToChat links an order to a chat room for commerce continuity.
//
// Transaction flow:
//  1. BEGIN
//  2. Verify room exists and requesting user is a participant
//  3. Verify order exists and requesting user is its buyer or seller
//  4. Verify the room's two participants exactly match the order's buyer/seller
//     (rejects linking an unrelated order into an unrelated room)
//  5. Verify the order isn't already linked to a different room
//  6. Update room's linked_order_id
//  7. COMMIT
//
// Business rules:
//   - Order must belong to a room participant AND the room's counterparty must
//     be the order's other party — the room and order must describe the same
//     buyer/seller pair. This is the authorization boundary for this mutation;
//     see PASS_6A / F1.
//   - Supports linking orders created from chat or navigating from order detail
//   - LATEST ACTIVE ORDER RULE: a room's linked_order_id may be replaced by a
//     newer order between the same pair over time, but at any instant an order
//     is linked to at most one room.
func (s *Service) LinkOrderToChat(
	ctx context.Context,
	roomID, orderID, requestingUserID uuid.UUID,
) (*chatEntity.ChatRoom, error) {
	var room *chatEntity.ChatRoom
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		room, err = s.repo.GetRoomByID(ctx, tx, roomID)
		if err != nil {
			return fmt.Errorf("room not found: %w", err)
		}

		// Verify requesting user is a participant
		if !room.HasParticipant(requestingUserID) {
			return chatRepo.ErrParticipantMismatch
		}

		// Block enforcement: linking under an active block must not reopen
		// communication (truth 4F-3B #8). The room pair is known, so the
		// bilateral check applies directly.
		otherID := room.OtherParticipant(requestingUserID)
		if err := s.socialRepo.AcquireFollowLock(ctx, tx, requestingUserID, otherID); err != nil {
			return fmt.Errorf("failed to acquire block check lock: %w", err)
		}
		blocked, err := s.socialRepo.ExistsBlock(ctx, tx, requestingUserID, otherID)
		if err != nil {
			return fmt.Errorf("failed to check block: %w", err)
		}
		if blocked {
			return chatRepo.ErrUserBlocked
		}

		if s.orderReader == nil {
			return fmt.Errorf("chat: order ownership reader not configured")
		}
		buyerID, sellerID, err := s.orderReader.GetOrderParticipants(ctx, tx, orderID)
		if err != nil {
			return chatRepo.ErrOrderNotFound
		}

		// Requesting user must be the buyer or seller of the order being linked.
		if requestingUserID != buyerID && requestingUserID != sellerID {
			return chatRepo.ErrOrderOwnershipMismatch
		}

		// The room's two participants must exactly match the order's buyer and
		// seller — a room with an unrelated third party must not be able to
		// claim an order it has no relationship to.
		if !room.HasParticipant(buyerID) || !room.HasParticipant(sellerID) {
			return chatRepo.ErrOrderRoomParticipantMismatch
		}

		// An order links to at most one room at a time. If it's already linked
		// to a different room, reject rather than silently creating a second
		// mapping (which would make order→room lookup non-deterministic).
		if existingRoom, err := s.repo.GetRoomByOrderID(ctx, tx, orderID); err == nil && existingRoom != nil && existingRoom.ID != roomID {
			return chatRepo.ErrOrderAlreadyLinkedElsewhere
		}

		// Update linked_order_id (LATEST ACTIVE ORDER RULE)
		if err := s.repo.UpdateRoomLinkedOrderId(ctx, tx, roomID, &orderID); err != nil {
			return fmt.Errorf("failed to link order: %w", err)
		}

		// Reload room to get updated state
		room, err = s.repo.GetRoomByID(ctx, tx, roomID)
		return err
	})

	if err != nil {
		return nil, err
	}

	return room, nil
}

// ========================================================================
// MESSAGE OPERATIONS
// ========================================================================

// SendMessage sends a message to a room.
//
// Transaction flow:
// 1. BEGIN
// 2. Validate room exists and user is participant
// 3. Check for duplicate by idempotency key
// 4. Create message
// 5. Update room's last_message_at
// 6. Upsert read state for sender
// 7. Emit outbox event
// 8. COMMIT
//
// Business rules:
//   - Idempotency key is required
//   - Sender must be a room participant
//   - Returns existing message if duplicate (idempotent)
//   - BLOCK ENFORCEMENT: bilateral, no exceptions (support rooms and
//     order-linked rooms included). Pair lock + check share the send tx.
func (s *Service) SendMessage(
	ctx context.Context,
	roomID, senderID uuid.UUID,
	messageType chatEntity.MessageType,
	body *string,
	attachmentJSON map[string]interface{},
	idempotencyKey string,
) (*chatEntity.ChatMessage, error) {
	return s.sendMessage(ctx, roomID, senderID, messageType, body, attachmentJSON, idempotencyKey, nil, nil, true, uuid.Nil)
}

// SendMessageWithResourceOccurrence sends a message that additionally records a
// resource occurrence (communication reference) for the referenced
// profile/content/for_sale/auction, and optionally attaches media assets.
//
// Both companions are persisted atomically with the message: the occurrence
// stores identity + operation + a server-built display fallback (never
// Commerce business authority), and mediaAssetIDs attach pending room-scoped
// assets in the order given (they define display order).
func (s *Service) SendMessageWithResourceOccurrence(
	ctx context.Context,
	roomID, senderID uuid.UUID,
	messageType chatEntity.MessageType,
	body *string,
	attachmentJSON map[string]interface{},
	idempotencyKey string,
	mediaAssetIDs []uuid.UUID,
	resourceOccurrence *chatEntity.ResourceOccurrenceIdentity,
) (*chatEntity.ChatMessage, error) {
	return s.sendMessage(ctx, roomID, senderID, messageType, body, attachmentJSON, idempotencyKey, mediaAssetIDs, resourceOccurrence, true, uuid.Nil)
}

// ========================================================================
// CHAT MEDIA — register → upload → attach
// ========================================================================

// CreatePendingMediaAsset registers the upload authority for ONE chat media
// file and returns the PENDING asset. The caller (HTTP layer) presigns the PUT
// for asset.StorageKey; nothing reaches a message until the sender references
// the asset id on send.
//
// Rules enforced here (server-side authority — the mobile picker limits are a
// client experience, not the gate):
//   - the uploader must be a participant of the room
//   - content_type must be in the canonical chat media vocabulary
//   - byte_size must be > 0 and within the per-type ceiling
func (s *Service) CreatePendingMediaAsset(
	ctx context.Context,
	roomID, uploaderID uuid.UUID,
	contentType string,
	byteSize int64,
) (*chatEntity.ChatMediaAsset, error) {
	mediaType, err := chatEntity.MediaTypeForContentType(contentType)
	if err != nil {
		return nil, chatRepo.ErrMediaContentTypeRejected
	}
	if byteSize <= 0 || byteSize > mediaType.MaxBytes() {
		return nil, chatRepo.ErrMediaSizeExceeded
	}

	var asset *chatEntity.ChatMediaAsset
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		room, err := s.repo.GetRoomByID(ctx, tx, roomID)
		if err != nil {
			return fmt.Errorf("room not found: %w", err)
		}
		if !room.HasParticipant(uploaderID) {
			return chatRepo.ErrParticipantMismatch
		}

		now := time.Now().UTC()
		pending, err := chatEntity.NewChatMediaAsset(
			roomID,
			uploaderID,
			mediaType,
			contentType,
			chatEntity.StorageKeyForRoomMedia(roomID, uploaderID, mediaType, contentType, now),
			byteSize,
			now.Add(chatEntity.PendingAssetTTL),
		)
		if err != nil {
			return err
		}
		if err := s.repo.CreateMediaAsset(ctx, tx, pending); err != nil {
			return err
		}
		asset = pending
		return nil
	})
	if err != nil {
		return nil, err
	}
	return asset, nil
}

// attachMediaAssets validates and attaches the referenced media assets to a
// freshly created message, inside the caller's transaction.
//
// Every asset must be pending, unexpired, minted for THIS room and uploaded by
// THIS sender. Ownership violations are FORBIDDEN and lifecycle violations are
// NOT ATTACHABLE — kept distinct so a client knows whether to re-upload. The
// order of mediaAssetIDs IS the display order.
func (s *Service) attachMediaAssets(
	ctx context.Context,
	tx interface{},
	messageID, roomID, senderID uuid.UUID,
	mediaAssetIDs []uuid.UUID,
) error {
	if len(mediaAssetIDs) == 0 {
		return nil
	}
	if len(mediaAssetIDs) > chatEntity.MaxMediaPerMessage {
		return chatRepo.ErrTooManyMediaAssets
	}

	// The same asset twice in one message has no meaning and would collide on
	// the (message_id, media_asset_id) primary key — reject it explicitly.
	seen := make(map[uuid.UUID]struct{}, len(mediaAssetIDs))
	for _, assetID := range mediaAssetIDs {
		if assetID == uuid.Nil {
			return chatRepo.ErrMediaAssetNotFound
		}
		if _, duplicate := seen[assetID]; duplicate {
			return chatRepo.ErrMediaAssetForbidden
		}
		seen[assetID] = struct{}{}
	}

	assets, err := s.repo.GetMediaAssetsByIDs(ctx, tx, mediaAssetIDs)
	if err != nil {
		return fmt.Errorf("load chat media assets failed: %w", err)
	}
	if len(assets) != len(mediaAssetIDs) {
		return chatRepo.ErrMediaAssetNotFound
	}
	byID := make(map[uuid.UUID]*chatEntity.ChatMediaAsset, len(assets))
	for _, asset := range assets {
		byID[asset.ID] = asset
	}

	now := time.Now().UTC()
	for sortOrder, assetID := range mediaAssetIDs {
		asset, ok := byID[assetID]
		if !ok {
			return chatRepo.ErrMediaAssetNotFound
		}
		switch asset.Attachable(roomID, senderID, now) {
		case "":
			// Attachable — fall through to finalize.
		case chatEntity.MediaAttachRejectionRoomMismatch, chatEntity.MediaAttachRejectionUploaderMismatch:
			return chatRepo.ErrMediaAssetForbidden
		default:
			return chatRepo.ErrMediaAssetNotAttachable
		}

		// Finalize is guarded by `status = 'pending'` in SQL: a concurrent
		// attach or sweep loses the race instead of double-attaching one asset.
		if err := s.repo.FinalizeMediaAsset(ctx, tx, assetID, now); err != nil {
			return err
		}
		if err := s.repo.LinkMediaAssetToMessage(ctx, tx, messageID, assetID, sortOrder); err != nil {
			return err
		}
	}

	return s.repo.MarkMessageHasMedia(ctx, tx, messageID)
}

// sendMessage is the single canonical implementation behind SendMessage and
// SendMessageWithResourceOccurrence. It owns its transaction boundary and
// records the send metric exactly once on success.
func (s *Service) sendMessage(
	ctx context.Context,
	roomID, senderID uuid.UUID,
	messageType chatEntity.MessageType,
	body *string,
	attachmentJSON map[string]interface{},
	idempotencyKey string,
	// mediaAssetIDs are the pending chat media assets this message carries, in
	// display order. They are attached inside the same transaction as the
	// message: either the message exists with all of its media, or neither.
	mediaAssetIDs []uuid.UUID,
	resourceOccurrence *chatEntity.ResourceOccurrenceIdentity,
	// requireParticipant enforces the standard chat participant check. Support
	// rooms set this to false because agent authorization is owned by the
	// Support domain and flows through SendSupportMessage.
	requireParticipant bool,
	// peerID overrides block-pair derivation. Nil derives the counterpart
	// from the room (standard rooms). Support sends pass the other human
	// explicitly (owner or assigned agent); Nil preserves the documented
	// residual that an unassigned-ticket owner send has no fixed counterpart.
	peerID uuid.UUID,
) (*chatEntity.ChatMessage, error) {
	if err := s.validateMessageSend(ctx, senderID, messageType, body, attachmentJSON, mediaAssetIDs, resourceOccurrence, idempotencyKey); err != nil {
		return nil, err
	}

	var message *chatEntity.ChatMessage
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var innerErr error
		message, innerErr = s.persistMessage(ctx, tx, roomID, senderID, messageType, body, attachmentJSON, idempotencyKey, mediaAssetIDs, resourceOccurrence, requireParticipant, peerID)
		return innerErr
	})
	if err != nil {
		return nil, err
	}

	if s.metrics != nil {
		s.metrics.RecordChatMessage()
	}
	return message, nil
}

// SendMessageInTx persists a chat message using the transaction the caller
// already owns, so an owning-domain business operation (e.g. creating a
// shipping quote) and its conversation representation commit as ONE atomic
// business operation.
//
// It runs the EXACT same validation and persistence as SendMessage — it is not
// a bypass — but it never opens a transaction of its own. This is what makes
// cross-domain atomicity correct: the caller may already hold row locks (for
// example a FOR UPDATE on the chat room), and a nested independent transaction
// would self-block on the chat_messages → chat_rooms foreign-key lock and hang
// forever.
//
// The message content authority stays with Chat; the caller's domain stays the
// business authority. Persisting the message is a durable representation of the
// caller's operation, not a transfer of authority.
func (s *Service) SendMessageInTx(
	ctx context.Context,
	tx db.Tx,
	roomID, senderID uuid.UUID,
	messageType chatEntity.MessageType,
	body *string,
	attachmentJSON map[string]interface{},
	idempotencyKey string,
) (*chatEntity.ChatMessage, error) {
	if err := s.validateMessageSend(ctx, senderID, messageType, body, attachmentJSON, nil, nil, idempotencyKey); err != nil {
		return nil, err
	}

	message, err := s.persistMessage(ctx, tx, roomID, senderID, messageType, body, attachmentJSON, idempotencyKey, nil, nil, true, uuid.Nil)
	if err != nil {
		return nil, err
	}

	if s.metrics != nil {
		s.metrics.RecordChatMessage()
	}
	return message, nil
}

// validateMessageSend runs the transaction-independent checks shared by
// SendMessage and SendMessageInTx. It is the single authority for message send
// policy: idempotency key presence, rate limits, payload shape, and account
// state. Both entry points must pass through it so SendMessageInTx can never
// become an unchecked bypass.
func (s *Service) validateMessageSend(
	ctx context.Context,
	senderID uuid.UUID,
	messageType chatEntity.MessageType,
	body *string,
	attachmentJSON map[string]interface{},
	mediaAssetIDs []uuid.UUID,
	resourceOccurrence *chatEntity.ResourceOccurrenceIdentity,
	idempotencyKey string,
) error {
	if idempotencyKey == "" {
		return chatRepo.ErrInvalidIdempotencyKey
	}

	// Rate limit: 5 messages per 5 seconds (short-term burst protection)
	shortTermKey := fmt.Sprintf("chat:msg:%s", senderID.String())
	if !s.rateLimiter.Allow(shortTermKey, 5, 5*time.Second) {
		if s.metrics != nil {
			s.metrics.RecordChatRateLimited()
		}
		return chatRepo.ErrRateLimited
	}

	// Rate limit: 60 messages per minute (long-term guard)
	longTermKey := fmt.Sprintf("chat:msg:min:%s", senderID.String())
	if !s.rateLimiter.Allow(longTermKey, 60, 1*time.Minute) {
		if s.metrics != nil {
			s.metrics.RecordChatRateLimited()
		}
		return chatRepo.ErrRateLimited
	}

	if !messageType.IsValid() {
		return chatRepo.ErrInvalidMessageType
	}

	// Media attach policy is checked before any read or write so an oversized
	// request fails fast and cheap.
	if len(mediaAssetIDs) > chatEntity.MaxMediaPerMessage {
		return chatRepo.ErrTooManyMediaAssets
	}

	// A text message must carry SOMETHING: a body, media, a commerce
	// reference, or an attachment. A media-only message (caption-less
	// foto/video) and a product-only share are legitimate; an entirely
	// empty message is not.
	if messageType == chatEntity.MessageTypeText {
		hasBody := body != nil && len(*body) > 0
		hasPayload := hasBody || len(mediaAssetIDs) > 0 || resourceOccurrence != nil || attachmentJSON != nil
		if !hasPayload {
			return fmt.Errorf("text message requires a body, media, or product reference")
		}
		if body != nil && len(*body) > MaxMessageBodyLength {
			return chatRepo.ErrMessageBodyTooLong
		}
	}

	// Account status enforcement: sender must be active before any persistence.
	// Service re-checks independently of RequireActiveAccount middleware.
	if s.statusChecker != nil {
		if err := s.statusChecker.EnsureActive(ctx, senderID); err != nil {
			return err
		}
	}

	return nil
}

// persistMessage is the single canonical message-persistence body. It performs
// ALL database work for a send using the transaction it is handed and NEVER
// opens a transaction of its own — callers own the transaction boundary. It is
// shared verbatim by SendMessage (inside its own tx) and SendMessageInTx
// (inside the caller's tx).
func (s *Service) persistMessage(
	ctx context.Context,
	tx db.Tx,
	roomID, senderID uuid.UUID,
	messageType chatEntity.MessageType,
	body *string,
	attachmentJSON map[string]interface{},
	idempotencyKey string,
	mediaAssetIDs []uuid.UUID,
	resourceOccurrence *chatEntity.ResourceOccurrenceIdentity,
	requireParticipant bool,
	// peerID is the other human in the conversation. Nil means "derive from
	// the room" (standard two-participant rooms). Support sends pass the
	// counterpart explicitly because support rooms carry only the owner and
	// agents are not room participants.
	peerID uuid.UUID,
) (*chatEntity.ChatMessage, error) {
	var message *chatEntity.ChatMessage
	run := func() error {
		// Verify room exists
		room, err := s.repo.GetRoomByID(ctx, tx, roomID)
		if err != nil {
			return fmt.Errorf("room not found: %w", err)
		}

		// Verify sender is a participant (standard rooms only).
		if requireParticipant && !room.HasParticipant(senderID) {
			return chatRepo.ErrParticipantMismatch
		}

		// Block enforcement: bilateral, no exceptions. If either participant
		// has blocked the other, no new message may be created in the room —
		// regardless of room type (support rooms included) or order linkage.
		// Truth 4F-3B: support and linked-order are not enforcement bypasses.
		// The lock serializes with Block/Unblock so the check and the insert
		// below observe a single pair state.
		recipientID := peerID
		if recipientID == uuid.Nil {
			recipientID = room.OtherParticipant(senderID)
		}
		if err := s.socialRepo.AcquireFollowLock(ctx, tx, senderID, recipientID); err != nil {
			return fmt.Errorf("failed to acquire block check lock: %w", err)
		}
		blocked, err := s.socialRepo.ExistsBlock(ctx, tx, senderID, recipientID)
		if err != nil {
			return fmt.Errorf("failed to check block: %w", err)
		}
		if blocked {
			return chatRepo.ErrUserBlocked
		}

		// Validate attachment references exist
		if attachmentJSON != nil {
			if err := s.validateAttachmentReferences(ctx, tx, senderID, attachmentJSON, room); err != nil {
				return err
			}
		}

		// Idempotency authority is the actor-scoped pair
		// (sender_id, idempotency_key) — UNIQUE(sender_id, idempotency_key),
		// migration 000032. The incoming command fingerprint (computed with the
		// same canonical formula used to persist the row) decides replay vs
		// conflict for that pair.
		incomingFingerprint := chatEntity.ComputeCommandFingerprint(senderID, messageType, body, attachmentJSON, mediaAssetIDs)

		existingMessage, err := s.repo.GetMessageByIdempotencyKey(ctx, tx, senderID, idempotencyKey)
		if err == nil {
			if existingMessage.CommandFingerprint != incomingFingerprint {
				// Same sender + same key + different command: never replay.
				return chatRepo.ErrIdempotencyKeyConflict
			}
			message = existingMessage
			return nil // Idempotent replay of the same command
		}
		if err != chatRepo.ErrMessageNotFound {
			return fmt.Errorf("failed to check idempotency: %w", err)
		}

		// Create new message
		newMessage := chatEntity.NewChatMessage(
			roomID,
			senderID,
			messageType,
			body,
			attachmentJSON,
			idempotencyKey,
			mediaAssetIDs,
		)

		if err := s.repo.CreateMessage(ctx, tx, newMessage); err != nil {
			// Concurrent duplicate from the same sender: a racing transaction
			// persisted the winner row. Converge on it using the same
			// fingerprint rule (replay on match, conflict on mismatch).
			if err == chatRepo.ErrDuplicateMessage {
				existingMessage, lookupErr := s.repo.GetMessageByIdempotencyKey(ctx, tx, senderID, idempotencyKey)
				if lookupErr != nil {
					return fmt.Errorf("resolve concurrent idempotent message: %w", lookupErr)
				}
				if existingMessage.CommandFingerprint != incomingFingerprint {
					return chatRepo.ErrIdempotencyKeyConflict
				}
				message = existingMessage
				return nil
			}
			return fmt.Errorf("failed to create message: %w", err)
		}

		// Attach media INSIDE the same transaction: a message with media is one
		// unit — either it exists with all of its media, or it does not exist.
		// The pending → finalized flip is also the ownership proof: only an
		// asset that is still pending in THIS room for THIS uploader can be
		// attached, so a storage_key can never be stolen or reused.
		if len(mediaAssetIDs) > 0 {
			if err := s.attachMediaAssets(ctx, tx, newMessage.ID, roomID, senderID, mediaAssetIDs); err != nil {
				return err
			}
			// Mirror the persisted chat_messages.has_media flag on the in-memory
			// entity so the room.updated outbox event (built below, in this same
			// transaction) carries the media signal a room-list preview needs.
			newMessage.HasMedia = true
		}

		// Persist the resource occurrence (communication reference) for this
		// message inside the same transaction. Chat stores only the message
		// identity, the operation, the resource identity, and a server-built
		// DISPLAY fallback — never Commerce business state. The owning domain
		// remains the authority for price/availability/lifecycle.
		if resourceOccurrence != nil {
			if err := s.persistResourceOccurrence(ctx, tx, newMessage.ID, resourceOccurrence, senderID, room); err != nil {
				return err
			}
		}

		// Update room's last_message_at
		if err := s.repo.UpdateRoomLastMessageAt(ctx, tx, roomID, newMessage.CreatedAt); err != nil {
			return fmt.Errorf("failed to update room last_message_at: %w", err)
		}

		// Mark message as read for sender immediately. This is the SAME
		// monotonic writer MarkAsRead uses: a concurrent reader can never have
		// this send pull the sender's cursor backwards.
		readState := chatEntity.NewChatReadState(roomID, senderID, newMessage.CreatedAt, &newMessage.ID)
		if _, err := s.repo.AdvanceReadState(ctx, tx, readState); err != nil {
			return fmt.Errorf("failed to advance read state: %w", err)
		}

		// ONE SENT MESSAGE → TWO DURABLE EFFECTS, ONE OUTBOX CONSUMER.
		//
		// Both effect rows are emitted inside THIS transaction, so a message can
		// never be persisted without its required events. The canonical outbox
		// consumer claims each row once and invokes its registered effect:
		//
		//   realtime     (chat.room.updated per viewer)          → realtime effect → WebSocket delivery
		//   notification (chat.message.notification)            → notification effect → in-app + push
		if err := s.emitChatMessageRealtimeEffects(ctx, tx, room, newMessage); err != nil {
			return err
		}
		if err := s.emitChatMessageNotification(ctx, tx, room, newMessage, senderID); err != nil {
			return err
		}

		// SUPPORT USER REPLY HOOK: When a real user (not system) sends a message
		// in a support room, emit an event so the support service can transition
		// the ticket status from waiting_user → in_progress.
		if room.RoomType == chatEntity.RoomTypeSupport && senderID != uuid.Nil {
			supportPayload := map[string]any{
				"room_id":    roomID.String(),
				"sender_id":  senderID.String(),
				"message_id": newMessage.ID.String(),
			}
			supportKey := fmt.Sprintf("support.user_replied.%s", newMessage.ID.String())
			if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey("support.user_replied", uuid.Nil, supportPayload, supportKey)); err != nil {
				return fmt.Errorf("insert support.user_replied outbox event failed: %w", err)
			}
		}

		message = newMessage
		return nil
	}

	if err := run(); err != nil {
		return nil, err
	}
	return message, nil
}

// emitChatMessageRealtimeEffects writes the canonical realtime-effect outbox
// events for a persisted message: one viewer-scoped chat.room.updated summary
// per participant. It must run inside the message transaction; the canonical
// outbox consumer delivers it through the realtime effect.
//
// There is NO message-level event. The per-viewer room summary is the ONE
// live-message signal: it is user-targeted (works across devices without a room
// subscription) and carries the canonical unread count. The former
// `chat.message.sent` producer + room subscribe/ack machinery is dead.
func (s *Service) emitChatMessageRealtimeEffects(
	ctx context.Context,
	tx db.Tx,
	room *chatEntity.ChatRoom,
	message *chatEntity.ChatMessage,
) error {
	cards := s.roomEventParticipantCards(ctx, tx, room)
	for _, viewerID := range []uuid.UUID{room.ParticipantA, room.ParticipantB} {
		if viewerID == uuid.Nil {
			continue
		}

		unreadCount, err := s.repo.GetUnreadCountByRoomAndUser(ctx, tx, message.RoomID, viewerID)
		if err != nil {
			return fmt.Errorf("failed to get unread count for room.updated: %w", err)
		}

		roomPayload := buildChatRoomUpdatedOutboxPayload(
			room,
			viewerID,
			viewerID,
			message,
			unreadCount,
			false,
			roomEventOtherUserCard(cards, room, viewerID),
		)
		roomKey := fmt.Sprintf("chat.room.updated.%s.%s", message.ID.String(), viewerID.String())
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(realtime.EventTypeChatRoomUpdated, uuid.Nil, roomPayload, roomKey)); err != nil {
			return fmt.Errorf("insert room.updated outbox event failed: %w", err)
		}
	}

	return nil
}

// emitChatMessageNotification writes the canonical chat.message.notification
// event for a persisted message. Support rooms are excluded: Support owns its
// own notification path. Must run inside the message transaction.
func (s *Service) emitChatMessageNotification(
	ctx context.Context,
	tx db.Tx,
	room *chatEntity.ChatRoom,
	message *chatEntity.ChatMessage,
	senderID uuid.UUID,
) error {
	if room.RoomType == chatEntity.RoomTypeSupport {
		return nil
	}

	recipientID := room.OtherParticipant(senderID)
	notificationPayload := map[string]any{
		"room_id":      message.RoomID.String(),
		"message_id":   message.ID.String(),
		"sender_id":    senderID.String(),
		"recipient_id": recipientID.String(),
		"message_type": string(message.MessageType),
		"created_at":   message.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	notificationKey := fmt.Sprintf("notification.%s", message.ID.String())
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventChatMessageNotification, uuid.Nil, notificationPayload, notificationKey)); err != nil {
		return fmt.Errorf("insert chat.message.notification outbox event failed: %w", err)
	}
	return nil
}

// SendTextMessage sends a text message (convenience method).
func (s *Service) SendTextMessage(
	ctx context.Context,
	roomID, senderID uuid.UUID,
	body string,
	idempotencyKey string,
) (*chatEntity.ChatMessage, error) {
	return s.SendMessage(
		ctx,
		roomID,
		senderID,
		chatEntity.MessageTypeText,
		&body,
		nil,
		idempotencyKey,
	)
}

// persistResourceOccurrence writes the message→resource occurrence row.
//
// BOUNDARY: Chat owns the COMMUNICATION reference only — message identity, the
// operation, and the resource identity. The persisted fallback_snapshot is a
// server-built DISPLAY representation; it is never Commerce business authority
// (no price/stock/availability/order/payment state). The DB CHECK constraints
// enforce exactly-one-typed-source and restrict direct commerce inserts to
// for_sale/auction.
func (s *Service) persistResourceOccurrence(
	ctx context.Context,
	tx db.Tx,
	messageID uuid.UUID,
	identity *chatEntity.ResourceOccurrenceIdentity,
	senderID uuid.UUID,
	room *chatEntity.ChatRoom,
) error {
	if !identity.Operation.IsValid() || !identity.ResourceType.IsValid() || identity.ResourceID == uuid.Nil {
		return chatRepo.ErrInvalidResourceOccurrence
	}
	if identity.Operation == chatEntity.ResourceOccurrenceOperationDirectCommerceInsertChat &&
		!identity.ResourceType.CanDirectCommerceInsert() {
		return chatRepo.ErrInvalidResourceOccurrence
	}

	if identity.ResourceType == chatEntity.ResourceOccurrenceResourceTypeForSale {
		if room == nil || senderID == uuid.Nil {
			return commerceResponse.ErrResourceNotDisplayable
		}
		if err := s.validateCommerceAttachment(ctx, tx, commerceResponse.ResourceTypeForSale, identity.ResourceID, senderID, room); err != nil {
			return err
		}
	}

	// PUBLIC-ONLY SHARE TO CHAT. This is the single write boundary for chat
	// share references, reached by both room sends and atomic direct sends.
	// The original Post must be public regardless of who sends it; read access
	// (owner/follower) is NOT distribution permission. Run before the fallback
	// builder so a missing row still maps to the canonical not-found sentinel.
	if identity.Operation == chatEntity.ResourceOccurrenceOperationShareToChat &&
		identity.ResourceType == chatEntity.ResourceOccurrenceResourceTypePost {
		if err := s.validatePublicOnlyPostShare(ctx, tx, identity.ResourceID); err != nil {
			return err
		}
	}

	var fallbackSnapshot json.RawMessage = json.RawMessage(`{}`)
	if s.occurrenceFallbacks != nil {
		built, err := s.occurrenceFallbacks.BuildFallback(ctx, tx, identity.ResourceType, identity.ResourceID)
		if err != nil {
			// A missing source row is a client-reference problem, not an
			// infrastructure failure. Reuse the canonical not-found sentinels so
			// the delivery layer answers 4xx instead of 500; every other builder
			// failure stays an internal error.
			if errors.Is(err, pgx.ErrNoRows) {
				switch identity.ResourceType {
				case chatEntity.ResourceOccurrenceResourceTypeForSale:
					return chatRepo.ErrAttachmentForSaleNotFound
				case chatEntity.ResourceOccurrenceResourceTypeAuction:
					return chatRepo.ErrAttachmentAuctionNotFound
				case chatEntity.ResourceOccurrenceResourceTypePost:
					return chatRepo.ErrAttachmentPostNotFound
				case chatEntity.ResourceOccurrenceResourceTypeProfile:
					return chatRepo.ErrAttachmentProfileNotFound
				case chatEntity.ResourceOccurrenceResourceTypeOrder:
					return chatRepo.ErrAttachmentOrderNotFound
				}
			}
			return fmt.Errorf("build resource occurrence fallback: %w", err)
		}
		fallbackSnapshot = built
	}

	var profileID, postID, forSaleID, auctionID, orderID *uuid.UUID
	switch identity.ResourceType {
	case chatEntity.ResourceOccurrenceResourceTypeProfile:
		profileID = &identity.ResourceID
	case chatEntity.ResourceOccurrenceResourceTypePost:
		postID = &identity.ResourceID
	case chatEntity.ResourceOccurrenceResourceTypeForSale:
		forSaleID = &identity.ResourceID
	case chatEntity.ResourceOccurrenceResourceTypeAuction:
		auctionID = &identity.ResourceID
	case chatEntity.ResourceOccurrenceResourceTypeOrder:
		orderID = &identity.ResourceID
	default:
		return chatRepo.ErrInvalidResourceOccurrence
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO chat_message_resource_occurrences (
			message_id, operation, profile_source_id, post_source_id,
			for_sale_source_id, auction_source_id, order_source_id, fallback_snapshot, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
	`,
		messageID,
		string(identity.Operation),
		profileID,
		postID,
		forSaleID,
		auctionID,
		orderID,
		fallbackSnapshot,
	); err != nil {
		return fmt.Errorf("persist resource occurrence: %w", err)
	}

	return nil
}

// ListMessages lists messages in a room.
//
// Uses cursor-based pagination on (created_at, id).
// Returns messages ordered by created_at DESC (newest first).
//
// Business rules:
// - User must be a room participant
func (s *Service) ListMessages(
	ctx context.Context,
	roomID, userID uuid.UUID,
	cursorCreatedAt *time.Time,
	cursorID *uuid.UUID,
	limit int,
) ([]*chatEntity.ChatMessage, error) {
	var messages []*chatEntity.ChatMessage
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Verify room exists and user is participant
		room, err := s.repo.GetRoomByID(ctx, tx, roomID)
		if err != nil {
			return fmt.Errorf("room not found: %w", err)
		}

		if !room.HasParticipant(userID) {
			return chatRepo.ErrParticipantMismatch
		}

		// List messages
		messages, err = s.repo.ListMessagesByRoom(ctx, tx, roomID, cursorCreatedAt, cursorID, limit)
		return err
	})

	if err != nil {
		return nil, err
	}

	return messages, nil
}

// ListMessageMedia returns the media of the given messages keyed by message id,
// in display order. This is the read path a message page uses to hydrate
// media_urls in ONE query — no N+1, and no per-message ownership question:
// the page was already authorized by ListMessages.
func (s *Service) ListMessageMedia(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID][]*chatEntity.ChatMediaAsset, error) {
	out := make(map[uuid.UUID][]*chatEntity.ChatMediaAsset, len(messageIDs))
	if len(messageIDs) == 0 {
		return out, nil
	}

	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		media, err := s.repo.ListMediaAssetsByMessageIDs(ctx, tx, messageIDs)
		if err != nil {
			return err
		}
		out = media
		return nil
	})
	if err != nil {
		return nil, err
	}

	return out, nil
}

// ========================================================================
// READ STATE OPERATIONS
// ========================================================================

// MarkReadResult is the canonical post-read state returned to the caller. The
// server owns LastReadAt/LastReadMessageID; callers must never supply or infer
// them.
type MarkReadResult struct {
	RoomID            uuid.UUID
	LastReadAt        time.Time
	LastReadMessageID *uuid.UUID
	UnreadCount       int
}

// readBoundaryForMessage derives the canonical read boundary from a message.
//
// The boundary is the message's server-stored `(created_at, id)`. The id is
// the tie-break that keeps two messages sharing one timestamp distinguishable;
// it is never treated as a clock. A message whose timestamp is ahead of the
// server read instant cannot move the cursor beyond that instant: the boundary
// degrades to the conservative timestamp-only form (`id = NULL`) so unseen
// content at the same microsecond stays unread.
func readBoundaryForMessage(message *chatEntity.ChatMessage, readNow time.Time) (time.Time, *uuid.UUID) {
	at := chatEntity.CanonicalTime(message.CreatedAt)
	if at.After(readNow) {
		return readNow, nil
	}
	id := message.ID
	return at, &id
}

// MarkAsRead advances the caller's read cursor for a room.
//
// Transaction flow:
//  1. BEGIN
//  2. Verify room exists and user is participant
//  3. Derive the candidate boundary from the server-stored displayed message
//     (or from the server read instant for explicit mark-all)
//  4. Atomically advance the cursor; an older boundary is a no-op
//  5. Recompute unread from the STORED cursor
//  6. Complete only the chat notifications covered by that cursor
//  7. Emit room.updated only when the viewer's unread count changed
//  8. COMMIT
//
// Business rules:
// - User must be a room participant
// - The server clock is the only read-timestamp authority
// - The cursor is monotonically non-decreasing, enforced by SQL
// - Idempotent
func (s *Service) MarkAsRead(
	ctx context.Context,
	roomID, userID uuid.UUID,
	lastMessageID *uuid.UUID,
) (*MarkReadResult, error) {
	// Capture the canonical read instant once, at database precision. A message
	// created after this instant stays unread.
	readNow := chatEntity.CanonicalTime(time.Now())

	var result *MarkReadResult
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Verify room exists and user is participant
		room, err := s.repo.GetRoomByID(ctx, tx, roomID)
		if err != nil {
			return fmt.Errorf("room not found: %w", err)
		}

		if !room.HasParticipant(userID) {
			return chatRepo.ErrParticipantMismatch
		}

		// Candidate boundary. A supplied last_message_id is the latest message
		// the client actually rendered; the server uses ITS stored identity.
		// Without one, explicit mark-all covers every message that exists at
		// the server read instant — the timestamp-only boundary form (no
		// message identity, conservative strict `>` in the unread predicate).
		boundaryAt := readNow
		var boundaryMessageID *uuid.UUID
		if lastMessageID != nil {
			message, err := s.repo.GetMessageByID(ctx, tx, *lastMessageID)
			if err != nil {
				return err
			}
			if message.RoomID != roomID {
				return chatRepo.ErrMessageNotFound
			}
			boundaryAt, boundaryMessageID = readBoundaryForMessage(message, readNow)
		}

		// Unread before the write, from the same canonical projection. It is
		// only used to decide whether the viewer's room-list state changed.
		beforeUnreadCount, err := s.repo.GetUnreadCountByRoomAndUser(ctx, tx, roomID, userID)
		if err != nil {
			return fmt.Errorf("failed to get unread count before read update: %w", err)
		}

		// THE write authority. Returns the state that actually won, never the
		// candidate that lost a concurrent race.
		stored, err := s.repo.AdvanceReadState(
			ctx,
			tx,
			chatEntity.NewChatReadState(roomID, userID, boundaryAt, boundaryMessageID),
		)
		if err != nil {
			return fmt.Errorf("failed to advance read state: %w", err)
		}

		// Unread is recomputed from the STORED canonical boundary.
		afterUnreadCount, err := s.repo.GetUnreadCountByRoomAndUser(ctx, tx, roomID, userID)
		if err != nil {
			return fmt.Errorf("failed to get unread count after read update: %w", err)
		}

		// CHAT READ COMPLETES ONLY THE CHAT NOTIFICATIONS IT COVERS.
		//
		// The sync is boundary-aware: a notification whose message lies after
		// the stored cursor stays unread even when a newer message/notification
		// was inserted concurrently. It never uses a previously measured
		// unread-count snapshot as proof that the whole room is safe.
		if s.chatNotificationReadSyncer != nil {
			if err := s.chatNotificationReadSyncer.MarkChatRoomNotificationsRead(
				ctx,
				tx,
				userID,
				roomID,
				stored.LastReadAt,
				stored.LastReadMessageID,
			); err != nil {
				return fmt.Errorf("failed to mark chat notifications as read: %w", err)
			}
		}

		result = &MarkReadResult{
			RoomID:            roomID,
			LastReadAt:        stored.LastReadAt,
			LastReadMessageID: stored.LastReadMessageID,
			UnreadCount:       afterUnreadCount,
		}

		if afterUnreadCount == beforeUnreadCount {
			return nil
		}

		latestMessages, err := s.repo.ListMessagesByRoom(ctx, tx, roomID, nil, nil, 1)
		if err != nil {
			return fmt.Errorf("failed to load latest room message: %w", err)
		}

		var latestMessage *chatEntity.ChatMessage
		if len(latestMessages) > 0 {
			latestMessage = latestMessages[0]
		}

		payload := buildChatRoomUpdatedOutboxPayload(
			room,
			userID,
			userID,
			latestMessage,
			afterUnreadCount,
			true,
			roomEventOtherUserCard(s.roomEventParticipantCards(ctx, tx, room), room, userID),
		)
		// Canonical read cursor for other sessions/devices. The room summary
		// timestamps stay room-scoped; read_at + last_read_message_id are the
		// viewer's read boundary.
		payload["read_at"] = stored.LastReadAt.UTC().Format(time.RFC3339Nano)
		if stored.LastReadMessageID != nil {
			payload["last_read_message_id"] = stored.LastReadMessageID.String()
		}
		boundaryKeyPart := "none"
		if stored.LastReadMessageID != nil {
			boundaryKeyPart = stored.LastReadMessageID.String()
		}
		outboxKey := fmt.Sprintf(
			"chat.room.updated.read.%s.%s.%d.%s",
			roomID.String(),
			userID.String(),
			stored.LastReadAt.UnixNano(),
			boundaryKeyPart,
		)
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(realtime.EventTypeChatRoomUpdated, uuid.Nil, payload, outboxKey)); err != nil {
			return fmt.Errorf("insert room.updated read-state outbox event failed: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// GetReadState retrieves the read state for a user in a room.
func (s *Service) GetReadState(ctx context.Context, roomID, userID uuid.UUID) (*chatEntity.ChatReadState, error) {
	var state *chatEntity.ChatReadState
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		state, err = s.repo.GetReadState(ctx, tx, roomID, userID)
		return err
	})

	if err != nil {
		return nil, err
	}

	return state, nil
}

// GetUnreadCount calculates the unread message count for a user in a room.
//
// This is a read-only projection over chat_messages + chat_read_states +
// user_mutes; unread is never stored in the database. The COUNT formula lives
// in exactly one place — the repository's GetUnreadCountsByRoomIDs — and this
// method only enforces the room/participant boundary before delegating.
//
// MUTE SUPPRESSION: messages from senders the viewer has muted are excluded
// from the count. They remain visible in history — only the count is affected.
func (s *Service) GetUnreadCount(ctx context.Context, roomID, userID uuid.UUID) (int, error) {
	var count int
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		room, err := s.repo.GetRoomByID(ctx, tx, roomID)
		if err != nil {
			return fmt.Errorf("room not found: %w", err)
		}
		if !room.HasParticipant(userID) {
			return chatRepo.ErrParticipantMismatch
		}

		count, err = s.repo.GetUnreadCountByRoomAndUser(ctx, tx, roomID, userID)
		return err
	})

	if err != nil {
		return 0, err
	}

	return count, nil
}

// GetUnreadCountsByRooms calculates unread counts for several rooms for one
// viewer in a single batch query (room-list badges). It delegates to the same
// canonical repository authority as GetUnreadCount.
//
// No per-room participant check is performed: callers pass the viewer's own
// room set (already authorized/filtered).
func (s *Service) GetUnreadCountsByRooms(
	ctx context.Context,
	roomIDs []uuid.UUID,
	userID uuid.UUID,
) (map[uuid.UUID]int, error) {
	var counts map[uuid.UUID]int
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var txErr error
		counts, txErr = s.repo.GetUnreadCountsByRoomIDs(ctx, tx, roomIDs, userID)
		return txErr
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

// UnreadSummary is the server-authoritative chat badge projection.
//
// The client never derives these numbers by summing a page of rooms: a user
// with more rooms than one page would otherwise see a wrong badge.
type UnreadSummary struct {
	TotalUnread     int `json:"total_unread"`
	UnreadRoomCount int `json:"unread_room_count"`
}

// GetUnreadSummary returns the canonical unread total for the viewer.
//
// It delegates to the repository's single summary query, which composes the
// same visibility and unread predicates as the room list and the per-room
// unread authority. No participant check is needed: the query is scoped to the
// viewer's own rooms.
func (s *Service) GetUnreadSummary(ctx context.Context, userID uuid.UUID) (*UnreadSummary, error) {
	if userID == uuid.Nil {
		return &UnreadSummary{}, nil
	}

	var summary UnreadSummary
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		total, rooms, err := s.repo.GetUnreadSummaryByUser(ctx, tx, userID)
		if err != nil {
			return err
		}
		summary = UnreadSummary{TotalUnread: total, UnreadRoomCount: rooms}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &summary, nil
}

// SoftHideForModeration soft-hides a chat message and emits room-list updates.
//
// The moderation key is used for outbox idempotency so retries do not double
// publish room.updated events.
func (s *Service) SoftHideForModeration(
	ctx context.Context,
	tx db.Tx,
	messageID uuid.UUID,
	deletedBy uuid.UUID,
	reason string,
	moderationKey string,
) error {
	message, err := s.repo.GetMessageByID(ctx, tx, messageID)
	if err != nil {
		return err
	}

	room, err := s.repo.GetRoomByID(ctx, tx, message.RoomID)
	if err != nil {
		return err
	}

	if err := s.repo.SoftHideForModeration(ctx, tx, messageID, deletedBy, reason); err != nil {
		return err
	}

	return s.emitModerationRoomUpdated(ctx, tx, room, moderationKey, "hidden")
}

// RestoreFromModeration restores a soft-hidden chat message and emits
// room-list updates.
func (s *Service) RestoreFromModeration(
	ctx context.Context,
	tx db.Tx,
	messageID uuid.UUID,
	moderationKey string,
) error {
	message, err := s.repo.GetMessageByID(ctx, tx, messageID)
	if err != nil {
		return err
	}

	// Restore is only meaningful for moderation-hidden messages. If the
	// message is already visible, treat this as a deterministic no-op so the
	// caller cannot broaden state through a restore retry.
	if message.DeletedAt == nil {
		return nil
	}

	room, err := s.repo.GetRoomByID(ctx, tx, message.RoomID)
	if err != nil {
		return err
	}

	if err := s.repo.RestoreFromModeration(ctx, tx, messageID); err != nil {
		return err
	}

	return s.emitModerationRoomUpdated(ctx, tx, room, moderationKey, "restored")
}

func (s *Service) emitModerationRoomUpdated(
	ctx context.Context,
	tx db.Tx,
	room *chatEntity.ChatRoom,
	moderationKey string,
	action string,
) error {
	latestMessages, err := s.repo.ListMessagesByRoom(ctx, tx, room.ID, nil, nil, 1)
	if err != nil {
		return fmt.Errorf("failed to load latest room message for moderation update: %w", err)
	}

	var latestMessage *chatEntity.ChatMessage
	if len(latestMessages) > 0 {
		latestMessage = latestMessages[0]
	}

	cards := s.roomEventParticipantCards(ctx, tx, room)
	for _, viewerID := range []uuid.UUID{room.ParticipantA, room.ParticipantB} {
		if viewerID == uuid.Nil {
			continue
		}

		unreadCount, err := s.repo.GetUnreadCountByRoomAndUser(ctx, tx, room.ID, viewerID)
		if err != nil {
			return fmt.Errorf("failed to get unread count for moderation room.updated: %w", err)
		}

		payload := buildChatRoomUpdatedOutboxPayload(
			room,
			viewerID,
			viewerID,
			latestMessage,
			unreadCount,
			true,
			roomEventOtherUserCard(cards, room, viewerID),
		)
		idempotencyKey := fmt.Sprintf("chat.room.updated.moderation.%s.%s.%s.%s", action, moderationKey, room.ID.String(), viewerID.String())
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(realtime.EventTypeChatRoomUpdated, uuid.Nil, payload, idempotencyKey)); err != nil {
			return fmt.Errorf("insert moderation room.updated outbox event failed: %w", err)
		}
	}

	return nil
}

// validateAttachmentReferences validates that attachment references exist.
// Only checks For Sale and auction attachments for data integrity.
// Skip validation if checker is not provided (backward compatibility).
func (s *Service) validateAttachmentReferences(
	ctx context.Context,
	tx db.Tx,
	senderID uuid.UUID,
	attachmentJSON map[string]interface{},
	room ...*chatEntity.ChatRoom,
) error {
	attachmentTypeRaw, hasType := attachmentJSON["type"]
	if !hasType {
		// Type should be validated by attachment_validator before reaching here
		return nil
	}

	attachmentType, ok := attachmentTypeRaw.(string)
	if !ok {
		return nil
	}

	data, _ := attachmentJSON["data"].(map[string]interface{})
	if data == nil {
		// Structural validation should already reject missing/invalid data.
		return nil
	}

	switch attachmentType {
	case "reference":
		targetType, _ := data["target_type"].(string)
		targetIDStr, _ := data["target_id"].(string)
		if targetType == "" || targetIDStr == "" {
			return nil
		}
		targetID, err := uuid.Parse(targetIDStr)
		if err != nil {
			return nil
		}
		switch targetType {
		case "for_sale":
			return s.validateCommerceAttachment(ctx, tx, commerceResponse.ResourceTypeForSale, targetID, senderID, room...)
		case "auction":
			return s.validateCommerceAttachment(ctx, tx, commerceResponse.ResourceTypeAuction, targetID, uuid.Nil)
		case "post":
			return s.validatePostReferenceExists(ctx, tx, targetID, "post", chatRepo.ErrAttachmentPostNotFound)
		case "request":
			return s.validatePostReferenceExists(ctx, tx, targetID, "request", chatRepo.ErrAttachmentRequestNotFound)
		case "profile":
			return s.validateProfileReferenceExists(ctx, tx, senderID, targetID)
		}

	case "for_sale":
		// Validate For Sale with canonical Commerce Response authority
		forSaleIDRaw, hasID := data["for_sale_id"]
		if !hasID {
			return nil // Missing ID should be caught by structural validation
		}
		forSaleIDStr, ok := forSaleIDRaw.(string)
		if !ok {
			return nil
		}
		forSaleID, err := uuid.Parse(forSaleIDStr)
		if err != nil {
			return nil // Invalid UUID should be caught by structural validation
		}
		return s.validateCommerceAttachment(ctx, tx, commerceResponse.ResourceTypeForSale, forSaleID, senderID, room...)

	case "auction":
		// Validate auction with canonical Commerce Response authority
		auctionIDRaw, hasID := data["auction_id"]
		if !hasID {
			return nil // Missing ID should be caught by structural validation
		}
		auctionIDStr, ok := auctionIDRaw.(string)
		if !ok {
			return nil
		}
		auctionID, err := uuid.Parse(auctionIDStr)
		if err != nil {
			return nil // Invalid UUID should be caught by structural validation
		}
		return s.validateCommerceAttachment(ctx, tx, commerceResponse.ResourceTypeAuction, auctionID, uuid.Nil)
	}

	return nil
}

// validateCommerceAttachment validates that the referenced commerce resource
// exists and is in a valid state for display/reference in chat. This is
// displayability validation, NOT ownership authorization — any user may reference
// any displayable commerce resource. Ownership and capability authority remain
// in the commerce domain.
//
// FAIL-CLOSED: if commerceRefValidator is not wired, returns an explicit
// configuration error rather than silently allowing the attachment.
func (s *Service) validateCommerceAttachment(
	ctx context.Context, tx db.Tx,
	resourceType commerceResponse.ResourceType,
	resourceID uuid.UUID,
	senderID uuid.UUID,
	room ...*chatEntity.ChatRoom,
) error {
	if s.commerceRefValidator == nil {
		return fmt.Errorf("commerce resource validator not configured: commerce attachment rejected")
	}

	if resourceType == commerceResponse.ResourceTypeForSale {
		if len(room) == 0 || room[0] == nil || senderID == uuid.Nil || s.chatReferenceValidator == nil {
			return chatRepo.ErrResourceNotPromotable
		}
		r := room[0]
		err := s.chatReferenceValidator.ValidateChatReference(ctx, tx, resourceType, resourceID, senderID, r.ParticipantA, r.ParticipantB, r.RoomType.String())
		if err != nil {
			switch err {
			case commerceResponse.ErrResourceNotFound:
				return chatRepo.ErrAttachmentForSaleNotFound
			case commerceResponse.ErrResourceNotDisplayable:
				return chatRepo.ErrResourceNotPromotable
			default:
				return err
			}
		}
		return nil
	}
	err := s.commerceRefValidator.ValidateReference(ctx, tx, resourceType, resourceID)
	if err != nil {
		switch err {
		case commerceResponse.ErrResourceNotFound:
			if resourceType == commerceResponse.ResourceTypeForSale {
				return chatRepo.ErrAttachmentForSaleNotFound
			}
			return chatRepo.ErrAttachmentAuctionNotFound
		case commerceResponse.ErrResourceNotDisplayable:
			return chatRepo.ErrResourceNotPromotable
		default:
			return err
		}
	}
	return nil
}

func (s *Service) validatePostReferenceExists(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
	contentType string,
	notFoundErr error,
) error {
	// A `reference` attachment whose target_type is `post` distributes a Post
	// into chat. New HTTP writes of that legacy shape are already rejected;
	// this service-level gate closes the remaining path and applies the SAME
	// canonical rule. `request` targets are not Posts and stay untouched.
	if contentType == "post" {
		return s.validatePublicOnlyPostShare(ctx, tx, postID)
	}

	var foundID uuid.UUID
	err := tx.QueryRow(
		ctx,
		`SELECT id FROM posts WHERE id = $1 AND type = $2 AND deleted_at IS NULL`,
		postID,
		contentType,
	).Scan(&foundID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notFoundErr
		}
		return err
	}
	return nil
}

func (s *Service) validateProfileReferenceExists(
	ctx context.Context,
	tx db.Tx,
	senderID, profileID uuid.UUID,
) error {
	blocked, err := s.socialRepo.ExistsBlock(ctx, tx, senderID, profileID)
	if err != nil {
		return err
	}
	if blocked {
		return chatRepo.ErrAttachmentProfileNotFound
	}

	var foundID uuid.UUID
	err = tx.QueryRow(
		ctx,
		`SELECT id FROM users WHERE id = $1 AND deleted_at IS NULL`,
		profileID,
	).Scan(&foundID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return chatRepo.ErrAttachmentProfileNotFound
		}
		return err
	}

	return nil
}
