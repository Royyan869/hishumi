package http

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/social/post/entity"
)

func f64(v float64) *float64 { return &v }

func str(s string) *string { return &s }

// POSITIVE: a post that names a place and attaches a pin emits BOTH — the
// label as display authority and the pin so a viewer can open the place.
func TestPostResponse_PlaceEmitsLabelAndPin(t *testing.T) {
	now := time.Now().UTC()
	post := &entity.Post{
		ID:            uuid.New(),
		AuthorID:      uuid.New(),
		Status:        entity.StatusActive,
		Visibility:    entity.VisibilityPublic,
		Caption:       str("Wah, saya lagi berkunjung ke tempat teman."),
		LocationLabel: str("Agung Koi"),
		Latitude:      f64(-6.914744),
		Longitude:     f64(107.609810),
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	resp := ToPostResponse(post, nil)
	if resp.Location == nil {
		t.Fatal("post carrying a place must emit location")
	}
	if resp.Location.Label != "Agung Koi" {
		t.Fatalf("label = %q, want the author's own place name", resp.Location.Label)
	}
	if resp.Location.Latitude == nil || resp.Location.Longitude == nil {
		t.Fatal("attached pin must survive to the response")
	}
	if *resp.Location.Latitude != -6.914744 || *resp.Location.Longitude != 107.609810 {
		t.Fatalf("pin = (%v,%v), want stored coordinates", *resp.Location.Latitude, *resp.Location.Longitude)
	}

	raw, err := json.Marshal(resp.Location)
	if err != nil {
		t.Fatalf("marshal location: %v", err)
	}
	// NEGATIVE: the purged duplicate text channel must never reach the wire.
	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal location: %v", err)
	}
	if _, ok := decoded["city"]; ok {
		t.Fatal("location must not carry city")
	}
	if _, ok := decoded["province"]; ok {
		t.Fatal("location must not carry province")
	}
}

// A post that names a place WITHOUT a pin is valid: label only, no coordinates.
func TestPostResponse_LabelOnlyHasNoPin(t *testing.T) {
	now := time.Now().UTC()
	post := &entity.Post{
		ID:            uuid.New(),
		AuthorID:      uuid.New(),
		Status:        entity.StatusActive,
		Visibility:    entity.VisibilityPublic,
		Caption:       str("caption"),
		LocationLabel: str("Agung Koi"),
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	resp := ToPostResponse(post, nil)
	if resp.Location == nil {
		t.Fatal("a named place must emit location")
	}
	if resp.Location.Latitude != nil || resp.Location.Longitude != nil {
		t.Fatal("a label-only place must emit NO coordinates")
	}
}

// A post with no place emits no location at all.
func TestPostResponse_NoPlaceEmitsNoLocation(t *testing.T) {
	now := time.Now().UTC()
	post := &entity.Post{
		ID:         uuid.New(),
		AuthorID:   uuid.New(),
		Status:     entity.StatusActive,
		Visibility: entity.VisibilityPublic,
		Caption:    str("caption"),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if resp := ToPostResponse(post, nil); resp.Location != nil {
		t.Fatalf("post with no place must not emit location, got %#v", resp.Location)
	}
}
