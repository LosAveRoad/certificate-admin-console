package server

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"certificate-admin-console/backend/internal/handlers"
)

// NewRouter constructs the Gin engine with all API routes, middleware, and optional SPA static serving.
func NewRouter(gormDB *gorm.DB, sqlDB *sql.DB) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(handlers.CORSMiddleware())

	h := handlers.New(gormDB, sqlDB)

	api := r.Group("/api")
	{
		// Public endpoints
		api.GET("/health", h.Health)
		api.GET("/actors", h.ListActors)

		// Tenant-scoped authenticated endpoints
		authed := api.Group("")
		authed.Use(handlers.ActorAuthMiddleware())
		{
			authed.GET("/courses", h.ListCourses)

			authed.GET("/certificates", h.ListCertificates)
			authed.GET("/certificates/export", h.ExportCertificates)
			authed.POST("/certificates/bulk-issue", h.BulkIssue)
			authed.GET("/certificates/:id", h.GetCertificate)
			authed.POST("/certificates/:id/revoke", h.RevokeCertificate)
		}
	}

	// Optional static SPA hosting if STATIC_DIR is configured.
	if staticDir := strings.TrimSpace(os.Getenv("STATIC_DIR")); staticDir != "" {
		absDir, err := filepath.Abs(staticDir)
		if err == nil {
			r.NoRoute(func(c *gin.Context) {
				if strings.HasPrefix(c.Request.URL.Path, "/api/") || c.Request.URL.Path == "/api" {
					handlers.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
					return
				}

				relPath := strings.TrimPrefix(filepath.Clean("/"+c.Request.URL.Path), "/")
				target := filepath.Join(absDir, relPath)
				if info, statErr := os.Stat(target); statErr == nil && !info.IsDir() {
					c.File(target)
					return
				}

				indexPath := filepath.Join(absDir, "index.html")
				if _, statErr := os.Stat(indexPath); statErr == nil {
					c.File(indexPath)
					return
				}
				c.Status(http.StatusNotFound)
			})
		}
	}

	return r
}
