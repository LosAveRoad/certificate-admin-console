package handlers

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"certificate-admin-console/backend/internal/actors"
)

type RevokeResponse struct {
	CertificateDetailResponse
	AlreadyRevoked bool `json:"alreadyRevoked"`
}

// RevokeCertificate handles POST /api/certificates/:id/revoke (A1, A7).
func (h *Handler) RevokeCertificate(c *gin.Context) {
	actor := MustActor(c)

	certID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || certID <= 0 {
		WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Invalid certificate id")
		return
	}

	ctx := c.Request.Context()

	var alreadyRevoked bool
	var found bool

	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		var txErr error
		alreadyRevoked, found, txErr = h.executeRevokeTx(ctx, actor, certID)
		if txErr == nil {
			break
		}
		if isMySQLError(txErr, 1213) && attempt < maxAttempts-1 {
			time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
			continue
		}
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to revoke certificate")
		return
	}

	if !found {
		WriteError(c, http.StatusNotFound, "NOT_FOUND", "Certificate not found")
		return
	}

	detail, err := h.loadCertificateDetail(ctx, actor, certID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			WriteError(c, http.StatusNotFound, "NOT_FOUND", "Certificate not found")
			return
		}
		WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load revoked certificate")
		return
	}

	c.JSON(http.StatusOK, RevokeResponse{
		CertificateDetailResponse: detail,
		AlreadyRevoked:            alreadyRevoked,
	})
}

func (h *Handler) executeRevokeTx(ctx context.Context, actor actors.Actor, certID int64) (alreadyRevoked bool, found bool, err error) {
	tx, err := h.SQLDB.BeginTx(ctx, nil)
	if err != nil {
		return false, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	var status string
	err = tx.QueryRowContext(ctx,
		`SELECT id, status FROM certificates WHERE tenant_id = ? AND id = ? FOR UPDATE`,
		actor.TenantID, certID,
	).Scan(&id, &status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, false, nil
		}
		return false, false, err
	}

	if status == "REVOKED" {
		if err := tx.Commit(); err != nil {
			return false, true, err
		}
		return true, true, nil
	}

	nowUTC := time.Now().UTC().Truncate(time.Millisecond)
	if _, err := tx.ExecContext(ctx,
		`UPDATE certificates SET status = 'REVOKED', revoked_at_utc = ? WHERE id = ? AND tenant_id = ?`,
		nowUTC, certID, actor.TenantID,
	); err != nil {
		return false, true, err
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO audit_events (tenant_id, certificate_id, actor, event_type, created_at)
		 VALUES (?, ?, ?, 'REVOKED', ?)`,
		actor.TenantID, certID, actor.Email, nowUTC,
	); err != nil {
		return false, true, err
	}

	if err := tx.Commit(); err != nil {
		return false, true, err
	}
	return false, true, nil
}
