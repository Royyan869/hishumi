package application

import (
	"context"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"strings"
	"time"

	"github.com/google/uuid"
	forSaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSaleRepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	negotiationImpl "github.com/hishumi/backend/internal/commerce/negotiation/infrastructure/repository"
	negotiationRepo "github.com/hishumi/backend/internal/commerce/negotiation/repository"
	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
)

// AccountStatusChecker is the service-layer interface for account status enforcement.
// Defined locally to avoid importing the auth package from this domain layer.
type AccountStatusChecker interface {
	EnsureActive(ctx context.Context, userID uuid.UUID) error
}

// BlockChecker is the transaction-scoped bilateral block authority for
// negotiation start. It mirrors the canonical Social Graph surface (pair
// advisory lock + bilateral reads) so the canonical social implementation
// satisfies it structurally. The check MUST run inside the session-insert
// transaction — never as a pre-check on a separate connection — so a Block
// commit cannot interleave between check and insert.
type BlockChecker interface {
	// AcquireFollowLock acquires the canonical sorted-pair advisory
	// transaction lock for (userA, userB).
	AcquireFollowLock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) error
	// ExistsBlock reports whether a block exists in either direction.
	ExistsBlock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error)
}

// StartNegotiationRequest contains the parameters for starting a negotiation.
//
// RoomID / RoomOtherParticipantID are supplied by the chat delivery layer,
// which already resolved and participant-checked the room. The negotiation
// service does not depend on the chat domain (see STRICT BOUNDARY below) —
// it only receives plain UUIDs to (a) validate the room's counterparty is
// the resolved seller and (b) persist the session's chat_room_id so
// GetNegotiation can later find it by that same room.
type StartNegotiationRequest struct {
	ResourceType           negotiationEntity.NegotiationResourceType
	ForSaleID              uuid.UUID
	BuyerID                uuid.UUID
	InitialPrice           int64
	Note                   string
	RoomID                 uuid.UUID
	RoomOtherParticipantID uuid.UUID
}

// SendCounterOfferRequest contains the parameters for sending a counter offer.
type SendCounterOfferRequest struct {
	SessionID uuid.UUID
	// RoomID is the room-scoped context from the route. The service verifies
	// it against the locked session's chat_room_id before any mutation.
	RoomID   uuid.UUID
	SenderID uuid.UUID
	Price    int64
	Note     string
}

// AcceptNegotiationRequest contains the parameters for accepting a negotiation.
type AcceptNegotiationRequest struct {
	SessionID uuid.UUID
	// RoomID is the room-scoped context from the route. The service verifies
	// it against the locked session's chat_room_id before any mutation.
	RoomID uuid.UUID
	// ActorID is the RESPONDING participant (buyer or seller). Owner truth:
	// both sides hold Terima — authorization is PARTICIPATION; turn order is
	// a UI concern.
	ActorID uuid.UUID
}

// CancelNegotiationRequest contains the parameters for cancelling a negotiation.
type CancelNegotiationRequest struct {
	SessionID uuid.UUID
	// RoomID is the room-scoped context from the route. The service verifies
	// it against the locked session's chat_room_id before any mutation.
	RoomID uuid.UUID
	// ActorID is the RESPONDING participant (buyer or seller). Owner truth:
	// Tolak is available to both sides — authorization is PARTICIPATION.
	ActorID uuid.UUID
}

// NegotiationService handles negotiation business logic with proper locking and validation.
//
// STRICT BOUNDARY: This service does NOT:
// - Create orders
// - Modify ledger
// - Reserve stock
// - Modify resource prices
// - Emit financial events
// - Create chat rooms or send messages
//
// DOMAIN DECOUPLING:
// - Negotiation is independent of Chat domain
// - Chat room creation is handled by Chat domain via event consumers
// - negotiation.started event triggers chat room creation
// - negotiation.message_sent event triggers proposal messages
// - No direct chat service dependencies
type NegotiationService struct {
	db              *db.DB
	negotiationRepo negotiationRepo.Repository
	forSaleRepo     forSaleRepo.ForSaleRepository
	outboxRepo      *outboxRepo.OutboxRepository
	statusChecker   AccountStatusChecker // Account status enforcement (service-layer authority)
	blockChecker    BlockChecker         // Block enforcement: denies new negotiation when block exists
	log             *zap.Logger
}

// NewNegotiationService creates a new NegotiationService.
func NewNegotiationService(
	db *db.DB,
	forSaleRepo forSaleRepo.ForSaleRepository,
	outboxRepo *outboxRepo.OutboxRepository,
	statusChecker AccountStatusChecker,
	blockChecker BlockChecker,
	log *zap.Logger,
) *NegotiationService {
	if log == nil {
		log = zap.NewNop()
	}

	return &NegotiationService{
		db:              db,
		negotiationRepo: negotiationImpl.NewNegotiationRepository(),
		forSaleRepo:     forSaleRepo,
		outboxRepo:      outboxRepo,
		statusChecker:   statusChecker,
		blockChecker:    blockChecker,
		log:             log,
	}
}

// EnsureParticipantsActive checks that both buyer and seller accounts are active.
// Called by transactional negotiation actions (counter-offer, accept).
// Suspended users cannot perform new negotiation actions.
// CancelNegotiation deliberately does NOT call this — suspended users may cancel.
func (s *NegotiationService) EnsureParticipantsActive(ctx context.Context, session *negotiationEntity.NegotiationSession) error {
	if s.statusChecker == nil {
		return nil
	}
	if err := s.statusChecker.EnsureActive(ctx, session.BuyerID); err != nil {
		return fmt.Errorf("buyer account not active: %w", err)
	}
	if err := s.statusChecker.EnsureActive(ctx, session.SellerID); err != nil {
		return fmt.Errorf("seller account not active: %w", err)
	}
	return nil
}

