package application

import (
	"testing"
	"time"

	"github.com/google/uuid"
	shippingQuoteEntity "github.com/hishumi/backend/internal/commerce/shipping/quote/entity"
)

// CANONICAL SHIPPING QUOTE ACTIONABILITY PROJECTION.
//
// EvaluateQuoteActionability is the single Commerce-provided answer to
// "which quote is current/actionable for this viewer". It delegates to the
// shipping entity's canonical predicates (IsCurrent / IsBuyerUsableAt) and the
// Commerce-owned buyer identity; conversation surfaces never compute this.
func TestEvaluateQuoteActionability(t *testing.T) {
	now := time.Now()
	buyer := uuid.New()
	seller := uuid.New()
	stranger := uuid.New()

	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	supersededAt := now.Add(-time.Minute)
	supersededBy := uuid.New()

	base := func() *shippingQuoteEntity.ShippingQuote {
		return &shippingQuoteEntity.ShippingQuote{
			ID:        uuid.New(),
			BuyerID:   buyer,
			SellerID:  seller,
			Status:    shippingQuoteEntity.QuoteStatusActive,
			ExpiresAt: &future,
			CreatedAt: now,
		}
	}

	cases := []struct {
		name           string
		quote          *shippingQuoteEntity.ShippingQuote
		viewer         uuid.UUID
		wantLifecycle  shippingQuoteEntity.QuoteLifecycle
		wantCurrent    bool
		wantActionable bool
	}{
		{
			name:           "current active quote, buyer viewer",
			quote:          base(),
			viewer:         buyer,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleActive,
			wantCurrent:    true,
			wantActionable: true,
		},
		{
			name:           "seller never acts on own quote",
			quote:          base(),
			viewer:         seller,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleActive,
			wantCurrent:    true,
			wantActionable: false,
		},
		{
			name: "superseded quote is not current nor actionable",
			quote: func() *shippingQuoteEntity.ShippingQuote {
				q := base()
				q.SupersededAt = &supersededAt
				q.SupersededByID = &supersededBy
				return q
			}(),
			viewer:         buyer,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleSuperseded,
			wantCurrent:    false,
			wantActionable: false,
		},
		{
			name: "expired quote stays current but is not actionable",
			quote: func() *shippingQuoteEntity.ShippingQuote {
				q := base()
				q.ExpiresAt = &past
				return q
			}(),
			viewer:         buyer,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleExpired,
			wantCurrent:    true,
			wantActionable: false,
		},
		{
			name: "used quote is not current nor actionable",
			quote: func() *shippingQuoteEntity.ShippingQuote {
				q := base()
				q.Status = shippingQuoteEntity.QuoteStatusUsed
				q.UsedAt = &now
				return q
			}(),
			viewer:         buyer,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleUsed,
			wantCurrent:    false,
			wantActionable: false,
		},
		{
			name: "used outranks expiry and supersession",
			quote: func() *shippingQuoteEntity.ShippingQuote {
				q := base()
				q.Status = shippingQuoteEntity.QuoteStatusUsed
				q.UsedAt = &now
				q.ExpiresAt = &past
				q.SupersededAt = &supersededAt
				q.SupersededByID = &supersededBy
				return q
			}(),
			viewer:         buyer,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleUsed,
			wantCurrent:    false,
			wantActionable: false,
		},
		{
			name: "superseded outranks expiry",
			quote: func() *shippingQuoteEntity.ShippingQuote {
				q := base()
				q.ExpiresAt = &past
				q.SupersededAt = &supersededAt
				q.SupersededByID = &supersededBy
				return q
			}(),
			viewer:         buyer,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleSuperseded,
			wantCurrent:    false,
			wantActionable: false,
		},
		{
			name: "invalid quote is not current nor actionable",
			quote: func() *shippingQuoteEntity.ShippingQuote {
				q := base()
				q.Status = shippingQuoteEntity.QuoteStatusInvalid
				return q
			}(),
			viewer:         buyer,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleInvalid,
			wantCurrent:    false,
			wantActionable: false,
		},
		{
			name: "unknown persisted status projects unavailable",
			quote: func() *shippingQuoteEntity.ShippingQuote {
				q := base()
				q.Status = shippingQuoteEntity.QuoteStatus("MYSTERY")
				return q
			}(),
			viewer:         buyer,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleUnavailable,
			wantCurrent:    false,
			wantActionable: false,
		},
		{
			name:           "unrelated viewer gets no actionable state",
			quote:          base(),
			viewer:         stranger,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleActive,
			wantCurrent:    true,
			wantActionable: false,
		},
		{
			name:           "anonymous viewer gets no actionable state",
			quote:          base(),
			viewer:         uuid.Nil,
			wantLifecycle:  shippingQuoteEntity.QuoteLifecycleActive,
			wantCurrent:    true,
			wantActionable: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateQuoteActionability(tc.quote, tc.viewer, now)
			if got.Lifecycle != tc.wantLifecycle {
				t.Fatalf("Lifecycle = %q, want %q", got.Lifecycle, tc.wantLifecycle)
			}
			if got.IsCurrent != tc.wantCurrent {
				t.Fatalf("IsCurrent = %v, want %v", got.IsCurrent, tc.wantCurrent)
			}
			if got.ViewerActionable != tc.wantActionable {
				t.Fatalf("ViewerActionable = %v, want %v", got.ViewerActionable, tc.wantActionable)
			}
		})
	}
}

func TestEvaluateQuoteActionability_NilQuote(t *testing.T) {
	got := EvaluateQuoteActionability(nil, uuid.New(), time.Now())
	if got.IsCurrent || got.ViewerActionable || got.Lifecycle != "" {
		t.Fatalf("nil quote must project no state, got %+v", got)
	}
}
