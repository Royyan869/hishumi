package entity

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/money"
)

func TestVisibilityRecipientInvariant(t *testing.T) {
	buyer := uuid.New()
	require.NoError(t, ForSaleVisibilityPrivate.ValidateRecipient(&buyer))
	require.NoError(t, ForSaleVisibilityPublic.ValidateRecipient(nil))
	require.Error(t, ForSaleVisibilityPrivate.ValidateRecipient(nil))
	require.Error(t, ForSaleVisibilityPublic.ValidateRecipient(&buyer))
	require.Error(t, ForSaleVisibility("listed").ValidateRecipient(nil))

	id := uuid.New()
	publishedAt := time.Now().Add(-time.Hour)
	listing := &ForSale{
		ID: id, Visibility: ForSaleVisibilityPrivate, RecipientBuyerID: &buyer,
		Status: ForSaleStatusActive, QuantityAvailable: 7, InventoryModel: InventoryModelInventory,
		PricePerUnit: money.New(12345), LifecycleSequence: 3,
		PublishedAt: func() *time.Time { value := publishedAt.Add(-time.Minute); return &value }(), SoldAt: nil, WithdrawnAt: nil,
	}
	before := *listing
	require.NoError(t, listing.Publish())
	require.Equal(t, id, listing.ID)
	require.Equal(t, ForSaleVisibilityPublic, listing.Visibility)
	require.Nil(t, listing.RecipientBuyerID)
	require.Equal(t, before.Status, listing.Status)
	require.Equal(t, before.QuantityAvailable, listing.QuantityAvailable)
	require.Equal(t, before.InventoryModel, listing.InventoryModel)
	require.Equal(t, before.PricePerUnit, listing.PricePerUnit)
	require.Equal(t, before.LifecycleSequence, listing.LifecycleSequence)
	require.Equal(t, before.PublishedAt, listing.PublishedAt)

	require.Error(t, listing.Publish())
	public := &ForSale{Visibility: ForSaleVisibilityPublic}
	require.Error(t, public.Publish())
}

func TestVisibilityIsIndependentFromLifecycle(t *testing.T) {
	statuses := []ForSaleStatus{ForSaleStatusActive, ForSaleStatusSold, ForSaleStatusWithdrawn}
	for _, status := range statuses {
		for _, visibility := range []ForSaleVisibility{ForSaleVisibilityPublic, ForSaleVisibilityPrivate} {
			t.Run(string(status)+"/"+string(visibility), func(t *testing.T) {
				var recipient *uuid.UUID
				if visibility == ForSaleVisibilityPrivate {
					buyer := uuid.New()
					recipient = &buyer
				}
				require.NoError(t, visibility.ValidateRecipient(recipient))
				listing := &ForSale{Status: status, Visibility: visibility, RecipientBuyerID: recipient}
				require.Equal(t, status, listing.Status)
				require.Equal(t, visibility, listing.Visibility)
				require.Equal(t, recipient, listing.RecipientBuyerID)
			})
		}
	}
}

func TestPublishRejectsPrivateListingWithoutRecipient(t *testing.T) {
	listing := &ForSale{Visibility: ForSaleVisibilityPrivate}
	require.ErrorIs(t, listing.Publish(), ErrForSalePublishConflict)
	require.Equal(t, ForSaleVisibilityPrivate, listing.Visibility)
	require.Nil(t, listing.RecipientBuyerID)
}
