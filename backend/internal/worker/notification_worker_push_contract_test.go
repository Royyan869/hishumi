package worker

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	"github.com/hishumi/backend/internal/interaction/notification/policy"
	"go.uber.org/zap/zaptest"
)

// =============================================================================
// sendPushAsync delivery-log contract (retry-fix)
//
// When PushSender returns non-nil (FCM batch failure), the async push path
// must log delivery status "failed" — NOT "sent".
// =============================================================================

type failingPushSender struct {
	calls int
	err   error
}

func (f *failingPushSender) SendNotification(_ context.Context, _ interface{}, _ interface{}, _, _ string) error {
	f.calls++
	return f.err
}

// pushStatusCapture records delivery-log calls. logDelivery is async (goroutine),
// so tests Wait on wg after triggering the path under test.
type pushStatusCapture struct {
	mu    sync.Mutex
	wg    sync.WaitGroup
	calls []deliveryCaptureCall
}

func (c *pushStatusCapture) LogDelivery(
	_ context.Context, _, _ uuid.UUID,
	channel, status, reason string,
	_ map[string]interface{},
) {
	c.mu.Lock()
	c.calls = append(c.calls, deliveryCaptureCall{channel: channel, status: status, reason: reason})
	c.mu.Unlock()
	c.wg.Done()
}

func (c *pushStatusCapture) pushStatuses() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, call := range c.calls {
		if call.channel == "push" {
			out = append(out, call.status)
		}
	}
	return out
}

func (c *pushStatusCapture) pushReasons() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, call := range c.calls {
		if call.channel == "push" {
			out = append(out, call.reason)
		}
	}
	return out
}

func newTestActor(t *testing.T) notificationentity.Actor {
	t.Helper()
	userID := uuid.New()
	actor, err := notificationentity.NewActor(notificationentity.ActorKindUser, &userID, "tester")
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	return actor
}

// TestSendPushAsync_SenderError_LogsFailed proves that when the push sender
// returns non-nil (the fixed FCM failure contract), the delivery audit trail
// records "failed" with the error reason — not "sent".
func TestSendPushAsync_SenderError_LogsFailed(t *testing.T) {
	log := zaptest.NewLogger(t)
	sender := &failingPushSender{err: errors.New("fcm batch send failed")}
	capture := &pushStatusCapture{}
	capture.wg.Add(1) // one push delivery log

	h := &NotificationEventHandler{
		pushSender:     sender,
		deliveryLogger: capture,
		log:            log,
	}

	info := notificationInfo{
		notificationID: uuid.New(),
		inserted:       true,
		recipientID:    uuid.New(),
		actor:          newTestActor(t),
		notifyType:     "chat.message",
		category:       policy.Social,
		title:          "T",
		body:           "B",
		allowPush:      true,
	}

	h.sendPushAsync(context.Background(), info)
	capture.wg.Wait()

	if sender.calls != 1 {
		t.Fatalf("SendNotification calls = %d, want 1", sender.calls)
	}

	statuses := capture.pushStatuses()
	if len(statuses) != 1 {
		t.Fatalf("push delivery log entries = %d, want 1", len(statuses))
	}
	if statuses[0] != "failed" {
		t.Errorf("push delivery status = %q, want %q", statuses[0], "failed")
	}

	reasons := capture.pushReasons()
	if len(reasons) != 1 || reasons[0] == "" {
		t.Errorf("push failure reason must carry the error text, got %v", reasons)
	}
}

// TestSendPushAsync_SenderSuccess_LogsSent proves the success path still
// records "sent".
func TestSendPushAsync_SenderSuccess_LogsSent(t *testing.T) {
	log := zaptest.NewLogger(t)
	sender := &failingPushSender{err: nil}
	capture := &pushStatusCapture{}
	capture.wg.Add(1)

	h := &NotificationEventHandler{
		pushSender:     sender,
		deliveryLogger: capture,
		log:            log,
	}

	info := notificationInfo{
		notificationID: uuid.New(),
		inserted:       true,
		recipientID:    uuid.New(),
		actor:          newTestActor(t),
		notifyType:     "chat.message",
		category:       policy.Social,
		title:          "T",
		body:           "B",
		allowPush:      true,
	}

	h.sendPushAsync(context.Background(), info)
	capture.wg.Wait()

	statuses := capture.pushStatuses()
	if len(statuses) != 1 || statuses[0] != "sent" {
		t.Fatalf("push delivery statuses = %v, want [sent]", statuses)
	}
}

// TestSendPushAsync_PolicyBlocked_LogsSkipped proves the policy-blocked path
// is unaffected (still "skipped", never reaches the sender).
func TestSendPushAsync_PolicyBlocked_LogsSkipped(t *testing.T) {
	log := zaptest.NewLogger(t)
	sender := &failingPushSender{err: errors.New("must not be called")}
	capture := &pushStatusCapture{}
	capture.wg.Add(1)

	h := &NotificationEventHandler{
		pushSender:     sender,
		deliveryLogger: capture,
		log:            log,
	}

	info := notificationInfo{
		notificationID: uuid.New(),
		recipientID:    uuid.New(),
		actor:          newTestActor(t),
		notifyType:     "chat.message",
		category:       policy.Social,
		allowPush:      false,
		filterReason:   "muted",
	}

	h.sendPushAsync(context.Background(), info)
	capture.wg.Wait()

	if sender.calls != 0 {
		t.Errorf("sender must not be called when push is policy-blocked, got %d calls", sender.calls)
	}
	statuses := capture.pushStatuses()
	if len(statuses) != 1 || statuses[0] != "skipped" {
		t.Fatalf("push delivery statuses = %v, want [skipped]", statuses)
	}
}
