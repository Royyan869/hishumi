package checkout

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	paymentmethodRepo "github.com/hishumi/backend/internal/commerce/paymentmethod/infrastructure/repository"
	pricingTokenApp "github.com/hishumi/backend/internal/pricing/token/application"
	pricingTokenEntity "github.com/hishumi/backend/internal/pricing/token/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"go.uber.org/zap"
)

var (
	// ErrPaymentMethodQuoteVersionRequired mirrors the HTTP contract sentinel.
	ErrPaymentMethodQuoteVersionRequired = errors.New("payment_method_quote_version is required")
	// ErrPaymentMethodQuoteChanged mirrors the HTTP contract sentinel.
	ErrPaymentMethodQuoteChanged = errors.New("payment method quote has changed")
)

// PricingPort is the consumer-side contract of the Pricing/Promotion domain.
type PricingPort interface {
	ValidateForOrderSnapshot(ctx context.Context, req pricingTokenApp.OrderTokenRequest) (*pricingTokenEntity.PricingToken, error)
	ConsumeForOrder(ctx context.Context, req pricingTokenApp.OrderTokenRequest) (*pricingTokenEntity.PricingToken, error)
	ReleaseForOrder(ctx context.Context, tokenID, orderID uuid.UUID) error
}

// AuctionPort is the consumer-side contract of the Auction domain.
type AuctionPort interface {
	PreviewOrderCheckout(ctx context.Context, req auctionApp.AuctionCheckoutRequest) (*auctionApp.AuctionCheckoutBinding, error)
	BindOrderForCheckout(ctx context.Context, req auctionApp.AuctionCheckoutRequest) (*auctionApp.AuctionCheckoutBinding, error)
	ConfirmOrderCheckout(ctx context.Context, orderID uuid.UUID) error
	ReleaseOrderCheckout(ctx context.Context, orderID uuid.UUID) error
}

// CreateOrderInput is the parsed checkout request handed to the orchestrator.
type CreateOrderInput struct {
	BuyerID            uuid.UUID
	IdempotencyKey     string
	ProductID          uuid.UUID
	SourceType         orderEntity.OrderSourceType
	SourceID           uuid.UUID
	Quantity           int
	AddressID          uuid.UUID
	ShippingSetupID    uuid.UUID
	ShippingQuoteID    *uuid.UUID
	NegotiationID      *uuid.UUID
	RecipientName      *string
	RecipientPhone     *string
	PricingToken       uuid.UUID
	PaymentMethodCode  string
	PaymentMethodQuote string
}

// Orchestrator owns the durable checkout process record and drives the
// idempotent local commands of each owning domain. It never opens a single
// database transaction spanning those domains.
type Orchestrator struct {
	db             *db.DB
	orderService   *orderApp.OrderService
	orderRepo      *orderRepoImpl.OrderRepository
	pricing        PricingPort
	auction        AuctionPort
	paymentMethods *paymentmethodRepo.PaymentMethodRepository
	log            *zap.Logger
}

// NewOrchestrator constructs the checkout process manager.
func NewOrchestrator(
	database *db.DB,
	orderService *orderApp.OrderService,
	pricing PricingPort,
	auction AuctionPort,
	paymentMethods *paymentmethodRepo.PaymentMethodRepository,
	log *zap.Logger,
) *Orchestrator {
	if log == nil {
		log = zap.NewNop()
	}
	return &Orchestrator{
		db:             database,
		orderService:   orderService,
		orderRepo:      orderRepoImpl.NewOrderRepository(),
		pricing:        pricing,
		auction:        auction,
		paymentMethods: paymentMethods,
		log:            log,
	}
}

