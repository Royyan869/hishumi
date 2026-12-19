package commercepromotion

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// inject_at â€” index validity across page sizes
//
// The sidecar index must always be a valid insertion point for the organic
// list: never negative, never beyond the list length, and never causing an
// organic item to be dropped (the handler inserts, it never replaces).
// ============================================================================

// computeInjectAt is the exact clamp the injector applies. Kept as a pure helper
// here so the boundary cases are provable without a database.
func computeInjectAt(index, organicCount int) int {
	at := injectAtIndex + index
	if at > organicCount {
		at = organicCount
	}
	if at < 0 {
		at = 0
	}
	return at
}

func TestInjectAt_AllPageSizes(t *testing.T) {
	cases := []struct {
		name         string
		organicCount int
		want         int
	}{
		{"empty page", 0, 0},
		{"one item", 1, 1},
		{"two items", 2, 2},
		{"exactly at index 2", 3, 2},
		{"larger page", 10, 2},
		{"short last page", 5, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := computeInjectAt(0, tc.organicCount)
			require.Equal(t, tc.want, got)
			require.GreaterOrEqual(t, got, 0, "index must never be negative")
			require.LessOrEqual(t, got, tc.organicCount,
				"index must never exceed the organic length (append is legal, replace is not)")
		})
	}
}

// The handler inserts the card AT the index; every organic item survives.
func TestInjectAt_PreservesAllOrganicItems(t *testing.T) {
	for _, organicCount := range []int{0, 1, 2, 3, 10} {
		organic := make([]int, organicCount)
		for i := range organic {
			organic[i] = i + 1 // 1-based, so the sentinel -1 is never ambiguous
		}
		at := computeInjectAt(0, organicCount)

		merged := make([]int, 0, len(organic)+1)
		merged = append(merged, organic[:at]...)
		merged = append(merged, -1) // the promoted card sentinel
		merged = append(merged, organic[at:]...)

		require.Len(t, merged, organicCount+1,
			"exactly one card added for organicCount=%d", organicCount)
		// Every organic value still present, in its original order.
		recovered := make([]int, 0, organicCount)
		for _, v := range merged {
			if v != -1 {
				recovered = append(recovered, v)
			}
		}
		require.Equal(t, organic, recovered,
			"no organic item may be lost or reordered (organicCount=%d)", organicCount)
	}
}

// ============================================================================
// Geography â€” fail-closed on an unhydrated overlay
// ============================================================================

// stubHandoff records whether selection was even attempted.
type stubHandoff struct {
	calls      int
	candidates []contractApp.DeliveryCandidate
}

func (s *stubHandoff) SelectForDelivery(context.Context, int) ([]contractApp.DeliveryCandidate, error) {
	s.calls++
	return s.candidates, nil
}

// An UNHYDRATED geography overlay must refuse promoted delivery before any
// selection work happens. There is no fallback to "nationwide".
func TestInject_UnhydratedGeographyFailsClosed(t *testing.T) {
	handoff := &stubHandoff{}
	inj := New(handoff, nil, nil, nil, nil, nil, nil, nil)

	unhydrated := viewercontext.NewGeographyOverlay("", "", "", false, false)
	out := inj.Inject(context.Background(), uuid.New(), unhydrated, PlacementForSale, 10)

	require.Nil(t, out, "unhydrated geography must produce no promoted card")
	require.Zero(t, handoff.calls,
		"selection must not even be attempted when geography is unhydrated")
}

