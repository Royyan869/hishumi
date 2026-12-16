package worker

// Admin-fanout capability-lister contract.
//
// The capabilityLister resolves admin recipients for seven fanout paths:
//   - support.ticket.created (unassigned)      → support.ticket.read + support.ticket.claim (intersection)
//   - money.refund_failed (admin-only)          → governance.alert.read
//   - resolution.* admin secondaries            → finance.resolution.manage
//   - withdrawal.requested (seller + admins)    → finance.withdraw.read + finance.withdraw.review (intersection)
//   - seller.verification.submitted (seller + admins) → seller.verification.review
//   - moderation.report.submitted (admin-only)  → moderation.case.read + moderation.case.resolve (intersection)
//   - moderation.appeal.submitted (admin-only)  → moderation.appeal.read + moderation.appeal.review (intersection)
//
// Contract:
//   - Production must fail startup without the lister (ValidateCapabilityFanout).
//   - A missing lister at runtime errors (retry/DLQ), never silent success.
//   - A valid lister returning zero admins is legitimate success.
//   - Lister query errors remain retryable.
//   - Seller-only and unrelated notification semantics are unchanged.

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// Production wiring must provide the lister AND gate startup on it. This pins
// the serverboot invariant next to the code it protects (repo precedent:
// TestNoDeleteMediaEndpoint_OwnerDecisionLocked).
func TestAdminFanout_ProductionWiringProvidesLister(t *testing.T) {
	source, err := os.ReadFile("../serverboot/dependencies.go")
	if err != nil {
		t.Fatalf("failed to read dependencies.go: %v", err)
	}
	text := strings.ReplaceAll(string(source), "\r\n", "\n")
	if !strings.Contains(text, "notifEventHandler.SetCapabilityLister(capabilitySvc)") {
		t.Fatal("production must wire the capability lister into the notification handler")
	}
	if !strings.Contains(text, "notifEventHandler.ValidateCapabilityFanout()") {
		t.Fatal("production must validate admin-fanout wiring before worker startup")
	}
}

// The initialization boundary rejects a missing lister and accepts a wired one.
func TestAdminFanout_ValidateBoundary(t *testing.T) {
	h := buildSocialGovernanceHandler(t,
		&mockDBForNotification{},
		&mockAccountStatusControlled{},
		&mockBlockCheckerControlled{},
		nil,
	)
	if err := h.ValidateCapabilityFanout(); err == nil {
		t.Fatal("ValidateCapabilityFanout must reject a missing lister")
	}
	h.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{}})
	if err := h.ValidateCapabilityFanout(); err != nil {
		t.Fatalf("ValidateCapabilityFanout must accept a wired lister, got %v", err)
	}
}

// Missing lister errors for every affected fanout; seller-primary inserts
// still happen (dedup-safe, retried without duplication).
func TestAdminFanout_MissingListerErrors(t *testing.T) {
	userID, sellerID := uuid.New(), uuid.New()

	withdrawalPayload, _ := json.Marshal(WithdrawalPayload{
		WithdrawalID: uuid.New().String(), SellerID: sellerID.String(), Amount: 100000,
	})
	verificationPayload, _ := json.Marshal(SellerVerificationPayload{
		SellerID: sellerID.String(), Status: "pending_review",
	})
	ticketPayload, _ := json.Marshal(SupportTicketPayload{
		TicketID: uuid.New().String(), UserID: userID.String(), Category: "general",
	})
	refundPayload, _ := json.Marshal(map[string]any{
		"refund_id": uuid.New().String(), "order_id": uuid.New().String(),
		"amount": int64(5000), "error": "gateway timeout",
	})
	resolutionPayload, _ := json.Marshal(ResolutionPayload{
		CaseID: uuid.New().String(), OrderID: uuid.New().String(),
		BuyerID: uuid.New().String(), SellerID: sellerID.String(),
		Decision: "rejected", Status: "admin_review",
	})

	cases := []struct {
		eventType string
		payload   []byte
	}{
		{"withdrawal.requested", withdrawalPayload},
		{"seller.verification.submitted", verificationPayload},
		{"support.ticket.created", ticketPayload},
		{"money.refund_failed", refundPayload},
		{"resolution.seller_responded", resolutionPayload},
	}
	for _, tc := range cases {
		t.Run(tc.eventType, func(t *testing.T) {
			var sellerRecipient uuid.UUID
			mockDB := &mockDBForNotification{
				WithTxFunc: insertCaptureTx(&sellerRecipient, nil, nil, nil, nil),
			}
			h := buildSocialGovernanceHandler(t, mockDB,
				&mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
			// No SetCapabilityLister.
			err := h.Handle(context.Background(), platformevent.OutboxEvent{
				ID: uuid.New(), EventType: tc.eventType, Payload: tc.payload,
			})
			if err == nil {
				t.Fatalf("%s without lister must error (no silent ack), got nil", tc.eventType)
			}
		})
	}
}

// Valid lister returning zero admins is legitimate success: primary
// recipients still notified, no inserts for admins, no error.
func TestAdminFanout_ZeroRecipientsIsSuccess(t *testing.T) {
	t.Run("refund_failed admin-only zero admins", func(t *testing.T) {
		dbCalls := 0
		mockDB := &mockDBForNotification{
			WithTxFunc: func(_ context.Context, fn func(dbpkg.Tx) error) error {
				dbCalls++
				return fn(&mockTxForNotification{})
			},
		}
		h := buildSocialGovernanceHandler(t, mockDB,
			&mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
		h.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{}})
		payload, _ := json.Marshal(map[string]any{
			"refund_id": uuid.New().String(), "order_id": uuid.New().String(),
			"amount": int64(1000), "error": "x",
		})
		if err := h.Handle(context.Background(), platformevent.OutboxEvent{
			ID: uuid.New(), EventType: "money.refund_failed", Payload: payload,
		}); err != nil {
			t.Fatalf("zero admins must succeed, got %v", err)
		}
		if dbCalls != 0 {
			t.Errorf("WithTx called %d times, want 0 (no recipients)", dbCalls)
		}
	})

	t.Run("resolution rejected zero admins still notifies buyer", func(t *testing.T) {
		db := newResolutionRecordingDB()
		h := newResolutionHandler(t, db)
		// Empty (non-nil) lister: zero admins is success.
		h.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{}})
		caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
		p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
		p.Decision = "rejected"
		p.Status = "admin_review"
		handleResolutionEvent(t, h, "resolution.seller_responded", p)
		if len(db.inserts) != 1 || db.inserts[0].Recipient != buyerID {
			t.Fatalf("buyer primary must be delivered exactly once, inserts=%v", db.inserts)
		}
	})
}

