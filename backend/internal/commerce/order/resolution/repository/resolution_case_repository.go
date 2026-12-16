package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	"github.com/hishumi/backend/pkg/db"
)

// Event is an immutable audit-trail row for a Resolution Case.
type Event struct {
	ID         uuid.UUID
	CaseID     uuid.UUID
	ActorID    *uuid.UUID
	ActorRole  string
	EventType  string
	FromStatus *string
	ToStatus   *string
	Metadata   []byte
	CreatedAt  time.Time
}

// ListFilters are the admin list filters.
type ListFilters struct {
	Status *string
	OrderID *uuid.UUID
	Limit  int
	Offset int
}

// Repository is the persistence authority for Resolution Cases.
type Repository interface {
	Create(ctx context.Context, tx db.Tx, c *entity.Case) error
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Case, error)
	GetByIDForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Case, error)
	GetByOrderID(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Case, error)
	GetActiveByOrderID(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Case, error)
	Update(ctx context.Context, tx db.Tx, c *entity.Case) error
	HasActiveCase(ctx context.Context, tx db.Tx, orderID uuid.UUID) (bool, error)
	FindSellerTimeouts(ctx context.Context, tx db.Tx, limit int) ([]uuid.UUID, error)
	List(ctx context.Context, tx db.Tx, f ListFilters) ([]*entity.Case, int64, error)
	CreateEvent(ctx context.Context, tx db.Tx, e *Event) error
	ListEvents(ctx context.Context, tx db.Tx, caseID uuid.UUID) ([]*Event, error)
}
