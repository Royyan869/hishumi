package midtrans

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hishumi/backend/internal/platform/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newSubmissionSafetyClient(t *testing.T, handler http.HandlerFunc, timeout time.Duration) *PayoutClient {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	c := NewPayoutClient(
		&PayoutClientConfig{IrisOperatorKey: "test-only-operator-key"},
		&logger.Logger{Logger: zap.NewNop()},
	)
	c.baseURLOverride = srv.URL
	c.httpClient = &http.Client{Timeout: timeout}
	return c
}

func submissionSafetyItem() *IrisPayoutItem {
	return &IrisPayoutItem{
		ExternalID:         "WD_SAFETY_001",
		Amount:             "10000",
		BeneficiaryBank:    "bca",
		BeneficiaryAccount: "1234567890",
		BeneficiaryName:    "Safety Test",
	}
}

func requireAmbiguous(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var ambiguous *AmbiguousSubmissionError
	assert.True(t, errors.As(err, &ambiguous), "expected AmbiguousSubmissionError, got %v", err)
}

func requireDefinitiveRejection(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var rejected *PayoutRejectedError
	assert.True(t, errors.As(err, &rejected), "expected PayoutRejectedError, got %v", err)
}

func requireSafeRetry(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var ambiguous *AmbiguousSubmissionError
	assert.False(t, errors.As(err, &ambiguous), "must not be ambiguous: %v", err)
	var rejected *PayoutRejectedError
	assert.False(t, errors.As(err, &rejected), "must not be a definitive rejection: %v", err)
}

func TestPayoutClient_Submit_OutcomeAmbiguous_OnServerError(t *testing.T) {
	c := newSubmissionSafetyClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"upstream failure"}`))
	}, time.Second)

	_, err := c.SubmitPayout(context.Background(), submissionSafetyItem())
	requireAmbiguous(t, err)
	assert.NotContains(t, err.Error(), "test-only-operator-key", "credentials must never leak into errors")
}

func TestPayoutClient_Submit_OutcomeAmbiguous_OnConservativeFourHundred(t *testing.T) {
	// 400 is deliberately treated as ambiguous: it can also mean a duplicate
	// external_id, so it is not proof that no payout exists.
	c := newSubmissionSafetyClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad request"}`))
	}, time.Second)

	_, err := c.SubmitPayout(context.Background(), submissionSafetyItem())
	requireAmbiguous(t, err)
}

func TestPayoutClient_Submit_OutcomeAmbiguous_OnConflict(t *testing.T) {
	c := newSubmissionSafetyClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"duplicate external id"}`))
	}, time.Second)

	_, err := c.SubmitPayout(context.Background(), submissionSafetyItem())
	requireAmbiguous(t, err)
}

func TestPayoutClient_Submit_DefinitiveRejection_OnUnprocessableEntity(t *testing.T) {
	c := newSubmissionSafetyClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"invalid beneficiary"}`))
	}, time.Second)

	_, err := c.SubmitPayout(context.Background(), submissionSafetyItem())
	requireDefinitiveRejection(t, err)
}

func TestPayoutClient_Submit_DefinitiveRejection_OnUnauthorized(t *testing.T) {
	c := newSubmissionSafetyClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"bad key"}`))
	}, time.Second)

	_, err := c.SubmitPayout(context.Background(), submissionSafetyItem())
	requireDefinitiveRejection(t, err)
}

func TestPayoutClient_Submit_RateLimited_IsSafeToRetry(t *testing.T) {
	c := newSubmissionSafetyClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"slow down"}`))
	}, time.Second)

	_, err := c.SubmitPayout(context.Background(), submissionSafetyItem())
	requireSafeRetry(t, err)
}

func TestPayoutClient_Submit_OutcomeAmbiguous_OnMalformedSuccessBody(t *testing.T) {
	c := newSubmissionSafetyClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"payouts": [`))
	}, time.Second)

	_, err := c.SubmitPayout(context.Background(), submissionSafetyItem())
	requireAmbiguous(t, err)
}

func TestPayoutClient_Submit_OutcomeAmbiguous_OnEmptyPayoutList(t *testing.T) {
	c := newSubmissionSafetyClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"payouts":[]}`))
	}, time.Second)

	_, err := c.SubmitPayout(context.Background(), submissionSafetyItem())
	requireAmbiguous(t, err)
}

func TestPayoutClient_Submit_OutcomeAmbiguous_OnTimeoutAfterSend(t *testing.T) {
	c := newSubmissionSafetyClient(t, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"payouts":[{"status":"queued","external_id":"WD_SAFETY_001","reference_no":"REF-1"}]}`))
	}, 20*time.Millisecond)

	_, err := c.SubmitPayout(context.Background(), submissionSafetyItem())
	requireAmbiguous(t, err)
}

func TestPayoutClient_Submit_SuccessReturnsUnmappedIrisStatus(t *testing.T) {
	c := newSubmissionSafetyClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"payouts":[{"status":"mystery","external_id":"WD_SAFETY_001","amount":"10000","reference_no":"REF-XYZ"}]}`))
	}, time.Second)

	resp, err := c.SubmitPayout(context.Background(), submissionSafetyItem())
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "mystery", resp.Status, "client must not invent a success/failure mapping")
	assert.Equal(t, "REF-XYZ", resp.ReferenceNo)
}

func TestIsRequestDefinitelyNotSent(t *testing.T) {
	dialErr := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	assert.True(t, isRequestDefinitelyNotSent(dialErr), "dial failure means no request was written")

	dnsErr := &net.DNSError{Err: "no such host", Name: "example.invalid"}
	assert.True(t, isRequestDefinitelyNotSent(dnsErr), "DNS failure means no request was written")

	assert.False(t, isRequestDefinitelyNotSent(context.DeadlineExceeded),
		"a deadline may expire after the request was written and is ambiguous")
	assert.False(t, isRequestDefinitelyNotSent(fmt.Errorf("connection reset by peer")),
		"a reset may happen after the request was written and is ambiguous")
}

func TestIsDefinitiveRejection(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity} {
		assert.True(t, isDefinitiveRejection(code), "status %d must be definitive", code)
	}
	for _, code := range []int{http.StatusBadRequest, http.StatusConflict, http.StatusTooManyRequests, http.StatusInternalServerError} {
		assert.False(t, isDefinitiveRejection(code), "status %d must not be definitive", code)
	}
}
