package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	ordermedia "github.com/hishumi/backend/internal/commerce/order/media"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	refundEntity "github.com/hishumi/backend/internal/finance/refund/entity"
	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// OrderRepository handles order persistence using pgx-based DB layer.
// It enforces row-level locking for concurrent state transitions.
type OrderRepository struct{}

// NewOrderRepository creates a new OrderRepository.
func NewOrderRepository() *OrderRepository {
	return &OrderRepository{}
}

// CreateOrderTx persists a new order within a transaction.
func (r *OrderRepository) CreateOrderTx(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
) error {
	// Marshal address snapshot to JSONB
	var addressSnapshotJSON []byte
	if order.AddressSnapshot != nil {
		addrBytes, err := json.Marshal(order.AddressSnapshot)
		if err != nil {
			return fmt.Errorf("marshal address snapshot failed: %w", err)
		}
		addressSnapshotJSON = addrBytes
	} else {
		addressSnapshotJSON = nil
	}

	// Marshal shipping origin snapshot to JSONB
	var originSnapshotJSON []byte
	if order.ShippingOrigin != nil {
		originBytes, err := json.Marshal(order.ShippingOrigin)
		if err != nil {
			return fmt.Errorf("marshal shipping origin snapshot failed: %w", err)
		}
		originSnapshotJSON = originBytes
	}

	mediaSnapshotJSON := ordermedia.Encode(order.MediaSnapshot)

	_, err := tx.Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id,
			source_type, source_id, negotiation_id,
			quantity, unit_price, subtotal, shipping_total, commission_percent,
			commission_amount, service_fee_amount, total_payable_amount,
			buyer_funded_base_amount,
			status,
			auto_release_at, idempotency_key,
			shipping_option_id, shipping_option_name, shipping_transport_type,
			preparation_time_snapshot, ready_to_ship_by, address_snapshot,
			pricing_token_id,
			payment_expires_at,
			shipping_source, shipping_origin_snapshot,
			shipping_quote_id, shipping_quote_price,
			order_number,
			completed_at, created_at, updated_at,
			payment_method_code, seller_store_name_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone,
			media_snapshot
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
		        $15,
		        $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27,
		        $28, $29, $30, $31, $32, $33, $34, $35, $36, $37, $38, $39, $40, $41)
	`,
		order.ID,
		order.BuyerID,
		order.SellerID,
		string(order.SourceType),
		order.SourceID,
		order.NegotiationID,
		order.Quantity,
		order.UnitPrice.Int64(),
		order.Subtotal.Int64(),
		order.ShippingTotal.Int64(),
		order.CommissionPercent,
		order.CommissionAmount.Int64(),
		order.ServiceFeeAmount.Int64(),
		order.TotalPayableAmount.Int64(),
		order.BuyerFundedBaseAmount.Int64(), // CANONICAL buyer-funded base = PD + S (fee F is NEVER part of it)
		string(order.Status),
		order.AutoReleaseAt,
		order.IdempotencyKey,
		order.ShippingSetupID,
		order.ShippingSetupName,
		order.ShippingTransportType,
		order.PreparationTimeSnapshot,
		order.ReadyToShipBy,
		addressSnapshotJSON,
		order.PricingTokenID,
		order.PaymentExpiresAt,
		order.ShippingSource,
		originSnapshotJSON,
		order.ShippingQuoteID,
		order.ShippingQuotePrice,
		order.OrderNumber,
		order.CompletedAt,
		order.CreatedAt,
		order.UpdatedAt,
		order.PaymentMethodCode,
		order.SellerStoreNameSnapshot,
		order.SenderName,
		order.SenderPhone,
		order.RecipientName,
		order.RecipientPhone,
		mediaSnapshotJSON,
	)

	if err != nil {
		errStr := err.Error()
		isUnique := db.IsUniqueViolation(err) || strings.Contains(errStr, "23505") || strings.Contains(strings.ToLower(errStr), "duplicate key")
		if isUnique {
			if order.PricingTokenID != nil &&
				(strings.Contains(errStr, "idx_orders_pricing_token_id") || strings.Contains(errStr, "pricing_token_id")) {
				return orderrepository.ErrDuplicatePricingToken
			}
			if order.IdempotencyKey != nil && strings.Contains(errStr, "idx_orders_buyer_idempotency") {
				return orderrepository.ErrDuplicateIdempotencyKey
			}
		}
		return fmt.Errorf("create order failed: %w", err)
	}

	return nil
}

// GetByID retrieves an order without locking (for read-only operations).
func (r *OrderRepository) GetByID(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) (*entity.Order, error) {
	var id, buyerID, sellerID, sourceID uuid.UUID
	var shippingSetupID sql.NullString // NULLABLE: nil when using shipping quote
	var negotiationID sql.NullString
	var pricingTokenID sql.NullString // Pricing token ID (prevents double-ordering)
	var quantity int
	var unitPrice, subtotal, shippingTotal, commissionPercent, commissionAmount int64
	var serviceFeeAmount, totalPayableAmount, buyerFundedBaseAmount int64
	var status, sourceType string
	var shippingSetupName, shippingTransportType sql.NullString // NULLABLE in DB
	var trackingNumber sql.NullString
	var proofType sql.NullString
	var shippingProofMedia sql.NullString
	var shippingNote sql.NullString
	var orderNum sql.NullString
	var autoReleaseAt sql.NullTime
	var confirmationExtendedAt sql.NullTime
	var completedAt sql.NullTime
	var confirmationExtensionUsed bool
	var idempotencyKey sql.NullString
	var preparationTimeSnapshot sql.NullString // NULLABLE in DB
	var readyToShipBy sql.NullTime
	var addressSnapshotJSON []byte
	var originSnapshotJSON []byte
	var shippingSourceDB sql.NullString
	var shippingQuoteIDDB sql.NullString
	var shippingQuotePriceDB sql.NullInt64
	var paymentMethodCodeDB sql.NullString
	var paymentExpiresAt sql.NullTime
	var storeNameSnapshotDB sql.NullString
	var mediaSnapshotJSON []byte
	var senderNameDB, senderPhoneDB, recipientNameDB, recipientPhoneDB sql.NullString
	var cancelReasonDB sql.NullString
	var createdAt, updatedAt time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, buyer_id, seller_id,
		       source_type, source_id, negotiation_id,
		       quantity, unit_price, subtotal, shipping_total,
		       commission_percent, commission_amount, service_fee_amount, total_payable_amount, buyer_funded_base_amount,
		       status, auto_release_at,
		       confirmation_extension_used, confirmation_extended_at, idempotency_key,
		       shipping_option_id, shipping_option_name, shipping_transport_type,
	       tracking_number, proof_type, shipping_proof_media, shipping_note,
		       order_number,
		       preparation_time_snapshot, ready_to_ship_by, address_snapshot,
		       pricing_token_id,
		       payment_expires_at,
		       shipping_source, shipping_origin_snapshot,
		       shipping_quote_id, shipping_quote_price,
		       payment_method_code,
		       seller_store_name_snapshot,
		       sender_name, sender_phone, recipient_name, recipient_phone,
		       media_snapshot,
		       cancel_reason,
		       completed_at, created_at, updated_at
		FROM orders
		WHERE id = $1
	`, orderID).Scan(
		&id, &buyerID, &sellerID,
		&sourceType, &sourceID, &negotiationID,
		&quantity, &unitPrice, &subtotal, &shippingTotal,
		&commissionPercent, &commissionAmount, &serviceFeeAmount, &totalPayableAmount, &buyerFundedBaseAmount,
		&status, &autoReleaseAt, &confirmationExtensionUsed, &confirmationExtendedAt, &idempotencyKey,
		&shippingSetupID, &shippingSetupName, &shippingTransportType,
		&trackingNumber, &proofType, &shippingProofMedia, &shippingNote,
		&orderNum,
		&preparationTimeSnapshot, &readyToShipBy, &addressSnapshotJSON,
		&pricingTokenID,
		&paymentExpiresAt,
		&shippingSourceDB, &originSnapshotJSON,
		&shippingQuoteIDDB, &shippingQuotePriceDB,
		&paymentMethodCodeDB,
		&storeNameSnapshotDB,
		&senderNameDB, &senderPhoneDB, &recipientNameDB, &recipientPhoneDB,
		&mediaSnapshotJSON,
		&cancelReasonDB,
		&completedAt, &createdAt, &updatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("order not found: %s", orderID)
		}
		return nil, fmt.Errorf("get order failed: %w", err)
	}

	// Unmarshal address snapshot from JSONB
	var shippingDestination *addressentity.AddressSnapshot
	if addressSnapshotJSON != nil {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(addressSnapshotJSON, &snapshot); err == nil {
			shippingDestination = &snapshot
		}
	}

	// Unmarshal shipping origin snapshot from JSONB
	var shippingOrigin *addressentity.AddressSnapshot
	if originSnapshotJSON != nil {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(originSnapshotJSON, &snapshot); err == nil {
			shippingOrigin = &snapshot
		}
	}

	order := &entity.Order{
		ID:                    id,
		BuyerID:               buyerID,
		SellerID:              sellerID,
		SourceType:            entity.OrderSourceType(sourceType),
		SourceID:              sourceID,
		NegotiationID:         db.ToUUIDPtr(negotiationID),
		PricingTokenID:        db.ToUUIDPtr(pricingTokenID),
		Quantity:              quantity,
		UnitPrice:             money.New(unitPrice),
		Subtotal:              money.New(subtotal),
		ShippingTotal:         money.New(shippingTotal),
		CommissionPercent:     commissionPercent,
		CommissionAmount:      money.New(commissionAmount),
		ServiceFeeAmount:      money.New(serviceFeeAmount),
		TotalPayableAmount:    money.New(totalPayableAmount),
		BuyerFundedBaseAmount: money.New(buyerFundedBaseAmount),
		ShippingSetupID:       db.ToUUIDPtr(shippingSetupID),
		ShippingSetupName:     shippingSetupName.String,
		ShippingTransportType: shippingTransportType.String,
		// Shipping Proof fields
		ProofType:          db.ToStringPtr(proofType),
		TrackingNumber:     db.ToStringPtr(trackingNumber),
		ShippingProofMedia: db.ToStringPtr(shippingProofMedia),
		ShippingNote:       db.ToStringPtr(shippingNote),
		OrderNumber:        db.ToStringPtr(orderNum),
		// Shipping Source + Origin + Quote
		ShippingSource:     db.ToStringPtr(shippingSourceDB),
		ShippingOrigin:     shippingOrigin,
		ShippingQuoteID:    db.ToUUIDPtr(shippingQuoteIDDB),
		ShippingQuotePrice: db.ToInt64Ptr(shippingQuotePriceDB),
		PaymentMethodCode:  db.ToStringPtr(paymentMethodCodeDB),
		// Seller store snapshot: NOT NULL since 000141 (backfilled from
		// seller_profiles); .String is exact, never a live fallback.
		SellerStoreNameSnapshot: storeNameSnapshotDB.String,
		// Sender + recipient contacts: NOT NULL since 000142, frozen at creation.
		SenderName:     senderNameDB.String,
		SenderPhone:    senderPhoneDB.String,
		RecipientName:  recipientNameDB.String,
		RecipientPhone: recipientPhoneDB.String,
		// Shipping Readiness Snapshot
		PreparationTimeSnapshot:   preparationTimeSnapshot.String,
		ReadyToShipBy:             db.ToTimePtr(readyToShipBy),
		AddressSnapshot:           shippingDestination,
		Status:                    entity.Status(status),
				ConfirmationExtensionUsed: confirmationExtensionUsed,
		IdempotencyKey:            db.ToStringPtr(idempotencyKey),
		CancelReason:              db.ToStringPtr(cancelReasonDB),
		// Immutable product media snapshot (orders.media_snapshot). Stable
		// storage references; read surfaces resolve the URL/thumbnail.
		MediaSnapshot: ordermedia.Decode(mediaSnapshotJSON),
		CreatedAt:     createdAt,
		UpdatedAt:     updatedAt,
	}

	if autoReleaseAt.Valid {
		ts := autoReleaseAt.Time
		order.AutoReleaseAt = &ts
	}

	if confirmationExtendedAt.Valid {
		ts := confirmationExtendedAt.Time
		order.ConfirmationExtendedAt = &ts
	}

	if completedAt.Valid {
		ts := completedAt.Time
		order.CompletedAt = &ts
	}

	if paymentExpiresAt.Valid {
		order.PaymentExpiresAt = paymentExpiresAt.Time
	}

	return order, nil
}

