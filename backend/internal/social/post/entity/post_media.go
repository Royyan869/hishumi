package entity

import (
	"time"

	"github.com/google/uuid"
)

// MediaType represents the type of media attachment.
type MediaType string

const (
	MediaTypeImage MediaType = "image"
	MediaTypeVideo MediaType = "video"
)

// PostMedia represents a media attachment for content.
//
// DurationMs/Width/Height are client-provisional video metadata persisted at
// upload (NULL = unknown). The video worker canonicalizes them later; the
// wire emits whatever is stored, never derived guesses.
type PostMedia struct {
	ID       uuid.UUID
	PostID   uuid.UUID
	MediaURL string
	// ThumbnailURL is the PERSISTED display derivative (Lambda medium/poster)
	// once it is proven to exist. Nil means "no verified display derivative":
	// readers fall back to MediaURL for images and to '' for videos. Read paths
	// must never synthesize this value.
	ThumbnailURL *string
	MediaType    MediaType
	Position     int
	Blurhash     *string
	DurationMs   *int
	Width        *int
	Height       *int
	// Processing state: processing|ready|failed (see
	// internal/pkg/mediaref/media_status.go). Plain string to keep the
	// entity layer dependency-free; writers use mediaref constants.
	Status    string
	CreatedAt time.Time
}

// NewPostMedia creates a new media attachment.
//
// Status defaults to ready; writers override with processing for video
// (see mediaref.StatusForNewRow). The default keeps the DB vocabulary
// CHECK satisfied for image fast-paths that never touch status.
func NewPostMedia(postID uuid.UUID, mediaURL string, mediaType MediaType, position int) *PostMedia {
	return &PostMedia{
		ID:        uuid.New(),
		PostID:    postID,
		MediaURL:  mediaURL,
		MediaType: mediaType,
		Position:  position,
		Status:    "ready",
		CreatedAt: time.Now(),
	}
}
