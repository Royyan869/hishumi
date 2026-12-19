package http

import (
	"context"
	"os"
	"strings"
	"testing"

	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryentity "github.com/hishumi/backend/internal/pricing/promotion/delivery/entity"
)

// issueOnlyTicketIssuer implements the production TicketIssuer surface. If the
// injector's interface ever regains a qualification method, this test stops
// compiling — inclusion paths cannot silently become billing paths again.
type issueOnlyTicketIssuer struct{}

func (issueOnlyTicketIssuer) IssueTicket(context.Context, deliveryApp.IssueTicketInput) (*deliveryentity.DeliveryTicket, error) {
	return nil, nil
}

func TestFeedInjectorTicketAuthorityIsIssueOnly(t *testing.T) {
	var _ deliveryApp.TicketIssuer = issueOnlyTicketIssuer{}
	_ = NewFeedPromotionInjector(nil, nil, issueOnlyTicketIssuer{}, nil, nil, nil, nil, nil)

	raw, err := os.ReadFile("feed_promotion_injector.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, forbidden := range []string{
		"QualifyTicket",
		"RecordQualifiedView",
		"qualifyDeliveredTickets",
	} {
		if strings.Contains(src, forbidden) {
			t.Fatalf("feed injection must not contain %q: inclusion must never bill", forbidden)
		}
	}
}
