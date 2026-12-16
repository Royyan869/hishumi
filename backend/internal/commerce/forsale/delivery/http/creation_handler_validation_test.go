package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	forSaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func runCreationValidation(t *testing.T, body string) int {
	t.Helper()
	h := NewForSaleHandler(&forSaleApp.ForSaleService{}, nil, zap.NewNop(), nil, nil, nil)
	r := gin.New()
	r.POST("/for_sales", func(c *gin.Context) { c.Set("user_id", uuid.New()); h.CreateForSale(c) })
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/for_sales", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w.Code
}

func TestParseRequestedVisibilityPreservesOmission(t *testing.T) {
	value, err := parseRequestedVisibility("")
	require.NoError(t, err)
	require.Nil(t, value)
	value, err = parseRequestedVisibility("public")
	require.NoError(t, err)
	require.Equal(t, entity.ForSaleVisibilityPublic, *value)
	_, err = parseRequestedVisibility("invalid")
	require.Error(t, err)
}

func TestCreateForSaleHandler_RejectsUnsupportedCreationFields(t *testing.T) {
	base := `{"title":"x","price":10000,"inventory_model":"unique"}`
	for _, field := range []string{"seller_id", "buyer_id", "recipient_buyer_id", "participant_ids", "participants", "from_chat", "room_type", "is_direct"} {
		require.Equal(t, http.StatusBadRequest, runCreationValidation(t, `{"`+field+`":"`+uuid.NewString()+`",`+base[1:]), field)
	}
	require.Equal(t, http.StatusBadRequest, runCreationValidation(t, `{"visibility":"bad",`+base[1:]))
	require.Equal(t, http.StatusBadRequest, runCreationValidation(t, `{"chat_room_id":"bad",`+base[1:]))
}
