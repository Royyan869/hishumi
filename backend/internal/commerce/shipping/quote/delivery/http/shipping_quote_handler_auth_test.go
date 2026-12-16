package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	shippingQuoteApp "github.com/hishumi/backend/internal/commerce/shipping/quote/application"
	shippingQuoteEntity "github.com/hishumi/backend/internal/commerce/shipping/quote/entity"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// ---------------------------------------------------------------------------
// Mocks
// ---------------------------------------------------------------------------

// mockRoomGetter returns a predetermined room or error.
type mockRoomGetter struct {
	room *chatEntity.ChatRoom
	err  error
}

func (m *mockRoomGetter) GetRoomByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*chatEntity.ChatRoom, error) {
	return m.room, m.err
}

func (m *mockRoomGetter) GetRoomByIDForUpdate(_ context.Context, _ db.Tx, _ uuid.UUID) (*chatEntity.ChatRoom, error) {
	return m.room, m.err
}

// mockTransactor executes the function immediately with a nil tx.
type mockTransactor struct{}

func (m *mockTransactor) WithTx(_ context.Context, fn func(db.Tx) error) error {
	return fn(nil)
}

// mockQuoteRepo returns a predetermined quote for GetByID.
type mockQuoteRepo struct {
	quote *shippingQuoteEntity.ShippingQuote
	err   error
}

func (m *mockQuoteRepo) Create(context.Context, db.Tx, *shippingQuoteEntity.ShippingQuote) error {
	return nil
}
func (m *mockQuoteRepo) GetLatestByChatAndSource(context.Context, db.Tx, uuid.UUID, uuid.UUID, string, uuid.UUID, uuid.UUID, uuid.UUID) (*shippingQuoteEntity.ShippingQuote, error) {
	return m.quote, m.err
}
func (m *mockQuoteRepo) GetLatestRevisionByChatAndSource(context.Context, db.Tx, uuid.UUID, uuid.UUID, string, uuid.UUID, uuid.UUID, uuid.UUID) (*shippingQuoteEntity.ShippingQuote, error) {
	return m.quote, m.err
}
func (m *mockQuoteRepo) GetCurrentActiveByChatAndSource(context.Context, db.Tx, uuid.UUID, uuid.UUID, string, uuid.UUID, uuid.UUID, uuid.UUID) (*shippingQuoteEntity.ShippingQuote, error) {
	return m.quote, m.err
}
func (m *mockQuoteRepo) GetByID(context.Context, db.Tx, uuid.UUID) (*shippingQuoteEntity.ShippingQuote, error) {
	return m.quote, m.err
}
func (m *mockQuoteRepo) GetByIDs(context.Context, db.Tx, []uuid.UUID) (map[uuid.UUID]*shippingQuoteEntity.ShippingQuote, error) {
	if m.quote == nil {
		return map[uuid.UUID]*shippingQuoteEntity.ShippingQuote{}, m.err
	}
	return map[uuid.UUID]*shippingQuoteEntity.ShippingQuote{m.quote.ID: m.quote}, m.err
}
func (m *mockQuoteRepo) GetByIDForUpdate(context.Context, db.Tx, uuid.UUID) (*shippingQuoteEntity.ShippingQuote, error) {
	return m.quote, m.err
}
func (m *mockQuoteRepo) UpdateStatus(context.Context, db.Tx, uuid.UUID, shippingQuoteEntity.QuoteStatus, *interface{}) error {
	return nil
}
func (m *mockQuoteRepo) ReactivateQuote(context.Context, db.Tx, uuid.UUID) error { return nil }
func (m *mockQuoteRepo) SupersedeCurrentQuotes(context.Context, db.Tx, uuid.UUID, uuid.UUID, string, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) (int64, error) {
	return 0, nil
}
func (m *mockQuoteRepo) InvalidateQuotesBySource(context.Context, db.Tx, uuid.UUID, string, uuid.UUID) error {
	return nil
}

