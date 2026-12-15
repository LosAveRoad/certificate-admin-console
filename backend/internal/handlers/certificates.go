package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"certificate-admin-console/backend/internal/actors"
	"certificate-admin-console/backend/internal/db"
)

var allowedSortColumns = map[string]string{
	"issued_local_date": "issued_local_date",
	"learner_name":      "learner_name",
	"serial_number":     "serial_number",
}

var likeEscaper = strings.NewReplacer(
	`\`, `\\`,
	`%`, `\%`,
	`_`, `\_`,
)

func escapeLikePattern(q string) string {
	return "%" + likeEscaper.Replace(q) + "%"
}

func parseSortParams(c *gin.Context) (string, string, bool) {
	sortBy := c.DefaultQuery("sortBy", "issued_local_date")
	sortCol, ok := allowedSortColumns[sortBy]
	if !ok {
		WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Invalid sortBy; allowed: issued_local_date, learner_name, serial_number")
		return "", "", false
	}

	sortOrderRaw := strings.ToLower(c.DefaultQuery("sortOrder", "desc"))
	var sortDir string
	switch sortOrderRaw {
	case "asc":
		sortDir = "ASC"
	case "desc":
		sortDir = "DESC"
	default:
		WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Invalid sortOrder; allowed: asc, desc")
		return "", "", false
	}

	return sortCol, sortDir, true
}

type CertificateListItem struct {
	ID                  int64  `json:"id"`
	SerialNumber        string `json:"serialNumber"`
	CourseID            *int64 `json:"courseId"`
	CourseTitle         string `json:"courseTitle"`
	LearnerName         string `json:"learnerName"`
	Status              string `json:"status"`
	IssuedAtUTC         string `json:"issuedAtUtc"`
	IssuedLocalDate     string `json:"issuedLocalDate"`
	IssuedLocalDateTime string `json:"issuedLocalDateTime"`
}

type PaginationMeta struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"pageSize"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"totalPages"`
}

type CertificateListResponse struct {
	Items      []CertificateListItem `json:"items"`
	Pagination PaginationMeta        `json:"pagination"`
}

// ListCertificates handles GET /api/certificates (search, sort, paginate, strictly tenant-scoped).
func (h *Handler) ListCertificates(c *gin.Context) {
	actor := MustActor(c)

	sortCol, sortDir, ok := parseSortParams(c)
	if !ok {
		return
	}

	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 {
		WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Invalid page; must be an integer >= 1")
		return
	}

	pageSize, err := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if err != nil || pageSize < 1 || pageSize > 100 {
		WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Invalid pageSize; must be an integer between 1 and 100")
		return
	}

	q := strings.TrimSpace(c.Query("q"))

	baseQuery := h.DB.WithContext(c.Request.Context()).
		Model(&db.Certificate{}).
		Where("tenant_id = ?", actor.TenantID)

	if q != "" {
		pattern := escapeLikePattern(q)
		baseQuery = baseQuery.Where("(learner_name LIKE ? OR serial_number LIKE ?)", pattern, pattern)
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to count certificates")
		return
	}

	// Matched-direction deterministic ordering aligns with composite indexes (A6).
	orderClause := fmt.Sprintf("%s %s, id %s", sortCol, sortDir, sortDir)
	offset := (page - 1) * pageSize

	var certs []db.Certificate
	if err := baseQuery.Order(orderClause).Limit(pageSize).Offset(offset).Find(&certs).Error; err != nil {
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list certificates")
		return
	}

	items := make([]CertificateListItem, 0, len(certs))
	for _, cert := range certs {
		items = append(items, CertificateListItem{
			ID:                  cert.ID,
			SerialNumber:        cert.SerialNumber,
			CourseID:            cert.CourseID,
			CourseTitle:         cert.CourseTitle,
			LearnerName:         cert.LearnerName,
			Status:              cert.Status,
			IssuedAtUTC:         actors.FormatUTC(cert.IssuedAtUTC),
			IssuedLocalDate:     cert.IssuedLocalDate,
			IssuedLocalDateTime: actors.FormatLocalDateTime(cert.IssuedAtUTC, actor.Location),
		})
	}

	totalPages := int((total + int64(pageSize) - 1) / int64(pageSize))

	c.JSON(http.StatusOK, CertificateListResponse{
		Items: items,
		Pagination: PaginationMeta{
			Page:       page,
			PageSize:   pageSize,
			Total:      total,
			TotalPages: totalPages,
		},
	})
}

