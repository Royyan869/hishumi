//go:build s3integration

package s3presign

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Real-S3 proof for the shared create-once upload contract.
//
// Gated twice:
//   - build tag `s3integration` (never runs in the normal suite)
//   - HISHUMI_S3_INTEGRATION=1 plus AWS/S3 env vars
//
// It writes a handful of tiny proof objects and deletes every one of them.
// Proof keys live under `proof/` — outside the `images/` and `videos/`
// Lambda triggers — so the test never invokes the media pipeline.
// Run with:
//
//	$env:HISHUMI_S3_INTEGRATION="1"
//	$env:AWS_ACCESS_KEY_ID=...
//	$env:AWS_SECRET_ACCESS_KEY=...
//	$env:S3_BUCKET_REGION="ap-southeast-1"
//	$env:S3_BUCKET_NAME="hishumi-uploads"
//	go test -tags s3integration ./internal/platform/s3presign -run TestS3Conditional -v
func s3ProofConfig(t *testing.T) Config {
	t.Helper()
	if os.Getenv("HISHUMI_S3_INTEGRATION") != "1" {
		t.Skip("set HISHUMI_S3_INTEGRATION=1 to run the real-S3 proof")
	}
	region := os.Getenv("S3_BUCKET_REGION")
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	cfg := Config{
		Region:    region,
		AccessKey: os.Getenv("AWS_ACCESS_KEY_ID"),
		SecretKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
		Bucket:    os.Getenv("S3_BUCKET_NAME"),
	}
	require.NoError(t, cfg.Validate(), "AWS/S3 env vars must be set for the real-S3 proof")
	return cfg
}

func proofPNG(t *testing.T) (a, b []byte) {
	t.Helper()
	a, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	require.NoError(t, err)
	b, err = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=")
	require.NoError(t, err)
	return a, b
}

func proofDo(client *http.Client, method, url string, body []byte, headers map[string]string) (int, http.Header, []byte) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		panic(err)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return resp.StatusCode, resp.Header, data
}

func proofCleanup(t *testing.T, client *http.Client, cfg Config, keys ...string) {
	t.Helper()
	for _, key := range keys {
		url, err := PresignDELETE(cfg, key, 5*time.Minute)
		if err != nil {
			t.Logf("cleanup presign %s: %v", key, err)
			continue
		}
		status, _, _ := proofDo(client, http.MethodDelete, url, nil, nil)
		if status != http.StatusNoContent && status != http.StatusNotFound {
			t.Logf("cleanup delete %s: status %d", key, status)
		}
	}
}

func TestS3ConditionalPut_OldURLCannotOverwrite(t *testing.T) {
	cfg := s3ProofConfig(t)
	client := &http.Client{Timeout: 60 * time.Second}
	fileA, fileB := proofPNG(t)

	key := fmt.Sprintf("proof/conditional/__old_url_%d_%s.png", time.Now().UnixMilli(), uuid.NewString())
	t.Cleanup(func() { proofCleanup(t, client, cfg, key) })

	putURL, err := PresignPUTIfNoneMatch(cfg, key, "image/png", 15*time.Minute)
	require.NoError(t, err)
	getURL, err := PresignGET(cfg, key, 15*time.Minute)
	require.NoError(t, err)

	status, _, body := proofDo(client, http.MethodPut, putURL, fileA, map[string]string{
		"Content-Type":  "image/png",
		"If-None-Match": "*",
	})
	require.Equal(t, http.StatusOK, status, "first conditional PUT must create the object: %s", body)
	firstStatus := status

	status, _, body = proofDo(client, http.MethodPut, putURL, fileB, map[string]string{
		"Content-Type":  "image/png",
		"If-None-Match": "*",
	})
	require.Equal(t, http.StatusPreconditionFailed, status,
		"reusing the old URL must be rejected with 412: %s", body)
	reuseStatus := status

	status, _, served := proofDo(client, http.MethodGet, getURL, nil, nil)
	require.Equal(t, http.StatusOK, status)
	require.True(t, bytes.Equal(fileA, served), "the canonical object must still be File A")
	require.False(t, bytes.Equal(fileB, served), "File B must never become the canonical object")
	t.Logf("first PUT=%d, reuse old URL=%d, GET still File A=%v", firstStatus, reuseStatus, bytes.Equal(fileA, served))
}