// newTestService creates a minimal service wired with mocks for read-path testing.
func newTestService(quoteRepo *mockQuoteRepo) *shippingQuoteApp.Service {
	return shippingQuoteApp.NewService(
		&mockTransactor{},
		quoteRepo,
		&mockRoomGetter{}, // service-level room getter (unused in read path)
		nil,               // forSaleRepo (unused in read path)
		nil,               // auctionRepo (unused in read path)
		nil,               // chatService (unused in read path)
		nil,               // orderRepo (unused in read path)
		zap.NewNop(),
	)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func makeRoom(participantA, participantB uuid.UUID) *chatEntity.ChatRoom {
	return chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, participantA, participantB)
}

func makeQuote(sellerID, buyerID uuid.UUID) *shippingQuoteEntity.ShippingQuote {
	return &shippingQuoteEntity.ShippingQuote{
		ID:         uuid.New(),
		ChatID:     uuid.New(),
		ProductID:  uuid.New(),
		SourceType: ptrString("for_sale"),
		SourceID:   ptrUUID(uuid.New()),
		SellerID:   sellerID,
		BuyerID:    buyerID,
		Cost:       money.New(10000),
		Status:     shippingQuoteEntity.QuoteStatusActive,
		CreatedAt:  time.Now(),
	}
}

func ptrString(v string) *string     { return &v }
func ptrUUID(v uuid.UUID) *uuid.UUID { return &v }

// ---------------------------------------------------------------------------
// Tests: Chat-scoped routes — participant gate
// ---------------------------------------------------------------------------

func TestB100_CreateQuote_NonParticipant_Forbidden(t *testing.T) {
	seller := uuid.New()
	buyer := uuid.New()
	outsider := uuid.New()
	chatID := uuid.New()

	room := makeRoom(seller, buyer)
	room.ID = chatID

	handler := NewHandler(nil, &mockRoomGetter{room: room}, nil, zap.NewNop())

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/chat/"+chatID.String()+"/shipping-quote", nil)
	c.Set("user_id", outsider)
	c.Params = gin.Params{{Key: "chat_id", Value: chatID.String()}}

	handler.CreateShippingQuote(c)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "not a participant")
	assert.Contains(t, w.Body.String(), "\"code\":\"FORBIDDEN\"")
}

// ---------------------------------------------------------------------------
// Tests: GetShippingQuoteByID — ownership gate
// ---------------------------------------------------------------------------

func TestB100_GetQuoteByID_NonOwner_Forbidden(t *testing.T) {
	seller := uuid.New()
	buyer := uuid.New()
	outsider := uuid.New()
	quote := makeQuote(seller, buyer)

	quoteRepo := &mockQuoteRepo{quote: quote}
	svc := newTestService(quoteRepo)
	handler := NewHandler(svc, &mockRoomGetter{}, nil, zap.NewNop())

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/shipping-quote/"+quote.ID.String(), nil)
	c.Set("user_id", outsider)
	c.Params = gin.Params{{Key: "quote_id", Value: quote.ID.String()}}

	handler.GetShippingQuoteByID(c)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "not authorized")
}

