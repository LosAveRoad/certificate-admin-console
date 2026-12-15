package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ExportCertificates handles GET /api/certificates/export (A6).
// Streams CSV row-by-row over raw sql.Rows with no open transaction and flushes every 1,000 rows.
func (h *Handler) ExportCertificates(c *gin.Context) {
	actor := MustActor(c)

	sortCol, sortDir, ok := parseSortParams(c)
	if !ok {
		return
	}

	q := strings.TrimSpace(c.Query("q"))
	orderClause := fmt.Sprintf("%s %s, id %s", sortCol, sortDir, sortDir)

	var query string
	var args []any
	if q != "" {
		pattern := escapeLikePattern(q)
		query = fmt.Sprintf(
			`SELECT learner_name, course_title, serial_number, issued_local_date
			 FROM certificates
			 WHERE tenant_id = ? AND (learner_name LIKE ? OR serial_number LIKE ?)
			 ORDER BY %s`,
			orderClause,
		)
		args = []any{actor.TenantID, pattern, pattern}
	} else {
		query = fmt.Sprintf(
			`SELECT learner_name, course_title, serial_number, issued_local_date
			 FROM certificates
			 WHERE tenant_id = ?
			 ORDER BY %s`,
			orderClause,
		)
		args = []any{actor.TenantID}
	}

	rows, err := h.SQLDB.QueryContext(c.Request.Context(), query, args...)
	if err != nil {
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to query certificates for export")
		return
	}
	defer func() { _ = rows.Close() }()

	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="certificates-%s.csv"`, actor.TenantID))
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)

	writer := csv.NewWriter(c.Writer)
	flusher, canFlush := c.Writer.(http.Flusher)

	if err := writer.Write([]string{"learner_name", "course_title", "serial_number", "issued_local_date"}); err != nil {
		return
	}

	var learnerName, courseTitle, serialNumber, issuedLocalDate string
	rowCount := 0

	for rows.Next() {
		if err := rows.Scan(&learnerName, &courseTitle, &serialNumber, &issuedLocalDate); err != nil {
			return
		}
		if err := writer.Write([]string{learnerName, courseTitle, serialNumber, issuedLocalDate}); err != nil {
			return
		}
		rowCount++
		if rowCount%1000 == 0 {
			writer.Flush()
			if writer.Error() != nil {
				return
			}
			if canFlush {
				flusher.Flush()
			}
		}
	}

	writer.Flush()
	if canFlush {
		flusher.Flush()
	}
}