// StartNegotiation initiates a new negotiation session.
//
// TRANSACTION: All operations happen within transactions (ChatService and NegotiationService use their own).
// VALIDATION:
//   - For Sale exists and is negotiable
//   - Chat room's other participant (from caller's perspective) is exactly
//     the resolved seller — PASS_7B / F2, closes the room-counterparty gap
//   - No active session exists for this buyer+For Sale
//   - Initial price > 0
//   - Buyer != Seller
//
// EMITS: negotiation.started event (non-financial, for chat attachment)
//
// NEGOTIATION → CHAT UNIFICATION (PASS_7B):
//   - chat_room_id is set on the session directly from the caller-supplied,
//     participant-validated RoomID (see StartNegotiationRequest) — this is
//     the same room GetNegotiation later looks it up by.
//   - The chat-domain consumer (NegotiationEventHandler) still separately
//     creates/resolves a room_type=negotiation room and posts the initial
//     proposal message there; that room is independent of chat_room_id and
//     is out of scope for this fix (see PASS_7B report, remaining findings).
//   - No direct chatRepo usage in this service.
func (s *NegotiationService) StartNegotiation(
	ctx context.Context,
	req StartNegotiationRequest,
) (*negotiationEntity.NegotiationSession, error) {
	// Phase 1: Validate For Sale and get seller_id (in transaction)
	var sellerID uuid.UUID
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		sellerID, err = s.validateForSaleAndGetSeller(ctx, tx, req.ResourceType, req.ForSaleID)
		return err
	})
	if err != nil {
		return nil, err
	}

	// Phase 1.5: Room-counterparty validation (PASS_7B / F2).
	// The chat room's other participant (from the buyer's perspective) must
	// be exactly the resolved seller. A room with an unrelated third party,
	// a support room (other participant = uuid.Nil), or an unrelated
	// direct/negotiation room must not be usable to start a negotiation for
	// this For Sale — room membership alone is not negotiation authority.
	if req.RoomOtherParticipantID != sellerID {
		return nil, &ErrNegotiationRoomMismatch{
			BuyerID:  req.BuyerID,
			SellerID: sellerID,
			RoomID:   req.RoomID,
		}
	}

	// Phase 2: Validate buyer != seller (can be done outside transaction)
	if req.BuyerID == sellerID {
		return nil, &ErrCannotNegotiateWithSelf{
			BuyerID:  req.BuyerID,
			SellerID: sellerID,
		}
	}

	// NOTE: the bilateral block gate lives INSIDE the insert transaction
	// below (after the for-sale row lock), so a Block commit cannot
	// interleave between check and session insert. Fail-closed when unwired.

	// Phase 3+4: Check for existing active/accepted-unsettled session and create atomically
	// Canonical slot predicate: status IN ('active','accepted') AND order_id IS NULL.
	// Application lookup is fast-path defense-in-depth; the partial unique index
	// ux_negotiation_one_active_per_buyer_for_sale is the final concurrency authority.
	// The check and insert MUST be in the same transaction so the winner's commit
	// covers session + initial price history + outbox atomically; the loser rolls
	// back entirely and is translated via unique-violation handling below.
	//
	// N8-D STALE-RESOURCE AUTHORITY (external guard, not lifecycle mutator):
	// for_sale availability is validated authoritatively INSIDE this insert TX
	// via FOR UPDATE, closing the TOCTOU between Phase 1 validate and insert.
	// Lock order is for_sale FOR UPDATE before negotiation slot check/insert,
	// matching CreateFromSaleSurface's canonical for_sale → negotiation order
	// and avoiding negotiation ↔ for_sale deadlock.
	var newSession *negotiationEntity.NegotiationSession
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		// N8-D: authoritative for_sale availability inside mutation TX (FOR UPDATE).
		forSaleLocked, lockErr := s.forSaleRepo.GetForUpdate(ctx, tx, req.ForSaleID)
		if lockErr != nil {
			return &ErrResourceNotFound{
				ResourceType: req.ResourceType,
				ForSaleID:    req.ForSaleID,
			}
		}
		if forSaleLocked.Status != forSaleEntity.ForSaleStatusActive || !forSaleLocked.IsAvailable() {
			return &ErrResourceNotNegotiable{
				ResourceType: req.ResourceType,
				ForSaleID:    req.ForSaleID,
				Reason:       fmt.Sprintf("For Sale status is %s, not active/available", forSaleLocked.Status),
			}
		}
		if forSaleLocked.Visibility == forSaleEntity.ForSaleVisibilityPrivate &&
			!commerceShared.EvaluateForSaleViewAccess(commerceShared.ForSaleViewAccessInput{
				ViewerID: req.BuyerID, SellerID: forSaleLocked.SellerID,
				RecipientBuyerID: forSaleLocked.RecipientBuyerID,
				Status:           string(forSaleLocked.Status), Visibility: string(forSaleLocked.Visibility),
			}) {
			return &ErrResourceNotNegotiable{ResourceType: req.ResourceType, ForSaleID: req.ForSaleID, Reason: "buyer is not authorized for this private For Sale"}
		}
		if !forSaleLocked.NegotiationEnabled {
			return &ErrResourceNotNegotiable{
				ResourceType: req.ResourceType,
				ForSaleID:    req.ForSaleID,
				Reason:       "negotiation is disabled for this For Sale",
			}
		}
		// LISTING PRICE CAP: the offer is validated against the SAME locked
		// for_sale row that authorizes the negotiation. One authority, no
		// client-supplied price and no stale session snapshot.
		if err := validateOfferWithinForSale(
			forSaleLocked.ID,
			req.InitialPrice,
			forSaleLocked.PricePerUnit.Int64(),
		); err != nil {
			return err
		}

		// BLOCK GATE (in-tx): deny a new session when a block is active in
		// either direction. Runs after the for-sale row lock (seller is
		// authoritative) and before the slot check + insert, all under the
		// canonical pair advisory lock on this same tx — so a concurrent
		// Block commit either serializes before this check (denied) or after
		// this commit (session stands, existing-session rules apply).
		// Fail-closed when the authority is unwired or errors.
		// Existing sessions created before the block are unaffected; they
		// continue to terminal state via counter/accept (no block check there).
		if s.blockChecker == nil {
			return fmt.Errorf("relationship block authority not wired: refusing negotiation")
		}
		if err := s.blockChecker.AcquireFollowLock(ctx, tx, req.BuyerID, forSaleLocked.SellerID); err != nil {
			return fmt.Errorf("acquire relationship lock failed: %w", err)
		}
		blocked, err := s.blockChecker.ExistsBlock(ctx, tx, req.BuyerID, forSaleLocked.SellerID)
		if err != nil {
			return fmt.Errorf("failed to check block relationship: %w", err)
		}
		if blocked {
			return &ErrNegotiationBlockedByRelationship{
				BuyerID:  req.BuyerID,
				SellerID: forSaleLocked.SellerID,
			}
		}

		existingSession, checkErr := s.negotiationRepo.GetActiveSessionByResourceAndBuyer(
			ctx, tx, req.ResourceType, req.ForSaleID, req.BuyerID)
		if checkErr != nil {
			return fmt.Errorf("failed to check existing session: %w", checkErr)
		}
		if existingSession != nil {
			return &ErrActiveSessionExists{
				SessionID: existingSession.ID,
				ForSaleID: req.ForSaleID,
				BuyerID:   req.BuyerID,
			}
		}

		newSession = negotiationEntity.NewNegotiationSession(
			req.ResourceType,
			req.ForSaleID,
			req.BuyerID,
			sellerID,
		)
		newSession.SetChatRoomID(req.RoomID)
		// Set current_price from initial price with validation
		if err := newSession.SetCurrentPrice(req.InitialPrice); err != nil {
			return fmt.Errorf("failed to set initial price: %w", err)
		}

		if err := s.negotiationRepo.CreateSession(ctx, tx, newSession); err != nil {
			if isNegotiationActiveSlotUniqueViolation(err) {
				return &ErrActiveSessionExists{
					ForSaleID: req.ForSaleID,
					BuyerID:   req.BuyerID,
				}
			}
			return fmt.Errorf("failed to create negotiation session: %w", err)
		}

		// Create audit log for initial proposal
		priceHistory := negotiationEntity.NewNegotiationPriceHistory(
			newSession.ID,
			newSession.ProposalSequence,
			nil,              // old_price is nil for initial proposal
			req.InitialPrice, // new_price
			req.BuyerID,
			"initial_proposal",
		)
		if err := s.negotiationRepo.CreatePriceHistoryEntry(ctx, tx, priceHistory); err != nil {
			return fmt.Errorf("failed to create price history: %w", err)
		}

		// Emit negotiation.started event (NON-FINANCIAL)
		// Chat domain will consume this to send the initial proposal message
		// directly into chat_room_id (PASS_8A / F4) — chat_room_id is included
		// here (unlike before Pass 7B) because it is now known synchronously
		// at session-creation time; the notification worker's DB-fallback
		// lookup remains as a defensive no-op for any other caller.
		payload := fmt.Sprintf(`{
			"session_id":"%s",
			"chat_room_id":"%s",
			"resource_type":"%s",
			"resource_id":"%s",
			"buyer_id":"%s",
			"seller_id":"%s",
			"initial_price":%d,
			"note":"%s"
		}`,
			newSession.ID,
			negotiationChatRoomIDStr(newSession.ChatRoomID),
			newSession.ResourceType,
			newSession.ForSaleID,
			newSession.BuyerID,
			newSession.SellerID,
			req.InitialPrice,
			req.Note,
		)

		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("negotiation.started", newSession.ID, []byte(payload))); err != nil {
			return fmt.Errorf("failed to insert outbox event: %w", err)
		}

		s.log.Info("Negotiation started",
			zap.String("session_id", newSession.ID.String()),
			zap.String("resource_type", string(newSession.ResourceType)),
			zap.String("for_sale_id", newSession.ForSaleID.String()),
			zap.String("buyer_id", newSession.BuyerID.String()),
			zap.String("seller_id", newSession.SellerID.String()),
			zap.Int64("initial_price", req.InitialPrice),
		)

		return nil
	})

	if err != nil {
		return nil, err
	}

	return newSession, nil
}