func TestB100_GetQuoteByID_Seller_OK(t *testing.T) {
	seller := uuid.New()
	buyer := uuid.New()
	quote := makeQuote(seller, buyer)

	quoteRepo := &mockQuoteRepo{quote: quote}
	svc := newTestService(quoteRepo)
	handler := NewHandler(svc, &mockRoomGetter{}, nil, zap.NewNop())

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/shipping-quote/"+quote.ID.String(), nil)
	c.Set("user_id", seller)
	c.Params = gin.Params{{Key: "quote_id", Value: quote.ID.String()}}

	handler.GetShippingQuoteByID(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestB100_GetQuoteByID_Buyer_OK(t *testing.T) {
	seller := uuid.New()
	buyer := uuid.New()
	quote := makeQuote(seller, buyer)

	quoteRepo := &mockQuoteRepo{quote: quote}
	svc := newTestService(quoteRepo)
	handler := NewHandler(svc, &mockRoomGetter{}, nil, zap.NewNop())

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/shipping-quote/"+quote.ID.String(), nil)
	c.Set("user_id", buyer)
	c.Params = gin.Params{{Key: "quote_id", Value: quote.ID.String()}}

	handler.GetShippingQuoteByID(c)

	assert.Equal(t, http.StatusOK, w.Code)
}

// ---------------------------------------------------------------------------
// DESTINATION LOCK — mandatory kota/kabupaten (Owner 2026-10-01)
// ---------------------------------------------------------------------------

// TestCreateQuote_ForSaleWithoutDestination_BadRequest proves the API rejects
// a for_sale quote with no locked destination city: the entity's
// ValidateDestinationAddress passes EVERY address when no lock is set, so an
// unlocked quote would be consumable by any buyer address at checkout.
// The gate must fire BEFORE the service call (nil service proves it).
func TestCreateQuote_ForSaleWithoutDestination_BadRequest(t *testing.T) {
	seller := uuid.New()
	buyer := uuid.New()
	chatID := uuid.New()

	room := makeRoom(seller, buyer)
	room.ID = chatID

	handler := NewHandler(nil, &mockRoomGetter{room: room}, nil, zap.NewNop())

	body := strings.NewReader(`{"product_id":"11111111-1111-1111-1111-111111111111","source_type":"for_sale","source_id":"22222222-2222-2222-2222-222222222222","cost":25000,"transport_type":"train","courier_name":"Bus Kencana"}`)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/chat/"+chatID.String()+"/shipping-quote", body)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", seller)
	c.Params = gin.Params{{Key: "chat_id", Value: chatID.String()}}

	handler.CreateShippingQuote(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "destination_city_id")
}

// HTTP CONTRACT: Auction destination lock is MANDATORY. The handler must
// reject an empty or partial destination before the service is called, for a
// client that bypasses the mobile form. A valid destination is proven to reach
// the service by TestCreateQuote_AuctionNonWaitingStatus_ConflictCode.
func TestCreateQuote_AuctionWithoutDestination_BadRequest(t *testing.T) {
	seller := uuid.New()
	winner := uuid.New()
	chatID := uuid.New()
	room := makeRoom(seller, winner)
	room.ID = chatID

	cases := []struct {
		name     string
		province string
		city     string
	}{
		{name: "both empty", province: "", city: ""},
		{name: "province only", province: "31", city: ""},
		{name: "city only", province: "", city: "3171"},
		{name: "whitespace only", province: "   ", city: "   "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewHandler(nil, &mockRoomGetter{room: room}, nil, zap.NewNop())
			body := strings.NewReader(`{"product_id":"11111111-1111-1111-1111-111111111111","source_type":"auction","source_id":"22222222-2222-2222-2222-222222222222","cost":25000,"transport_type":"train","courier_name":"Bus Kencana","destination_province_id":"` + tc.province + `","destination_city_id":"` + tc.city + `"}`)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/chat/"+chatID.String()+"/shipping-quote", body)
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set("user_id", seller)
			c.Params = gin.Params{{Key: "chat_id", Value: chatID.String()}}

			handler.CreateShippingQuote(c)

			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Contains(t, w.Body.String(), "destination_province_id")
			assert.Contains(t, w.Body.String(), "destination_city_id")
		})
	}
}

// createQuoteForSaleStub returns a fixed For Sale row for the create path.
type createQuoteForSaleStub struct {
	sellerID uuid.UUID
	status   forsaleEntity.ForSaleStatus
	err      error
}

func (s *createQuoteForSaleStub) GetByID(
	_ context.Context, _ db.Tx, _ uuid.UUID,
) (*forsaleEntity.ForSale, error) {
	return s.sale()
}

func (s *createQuoteForSaleStub) GetByProductID(
	_ context.Context, _ db.Tx, _ uuid.UUID,
) (*forsaleEntity.ForSale, error) {
	return s.sale()
}

func (s *createQuoteForSaleStub) sale() (*forsaleEntity.ForSale, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &forsaleEntity.ForSale{
		ID:       uuid.New(),
		SellerID: s.sellerID,
		Status:   s.status,
	}, nil
}

