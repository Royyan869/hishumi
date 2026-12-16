package entity

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func newCase(t *testing.T, reason ReasonCode) *Case {
	t.Helper()
	c, err := New(uuid.New(), uuid.New(), uuid.New(), reason, nil, nil, 100_000, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewCase_AllReasonsStartWithSeller(t *testing.T) {
	for _, reason := range []ReasonCode{
		ReasonItemNotReceived, ReasonItemNotAsDescribed, ReasonItemDamaged,
		ReasonDefectiveItem, ReasonWrongItem, ReasonIncompleteItem,
		ReasonDeliveryDelay, ReasonOther,
	} {
		c := newCase(t, reason)
		if c.Status != StatusAwaitingSeller {
			t.Fatalf("reason %s status=%s, want awaiting_seller", reason, c.Status)
		}
		if c.SellerResponseDeadline == nil {
			t.Fatalf("reason %s must have a 24h seller deadline", reason)
		}
	}
}

func TestNewCase_NoEvidenceStoresEmptyArray(t *testing.T) {
	c := newCase(t, ReasonItemDamaged)
	if c.EvidenceURLs == nil {
		t.Fatal("evidence_urls must be a non-nil empty slice")
	}
	if len(c.EvidenceURLs) != 0 {
		t.Fatalf("evidence_urls=%v, want empty", c.EvidenceURLs)
	}
}

func TestSellerAcceptFull_IsFinalFullRefund(t *testing.T) {
	c := newCase(t, ReasonItemNotReceived)
	now := time.Now()
	if err := c.SellerRespond(SellerAccepted, RefundTypeFull, 100_000, nil, nil, now); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusResolvedRefund || !c.Status.IsDecisionFinal() {
		t.Fatalf("status=%s, want resolved_refund", c.Status)
	}
	if c.ApprovedAmount == nil || *c.ApprovedAmount != 100_000 {
		t.Fatal("seller full acceptance must approve the system-calculated full amount")
	}
}

func TestSellerAcceptProductPrice_IsRejected(t *testing.T) {
	// Canonical rule: seller acceptance is ALWAYS a full refund. A
	// Product-Only acceptance is impossible at the domain boundary.
	c := newCase(t, ReasonItemNotReceived)
	now := time.Now()
	if err := c.SellerRespond(SellerAccepted, RefundTypeProductPrice, 70_000, nil, nil, now); err == nil {
		t.Fatal("seller product-price acceptance must be rejected")
	}
	if c.Status != StatusAwaitingSeller {
		t.Fatalf("status=%s, want awaiting_seller (decision must not apply)", c.Status)
	}
}

func TestSellerAccept_RejectsInvalidRefundTypeOrAmount(t *testing.T) {
	c := newCase(t, ReasonItemDamaged)
	now := time.Now()
	if err := c.SellerRespond(SellerAccepted, "", 100_000, nil, nil, now); err == nil {
		t.Fatal("empty refund type must be rejected")
	}
	if err := c.SellerRespond(SellerAccepted, RefundTypeFull, 0, nil, nil, now); err == nil {
		t.Fatal("non-positive amount must be rejected")
	}
}

func TestSellerReject_GoesToAdmin(t *testing.T) {
	c := newCase(t, ReasonItemNotReceived)
	notes := "barang sudah dikirim sesuai pesanan"
	if err := c.SellerRespond(SellerRejected, "", 0, &notes, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusAdminReview {
		t.Fatalf("status=%s, want admin_review", c.Status)
	}
}

func TestSellerReject_RequiresReason(t *testing.T) {
	// Canonical rule: a rejection without a reason is rejected; supporting
	// evidence stays optional.
	for _, notes := range []*string{nil, strPtr(""), strPtr("   ")} {
		c := newCase(t, ReasonItemNotReceived)
		if err := c.SellerRespond(SellerRejected, "", 0, notes, nil, time.Now()); err == nil {
			t.Fatalf("rejection with notes=%v must be rejected", notes)
		}
		if c.Status != StatusAwaitingSeller {
			t.Fatalf("status=%s, want awaiting_seller (decision must not apply)", c.Status)
		}
	}
}

func TestSellerReject_WithReasonAndEvidenceSucceeds(t *testing.T) {
	c := newCase(t, ReasonItemDamaged)
	notes := "kemasan utuh saat serah terima kurir"
	if err := c.SellerRespond(SellerRejected, "", 0, &notes, []string{"https://cdn.test/evidence.jpg"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusAdminReview {
		t.Fatalf("status=%s, want admin_review", c.Status)
	}
	if c.SellerNotes == nil || *c.SellerNotes != notes {
		t.Fatal("rejection reason must be persisted")
	}
	if len(c.SellerEvidenceURLs) != 1 {
		t.Fatalf("evidence=%v, want 1 item", c.SellerEvidenceURLs)
	}
}

func strPtr(s string) *string { return &s }

func TestSellerWindowExpired(t *testing.T) {
	c := newCase(t, ReasonItemNotReceived)
	late := c.SellerResponseDeadline.Add(time.Second)
	if err := c.SellerRespond(SellerAccepted, RefundTypeFull, 100_000, nil, nil, late); err == nil {
		t.Fatal("late seller response must fail")
	}
}

func TestAdminFullRefund(t *testing.T) {
	c := newCase(t, ReasonItemNotAsDescribed)
	c.Status = StatusAdminReview
	if err := c.Decide(AdminFullRefund, uuid.New(), nil, 100_000, 70_000, time.Now()); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusResolvedRefund || c.AdminDecisionAmount == nil || *c.AdminDecisionAmount != 100_000 {
		t.Fatalf("full decision mismatch: %+v", c)
	}
}

func TestAdminProductPriceRefund(t *testing.T) {
	c := newCase(t, ReasonItemNotAsDescribed)
	c.Status = StatusAdminReview
	if err := c.Decide(AdminProductPriceRefund, uuid.New(), nil, 100_000, 70_000, time.Now()); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusResolvedProductRefund || c.AdminDecisionAmount == nil || *c.AdminDecisionAmount != 70_000 {
		t.Fatalf("product decision mismatch: %+v", c)
	}
}

func TestAdminRelease(t *testing.T) {
	c := newCase(t, ReasonItemNotAsDescribed)
	c.Status = StatusAdminReview
	if err := c.Decide(AdminRelease, uuid.New(), nil, 100_000, 70_000, time.Now()); err != nil {
		t.Fatal(err)
	}
	if c.Status != StatusResolvedRelease || c.AdminDecisionAmount == nil || *c.AdminDecisionAmount != 0 {
		t.Fatalf("release decision mismatch: %+v", c)
	}
}

func TestAdminRejectsUnknownDecision(t *testing.T) {
	c := newCase(t, ReasonItemNotAsDescribed)
	c.Status = StatusAdminReview
	if err := c.Decide(AdminDecision("refund_partial"), uuid.New(), nil, 100_000, 70_000, time.Now()); err == nil {
		t.Fatal("free-form partial decision must be rejected")
	}
}
