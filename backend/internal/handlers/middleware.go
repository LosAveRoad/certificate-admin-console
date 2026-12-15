package handlers

import (
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"certificate-admin-console/backend/internal/actors"
)

const actorContextKey = "authenticated_actor"

// CORSMiddleware enables cross-origin requests from the Vite dev server (and optional CORS_ALLOWED_ORIGIN).
func CORSMiddleware() gin.HandlerFunc {
	extraOrigin := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGIN"))
	allowed := map[string]bool{
		"http://localhost:5173": true,
		"http://127.0.0.1:5173": true,
	}
	if extraOrigin != "" {
		allowed[extraOrigin] = true
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && allowed[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type, X-Actor-Token, Idempotency-Key")
			c.Header("Access-Control-Expose-Headers", "Content-Disposition")
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// ActorAuthMiddleware resolves X-Actor-Token into an immutable Actor bound to a single tenant.
func ActorAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := strings.TrimSpace(c.GetHeader("X-Actor-Token"))
		actor, ok := actors.LookupByToken(token)
		if !ok {
			WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Missing or invalid X-Actor-Token header")
			c.Abort()
			return
		}
		c.Set(actorContextKey, actor)
		c.Next()
	}
}

// MustActor retrieves the authenticated Actor from Gin context.
func MustActor(c *gin.Context) actors.Actor {
	val, exists := c.Get(actorContextKey)
	if !exists {
		panic("MustActor called outside ActorAuthMiddleware")
	}
	return val.(actors.Actor)
}
