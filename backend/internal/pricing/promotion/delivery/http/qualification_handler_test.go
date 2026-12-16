package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryentity "github.com/hishumi/backend/internal/pricing/promotion/delivery/entity"
	"github.com/stretchr/testify/require"
)

type fakeQviRecorder struct {
	input     deliveryApp.RecordQualifiedViewInput
	qi        *deliveryentity.QualifiedImpression
	duplicate bool
	err       error
}

func (f *fakeQviRecorder) RecordQualifiedView(_ context.Context, input deliveryApp.RecordQualifiedViewInput) (*deliveryentity.QualifiedImpression, bool, error) {
	f.input = input
	return f.qi, f.duplicate, f.err
}

func TestQualificationHandler_ForwardsEvidenceAndAuthenticatedViewer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	viewerID := uuid.New()
	qi := &deliveryentity.QualifiedImpression{ID: uuid.New()}
	recorder := &fakeQviRecorder{qi: qi}
	handler := NewQualificationHandler(recorder, nil)

	router := gin.New()
	router.POST("/qualifications", func(c *gin.Context) {
		c.Set("user_id", viewerID)
		c.Next()
	}, handler.RecordQualifiedView)

	ticketID := uuid.New()
	evidenceID := uuid.New()
	body, err := json.Marshal(map[string]interface{}{
		"ticket_id":            ticketID.String(),
		"evidence_id":          evidenceID.String(),
		"min_visible_fraction": 0.8,
		"continuous_ms":        1200,
		"sample_count":         5,
	})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/qualifications", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, ticketID, recorder.input.TicketID)
	require.Equal(t, viewerID, recorder.input.ViewerID)
	require.Equal(t, evidenceID, recorder.input.EvidenceID)
	require.Equal(t, 0.8, recorder.input.MinVisibleFraction)
	require.Equal(t, int64(1200), recorder.input.ContinuousMS)
	require.Equal(t, 5, recorder.input.SampleCount)
}

func TestQualificationHandler_MapsEvidenceAndViewerFailures(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ticketID := uuid.New()
	payload := map[string]interface{}{
		"ticket_id":            ticketID.String(),
		"evidence_id":          uuid.New().String(),
		"min_visible_fraction": 0.8,
		"continuous_ms":        1200,
		"sample_count":         5,
	}
	body, err := json.Marshal(payload)
	require.NoError(t, err)

	cases := []struct {
		name string
		err  error
		want int
	}{
		{"insufficient evidence", deliveryApp.ErrEvidenceInsufficient, http.StatusUnprocessableEntity},
		{"wrong viewer", deliveryApp.ErrTicketViewerMismatch, http.StatusForbidden},
		{"self delivery", deliveryApp.ErrTicketSelfDelivery, http.StatusForbidden},
		{"expired ticket", deliveryApp.ErrTicketExpired, http.StatusGone},
		{"missing ticket", deliveryApp.ErrTicketNotFound, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewQualificationHandler(&fakeQviRecorder{err: tc.err}, nil)
			router := gin.New()
			router.POST("/qualifications", func(c *gin.Context) {
				c.Set("user_id", uuid.New())
				c.Next()
			}, handler.RecordQualifiedView)

			req := httptest.NewRequest(http.MethodPost, "/qualifications", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			require.Equal(t, tc.want, w.Code)
		})
	}
}
