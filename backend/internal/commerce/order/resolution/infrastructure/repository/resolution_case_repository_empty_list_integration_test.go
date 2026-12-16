//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	domainRepo "github.com/hishumi/backend/internal/commerce/order/resolution/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// The admin list endpoint exposes an empty queue as `"cases": []`. A nil Go
// slice would marshal as `null` and crash the page while reading `.length`.
func TestResolutionCaseRepository_EmptyListSerializesAsArray(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewResolutionCaseRepository()
	var cases []*entity.Case
	var total int64
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		cases, total, err = repo.List(context.Background(), tx, domainRepo.ListFilters{Limit: 50})
		return err
	}))

	require.NotNil(t, cases, "empty list must be a non-nil slice")
	assert.Empty(t, cases)
	assert.Zero(t, total)

	payload, err := json.Marshal(map[string]any{"cases": cases, "total": total})
	require.NoError(t, err)
	assert.JSONEq(t, `{"cases":[],"total":0}`, string(payload))
}

// A case with no audit events must serialize its trail as `[]`, not `null`.
func TestResolutionCaseRepository_EmptyEventListSerializesAsArray(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := NewResolutionCaseRepository()
	var events []*domainRepo.Event
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		events, err = repo.ListEvents(context.Background(), tx, uuid.New())
		return err
	}))

	require.NotNil(t, events, "empty audit trail must be a non-nil slice")
	assert.Empty(t, events)

	payload, err := json.Marshal(map[string]any{"events": events})
	require.NoError(t, err)
	assert.JSONEq(t, `{"events":[]}`, string(payload))
}
