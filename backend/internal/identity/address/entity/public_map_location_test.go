package entity

import (
	"testing"
)

func f(v float64) *float64 { return &v }

// POSITIVE: an address that opted in and carries a real pinpoint yields a
// shareable map location with the owner's own label.
func TestBuildPublicMapLocation_SharedWithCoordinates(t *testing.T) {
	addr := &Address{
		Nickname:            "Toko Koi",
		Latitude:            f(-6.914744),
		Longitude:           f(107.609810),
		IsMapLocationShared: true,
	}

	shared := BuildPublicMapLocation(addr)
	if shared == nil {
		t.Fatal("opted-in address with a pinpoint must be shareable")
	}
	if shared.Label != "Toko Koi" {
		t.Fatalf("label = %q, want owner label", shared.Label)
	}
	if shared.Latitude != -6.914744 || shared.Longitude != 107.609810 {
		t.Fatalf("coordinates = (%v,%v), want the stored pinpoint", shared.Latitude, shared.Longitude)
	}
}

// NEGATIVE — privacy root: a stored pinpoint WITHOUT opt-in must never be
// published. This is the rule that stops delivery coordinates leaking.
func TestBuildPublicMapLocation_NotSharedIsNil(t *testing.T) {
	addr := &Address{
		Nickname:            "Rumah",
		Latitude:            f(-6.2),
		Longitude:           f(106.8),
		IsMapLocationShared: false,
	}
	if shared := BuildPublicMapLocation(addr); shared != nil {
		t.Fatalf("coordinates without explicit opt-in must not be shared, got %#v", shared)
	}
}

// NEGATIVE: opting in without coordinates is not publishable.
func TestBuildPublicMapLocation_SharedWithoutCoordinatesIsNil(t *testing.T) {
	addr := &Address{Nickname: "Kantor", IsMapLocationShared: true}
	if shared := BuildPublicMapLocation(addr); shared != nil {
		t.Fatalf("shared flag with no pinpoint must yield nil, got %#v", shared)
	}
}

func TestBuildPublicMapLocation_NilAddress(t *testing.T) {
	if shared := BuildPublicMapLocation(nil); shared != nil {
		t.Fatal("nil address must yield nil")
	}
}

// The origin line stays TEXT-only: sharing a map location must not turn the
// public origin into coordinates.
func TestBuildPublicOriginSummary_NeverCoordinates(t *testing.T) {
	addr := &Address{
		CityName:            "Bandung",
		ProvinceName:        "Jawa Barat",
		Latitude:            f(-6.914744),
		Longitude:           f(107.609810),
		IsMapLocationShared: true,
	}
	if got := BuildPublicOriginSummary(addr); got != "Bandung, Jawa Barat" {
		t.Fatalf("origin summary = %q, want text-only city, province", got)
	}
}
