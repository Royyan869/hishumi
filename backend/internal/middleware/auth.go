package middleware

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/response"
)

// Common auth errors
var (
	ErrNoToken      = errors.New("no authorization token provided")
	ErrInvalidToken = errors.New("invalid or expired token")
)

// GetUserIDFromContext extracts user ID (UUID) from the gin context.
// This is the canonical way to get user ID - use this instead of duplicating the logic.
// Slice 3: Firebase UID via UserClaims is purged. Canonical identity is
// HiShumi JWT user_id → DB.
// TASK04: user_id is the sole identity key. No fallback to any other key:
// a missing or invalid user_id fails closed.
func GetUserIDFromContext(c *gin.Context) (uuid.UUID, error) {
	if userIDVal, exists := c.Get("user_id"); exists {
		switch v := userIDVal.(type) {
		case uuid.UUID:
			if v != uuid.Nil {
				return v, nil
			}
		case string:
			if id, err := uuid.Parse(v); err == nil {
				return id, nil
			}
		}
	}

	return uuid.Nil, errors.New("user not authenticated")
}

// GetOptionalUserIDFromContext extracts user ID from context, returns nil if not present
func GetOptionalUserIDFromContext(c *gin.Context) *uuid.UUID {
	id, err := GetUserIDFromContext(c)
	if err != nil {
		return nil
	}
	return &id
}

// MustGetUserIDFromContext extracts user ID and returns error response if not found
// Use this in handlers that require authentication
func MustGetUserIDFromContext(c *gin.Context) (uuid.UUID, bool) {
	id, err := GetUserIDFromContext(c)
	if err != nil {
		response.Unauthorized(c, "User not authenticated")
		return uuid.Nil, false
	}
	return id, true
}

// GetUUIDParam parses a UUID from a path parameter
// This should be called after the middleware has validated the request
func GetUUIDParam(c *gin.Context, paramName string) (uuid.UUID, error) {
	paramValue := c.Param(paramName)
	return uuid.Parse(paramValue)
}
