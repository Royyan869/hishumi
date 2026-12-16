package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func validateCreationContract(body string) int {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/for_sales", func(c *gin.Context) {
		var req CreateForSaleRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		if req.ChatRoomID != nil {
			if _, err := uuid.Parse(*req.ChatRoomID); err != nil {
				c.Status(http.StatusBadRequest)
				return
			}
		}
		if _, found := clientSuppliedCreationAuthority([]byte(body)); found {
			c.Status(http.StatusBadRequest)
			return
		}
		if req.Visibility != "" && req.Visibility != "private" && req.Visibility != "public" {
			c.Status(http.StatusBadRequest)
			return
		}
		c.Status(http.StatusNoContent)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/for_sales", bytes.NewBufferString(body)))
	return w.Code
}

func TestCreationContractRejectsClientAuthorityVisibilityAndRoom(t *testing.T) {
	base := `{"title":"x","price":10000,"inventory_model":"unique"}`
	for _, field := range []string{"seller_id", "buyer_id", "recipient_buyer_id", "participant_ids", "participants", "from_chat", "room_type", "is_direct"} {
		require.Equal(t, http.StatusBadRequest, validateCreationContract(`{"`+field+`":"`+uuid.NewString()+`",`+base[1:]), field)
	}
	require.Equal(t, http.StatusBadRequest, validateCreationContract(`{"visibility":"weird",`+base[1:]))
	require.Equal(t, http.StatusBadRequest, validateCreationContract(`{"chat_room_id":"bad",`+base[1:]))
	require.Equal(t, http.StatusNoContent, validateCreationContract(base))
	require.Equal(t, http.StatusNoContent, validateCreationContract(`{"visibility":"private",`+base[1:]))
	require.Equal(t, http.StatusNoContent, validateCreationContract(`{"description":"seller_id recipient_buyer_id",`+base[1:]))
}
