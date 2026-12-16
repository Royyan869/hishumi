package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/social/post/entity"
)

func TestPostRepository_CreateAndUpdatePersistLocationLabel(t *testing.T) {
	ctx := context.Background()
	repo := NewPostRepository()
	postID := uuid.New()
	authorID := uuid.New()
	caption := "phase 1"
	label := "Agung Koi"
	lat, lng := -6.914744, 107.609810
	now := time.Now().UTC()

	post := &entity.Post{
		ID:            postID,
		AuthorID:      authorID,
		Status:        entity.StatusActive,
		Caption:       &caption,
		LocationLabel: &label,
		Latitude:      &lat,
		Longitude:     &lng,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	createTx := &phase1RecordingTx{}
	if err := repo.Create(ctx, createTx, post); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len(createTx.execs) != 1 {
		t.Fatalf("expected one create exec, got %d", len(createTx.execs))
	}
	if !strings.Contains(createTx.execs[0].sql, "location_label") {
		t.Fatal("create SQL must include location_label")
	}
	// Create arg order: $1 id, $2 author, $3 status, $4 caption, $5 label,
	// $6 latitude, $7 longitude.
	createdLabel, ok := createTx.execs[0].args[4].(*string)
	if !ok || createdLabel == nil || *createdLabel != label {
		t.Fatalf("create must pass location_label, got %#v", createTx.execs[0].args[4])
	}
	createdLat, ok := createTx.execs[0].args[5].(*float64)
	if !ok || createdLat == nil || *createdLat != lat {
		t.Fatalf("create must pass latitude, got %#v", createTx.execs[0].args[5])
	}
	createdLng, ok := createTx.execs[0].args[6].(*float64)
	if !ok || createdLng == nil || *createdLng != lng {
		t.Fatalf("create must pass longitude, got %#v", createTx.execs[0].args[6])
	}

	updateTx := &phase1RecordingTx{}
	if err := repo.Update(ctx, updateTx, post); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if len(updateTx.execs) != 1 {
		t.Fatalf("expected one update exec, got %d", len(updateTx.execs))
	}
	if !strings.Contains(updateTx.execs[0].sql, "location_label = $3") {
		t.Fatal("update SQL must set location_label")
	}
	// Update arg order: $1 id, $2 caption, $3 label, $4 latitude, $5 longitude.
	updatedLabel, ok := updateTx.execs[0].args[2].(*string)
	if !ok || updatedLabel == nil || *updatedLabel != label {
		t.Fatalf("update must pass location_label, got %#v", updateTx.execs[0].args[2])
	}
	updatedLat, ok := updateTx.execs[0].args[3].(*float64)
	if !ok || updatedLat == nil || *updatedLat != lat {
		t.Fatalf("update must pass latitude, got %#v", updateTx.execs[0].args[3])
	}
}
