package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "golang.org/x/image/webp"

	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/mediaupload"
	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/hishumi/backend/internal/pricing/promotion/entity"
)

// Media validation error codes exposed to API clients.
const (
	ErrCodeImageTooLarge           = "IMAGE_TOO_LARGE"
	ErrCodeImageDimensionsTooSmall = "IMAGE_DIMENSIONS_TOO_SMALL"
	ErrCodeImageInvalid            = "IMAGE_INVALID"
	ErrCodeVideoTooLarge           = "VIDEO_TOO_LARGE"
	ErrCodeVideoTooLong            = "VIDEO_TOO_LONG"
	ErrCodeVideoInvalid            = "VIDEO_INVALID"
	ErrCodeMediaStorageKeyInvalid  = "INVALID_STORAGE_KEY"

	// Retryable processing-state codes. They are distinct from the permanent
	// ExternalProductMediaValidationError codes above: the client must retry
	// attach later, not treat the media as invalid.
	ErrCodeMediaProcessingNotReady          = "MEDIA_PROCESSING_NOT_READY"
	ErrCodeMediaProcessingStatusUnavailable = "MEDIA_PROCESSING_STATUS_UNAVAILABLE"
)

// External Product video processing contract, written by the existing video
// Lambda in the SAME PutObject that writes the remuxed bytes. The marker is
// therefore an atomic signal that the body is the final remux, never a signal
// that can exist on the pre-remux body.
const (
	ExternalProductVideoProcessedMetadataKey   = "hishumi-processed"
	ExternalProductVideoProcessedMetadataValue = "faststart"
)

// ErrExternalProductMediaValidationUnavailable is returned when the validator
// is not wired. Validation is fail-closed: callers must not persist media when
// the authority is unavailable.
var ErrExternalProductMediaValidationUnavailable = errors.New("external product media validation unavailable")

// ExternalProductMediaValidationError is a typed, client-safe media validation
// failure. The raw parser/transport error is retained only as an internal
// cause and is never serialized.
type ExternalProductMediaValidationError struct {
	Code    string
	Message string
	cause   error
}

func (e *ExternalProductMediaValidationError) Error() string { return e.Message }
func (e *ExternalProductMediaValidationError) Unwrap() error { return e.cause }

// ExternalProductMediaProcessingError is a retryable pre-validation state.
// It means the object exists but the server cannot yet prove the video is a
// final, fully processed MP4. It is deliberately NOT an
// ExternalProductMediaValidationError: processing delay must never become a
// permanent invalid-media verdict.
type ExternalProductMediaProcessingError struct {
	Code    string
	Message string
	cause   error
}

func (e *ExternalProductMediaProcessingError) Error() string { return e.Message }
func (e *ExternalProductMediaProcessingError) Unwrap() error { return e.cause }

// ExternalProductMediaFacts are measured from the actual object.
type ExternalProductMediaFacts struct {
	ByteSize    int64
	Format      string
	Width       int
	Height      int
	Duration    time.Duration
	ValidatedAt time.Time
}

// ValidatedExternalProductMedia is the immutable result of validation. Only
// these server-owned facts are persisted; client URL/metadata are ignored.
type ValidatedExternalProductMedia struct {
	MediaType  entity.ExternalProductMediaType
	StorageKey string
	URL        string
	Metadata   json.RawMessage
}

// ExternalProductMediaObjectStore is the minimal object-inspection surface.
//
// Head is one authority for size, ETag and user metadata. ReadRange is used by
// image validation; ReadRangeIfMatch is used by video validation so every
// range read belongs to the exact ETag observed by the readiness HEAD. A
// concurrent server-side remux therefore fails the read instead of letting the
// backend validate a mixed pre/post-remux object.
type ExternalProductMediaObjectStore interface {
	Head(ctx context.Context, storageKey string) (MediaObjectHead, error)
	ReadRange(ctx context.Context, storageKey string, offset, length int64) ([]byte, error)
	ReadRangeIfMatch(ctx context.Context, storageKey, etag string, offset, length int64) ([]byte, error)
}

// MediaObjectHead is the S3 metadata authority used before reading object
// bytes. Metadata keys are lowercased user-metadata names without the
// `x-amz-meta-` prefix.
type MediaObjectHead struct {
	Size     int64
	ETag     string
	Metadata map[string]string
}

