package midtrans

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hishumi/backend/internal/platform/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newApprovalTestClient(t *testing.T, handler http.HandlerFunc, timeout time.Duration) *PayoutClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	c := NewPayoutClient(&PayoutClientConfig{
		IrisOperatorKey: "test-creator-key",
		IrisApproverKey: "test-approver-key",
		BaseURL:         srv.URL,
	}, &logger.Logger{Logger: zap.NewNop()})
	if timeout > 0 {
		c.httpClient = &http.Client{Timeout: timeout}
	}
	return c
}

func TestPayoutClient_ApprovePayouts_Success(t *testing.T) {
	var gotPath, gotAuth string
	var gotReq IrisApprovePayoutsRequest
	var decodeErr error

	c := newApprovalTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		decodeErr = json.NewDecoder(r.Body).Decode(&gotReq)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}, 0)

	resp, err := c.ApprovePayouts(context.Background(), []string{"REF-1", "REF-2"}, "123456")
	require.NoError(t, err)
	require.NoError(t, decodeErr)
	require.NotNil(t, resp)
	assert.Equal(t, "ok", resp.Status)
	assert.Equal(t, "/payouts/approve", gotPath)
	assert.NotEmpty(t, gotAuth)
	assert.Equal(t, []string{"REF-1", "REF-2"}, gotReq.ReferenceNos)
	assert.Equal(t, "123456", gotReq.OTP)
}

func TestPayoutClient_ApprovePayouts_DefinitiveRejection(t *testing.T) {
	c := newApprovalTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"errors":{"otp":["invalid"]}}`))
	}, 0)

	_, err := c.ApprovePayouts(context.Background(), []string{"REF-1"}, "bad-otp")
	require.Error(t, err)
	var rejected *PayoutRejectedError
	assert.True(t, errors.As(err, &rejected), "4xx approval rejection must be definitive: %v", err)
}

func TestPayoutClient_ApprovePayouts_ServerErrorIsAmbiguous(t *testing.T) {
	c := newApprovalTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"upstream"}`))
	}, 0)

	_, err := c.ApprovePayouts(context.Background(), []string{"REF-1"}, "")
	require.Error(t, err)
	var ambiguous *AmbiguousApprovalError
	assert.True(t, errors.As(err, &ambiguous), "5xx approval must be ambiguous: %v", err)
}

func TestPayoutClient_ApprovePayouts_TimeoutIsAmbiguous(t *testing.T) {
	c := newApprovalTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}, 20*time.Millisecond)

	_, err := c.ApprovePayouts(context.Background(), []string{"REF-1"}, "123456")
	require.Error(t, err)
	var ambiguous *AmbiguousApprovalError
	assert.True(t, errors.As(err, &ambiguous), "timeout after send must be ambiguous: %v", err)
}

func TestPayoutClient_ApprovePayouts_RateLimitIsSafeRetry(t *testing.T) {
	c := newApprovalTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}, 0)

	_, err := c.ApprovePayouts(context.Background(), []string{"REF-1"}, "")
	require.Error(t, err)
	var ambiguous *AmbiguousApprovalError
	assert.False(t, errors.As(err, &ambiguous), "429 must not be ambiguous: %v", err)
	var rejected *PayoutRejectedError
	assert.False(t, errors.As(err, &rejected), "429 must not be a definitive rejection: %v", err)
}

func TestPayoutClient_ApprovePayouts_RequiresApproverKey(t *testing.T) {
	c := NewPayoutClient(&PayoutClientConfig{
		IrisOperatorKey: "creator-only",
	}, &logger.Logger{Logger: zap.NewNop()})

	_, err := c.ApprovePayouts(context.Background(), []string{"REF-1"}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "MIDTRANS_IRIS_APPROVER_KEY")
}
