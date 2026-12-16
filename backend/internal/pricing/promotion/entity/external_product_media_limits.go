package entity

import "time"

// External Product creative media limits (Owner-approved business truth).
//
// MB is interpreted as MiB (1024 * 1024 bytes), matching the upload contract
// used by the Flutter MediaUploadConfig (`bytes / (1024 * 1024)`).
const (
	ExternalProductImageMaxBytes int64 = 10 * 1024 * 1024
	ExternalProductVideoMaxBytes int64 = 100 * 1024 * 1024

	ExternalProductImageMinWidth  = 600
	ExternalProductImageMinHeight = 600

	ExternalProductVideoMaxDuration = 30 * time.Second
)
