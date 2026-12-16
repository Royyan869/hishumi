package realtime

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// NATIVE-CLIENT HANDSHAKE CONTRACT — regression lock.
//
// HiShumi's WebSocket is authenticated by the bearer access token, not by
// ambient browser credentials. Native Flutter/Dart clients send no Origin
// header, so the x/net/websocket default `checkOrigin` handshake rejects the
// upgrade with HTTP 403 "null origin" and realtime dies silently on device.
//
// These tests drive the real gin + Handler route with a raw HTTP upgrade. They
// fail with the default x/net handshake and pass with the canonical permissive
// handshake in HandleWebSocket.
func TestHandleWebSocket_HandshakeAcceptsNativeClientWithoutOrigin(t *testing.T) {
	status := rawUpgradeStatus(t, "")

	require.True(t,
		strings.Contains(status, "101 Switching Protocols"),
		"native clients cannot send Origin; the upgrade must succeed, got %q", status)
}

func TestHandleWebSocket_HandshakeStillAcceptsBrowserOrigin(t *testing.T) {
	status := rawUpgradeStatus(t, "https://hishumi.com")

	require.True(t,
		strings.Contains(status, "101 Switching Protocols"),
		"browser-origin clients must keep working, got %q", status)
}

// rawUpgradeStatus performs a real RFC 6455 upgrade against the mounted gin
// route and returns the server's status line. origin=="" sent the exact header
// set a Dart/Flutter native client sends.
func rawUpgradeStatus(t *testing.T, origin string) string {
	t.Helper()

	gin.SetMode(gin.TestMode)
	hub := NewHub(nil)
	handler := NewHandler(hub, nil, nil, nil, nil)
	userID := uuid.New()

	router := gin.New()
	router.GET("/ws", func(c *gin.Context) {
		// Mirrors HiShumiAuthMiddleware + UserLookupMiddleware, which run
		// before the upgrade in production.
		c.Set("user_id", userID)
		handler.HandleWebSocket(c)
	})

	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	addr := strings.TrimPrefix(server.URL, "http://")
	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	defer conn.Close()

	// RFC 6455 requires a 16-byte base64 Sec-WebSocket-Key.
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))

	var request strings.Builder
	request.WriteString("GET /ws HTTP/1.1\r\n")
	fmt.Fprintf(&request, "Host: %s\r\n", addr)
	request.WriteString("Upgrade: websocket\r\n")
	request.WriteString("Connection: Upgrade\r\n")
	fmt.Fprintf(&request, "Sec-WebSocket-Key: %s\r\n", key)
	request.WriteString("Sec-WebSocket-Version: 13\r\n")
	request.WriteString("Authorization: Bearer test-access-token\r\n")
	if origin != "" {
		fmt.Fprintf(&request, "Origin: %s\r\n", origin)
	}
	request.WriteString("\r\n")

	_, err = conn.Write([]byte(request.String()))
	require.NoError(t, err)

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	reader := bufio.NewReader(conn)
	status, err := reader.ReadString('\n')
	require.NoError(t, err)

	// Drain the remaining response headers so the connection closes cleanly.
	for {
		line, err := reader.ReadString('\n')
		require.NoError(t, err)
		if line == "\r\n" {
			break
		}
	}

	return strings.TrimSpace(status)
}