type AuditEventItem struct {
	ID                   int64  `json:"id"`
	EventType            string `json:"eventType"`
	Actor                string `json:"actor"`
	CreatedAtUTC         string `json:"createdAtUtc"`
	CreatedLocalDateTime string `json:"createdLocalDateTime"`
}

type CertificateDetailResponse struct {
	ID                   int64            `json:"id"`
	SerialNumber         string           `json:"serialNumber"`
	CourseID             *int64           `json:"courseId"`
	CourseTitle          string           `json:"courseTitle"`
	LearnerID            *int64           `json:"learnerId"`
	LearnerName          string           `json:"learnerName"`
	Status               string           `json:"status"`
	IssuedAtUTC          string           `json:"issuedAtUtc"`
	IssuedLocalDate      string           `json:"issuedLocalDate"`
	IssuedLocalDateTime  string           `json:"issuedLocalDateTime"`
	RevokedAtUTC         *string          `json:"revokedAtUtc"`
	RevokedLocalDateTime *string          `json:"revokedLocalDateTime"`
	AuditEvents          []AuditEventItem `json:"auditEvents"`
}

// GetCertificate handles GET /api/certificates/:id (strictly tenant-scoped, non-revealing 404).
func (h *Handler) GetCertificate(c *gin.Context) {
	actor := MustActor(c)

	certID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || certID <= 0 {
		WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Invalid certificate id")
		return
	}

	detail, err := h.loadCertificateDetail(c.Request.Context(), actor, certID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			WriteError(c, http.StatusNotFound, "NOT_FOUND", "Certificate not found")
			return
		}
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load certificate detail")
		return
	}

	c.JSON(http.StatusOK, detail)
}

func (h *Handler) loadCertificateDetail(ctx context.Context, actor actors.Actor, certID int64) (CertificateDetailResponse, error) {
	var cert db.Certificate
	if err := h.DB.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", actor.TenantID, certID).
		First(&cert).Error; err != nil {
		return CertificateDetailResponse{}, err
	}

	var events []db.AuditEvent
	if err := h.DB.WithContext(ctx).
		Where("tenant_id = ? AND certificate_id = ?", actor.TenantID, cert.ID).
		Order("created_at ASC, id ASC").
		Find(&events).Error; err != nil {
		return CertificateDetailResponse{}, err
	}

	auditItems := make([]AuditEventItem, 0, len(events))
	for _, ev := range events {
		auditItems = append(auditItems, AuditEventItem{
			ID:                   ev.ID,
			EventType:            ev.EventType,
			Actor:                ev.Actor,
			CreatedAtUTC:         actors.FormatUTC(ev.CreatedAt),
			CreatedLocalDateTime: actors.FormatLocalDateTime(ev.CreatedAt, actor.Location),
		})
	}

	var revokedAtUTC *string
	var revokedLocalDateTime *string
	if cert.RevokedAtUTC != nil {
		u := actors.FormatUTC(*cert.RevokedAtUTC)
		l := actors.FormatLocalDateTime(*cert.RevokedAtUTC, actor.Location)
		revokedAtUTC = &u
		revokedLocalDateTime = &l
	}

	return CertificateDetailResponse{
		ID:                   cert.ID,
		SerialNumber:         cert.SerialNumber,
		CourseID:             cert.CourseID,
		CourseTitle:          cert.CourseTitle,
		LearnerID:            cert.LearnerID,
		LearnerName:          cert.LearnerName,
		Status:               cert.Status,
		IssuedAtUTC:          actors.FormatUTC(cert.IssuedAtUTC),
		IssuedLocalDate:      cert.IssuedLocalDate,
		IssuedLocalDateTime:  actors.FormatLocalDateTime(cert.IssuedAtUTC, actor.Location),
		RevokedAtUTC:         revokedAtUTC,
		RevokedLocalDateTime: revokedLocalDateTime,
		AuditEvents:          auditItems,
	}, nil
}