// A viewer with no primary address IS hydrated but has no city. It must reach
// the delivery authority (which owns the geo decision) rather than being
// silently upgraded to nationwide.
func TestInject_HydratedNoPrimaryStillReachesDeliveryAuthority(t *testing.T) {
	target := uuid.New()
	handoff := &stubHandoff{candidates: []contractApp.DeliveryCandidate{{
		ContractID: uuid.New(),
		SellerID:   uuid.New(),
		Kind:       "internal",
		TargetType: string(promoentity.TargetTypeForSale),
		TargetID:   target,
	}}}
	// issuer nil â†’ the bridge refuses to present an un-billable card, but it
	// must still have performed selection, proving geography did not block it.
	inj := New(handoff, nil, nil, nil, nil, nil, nil, nil)

	noPrimary := viewercontext.NewGeographyOverlay("", "", "", false, true)
	out := inj.Inject(context.Background(), uuid.New(), noPrimary, PlacementForSale, 10)

	require.Nil(t, out, "no ticket issuer â†’ no card")
	require.Equal(t, 1, handoff.calls,
		"hydrated geography (even without a city) must reach selection")
}

// An anonymous viewer never reaches selection.
func TestInject_AnonymousNeverSelects(t *testing.T) {
	handoff := &stubHandoff{}
	inj := New(handoff, nil, nil, nil, nil, nil, nil, nil)

	out := inj.Inject(context.Background(), uuid.Nil,
		viewercontext.NewGeographyOverlay("p", "c", "City", true, true), PlacementForSale, 10)

	require.Nil(t, out)
	require.Zero(t, handoff.calls)
}

// ============================================================================
// Selection narrowing â€” target types must not starve the candidate budget
// ============================================================================

// The filtering handoff surface is used when available, and the requested
// allow-list matches the placement.
type recordingFilteredHandoff struct {
	gotLimit   int
	gotAllowed []string
	calls      int
}

func (r *recordingFilteredHandoff) SelectForDelivery(context.Context, int) ([]contractApp.DeliveryCandidate, error) {
	r.calls++
	return nil, nil
}

func (r *recordingFilteredHandoff) SelectForDeliveryTargets(_ context.Context, limit int, allowed []string) ([]contractApp.DeliveryCandidate, error) {
	r.calls++
	r.gotLimit = limit
	r.gotAllowed = allowed
	return nil, nil
}

func TestSelectCandidates_UsesFilteredSurface(t *testing.T) {
	handoff := &recordingFilteredHandoff{}
	inj := New(handoff, nil, nil, nil, nil, nil, nil, nil)

	_, err := inj.selectCandidates(context.Background(), PlacementAuction)
	require.NoError(t, err)

	require.Equal(t, 1, handoff.calls)
	require.Greater(t, handoff.gotLimit, 0)
	require.Equal(t, []string{
		string(promoentity.TargetTypeAuction),
		string(promoentity.TargetTypeExternalAd),
	}, handoff.gotAllowed, "the Auction tab must narrow selection to auction + external")
}

func TestSelectCandidates_ForSaleNarrowing(t *testing.T) {
	handoff := &recordingFilteredHandoff{}
	inj := New(handoff, nil, nil, nil, nil, nil, nil, nil)

	_, err := inj.selectCandidates(context.Background(), PlacementForSale)
	require.NoError(t, err)
	require.Equal(t, []string{
		string(promoentity.TargetTypeExternalAd),
		string(promoentity.TargetTypeForSale),
	}, handoff.gotAllowed, "the For Sale tab must narrow selection to for_sale + external")
}

// A handoff that does not implement the narrowing surface still works (the tab
// filter afterwards keeps correctness); this documents the fallback.
func TestSelectCandidates_FallsBackToPlainSelection(t *testing.T) {
	handoff := &stubHandoff{}
	inj := New(handoff, nil, nil, nil, nil, nil, nil, nil)

	_, err := inj.selectCandidates(context.Background(), PlacementForSale)
	require.NoError(t, err)
	require.Equal(t, 1, handoff.calls)
}

// ============================================================================
// Required dependency invariant
// ============================================================================

func TestValidate_RequiresHandoffIssuerAndDB(t *testing.T) {
	require.Error(t, New(nil, nil, nil, nil, nil, nil, nil, nil).Validate(),
		"no dependencies at all must fail validation")

	handoff := &stubHandoff{}
	require.Error(t, New(handoff, nil, nil, nil, nil, nil, nil, nil).Validate(),
		"a missing ticket issuer must fail validation")
}
