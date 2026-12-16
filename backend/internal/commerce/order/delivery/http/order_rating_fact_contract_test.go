package http

import (
	"strings"
	"testing"
)

// =============================================================================
// CONTRACT LOCK: rating-existence fact in order detail handler (GET /orders/:id)
//
// Source-inspection tests locking the Decision V2 rate-action wiring — same
// pattern as the payment_status contract (order_payment_status_contract_test.go).
//
// Behaviour being locked:
//   - NewOrderHandler obtains the rating reader ONLY through the canonical
//     RatingDomainFactory (rating domain boundary — no direct repository).
//   - GetOrder resolves the fact via ratingReader.GetRatingByOrder inside the
//     request transaction.
//   - The lookup is paid for ONLY by the rate-eligible perspective
//     (completed order viewed by its buyer).
//   - ratingExists is forwarded to OrderToDetailResponseWithResolution so the
//     canonical decision builder can gate the rate action.
//   - Hydration failure is non-fatal (fact stays nil → action withheld).
// =============================================================================

// TestNewOrderHandler_WiresRatingReaderThroughFactory verifies the rating
// domain boundary: the reader comes from the factory, never the repository.
func TestNewOrderHandler_WiresRatingReaderThroughFactory(t *testing.T) {
	src := readHandlerSource(t)

	if !strings.Contains(src, "ratingApp.NewRatingDomainFactory()") {
		t.Fatal("NewOrderHandler must obtain rating access via ratingApp.NewRatingDomainFactory()")
	}
	if !strings.Contains(src, "ratingFactory.GetReader()") {
		t.Fatal("NewOrderHandler must wire ratingReader from the factory GetReader()")
	}
	if strings.Contains(src, "repository.NewOrderRatingRepository") {
		t.Fatal("OrderHandler must NOT construct the rating repository directly (domain boundary)")
	}
}

// TestGetOrder_ResolvesRatingFactViaReader verifies the detail handler reads
// the rating-existence fact through the RatingReader interface.
func TestGetOrder_ResolvesRatingFactViaReader(t *testing.T) {
	src := readHandlerSource(t)

	if !strings.Contains(src, "h.ratingReader.GetRatingByOrder") {
		t.Fatal("GetOrder must resolve the rating fact via ratingReader.GetRatingByOrder")
	}
	if !strings.Contains(src, "ratingExists *bool") {
		t.Fatal("GetOrder must declare ratingExists as *bool (nil = unknown → action withheld)")
	}
}

// TestGetOrder_RatingFactGate_IsCompletedBuyer verifies the lookup runs only
// for the rate-eligible perspective (completed order + buyer viewer).
func TestGetOrder_RatingFactGate_IsCompletedBuyer(t *testing.T) {
	src := readHandlerSource(t)

	if !strings.Contains(src, "order.Status == orderEntity.StatusCompleted") {
		t.Fatal("rating fact lookup must be gated on order.Status == completed")
	}
	if !strings.Contains(src, "order.BuyerID == userID") {
		t.Fatal("rating fact lookup must be gated on order.BuyerID == userID (buyer perspective)")
	}
}

// TestGetOrder_RatingFactNonFatal verifies hydration failure withholds the
// action instead of failing the whole order detail response.
func TestGetOrder_RatingFactNonFatal(t *testing.T) {
	src := readHandlerSource(t)

	if !strings.Contains(src, "rating fact hydration failed, withholding rate action") {
		t.Fatal("rating fact hydration failure must be non-fatal (log + withhold action)")
	}
}

// TestGetOrder_RatingFactPassedToDTO verifies ratingExists is forwarded into
// the detail response builder so the canonical decision gates the rate action.
func TestGetOrder_RatingFactPassedToDTO(t *testing.T) {
	src := readHandlerSource(t)

	idx := strings.Index(src, "OrderToDetailResponseWithResolution")
	if idx < 0 {
		t.Fatal("GetOrder must call OrderToDetailResponseWithResolution")
	}
	afterCall := src[idx:]
	if !strings.Contains(afterCall, "ratingExists") {
		t.Fatal("GetOrder must pass ratingExists to OrderToDetailResponseWithResolution — " +
			"the canonical decision builder reads it to gate the rate action")
	}
}