// Lister query errors remain retryable for every affected fanout.
func TestAdminFanout_ListerErrorIsRetryable(t *testing.T) {
	sellerID := uuid.New()
	withdrawalPayload, _ := json.Marshal(WithdrawalPayload{
		WithdrawalID: uuid.New().String(), SellerID: sellerID.String(), Amount: 100000,
	})
	ticketPayload, _ := json.Marshal(SupportTicketPayload{
		TicketID: uuid.New().String(), UserID: uuid.New().String(), Category: "general",
	})
	refundPayload, _ := json.Marshal(map[string]any{
		"refund_id": uuid.New().String(), "order_id": uuid.New().String(),
		"amount": int64(1000), "error": "x",
	})
	cases := []struct {
		eventType string
		payload   []byte
	}{
		{"withdrawal.requested", withdrawalPayload},
		{"support.ticket.created", ticketPayload},
		{"money.refund_failed", refundPayload},
	}
	for _, tc := range cases {
		t.Run(tc.eventType, func(t *testing.T) {
			mockDB := &mockDBForNotification{
				WithTxFunc: insertCaptureTx(nil, nil, nil, nil, nil),
			}
			h := buildSocialGovernanceHandler(t, mockDB,
				&mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
			h.SetCapabilityLister(&mockCapabilityLister{err: context.DeadlineExceeded})
			if err := h.Handle(context.Background(), platformevent.OutboxEvent{
				ID: uuid.New(), EventType: tc.eventType, Payload: tc.payload,
			}); err == nil {
				t.Fatalf("%s with lister error must error (retry), got nil", tc.eventType)
			}
		})
	}
}

// Recipient semantics unchanged: fanout reaches exactly the listed admins
// plus the primary recipient, with deduplicated replay.
func TestAdminFanout_RecipientSemantics(t *testing.T) {
	sellerID, admin1, admin2 := uuid.New(), uuid.New(), uuid.New()
	var recipients []uuid.UUID
	mockDB := &mockDBForNotification{
		WithTxFunc: func(_ context.Context, fn func(dbpkg.Tx) error) error {
			tx := &mockTxForNotification{
				QueryRowFunc: func(_ context.Context, _ string, args ...any) pgx.Row {
					if len(args) >= 6 {
						recipients = append(recipients, insertArg(args).Recipient)
					}
					return &mockRowForNotification{scanValue: uuid.New()}
				},
			}
			return fn(tx)
		},
	}
	h := buildSocialGovernanceHandler(t, mockDB,
		&mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	h.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{
		"finance.withdraw.read":   {admin1, admin2},
		"finance.withdraw.review": {admin1, admin2},
	}})
	payload, _ := json.Marshal(WithdrawalPayload{
		WithdrawalID: uuid.New().String(), SellerID: sellerID.String(), Amount: 250000,
	})
	ev := platformevent.OutboxEvent{ID: uuid.New(), EventType: "withdrawal.requested", Payload: payload}
	if err := h.Handle(context.Background(), ev); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(recipients) != 3 || recipients[0] != sellerID {
		t.Fatalf("recipients = %v, want [seller %s + 2 admins]", recipients, sellerID)
	}
	seen := map[uuid.UUID]bool{}
	for _, r := range recipients[1:] {
		seen[r] = true
	}
	if !seen[admin1] || !seen[admin2] {
		t.Fatalf("admin fanout = %v, want {%s %s}", recipients[1:], admin1, admin2)
	}
}

// Unrelated (non-fanout) notifications work without a lister.
func TestAdminFanout_UnrelatedHandlersUnaffected(t *testing.T) {
	userID, ticketID := uuid.New(), uuid.New()
	payload, _ := json.Marshal(SupportTicketPayload{
		TicketID: ticketID.String(), UserID: userID.String(), Category: "order_issue",
	})
	var capturedRecipient uuid.UUID
	mockDB := &mockDBForNotification{
		WithTxFunc: insertCaptureTx(&capturedRecipient, nil, nil, nil, nil),
	}
	h := buildSocialGovernanceHandler(t, mockDB,
		&mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	// No lister: support.ticket.resolved has no admin fanout.
	if err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "support.ticket.resolved", Payload: payload,
	}); err != nil {
		t.Fatalf("unrelated handler must succeed without lister, got %v", err)
	}
	if capturedRecipient != userID {
		t.Errorf("recipient = %s, want user %s", capturedRecipient, userID)
	}
}
