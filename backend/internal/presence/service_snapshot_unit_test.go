package presence

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestService_BuildSnapshot_DedupesAndSortsTargets(t *testing.T) {
	ids := []uuid.UUID{uuid.Nil, uuid.New(), uuid.New(), uuid.New()}
	ids[2] = ids[1]
	deduped := dedupeAndSort(ids)
	require.Len(t, deduped, 2)
	require.True(t, deduped[0].String() <= deduped[1].String())
}

func TestVisibleStateForViewer_CoarsensLifecycle(t *testing.T) {
	viewerID := uuid.New()
	targetID := uuid.New()
	now := time.Now().UTC()
	svc := &Service{}
	state := svc.visibleStateForViewer(viewerID, targetID, subjectSnapshot{
		SubjectFacts: SubjectFacts{
			UserID:             targetID,
			AccountStatus:      "suspended",
			ShowActivityStatus: true,
			LastSeenAt:         &now,
			Version:            9,
			IsOnline:           true,
		},
	})

	require.Equal(t, targetID, state.UserID)
	require.False(t, state.IsOnline)
	require.Nil(t, state.LastSeenAt)
	require.Equal(t, int64(0), state.Version)
}
