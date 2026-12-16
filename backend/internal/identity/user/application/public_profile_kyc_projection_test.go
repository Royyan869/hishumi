package application

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	sellerEntity "github.com/hishumi/backend/internal/commerce/seller/entity"
	subscriptionEntity "github.com/hishumi/backend/internal/commerce/subscription/entity"
	userEntity "github.com/hishumi/backend/internal/identity/user/domain/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// kycProjectionDB is a DB-free transaction seam whose KYC read returns the
// supplied canonical rows. Every other read behaves like fakeDB (no rows).
type kycProjectionDB struct {
	approved map[uuid.UUID]bool
}

func (d *kycProjectionDB) WithTx(_ context.Context, fn func(tx db.Tx) error) error {
	return fn(&kycProjectionTx{approved: d.approved})
}

func (d *kycProjectionDB) Pool() *pgxpool.Pool { return nil }

type kycProjectionTx struct {
	fakeTx
	approved map[uuid.UUID]bool
}

func (t *kycProjectionTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if !strings.Contains(sql, "user_verifications") {
		return &emptyRows{}, nil
	}
	rows := &kycProjectionRows{}
	for id, ok := range t.approved {
		if ok {
			rows.ids = append(rows.ids, id)
			rows.statuses = append(rows.statuses, "approved")
		}
	}
	return rows, nil
}

type kycProjectionRows struct {
	emptyRows
	ids      []uuid.UUID
	statuses []string
	idx      int
}

func (r *kycProjectionRows) Next() bool {
	if r.idx >= len(r.ids) {
		return false
	}
	r.idx++
	return true
}

func (r *kycProjectionRows) Scan(dest ...any) error {
	if r.idx == 0 || r.idx > len(r.ids) || len(dest) != 2 {
		return pgx.ErrNoRows
	}
	i := r.idx - 1
	*(dest[0].(*uuid.UUID)) = r.ids[i]
	*(dest[1].(*string)) = r.statuses[i]
	return nil
}

func (r *kycProjectionRows) CommandTag() pgconn.CommandTag { return pgconn.CommandTag{} }

func TestGetPublicProfile_ProjectsCanonicalKYCOnly(t *testing.T) {
	userID := uuid.New()
	svc := NewUserProfileService(
		&profileMediaUserRepo{publicInfo: &userEntity.UserPublicInfo{
			UserID:        userID,
			Username:      "alice",
			AccountStatus: "active",
			// Legacy boolean flags were removed (Batch 2): they cannot
			// exist, so they cannot influence the public KYC boolean.
			IsEmailVerified: true,
		}},
		&profileMediaSellerRepo{profile: nil},
		&profileMediaSubRepo{sub: nil},
		nil,
		&fakeFirebase{},
		&kycProjectionDB{approved: map[uuid.UUID]bool{userID: true}},
	)

	resp, err := svc.GetPublicProfile(context.Background(), userID, false)
	if err != nil {
		t.Fatalf("GetPublicProfile error: %v", err)
	}
	if !resp.IsKYCVerified {
		t.Fatal("approved canonical KYC must project is_kyc_verified=true")
	}
	if resp.Identity == nil || !resp.Identity.IsKYCVerified {
		t.Fatal("public identity card must agree with the top-level KYC boolean")
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	body := string(raw)
	if !strings.Contains(body, `"is_kyc_verified":true`) {
		t.Fatalf("wire payload must contain is_kyc_verified=true: %s", body)
	}
	for _, forbidden := range []string{
		"is_id_verified",
		"is_farm_verified",
		"is_email_verified",
		"national_id",
		"nik",
		"fingerprint",
		"nonce",
		"ciphertext",
		"rejection",
		"reviewed_by",
		"storage_key",
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("public profile leaked private KYC field %q: %s", forbidden, body)
		}
	}
}

func TestGetPublicProfile_NonApprovedOrMissingKYCFailsClosed(t *testing.T) {
	userID := uuid.New()
	svc := NewUserProfileService(
		&profileMediaUserRepo{publicInfo: &userEntity.UserPublicInfo{
			UserID:          userID,
			Username:        "alice",
			AccountStatus:   "active",
			IsEmailVerified: true,
		}},
		&profileMediaSellerRepo{profile: nil},
		&profileMediaSubRepo{sub: nil},
		nil,
		&fakeFirebase{},
		&kycProjectionDB{approved: map[uuid.UUID]bool{}}, // no approved row
	)

	resp, err := svc.GetPublicProfile(context.Background(), userID, false)
	if err != nil {
		t.Fatalf("GetPublicProfile error: %v", err)
	}
	if resp.IsKYCVerified {
		t.Fatal("missing canonical row must not fabricate KYC=true")
	}
	if resp.Identity == nil || resp.Identity.IsKYCVerified {
		t.Fatal("public identity card must also be false")
	}
}

// Buyer and seller share exactly one KYC rule: ownership of the same user
// verification row. Seller state must not change the boolean.
func TestGetPublicProfile_BuyerAndSellerAgreeOnKYC(t *testing.T) {
	userID := uuid.New()
	info := &userEntity.UserPublicInfo{
		UserID:        userID,
		Username:      "same-user",
		AccountStatus: "active",
	}

	buyerSvc := NewUserProfileService(
		&profileMediaUserRepo{publicInfo: info},
		&profileMediaSellerRepo{profile: nil},
		&profileMediaSubRepo{sub: nil},
		nil,
		&fakeFirebase{},
		&kycProjectionDB{approved: map[uuid.UUID]bool{userID: true}},
	)
	buyerResp, err := buyerSvc.GetPublicProfile(context.Background(), userID, false)
	if err != nil {
		t.Fatalf("buyer GetPublicProfile error: %v", err)
	}

	sellerSvc := NewUserProfileService(
		&profileMediaUserRepo{publicInfo: info},
		&profileMediaSellerRepo{profile: &sellerEntity.SellerProfile{
			ID:        uuid.New(),
			UserID:    userID,
			StoreName: "Same Store",
		}},
		&profileMediaSubRepo{sub: &subscriptionEntity.SellerSubscription{Status: subscriptionEntity.StatusActive}},
		nil,
		&fakeFirebase{},
		&kycProjectionDB{approved: map[uuid.UUID]bool{userID: true}},
	)
	sellerResp, err := sellerSvc.GetPublicProfile(context.Background(), userID, false)
	if err != nil {
		t.Fatalf("seller GetPublicProfile error: %v", err)
	}

	if buyerResp.IsSeller == sellerResp.IsSeller {
		t.Fatal("test setup must distinguish buyer from seller for this proof")
	}
	if buyerResp.IsKYCVerified != sellerResp.IsKYCVerified {
		t.Fatalf("buyer KYC=%v seller KYC=%v; one global rule required",
			buyerResp.IsKYCVerified, sellerResp.IsKYCVerified)
	}
	if !buyerResp.IsKYCVerified || !sellerResp.IsKYCVerified {
		t.Fatal("both buyer and seller must be KYC=true for the same approved row")
	}
}
