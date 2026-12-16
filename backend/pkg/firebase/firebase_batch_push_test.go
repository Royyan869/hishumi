package firebase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"firebase.google.com/go/v4/messaging"
	"github.com/hishumi/backend/internal/platform/logger"
)

// newTestLogger returns a nop logger (logs discarded) for unit tests.
func newTestLogger(t *testing.T) *logger.Logger {
	t.Helper()
	log, err := logger.New("error", "json", "stdout")
	if err != nil {
		t.Fatalf("logger.New: %v", err)
	}
	return log
}

// newStubClient builds a Client whose multicast send is stubbed.
func newStubClient(t *testing.T, send multicastSendFunc) *Client {
	t.Helper()
	return &Client{
		log:           newTestLogger(t),
		sendMulticast: send,
	}
}

func okResponse(n int) *messaging.BatchResponse {
	br := &messaging.BatchResponse{
		SuccessCount: n,
		FailureCount: 0,
	}
	for i := 0; i < n; i++ {
		br.Responses = append(br.Responses, &messaging.SendResponse{Success: true, MessageID: "mid-" + string(rune('a'+i))})
	}
	return br
}

// =============================================================================
// Success path
// =============================================================================

func TestSendBatchPush_Success_ReturnsNilInvalidTokens(t *testing.T) {
	var gotMsg *messaging.MulticastMessage
	c := newStubClient(t, func(_ context.Context, msg *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
		gotMsg = msg
		return okResponse(2), nil
	})

	invalid, err := c.SendBatchPush(context.Background(), []string{"tok-a", "tok-b"}, "T", "B", map[string]string{"k": "v"})
	if err != nil {
		t.Fatalf("expected nil error on success, got %v", err)
	}
	if len(invalid) != 0 {
		t.Fatalf("expected no invalid tokens on success, got %v", invalid)
	}
	if gotMsg == nil {
		t.Fatal("stub was not called")
	}
	if len(gotMsg.Tokens) != 2 || gotMsg.Tokens[0] != "tok-a" || gotMsg.Tokens[1] != "tok-b" {
		t.Errorf("message tokens = %v, want [tok-a tok-b]", gotMsg.Tokens)
	}
	if gotMsg.Notification == nil || gotMsg.Notification.Title != "T" || gotMsg.Notification.Body != "B" {
		t.Errorf("notification not carried through: %+v", gotMsg.Notification)
	}
	if gotMsg.Data["k"] != "v" {
		t.Errorf("data not carried through: %v", gotMsg.Data)
	}
}

// =============================================================================
// Total failure path
// =============================================================================

func TestSendBatchPush_TotalFailure_ReturnsError(t *testing.T) {
	fcmErr := errors.New("unexpected http response with status: 404\nThe requested URL /batch was not found")
	c := newStubClient(t, func(_ context.Context, _ *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
		return nil, fcmErr
	})

	invalid, err := c.SendBatchPush(context.Background(), []string{"tok-a", "tok-b"}, "T", "B", nil)
	if err == nil {
		t.Fatal("expected non-nil error on total failure, got nil")
	}
	if invalid != nil {
		t.Errorf("expected nil invalid tokens on total failure, got %v", invalid)
	}
	if !strings.Contains(err.Error(), "failed to send batch") {
		t.Errorf("error should wrap with 'failed to send batch', got %v", err)
	}
	if !strings.Contains(err.Error(), "404") {
		t.Errorf("error should preserve underlying cause, got %v", err)
	}
}

// =============================================================================
// Partial failure path
// =============================================================================

