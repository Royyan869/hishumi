package entity

import (
	"testing"
	"time"

	"github.com/google/uuid"
	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/stretchr/testify/require"
)

// TestApplySellerStoreSnapshot_FreezesName proves a new order captures the
// canonical store name at creation time.
func TestApplySellerStoreSnapshot_FreezesName(t *testing.T) {
	order := &Order{ID: uuid.New()}
	require.Equal(t, "", order.SellerStoreNameSnapshot)

	require.NoError(t, order.ApplySellerStoreSnapshot("Toko Koi Blitar"))
	require.Equal(t, "Toko Koi Blitar", order.SellerStoreNameSnapshot)
}

// TestApplySellerStoreSnapshot_RejectsEmpty proves fail-closed application:
// an empty or blank store name is rejected so an order without a frozen
// store name can never be constructed.
func TestApplySellerStoreSnapshot_RejectsEmpty(t *testing.T) {
	for _, name := range []string{"", "   ", "\t\n "} {
		order := &Order{ID: uuid.New()}
		require.Error(t, order.ApplySellerStoreSnapshot(name),
			"empty store name %q must be rejected", name)
		require.Equal(t, "", order.SellerStoreNameSnapshot,
			"rejected apply must leave the snapshot unset")
	}
}

// TestApplySenderContact_FreezesProfileContact proves the sender snapshot
// captures the seller profile identity and rejects empties.
func TestApplySenderContact_FreezesProfileContact(t *testing.T) {
	order := &Order{ID: uuid.New()}
	require.NoError(t, order.ApplySenderContact("selleruser", "081234567890"))
	require.Equal(t, "selleruser", order.SenderName)
	require.Equal(t, "081234567890", order.SenderPhone)

	require.Error(t, order.ApplySenderContact("", "081234567890"))
	require.Error(t, order.ApplySenderContact("selleruser", ""))
	require.Error(t, order.ApplySenderContact("  ", " "))
}

// TestApplyRecipientContact_FreezesPerOrderContact proves the recipient
// snapshot captures the explicit per-order contact, trims it, accepts the
// canonical phone formats, and rejects empties/invalid formats with the
// dedicated sentinels (no username/profile fallback exists at this boundary).
func TestApplyRecipientContact_FreezesPerOrderContact(t *testing.T) {
	order := &Order{ID: uuid.New()}
	require.NoError(t, order.ApplyRecipientContact("  BuyerOverride  ", " 0898-7654-3210 "))
	require.Equal(t, "BuyerOverride", order.RecipientName)
	require.Equal(t, "0898-7654-3210", order.RecipientPhone,
		"the accepted phone value is frozen exactly as received")

	require.ErrorIs(t, order.ApplyRecipientContact("", "089876543210"), ErrRecipientNameRequired)
	require.ErrorIs(t, order.ApplyRecipientContact("   ", "089876543210"), ErrRecipientNameRequired)
	require.ErrorIs(t, order.ApplyRecipientContact("BuyerOverride", ""), ErrRecipientPhoneRequired)
	require.ErrorIs(t, order.ApplyRecipientContact("BuyerOverride", "   "), ErrRecipientPhoneRequired)
	require.ErrorIs(t, order.ApplyRecipientContact("BuyerOverride", "0812"), ErrRecipientPhoneInvalid)
	require.ErrorIs(t, order.ApplyRecipientContact("BuyerOverride", "1234567890"), ErrRecipientPhoneInvalid)
	require.ErrorIs(t, order.ApplyRecipientContact("BuyerOverride", "0812abc6789"), ErrRecipientPhoneInvalid)
	require.NoError(t, order.ApplyRecipientContact("BuyerOverride", "+62 812 3456 7890"))
	require.Equal(t, "+62 812 3456 7890", order.RecipientPhone)
}

// TestOrderSnapshots_IndependentOfSourceRows proves the order's frozen data
// is a value copy: mutating the source address after Apply* leaves the
// order untouched. Contacts are plain string copies by construction —
// renaming the store or editing profiles afterwards cannot reach the order
// because no live reference is kept.
func TestOrderSnapshots_IndependentOfSourceRows(t *testing.T) {
	order := &Order{
		ID:        uuid.New(),
		BuyerID:   uuid.New(),
		SellerID:  uuid.New(),
		Status:    StatusPending,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	addrSnap := addressentity.AddressSnapshot{
		StreetAddress: "Jl. Mawar No. 1",
		PostalCode:    "40135",
		Notes:         "Titip satpam",
	}

	// Simulate what the creation service does: apply value snapshots.
	order.ApplyAddressSnapshot(addrSnap)
	require.NoError(t, order.ApplySellerStoreSnapshot("Toko Awal"))
	require.NoError(t, order.ApplySenderContact("selleruser", "081234567890"))
	recipientName := "Budi"
	recipientPhone := "081234567891"
	require.NoError(t, order.ApplyRecipientContact(recipientName, recipientPhone))

	// Mutate the sources after freezing (profile contact edits, address edits).
	recipientName = "Diubah Setelah Order"
	recipientPhone = "089999999999"
	addrSnap.Notes = "Diubah setelah order"
	addrSnap.StreetAddress = "Jl. Lain No. 9"

	require.Equal(t, "Titip satpam", order.AddressSnapshot.Notes)
	require.Equal(t, "Jl. Mawar No. 1", order.AddressSnapshot.StreetAddress)
	require.Equal(t, "Toko Awal", order.SellerStoreNameSnapshot)
	require.Equal(t, "selleruser", order.SenderName)
	require.Equal(t, "Budi", order.RecipientName,
		"a later profile-name change must not rewrite the frozen snapshot")
	require.Equal(t, "081234567891", order.RecipientPhone,
		"a later profile-phone change must not rewrite the frozen snapshot")
}