// GetForUpdate retrieves an order with FOR UPDATE lock.
// This prevents concurrent modifications and must be used within a transaction.
func (r *OrderRepository) GetForUpdate(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) (*entity.Order, error) {
	var id, buyerID, sellerID, sourceID uuid.UUID
	var shippingSetupID sql.NullString // NULLABLE: nil when using shipping quote
	var negotiationID sql.NullString
	var pricingTokenID sql.NullString // Pricing token ID (prevents double-ordering)
	var quantity int
	var unitPrice, subtotal, shippingTotal, commissionPercent, commissionAmount int64
	var serviceFeeAmount, totalPayableAmount, buyerFundedBaseAmount int64
	var status, sourceType string
	var shippingSetupName, shippingTransportType sql.NullString // NULLABLE in DB
	var trackingNumber sql.NullString
	var proofType sql.NullString
	var shippingProofMedia sql.NullString
	var shippingNote sql.NullString
	var orderNum sql.NullString
	var autoReleaseAt sql.NullTime
	var confirmationExtendedAt sql.NullTime
	var completedAt sql.NullTime
	var confirmationExtensionUsed bool
	var idempotencyKey sql.NullString
	var preparationTimeSnapshot sql.NullString // NULLABLE in DB
	var readyToShipBy sql.NullTime
	var addressSnapshotJSON []byte
	var originSnapshotJSON []byte
	var shippingSourceDB sql.NullString
	var shippingQuoteIDDB sql.NullString
	var shippingQuotePriceDB sql.NullInt64
	var paymentMethodCodeDB sql.NullString
	var paymentExpiresAt sql.NullTime
	var storeNameSnapshotDB sql.NullString
	var senderNameDB, senderPhoneDB, recipientNameDB, recipientPhoneDB sql.NullString
	var cancelReasonDB sql.NullString
	var createdAt, updatedAt time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, buyer_id, seller_id,
		       source_type, source_id, negotiation_id,
		       quantity, unit_price, subtotal, shipping_total,
		       commission_percent, commission_amount, service_fee_amount, total_payable_amount, buyer_funded_base_amount,
		       status, auto_release_at,
		       confirmation_extension_used, confirmation_extended_at, idempotency_key,
		       shipping_option_id, shipping_option_name, shipping_transport_type,
	       tracking_number, proof_type, shipping_proof_media, shipping_note,
		       order_number,
		       preparation_time_snapshot, ready_to_ship_by, address_snapshot,
		       pricing_token_id,
		       payment_expires_at,
		       shipping_source, shipping_origin_snapshot,
		       shipping_quote_id, shipping_quote_price,
		       payment_method_code,
		       seller_store_name_snapshot,
		       sender_name, sender_phone, recipient_name, recipient_phone,
		       cancel_reason,
		       completed_at, created_at, updated_at
		FROM orders
		WHERE id = $1
		FOR UPDATE
	`, orderID).Scan(
		&id, &buyerID, &sellerID,
		&sourceType, &sourceID, &negotiationID,
		&quantity, &unitPrice, &subtotal, &shippingTotal,
		&commissionPercent, &commissionAmount, &serviceFeeAmount, &totalPayableAmount, &buyerFundedBaseAmount,
		&status, &autoReleaseAt, &confirmationExtensionUsed, &confirmationExtendedAt, &idempotencyKey,
		&shippingSetupID, &shippingSetupName, &shippingTransportType,
		&trackingNumber, &proofType, &shippingProofMedia, &shippingNote,
		&orderNum,
		&preparationTimeSnapshot, &readyToShipBy, &addressSnapshotJSON,
		&pricingTokenID,
		&paymentExpiresAt,
		&shippingSourceDB, &originSnapshotJSON,
		&shippingQuoteIDDB, &shippingQuotePriceDB,
		&paymentMethodCodeDB,
		&storeNameSnapshotDB,
		&senderNameDB, &senderPhoneDB, &recipientNameDB, &recipientPhoneDB,
		&cancelReasonDB,
		&completedAt, &createdAt, &updatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("order not found: %s", orderID)
		}
		return nil, fmt.Errorf("get order for update failed: %w", err)
	}

	// Unmarshal address snapshot from JSONB
	var shippingDestination *addressentity.AddressSnapshot
	if addressSnapshotJSON != nil {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(addressSnapshotJSON, &snapshot); err == nil {
			shippingDestination = &snapshot
		}
	}

	// Unmarshal shipping origin snapshot from JSONB
	var shippingOrigin *addressentity.AddressSnapshot
	if originSnapshotJSON != nil {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(originSnapshotJSON, &snapshot); err == nil {
			shippingOrigin = &snapshot
		}
	}

	order := &entity.Order{
		ID:                    id,
		BuyerID:               buyerID,
		SellerID:              sellerID,
		SourceType:            entity.OrderSourceType(sourceType),
		SourceID:              sourceID,
		NegotiationID:         db.ToUUIDPtr(negotiationID),
		PricingTokenID:        db.ToUUIDPtr(pricingTokenID),
		Quantity:              quantity,
		UnitPrice:             money.New(unitPrice),
		Subtotal:              money.New(subtotal),
		ShippingTotal:         money.New(shippingTotal),
		CommissionPercent:     commissionPercent,
		CommissionAmount:      money.New(commissionAmount),
		ServiceFeeAmount:      money.New(serviceFeeAmount),
		TotalPayableAmount:    money.New(totalPayableAmount),
		BuyerFundedBaseAmount: money.New(buyerFundedBaseAmount),
		ShippingSetupID:       db.ToUUIDPtr(shippingSetupID),
		ShippingSetupName:     shippingSetupName.String,
		ShippingTransportType: shippingTransportType.String,
		// Shipping Proof fields
		ProofType:          db.ToStringPtr(proofType),
		TrackingNumber:     db.ToStringPtr(trackingNumber),
		ShippingProofMedia: db.ToStringPtr(shippingProofMedia),
		ShippingNote:       db.ToStringPtr(shippingNote),
		OrderNumber:        db.ToStringPtr(orderNum),
		// Shipping Source + Origin + Quote
		ShippingSource:     db.ToStringPtr(shippingSourceDB),
		ShippingOrigin:     shippingOrigin,
		ShippingQuoteID:    db.ToUUIDPtr(shippingQuoteIDDB),
		ShippingQuotePrice: db.ToInt64Ptr(shippingQuotePriceDB),
		PaymentMethodCode:  db.ToStringPtr(paymentMethodCodeDB),
		// Seller store snapshot: NOT NULL since 000141 (backfilled from
		// seller_profiles); .String is exact, never a live fallback.
		SellerStoreNameSnapshot: storeNameSnapshotDB.String,
		// Sender + recipient contacts: NOT NULL since 000142, frozen at creation.
		SenderName:     senderNameDB.String,
		SenderPhone:    senderPhoneDB.String,
		RecipientName:  recipientNameDB.String,
		RecipientPhone: recipientPhoneDB.String,
		// Shipping Readiness Snapshot
		PreparationTimeSnapshot:   preparationTimeSnapshot.String,
		ReadyToShipBy:             db.ToTimePtr(readyToShipBy),
		AddressSnapshot:           shippingDestination,
		Status:                    entity.Status(status),
				ConfirmationExtensionUsed: confirmationExtensionUsed,
		IdempotencyKey:            db.ToStringPtr(idempotencyKey),
		CancelReason:              db.ToStringPtr(cancelReasonDB),
		CreatedAt:                 createdAt,
		UpdatedAt:                 updatedAt,
	}

	if autoReleaseAt.Valid {
		ts := autoReleaseAt.Time
		order.AutoReleaseAt = &ts
	}

	if confirmationExtendedAt.Valid {
		ts := confirmationExtendedAt.Time
		order.ConfirmationExtendedAt = &ts
	}

	if completedAt.Valid {
		ts := completedAt.Time
		order.CompletedAt = &ts
	}

	if paymentExpiresAt.Valid {
		order.PaymentExpiresAt = paymentExpiresAt.Time
	}

	return order, nil
}

// GetByIdempotencyKey retrieves an order by buyer_id and idempotency key without locking.
// Idempotency is scoped per-buyer, so both buyer_id and key are required.
// Returns nil if no order found with the given buyer and key.
//
// Implementation note: this performs a lightweight id lookup and then delegates
// to GetByID for the full hydrated entity, so column/Scan layout stays in one
// place.
func (r *OrderRepository) GetByIdempotencyKey(
	ctx context.Context,
	tx db.Tx,
	buyerID uuid.UUID,
	idempotencyKey string,
) (*entity.Order, error) {
	var orderID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id
		FROM orders
		WHERE buyer_id = $1 AND idempotency_key = $2
	`, buyerID, idempotencyKey).Scan(&orderID)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("get order by buyer and idempotency key failed: %w", err)
	}

	return r.GetByID(ctx, tx, orderID)
}

