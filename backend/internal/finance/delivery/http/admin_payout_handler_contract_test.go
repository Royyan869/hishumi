package http

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	withdrawrepo "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
)

// Admin payout list and detail both project through withdrawalToDetail, so the
// destination account number must be masked at this single DTO boundary.
func TestWithdrawalToDetail_MasksAccountNumberSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want string
	}{
		{name: "long account", raw: "1234567890", want: "******7890"},
		{name: "four digits fully masked", raw: "1234", want: "****"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &withdrawrepo.Withdrawal{
				ID:                    uuid.New(),
				SellerID:              uuid.New(),
				Amount:                125000,
				FeeAmount:             5000,
				Status:                withdrawrepo.WithdrawalStatusRequested,
				AccountNumberSnapshot: tc.raw,
				CreatedAt:             time.Unix(1710000000, 0).Unix(),
				UpdatedAt:             time.Unix(1710003600, 0).Unix(),
			}

			detail := (&AdminPayoutHandler{}).withdrawalToDetail(w)
			wire, err := json.Marshal(detail)
			if err != nil {
				t.Fatalf("marshal detail: %v", err)
			}
			payload := string(wire)
			if !strings.Contains(payload, `"account_number_snapshot":"`+tc.want+`"`) {
				t.Fatalf("payload missing masked snapshot %q: %s", tc.want, payload)
			}
			if strings.Contains(payload, tc.raw) {
				t.Fatalf("admin withdrawal JSON leaked full account number %q: %s", tc.raw, payload)
			}
		})
	}
}

func TestWithdrawalToDetail_MapsSellerIdentity(t *testing.T) {
	w := &withdrawrepo.Withdrawal{
		ID:             uuid.New(),
		SellerID:       uuid.New(),
		SellerUsername: "yayan",
		SellerFarmName: "Farm Koi Nusantara",
		Amount:         125000,
		Status:         withdrawrepo.WithdrawalStatusRequested,
		CreatedAt:      time.Unix(1710000000, 0).Unix(),
		UpdatedAt:      time.Unix(1710003600, 0).Unix(),
	}

	detail := (&AdminPayoutHandler{}).withdrawalToDetail(w)

	if detail.SellerUsername == nil || *detail.SellerUsername != "yayan" {
		t.Fatalf("seller_username = %v, want yayan", detail.SellerUsername)
	}
	if detail.SellerFarmName == nil || *detail.SellerFarmName != "Farm Koi Nusantara" {
		t.Fatalf("seller_farm_name = %v, want Farm Koi Nusantara", detail.SellerFarmName)
	}

	wire, err := json.Marshal(detail)
	if err != nil {
		t.Fatalf("marshal detail: %v", err)
	}
	if !strings.Contains(string(wire), `"seller_username":"yayan"`) {
		t.Fatalf("json payload missing seller_username: %s", string(wire))
	}
	if !strings.Contains(string(wire), `"seller_farm_name":"Farm Koi Nusantara"`) {
		t.Fatalf("json payload missing seller_farm_name: %s", string(wire))
	}
}

// Avatar contract: withdrawalToDetail emits the seller's personal avatar as
// canonical `seller_avatar`, browser-ready through mediaresolve. Empty or
// unresolvable references omit the field — a raw storage key is never
// leaked. The store image is never a substitute (the Withdrawal row carries
// no store image at all).
func TestWithdrawalToDetail_MapsSellerAvatar(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})

	w := &withdrawrepo.Withdrawal{
		ID:                  uuid.New(),
		SellerID:            uuid.New(),
		SellerAvatar:        "images/avatars/s1/1699999999999.jpg",
		SellerAccountStatus: "active",
		SellerDeleted:       false,
		CreatedAt:           time.Unix(1710000000, 0).Unix(),
		UpdatedAt:           time.Unix(1710003600, 0).Unix(),
	}
	detail := (&AdminPayoutHandler{}).withdrawalToDetail(w)
	if detail.SellerAvatar == nil || *detail.SellerAvatar != "https://cdn.example.test/images/avatars/s1/1699999999999.jpg" {
		t.Fatalf("seller_avatar must resolve through CDN, got %v", detail.SellerAvatar)
	}
	wire, err := json.Marshal(detail)
	if err != nil {
		t.Fatalf("marshal detail: %v", err)
	}
	if !strings.Contains(string(wire), `"seller_avatar":"https://cdn.example.test/images/avatars/s1/1699999999999.jpg"`) {
		t.Fatalf("json payload missing canonical seller_avatar: %s", string(wire))
	}
	if strings.Contains(string(wire), "photo_url") || strings.Contains(string(wire), "store_image") {
		t.Fatalf("non-canonical image fields must not appear: %s", string(wire))
	}

	// Empty -> omitted.
	w.SellerAvatar = ""
	if got := (&AdminPayoutHandler{}).withdrawalToDetail(w); got.SellerAvatar != nil {
		t.Fatalf("empty seller_avatar must omit field, got %q", *got.SellerAvatar)
	}

	// Unresolvable -> omitted, never a raw key.
	w.SellerAvatar = "images/../../secret"
	if got := (&AdminPayoutHandler{}).withdrawalToDetail(w); got.SellerAvatar != nil {
		t.Fatalf("unresolvable seller_avatar must omit field, got %q", *got.SellerAvatar)
	}
}

// Privacy matrix (Phase 2D.3D.1B): only active AND not deleted sellers emit
// an avatar. Suspended, banned, deleted, and unknown-status sellers omit the
// field while username/farm name keep their previous behavior. List, stuck,
// and detail share withdrawalToDetail, hence one consistent gate.
func TestWithdrawalToDetail_AvatarRedactedBySellerLifecycle(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})
	raw := "images/avatars/s1/1699999999999.jpg"

	for _, tc := range []struct {
		name    string
		status  string
		deleted bool
		want    bool
	}{
		{name: "active not deleted emits", status: "active", deleted: false, want: true},
		{name: "suspended redacted", status: "suspended", deleted: false, want: false},
		{name: "banned redacted", status: "banned", deleted: false, want: false},
		{name: "active but deleted redacted", status: "active", deleted: true, want: false},
		{name: "unknown status fails closed", status: "", deleted: false, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &withdrawrepo.Withdrawal{
				ID:                  uuid.New(),
				SellerID:            uuid.New(),
				SellerUsername:      "yayan",
				SellerFarmName:      "Farm Koi Nusantara",
				SellerAvatar:        raw,
				SellerAccountStatus: tc.status,
				SellerDeleted:       tc.deleted,
			}
			got := (&AdminPayoutHandler{}).withdrawalToDetail(w)
			if tc.want && got.SellerAvatar == nil {
				t.Fatalf("status %q deleted=%v must emit avatar", tc.status, tc.deleted)
			}
			if !tc.want && got.SellerAvatar != nil {
				t.Fatalf("status %q deleted=%v must redact avatar, got %q", tc.status, tc.deleted, *got.SellerAvatar)
			}
			if got.SellerUsername == nil || *got.SellerUsername != "yayan" {
				t.Fatalf("seller_username must keep previous behavior, got %v", got.SellerUsername)
			}
			if got.SellerFarmName == nil || *got.SellerFarmName != "Farm Koi Nusantara" {
				t.Fatalf("seller_farm_name must keep previous behavior, got %v", got.SellerFarmName)
			}
		})
	}
}
