package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/interaction/notification/entity"
	"github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

type fakeSinglePush struct {
	messageID string
	err       error
}

func (f *fakeSinglePush) SendTokenPush(context.Context, string, string, string, map[string]string) (string, error) {
	return f.messageID, f.err
}

func tokenNotification() map[string]interface{} {
	return map[string]interface{}{
		"id":           uuid.New().String(),
		"recipient_id": uuid.New().String(),
		"type":         "negotiation.cancelled",
	}
}

func TestSendTokenNotification_Accepted(t *testing.T) {
	svc := &PushService{
		singlePush: &fakeSinglePush{messageID: "mid-1"},
		tokenRepo:  repository.NewFCMTokenRepository(&fakePool{}),
		log:        zaptest.NewLogger(t),
	}
	result := svc.SendTokenNotification(context.Background(), tokenNotification(), "T", "B", "tok")
	require.Equal(t, entity.TokenPushAccepted, result.Outcome)
	require.Equal(t, "mid-1", result.MessageID)
}

func TestSendTokenNotification_UnclassifiedErrorIsRetryableAndBounded(t *testing.T) {
	// Unknown transport errors are retryable; the per-token queue bounds them
	// by attempts/expiry, so this cannot become an infinite loop.
	svc := &PushService{
		singlePush: &fakeSinglePush{err: errors.New("network timeout")},
		tokenRepo:  repository.NewFCMTokenRepository(&fakePool{}),
		log:        zaptest.NewLogger(t),
	}
	result := svc.SendTokenNotification(context.Background(), tokenNotification(), "T", "B", "tok")
	require.Equal(t, entity.TokenPushRetryable, result.Outcome)
}

type blockingSinglePush struct{}

func (blockingSinglePush) SendTokenPush(ctx context.Context, _, _, _ string, _ map[string]string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

func TestSendTokenNotification_ProviderTimeoutIsBoundedAndRetryable(t *testing.T) {
	svc := &PushService{
		singlePush:      blockingSinglePush{},
		tokenRepo:       repository.NewFCMTokenRepository(&fakePool{}),
		providerTimeout: 50 * time.Millisecond,
		log:             zaptest.NewLogger(t),
	}
	start := time.Now()
	result := svc.SendTokenNotification(context.Background(), tokenNotification(), "T", "B", "tok")
	elapsed := time.Since(start)

	require.Less(t, elapsed, 1*time.Second, "provider call must be bounded by its context deadline")
	require.Equal(t, entity.TokenPushRetryable, result.Outcome,
		"timeout is a temporary failure and must follow normal retry policy")
	require.Equal(t, 60*time.Second, PushProviderSendTimeout)
}

func TestSendTokenNotification_MockModeIsAcceptedNotInfiniteRetry(t *testing.T) {
	svc := &PushService{
		tokenRepo: repository.NewFCMTokenRepository(&fakePool{}),
		log:       zaptest.NewLogger(t),
	}
	result := svc.SendTokenNotification(context.Background(), tokenNotification(), "T", "B", "tok")
	require.Equal(t, entity.TokenPushAccepted, result.Outcome)
}