// GetByShippingQuoteID retrieves an order by its shipping quote ID.
// SCENARIO 6 FIX: Prevents double-order attacks from same shipping quote.
// Returns nil if no order found with the given shipping quote.
//
// NARROW PROJECTION: this reader hydrates the order's identity, status, escrow
// status, quote metadata and address snapshot only. Its sole consumer
// (shipping-quote reactivation) reads the status; money fields and lifecycle
// deadlines are NOT hydrated and must never be read from this result — use
// GetByID/GetForUpdate when the caller needs the canonical money base or
// payment/completion deadlines.
func (r *OrderRepository) GetByShippingQuoteID(
	ctx context.Context,
	tx db.Tx,
	shippingQuoteID uuid.UUID,
) (*entity.Order, error) {
	var id, buyerID, sellerID, sourceID uuid.UUID
	var shippingSetupID *uuid.UUID // NULLABLE: nil when using shipping quote
	var negotiationID *uuid.UUID
	var quantity int
	var unitPrice, subtotal, shippingTotal, commissionPercent, commissionAmount int64
	var serviceFeeAmount, totalPayableAmount int64
	var status, sourceType string
	var shippingSetupName, shippingTransportType sql.NullString // NULLABLE in DB
	var trackingNumber, shippingNote *string
	var orderNum *string
	var autoReleaseAt *time.Time
	var completedAt sql.NullTime
	var confirmationExtensionUsed bool
	var idempotencyKeyPtr *string
	var preparationTimeSnapshot sql.NullString // NULLABLE in DB
	var readyToShipBy *time.Time
	var addressSnapshotJSON []byte
	var originSnapshotJSON []byte
	var shippingSourcePtr *string
	var shippingQuoteIDPtr *uuid.UUID
	var shippingQuotePricePtr *int64
	var mediaSnapshotJSON []byte
	var createdAt, updatedAt time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, buyer_id, seller_id,
		       source_type, source_id, negotiation_id,
		       quantity, unit_price, subtotal, shipping_total, commission_percent,
		       commission_amount, service_fee_amount, total_payable_amount, status,
		       auto_release_at, confirmation_extension_used, idempotency_key,
		       shipping_option_id, shipping_option_name, shipping_transport_type,
	       tracking_number, shipping_note, order_number,
		       preparation_time_snapshot, ready_to_ship_by,
		       address_snapshot,
		       shipping_source, shipping_origin_snapshot,
		       shipping_quote_id, shipping_quote_price,
		       media_snapshot,
		       completed_at, created_at, updated_at
		FROM orders
		WHERE shipping_quote_id = $1
	`, shippingQuoteID).Scan(
		&id, &buyerID, &sellerID,
		&sourceType, &sourceID, &negotiationID,
		&quantity, &unitPrice, &subtotal, &shippingTotal, &commissionPercent,
		&commissionAmount, &serviceFeeAmount, &totalPayableAmount, &status,
		&autoReleaseAt, &confirmationExtensionUsed, &idempotencyKeyPtr,
		&shippingSetupID, &shippingSetupName, &shippingTransportType,
		&trackingNumber, &shippingNote,
		&orderNum,
		&preparationTimeSnapshot, &readyToShipBy, &addressSnapshotJSON,
		&shippingSourcePtr, &originSnapshotJSON,
		&shippingQuoteIDPtr, &shippingQuotePricePtr,
		&mediaSnapshotJSON,
		&completedAt, &createdAt, &updatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil // No order with this shipping quote
		}
		return nil, fmt.Errorf("get order by shipping quote id failed: %w", err)
	}

	// Unmarshal address snapshot from JSONB
	var shippingDestination *addressentity.AddressSnapshot
	if addressSnapshotJSON != nil {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(addressSnapshotJSON, &snapshot); err == nil {
			shippingDestination = &snapshot
		}
	}

	// Unmarshal shipping origin snapshot from JSONB
	var shippingOrigin *addressentity.AddressSnapshot
	if originSnapshotJSON != nil {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(originSnapshotJSON, &snapshot); err == nil {
			shippingOrigin = &snapshot
		}
	}

	order := &entity.Order{
		ID:                        id,
		BuyerID:                   buyerID,
		SellerID:                  sellerID,
		SourceType:                entity.OrderSourceType(sourceType),
		SourceID:                  sourceID,
		NegotiationID:             negotiationID,
		Quantity:                  quantity,
		UnitPrice:                 money.New(unitPrice),
		Subtotal:                  money.New(subtotal),
		ShippingTotal:             money.New(shippingTotal),
		CommissionPercent:         commissionPercent,
		CommissionAmount:          money.New(commissionAmount),
		ServiceFeeAmount:          money.New(serviceFeeAmount),
		TotalPayableAmount:        money.New(totalPayableAmount),
		ShippingSetupID:           shippingSetupID,
		ShippingSetupName:         shippingSetupName.String,
		ShippingTransportType:     shippingTransportType.String,
		TrackingNumber:            trackingNumber,
		ShippingNote:              shippingNote,
		OrderNumber:               orderNum,
		ShippingSource:            shippingSourcePtr,
		ShippingOrigin:            shippingOrigin,
		ShippingQuoteID:           shippingQuoteIDPtr,
		ShippingQuotePrice:        shippingQuotePricePtr,
		PreparationTimeSnapshot:   preparationTimeSnapshot.String,
		ReadyToShipBy:             readyToShipBy,
		AddressSnapshot:           shippingDestination,
		Status:                    entity.Status(status),
				ConfirmationExtensionUsed: confirmationExtensionUsed,
		IdempotencyKey:            idempotencyKeyPtr,
		CreatedAt:                 createdAt,
		UpdatedAt:                 updatedAt,
	}
	order.MediaSnapshot = ordermedia.Decode(mediaSnapshotJSON)

	if autoReleaseAt != nil {
		ts := *autoReleaseAt
		order.AutoReleaseAt = &ts
	}

	if completedAt.Valid {
		ts := completedAt.Time
		order.CompletedAt = &ts
	}

	return order, nil
}

// CountValidOrdersByShippingQuoteID counts orders in quote-blocking statuses for a shipping quote.
// Used for shipping quote reactivation validation to prevent duplicate orders.
func (r *OrderRepository) CountValidOrdersByShippingQuoteID(
	ctx context.Context,
	tx db.Tx,
	shippingQuoteID uuid.UUID,
) (int64, error) {
	var count int64

	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM orders
		WHERE shipping_quote_id = $1
		  AND status::text = ANY($2::text[])
	`, shippingQuoteID, quoteBlockingOrderStatuses()).Scan(&count)

	if err != nil {
		return 0, fmt.Errorf("count valid orders by shipping quote id failed: %w", err)
	}

	return count, nil
}