// Object-store error classes. They let the validator distinguish "not found"
// from a transient transport/status failure and from a concurrent object
// replacement, instead of collapsing every read failure into invalid media.
var (
	ErrMediaObjectNotFound    = errors.New("media object not found")
	ErrMediaObjectUnavailable = errors.New("media object unavailable")
	ErrMediaObjectChanged     = errors.New("media object changed during read")
)

// S3ExternalProductMediaObjectStore reads the private media bucket through
// short-lived presigned HEAD/GET URLs. No AWS credentials leave the process.
type S3ExternalProductMediaObjectStore struct {
	cfg    s3presign.Config
	client *http.Client
	ttl    time.Duration
}

func NewS3ExternalProductMediaObjectStore(cfg s3presign.Config) *S3ExternalProductMediaObjectStore {
	return &S3ExternalProductMediaObjectStore{
		cfg:    cfg,
		client: &http.Client{Timeout: 30 * time.Second},
		ttl:    5 * time.Minute,
	}
}

func (s *S3ExternalProductMediaObjectStore) Head(ctx context.Context, storageKey string) (MediaObjectHead, error) {
	url, err := s3presign.PresignHEAD(s.cfg, storageKey, s.ttl)
	if err != nil {
		return MediaObjectHead{}, fmt.Errorf("presign media HEAD: %w: %w", ErrMediaObjectUnavailable, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return MediaObjectHead{}, fmt.Errorf("build media HEAD request: %w: %w", ErrMediaObjectUnavailable, err)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return MediaObjectHead{}, fmt.Errorf("read media object metadata: %w: %w", ErrMediaObjectUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return MediaObjectHead{}, objectStoreStatusError("media object metadata", resp.StatusCode)
	}
	if resp.ContentLength < 0 {
		return MediaObjectHead{}, fmt.Errorf("media object size unavailable: %w", ErrMediaObjectUnavailable)
	}
	return MediaObjectHead{
		Size:     resp.ContentLength,
		ETag:     resp.Header.Get("ETag"),
		Metadata: mediaObjectMetadata(resp.Header),
	}, nil
}

func (s *S3ExternalProductMediaObjectStore) ReadRange(ctx context.Context, storageKey string, offset, length int64) ([]byte, error) {
	return s.readRange(ctx, storageKey, "", offset, length)
}

func (s *S3ExternalProductMediaObjectStore) ReadRangeIfMatch(
	ctx context.Context,
	storageKey, etag string,
	offset, length int64,
) ([]byte, error) {
	if etag == "" {
		return nil, fmt.Errorf("media object ETag unavailable: %w", ErrMediaObjectUnavailable)
	}
	return s.readRange(ctx, storageKey, etag, offset, length)
}

func (s *S3ExternalProductMediaObjectStore) readRange(
	ctx context.Context,
	storageKey, etag string,
	offset, length int64,
) ([]byte, error) {
	if offset < 0 || length <= 0 {
		return nil, fmt.Errorf("invalid media range")
	}
	url, err := s3presign.PresignGET(s.cfg, storageKey, s.ttl)
	if err != nil {
		return nil, fmt.Errorf("presign media GET: %w: %w", ErrMediaObjectUnavailable, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build media GET request: %w: %w", ErrMediaObjectUnavailable, err)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+length-1))
	if etag != "" {
		req.Header.Set("If-Match", etag)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("read media object: %w: %w", ErrMediaObjectUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return nil, objectStoreStatusError("media object range", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, length))
	if err != nil {
		return nil, fmt.Errorf("read media bytes: %w: %w", ErrMediaObjectUnavailable, err)
	}
	if int64(len(data)) != length {
		return nil, fmt.Errorf("media object range truncated: got %d want %d: %w",
			len(data), length, ErrMediaObjectUnavailable)
	}
	return data, nil
}

func objectStoreStatusError(operation string, status int) error {
	switch status {
	case http.StatusNotFound:
		return fmt.Errorf("%s: %w", operation, ErrMediaObjectNotFound)
	case http.StatusPreconditionFailed:
		return fmt.Errorf("%s: %w", operation, ErrMediaObjectChanged)
	default:
		return fmt.Errorf("%s status %d: %w", operation, status, ErrMediaObjectUnavailable)
	}
}

func mediaObjectMetadata(header http.Header) map[string]string {
	metadata := make(map[string]string)
	for name, values := range header {
		lower := strings.ToLower(name)
		if !strings.HasPrefix(lower, "x-amz-meta-") || len(values) == 0 {
			continue
		}
		metadata[strings.TrimPrefix(lower, "x-amz-meta-")] = values[0]
	}
	return metadata
}

// ExternalProductMediaValidator validates one actual S3 object before it can be
// attached to an External Product.
type ExternalProductMediaValidator struct {
	store          ExternalProductMediaObjectStore
	timeout        time.Duration
	maxImagePixels int64
}

func NewExternalProductMediaValidator(store ExternalProductMediaObjectStore) *ExternalProductMediaValidator {
	return &ExternalProductMediaValidator{
		store:          store,
		timeout:        30 * time.Second,
		maxImagePixels: 25_000_000,
	}
}

// Validate inspects the exact storage key the caller wants to attach.
func (v *ExternalProductMediaValidator) Validate(
	ctx context.Context,
	userID uuid.UUID,
	storageKey string,
	mediaType entity.ExternalProductMediaType,
) (*ValidatedExternalProductMedia, error) {
	if v == nil || v.store == nil {
		return nil, ErrExternalProductMediaValidationUnavailable
	}
	if err := mediaupload.ValidateOwnedExternalProductMediaKey(storageKey, userID, string(mediaType)); err != nil {
		return nil, &ExternalProductMediaValidationError{
			Code:    ErrCodeMediaStorageKeyInvalid,
			Message: "storage_key is not an owned commerce creative object",
			cause:   err,
		}
	}

	ctx, cancel := context.WithTimeout(ctx, v.timeout)
	defer cancel()

	var facts ExternalProductMediaFacts
	var err error
	switch mediaType {
	case entity.ExternalProductMediaTypeImage:
		facts, err = v.validateImage(ctx, storageKey)
	case entity.ExternalProductMediaTypeVideo:
		facts, err = v.validateVideo(ctx, storageKey)
	default:
		return nil, &ExternalProductMediaValidationError{
			Code:    ErrCodeMediaStorageKeyInvalid,
			Message: "invalid media type",
		}
	}
	if err != nil {
		return nil, err
	}
	facts.ValidatedAt = time.Now().UTC()

	metadata, err := json.Marshal(validatedMediaMetadata{
		Validated:  true,
		ByteSize:   facts.ByteSize,
		Format:     facts.Format,
		Width:      facts.Width,
		Height:     facts.Height,
		DurationMs: facts.Duration.Milliseconds(),
	})
	if err != nil {
		return nil, &ExternalProductMediaValidationError{
			Code:    ErrCodeMediaStorageKeyInvalid,
			Message: "failed to record media validation facts",
			cause:   err,
		}
	}

	readURL := storageKey
	if resolved, resolveErr := mediaresolve.ResolveMediaReadURL(storageKey); resolveErr == nil {
		readURL = resolved
	}

	return &ValidatedExternalProductMedia{
		MediaType:  mediaType,
		StorageKey: storageKey,
		URL:        readURL,
		Metadata:   metadata,
	}, nil
}

type validatedMediaMetadata struct {
	Validated  bool   `json:"validated"`
	ByteSize   int64  `json:"byte_size"`
	Format     string `json:"format,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
}

func (v *ExternalProductMediaValidator) validateImage(ctx context.Context, storageKey string) (ExternalProductMediaFacts, error) {
	head, err := v.store.Head(ctx, storageKey)
	if err != nil {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeImageInvalid, "image could not be read", err)
	}
	size := head.Size
	if size <= 0 {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeImageInvalid, "image is invalid", nil)
	}
	if size > entity.ExternalProductImageMaxBytes {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeImageTooLarge, "image must be 10 MB or smaller", nil)
	}
	data, err := v.store.ReadRange(ctx, storageKey, 0, size)
	if err != nil || int64(len(data)) != size {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeImageInvalid, "image could not be read", err)
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeImageInvalid, "image is invalid", err)
	}
	if cfg.Width < entity.ExternalProductImageMinWidth || cfg.Height < entity.ExternalProductImageMinHeight {
		return ExternalProductMediaFacts{}, mediaInvalid(
			ErrCodeImageDimensionsTooSmall,
			fmt.Sprintf("image must be at least %dx%d px", entity.ExternalProductImageMinWidth, entity.ExternalProductImageMinHeight),
			nil,
		)
	}
	if int64(cfg.Width)*int64(cfg.Height) > v.maxImagePixels {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeImageInvalid, "image dimensions exceed the safe processing limit", nil)
	}
	if _, decodedFormat, decodeErr := image.Decode(bytes.NewReader(data)); decodeErr != nil {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeImageInvalid, "image is invalid", decodeErr)
	} else if decodedFormat != format {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeImageInvalid, "image format is inconsistent", nil)
	}
	if !imageFormatMatchesKey(format, storageKey) {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeImageInvalid, "image content does not match its file extension", nil)
	}

	return ExternalProductMediaFacts{
		ByteSize: size,
		Format:   format,
		Width:    cfg.Width,
		Height:   cfg.Height,
	}, nil
}

func imageFormatMatchesKey(format, storageKey string) bool {
	ext := strings.ToLower(path.Ext(storageKey))
	switch format {
	case "jpeg":
		return ext == ".jpg" || ext == ".jpeg"
	case "png":
		return ext == ".png"
	case "gif":
		return ext == ".gif"
	case "webp":
		return ext == ".webp"
	default:
		return false
	}
}

func (v *ExternalProductMediaValidator) validateVideo(ctx context.Context, storageKey string) (ExternalProductMediaFacts, error) {
	head, err := v.store.Head(ctx, storageKey)
	if err != nil {
		if errors.Is(err, ErrMediaObjectUnavailable) || errors.Is(err, ErrMediaObjectChanged) {
			return ExternalProductMediaFacts{}, processingUnavailable("video processing status is unavailable", err)
		}
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeVideoInvalid, "video could not be read", err)
	}
	if err := requireProcessedVideo(head); err != nil {
		return ExternalProductMediaFacts{}, err
	}
	size := head.Size
	if size <= 0 {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeVideoInvalid, "video is invalid", nil)
	}
	if size > entity.ExternalProductVideoMaxBytes {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeVideoTooLarge, "video must be 100 MB or smaller", nil)
	}
	if head.ETag == "" {
		return ExternalProductMediaFacts{}, processingUnavailable("video processing identity is unavailable", nil)
	}
	duration, err := inspectMP4Duration(ctx, v.store, storageKey, size, head.ETag)
	if err != nil {
		if errors.Is(err, ErrMediaObjectUnavailable) ||
			errors.Is(err, ErrMediaObjectChanged) ||
			errors.Is(err, ErrMediaObjectNotFound) {
			return ExternalProductMediaFacts{}, processingUnavailable("video is still being finalized", err)
		}
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeVideoInvalid, "video is invalid", err)
	}
	if duration > entity.ExternalProductVideoMaxDuration {
		return ExternalProductMediaFacts{}, mediaInvalid(ErrCodeVideoTooLong, "video must be 30 seconds or shorter", nil)
	}
	return ExternalProductMediaFacts{
		ByteSize: size,
		Format:   "mp4",
		Duration: duration,
	}, nil
}

// requireProcessedVideo enforces the Lambda completion marker. The marker is
// written by the SAME PutObject that writes the remuxed bytes, so its presence
// proves the body is the final remux. The marker is necessary but NOT
// sufficient: the caller still reads and validates those bytes.
func requireProcessedVideo(head MediaObjectHead) error {
	value, ok := head.Metadata[ExternalProductVideoProcessedMetadataKey]
	if !ok {
		return processingNotReady("video is still being processed; retry shortly", nil)
	}
	if value != ExternalProductVideoProcessedMetadataValue {
		// Unknown marker: fail closed. This is not a permanent invalid-media
		// verdict because retrying after the processor settles is the safe
		// client behavior; attaching is never allowed.
		return processingUnavailable("video processing state is not recognized; retry shortly", nil)
	}
	return nil
}

func processingNotReady(message string, cause error) error {
	return &ExternalProductMediaProcessingError{
		Code:    ErrCodeMediaProcessingNotReady,
		Message: message,
		cause:   cause,
	}
}

func processingUnavailable(message string, cause error) error {
	return &ExternalProductMediaProcessingError{
		Code:    ErrCodeMediaProcessingStatusUnavailable,
		Message: message,
		cause:   cause,
	}
}

func mediaInvalid(code, message string, cause error) error {
	return &ExternalProductMediaValidationError{Code: code, Message: message, cause: cause}
}

// ----------------------------------------------------------------------------
// Minimal ISO-BMFF (MP4) inspection
// ----------------------------------------------------------------------------

const (
	maxMoovBytes       = 16 * 1024 * 1024
	maxTopLevelBoxes   = 1024
	maxNestedMoovBoxes = 100_000
	boxHeaderLen       = 8
)

// inspectMP4Duration walks top-level MP4 boxes via range reads and extracts
// the movie duration from moov/mvhd. It also requires a video track handler and
// media data, so an arbitrary file with a plausible header is not accepted.
// Every range read is bound to the ETag observed by the readiness HEAD, so a
// concurrent server-side remux cannot produce a mixed-version validation.
func inspectMP4Duration(
	ctx context.Context,
	store ExternalProductMediaObjectStore,
	storageKey string,
	objectSize int64,
	etag string,
) (time.Duration, error) {
	if objectSize < boxHeaderLen {
		return 0, fmt.Errorf("object too small for MP4 box header")
	}
	hasMoov, hasMdat, hasVideoTrack := false, false, false
	var movieDuration time.Duration
	boxCount := 0

	for offset := int64(0); offset < objectSize; {
		boxCount++
		if boxCount > maxTopLevelBoxes {
			return 0, fmt.Errorf("too many MP4 top-level boxes")
		}
		boxType, boxSize, headerLen, err := readBoxHeader(ctx, store, storageKey, etag, offset, objectSize)
		if err != nil {
			return 0, err
		}
		if boxType == "ftyp" && offset != 0 {
			return 0, fmt.Errorf("ftyp must be the first box")
		}
		if offset == 0 && boxType != "ftyp" {
			return 0, fmt.Errorf("missing MP4 ftyp box")
		}
		switch boxType {
		case "ftyp":
			if boxSize < 16 {
				return 0, fmt.Errorf("invalid ftyp box")
			}
		case "moov":
			if boxSize > maxMoovBytes {
				return 0, fmt.Errorf("moov box too large")
			}
			payload, err := store.ReadRangeIfMatch(ctx, storageKey, etag, offset+headerLen, boxSize-headerLen)
			if err != nil || int64(len(payload)) != boxSize-headerLen {
				return 0, fmt.Errorf("read moov box: %w", err)
			}
			duration, videoTrack, err := parseMoov(payload)
			if err != nil {
				return 0, err
			}
			movieDuration = duration
			hasVideoTrack = hasVideoTrack || videoTrack
			hasMoov = true
		case "mdat":
			hasMdat = true
		}
		offset += boxSize
	}
	if !hasMoov || !hasMdat || !hasVideoTrack {
		return 0, fmt.Errorf("missing moov/mdat/video track")
	}
	if movieDuration <= 0 {
		return 0, fmt.Errorf("MP4 duration unavailable")
	}
	return movieDuration, nil
}

func readBoxHeader(
	ctx context.Context,
	store ExternalProductMediaObjectStore,
	storageKey, etag string,
	offset, objectSize int64,
) (string, int64, int64, error) {
	header, err := store.ReadRangeIfMatch(ctx, storageKey, etag, offset, boxHeaderLen)
	if err != nil || len(header) != boxHeaderLen {
		return "", 0, 0, fmt.Errorf("read MP4 box header: %w", err)
	}
	size32 := int64(uint32(header[0])<<24 | uint32(header[1])<<16 | uint32(header[2])<<8 | uint32(header[3]))
	boxType := string(header[4:8])
	headerLen := int64(boxHeaderLen)
	boxSize := size32
	if size32 == 1 {
		ext, err := store.ReadRangeIfMatch(ctx, storageKey, etag, offset+boxHeaderLen, 8)
		if err != nil || len(ext) != 8 {
			return "", 0, 0, fmt.Errorf("read MP4 largesize: %w", err)
		}
		boxSize = int64(uint64(ext[0])<<56 | uint64(ext[1])<<48 | uint64(ext[2])<<40 | uint64(ext[3])<<32 |
			uint64(ext[4])<<24 | uint64(ext[5])<<16 | uint64(ext[6])<<8 | uint64(ext[7]))
		headerLen += 8
	} else if size32 == 0 {
		boxSize = objectSize - offset
	}
	if boxSize < headerLen || boxSize > objectSize-offset {
		return "", 0, 0, fmt.Errorf("invalid MP4 box size")
	}
	return boxType, boxSize, headerLen, nil
}

func parseMoov(payload []byte) (time.Duration, bool, error) {
	var duration time.Duration
	hasVideoTrack := false
	boxCount := 0
	var walk func(data []byte) error
	walk = func(data []byte) error {
		offset := 0
		for offset+boxHeaderLen <= len(data) {
			boxCount++
			if boxCount > maxNestedMoovBoxes {
				return fmt.Errorf("too many nested MP4 boxes")
			}
			size32 := int64(uint32(data[offset])<<24 | uint32(data[offset+1])<<16 | uint32(data[offset+2])<<8 | uint32(data[offset+3]))
			boxType := string(data[offset+4 : offset+8])
			headerLen := 8
			boxSize := size32
			if size32 == 1 {
				if offset+16 > len(data) {
					return fmt.Errorf("truncated largesize box")
				}
				boxSize = int64(uint64(data[offset+8])<<56 | uint64(data[offset+9])<<48 |
					uint64(data[offset+10])<<40 | uint64(data[offset+11])<<32 |
					uint64(data[offset+12])<<24 | uint64(data[offset+13])<<16 |
					uint64(data[offset+14])<<8 | uint64(data[offset+15]))
				headerLen = 16
			} else if size32 == 0 {
				boxSize = int64(len(data) - offset)
			}
			if boxSize < int64(headerLen) || int64(offset)+boxSize > int64(len(data)) {
				return fmt.Errorf("invalid nested MP4 box size")
			}
			body := data[offset+headerLen : offset+int(boxSize)]
			switch boxType {
			case "mvhd":
				d, err := parseMvhdDuration(body)
				if err != nil {
					return err
				}
				duration = d
			case "hdlr":
				if len(body) >= 12 && string(body[8:12]) == "vide" {
					hasVideoTrack = true
				}
			case "trak", "mdia":
				if err := walk(body); err != nil {
					return err
				}
			}
			offset += int(boxSize)
		}
		if offset != len(data) {
			return fmt.Errorf("trailing bytes in MP4 box")
		}
		return nil
	}
	if err := walk(payload); err != nil {
		return 0, false, err
	}
	return duration, hasVideoTrack, nil
}

func parseMvhdDuration(body []byte) (time.Duration, error) {
	if len(body) < 20 {
		return 0, fmt.Errorf("mvhd box too short")
	}
	version := body[0]
	var timescale uint32
	var duration uint64
	switch version {
	case 0:
		if len(body) < 20 {
			return 0, fmt.Errorf("mvhd v0 too short")
		}
		timescale = uint32(body[12])<<24 | uint32(body[13])<<16 | uint32(body[14])<<8 | uint32(body[15])
		duration = uint64(uint32(body[16])<<24 | uint32(body[17])<<16 | uint32(body[18])<<8 | uint32(body[19]))
	case 1:
		if len(body) < 32 {
			return 0, fmt.Errorf("mvhd v1 too short")
		}
		timescale = uint32(body[20])<<24 | uint32(body[21])<<16 | uint32(body[22])<<8 | uint32(body[23])
		duration = uint64(body[24])<<56 | uint64(body[25])<<48 | uint64(body[26])<<40 | uint64(body[27])<<32 |
			uint64(body[28])<<24 | uint64(body[29])<<16 | uint64(body[30])<<8 | uint64(body[31])
	default:
		return 0, fmt.Errorf("unsupported mvhd version %d", version)
	}
	if timescale == 0 {
		return 0, fmt.Errorf("mvhd timescale is zero")
	}
	seconds := float64(duration) / float64(timescale)
	if seconds <= 0 {
		return 0, fmt.Errorf("mvhd duration is zero")
	}
	// Cap the conversion before it can overflow time.Duration. The caller
	// rejects anything above 30 seconds, so an exact oversized value is enough.
	if seconds > 24*60*60 {
		return 24 * time.Hour, nil
	}
	return time.Duration(seconds * float64(time.Second)), nil
}
