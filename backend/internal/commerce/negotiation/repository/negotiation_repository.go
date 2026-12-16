package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/negotiation/entity"
	"github.com/hishumi/backend/pkg/db"
)

// Repository defines the interface for negotiation persistence.
//
// NEGOTIATION → CHAT UNIFICATION:
// - Message-related methods (CreateMessage, ListMessages) have been removed
// - Messages are now handled by ChatService
// - This repository only manages session state
type Repository interface {
	// CreateSession persists a new negotiation session within a transaction.
	CreateSession(ctx context.Context, tx db.Tx, session *entity.NegotiationSession) error

	// GetSession retrieves a session without locking (for read-only operations).
	GetSession(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.NegotiationSession, error)

	// GetSessionForUpdate retrieves a session with FOR UPDATE lock.
	// This prevents concurrent modifications and must be used within a transaction.
	GetSessionForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.NegotiationSession, error)

	// GetActiveSessionByResourceAndBuyer retrieves the active session for a given For Sale and buyer.
	// Returns nil if no active session exists.
	GetActiveSessionByResourceAndBuyer(
		ctx context.Context,
		tx db.Tx,
		resourceType entity.NegotiationResourceType,
		resourceID, buyerID uuid.UUID,
	) (*entity.NegotiationSession, error)

	// GetAcceptedSessionByResourceAndBuyer retrieves an accepted negotiation session for a given For Sale and buyer.
	// Returns nil if no accepted session exists.
	GetAcceptedSessionByResourceAndBuyer(
		ctx context.Context,
		tx db.Tx,
		resourceType entity.NegotiationResourceType,
		resourceID, buyerID uuid.UUID,
	) (*entity.NegotiationSession, error)

	// GetLatestSessionByChatRoomID retrieves the most recently updated negotiation session
	// for a given chat room, regardless of status. Returns nil if no session exists.
	// Used for chat-centric negotiation status queries.
	GetLatestSessionByChatRoomID(
		ctx context.Context,
		tx db.Tx,
		chatRoomID uuid.UUID,
	) (*entity.NegotiationSession, error)

	// UpdateSession persists session changes within a transaction.
	// Canonical settlement writes OrderID on the locked session via UpdateSession;
	// there is no separate UpdateOrderID authority.
	UpdateSession(ctx context.Context, tx db.Tx, session *entity.NegotiationSession) error

	// GetExpiredSessions retrieves active negotiations that have passed their expires_at time.
	// Uses FOR UPDATE SKIP LOCKED for concurrent worker support.
	// Returns up to limit sessions that should be expired.
	GetExpiredSessions(ctx context.Context, tx db.Tx, limit int) ([]*entity.NegotiationSession, error)

	// PRICE SECURITY AUDIT: Price history methods

	// CreatePriceHistoryEntry creates a new price history entry.
	CreatePriceHistoryEntry(ctx context.Context, tx db.Tx, history *entity.NegotiationPriceHistory) error

	// GetPriceHistoryBySession retrieves all price history entries for a session, ordered by created_at DESC.
	GetPriceHistoryBySession(ctx context.Context, tx db.Tx, sessionID uuid.UUID) ([]*entity.NegotiationPriceHistory, error)

	// GetPriceHistoryByUser retrieves all price history entries for a user, ordered by created_at DESC.
	GetPriceHistoryByUser(ctx context.Context, tx db.Tx, userID uuid.UUID, limit int) ([]*entity.NegotiationPriceHistory, error)

	// BulkCancelClosableByForSale is the ONE closure rule for a listing that
	// became unavailable (sold or withdrawn):
	//   - active AND order_id IS NULL       -> cancelled
	//   - accepted AND order_id IS NULL     -> cancelled
	//   - ANY session WITH order_id         -> untouched (settled order truth)
	//   - cancelled / expired               -> untouched (terminal)
	// It returns exactly the rows updated, so the lifecycle consumer records
	// one durable delivery obligation per session whose closure actually
	// committed, in the SAME transaction. Re-delivery is a no-op (returns zero
	// rows), so it cannot create duplicate obligations.
	BulkCancelClosableByForSale(
		ctx context.Context,
		tx db.Tx,
		forSaleID uuid.UUID,
	) ([]*entity.NegotiationSession, error)
}
