package entity

import "time"

// External Advertisement creative media limits (Owner-approved business truth).
//
// MB is interpreted as MiB (1024 * 1024 bytes), matching the upload contract
// used by the Flutter MediaUploadConfig (`bytes / (1024 * 1024)`).
const (
	CreativeImageMaxBytes int64 = 10 * 1024 * 1024
	CreativeVideoMaxBytes int64 = 100 * 1024 * 1024

	CreativeImageMinWidth  = 600
	CreativeImageMinHeight = 600

	CreativeVideoMaxDuration = 30 * time.Second
)
