package serverboot

import (
	"testing"

	"github.com/google/uuid"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/stretchr/testify/require"
)

// Shared projection test infrastructure (occurrence builders + envelope
// assertions). These helpers were previously owned by the aggregate-resolver
// unit test file; the aggregate resolver (and that file) is deleted, the
// helpers are not — the integration proofs still build occurrence maps and
// assert the canonical envelope contract.

func newOccurrence(
	messageID uuid.UUID,
	resourceType chatEntity.ResourceOccurrenceResourceType,
	resourceID uuid.UUID,
) *chatEntity.ChatMessageResourceOccurrence {
	return chatEntity.NewChatMessageResourceOccurrence(
		messageID,
		chatEntity.ResourceOccurrenceOperationShareToChat,
		resourceType,
		resourceID,
		nil,
	)
}

func buildOccurrences(
	resourceType chatEntity.ResourceOccurrenceResourceType,
	resourceIDs []uuid.UUID,
) map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence {
	occurrences := make(map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence, len(resourceIDs))
	for _, resourceID := range resourceIDs {
		messageID := uuid.New()
		occurrences[messageID] = newOccurrence(messageID, resourceType, resourceID)
	}
	return occurrences
}

func buildRepeatedOccurrences(
	resourceType chatEntity.ResourceOccurrenceResourceType,
	resourceID uuid.UUID,
	count int,
) map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence {
	resourceIDs := make([]uuid.UUID, count)
	for i := range resourceIDs {
		resourceIDs[i] = resourceID
	}
	return buildOccurrences(resourceType, resourceIDs)
}

func combineOccurrenceMaps(maps ...map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence) map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence {
	total := 0
	for _, m := range maps {
		total += len(m)
	}
	out := make(map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence, total)
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func strPtr(v string) *string {
	return &v
}

func makeUUIDs(count int) []uuid.UUID {
	out := make([]uuid.UUID, count)
	for i := range out {
		out[i] = uuid.New()
	}
	return out
}

// assertProjectionMatchesOccurrence enforces the canonical envelope contract
// for one resolved projection against the occurrence that requested it.
func assertProjectionMatchesOccurrence(
	t *testing.T,
	projection *chatApp.ResourceProjection,
	occurrence *chatEntity.ChatMessageResourceOccurrence,
) {
	t.Helper()
	require.NotNil(t, projection)
	require.NoError(t, projection.Validate())
	require.Equal(t, string(occurrence.ResourceType()), string(projection.ResourceType))
	// Canonical contract: identity survives in BOTH states — a TOMBSTONE still
	// carries the source resource id.
	require.Equal(t, occurrence.SourceID(), projection.ResourceID)
	switch projection.State {
	case chatApp.ProjectionStateTombstone:
		require.Nil(t, projection.Profile)
		require.Nil(t, projection.Post)
		require.Nil(t, projection.ForSale)
		require.Nil(t, projection.Auction)
		require.False(t, projection.ViewerCapabilities.CanView)
		require.False(t, projection.ViewerCapabilities.CanInteract)
		require.True(t, projection.ViewerCapabilities.BlockedByTombstone)
	default:
		require.NotEqual(t, uuid.Nil, projection.ResourceID)
	}
}