func TestS3ConditionalPut_HeaderIsSignatureBound(t *testing.T) {
	cfg := s3ProofConfig(t)
	client := &http.Client{Timeout: 60 * time.Second}
	fileA, _ := proofPNG(t)

	key := fmt.Sprintf("proof/conditional/__header_%d_%s.png", time.Now().UnixMilli(), uuid.NewString())
	t.Cleanup(func() { proofCleanup(t, client, cfg, key) })

	putURL, err := PresignPUTIfNoneMatch(cfg, key, "image/png", 15*time.Minute)
	require.NoError(t, err)

	status, _, body := proofDo(client, http.MethodPut, putURL, fileA, map[string]string{
		"Content-Type": "image/png",
	})
	require.Equal(t, http.StatusForbidden, status,
		"omitting the signed If-None-Match header must fail the signature: %s", body)
	t.Logf("PUT without If-None-Match=%d", status)
}

func TestS3ConditionalPut_ConcurrentPUTHasOneWinner(t *testing.T) {
	cfg := s3ProofConfig(t)
	client := &http.Client{Timeout: 60 * time.Second}
	fileA, fileB := proofPNG(t)

	key := fmt.Sprintf("proof/conditional/__race_%d_%s.png", time.Now().UnixMilli(), uuid.NewString())
	t.Cleanup(func() { proofCleanup(t, client, cfg, key) })

	putURL, err := PresignPUTIfNoneMatch(cfg, key, "image/png", 15*time.Minute)
	require.NoError(t, err)
	getURL, err := PresignGET(cfg, key, 15*time.Minute)
	require.NoError(t, err)

	type result struct {
		status  int
		payload []byte
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, payload := range [][]byte{fileA, fileB} {
		wg.Add(1)
		go func(p []byte) {
			defer wg.Done()
			<-start
			status, _, _ := proofDo(client, http.MethodPut, putURL, p, map[string]string{
				"Content-Type":  "image/png",
				"If-None-Match": "*",
			})
			results <- result{status: status, payload: p}
		}(payload)
	}
	close(start)
	wg.Wait()
	close(results)

	var winners, conflicts int
	var winningPayload []byte
	for r := range results {
		switch r.status {
		case http.StatusOK:
			winners++
			winningPayload = r.payload
		case http.StatusPreconditionFailed:
			conflicts++
		default:
			t.Fatalf("unexpected concurrent PUT status %d", r.status)
		}
	}
	require.Equal(t, 1, winners, "exactly one concurrent conditional PUT may win")
	require.Equal(t, 1, conflicts, "exactly one concurrent conditional PUT must be rejected")
	t.Logf("concurrent conditional PUT: winners=%d, conflicts=%d", winners, conflicts)

	status, _, served := proofDo(client, http.MethodGet, getURL, nil, nil)
	require.Equal(t, http.StatusOK, status)
	require.True(t, bytes.Equal(winningPayload, served), "served bytes must equal the winning PUT")
}

func TestS3PlainPut_ReplacementStillWorks(t *testing.T) {
	cfg := s3ProofConfig(t)
	client := &http.Client{Timeout: 60 * time.Second}
	fileA, fileB := proofPNG(t)

	// Plain PresignPUT is the replacement contract used by the fixed store key.
	// The proof key lives outside the media prefixes (no Lambda trigger); the
	// S3 replacement semantics are key-agnostic.
	key := fmt.Sprintf("proof/plain/__replacement_%d_%s.jpg", time.Now().UnixMilli(), uuid.NewString())
	t.Cleanup(func() { proofCleanup(t, client, cfg, key) })

	putURL, err := PresignPUT(cfg, key, "image/jpeg", 15*time.Minute)
	require.NoError(t, err)
	getURL, err := PresignGET(cfg, key, 15*time.Minute)
	require.NoError(t, err)

	status, _, body := proofDo(client, http.MethodPut, putURL, fileA, map[string]string{"Content-Type": "image/jpeg"})
	require.Equal(t, http.StatusOK, status, "first plain PUT: %s", body)
	firstStatus := status

	status, _, body = proofDo(client, http.MethodPut, putURL, fileB, map[string]string{"Content-Type": "image/jpeg"})
	require.Equal(t, http.StatusOK, status, "replacement must remain allowed: %s", body)
	replacementStatus := status

	status, _, served := proofDo(client, http.MethodGet, getURL, nil, nil)
	require.Equal(t, http.StatusOK, status)
	require.True(t, bytes.Equal(fileB, served), "the replacement bytes must be served")
	t.Logf("plain PUT first=%d, replacement=%d, GET serves replacement=%v",
		firstStatus, replacementStatus, bytes.Equal(fileB, served))
}
