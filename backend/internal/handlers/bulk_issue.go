package handlers

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"certificate-admin-console/backend/internal/actors"
)

type BulkIssueRequest struct {
	CourseID int64 `json:"courseId"`
}

type BulkIssueSummary struct {
	Total   int `json:"total"`
	Issued  int `json:"issued"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
}

type BulkIssueOutcome struct {
	LearnerID     int64   `json:"learnerId"`
	LearnerName   string  `json:"learnerName"`
	Outcome       string  `json:"outcome"`
	Reason        *string `json:"reason"`
	CertificateID *int64  `json:"certificateId"`
	SerialNumber  *string `json:"serialNumber"`
}

type BulkIssueResponse struct {
	IdempotencyKey string             `json:"idempotencyKey"`
	Replayed       bool               `json:"replayed"`
	CourseID       int64              `json:"courseId"`
	CourseTitle    string             `json:"courseTitle"`
	Summary        BulkIssueSummary   `json:"summary"`
	Outcomes       []BulkIssueOutcome `json:"outcomes"`
}

type eligibilityRow struct {
	EnrollmentID     int64
	LearnerID        int64
	LearnerName      string
	EnrollmentStatus string
	ExistingCertID   sql.NullInt64
	ExistingSerial   sql.NullString
}

func computeBulkIssueHash(courseID int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("bulk-issue|courseId=%d", courseID)))
	return hex.EncodeToString(sum[:])
}

func strPtr(s string) *string { return &s }

// BulkIssue handles POST /api/certificates/bulk-issue (A1, A2, A3, A4, A5).
func (h *Handler) BulkIssue(c *gin.Context) {
	actor := MustActor(c)

	idemKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idemKey == "" || len(idemKey) > 128 {
		WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Missing or invalid Idempotency-Key header (1..128 characters required)")
		return
	}

	var req BulkIssueRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.CourseID <= 0 {
		WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Invalid request body; positive courseId is required")
		return
	}

	ctx := c.Request.Context()
	requestHash := computeBulkIssueHash(req.CourseID)

	// Step 1: Fast-path lookup (outside tx) — A2 replay & A3 conflict checked BEFORE course lookup.
	if handled := h.tryReplayIdempotency(c, ctx, actor.TenantID, idemKey, requestHash); handled {
		return
	}

	// Step 2: Tenant course check (outside tx) — A1 non-revealing 404 creates zero rows.
	var courseTitle string
	err := h.SQLDB.QueryRowContext(ctx,
		`SELECT title FROM courses WHERE tenant_id = ? AND id = ?`,
		actor.TenantID, req.CourseID,
	).Scan(&courseTitle)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			WriteError(c, http.StatusNotFound, "NOT_FOUND", "Course not found")
			return
		}
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to verify course")
		return
	}

	// Step 3: Single ACID transaction with InnoDB unique-key lock-and-replay (retry up to 3x on deadlock 1213).
	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		resp, status, err := h.executeBulkIssueTx(ctx, actor, idemKey, requestHash, req.CourseID, courseTitle)
		switch status {
		case bulkTxSuccess:
			c.JSON(http.StatusOK, resp)
			return
		case bulkTxDuplicateKey:
			// Loser of concurrent insert: fresh autocommit SELECT (outside REPEATABLE READ snapshot).
			if handled := h.tryReplayIdempotency(c, ctx, actor.TenantID, idemKey, requestHash); handled {
				return
			}
			// Winner rolled back right after we saw 1062 — retry cleanly.
			time.Sleep(time.Duration(attempt+1) * 15 * time.Millisecond)
			continue
		case bulkTxDeadlock:
			time.Sleep(time.Duration(attempt+1) * 25 * time.Millisecond)
			continue
		default:
			WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", fmt.Sprintf("Bulk issue failed: %v", err))
			return
		}
	}

	WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Bulk issue failed after retrying concurrent transaction conflicts")
}

type bulkTxStatus int

const (
	bulkTxSuccess bulkTxStatus = iota
	bulkTxDuplicateKey
	bulkTxDeadlock
	bulkTxError
)

func (h *Handler) tryReplayIdempotency(c *gin.Context, ctx context.Context, tenantID, idemKey, requestHash string) bool {
	var storedHash, storedBody string
	err := h.SQLDB.QueryRowContext(ctx,
		`SELECT request_hash, response_body FROM idempotency_records WHERE tenant_id = ? AND idempotency_key = ?`,
		tenantID, idemKey,
	).Scan(&storedHash, &storedBody)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false
		}
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to check idempotency record")
		return true
	}

	if storedHash != requestHash {
		WriteError(c, http.StatusConflict, "CONFLICT", "Idempotency-Key was already used with a different request payload")
		return true
	}

	var resp BulkIssueResponse
	if err := json.Unmarshal([]byte(storedBody), &resp); err != nil {
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to decode stored idempotent response")
		return true
	}
	if resp.Outcomes == nil {
		resp.Outcomes = []BulkIssueOutcome{}
	}
	resp.Replayed = true
	c.JSON(http.StatusOK, resp)
	return true
}

func (h *Handler) executeBulkIssueTx(
	ctx context.Context,
	actor actors.Actor,
	idemKey, requestHash string,
	courseID int64,
	courseTitle string,
) (BulkIssueResponse, bulkTxStatus, error) {
	tx, err := h.SQLDB.BeginTx(ctx, nil)
	if err != nil {
		return BulkIssueResponse{}, bulkTxError, err
	}
	defer func() { _ = tx.Rollback() }()

	nowUTC := time.Now().UTC().Truncate(time.Millisecond)

	// Acquire unique-key lock in InnoDB; concurrent callers with the same (tenant_id, idempotency_key)
	// wait on this row lock until commit/rollback.
	_, err = tx.ExecContext(ctx,
		`INSERT INTO idempotency_records (tenant_id, idempotency_key, request_hash, response_body, created_at)
		 VALUES (?, ?, ?, '', ?)`,
		actor.TenantID, idemKey, requestHash, nowUTC,
	)
	if err != nil {
		if isMySQLError(err, 1062) {
			return BulkIssueResponse{}, bulkTxDuplicateKey, nil
		}
		if isMySQLError(err, 1213) {
			return BulkIssueResponse{}, bulkTxDeadlock, err
		}
		return BulkIssueResponse{}, bulkTxError, err
	}

	// Eligibility query (A4): index-friendly scan ordered by e.learner_id ASC.
	rows, err := tx.QueryContext(ctx,
		`SELECT
			e.id            AS enrollment_id,
			e.learner_id,
			l.name          AS learner_name,
			e.status        AS enrollment_status,
			c.id            AS existing_cert_id,
			c.serial_number AS existing_serial
		FROM enrollments e
		JOIN learners l
			ON l.id = e.learner_id AND l.tenant_id = e.tenant_id
		LEFT JOIN certificates c
			ON c.tenant_id = e.tenant_id AND c.enrollment_id = e.id
		WHERE e.tenant_id = ? AND e.course_id = ?
		ORDER BY e.learner_id ASC`,
		actor.TenantID, courseID,
	)
	if err != nil {
		if isMySQLError(err, 1213) {
			return BulkIssueResponse{}, bulkTxDeadlock, err
		}
		return BulkIssueResponse{}, bulkTxError, err
	}

	var candidates []eligibilityRow
	for rows.Next() {
		var r eligibilityRow
		if scanErr := rows.Scan(
			&r.EnrollmentID,
			&r.LearnerID,
			&r.LearnerName,
			&r.EnrollmentStatus,
			&r.ExistingCertID,
			&r.ExistingSerial,
		); scanErr != nil {
			_ = rows.Close()
			return BulkIssueResponse{}, bulkTxError, scanErr
		}
		candidates = append(candidates, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return BulkIssueResponse{}, bulkTxError, err
	}
	_ = rows.Close()

	issuedAtUTC := time.Now().UTC().Truncate(time.Millisecond)
	issuedLocalDate := actors.FormatLocalDate(issuedAtUTC, actor.Location)
	tenantPrefix := strings.ToUpper(actor.TenantID)

	outcomes := make([]BulkIssueOutcome, 0, len(candidates))
	summary := BulkIssueSummary{
		Total: len(candidates),
	}

	for _, cand := range candidates {
		if cand.ExistingCertID.Valid {
			certID := cand.ExistingCertID.Int64
			serial := cand.ExistingSerial.String
			summary.Skipped++
			outcomes = append(outcomes, BulkIssueOutcome{
				LearnerID:     cand.LearnerID,
				LearnerName:   cand.LearnerName,
				Outcome:       "skipped",
				Reason:        strPtr("already_certified"),
				CertificateID: &certID,
				SerialNumber:  &serial,
			})
			continue
		}

		if cand.EnrollmentStatus != "COMPLETED" {
			summary.Skipped++
			outcomes = append(outcomes, BulkIssueOutcome{
				LearnerID:     cand.LearnerID,
				LearnerName:   cand.LearnerName,
				Outcome:       "skipped",
				Reason:        strPtr("enrollment_incomplete"),
				CertificateID: nil,
				SerialNumber:  nil,
			})
			continue
		}

		serial := fmt.Sprintf("CERT-%s-E%d", tenantPrefix, cand.EnrollmentID)
		res, execErr := tx.ExecContext(ctx,
			`INSERT IGNORE INTO certificates
				(tenant_id, course_id, learner_id, enrollment_id, serial_number, learner_name, course_title, status, issued_at_utc, issued_local_date)
			 VALUES (?, ?, ?, ?, ?, ?, ?, 'ACTIVE', ?, ?)`,
			actor.TenantID, courseID, cand.LearnerID, cand.EnrollmentID,
			serial, cand.LearnerName, courseTitle,
			issuedAtUTC, issuedLocalDate,
		)
		if execErr != nil {
			if isMySQLError(execErr, 1213) {
				return BulkIssueResponse{}, bulkTxDeadlock, execErr
			}
			return BulkIssueResponse{}, bulkTxError, execErr
		}

		affected, err := res.RowsAffected()
		if err != nil {
			return BulkIssueResponse{}, bulkTxError, err
		}

		if affected == 1 {
			certID, err := res.LastInsertId()
			if err != nil {
				return BulkIssueResponse{}, bulkTxError, err
			}

			if _, err := tx.ExecContext(ctx,
				`INSERT INTO audit_events (tenant_id, certificate_id, actor, event_type, created_at)
				 VALUES (?, ?, ?, 'ISSUED', ?)`,
				actor.TenantID, certID, actor.Email, issuedAtUTC,
			); err != nil {
				if isMySQLError(err, 1213) {
					return BulkIssueResponse{}, bulkTxDeadlock, err
				}
				return BulkIssueResponse{}, bulkTxError, err
			}

			serialCopy := serial
			summary.Issued++
			outcomes = append(outcomes, BulkIssueOutcome{
				LearnerID:     cand.LearnerID,
				LearnerName:   cand.LearnerName,
				Outcome:       "issued",
				Reason:        nil,
				CertificateID: &certID,
				SerialNumber:  &serialCopy,
			})
			continue
		}

		// RowsAffected == 0: certified concurrently under a different idempotency key.
		// Use FOR SHARE so InnoDB performs a current read rather than reading the stale REPEATABLE READ snapshot.
		var existingID int64
		var existingSerial string
		if err := tx.QueryRowContext(ctx,
			`SELECT id, serial_number FROM certificates WHERE tenant_id = ? AND enrollment_id = ? FOR SHARE`,
			actor.TenantID, cand.EnrollmentID,
		).Scan(&existingID, &existingSerial); err != nil {
			return BulkIssueResponse{}, bulkTxError, err
		}

		summary.Skipped++
		outcomes = append(outcomes, BulkIssueOutcome{
			LearnerID:     cand.LearnerID,
			LearnerName:   cand.LearnerName,
			Outcome:       "skipped",
			Reason:        strPtr("already_certified"),
			CertificateID: &existingID,
			SerialNumber:  &existingSerial,
		})
	}

	resp := BulkIssueResponse{
		IdempotencyKey: idemKey,
		Replayed:       false,
		CourseID:       courseID,
		CourseTitle:    courseTitle,
		Summary:        summary,
		Outcomes:       outcomes,
	}

	payloadBytes, err := json.Marshal(resp)
	if err != nil {
		return BulkIssueResponse{}, bulkTxError, err
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE idempotency_records SET response_body = ? WHERE tenant_id = ? AND idempotency_key = ?`,
		string(payloadBytes), actor.TenantID, idemKey,
	); err != nil {
		if isMySQLError(err, 1213) {
			return BulkIssueResponse{}, bulkTxDeadlock, err
		}
		return BulkIssueResponse{}, bulkTxError, err
	}

	if err := tx.Commit(); err != nil {
		if isMySQLError(err, 1213) {
			return BulkIssueResponse{}, bulkTxDeadlock, err
		}
		return BulkIssueResponse{}, bulkTxError, err
	}

	return resp, bulkTxSuccess, nil
}
