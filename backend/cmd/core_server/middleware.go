package main

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/logger"
	"go.uber.org/zap"
)

// LoggerMiddleware logs all HTTP requests
func LoggerMiddleware(log *logger.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		// Process request
		c.Next()

		// Calculate duration
		duration := time.Since(start)
		statusCode := c.Writer.Status()

		// Get tracing IDs from context
		requestID := middleware.GetRequestID(c)
		traceID := middleware.GetTraceID(c)

		// Build log fields with tracing info
		fields := []zap.Field{
			zap.String("method", method),
			zap.String("path", path),
			zap.Int("status", statusCode),
			zap.Duration("duration", duration),
			zap.String("client_ip", c.ClientIP()),
		}

		// Add tracing fields if available
		if requestID != "" {
			fields = append(fields, zap.String("request_id", requestID))
		}
		if traceID != "" {
			fields = append(fields, zap.String("trace_id", traceID))
		}

		// Log request with tracing info
		log.Info("HTTP request", fields...)
	}
}

// CORSMiddleware handles CORS with proper origin validation.
//
// CORS is a browser-enforced read-protection mechanism: it decides whether a
// browser is allowed to expose a cross-origin response to page script. It is
// NOT an authorization boundary. Requests are therefore classified solely by
// the presence of the Origin header:
//
//   - Origin present  -> a browser cross-origin request. The origin is matched
//     exactly against cfg.CORS.AllowedOrigins; in production an unlisted origin
//     is rejected with 403 and the wildcard is never honored (config validation
//     panics on a production wildcard).
//
//   - Origin absent   -> NOT a browser cross-origin request (same-origin
//     navigation, server-to-server/SSR fetch, mobile client, payment webhook,
//     probe). CORS does not apply: no CORS response headers are emitted, the
//     allowlist is not consulted, and the request is never rejected by CORS —
//     regardless of HTTP method. This is explicitly NOT a trust signal: the
//     missing header is never treated as proof of identity. Every request still
//     flows through the downstream middleware chain, so authentication,
//     authorization, and webhook signature verification are unaffected.
func CORSMiddleware(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")

		// No Origin header: not a browser cross-origin request, so CORS has
		// nothing to decide. Emit no CORS headers and do not block, for any
		// method. A mobile mutation (POST/PUT/PATCH/DELETE) or a payment webhook
		// must reach its own auth / signature verification downstream — it must
		// not be dropped by a browser-origin policy. CORS is not authentication.
		if origin == "" {
			c.Next()
			return
		}

		// Check against allowed origins from config
		allowed := false
		for _, allowedOrigin := range cfg.CORS.AllowedOrigins {
			if allowedOrigin == "*" {
				// Only allow wildcard in non-production environments
				if cfg.Server.Env != "production" {
					c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
					allowed = true
					break
				}
				// In production, wildcard in config means we need explicit origin match
			} else if allowedOrigin == origin {
				// Exact match - set the specific origin
				c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
				allowed = true
				break
			}
		}

		// If origin not allowed in production, reject the request
		if !allowed && cfg.Server.Env == "production" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "Origin not allowed",
			})
			return
		}

		// If not allowed but in non-production, admit by echoing the request origin (never "*": a wildcard is ignored by browsers when Allow-Credentials is true)
		if !allowed && cfg.Server.Env != "production" {
			c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
		}

		// Use config for other CORS headers
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")

		// Join allowed headers from config
		if len(cfg.CORS.AllowedHeaders) > 0 {
			headers := ""
			for i, h := range cfg.CORS.AllowedHeaders {
				if i > 0 {
					headers += ", "
				}
				headers += h
			}
			c.Writer.Header().Set("Access-Control-Allow-Headers", headers)
		}

		// Join allowed methods from config
		if len(cfg.CORS.AllowedMethods) > 0 {
			methods := ""
			for i, m := range cfg.CORS.AllowedMethods {
				if i > 0 {
					methods += ", "
				}
				methods += m
			}
			c.Writer.Header().Set("Access-Control-Allow-Methods", methods)
		}

		// Set max age from config
		if cfg.CORS.MaxAge > 0 {
			c.Writer.Header().Set("Access-Control-Max-Age", fmt.Sprintf("%d", cfg.CORS.MaxAge))
		}

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
