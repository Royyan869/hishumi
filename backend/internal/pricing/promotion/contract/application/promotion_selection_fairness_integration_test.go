//go:build integration

package application_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

// selectionOperability is a deterministic selection-time operability verdict.
// Unknown targets are operable; only explicitly-listed targets are inoperable.
type selectionOperability struct {
	inoperable map[uuid.UUID]string
}

func (m *selectionOperability) CheckOperability(_ context.Context, _ string, targetID *uuid.UUID) (bool, string, error) {
	if targetID == nil {
		return false, "not_found", nil
	}
	if reason, ok := m.inoperable[*targetID]; ok {
		return false, reason, nil
	}
	return true, "", nil
}

func newSelectionHandoff(h *contractHarness, op *selectionOperability) *application.DeliveryHandoffService {
	return application.NewDeliveryHandoffService(
		db.NewFromPool(h.tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		contractRepoImpl.NewContractTargetRepository(),
		op,
		h.config,
	)
}

func newSelectionChainHandoff(h *chainHarness, op *selectionOperability) *application.DeliveryHandoffService {
	return application.NewDeliveryHandoffService(
		db.NewFromPool(h.tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		contractRepoImpl.NewContractTargetRepository(),
		op,
		h.config,
	)
}

func createSelectionContract(t *testing.T, h *contractHarness, seller, target uuid.UUID) *entity.Contract {
	t.Helper()
	c, err := h.createApprovedContract(t, application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: target}},
		BudgetRupiah: 30_000, DurationDays: 3, Nationwide: true,
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, c.Status)
	return c
}

// TestF6Selection_RandomOrderGivesEveryContractAChance proves the old
// oldest-first pool starvation is gone: with 5 active contracts and a pool of
// 3 (limit=1 x factor 3), the two newest contracts are still selected across
// repeated draws. Under `ORDER BY created_at ASC` they could never be drawn.
func TestF6Selection_RandomOrderGivesEveryContractAChance(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)

	const contracts = 5
	created := make([]*entity.Contract, 0, contracts)
	for i := 0; i < contracts; i++ {
		seller := h.newSeller(t, 100_000)
		// Sequential creation means each contract has a strictly later
		// created_at than the previous one.
		created = append(created, createSelectionContract(t, h, seller, uuid.New()))
	}

	handoff := newSelectionHandoff(h, &selectionOperability{})
	seen := map[uuid.UUID]int{}

	// Each draw picks the first of a random 3-of-5 sample, so every contract
	// has a 1/5 chance per draw. 200 draws make "never selected" effectively
	// impossible; the OLD query would deterministically leave the two newest
	// contracts at zero.
	const draws = 200
	for i := 0; i < draws; i++ {
		got, err := handoff.SelectForDelivery(context.Background(), 1)
		require.NoError(t, err)
		require.Len(t, got, 1)
		seen[got[0].ContractID]++
	}

	for i, c := range created {
		require.Greater(t, seen[c.ID], 0,
			"contract %d/%d (created position %d) was never selected: age still biases selection",
			i+1, contracts, i+1)
	}
}

// TestF6Selection_QueryHasNoCreatedAtOrdering is a deterministic structural
// proof (no random seed): the candidate query itself can no longer order by
// age. It extracts the SQL literal from listCandidateContracts so the
// explanatory comments cannot affect the assertion.
func TestF6Selection_QueryHasNoCreatedAtOrdering(t *testing.T) {
	src, err := os.ReadFile("selection_service.go")
	require.NoError(t, err)
	code := string(src)

	fn := strings.Index(code, "func (s *DeliveryHandoffService) listCandidateContracts")
	require.NotEqual(t, -1, fn, "listCandidateContracts not found")

	queryOpen := strings.Index(code[fn:], "tx.Query(ctx, `")
	require.NotEqual(t, -1, queryOpen, "candidate query not found")
	queryStart := fn + queryOpen + len("tx.Query(ctx, `")

	queryEnd := strings.Index(code[queryStart:], "`")
	require.NotEqual(t, -1, queryEnd, "candidate query terminator not found")
	query := code[queryStart : queryStart+queryEnd]

	require.NotContains(t, query, "ORDER BY created_at",
		"candidate selection must not be permanently age-ordered")
	require.Contains(t, query, "ORDER BY random()",
		"candidate selection must randomize the eligible sample")
}

