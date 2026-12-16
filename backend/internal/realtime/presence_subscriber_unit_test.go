package realtime

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/presence"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

func TestMarshalPresenceChanged_UsesCanonicalEnvelope(t *testing.T) {
	seenAt := time.Date(2026, time.August, 11, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()
	payload := marshalPresenceChanged(presence.State{
		UserID:     userID,
		IsOnline:   true,
		LastSeenAt: &seenAt,
		Version:    42,
	})

	var envelope WSEnvelope
	require.NoError(t, json.Unmarshal(payload, &envelope))
	require.NotEmpty(t, envelope.ID)
	require.Equal(t, "presence.changed", envelope.Type)
	require.NotEmpty(t, envelope.Timestamp)
	require.Equal(t, "server", envelope.From)
	require.NotNil(t, envelope.Data)
	require.Equal(t, userID.String(), envelope.Data["user_id"])
	require.Equal(t, true, envelope.Data["is_online"])
	require.Equal(t, float64(42), envelope.Data["version"])
	require.NotNil(t, envelope.Data["last_seen_at"])

	// null last_seen_at when offline without timestamp
	payload2 := marshalPresenceChanged(presence.State{
		UserID:   uuid.New(),
		IsOnline: false,
		Version:  2,
	})
	var envelope2 WSEnvelope
	require.NoError(t, json.Unmarshal(payload2, &envelope2))
	require.Equal(t, "presence.changed", envelope2.Type)
	require.Equal(t, float64(2), envelope2.Data["version"])
	require.Equal(t, false, envelope2.Data["is_online"])
	require.Nil(t, envelope2.Data["last_seen_at"])

	// Negative: raw presence JSON (old format) must NOT be valid outbound frame
	rawOld := map[string]any{
		"type":  "presence.changed",
		"state": map[string]any{"user_id": userID.String(), "is_online": true, "version": 42},
	}
	rawPayload, _ := json.Marshal(rawOld)
	var rawEnvelope WSEnvelope
	require.NoError(t, json.Unmarshal(rawPayload, &rawEnvelope))
	// old format lacks required envelope fields id/timestamp/from/data
	require.Empty(t, rawEnvelope.ID)
	require.Empty(t, rawEnvelope.From)
	require.Nil(t, rawEnvelope.Data)
}

func TestPresenceSubscriber_ShouldDeliver_DedupesVersions(t *testing.T) {
	sub := NewPresenceSubscriber(nil, nil, zaptest.NewLogger(t))
	userID := uuid.New()

	require.True(t, sub.shouldDeliver(userID, 1))
	require.False(t, sub.shouldDeliver(userID, 1))
	require.False(t, sub.shouldDeliver(userID, 0))
	require.True(t, sub.shouldDeliver(userID, 2))
}

func TestNextPresenceBackoff_CapsAtThirtySeconds(t *testing.T) {
	require.Equal(t, presence.PresenceRetryBackoff, nextPresenceBackoff(0))
	require.Equal(t, 10*time.Second, nextPresenceBackoff(5*time.Second))
	require.Equal(t, 30*time.Second, nextPresenceBackoff(30*time.Second))
	require.Equal(t, 30*time.Second, nextPresenceBackoff(45*time.Second))
}