// HTTP CONTRACT: an ineligible For Sale is a business rejection (409 + code),
// not the generic 500 the old handler returned.
func TestCreateQuote_ForSaleNonActive_ConflictCode(t *testing.T) {
	seller := uuid.New()
	buyer := uuid.New()
	chatID := uuid.New()
	room := makeRoom(seller, buyer)
	room.ID = chatID

	quoteService := shippingQuoteApp.NewService(
		&mockTransactor{},
		&mockQuoteRepo{},
		&mockRoomGetter{room: room},
		&createQuoteForSaleStub{
			sellerID: seller,
			status:   forsaleEntity.ForSaleStatusSold,
		},
		nil, // auction repo (for_sale path)
		nil, // chat sender (not reached on rejection)
		nil, // order repo
		zap.NewNop(),
	)
	handler := NewHandler(quoteService, &mockRoomGetter{room: room}, nil, zap.NewNop())

	body := strings.NewReader(`{"product_id":"11111111-1111-1111-1111-111111111111","source_type":"for_sale","source_id":"22222222-2222-2222-2222-222222222222","cost":25000,"transport_type":"train","courier_name":"Bus Kencana","destination_province_id":"31","destination_city_id":"3171"}`)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/chat/"+chatID.String()+"/shipping-quote", body)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", seller)
	c.Params = gin.Params{{Key: "chat_id", Value: chatID.String()}}

	handler.CreateShippingQuote(c)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"SHIPPING_QUOTE_FOR_SALE_NOT_ELIGIBLE"`)
}

// createQuoteAuctionStub returns a fixed auction for the create path.
type createQuoteAuctionStub struct {
	auction *auctionEntity.Auction
	err     error
}

func (s *createQuoteAuctionStub) GetByID(
	_ context.Context, _ db.Tx, _ uuid.UUID,
) (*auctionEntity.Auction, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.auction, nil
}

func (s *createQuoteAuctionStub) GetForUpdate(
	_ context.Context, _ db.Tx, _ uuid.UUID,
) (*auctionEntity.Auction, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.auction, nil
}

func (s *createQuoteAuctionStub) MarkSellerQuoteProvided(
	_ context.Context, _ db.Tx, _ uuid.UUID,
) error {
	return nil
}

func newCreateQuoteForSaleHandler(
	seller, buyer uuid.UUID,
	sale *createQuoteForSaleStub,
) (*Handler, uuid.UUID) {
	room := makeRoom(seller, buyer)
	room.ID = uuid.New()
	svc := shippingQuoteApp.NewService(
		&mockTransactor{},
		&mockQuoteRepo{},
		&mockRoomGetter{room: room},
		sale,
		nil, // auction repo (for_sale path)
		nil, // chat sender (not reached on rejection)
		nil, // order repo
		zap.NewNop(),
	)
	return NewHandler(svc, &mockRoomGetter{room: room}, nil, zap.NewNop()), room.ID
}

func newCreateQuoteAuctionHandler(
	seller, recipient uuid.UUID,
	auction *auctionEntity.Auction,
) (*Handler, uuid.UUID) {
	return newCreateQuoteAuctionHandlerWithStub(
		seller,
		recipient,
		&createQuoteAuctionStub{auction: auction},
	)
}

func newCreateQuoteAuctionHandlerWithStub(
	seller, recipient uuid.UUID,
	stub *createQuoteAuctionStub,
) (*Handler, uuid.UUID) {
	room := makeRoom(seller, recipient)
	room.ID = uuid.New()
	svc := shippingQuoteApp.NewService(
		&mockTransactor{},
		&mockQuoteRepo{},
		&mockRoomGetter{room: room},
		nil, // for_sale repo (auction path)
		stub,
		nil, // chat sender (not reached on rejection)
		nil, // order repo
		zap.NewNop(),
	)
	return NewHandler(svc, &mockRoomGetter{room: room}, nil, zap.NewNop()), room.ID
}

func postCreateQuote(
	t *testing.T,
	handler *Handler,
	chatID, seller, productID, sourceID uuid.UUID,
	sourceType string,
) *httptest.ResponseRecorder {
	t.Helper()
	body := strings.NewReader(`{"product_id":"` + productID.String() + `","source_type":"` + sourceType + `","source_id":"` + sourceID.String() + `","cost":25000,"transport_type":"train","courier_name":"Bus Kencana","destination_province_id":"31","destination_city_id":"3171"}`)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/chat/"+chatID.String()+"/shipping-quote", body)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", seller)
	c.Params = gin.Params{{Key: "chat_id", Value: chatID.String()}}
	handler.CreateShippingQuote(c)
	return w
}

func TestCreateQuote_AuctionNonWaitingStatus_ConflictCode(t *testing.T) {
	seller := uuid.New()
	winner := uuid.New()
	statuses := []auctionEntity.Status{
		auctionEntity.StatusScheduled,
		auctionEntity.StatusActive,
		auctionEntity.StatusEnded,
		auctionEntity.StatusCancelled,
	}

	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			auction := &auctionEntity.Auction{
				ID:              uuid.New(),
				SellerID:        seller,
				ProductID:       uuid.New(),
				Status:          status,
				CurrentWinnerID: &winner,
			}
			handler, chatID := newCreateQuoteAuctionHandler(seller, winner, auction)
			w := postCreateQuote(
				t,
				handler,
				chatID,
				seller,
				auction.ProductID,
				auction.ID,
				"auction",
			)

			assert.Equal(t, http.StatusConflict, w.Code)
			assert.Contains(t, w.Body.String(), `"code":"SHIPPING_QUOTE_AUCTION_NOT_ELIGIBLE"`)
		})
	}
}

func TestCreateQuote_AuctionRecipientMismatch_ConflictCode(t *testing.T) {
	seller := uuid.New()
	winner := uuid.New()
	other := uuid.New()
	auction := &auctionEntity.Auction{
		ID:              uuid.New(),
		SellerID:        seller,
		ProductID:       uuid.New(),
		Status:          auctionEntity.StatusWaitingSettlement,
		CurrentWinnerID: &winner,
	}
	handler, chatID := newCreateQuoteAuctionHandler(seller, other, auction)

	w := postCreateQuote(
		t,
		handler,
		chatID,
		seller,
		auction.ProductID,
		auction.ID,
		"auction",
	)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"SHIPPING_QUOTE_RECIPIENT_MISMATCH"`)
}