// TestF6Selection_NeverSelectsIneligibleContracts proves the fairness change
// does not bypass allocation or operability eligibility.
func TestF6Selection_NeverSelectsIneligibleContracts(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)

	eligible := make([]*entity.Contract, 0, 3)
	for i := 0; i < 3; i++ {
		seller := h.newSeller(t, 100_000)
		eligible = append(eligible, createSelectionContract(t, h, seller, uuid.New()))
	}

	// Inoperable: permanently sold target.
	inoperableTarget := uuid.New()
	inoperable := createSelectionContract(t, h, h.newSeller(t, 100_000), inoperableTarget)

	// Unfunded: active but zero allocation balance.
	unfunded := createSelectionContract(t, h, h.newSeller(t, 100_000), uuid.New())
	_, err := h.tdb.Pool().Exec(context.Background(), `
		UPDATE financial_accounts SET balance = 0
		WHERE account_type = $1 AND holder_id = $2
	`, finance.AccountPromotionAllocation, unfunded.ID)
	require.NoError(t, err)

	handoff := newSelectionHandoff(h, &selectionOperability{
		inoperable: map[uuid.UUID]string{inoperableTarget: "for_sale_sold"},
	})

	seen := map[uuid.UUID]int{}
	// 5 active contracts, pool 3, only 2 ineligible, so at least one eligible
	// contract is always in the sample and one candidate is always returned.
	for i := 0; i < 200; i++ {
		got, err := handoff.SelectForDelivery(context.Background(), 1)
		require.NoError(t, err)
		require.Len(t, got, 1)
		seen[got[0].ContractID]++
	}

	require.Zero(t, seen[inoperable.ID], "inoperable target must never be selected")
	require.Zero(t, seen[unfunded.ID], "zero-allocation contract must never be selected")
	for _, c := range eligible {
		require.Greater(t, seen[c.ID], 0, "eligible contract must be selectable")
	}
}

// TestF6Selection_TicketBindsCandidateAndQualifiesOnce ties selection to the
// canonical ticket/qualification boundary: the issued ticket is bound to the
// selected contract/target/viewer, self-delivery is rejected, and one ticket
// yields at most one Qualified Impression.
func TestF6Selection_TicketBindsCandidateAndQualifiesOnce(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 100_000)
	target := h.newTarget(t, seller)

	c, err := h.createApprovedContract(t, application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: target}},
		BudgetRupiah: 30_000, DurationDays: 3, Nationwide: true,
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, c.Status)

	handoff := newSelectionChainHandoff(h, &selectionOperability{})
	got, err := handoff.SelectForDelivery(context.Background(), 1)
	require.NoError(t, err)
	require.Len(t, got, 1)
	candidate := got[0]
	require.Equal(t, c.ID, candidate.ContractID)
	require.Equal(t, target, candidate.TargetID)
	require.Equal(t, "for_sale", candidate.TargetType)

	// Seller self-delivery is rejected at issuance.
	_, err = h.deliver.IssueTicket(context.Background(), deliveryApp.IssueTicketInput{
		ContractID: candidate.ContractID,
		TargetType: promoentity.TargetType(candidate.TargetType),
		TargetID:   candidate.TargetID,
		ViewerID:   seller,
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, deliveryApp.ErrTicketSelfDelivery)

	viewer := h.newViewer(t)
	ticket, err := h.deliver.IssueTicket(context.Background(), deliveryApp.IssueTicketInput{
		ContractID: candidate.ContractID,
		TargetType: promoentity.TargetType(candidate.TargetType),
		TargetID:   candidate.TargetID,
		ViewerID:   viewer,
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.NoError(t, err)
	require.Equal(t, candidate.ContractID, ticket.ContractID)
	require.Equal(t, candidate.TargetID, ticket.TargetID)
	require.Equal(t, viewer, ticket.ViewerID)

	qi, err := h.recordQVI(t, ticket.ID, viewer)
	require.NoError(t, err)
	require.Equal(t, ticket.ID, qi.TicketID)
	require.Equal(t, candidate.ContractID, qi.ContractID)
	require.Equal(t, int64(1), qi.SequenceN)

	// A second qualification of the same ticket is idempotent and never
	// produces another QI.
	dup, err := h.recordQVI(t, ticket.ID, viewer)
	require.NoError(t, err)
	require.Equal(t, qi.ID, dup.ID)

	var qiCount int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM promotion_qualified_impressions WHERE contract_id = $1`, c.ID).Scan(&qiCount))
	require.Equal(t, 1, qiCount)
}