// SendCounterOffer sends a new price proposal in an active negotiation.
//
// TRANSACTION: All operations happen within a single transaction.
// VALIDATION:
//   - Session exists and is active
//   - Sender is buyer or seller (participant)
//   - Chat room is associated with session
//   - Price > 0 (business rule)
//   - Price is not absurd (guard against obvious errors)
//   - Session is not expired
//
// EMITS: negotiation.message_sent event (non-financial, for chat update)
//
// NEGOTIATION → CHAT UNIFICATION:
// - Sends proposal via ChatService.SendMessage with MessageTypeNegotiationProposal
// - Updates current_price as the authoritative source
//
// PRICE SECURITY HARDENING:
// - Uses SetCurrentPrice() with validation
// - Proposal sequence increments automatically (optimistic locking)
func (s *NegotiationService) SendCounterOffer(
	ctx context.Context,
	req SendCounterOfferRequest,
) (*negotiationEntity.NegotiationSession, error) {
	// THE COMMAND'S RESULT IS THE COMMITTED SESSION. Returning only an error
	// forced the HTTP layer to answer {"message":"Counter offer sent"}, and the
	// mobile counter flow then parsed data.id as null — "Failed to counter
	// offer: type 'Null'" — while the counter had ALREADY committed. The client
	// never refreshed its turn state, so the same side could counter twice and
	// invert the proposal_sequence parity the buyer's CTA is derived from.
	var committed *negotiationEntity.NegotiationSession
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// N8-D: Canonical lock order is for_sale FOR UPDATE → negotiation FOR UPDATE
		// to match CreateFromSaleSurface and avoid deadlock. We need ForSaleID
		// before we can lock for_sale, so peek via non-locking GetSession (ForSaleID
		// is immutable) then acquire locks in order.
		peek, peekErr := s.negotiationRepo.GetSession(ctx, tx, req.SessionID)
		if peekErr != nil {
			return fmt.Errorf("failed to peek session: %w", peekErr)
		}
		forSaleLocked, forSaleErr := s.forSaleRepo.GetForUpdate(ctx, tx, peek.ForSaleID)
		if forSaleErr != nil {
			return &ErrResourceNotFound{
				ResourceType: negotiationEntity.NegotiationResourceForSale,
				ForSaleID:    peek.ForSaleID,
			}
		}
		if forSaleLocked.Status != forSaleEntity.ForSaleStatusActive || !forSaleLocked.IsAvailable() {
			return &ErrResourceNotNegotiable{
				ResourceType: negotiationEntity.NegotiationResourceForSale,
				ForSaleID:    peek.ForSaleID,
				Reason:       fmt.Sprintf("For Sale status is %s, not active/available", forSaleLocked.Status),
			}
		}
		if !forSaleLocked.NegotiationEnabled {
			return &ErrResourceNotNegotiable{
				ResourceType: negotiationEntity.NegotiationResourceForSale,
				ForSaleID:    peek.ForSaleID,
				Reason:       "negotiation is disabled for this For Sale",
			}
		}

		// Step 1: Lock session for update (now that for_sale is already locked)
		session, err := s.negotiationRepo.GetSessionForUpdate(ctx, tx, req.SessionID)
		if err != nil {
			return fmt.Errorf("failed to lock session: %w", err)
		}
		if session.ForSaleID != forSaleLocked.ID {
			return fmt.Errorf("negotiation sale mismatch after lock: session_for_sale_id=%s, for_sale_id=%s", session.ForSaleID, forSaleLocked.ID)
		}
		if err := validateNegotiationForSaleAccess(forSaleLocked, session, req.SenderID); err != nil {
			return err
		}

		// Step 2: Ensure session is active
		if err := session.EnsureSessionActive(); err != nil {
			return err
		}

		// Step 2.5: Check if session is expired
		if session.IsExpired() {
			return &ErrNegotiationExpired{
				SessionID: req.SessionID,
				ExpiresAt: session.ExpiresAt,
			}
		}

		// Step 2.6: Both participants must have active accounts.
		// Suspended users cannot send counter-offers.
		if err := s.EnsureParticipantsActive(ctx, session); err != nil {
			return err
		}

		// Step 3: Validate sender is a participant
		if !session.IsParticipant(req.SenderID) {
			return &negotiationEntity.UnauthorizedParticipantError{
				SessionID: req.SessionID,
				UserID:    req.SenderID,
			}
		}

		// Step 3.4: ROOM-SESSION BINDING. The session row is locked above;
		// reject a mutation addressed through any other room before turn,
		// price, history, status, or outbox work.
		if err := validateSessionRoomBinding(session, req.RoomID); err != nil {
			return err
		}

		// Step 3.5: TURN AUTHORITY (server-side).
		//
		// Alternating counter is a BUSINESS RULE, so it is enforced here and
		// never derived by a client from proposal_sequence parity: a double
		// counter by one side inverted that parity and disabled the CTA of the
		// party that was actually owed a response.
		history, histErr := s.negotiationRepo.GetPriceHistoryBySession(ctx, tx, session.ID)
		if histErr != nil {
			return fmt.Errorf("failed to read price history for turn check: %w", histErr)
		}
		if counterTurnDenied(history, req.SenderID) {
			return &ErrNotYourTurn{SessionID: session.ID, UserID: req.SenderID}
		}

		// Step 3.6: LISTING PRICE CAP — the incoming counter is measured
		// against the for_sale row locked above (the only listing-price
		// authority), never against a client value or the previous offer.
		if err := validateOfferWithinForSale(
			forSaleLocked.ID,
			req.Price,
			forSaleLocked.PricePerUnit.Int64(),
		); err != nil {
			return err
		}

		// Step 4: Update current_price with validation (authoritative source)
		// This will validate price > 0, price not absurd, and increment proposal_sequence
		oldPrice := session.CurrentPrice
		if err := session.SetCurrentPrice(req.Price); err != nil {
			return fmt.Errorf("failed to set current price: %w", err)
		}

		// Step 5.5: Create audit log for price change
		priceHistory := negotiationEntity.NewNegotiationPriceHistory(
			session.ID,
			session.ProposalSequence,
			oldPrice,  // old_price (nil for initial proposal)
			req.Price, // new_price
			req.SenderID,
			"counter_offer",
		)
		if err := s.negotiationRepo.CreatePriceHistoryEntry(ctx, tx, priceHistory); err != nil {
			return fmt.Errorf("failed to create price history: %w", err)
		}

		// Step 6: Persist changes
		if err := s.negotiationRepo.UpdateSession(ctx, tx, session); err != nil {
			return fmt.Errorf("failed to update session: %w", err)
		}

		// Step 7: Emit negotiation.message_sent event (NON-FINANCIAL)
		// chat_room_id is included so the notification worker can deeplink to the chat.
		// resource_type/resource_id let the chat consumer build a proposal
		// attachment with full product identity (same shape as negotiation.started).
		payload := fmt.Sprintf(`{
			"session_id":"%s",
			"chat_room_id":"%s",
			"resource_type":"%s",
			"resource_id":"%s",
			"buyer_id":"%s",
			"seller_id":"%s",
			"sender_id":"%s",
			"price":%d,
			"proposal_sequence":%d
		}`,
			req.SessionID,
			negotiationChatRoomIDStr(session.ChatRoomID),
			session.ResourceType,
			session.ForSaleID,
			session.BuyerID,
			session.SellerID,
			req.SenderID,
			req.Price,
			session.ProposalSequence,
		)

		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithSuffix(
			"negotiation.message_sent",
			req.SessionID,
			[]byte(payload),
			// ONE KEY PER PROPOSAL: this event legitimately repeats on the same
			// session (every counter). The bare per-session key made ON CONFLICT
			// DO NOTHING drop every counter after the first — history advanced,
			// chat never saw the proposal.
			fmt.Sprintf("%d", session.ProposalSequence),
		)); err != nil {
			return fmt.Errorf("failed to insert outbox event: %w", err)
		}

		s.log.Info("Negotiation counter-offer sent",
			zap.String("session_id", req.SessionID.String()),
			zap.String("sender_id", req.SenderID.String()),
			zap.Int64("price", req.Price),
			zap.Int64("proposal_sequence", session.ProposalSequence),
		)

		committed = session
		return nil
	})

	if err != nil {
		return nil, err
	}

	return committed, nil
}