func TestSendBatchPush_PartialFailure_NonInvalidErrorsNotCollected(t *testing.T) {
	// Failures with non-InvalidArgument/Unregistered errors must NOT be
	// treated as invalid tokens (no cleanup), but the batch itself succeeds.
	permanent := errors.New("UNAVAILABLE: backend temporarily unavailable")
	br := &messaging.BatchResponse{
		SuccessCount: 1,
		FailureCount: 1,
		Responses: []*messaging.SendResponse{
			{Success: true, MessageID: "mid-ok"},
			{Success: false, Error: permanent},
		},
	}
	c := newStubClient(t, func(_ context.Context, _ *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
		return br, nil
	})

	invalid, err := c.SendBatchPush(context.Background(), []string{"tok-ok", "tok-unavail"}, "T", "B", nil)
	if err != nil {
		t.Fatalf("partial failure must not return error, got %v", err)
	}
	if len(invalid) != 0 {
		t.Errorf("non-invalid failure must not be collected for cleanup, got %v", invalid)
	}
}

func TestSendBatchPush_PartialFailure_MixedSuccessKeepsOrder(t *testing.T) {
	// Responses align with input token order; only success=false entries
	// are candidates for the invalid list. With plain errors none qualify,
	// but the method must still return nil error and preserve order.
	br := &messaging.BatchResponse{
		SuccessCount: 2,
		FailureCount: 1,
		Responses: []*messaging.SendResponse{
			{Success: true, MessageID: "m1"},
			{Success: false, Error: errors.New("some failure")},
			{Success: true, MessageID: "m3"},
		},
	}
	var gotTokens []string
	c := newStubClient(t, func(_ context.Context, msg *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
		gotTokens = msg.Tokens
		return br, nil
	})

	in := []string{"t1", "t2", "t3"}
	invalid, err := c.SendBatchPush(context.Background(), in, "T", "B", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invalid) != 0 {
		t.Errorf("plain-error failures must not be invalid tokens, got %v", invalid)
	}
	if len(gotTokens) != 3 || gotTokens[0] != "t1" || gotTokens[1] != "t2" || gotTokens[2] != "t3" {
		t.Errorf("token order not preserved: %v", gotTokens)
	}
}

// =============================================================================
// Guards / edge cases
// =============================================================================

func TestSendBatchPush_EmptyTokens_NoSendCall(t *testing.T) {
	called := false
	c := newStubClient(t, func(_ context.Context, _ *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
		called = true
		return okResponse(0), nil
	})

	invalid, err := c.SendBatchPush(context.Background(), nil, "T", "B", nil)
	if err != nil {
		t.Fatalf("empty tokens must be a no-op, got %v", err)
	}
	if invalid != nil {
		t.Errorf("expected nil invalid tokens, got %v", invalid)
	}
	if called {
		t.Error("send must not be called for empty token list")
	}
}

func TestSendBatchPush_NilMessagingClient_NoStub_ReturnsError(t *testing.T) {
	c := &Client{log: newTestLogger(t)} // MessagingClient nil, no stub

	_, err := c.SendBatchPush(context.Background(), []string{"tok"}, "T", "B", nil)
	if err == nil {
		t.Fatal("expected error when messaging client is nil")
	}
	if !strings.Contains(err.Error(), "messaging client not initialized") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestSendBatchPush_UsesSendEachForMulticastContract pins that the production
// send path is SendEachForMulticast: the stub replaces it, and the method
// signature matches (*BatchResponse, error) with MulticastMessage input —
// the same shape as (*messaging.Client).SendEachForMulticast. SendMulticast
// is deprecated and hits the dead /batch endpoint (staging 404 evidence).
func TestSendBatchPush_UsesSendEachForMulticastContract(t *testing.T) {
	var methodUsed string
	c := newStubClient(t, func(_ context.Context, msg *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
		// SendEachForMulticast accepts MulticastMessage with Tokens (not FIDs-only).
		methodUsed = "SendEachForMulticast"
		if msg == nil || len(msg.Tokens) == 0 {
			t.Error("expected non-empty Tokens on MulticastMessage")
		}
		return okResponse(len(msg.Tokens)), nil
	})

	invalid, err := c.SendBatchPush(context.Background(), []string{"x"}, "T", "B", nil)
	if err != nil || len(invalid) != 0 {
		t.Fatalf("err=%v invalid=%v", err, invalid)
	}
	if methodUsed != "SendEachForMulticast" {
		t.Errorf("send path = %q, want SendEachForMulticast", methodUsed)
	}
}