// GetByPricingTokenID retrieves an order by its pricing token ID.
func (r *OrderRepository) GetByPricingTokenID(
	ctx context.Context,
	tx db.Tx,
	pricingTokenID uuid.UUID,
) (*entity.Order, error) {
	var id, buyerID, sellerID, sourceID uuid.UUID
	var shippingSetupID sql.NullString
	var negotiationID sql.NullString
	var storedPricingTokenID sql.NullString
	var quantity int
	var unitPrice, subtotal, shippingTotal, commissionPercent, commissionAmount int64
	var serviceFeeAmount, totalPayableAmount, buyerFundedBaseAmount int64
	var status, sourceType string
	var shippingSetupName, shippingTransportType sql.NullString // NULLABLE in DB
	var trackingNumber sql.NullString
	var proofType sql.NullString
	var shippingProofMedia sql.NullString
	var shippingNote sql.NullString
	var orderNum sql.NullString
	var autoReleaseAt sql.NullTime
	var confirmationExtendedAt sql.NullTime
	var completedAt sql.NullTime
	var confirmationExtensionUsed bool
	var idempotencyKey sql.NullString
	var preparationTimeSnapshot sql.NullString // NULLABLE in DB
	var readyToShipBy sql.NullTime
	var addressSnapshotJSON []byte
	var createdAt, updatedAt time.Time

	var shippingSourceDB sql.NullString
	var originSnapshotJSON []byte
	var shippingQuoteIDDB sql.NullString
	var shippingQuotePriceDB sql.NullInt64
	var paymentMethodCodeDB sql.NullString
	var storeNameSnapshotDB sql.NullString
	var senderNameDB, senderPhoneDB, recipientNameDB, recipientPhoneDB sql.NullString
	var paymentExpiresAt sql.NullTime
	var cancelReasonDB sql.NullString
	var mediaSnapshotJSON []byte

	err := tx.QueryRow(ctx, `
		SELECT id, buyer_id, seller_id,
		       source_type, source_id, negotiation_id,
		       quantity, unit_price, subtotal, shipping_total,
		       commission_percent, commission_amount, service_fee_amount, total_payable_amount,
		       buyer_funded_base_amount,
		       status, auto_release_at,
		       confirmation_extension_used, confirmation_extended_at, idempotency_key,
		       shipping_option_id, shipping_option_name, shipping_transport_type,
	       tracking_number, proof_type, shipping_proof_media, shipping_note,
		       order_number,
		       preparation_time_snapshot, ready_to_ship_by, address_snapshot,
		       pricing_token_id,
		       payment_expires_at,
		       shipping_source, shipping_origin_snapshot,
		       shipping_quote_id, shipping_quote_price,
		       payment_method_code,
		       seller_store_name_snapshot,
		       sender_name, sender_phone, recipient_name, recipient_phone,
		       media_snapshot,
		       cancel_reason,
		       completed_at, created_at, updated_at
		FROM orders
		WHERE pricing_token_id = $1
	`, pricingTokenID).Scan(
		&id, &buyerID, &sellerID,
		&sourceType, &sourceID, &negotiationID,
		&quantity, &unitPrice, &subtotal, &shippingTotal,
		&commissionPercent, &commissionAmount, &serviceFeeAmount, &totalPayableAmount,
		&buyerFundedBaseAmount,
		&status, &autoReleaseAt, &confirmationExtensionUsed, &confirmationExtendedAt, &idempotencyKey,
		&shippingSetupID, &shippingSetupName, &shippingTransportType,
		&trackingNumber, &proofType, &shippingProofMedia, &shippingNote,
		&orderNum,
		&preparationTimeSnapshot, &readyToShipBy, &addressSnapshotJSON,
		&pricingTokenID,
		&paymentExpiresAt,
		&shippingSourceDB, &originSnapshotJSON,
		&shippingQuoteIDDB, &shippingQuotePriceDB,
		&paymentMethodCodeDB,
		&storeNameSnapshotDB,
		&senderNameDB, &senderPhoneDB, &recipientNameDB, &recipientPhoneDB,
		&mediaSnapshotJSON,
		&cancelReasonDB,
		&completedAt, &createdAt, &updatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("get order by pricing token id failed: %w", err)
	}

	var shippingDestination *addressentity.AddressSnapshot
	if addressSnapshotJSON != nil {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(addressSnapshotJSON, &snapshot); err == nil {
			shippingDestination = &snapshot
		}
	}

	var shippingOrigin *addressentity.AddressSnapshot
	if originSnapshotJSON != nil {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(originSnapshotJSON, &snapshot); err == nil {
			shippingOrigin = &snapshot
		}
	}

	order := &entity.Order{
		ID:                    id,
		BuyerID:               buyerID,
		SellerID:              sellerID,
		SourceType:            entity.OrderSourceType(sourceType),
		SourceID:              sourceID,
		NegotiationID:         db.ToUUIDPtr(negotiationID),
		PricingTokenID:        db.ToUUIDPtr(storedPricingTokenID),
		MediaSnapshot:         ordermedia.Decode(mediaSnapshotJSON),
		Quantity:              quantity,
		UnitPrice:             money.New(unitPrice),
		Subtotal:              money.New(subtotal),
		ShippingTotal:         money.New(shippingTotal),
		CommissionPercent:     commissionPercent,
		CommissionAmount:      money.New(commissionAmount),
		ServiceFeeAmount:      money.New(serviceFeeAmount),
		TotalPayableAmount:    money.New(totalPayableAmount),
		BuyerFundedBaseAmount: money.New(buyerFundedBaseAmount),
		ShippingSetupID:       db.ToUUIDPtr(shippingSetupID),
		ShippingSetupName:     shippingSetupName.String,
		ShippingTransportType: shippingTransportType.String,

		ProofType:          db.ToStringPtr(proofType),
		TrackingNumber:     db.ToStringPtr(trackingNumber),
		ShippingProofMedia: db.ToStringPtr(shippingProofMedia),
		ShippingNote:       db.ToStringPtr(shippingNote),
		OrderNumber:        db.ToStringPtr(orderNum),
		ShippingSource:     db.ToStringPtr(shippingSourceDB),
		ShippingOrigin:     shippingOrigin,
		ShippingQuoteID:    db.ToUUIDPtr(shippingQuoteIDDB),
		ShippingQuotePrice: db.ToInt64Ptr(shippingQuotePriceDB),
		PaymentMethodCode:  db.ToStringPtr(paymentMethodCodeDB),
		// Seller store snapshot: NOT NULL since 000141 (backfilled from
		// seller_profiles); .String is exact, never a live fallback.
		SellerStoreNameSnapshot: storeNameSnapshotDB.String,
		// Sender + recipient contacts: NOT NULL since 000142, frozen at creation.
		SenderName:                senderNameDB.String,
		SenderPhone:               senderPhoneDB.String,
		RecipientName:             recipientNameDB.String,
		RecipientPhone:            recipientPhoneDB.String,
		PreparationTimeSnapshot:   preparationTimeSnapshot.String,
		ReadyToShipBy:             db.ToTimePtr(readyToShipBy),
		AddressSnapshot:           shippingDestination,
		Status:                    entity.Status(status),
				ConfirmationExtensionUsed: confirmationExtensionUsed,
		IdempotencyKey:            db.ToStringPtr(idempotencyKey),
		CancelReason:              db.ToStringPtr(cancelReasonDB),
		CreatedAt:                 createdAt,
		UpdatedAt:                 updatedAt,
	}

	if autoReleaseAt.Valid {
		ts := autoReleaseAt.Time
		order.AutoReleaseAt = &ts
	}

	if confirmationExtendedAt.Valid {
		ts := confirmationExtendedAt.Time
		order.ConfirmationExtendedAt = &ts
	}

	if completedAt.Valid {
		ts := completedAt.Time
		order.CompletedAt = &ts
	}

	if paymentExpiresAt.Valid {
		order.PaymentExpiresAt = paymentExpiresAt.Time
	}

	return order, nil
}