// counterTurnDenied reports whether userID already made the LAST price change
// (history is newest-first). The same authoritative rule governs both
// countering and accepting: the author of the current proposal may not act on
// their own proposal; the counterparty owns the response. Pure so the turn
// rule has a proof that needs no database.
func counterTurnDenied(history []*negotiationEntity.NegotiationPriceHistory, userID uuid.UUID) bool {
	return len(history) > 0 && history[0].ChangedByUserID == userID
}

// validateOfferWithinForSale enforces the ONE upper bound on a negotiation
// amount: the offer may not exceed the current for_sale listing price. The
// caller supplies prices read from the SAME locked for_sale row; this helper
// never reads client input or a session snapshot. Equal is allowed; minimum
// (>0) remains SetCurrentPrice's concern.
func validateOfferWithinForSale(forSaleID uuid.UUID, offerPrice, forSalePrice int64) error {
	if offerPrice > forSalePrice {
		return &ErrOfferAboveForSale{
			ForSaleID:    forSaleID,
			OfferPrice:   offerPrice,
			ForSalePrice: forSalePrice,
		}
	}
	return nil
}

// validateSessionRoomBinding is the ONE room-scoped authorization check for
// mutations. The route's room must be the room the session was created in;
// a session without a room fails closed. Called after the session row is
// locked and before any status, price, history, or outbox mutation.
func validateSessionRoomBinding(
	session *negotiationEntity.NegotiationSession,
	requestRoomID uuid.UUID,
) error {
	if session.ChatRoomID == nil || *session.ChatRoomID != requestRoomID {
		return &ErrSessionRoomMismatch{
			SessionID:     session.ID,
			RequestRoomID: requestRoomID,
			SessionRoomID: session.ChatRoomID,
		}
	}
	return nil
}

// CanViewerAct is the canonical projection of "may this viewer act on the
// current proposal" for a conversation surface. It derives the answer ONLY
// from Commerce facts: participation, session lifecycle, and the authoritative
// last price-change author (counterTurnDenied). It NEVER derives turn from
// proposal_sequence parity — that client-side reconstruction was a duplicate
// authority (see counterTurnDenied's doc and the runtime bug it caused).
//
// Pure so the projection has a proof that needs no database.
func CanViewerAct(
	session *negotiationEntity.NegotiationSession,
	history []*negotiationEntity.NegotiationPriceHistory,
	viewerID uuid.UUID,
) bool {
	if session == nil || !session.IsParticipant(viewerID) {
		return false
	}
	if session.Status != negotiationEntity.NegotiationStatusActive {
		return false
	}
	if session.IsExpired() || session.IsSettled() {
		return false
	}
	return !counterTurnDenied(history, viewerID)
}

// ViewerCanAct is the database-backed entry point for the canonical
// negotiation actionability projection. It reads the authoritative price
// history and delegates the decision to CanViewerAct — one evaluator, owned by
// Commerce, consumed verbatim by conversation surfaces.
func (s *NegotiationService) ViewerCanAct(
	ctx context.Context,
	session *negotiationEntity.NegotiationSession,
	viewerID uuid.UUID,
) (bool, error) {
	if session == nil || !session.IsParticipant(viewerID) {
		return false, nil
	}
	var canAct bool
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		history, histErr := s.negotiationRepo.GetPriceHistoryBySession(ctx, tx, session.ID)
		if histErr != nil {
			return histErr
		}
		canAct = CanViewerAct(session, history, viewerID)
		return nil
	})
	if err != nil {
		return false, err
	}
	return canAct, nil
}

