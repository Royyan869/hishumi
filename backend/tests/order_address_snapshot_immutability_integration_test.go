//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/testdb"
)

// ORDER SNAPSHOT IMMUTABILITY (DB-level proof)
//
// The order's buyer destination and seller origin are frozen JSONB snapshots,
// not live projections of the address book. Changing, mutating or switching
// the primary address must never rewrite an existing order.
//
// This test lives in the package that compiles independently of the legacy
// order-test fixtures; it exercises the real schema from testdb.

const snapshotImmutabilityAddressJSON = `{
  "province_id": "11",
  "province_name": "DKI Jakarta",
  "city_id": "1101",
  "city_name": "Jakarta Selatan",
  "district_id": "1101010",
  "district_name": "Tebet",
  "village_id": "1101010001",
  "village_name": "Tebet Barat",
  "street_address": "Jl. Mawar No. 1",
  "postal_code": "12810"
}`

func snapshotImmutabilityUser(t *testing.T, ctx context.Context, tdb *testdb.TestDB, label string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), NOW())
	`, id, "snapshot-"+label+"-"+id.String()[:8], "snapshot-"+label+"-"+id.String()[:8]+"@example.test")
	require.NoError(t, err)
	return id
}

func snapshotImmutabilityOrder(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	buyerID, sellerID uuid.UUID,
) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id,
			quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount,
			status,
			shipping_option_name, shipping_transport_type, shipping_source, shipping_quote_id,
			address_snapshot, order_number,
			buyer_funded_base_amount, service_fee_amount, total_payable_amount,
			created_at, updated_at,
			seller_store_name_snapshot,
			sender_name, sender_phone,
			recipient_name, recipient_phone
		) VALUES (
			$1, $2, $3, 'for_sale', $4,
			1, 85000, 85000, 10000,
			5, 5000,
			'paid'::order_status_enum,
			'JNE Reguler', 'truck', 'for_sale', NULL,
			$5::jsonb, $6,
			95000, 0, 95000,
			NOW(), NOW(),
			'Parity Store',
			'selleruser', '081234567890',
			'budi', '081234567890'
		)
	`, id, buyerID, sellerID, uuid.New(), snapshotImmutabilityAddressJSON, "SNAPSHOT-IMMUTABLE")
	require.NoError(t, err)

	// The seller origin is frozen by the real creation path; this fixture sets
	// the same shape so both columns can be asserted.
	_, err = tdb.Pool().Exec(ctx, `
		UPDATE orders SET shipping_origin_snapshot = $2::jsonb WHERE id = $1
	`, id, snapshotImmutabilityAddressJSON)
	require.NoError(t, err)

	return id
}

func TestOrderSnapshotsSurviveAddressBookMutation(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := snapshotImmutabilityUser(t, ctx, tdb, "buyer")
	sellerID := snapshotImmutabilityUser(t, ctx, tdb, "seller")
	orderID := snapshotImmutabilityOrder(t, ctx, tdb, buyerID, sellerID)

	readSnapshots := func() (string, string, string) {
		var street, city, originStreet string
		require.NoError(t, tdb.Pool().QueryRow(ctx, `
			SELECT
				address_snapshot->>'street_address',
				address_snapshot->>'city_name',
				shipping_origin_snapshot->>'street_address'
			FROM orders WHERE id = $1
		`, orderID).Scan(&street, &city, &originStreet))
		return street, city, originStreet
	}

	beforeStreet, beforeCity, beforeOrigin := readSnapshots()
	require.Equal(t, "Jl. Mawar No. 1", beforeStreet)
	require.Equal(t, "Jakarta Selatan", beforeCity)
	require.Equal(t, "Jl. Mawar No. 1", beforeOrigin)

	// Two active addresses with canonical master codes (seeded by testdb).
	primaryID := uuid.New()
	replacementID := uuid.New()
	insertAddress := func(id uuid.UUID, nickname string, isPrimary bool) {
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO addresses (
				id, user_id, nickname,
				province_id, province_name,
				city_id, city_name,
				district_id, district_name,
				village_id, village_name,
				street_address, postal_code,
				notes, is_primary, is_available_for_checkout,
				created_at, updated_at
			) VALUES (
				$1, $2, $3,
				'33', 'Jawa Tengah',
				'3301', 'Kabupaten Demak',
				'330101', 'Mranggen',
				'3301012001', 'Rowosari',
				'Jl. Alamat Baru', '59511',
				'', $4, true,
				NOW(), NOW()
			)
		`, id, buyerID, nickname, isPrimary)
		require.NoError(t, err)
	}
	insertAddress(primaryID, "A", true)
	insertAddress(replacementID, "B", false)

	_, err := tdb.Pool().Exec(ctx,
		`UPDATE addresses SET is_primary = false WHERE user_id = $1`, buyerID)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx,
		`UPDATE addresses SET is_primary = true WHERE id = $1`, replacementID)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		UPDATE addresses SET street_address = 'CHANGED', city_name = 'CHANGED'
		WHERE user_id = $1
	`, buyerID)
	require.NoError(t, err)

	afterStreet, afterCity, afterOrigin := readSnapshots()
	require.Equal(t, beforeStreet, afterStreet, "buyer destination snapshot must be immutable")
	require.Equal(t, beforeCity, afterCity, "buyer city snapshot must be immutable")
	require.Equal(t, beforeOrigin, afterOrigin, "seller origin snapshot must be immutable")
	require.NotEqual(t, "CHANGED", afterStreet)
}
