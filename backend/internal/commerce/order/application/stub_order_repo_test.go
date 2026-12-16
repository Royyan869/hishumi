package application

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	"github.com/hishumi/backend/pkg/db"
)

// stubOrderRepo is a minimal OrderRepository test double shared by the
// completion-service unit tests. Only the stubbed methods work; everything
// else delegates to the embedded nil interface and panics if reached.
type stubOrderRepo struct {
	orderrepository.OrderRepository

	getForUpdateFn  func(context.Context, db.Tx, uuid.UUID) (*entity.Order, error)
	getByIDFn       func(context.Context, db.Tx, uuid.UUID) (*entity.Order, error)
	updateStatusFn  func(context.Context, db.Tx, *entity.Order) error
	updateStatusErr error
	updateStatusCalls int
	lastUpdated     *entity.Order
	getOrderItemsFn func(context.Context, db.Tx, uuid.UUID) ([]*entity.OrderItem, error)
}

func (r *stubOrderRepo) GetByID(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Order, error) {
	if r.getByIDFn != nil {
		return r.getByIDFn(ctx, tx, orderID)
	}
	return nil, errors.New("stubOrderRepo: GetByID not stubbed")
}

func (r *stubOrderRepo) GetForUpdate(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Order, error) {
	if r.getForUpdateFn != nil {
		return r.getForUpdateFn(ctx, tx, orderID)
	}
	return nil, errors.New("stubOrderRepo: GetForUpdate not stubbed")
}

func (r *stubOrderRepo) UpdateStatusTx(ctx context.Context, tx db.Tx, order *entity.Order) error {
	r.updateStatusCalls++
	r.lastUpdated = order
	if r.updateStatusFn != nil {
		return r.updateStatusFn(ctx, tx, order)
	}
	return r.updateStatusErr
}

func (r *stubOrderRepo) GetOrderItems(ctx context.Context, tx db.Tx, orderID uuid.UUID) ([]*entity.OrderItem, error) {
	if r.getOrderItemsFn != nil {
		return r.getOrderItemsFn(ctx, tx, orderID)
	}
	return nil, nil
}