// CreateOrderItemTx persists an order item within a transaction.
// This is called after CreateOrderTx to add line items to the order.
func (r *OrderRepository) CreateOrderItemTx(
	ctx context.Context,
	tx db.Tx,
	orderItem *entity.OrderItem,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO order_items (
			id, order_id, product_id, name, unit_price_snapshot, quantity,
			variety, size_cm, inventory_model, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`,
		orderItem.ID,
		orderItem.OrderID,
		orderItem.ProductID,
		orderItem.Name,
		orderItem.UnitPriceSnapshot.Int64(),
		orderItem.Quantity,
		orderItem.Variety,
		orderItem.SizeCM,
		orderItem.InventoryModel,
		orderItem.CreatedAt,
	)

	if err != nil {
		return fmt.Errorf("create order item failed: %w", err)
	}

	return nil
}

// UpdateStatusTx persists order status changes.
// Also persists shipping proof information when order is marked as shipped.
//
// IMMUTABILITY: Shipping proof fields (proof_type, tracking_number, shipping_proof_media)
// are immutable once the order status is 'shipped' or later. The SQL CASE statement
// prevents modification of these fields after shipping.
func (r *OrderRepository) UpdateStatusTx(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
) error {
	_, err := tx.Exec(ctx, `
		UPDATE orders
		SET status = $2,
		    auto_release_at = $3,
		    confirmation_extension_used = $4,
		    confirmation_extended_at = $5,
		    proof_type = CASE WHEN status IN ('shipped', 'completed', 'partially_refunded')
		                     THEN proof_type  -- Immutable: keep existing value
		                     ELSE $6 END,     -- Allow update only if not shipped yet
		    tracking_number = CASE WHEN status IN ('shipped', 'completed', 'partially_refunded')
		                         THEN tracking_number  -- Immutable: keep existing value
		                         ELSE $7 END,          -- Allow update only if not shipped yet
		    shipping_proof_media = CASE WHEN status IN ('shipped', 'completed', 'partially_refunded')
		                           THEN shipping_proof_media  -- Immutable: keep existing value
		                           ELSE $8 END,             -- Allow update only if not shipped yet
		    shipping_note = $9,
		    completed_at = $10,
		    cancel_reason = $11,
		    updated_at = $12
		WHERE id = $1
	`,
		order.ID,
		string(order.Status),
		order.AutoReleaseAt,
		order.ConfirmationExtensionUsed,
		order.ConfirmationExtendedAt,
		order.ProofType,
		order.TrackingNumber,
		order.ShippingProofMedia,
		order.ShippingNote,
		order.CompletedAt,
		order.CancelReason,
		order.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("update order status failed: %w", err)
	}

	return nil
}

// UpdatePaymentSelectionTx persists the already-calculated buyer-facing order
// projections once the canonical payment initiation service has resolved the
// payment method and fee. The service computes the canonical payment values first;
// this repository method only stores the projection rows for
// service_fee_amount and total_payable_amount.
//
// INVARIANT: total_payable_amount = buyer_funded_base_amount + service_fee_amount.
// This UPDATE deliberately never writes
// buyer_funded_base_amount: the buyer funding base (PD + S) is fixed at order
// creation and the payment fee may not enter it.

// PAYMENT METHOD BINDING (Phase 2 follow-up): only an unbound order (NULL —
// auction bid-win) may be bound here, to the method used at first payment.
// The WHERE guard makes "a bound order's agreed fee snapshot can never be
// overwritten by a later payment" a persistence-layer invariant, independent of
// caller discipline.
func (r *OrderRepository) UpdatePaymentSelectionTx(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	serviceFeeAmount money.Money,
	totalPayableAmount money.Money,
	paymentMethodCode string,
) error {
	_, err := tx.Exec(ctx, `
		UPDATE orders
		SET service_fee_amount = $2,
		    total_payable_amount = $3,
		    payment_method_code = $4,
		    updated_at = NOW()
		WHERE id = $1
		  AND payment_method_code IS NULL
	`,
		orderID,
		serviceFeeAmount.Int64(),
		totalPayableAmount.Int64(),
		paymentMethodCode,
	)
	if err != nil {
		return fmt.Errorf("update order payment selection failed: %w", err)
	}
	return nil
}

// FindOrdersForAutoComplete returns IDs of orders that are due for auto-completion.
// Uses FOR UPDATE SKIP LOCKED to support concurrent workers.
//
// BUSINESS RULE: the timer starts at SHIPPED; shipped is the only state awaiting
// buyer acceptance, so only shipped orders can auto-complete.
//
// CRITICAL SAFETY: Query excludes orders with an active resolution case AND
// orders with a refund that still blocks release, at the database level, to
// prevent race conditions.
//
// Query conditions:
// - status = 'shipped' - the timer starts at shipped
// - a holding escrow row exists (canonical escrow authority, NOT a projection)
// - no ACTIVE resolution case (resolution_cases.closed_at IS NULL)
// - no refund blocking release (canonical predicate: refundEntity.Refund.BlocksOrderRelease)
// - auto_release_at <= NOW()
func (r *OrderRepository) FindOrdersForAutoComplete(
	ctx context.Context,
	tx db.Tx,
	limit int,
) ([]uuid.UUID, error) {
	var orderIDs []uuid.UUID

	// Use FOR UPDATE SKIP LOCKED to allow concurrent workers to process different orders
	// Each worker locks a subset of orders, preventing duplicate processing
	//
	// CANONICAL REFUND GATE — derived from entity.Refund.BlocksOrderRelease:
	//
	//   BlocksOrderRelease(windowOpen) = IsSettlementPending()
	//                                   || (AwaitsDecision() && windowOpen)
	//
	// This query ONLY selects orders that already reached their auto-release
	// deadline (o.auto_release_at <= NOW()), which is exactly the point where the
	// order domain reports the refund window CLOSED (Order.IsRefundWindowOpen is
	// false for every row this query can return). The negotiation branch
	// therefore reduces to false, and only the settlement branch remains: a final
	// decision that owes the buyer money and has not settled at the gateway yet
	// must not be pre-empted by a release to the seller.
	//
	// Status sets come from the refund domain (single source of truth) — never
	// spell them out here, they previously drifted from the guard's predicate.
	query := `
		SELECT id
		FROM orders o
		WHERE o.status = 'shipped'
		  AND EXISTS (
		      SELECT 1 FROM escrows e
		      WHERE e.order_id = o.id AND e.status = 'holding'
		  )
		  AND o.auto_release_at <= NOW()
		  AND NOT EXISTS (
		      SELECT 1 FROM resolution_cases rc
		      WHERE rc.order_id = o.id AND rc.closed_at IS NULL
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM refunds r
		      WHERE r.order_id = o.id
		        AND r.status IN ` + refundEntity.RefundOwesBuyerStatusList + `
		        AND r.gateway_status <> 'succeeded'
		  )
		FOR UPDATE SKIP LOCKED
		LIMIT $1
	`

	rows, err := tx.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("find orders for auto-complete failed: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan order id failed: %w", err)
		}
		orderIDs = append(orderIDs, id)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("iterate order ids failed: %w", rows.Err())
	}

	return orderIDs, nil
}

// FindOverdueOrdersForCancel returns IDs of orders that are overdue for shipment.
// Uses FOR UPDATE SKIP LOCKED to support concurrent workers.
//
// ðŸ”¥ PHASE 2: AUTO-CANCEL (CRITICAL)
//
// This method finds orders that should be auto-cancelled due to shipment timeout.
//
// Query conditions:
// - status = 'paid' (only paid orders that haven't shipped)
// - a holding escrow row exists (canonical escrow authority)
// - ready_to_ship_by IS NOT NULL (deadline is set)
// - ready_to_ship_by + INTERVAL '2 days' < NOW() (grace period exceeded)
//
// The grace period (2 days) is defined by entity.FulfillmentGracePeriodDays
func (r *OrderRepository) FindOverdueOrdersForCancel(
	ctx context.Context,
	tx db.Tx,
	limit int,
) ([]uuid.UUID, error) {
	var orderIDs []uuid.UUID

	// Use FOR UPDATE SKIP LOCKED to allow concurrent workers to process different orders
	// Each worker locks a subset of orders, preventing duplicate processing
	query := `
			SELECT id
			FROM orders o
			WHERE o.status = 'paid'
			  AND EXISTS (
			      SELECT 1 FROM escrows e
			      WHERE e.order_id = o.id AND e.status = 'holding'
			  )
			  AND o.ready_to_ship_by IS NOT NULL
			  AND o.ready_to_ship_by + (INTERVAL '1 day' * 2) < NOW()
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		`

	rows, err := tx.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("find overdue orders for cancel failed: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan order id failed: %w", err)
		}
		orderIDs = append(orderIDs, id)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("iterate order ids failed: %w", rows.Err())
	}

	return orderIDs, nil
}

// CreateShippingProofTx creates a shipping proof within a transaction.
func (r *OrderRepository) CreateShippingProofTx(
	ctx context.Context,
	tx db.Tx,
	proof *entity.ShippingProof,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO shipping_proofs (
			id, order_id, seller_id, media_url, created_at
		)
		VALUES ($1, $2, $3, $4, $5)
	`, proof.ID, proof.OrderID, proof.SellerID, proof.MediaURL, proof.CreatedAt)

	if err != nil {
		return fmt.Errorf("create shipping proof failed: %w", err)
	}

	return nil
}

// GetShippingProofsByOrderID retrieves all shipping proofs for an order.
func (r *OrderRepository) GetShippingProofsByOrderID(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) ([]*entity.ShippingProof, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, order_id, seller_id, media_url, created_at
		FROM shipping_proofs
		WHERE order_id = $1
		ORDER BY created_at DESC
	`, orderID)

	if err != nil {
		return nil, fmt.Errorf("get shipping proofs failed: %w", err)
	}
	defer rows.Close()

	var proofs []*entity.ShippingProof
	for rows.Next() {
		var proof entity.ShippingProof
		err := rows.Scan(
			&proof.ID,
			&proof.OrderID,
			&proof.SellerID,
			&proof.MediaURL,
			&proof.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan shipping proof failed: %w", err)
		}
		proofs = append(proofs, &proof)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("iterate shipping proofs failed: %w", rows.Err())
	}

	return proofs, nil
}
