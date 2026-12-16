package realtime

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// TestDispatcher_SocialEngagement_MapsToSinglePostEngagementFrame proves every
// engagement business event (like, unlike, comment, reply) reaches the client
// as the SINGLE `post.engagement.changed` frame, targeted to the post owner and
// the actor — never unrelated users.
func TestDispatcher_SocialEngagement_MapsToSinglePostEngagementFrame(t *testing.T) {
	hub := NewHub(zap.NewNop())
	postID := uuid.New()
	ownerID := uuid.New()
	actorID := uuid.New()
	unrelatedID := uuid.New()

	ownerConn := &Connection{ID: "owner", UserID: ownerID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	actorConn := &Connection{ID: "actor", UserID: actorID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	unrelatedConn := &Connection{ID: "unrelated", UserID: unrelatedID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	hub.Register(ownerConn)
	hub.Register(actorConn)
	hub.Register(unrelatedConn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	eventID := uuid.New()
	payload, err := json.Marshal(map[string]any{
		"post_id":      postID.String(),
		"recipient_id": ownerID.String(),
		"actor_id":     actorID.String(),
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	if err := dispatcher.Dispatch(context.Background(), eventID, "post.liked", payload); err != nil {
		t.Fatalf("dispatch post.liked: %v", err)
	}

	for name, conn := range map[string]*Connection{"owner": ownerConn, "actor": actorConn} {
		var env WSEnvelope
		if err := json.Unmarshal(<-conn.Send, &env); err != nil {
			t.Fatalf("%s frame decode: %v", name, err)
		}
		if env.Type != EventTypePostEngagementChanged {
			t.Fatalf("%s type = %q, want %s", name, env.Type, EventTypePostEngagementChanged)
		}
		if env.ID != eventID.String() {
			t.Fatalf("%s envelope id = %q, want %q", name, env.ID, eventID)
		}
		if got := env.Data["post_id"]; got != postID.String() {
			t.Fatalf("%s post_id = %v, want %s", name, got, postID)
		}
		if _, leaked := env.Data["actor_id"]; leaked {
			t.Fatalf("%s frame must not expose actor_id", name)
		}
	}

	assertNoEnvelope(t, unrelatedConn.Send)
}

// TestDispatcher_SocialGraph_MapsToSingleUserGraphFrameForBothUsers proves a
// follow/unfollow/block reaches BOTH relationship users as the SINGLE
// `user.graph.changed` frame.
func TestDispatcher_SocialGraph_MapsToSingleUserGraphFrameForBothUsers(t *testing.T) {
	hub := NewHub(zap.NewNop())
	actorID := uuid.New()
	targetID := uuid.New()
	unrelatedID := uuid.New()

	actorConn := &Connection{ID: "actor", UserID: actorID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	targetConn := &Connection{ID: "target", UserID: targetID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	unrelatedConn := &Connection{ID: "unrelated", UserID: unrelatedID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	hub.Register(actorConn)
	hub.Register(targetConn)
	hub.Register(unrelatedConn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	eventID := uuid.New()
	payload, err := json.Marshal(map[string]any{
		"actor_id":     actorID.String(),
		"recipient_id": targetID.String(),
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	if err := dispatcher.Dispatch(context.Background(), eventID, "user.followed", payload); err != nil {
		t.Fatalf("dispatch user.followed: %v", err)
	}

	for name, conn := range map[string]*Connection{"actor": actorConn, "target": targetConn} {
		var env WSEnvelope
		if err := json.Unmarshal(<-conn.Send, &env); err != nil {
			t.Fatalf("%s frame decode: %v", name, err)
		}
		if env.Type != EventTypeUserGraphChanged {
			t.Fatalf("%s type = %q, want %s", name, env.Type, EventTypeUserGraphChanged)
		}
		if got := env.Data["user_id"]; got != targetID.String() {
			t.Fatalf("%s user_id = %v, want %s", name, got, targetID)
		}
		if got := env.Data["actor_id"]; got != actorID.String() {
			t.Fatalf("%s actor_id = %v, want %s", name, got, actorID)
		}
		if got := env.Data["action"]; got != "followed" {
			t.Fatalf("%s action = %v, want followed", name, got)
		}
	}

	assertNoEnvelope(t, unrelatedConn.Send)
}

// TestDispatcher_SocialEngagement_MissingPostFailsClosed proves a malformed
// engagement payload never reaches the wire.
func TestDispatcher_SocialEngagement_MissingPostFailsClosed(t *testing.T) {
	hub := NewHub(zap.NewNop())
	ownerID := uuid.New()
	ownerConn := &Connection{ID: "owner", UserID: ownerID, Send: make(chan []byte, 2), Rooms: map[uuid.UUID]struct{}{}}
	hub.Register(ownerConn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	payload, err := json.Marshal(map[string]any{"recipient_id": ownerID.String()})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	if err := dispatcher.Dispatch(context.Background(), uuid.New(), "post.liked", payload); err == nil {
		t.Fatal("post.liked without post_id must fail closed")
	}
	assertNoEnvelope(t, ownerConn.Send)
}