// AcceptNegotiation accepts the current price proposal.
//
// TRANSACTION: All operations happen within a single transaction.
// VALIDATION:
//   - Session exists and is active
//   - Actor is a buyer or seller participant (both sides may accept)
//   - Session is not expired
//   - current_price must be set and valid
//   - current_price consistency check (defensive)
//
// DEAL VALIDITY: accept refreshes ExpiresAt to accept+24h (owner truth).
//
// PRICE SECURITY HARDENING:
// - Validates current_price before acceptance
// - Creates audit log for acceptance
// - Sets accepted_price atomically from current_price
//
// EMITS: negotiation.accepted event with "Buy" button indicator (NON-FINANCIAL)
// NOTE: Does NOT create an order - order creation is a separate user action.
func (s *NegotiationService) AcceptNegotiation(
	ctx context.Context,
	req AcceptNegotiationRequest,
) (*negotiationEntity.NegotiationSession, error) {
	var acceptedSession *negotiationEntity.NegotiationSession

	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// N8-D: Canonical lock order for_sale FOR UPDATE → negotiation FOR UPDATE
		peek, peekErr := s.negotiationRepo.GetSession(ctx, tx, req.SessionID)
		if peekErr != nil {
			return fmt.Errorf("failed to peek session: %w", peekErr)
		}
		forSaleLocked, forSaleErr := s.forSaleRepo.GetForUpdate(ctx, tx, peek.ForSaleID)
		if forSaleErr != nil {
			return &ErrResourceNotFound{
				ResourceType: negotiationEntity.NegotiationResourceForSale,
				ForSaleID:    peek.ForSaleID,
			}
		}
		if forSaleLocked.Status != forSaleEntity.ForSaleStatusActive || !forSaleLocked.IsAvailable() {
			return &ErrResourceNotNegotiable{
				ResourceType: negotiationEntity.NegotiationResourceForSale,
				ForSaleID:    peek.ForSaleID,
				Reason:       fmt.Sprintf("For Sale status is %s, not active/available", forSaleLocked.Status),
			}
		}
		if !forSaleLocked.NegotiationEnabled {
			return &ErrResourceNotNegotiable{
				ResourceType: negotiationEntity.NegotiationResourceForSale,
				ForSaleID:    peek.ForSaleID,
				Reason:       "negotiation is disabled for this For Sale",
			}
		}

		// Step 1: Lock session for update (after for_sale)
		session, err := s.negotiationRepo.GetSessionForUpdate(ctx, tx, req.SessionID)
		if err != nil {
			return fmt.Errorf("failed to lock session: %w", err)
		}
		if session.ForSaleID != forSaleLocked.ID {
			return fmt.Errorf("negotiation sale mismatch after lock: session_for_sale_id=%s, for_sale_id=%s", session.ForSaleID, forSaleLocked.ID)
		}

		// Step 2: Ensure session is active
		if err := session.EnsureSessionActive(); err != nil {
			return err
		}

		// Step 2.5: Check if session is expired
		if session.IsExpired() {
			return &ErrNegotiationExpired{
				SessionID: req.SessionID,
				ExpiresAt: session.ExpiresAt,
			}
		}

		// Step 2.6: Both participants must have active accounts.
		// Suspended users cannot accept negotiations.
		if err := s.EnsureParticipantsActive(ctx, session); err != nil {
			return err
		}

		// Step 3: Validate the actor is a participant. Owner truth: BOTH sides
		// hold Terima — the buyer may accept a seller counter, the seller may
		// accept the buyer's offer. Non-participants stay rejected via the
		// canonical UnauthorizedParticipantError.
		if !session.IsParticipant(req.ActorID) {
			return &negotiationEntity.UnauthorizedParticipantError{
				SessionID: req.SessionID,
				UserID:    req.ActorID,
			}
		}
		if err := validateNegotiationForSaleAccess(forSaleLocked, session, req.ActorID); err != nil {
			return err
		}

		// Step 3.4: ROOM-SESSION BINDING. Locked session above; reject any
		// mutation addressed through another room before turn/price/status.
		if err := validateSessionRoomBinding(session, req.RoomID); err != nil {
			return err
		}

		// Step 3.5: TURN AUTHORITY (acceptance side).
		//
		// The participant who made the last price change OWNS the current
		// proposal; accepting it belongs to the counterparty. Without this
		// guard a participant can create an offer and immediately accept it,
		// binding accepted_price (and therefore checkout) without the other
		// side's consent. Reuse the same authoritative price-history rule as
		// counter — never proposal_sequence parity, never client visibility.
		history, histErr := s.negotiationRepo.GetPriceHistoryBySession(ctx, tx, session.ID)
		if histErr != nil {
			return fmt.Errorf("failed to read price history for accept turn check: %w", histErr)
		}
		if counterTurnDenied(history, req.ActorID) {
			return &ErrNotYourTurn{SessionID: session.ID, UserID: req.ActorID}
		}

		// Step 3.6: LISTING PRICE CAP — acceptance may only settle a proposal
		// that is still within the CURRENT for_sale price. The row was locked
		// above, so a concurrent price update cannot slip between this check
		// and AcceptWithPrice. A nil current_price is left to AcceptWithPrice's
		// canonical NoPriceError.
		if session.CurrentPrice != nil {
			if err := validateOfferWithinForSale(
				forSaleLocked.ID,
				*session.CurrentPrice,
				forSaleLocked.PricePerUnit.Int64(),
			); err != nil {
				return err
			}
		}

		// ============================================================
		// PREVENT MULTIPLE ACCEPTED NEGOTIATIONS
		// ============================================================
		// Check if there's already an accepted negotiation for this For Sale+buyer.
		// This prevents confusing state where buyer has multiple accepted prices for the same sale.
		existingAccepted, err := s.negotiationRepo.GetAcceptedSessionByResourceAndBuyer(
			ctx, tx, session.ResourceType, session.ForSaleID, session.BuyerID)
		if err != nil {
			return fmt.Errorf("failed to check existing accepted sessions: %w", err)
		}
		if existingAccepted != nil && existingAccepted.ID != session.ID {
			return &negotiationEntity.ErrMultipleAcceptedNegotiations{
				BuyerID:    session.BuyerID,
				ForSaleID:  session.ForSaleID,
				ExistingID: existingAccepted.ID,
				NewID:      session.ID,
			}
		}

		// Step 4: Transition to accepted with price (sets accepted_price and accepted_at)
		// This includes validation of current_price (must be set and valid)
		if err := session.AcceptWithPrice(); err != nil {
			return err
		}

		// Step 5: Create audit log for price acceptance
		// This creates a price history entry for the acceptance event
		priceHistory := negotiationEntity.NewNegotiationPriceHistory(
			session.ID,
			session.ProposalSequence,
			session.CurrentPrice,   // old_price = current_price
			*session.AcceptedPrice, // new_price = accepted_price
			req.ActorID,
			"price_accepted",
		)
		if err := s.negotiationRepo.CreatePriceHistoryEntry(ctx, tx, priceHistory); err != nil {
			return fmt.Errorf("failed to create price history: %w", err)
		}

		// Step 6: Persist changes
		if err := s.negotiationRepo.UpdateSession(ctx, tx, session); err != nil {
			return fmt.Errorf("failed to update session: %w", err)
		}

		acceptedSession = session

		// Step 7: Emit accepted event with "Buy" button (NON-FINANCIAL)
		// The chat UI will show a "Buy" button to the buyer.
		// chat_room_id included so mobile notification deeplinks to negotiation chat,
		// not to an order (order does not exist yet at acceptance time).
		// actor_id = the participant who accepted, so the notification worker can
		// persist a REAL actor: notifications.actor_id has a FK to users(id) and
		// rejects the uuid.Nil sentinel (SQLSTATE 23503).
		payload := fmt.Sprintf(`{
			"session_id":"%s",
			"chat_room_id":"%s",
			"resource_type":"%s",
			"resource_id":"%s",
			"buyer_id":"%s",
			"seller_id":"%s",
			"actor_id":"%s",
			"accepted_price":%d,
			"proposal_sequence":%d
		}`,
			session.ID,
			negotiationChatRoomIDStr(session.ChatRoomID),
			session.ResourceType,
			session.ForSaleID,
			session.BuyerID,
			session.SellerID,
			req.ActorID,
			*session.AcceptedPrice,
			session.ProposalSequence,
		)

		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("negotiation.accepted", session.ID, []byte(payload))); err != nil {
			return fmt.Errorf("failed to insert outbox event: %w", err)
		}

		s.log.Info("Negotiation accepted",
			zap.String("session_id", req.SessionID.String()),
			zap.String("actor_id", req.ActorID.String()),
			zap.Int64("accepted_price", *session.AcceptedPrice),
			zap.Int64("proposal_sequence", session.ProposalSequence),
		)

		return nil
	})

	if err != nil {
		return nil, err
	}

	return acceptedSession, nil
}