func requestFingerprint(in CreateOrderInput) string {
	type fp struct {
		BuyerID         uuid.UUID  `json:"buyer_id"`
		ProductID       uuid.UUID  `json:"product_id"`
		SourceType      string     `json:"source_type"`
		SourceID        uuid.UUID  `json:"source_id"`
		Quantity        int        `json:"quantity"`
		AddressID       uuid.UUID  `json:"address_id"`
		ShippingSetupID uuid.UUID  `json:"shipping_setup_id"`
		ShippingQuoteID *uuid.UUID `json:"shipping_quote_id,omitempty"`
		NegotiationID   *uuid.UUID `json:"negotiation_id,omitempty"`
		RecipientName   string     `json:"recipient_name"`
		RecipientPhone  string     `json:"recipient_phone"`
	}
	var name, phone string
	if in.RecipientName != nil {
		name = strings.TrimSpace(*in.RecipientName)
	}
	if in.RecipientPhone != nil {
		phone = strings.TrimSpace(*in.RecipientPhone)
	}
	b, _ := json.Marshal(fp{
		BuyerID:         in.BuyerID,
		ProductID:       in.ProductID,
		SourceType:      string(in.SourceType),
		SourceID:        in.SourceID,
		Quantity:        in.Quantity,
		AddressID:       in.AddressID,
		ShippingSetupID: in.ShippingSetupID,
		ShippingQuoteID: in.ShippingQuoteID,
		NegotiationID:   in.NegotiationID,
		RecipientName:   name,
		RecipientPhone:  phone,
	})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (o *Orchestrator) loadExistingOrder(ctx context.Context, buyerID uuid.UUID, key string) (*orderEntity.Order, error) {
	var out *orderEntity.Order
	err := o.db.WithTx(ctx, func(tx db.Tx) error {
		order, err := o.orderRepo.GetByIdempotencyKey(ctx, tx, buyerID, key)
		if err != nil {
			return err
		}
		out = order
		return nil
	})
	return out, err
}

func (o *Orchestrator) loadOrderByID(ctx context.Context, orderID uuid.UUID) (*orderEntity.Order, error) {
	var out *orderEntity.Order
	err := o.db.WithTx(ctx, func(tx db.Tx) error {
		order, err := o.orderRepo.GetByID(ctx, tx, orderID)
		if err != nil {
			return err
		}
		out = order
		return nil
	})
	return out, err
}

func (o *Orchestrator) authorizeRecovery(ctx context.Context, order *orderEntity.Order, buyerID uuid.UUID) error {
	return o.db.WithTx(ctx, func(tx db.Tx) error {
		return o.orderService.AuthorizeOrderRecovery(ctx, tx, buyerID, order)
	})
}

func (o *Orchestrator) recoverExistingTokenOrder(ctx context.Context, tokenID, orderID, buyerID uuid.UUID) (*orderEntity.Order, error) {
	var order *orderEntity.Order
	err := o.db.WithTx(ctx, func(tx db.Tx) error {
		if orderID != uuid.Nil {
			o1, err := o.orderRepo.GetByID(ctx, tx, orderID)
			if err == nil && o1 != nil {
				order = o1
			}
		}
		if order == nil {
			o2, err := o.orderRepo.GetByPricingTokenID(ctx, tx, tokenID)
			if err != nil {
				return err
			}
			order = o2
		}
		if order == nil {
			return nil
		}
		return o.orderService.AuthorizeOrderRecovery(ctx, tx, buyerID, order)
	})
	if err != nil {
		return nil, err
	}
	return order, nil
}

type resolvedPaymentMethod struct {
	code  string
	class string
	fee   int64
}

func (o *Orchestrator) resolvePaymentMethod(
	ctx context.Context,
	token *pricingTokenEntity.PricingToken,
	code, quoteVersion string,
) (*resolvedPaymentMethod, error) {
	if o.paymentMethods == nil {
		return nil, fmt.Errorf("payment method repository not configured")
	}
	var snapshot orderApp.PricingSnapshot
	if err := o.db.WithTx(ctx, func(tx db.Tx) error {
		return ResolvePaymentMethodForToken(ctx, tx, o.paymentMethods, code, quoteVersion, token, &snapshot)
	}); err != nil {
		return nil, err
	}
	return &resolvedPaymentMethod{
		code:  code,
		class: snapshot.PaymentMethod,
		fee:   snapshot.ServiceFeeAmount.Int64(),
	}, nil
}

// CreateOrder drives a full checkout: validate read contracts, persist the
// durable intent, execute each domain's local transaction, then finalize.
func (o *Orchestrator) CreateOrder(ctx context.Context, in CreateOrderInput) (*orderEntity.Order, error) {
	if o == nil || o.db == nil || o.orderService == nil || o.pricing == nil {
		return nil, fmt.Errorf("checkout orchestrator not configured")
	}
	fingerprint := requestFingerprint(in)

	// Fast idempotent replay: existing durable intent is the authority.
	var existingIntent *Intent
	if err := o.db.WithTx(ctx, func(tx db.Tx) error {
		it, err := getIntentByBuyerKeyTx(ctx, tx, in.BuyerID, in.IdempotencyKey)
		existingIntent = it
		return err
	}); err != nil {
		return nil, err
	}
	if existingIntent != nil {
		return o.handleExistingIntent(ctx, existingIntent, fingerprint)
	}

	// Legacy / pre-intent order recovery by (buyer, idempotency key).
	existingOrder, err := o.loadExistingOrder(ctx, in.BuyerID, in.IdempotencyKey)
	if err != nil {
		return nil, err
	}
	if existingOrder != nil {
		if existingOrder.PricingTokenID != nil && *existingOrder.PricingTokenID == in.PricingToken {
			if err := o.authorizeRecovery(ctx, existingOrder, in.BuyerID); err != nil {
				return nil, err
			}
			return existingOrder, nil
		}
		token, verr := o.pricing.ValidateForOrderSnapshot(ctx, pricingTokenApp.OrderTokenRequest{
			Token: in.PricingToken, RequesterID: in.BuyerID, ProductID: in.ProductID,
			SourceType: string(in.SourceType), SourceID: in.SourceID,
			AddressID: in.AddressID, ShippingSetupID: in.ShippingSetupID,
		})
		if verr != nil {
			return nil, orderrepository.ErrDuplicateIdempotencyKey
		}
		snapshot := orderApp.BuildPricingSnapshotFromToken(token)
		matchInput := orderApp.CreateFromSaleSurfaceInput{
			ProductID: in.ProductID, SourceType: in.SourceType, SourceID: in.SourceID,
			BuyerID: in.BuyerID, Quantity: token.Quantity, AddressID: in.AddressID,
			ShippingSetupID: in.ShippingSetupID, PricingSnapshot: snapshot,
			NegotiationID: in.NegotiationID, RecipientName: in.RecipientName,
			RecipientPhone: in.RecipientPhone,
		}
		if !orderApp.SamePurchaseIntent(existingOrder, matchInput) {
			return nil, orderrepository.ErrDuplicateIdempotencyKey
		}
		if err := o.authorizeRecovery(ctx, existingOrder, in.BuyerID); err != nil {
			return nil, err
		}
		return existingOrder, nil
	}

	// 1. Read/validate authoritative token snapshot (Pricing local tx).
	token, err := o.pricing.ValidateForOrderSnapshot(ctx, pricingTokenApp.OrderTokenRequest{
		Token: in.PricingToken, RequesterID: in.BuyerID, ProductID: in.ProductID,
		SourceType: string(in.SourceType), SourceID: in.SourceID,
		AddressID: in.AddressID, ShippingSetupID: in.ShippingSetupID,
	})
	if err != nil {
		var verr *pricingTokenEntity.ValidationError
		if errors.As(err, &verr) && verr.Code == pricingTokenEntity.CodeTokenAlreadyUsed {
			if verr.OrderID != nil && *verr.OrderID != uuid.Nil {
				recovered, rerr := o.recoverExistingTokenOrder(ctx, in.PricingToken, *verr.OrderID, in.BuyerID)
				if rerr == nil && recovered != nil {
					return recovered, nil
				}
			}
		}
		return nil, err
	}
	tokenNegID := token.NegotiationID
	if (tokenNegID == nil) != (in.NegotiationID == nil) {
		return nil, fmt.Errorf("negotiation binding mismatch: token negotiation_id=%v, request negotiation_id=%v", tokenNegID, in.NegotiationID)
	}
	if tokenNegID != nil && in.NegotiationID != nil && *tokenNegID != *in.NegotiationID {
		return nil, fmt.Errorf("negotiation binding mismatch: token=%s request=%s", tokenNegID.String(), in.NegotiationID.String())
	}

	// 2. Resolve payment method (if supplied / required by surface).
	var resolvedMethod *resolvedPaymentMethod
	if in.SourceType == orderEntity.OrderSourceForSale {
		if in.PaymentMethodCode == "" {
			return nil, fmt.Errorf("payment_method_code is required")
		}
		resolvedMethod, err = o.resolvePaymentMethod(ctx, token, in.PaymentMethodCode, in.PaymentMethodQuote)
		if err != nil {
			return nil, err
		}
	} else if in.PaymentMethodCode != "" {
		resolvedMethod, err = o.resolvePaymentMethod(ctx, token, in.PaymentMethodCode, in.PaymentMethodQuote)
		if err != nil {
			return nil, err
		}
	}

	// 3. Auction preview (read-only local tx) for authoritative settlement facts.
	var preview *auctionApp.AuctionCheckoutBinding
	if in.SourceType == orderEntity.OrderSourceAuction {
		var methodPtr *string
		if in.PaymentMethodCode != "" {
			m := in.PaymentMethodCode
			methodPtr = &m
		}
		preview, err = o.auction.PreviewOrderCheckout(ctx, auctionApp.AuctionCheckoutRequest{
			AuctionID: in.SourceID, ProductID: in.ProductID, BuyerID: in.BuyerID,
			AuthoritativeUnitPrice: token.UnitPrice.Int64(), PaymentMethodCode: methodPtr,
		})
		if err != nil {
			return nil, err
		}
		if preview.SettlementType == string(orderEntity.AuctionSettlementBuyNow) && resolvedMethod == nil {
			return nil, fmt.Errorf("payment_method_code is required for auction buy-now orders")
		}
	}

	orderID := uuid.New()
	payload := IntentPayload{
		BuyerID:         in.BuyerID,
		ProductID:       in.ProductID,
		SourceType:      string(in.SourceType),
		SourceID:        in.SourceID,
		Quantity:        token.Quantity,
		AddressID:       in.AddressID,
		ShippingSetupID: in.ShippingSetupID,
		ShippingQuoteID: in.ShippingQuoteID,
		NegotiationID:   in.NegotiationID,
		PricingTokenID:  in.PricingToken,
		RecipientName:   trimmedPtr(in.RecipientName),
		RecipientPhone:  trimmedPtr(in.RecipientPhone),
	}
	if resolvedMethod != nil {
		code := resolvedMethod.code
		payload.PaymentMethodCode = &code
		payload.PaymentMethodClass = resolvedMethod.class
		payload.ServiceFeeAmount = resolvedMethod.fee
	}
	if preview != nil {
		auctionID := in.SourceID
		payload.AuctionID = &auctionID
	}
	payloadBytes, err := encodeIntentPayload(payload)
	if err != nil {
		return nil, err
	}

	intent := &Intent{
		BuyerID:            in.BuyerID,
		IdempotencyKey:     in.IdempotencyKey,
		RequestFingerprint: fingerprint,
		OrderID:            orderID,
		TokenID:            in.PricingToken,
		SourceType:         string(in.SourceType),
		SourceID:           in.SourceID,
		Payload:            payloadBytes,
		Status:             IntentStatusPending,
	}
	var inserted bool
	err = o.db.WithTx(ctx, func(tx db.Tx) error {
		ok, err := insertIntentTx(ctx, tx, intent)
		inserted = ok
		return err
	})
	if err != nil {
		return nil, err
	}
	if !inserted {
		var raced *Intent
		if err := o.db.WithTx(ctx, func(tx db.Tx) error {
			it, err := getIntentByBuyerKeyTx(ctx, tx, in.BuyerID, in.IdempotencyKey)
			raced = it
			return err
		}); err != nil {
			return nil, err
		}
		if raced == nil {
			return nil, fmt.Errorf("checkout intent upsert raced without a persisted row")
		}
		return o.handleExistingIntent(ctx, raced, fingerprint)
	}
	// Reload to get generated ID.
	if err := o.db.WithTx(ctx, func(tx db.Tx) error {
		it, err := getIntentByBuyerKeyTx(ctx, tx, in.BuyerID, in.IdempotencyKey)
		intent = it
		return err
	}); err != nil {
		return nil, err
	}
	return o.runPendingIntent(ctx, intent.ID)
}

func (o *Orchestrator) runPendingIntent(ctx context.Context, intentID uuid.UUID) (*orderEntity.Order, error) {
	owner := uuid.New()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var claimed *Intent
		var completedOrder *orderEntity.Order
		if err := o.db.WithTx(ctx, func(tx db.Tx) error {
			cur, err := getIntentByIDTx(ctx, tx, intentID)
			if err != nil {
				return err
			}
			if cur == nil {
				return nil
			}
			if cur.Status == IntentStatusCompleted {
				ord, err := o.orderRepo.GetByIdempotencyKey(ctx, tx, cur.BuyerID, cur.IdempotencyKey)
				if err != nil {
					return err
				}
				completedOrder = ord
				return nil
			}
			if cur.Status != IntentStatusPending {
				return nil
			}
			ok, err := claimCheckoutIntentTx(ctx, tx, intentID, owner)
			if err != nil {
				return err
			}
			if ok {
				claimed = cur
			}
			return nil
		}); err != nil {
			return nil, err
		}
		if completedOrder != nil {
			if err := o.authorizeRecovery(ctx, completedOrder, completedOrder.BuyerID); err != nil {
				return nil, err
			}
			return completedOrder, nil
		}
		if claimed != nil {
			return o.executeIntent(ctx, claimed)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("checkout is still in progress; retry with the same idempotency key")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func trimmedPtr(v *string) *string {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(*v)
	return &s
}

func (o *Orchestrator) handleExistingIntent(ctx context.Context, in *Intent, fingerprint string) (*orderEntity.Order, error) {
	if in.RequestFingerprint != fingerprint {
		return nil, orderrepository.ErrDuplicateIdempotencyKey
	}
	switch in.Status {
	case IntentStatusCompleted:
		order, err := o.loadExistingOrder(ctx, in.BuyerID, in.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		if order == nil {
			return nil, fmt.Errorf("completed checkout intent has no order: %s", in.ID)
		}
		if err := o.authorizeRecovery(ctx, order, in.BuyerID); err != nil {
			return nil, err
		}
		return order, nil
	case IntentStatusCompensating:
		if err := o.compensateIntent(ctx, in.ID); err != nil {
			o.recordRetry(ctx, in.ID, err)
			return nil, err
		}
		return nil, fmt.Errorf("checkout was compensated; retry with a fresh request")
	default:
		return o.runPendingIntent(ctx, in.ID)
	}
}

func (o *Orchestrator) executeIntent(ctx context.Context, in *Intent) (*orderEntity.Order, error) {
	payload, err := decodeIntentPayload(in.Payload)
	if err != nil {
		return nil, err
	}
	tokenReq := pricingTokenApp.OrderTokenRequest{
		Token: in.TokenID, OrderID: in.OrderID, RequesterID: payload.BuyerID,
		ProductID: payload.ProductID, SourceType: payload.SourceType, SourceID: payload.SourceID,
		AddressID: payload.AddressID, ShippingSetupID: payload.ShippingSetupID,
	}
	token, err := o.pricing.ConsumeForOrder(ctx, tokenReq)
	if err != nil {
		return nil, o.handleWorkflowFailure(ctx, in.ID, err)
	}
	snapshot := o.snapshotFromConsumedToken(token, payload)

	var auctionFacts *orderApp.AuctionCheckoutFacts
	if payload.SourceType == string(orderEntity.OrderSourceAuction) {
		if payload.AuctionID == nil {
			return nil, o.handleWorkflowFailure(ctx, in.ID, fmt.Errorf("auction checkout payload missing auction id"))
		}
		binding, err := o.auction.BindOrderForCheckout(ctx, auctionApp.AuctionCheckoutRequest{
			OrderID: in.OrderID, AuctionID: *payload.AuctionID, ProductID: payload.ProductID,
			BuyerID: payload.BuyerID, AuthoritativeUnitPrice: snapshot.UnitPrice.Int64(),
			PaymentMethodCode: payload.PaymentMethodCode,
		})
		if err != nil {
			return nil, o.handleWorkflowFailure(ctx, in.ID, err)
		}
		settlementType := orderEntity.AuctionSettlementType(binding.SettlementType)
		auctionFacts = &orderApp.AuctionCheckoutFacts{
			AuctionID: binding.AuctionID, ProductID: binding.ProductID, BuyerID: binding.BuyerID,
			SellerID: binding.SellerID, SettlementType: settlementType,
			EffectivePrice: binding.EffectivePrice, ShippingResolvedAt: binding.ShippingResolvedAt,
			WinningBidRecordedAt:   binding.WinningBidRecordedAt,
			WinningBidProofPresent: binding.WinningBidProofPresent,
		}
	}

	// Check whether the Order local transaction already committed (recovery).
	existing, err := o.loadExistingOrder(ctx, payload.BuyerID, in.IdempotencyKey)
	if err != nil {
		o.recordRetry(ctx, in.ID, err)
		return nil, err
	}
	if existing == nil {
		var created *orderEntity.Order
		err = o.db.WithTx(ctx, func(tx db.Tx) error {
			ex, err := o.orderRepo.GetByIdempotencyKey(ctx, tx, payload.BuyerID, in.IdempotencyKey)
			if err != nil {
				return err
			}
			if ex != nil {
				created = ex
				return nil
			}
			key := in.IdempotencyKey
			switch payload.SourceType {
			case string(orderEntity.OrderSourceForSale):
				input := orderApp.CreateFromSaleSurfaceInput{
					ProductID:         payload.ProductID,
					SourceType:        orderEntity.OrderSourceForSale,
					SourceID:          payload.SourceID,
					BuyerID:           payload.BuyerID,
					Quantity:          payload.Quantity,
					AddressID:         payload.AddressID,
					ShippingSetupID:   payload.ShippingSetupID,
					RecipientName:     payload.RecipientName,
					RecipientPhone:    payload.RecipientPhone,
					PricingSnapshot:   snapshot,
					IdempotencyKey:    &key,
					NegotiationID:     payload.NegotiationID,
					PricingTokenID:    &in.TokenID,
					PaymentMethodCode: payload.PaymentMethodCode,
					OrderID:           in.OrderID,
				}
				created, err = o.orderService.CreateFromSaleSurface(ctx, tx, input)
			case string(orderEntity.OrderSourceAuction):
				input := orderApp.CreateFromAuctionInput{
					AuctionID:         payload.SourceID,
					ProductID:         payload.ProductID,
					BuyerID:           payload.BuyerID,
					AddressID:         payload.AddressID,
					ShippingSetupID:   payload.ShippingSetupID,
					RecipientName:     payload.RecipientName,
					RecipientPhone:    payload.RecipientPhone,
					PricingSnapshot:   snapshot,
					AuctionFacts:      auctionFacts,
					IdempotencyKey:    &key,
					PaymentMethodCode: payload.PaymentMethodCode,
					OrderID:           in.OrderID,
				}
				created, err = o.orderService.CreateFromAuction(ctx, tx, input)
			default:
				return fmt.Errorf("unsupported checkout source type: %s", payload.SourceType)
			}
			if err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			// A concurrent retry/worker may have committed the Order for this
			// exact intent; converge on that order instead of compensating it.
			if recovered, lerr := o.loadExistingOrder(ctx, payload.BuyerID, in.IdempotencyKey); lerr == nil && recovered != nil {
				existing = recovered
			} else {
				return nil, o.handleWorkflowFailure(ctx, in.ID, err)
			}
		} else {
			existing = created
		}
	} else if existing == nil {
		return nil, fmt.Errorf("checkout order creation returned no order")
	}

	if payload.SourceType == string(orderEntity.OrderSourceAuction) {
		if err := o.auction.ConfirmOrderCheckout(ctx, in.OrderID); err != nil {
			o.recordRetry(ctx, in.ID, err)
			return nil, err
		}
	}

	if err := o.db.WithTx(ctx, func(tx db.Tx) error {
		return markIntentCompletedTx(ctx, tx, in.ID)
	}); err != nil {
		// Another concurrent retry may have completed the intent.
		var current *Intent
		if loadErr := o.db.WithTx(ctx, func(tx db.Tx) error {
			it, e := getIntentByIDTx(ctx, tx, in.ID)
			current = it
			return e
		}); loadErr == nil && current != nil && current.Status == IntentStatusCompleted {
			return existing, nil
		}
		o.recordRetry(ctx, in.ID, err)
		return nil, err
	}
	return existing, nil
}

func (o *Orchestrator) snapshotFromConsumedToken(token *pricingTokenEntity.PricingToken, payload IntentPayload) *orderApp.PricingSnapshot {
	snapshot := orderApp.BuildPricingSnapshotFromToken(token)
	if snapshot == nil {
		return nil
	}
	snapshot.PaymentMethod = orderApp.PaymentMethodDefault
	if payload.PaymentMethodCode != nil && *payload.PaymentMethodCode != "" {
		snapshot.PaymentMethod = payload.PaymentMethodClass
		snapshot.ServiceFeeAmount = money.New(payload.ServiceFeeAmount)
		snapshot.TotalPayableAmount = token.EscrowAmount.Add(snapshot.ServiceFeeAmount)
	}
	return snapshot
}

func (o *Orchestrator) handleWorkflowFailure(ctx context.Context, intentID uuid.UUID, cause error) error {
	var alreadyCompleted bool
	if err := o.db.WithTx(ctx, func(tx db.Tx) error {
		changed, err := markIntentCompensatingTx(ctx, tx, intentID)
		if err != nil {
			return err
		}
		if changed {
			return nil
		}
		cur, err := getIntentByIDTx(ctx, tx, intentID)
		if err != nil {
			return err
		}
		if cur == nil {
			alreadyCompleted = true // already compensated/deleted
			return nil
		}
		if cur.Status == IntentStatusCompleted {
			alreadyCompleted = true
			return nil
		}
		// Already compensating: continue compensation below.
		return nil
	}); err != nil {
		o.log.Error("mark checkout intent compensating failed", zap.String("intent_id", intentID.String()), zap.Error(err))
		return cause
	}
	if alreadyCompleted {
		return cause
	}
	if err := o.compensateIntent(ctx, intentID); err != nil {
		o.recordRetry(ctx, intentID, fmt.Errorf("%v; compensation failed: %w", cause, err))
		o.log.Error("checkout compensation failed; queued for recovery",
			zap.String("intent_id", intentID.String()), zap.Error(err))
		return cause
	}
	return cause
}

func (o *Orchestrator) compensateIntent(ctx context.Context, intentID uuid.UUID) error {
	var in *Intent
	if err := o.db.WithTx(ctx, func(tx db.Tx) error {
		it, err := getIntentByIDTx(ctx, tx, intentID)
		in = it
		return err
	}); err != nil {
		return err
	}
	if in == nil {
		return nil
	}
	payload, err := decodeIntentPayload(in.Payload)
	if err != nil {
		return err
	}
	if err := o.pricing.ReleaseForOrder(ctx, in.TokenID, in.OrderID); err != nil {
		return fmt.Errorf("release pricing token: %w", err)
	}
	if payload.SourceType == string(orderEntity.OrderSourceAuction) {
		if err := o.auction.ReleaseOrderCheckout(ctx, in.OrderID); err != nil {
			return fmt.Errorf("release auction checkout: %w", err)
		}
	}
	var orderExists bool
	if err := o.db.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders WHERE id = $1)`, in.OrderID).Scan(&orderExists)
	}); err != nil {
		return err
	}
	if orderExists {
		return fmt.Errorf("refusing to compensate intent %s: order %s already exists", in.ID, in.OrderID)
	}
	return o.db.WithTx(ctx, func(tx db.Tx) error {
		return deleteIntentTx(ctx, tx, intentID)
	})
}

func (o *Orchestrator) recordRetry(ctx context.Context, intentID uuid.UUID, cause error) {
	if err := o.db.WithTx(ctx, func(tx db.Tx) error {
		return recordRetryTx(ctx, tx, intentID, cause)
	}); err != nil {
		o.log.Error("record checkout retry failed", zap.String("intent_id", intentID.String()), zap.Error(err))
	}
}

// ResumeIntent replays a durable pending/compensating intent. Every step is
// idempotent; safe to call from retries and the recovery worker.
func (o *Orchestrator) ResumeIntent(ctx context.Context, intentID uuid.UUID) error {
	var in *Intent
	if err := o.db.WithTx(ctx, func(tx db.Tx) error {
		it, err := getIntentByIDTx(ctx, tx, intentID)
		in = it
		return err
	}); err != nil {
		return err
	}
	if in == nil {
		return nil
	}
	switch in.Status {
	case IntentStatusCompleted:
		return nil
	case IntentStatusCompensating:
		if err := o.compensateIntent(ctx, intentID); err != nil {
			o.recordRetry(ctx, intentID, err)
			return err
		}
		return nil
	default:
		if _, err := o.runPendingIntent(ctx, intentID); err != nil {
			return err
		}
		return nil
	}
}

// ProcessDueOnce processes one batch of due pending/compensating intents.
func (o *Orchestrator) ProcessDueOnce(ctx context.Context, limit int) (processed, failed int, err error) {
	if limit <= 0 {
		limit = 50
	}
	var ids []uuid.UUID
	if err := o.db.WithTx(ctx, func(tx db.Tx) error {
		var e error
		ids, e = listDueIntentIDs(ctx, tx, limit)
		return e
	}); err != nil {
		return 0, 0, err
	}
	for _, id := range ids {
		processed++
		if rerr := o.ResumeIntent(ctx, id); rerr != nil {
			failed++
			o.log.Warn("checkout intent recovery failed", zap.String("intent_id", id.String()), zap.Error(rerr))
		}
	}
	return processed, failed, nil
}
