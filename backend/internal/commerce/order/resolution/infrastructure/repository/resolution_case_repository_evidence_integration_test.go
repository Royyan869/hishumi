//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func seedEvidenceFixture(t *testing.T, tdb *testdb.TestDB) (orderID, buyerID, sellerID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	orderID, buyerID, sellerID = uuid.New(), uuid.New(), uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email)
		VALUES ($1,$2,$3),($4,$5,$6)
	`, buyerID, buyerID.String(), buyerID.String()+"@evidence.test",
		sellerID, sellerID.String(), sellerID.String()+"@evidence.test")
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id,
			quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount, total_payable_amount,
			buyer_funded_base_amount, status, payment_expires_at,
			seller_store_name_snapshot, preparation_time_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone
		) VALUES (
			$1,$2,$3,'for_sale',$1,
			1,1000,1000,0,
			0,0,1000,
			1000,'shipped',NOW()+INTERVAL '1 hour',
			'Evidence Store','1_3_days',
			'Seller','081200000001','Buyer','081200000002'
		)
	`, orderID, buyerID, sellerID)
	require.NoError(t, err)
	return orderID, buyerID, sellerID
}

func TestResolutionCaseRepository_EvidenceNilPersistsAsEmptyArray(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	orderID, buyerID, sellerID := seedEvidenceFixture(t, tdb)

	c, err := entity.New(orderID, buyerID, sellerID, entity.ReasonItemDamaged, nil, nil, 1000, time.Now())
	require.NoError(t, err)
	require.NotNil(t, c.EvidenceURLs, "entity must normalize nil evidence")
	repo := NewResolutionCaseRepository()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return repo.Create(ctx, tx, c)
	}))

	var isNull bool
	var cardinality int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT evidence_urls IS NULL, COALESCE(cardinality(evidence_urls), 0) FROM resolution_cases WHERE id=$1`,
		c.ID).Scan(&isNull, &cardinality))
	assert.False(t, isNull, "no-evidence case must persist an empty array, not NULL")
	assert.Zero(t, cardinality)
}

func TestResolutionCaseRepository_EvidenceProvidedPersists(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	orderID, buyerID, sellerID := seedEvidenceFixture(t, tdb)

	evidence := []string{"https://cdn.example.test/a.jpg", "https://cdn.example.test/b.jpg"}
	c, err := entity.New(orderID, buyerID, sellerID, entity.ReasonItemDamaged, nil, evidence, 1000, time.Now())
	require.NoError(t, err)
	repo := NewResolutionCaseRepository()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return repo.Create(ctx, tx, c)
	}))

	var stored []string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT evidence_urls FROM resolution_cases WHERE id=$1`, c.ID).Scan(&stored))
	assert.Equal(t, evidence, stored)
}

func TestResolutionCaseRepository_SellerEvidenceNilUpdatePersistsAsEmptyArray(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	orderID, buyerID, sellerID := seedEvidenceFixture(t, tdb)

	c, err := entity.New(orderID, buyerID, sellerID, entity.ReasonItemDamaged, nil, nil, 1000, time.Now())
	require.NoError(t, err)
	repo := NewResolutionCaseRepository()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return repo.Create(ctx, tx, c)
	}))
	notes := "kemasan utuh saat serah terima kurir"
	require.NoError(t, c.SellerRespond(entity.SellerRejected, "", 0, &notes, nil, time.Now()))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return repo.Update(ctx, tx, c)
	}))

	var isNull bool
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT seller_evidence_urls IS NULL FROM resolution_cases WHERE id=$1`, c.ID).Scan(&isNull))
	assert.False(t, isNull, "seller evidence must persist as an empty array, not NULL")
}
