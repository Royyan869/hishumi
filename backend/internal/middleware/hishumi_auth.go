package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/hishumi/backend/internal/identity/auth/application"
	"github.com/hishumi/backend/internal/platform/response"
)

// HiShumiAuthMiddleware validates canonical HiShumi Access JWTs.
// It directly sets the canonical user_id in the context.
func HiShumiAuthMiddleware(tokenService *application.TokenService) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			response.Unauthorized(c, "Authorization header required")
			c.Abort()
			return
		}

		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			response.Unauthorized(c, "Invalid authorization header format")
			c.Abort()
			return
		}

		tokenString := parts[1]

		claims, err := tokenService.ValidateAccessToken(tokenString)
		if err != nil {
			response.Unauthorized(c, "Invalid or expired access token")
			c.Abort()
			return
		}

		// Canonical authenticated-user identity: exactly one key.
		c.Set("user_id", claims.UserID)

		// Session-bound realtime metadata. The WebSocket handler uses these to
		// evict a connection when its session/family is revoked and to enforce
		// the access-token expiry on the live socket.
		c.Set("sessionID", claims.ID)
		c.Set("familyID", claims.FamilyID)
		if claims.ExpiresAt != nil {
			c.Set("accessExpiresAt", claims.ExpiresAt.Time)
		}

		c.Next()
	}
}
