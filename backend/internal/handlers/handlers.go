package handlers

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"certificate-admin-console/backend/internal/actors"
	"certificate-admin-console/backend/internal/db"
)

type Handler struct {
	DB    *gorm.DB
	SQLDB *sql.DB
}

func New(gormDB *gorm.DB, sqlDB *sql.DB) *Handler {
	return &Handler{
		DB:    gormDB,
		SQLDB: sqlDB,
	}
}

// Health handles GET /api/health (no auth required).
func (h *Handler) Health(c *gin.Context) {
	if err := h.SQLDB.PingContext(c.Request.Context()); err != nil {
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Database unavailable")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// ListActors handles GET /api/actors (no auth required).
func (h *Handler) ListActors(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"actors": actors.All(),
	})
}

type CourseItem struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// ListCourses handles GET /api/courses (tenant-scoped).
func (h *Handler) ListCourses(c *gin.Context) {
	actor := MustActor(c)

	var courses []db.Course
	if err := h.DB.WithContext(c.Request.Context()).
		Where("tenant_id = ?", actor.TenantID).
		Order("id ASC").
		Find(&courses).Error; err != nil {
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list courses")
		return
	}

	items := make([]CourseItem, 0, len(courses))
	for _, course := range courses {
		items = append(items, CourseItem{
			ID:    course.ID,
			Title: course.Title,
		})
	}

	c.JSON(http.StatusOK, gin.H{"items": items})
}