func TestCreateQuote_ForSaleNotFound_HTTP404Code(t *testing.T) {
	seller := uuid.New()
	buyer := uuid.New()
	handler, chatID := newCreateQuoteForSaleHandler(seller, buyer, &createQuoteForSaleStub{
		sellerID: seller,
		err:      fmt.Errorf("get sale: %w", forsaleEntity.ErrForSaleNotFound),
	})

	w := postCreateQuote(
		t,
		handler,
		chatID,
		seller,
		uuid.New(),
		uuid.New(),
		"for_sale",
	)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"SHIPPING_QUOTE_FOR_SALE_NOT_FOUND"`)
}

func TestCreateQuote_AuctionNotFound_HTTP404Code(t *testing.T) {
	seller := uuid.New()
	winner := uuid.New()
	handler, chatID := newCreateQuoteAuctionHandlerWithStub(seller, winner, &createQuoteAuctionStub{
		err: fmt.Errorf("get auction: %w", auctionEntity.ErrAuctionNotFound),
	})

	w := postCreateQuote(
		t,
		handler,
		chatID,
		seller,
		uuid.New(),
		uuid.New(),
		"auction",
	)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"SHIPPING_QUOTE_FOR_SALE_NOT_FOUND"`)
}

func TestCreateQuote_ForSaleDBError_HTTP500(t *testing.T) {
	seller := uuid.New()
	buyer := uuid.New()
	handler, chatID := newCreateQuoteForSaleHandler(seller, buyer, &createQuoteForSaleStub{
		sellerID: seller,
		err:      errors.New("database connection refused"),
	})

	w := postCreateQuote(
		t,
		handler,
		chatID,
		seller,
		uuid.New(),
		uuid.New(),
		"for_sale",
	)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"INTERNAL_SERVER_ERROR"`)
	assert.NotContains(t, w.Body.String(), "SHIPPING_QUOTE_FOR_SALE_NOT_FOUND")
}

func TestCreateQuote_AuctionDBError_HTTP500(t *testing.T) {
	seller := uuid.New()
	winner := uuid.New()
	handler, chatID := newCreateQuoteAuctionHandlerWithStub(seller, winner, &createQuoteAuctionStub{
		err: errors.New("database connection refused"),
	})

	w := postCreateQuote(
		t,
		handler,
		chatID,
		seller,
		uuid.New(),
		uuid.New(),
		"auction",
	)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"INTERNAL_SERVER_ERROR"`)
	assert.NotContains(t, w.Body.String(), "SHIPPING_QUOTE_FOR_SALE_NOT_FOUND")
}