// CancelNegotiation cancels an active negotiation session.
//
// TRANSACTION: All operations happen within a single transaction.
// VALIDATION:
//   - Session exists and is active
//   - Session is not expired
//   - Actor is a buyer or seller participant (Tolak for both sides)
//
// EMITS: negotiation.cancelled event (NON-FINANCIAL)
//
// RETURNS: the committed cancelled session, so HTTP can answer with the same
// session envelope as start/counter/accept/get. Returning only an error forced
// a message-only body that mobile could not parse as a session.
//
// NEGOTIATION EXPIRY CONSISTENCY: Prevents cancellation of expired negotiations.
func (s *NegotiationService) CancelNegotiation(
	ctx context.Context,
	req CancelNegotiationRequest,
) (*negotiationEntity.NegotiationSession, error) {
	var cancelled *negotiationEntity.NegotiationSession
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		// Preserve commerce's lock order: For Sale first, then negotiation.
		peek, err := s.negotiationRepo.GetSession(ctx, tx, req.SessionID)
		if err != nil {
			return fmt.Errorf("failed to peek session: %w", err)
		}
		forSaleLocked, err := s.forSaleRepo.GetForUpdate(ctx, tx, peek.ForSaleID)
		if err != nil {
			return &ErrResourceNotFound{ResourceType: peek.ResourceType, ForSaleID: peek.ForSaleID}
		}
		session, err := s.negotiationRepo.GetSessionForUpdate(ctx, tx, req.SessionID)
		if err != nil {
			return fmt.Errorf("failed to lock session: %w", err)
		}
		if session.ForSaleID != forSaleLocked.ID {
			return fmt.Errorf("negotiation sale mismatch after lock: session_for_sale_id=%s, for_sale_id=%s", session.ForSaleID, forSaleLocked.ID)
		}

		// Step 2: Ensure session is active
		if err := session.EnsureSessionActive(); err != nil {
			return err
		}

		// Step 2.5: Check if session is expired
		// NEGOTIATION EXPIRY CONSISTENCY: Prevent cancellation of expired negotiations
		if session.IsExpired() {
			return &ErrNegotiationExpired{
				SessionID: req.SessionID,
				ExpiresAt: session.ExpiresAt,
			}
		}

		// Step 3: Validate the actor is a participant. Owner truth: both sides
		// hold Tolak (reject).
		if !session.IsParticipant(req.ActorID) {
			return &negotiationEntity.UnauthorizedParticipantError{
				SessionID: req.SessionID,
				UserID:    req.ActorID,
			}
		}
		if err := validateNegotiationForSaleAccess(forSaleLocked, session, req.ActorID); err != nil {
			return err
		}

		// Step 3.4: ROOM-SESSION BINDING. Locked session above; reject any
		// cancel addressed through another room before the status transition.
		if err := validateSessionRoomBinding(session, req.RoomID); err != nil {
			return err
		}

		// Step 4: Transition to cancelled
		if err := session.Cancel(); err != nil {
			return err
		}

		// Step 5: Persist changes
		if err := s.negotiationRepo.UpdateSession(ctx, tx, session); err != nil {
			return fmt.Errorf("failed to update session: %w", err)
		}

		// Step 6: Emit cancelled event (NON-FINANCIAL)
		// actor_id = the participant who cancelled (both sides hold Tolak), so the
		// notification worker can persist a REAL actor: notifications.actor_id has
		// a FK to users(id) and rejects the uuid.Nil sentinel (SQLSTATE 23503).
		payload := fmt.Sprintf(`{
			"session_id":"%s",
			"chat_room_id":"%s",
			"buyer_id":"%s",
			"seller_id":"%s",
			"actor_id":"%s"
		}`,
			session.ID,
			func() string {
				if session.ChatRoomID != nil {
					return session.ChatRoomID.String()
				}
				return ""
			}(),
			session.BuyerID,
			session.SellerID,
			req.ActorID,
		)

		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("negotiation.cancelled", session.ID, []byte(payload))); err != nil {
			return fmt.Errorf("failed to insert outbox event: %w", err)
		}

		s.log.Info("Negotiation cancelled",
			zap.String("session_id", req.SessionID.String()),
			zap.String("actor_id", req.ActorID.String()),
		)

		cancelled = session
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cancelled, nil
}

// ExpireSession transitions a negotiation session from active to expired.
// This is called by the NegotiationExpireWorker when a session passes its expires_at time.
//
// NEGOTIATION LIFECYCLE HARDENING:
// - Expired sessions cannot proceed to order creation
// - Expiration does NOT affect inventory - it only affects the agreement layer
// - This operation is idempotent - calling on already-expired session is safe
func (s *NegotiationService) ExpireSession(
	ctx context.Context,
	sessionID uuid.UUID,
) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		// Step 1: Lock session for update
		session, err := s.negotiationRepo.GetSessionForUpdate(ctx, tx, sessionID)
		if err != nil {
			return fmt.Errorf("failed to lock session: %w", err)
		}

		// Step 2: Transition to expired (idempotent - safe if already expired)
		// N5: settled negotiations are terminal and must not be expired.
		if session.IsSettled() {
			s.log.Debug("Negotiation already settled, skip expiry",
				zap.String("session_id", sessionID.String()),
				zap.String("order_id", session.OrderID.String()),
			)
			return nil
		}
		if err := session.Expire(); err != nil {
			// If already in a terminal state, that's fine for the worker
			if session.Status.IsTerminal() {
				s.log.Debug("Negotiation already in terminal state",
					zap.String("session_id", sessionID.String()),
					zap.String("status", string(session.Status)),
				)
				return nil
			}
			return err
		}

		// Step 3: Persist changes
		if err := s.negotiationRepo.UpdateSession(ctx, tx, session); err != nil {
			return fmt.Errorf("failed to update session: %w", err)
		}

		// Step 4: Emit negotiation.expired event (NON-FINANCIAL)
		// chat_room_id included so mobile notification deeplinks to negotiation chat.
		payload := fmt.Sprintf(`{
			"session_id":"%s",
			"chat_room_id":"%s",
			"buyer_id":"%s"
		}`,
			session.ID,
			negotiationChatRoomIDStr(session.ChatRoomID),
			session.BuyerID,
		)

		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("negotiation.expired", session.ID, []byte(payload))); err != nil {
			return fmt.Errorf("failed to insert outbox event: %w", err)
		}

		s.log.Info("Negotiation expired",
			zap.String("session_id", sessionID.String()),
		)

		return nil
	})
}

