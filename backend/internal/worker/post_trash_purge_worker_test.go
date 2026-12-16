package worker

import (
	"testing"
	"time"

	"github.com/hishumi/backend/internal/social/post/entity"
)

func TestPostTrashPurgeWorker_DefaultConfig(t *testing.T) {
	cfg := DefaultPostTrashPurgeConfig()
	if cfg.PollInterval != DefaultPostTrashPurgeInterval {
		t.Fatalf("PollInterval = %v, want %v", cfg.PollInterval, DefaultPostTrashPurgeInterval)
	}
	if cfg.BatchSize != DefaultPostTrashPurgeBatchSize {
		t.Fatalf("BatchSize = %d, want %d", cfg.BatchSize, DefaultPostTrashPurgeBatchSize)
	}
}

func TestPostTrashPurgeWorker_ConfigDefaultsAndNilLog(t *testing.T) {
	w := NewPostTrashPurgeWorker(nil, nil, PostTrashPurgeConfig{})
	if w == nil {
		t.Fatal("NewPostTrashPurgeWorker() returned nil")
	}
	if w.log == nil {
		t.Fatal("nil logger must fall back to a no-op logger")
	}
	if w.cfg.PollInterval != DefaultPostTrashPurgeInterval {
		t.Fatalf("PollInterval = %v, want %v", w.cfg.PollInterval, DefaultPostTrashPurgeInterval)
	}
	if w.cfg.BatchSize != DefaultPostTrashPurgeBatchSize {
		t.Fatalf("BatchSize = %d, want %d", w.cfg.BatchSize, DefaultPostTrashPurgeBatchSize)
	}
	if w.repo == nil {
		t.Fatal("repository must be constructed")
	}
}

func TestPostTrashPurgeWorker_RetentionIsThirtyDays(t *testing.T) {
	if got, want := entity.TrashRetention, 30*24*time.Hour; got != want {
		t.Fatalf("TrashRetention = %v, want %v", got, want)
	}
}
