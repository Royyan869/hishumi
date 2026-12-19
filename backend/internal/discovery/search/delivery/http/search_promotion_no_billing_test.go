package http

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSearchPromotionV1ServesNoBillableSidecar(t *testing.T) {
	inj := NewSearchPromotionInjector(nil, nil, nil, nil, nil, nil, nil)
	got := inj.GetPromotedSidecarWithGeography(
		context.Background(),
		[]uuid.UUID{uuid.New(), uuid.New(), uuid.New()},
		[]uuid.UUID{uuid.New(), uuid.New(), uuid.New()},
		uuid.New(),
		"",
		false,
	)
	if got != nil {
		t.Fatalf("Search V1 must not serve a promoted sidecar, got %d items", len(got))
	}
}

func TestSearchPromotionSourceHasNoTicketOrQviPath(t *testing.T) {
	raw, err := os.ReadFile("search_promotion_injector.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, forbidden := range []string{
		"IssueTicket",
		"QualifyTicket",
		"RecordQualifiedView",
	} {
		if strings.Contains(src, forbidden) {
			t.Fatalf("Search V1 must not contain %q: Search cannot issue a ticket or bill a QVI", forbidden)
		}
	}
}