// GetExpiredSessions retrieves active negotiations that have passed their expires_at time.
// Used by the NegotiationExpireWorker to find sessions to expire.
// Uses FOR UPDATE SKIP LOCKED for concurrent worker support.
func (s *NegotiationService) GetExpiredSessions(
	ctx context.Context,
	limit int,
) ([]*negotiationEntity.NegotiationSession, error) {
	var sessions []*negotiationEntity.NegotiationSession
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		sessions, err = s.negotiationRepo.GetExpiredSessions(ctx, tx, limit)
		return err
	})

	return sessions, err
}

// GetSession retrieves a negotiation session without locking.
func (s *NegotiationService) GetSession(
	ctx context.Context,
	sessionID uuid.UUID,
) (*negotiationEntity.NegotiationSession, error) {
	var session *negotiationEntity.NegotiationSession
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		session, err = s.negotiationRepo.GetSession(ctx, tx, sessionID)
		return err
	})

	return session, err
}

// CanViewerReadSession revalidates the session participants against persisted
// For Sale state before a conversation handler returns negotiation data. A
// historical buyer mismatch on a still-Private listing is denied without
// rewriting the participant or its accepted price.
func (s *NegotiationService) CanViewerReadSession(
	ctx context.Context,
	session *negotiationEntity.NegotiationSession,
	viewerID uuid.UUID,
) (bool, error) {
	if session == nil || !session.IsParticipant(viewerID) {
		return false, nil
	}
	var allowed bool
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		sale, err := s.forSaleRepo.GetByID(ctx, tx, session.ForSaleID)
		if err != nil {
			return err
		}
		if sale.SellerID != session.SellerID {
			return nil
		}
		if sale.Visibility == forSaleEntity.ForSaleVisibilityPrivate {
			if sale.RecipientBuyerID == nil || session.BuyerID != *sale.RecipientBuyerID {
				return nil
			}
			allowed = commerceShared.EvaluateForSaleViewAccess(commerceShared.ForSaleViewAccessInput{
				ViewerID: viewerID, SellerID: sale.SellerID, RecipientBuyerID: sale.RecipientBuyerID,
				Status: string(sale.Status), Visibility: string(sale.Visibility),
			})
			return nil
		}
		allowed = sale.Visibility == forSaleEntity.ForSaleVisibilityPublic
		return nil
	})
	return allowed, err
}

// validateNegotiationForSaleAccess is the mutation-side guard for a locked
// For Sale row. Existing participant and state-machine checks remain separate;
// this only enforces current listing entitlement and the persisted buyer bind.
func validateNegotiationForSaleAccess(
	sale *forSaleEntity.ForSale,
	session *negotiationEntity.NegotiationSession,
	actorID uuid.UUID,
) error {
	if sale.SellerID != session.SellerID {
		return &negotiationEntity.UnauthorizedParticipantError{SessionID: session.ID, UserID: actorID}
	}
	if sale.Visibility != forSaleEntity.ForSaleVisibilityPrivate {
		return nil
	}
	if sale.RecipientBuyerID == nil || session.BuyerID != *sale.RecipientBuyerID {
		return &ErrResourceNotNegotiable{ResourceType: session.ResourceType, ForSaleID: sale.ID, Reason: "stored negotiation buyer does not match the Private For Sale recipient"}
	}
	if !commerceShared.EvaluateForSaleViewAccess(commerceShared.ForSaleViewAccessInput{
		ViewerID: actorID, SellerID: sale.SellerID, RecipientBuyerID: sale.RecipientBuyerID,
		Status: string(sale.Status), Visibility: string(sale.Visibility),
	}) {
		return &negotiationEntity.UnauthorizedParticipantError{SessionID: session.ID, UserID: actorID}
	}
	return nil
}

// NOTE: ListMessages has been removed as part of Negotiation → Chat unification.
// Messages should now be retrieved via ChatService.ListMessages using the chat_room_id
// associated with the negotiation session.

// validateForSaleAndGetSeller validates that a For Sale exists and returns its seller ID.
//
// CONTRACT ENFORCEMENT:
// - For Sale exists and is active
// - For Sale has negotiation_enabled = true
//
// NOTE: offer and collection domains have been removed.
// Negotiation now only supports For Sale resource type.
func (s *NegotiationService) validateForSaleAndGetSeller(
	ctx context.Context,
	tx db.Tx,
	resourceType negotiationEntity.NegotiationResourceType,
	forSaleID uuid.UUID,
) (uuid.UUID, error) {
	// Only For Sale resource type is supported
	if resourceType != negotiationEntity.NegotiationResourceForSale {
		return uuid.Nil, &ErrResourceTypeNotImplemented{
			ResourceType: resourceType,
		}
	}

	// Fetch For Sale for validation
	forSale, err := s.forSaleRepo.GetByID(ctx, tx, forSaleID)
	if err != nil {
		return uuid.Nil, &ErrResourceNotFound{
			ResourceType: resourceType,
			ForSaleID:    forSaleID,
		}
	}

	// Guard: For Sale must be active
	if forSale.Status != forSaleEntity.ForSaleStatusActive {
		return uuid.Nil, &ErrResourceNotNegotiable{
			ResourceType: resourceType,
			ForSaleID:    forSaleID,
			Reason:       fmt.Sprintf("For Sale status is %s, not active", forSale.Status),
		}
	}

	// CONTRACT ENFORCEMENT: For Sale must have negotiation enabled
	if !forSale.NegotiationEnabled {
		return uuid.Nil, &ErrResourceNotNegotiable{
			ResourceType: resourceType,
			ForSaleID:    forSaleID,
			Reason:       "negotiation is disabled for this For Sale",
		}
	}

	return forSale.SellerID, nil
}

// negotiationChatRoomIDStr returns the string form of a nullable chat room UUID.
// Returns empty string when nil, so payload JSON fields are safe to embed directly.
func negotiationChatRoomIDStr(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

// ============================================================================
// ERROR TYPES
// ============================================================================

// ErrCannotNegotiateWithSelf is returned when buyer tries to negotiate with themselves.
type ErrCannotNegotiateWithSelf struct {
	BuyerID  uuid.UUID
	SellerID uuid.UUID
}

func (e *ErrCannotNegotiateWithSelf) Error() string {
	return fmt.Sprintf("cannot negotiate with yourself: buyer_id=%s, seller_id=%s",
		e.BuyerID, e.SellerID)
}

// ErrNegotiationRoomMismatch is returned when the chat room supplied to
// StartNegotiation does not have the resolved seller as its other
// participant (PASS_7B / F2) — e.g. an unrelated direct room, a support
// room, or a room shared with a third party who is not the seller.
type ErrNegotiationRoomMismatch struct {
	BuyerID  uuid.UUID
	SellerID uuid.UUID
	RoomID   uuid.UUID
}

func (e *ErrNegotiationRoomMismatch) Error() string {
	return fmt.Sprintf("chat room %s counterparty is not the seller: buyer_id=%s, seller_id=%s",
		e.RoomID, e.BuyerID, e.SellerID)
}

// ErrActiveSessionExists is returned when an active session already exists.
type ErrActiveSessionExists struct {
	SessionID uuid.UUID
	ForSaleID uuid.UUID
	BuyerID   uuid.UUID
}

func (e *ErrActiveSessionExists) Error() string {
	return fmt.Sprintf("active negotiation session already exists: session_id=%s, for_sale_id=%s, buyer_id=%s",
		e.SessionID, e.ForSaleID, e.BuyerID)
}

// ErrResourceNotFound is returned when the resource to negotiate doesn't exist.
type ErrResourceNotFound struct {
	ResourceType negotiationEntity.NegotiationResourceType
	ForSaleID    uuid.UUID
}

func (e *ErrResourceNotFound) Error() string {
	return fmt.Sprintf("For Sale not found: resource_type=%s, for_sale_id=%s",
		e.ResourceType, e.ForSaleID)
}

// ErrResourceNotNegotiable is returned when the resource exists but cannot be negotiated.
type ErrResourceNotNegotiable struct {
	ResourceType negotiationEntity.NegotiationResourceType
	ForSaleID    uuid.UUID
	Reason       string
}

func (e *ErrResourceNotNegotiable) Error() string {
	return fmt.Sprintf("For Sale not negotiable: resource_type=%s, for_sale_id=%s, reason=%s",
		e.ResourceType, e.ForSaleID, e.Reason)
}

// ErrResourceTypeNotImplemented is returned for resource types not yet implemented.
type ErrResourceTypeNotImplemented struct {
	ResourceType negotiationEntity.NegotiationResourceType
}

func (e *ErrResourceTypeNotImplemented) Error() string {
	return fmt.Sprintf("resource type not yet implemented: resource_type=%s",
		e.ResourceType)
}

// ErrInvalidResourceType is returned for invalid resource types.
type ErrInvalidResourceType struct {
	ResourceType negotiationEntity.NegotiationResourceType
}

func (e *ErrInvalidResourceType) Error() string {
	return fmt.Sprintf("invalid resource type: resource_type=%s",
		e.ResourceType)
}

// ErrNotYourTurn is returned when the participant already made the last price
// change — the alternating-turn rule of an active negotiation, enforced on
// both counter and acceptance.
type ErrNotYourTurn struct {
	SessionID uuid.UUID
	UserID    uuid.UUID
}

func (e *ErrNotYourTurn) Error() string {
	return fmt.Sprintf("not your turn to act on negotiation: session_id=%s, user_id=%s",
		e.SessionID, e.UserID)
}

// ErrOfferAboveForSale is returned when a negotiation amount would exceed the
// current For Sale listing price. It covers initial offers, counteroffers, and
// acceptance of an existing proposal whose price no longer fits the listing.
type ErrOfferAboveForSale struct {
	ForSaleID    uuid.UUID
	OfferPrice   int64
	ForSalePrice int64
}

func (e *ErrOfferAboveForSale) Error() string {
	return fmt.Sprintf(
		"offer price exceeds current for_sale listing price: for_sale_id=%s, offer_price=%d, listing_price=%d",
		e.ForSaleID, e.OfferPrice, e.ForSalePrice,
	)
}

// ErrSessionRoomMismatch is returned when a mutation is addressed through a
// chat room other than the one the negotiation session is bound to. It also
// covers sessions with no chat_room_id (fail closed).
type ErrSessionRoomMismatch struct {
	SessionID     uuid.UUID
	RequestRoomID uuid.UUID
	SessionRoomID *uuid.UUID
}

func (e *ErrSessionRoomMismatch) Error() string {
	if e.SessionRoomID == nil {
		return fmt.Sprintf(
			"negotiation session has no bound chat room: session_id=%s, request_room_id=%s",
			e.SessionID, e.RequestRoomID,
		)
	}
	return fmt.Sprintf(
		"negotiation session belongs to a different chat room: session_id=%s, request_room_id=%s, session_room_id=%s",
		e.SessionID, e.RequestRoomID, *e.SessionRoomID,
	)
}

// ErrNegotiationExpired is returned when attempting to operate on an expired negotiation.
// NEGOTIATION LIFECYCLE: Expired negotiations cannot proceed to order creation.
// This does NOT affect inventory - expiration only affects the agreement layer.
type ErrNegotiationExpired struct {
	SessionID uuid.UUID
	ExpiresAt *time.Time
}

func (e *ErrNegotiationExpired) Error() string {
	if e.ExpiresAt == nil {
		return fmt.Sprintf("negotiation expired: session_id=%s", e.SessionID)
	}
	return fmt.Sprintf("negotiation expired: session_id=%s, expired_at=%s",
		e.SessionID, e.ExpiresAt)
}

// ErrNegotiationBlockedByRelationship is returned when a block exists between buyer and seller.
// A new negotiation cannot be started if either party has blocked the other.
// Existing sessions (created before the block) continue unaffected until terminal state.
type ErrNegotiationBlockedByRelationship struct {
	BuyerID  uuid.UUID
	SellerID uuid.UUID
}

func (e *ErrNegotiationBlockedByRelationship) Error() string {
	return fmt.Sprintf("cannot start negotiation: block relationship exists between buyer %s and seller %s",
		e.BuyerID, e.SellerID)
}

// isNegotiationActiveSlotUniqueViolation reports whether err is a PostgreSQL unique
// violation for ux_negotiation_one_active_per_buyer_for_sale. Uses structured
// pgconn.PgError Code+ConstraintName when available; falls back to constraint
// name substring for wrapped errors. Does NOT remap unrelated unique violations.
func isNegotiationActiveSlotUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" && pgErr.ConstraintName == "ux_negotiation_one_active_per_buyer_for_sale" {
			return true
		}
		// Some drivers surface constraint via message even when structured field empty
		if pgErr.ConstraintName == "" && pgErr.Code == "23505" && strings.Contains(pgErr.Message, "ux_negotiation_one_active_per_buyer_for_sale") {
			return true
		}
		return false
	}
	// Fallback for wrapped errors where pgconn is not directly unwrappable
	return strings.Contains(err.Error(), "ux_negotiation_one_active_per_buyer_for_sale")
}
