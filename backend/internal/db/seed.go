package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"certificate-admin-console/backend/internal/actors"
)

// SeedDemo idempotently seeds the quick-start demo data for both East and West tenants.
// Safe to run on every server startup without duplicating rows or altering existing certificates/audit events.
func SeedDemo(ctx context.Context, sqlDB *sql.DB) error {
	// Canonical A5 reference timestamp: 2026-01-10T13:30:00Z
	// East (Australia/Sydney, AEDT UTC+11) -> 2026-01-11 00:30 (issued_local_date = 2026-01-11)
	// West (Australia/Perth, AWST UTC+8)   -> 2026-01-10 21:30 (issued_local_date = 2026-01-10)
	demoIssuedAt := time.Date(2026, time.January, 10, 13, 30, 0, 0, time.UTC)

	eastActor, ok := actors.LookupByTenant("east")
	if !ok {
		return fmt.Errorf("missing east actor definition")
	}
	westActor, ok := actors.LookupByTenant("west")
	if !ok {
		return fmt.Errorf("missing west actor definition")
	}

	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin seed tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// --- East Tenant ---
	eastSafetyID, err := ensureCourse(ctx, tx, "east", "Safety 101")
	if err != nil {
		return err
	}
	eastPrivacyID, err := ensureCourse(ctx, tx, "east", "Data Privacy 201")
	if err != nil {
		return err
	}

	eastAlexID, err := ensureLearner(ctx, tx, "east", "Alex Lee", "alex.lee@east.test")
	if err != nil {
		return err
	}
	eastJordanID, err := ensureLearner(ctx, tx, "east", "Jordan Park", "jordan.park@east.test")
	if err != nil {
		return err
	}
	eastMayaID, err := ensureLearner(ctx, tx, "east", "Maya Chen", "maya.chen@east.test")
	if err != nil {
		return err
	}
	eastSamID, err := ensureLearner(ctx, tx, "east", "Sam Rivera", "sam.rivera@east.test")
	if err != nil {
		return err
	}

	eastAlexEnrollID, err := ensureEnrollment(ctx, tx, "east", eastSafetyID, eastAlexID, "COMPLETED")
	if err != nil {
		return err
	}
	if _, err := ensureEnrollment(ctx, tx, "east", eastSafetyID, eastJordanID, "COMPLETED"); err != nil {
		return err
	}
	if _, err := ensureEnrollment(ctx, tx, "east", eastSafetyID, eastMayaID, "COMPLETED"); err != nil {
		return err
	}
	if _, err := ensureEnrollment(ctx, tx, "east", eastSafetyID, eastSamID, "INCOMPLETE"); err != nil {
		return err
	}

	// Data Privacy 201 enrollments (enables testing A3 key reuse with a different valid course)
	if _, err := ensureEnrollment(ctx, tx, "east", eastPrivacyID, eastJordanID, "COMPLETED"); err != nil {
		return err
	}
	if _, err := ensureEnrollment(ctx, tx, "east", eastPrivacyID, eastSamID, "INCOMPLETE"); err != nil {
		return err
	}

	// East pre-existing certificate for Alex Lee in Safety 101
	eastCertID, err := ensureSeedCertificate(
		ctx, tx,
		"east", eastSafetyID, eastAlexID, eastAlexEnrollID,
		"CERT-EAST-000001", "Alex Lee", "Safety 101",
		demoIssuedAt, actors.FormatLocalDate(demoIssuedAt, eastActor.Location),
	)
	if err != nil {
		return err
	}
	if err := ensureAuditEvent(ctx, tx, "east", eastCertID, eastActor.Email, "ISSUED", demoIssuedAt); err != nil {
		return err
	}

	// --- West Tenant ---
	westSafetyID, err := ensureCourse(ctx, tx, "west", "Safety 101")
	if err != nil {
		return err
	}

	westAlexID, err := ensureLearner(ctx, tx, "west", "Alex Lee", "alex.lee@west.test")
	if err != nil {
		return err
	}
	westLiamID, err := ensureLearner(ctx, tx, "west", "Liam Brooks", "liam.brooks@west.test")
	if err != nil {
		return err
	}
	westChloeID, err := ensureLearner(ctx, tx, "west", "Chloe Kim", "chloe.kim@west.test")
	if err != nil {
		return err
	}

	westAlexEnrollID, err := ensureEnrollment(ctx, tx, "west", westSafetyID, westAlexID, "COMPLETED")
	if err != nil {
		return err
	}
	if _, err := ensureEnrollment(ctx, tx, "west", westSafetyID, westLiamID, "COMPLETED"); err != nil {
		return err
	}
	if _, err := ensureEnrollment(ctx, tx, "west", westSafetyID, westChloeID, "INCOMPLETE"); err != nil {
		return err
	}

	// West pre-existing certificate for Alex Lee in Safety 101
	westCertID, err := ensureSeedCertificate(
		ctx, tx,
		"west", westSafetyID, westAlexID, westAlexEnrollID,
		"CERT-WEST-000001", "Alex Lee", "Safety 101",
		demoIssuedAt, actors.FormatLocalDate(demoIssuedAt, westActor.Location),
	)
	if err != nil {
		return err
	}
	if err := ensureAuditEvent(ctx, tx, "west", westCertID, westActor.Email, "ISSUED", demoIssuedAt); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit seed tx: %w", err)
	}
	return nil
}

func ensureCourse(ctx context.Context, tx *sql.Tx, tenantID, title string) (int64, error) {
	if _, err := tx.ExecContext(ctx,
		`INSERT IGNORE INTO courses (tenant_id, title) VALUES (?, ?)`,
		tenantID, title,
	); err != nil {
		return 0, fmt.Errorf("insert course %s/%s: %w", tenantID, title, err)
	}
	var id int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM courses WHERE tenant_id = ? AND title = ?`,
		tenantID, title,
	).Scan(&id); err != nil {
		return 0, fmt.Errorf("select course %s/%s: %w", tenantID, title, err)
	}
	return id, nil
}

func ensureLearner(ctx context.Context, tx *sql.Tx, tenantID, name, email string) (int64, error) {
	if _, err := tx.ExecContext(ctx,
		`INSERT IGNORE INTO learners (tenant_id, name, email) VALUES (?, ?, ?)`,
		tenantID, name, email,
	); err != nil {
		return 0, fmt.Errorf("insert learner %s/%s: %w", tenantID, email, err)
	}
	var id int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM learners WHERE tenant_id = ? AND email = ?`,
		tenantID, email,
	).Scan(&id); err != nil {
		return 0, fmt.Errorf("select learner %s/%s: %w", tenantID, email, err)
	}
	return id, nil
}

func ensureEnrollment(ctx context.Context, tx *sql.Tx, tenantID string, courseID, learnerID int64, status string) (int64, error) {
	if _, err := tx.ExecContext(ctx,
		`INSERT IGNORE INTO enrollments (tenant_id, course_id, learner_id, status) VALUES (?, ?, ?, ?)`,
		tenantID, courseID, learnerID, status,
	); err != nil {
		return 0, fmt.Errorf("insert enrollment %s/%d/%d: %w", tenantID, courseID, learnerID, err)
	}
	var id int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM enrollments WHERE tenant_id = ? AND course_id = ? AND learner_id = ?`,
		tenantID, courseID, learnerID,
	).Scan(&id); err != nil {
		return 0, fmt.Errorf("select enrollment %s/%d/%d: %w", tenantID, courseID, learnerID, err)
	}
	return id, nil
}

func ensureSeedCertificate(
	ctx context.Context,
	tx *sql.Tx,
	tenantID string,
	courseID, learnerID, enrollmentID int64,
	serialNumber, learnerName, courseTitle string,
	issuedAtUTC time.Time,
	issuedLocalDate string,
) (int64, error) {
	if _, err := tx.ExecContext(ctx,
		`INSERT IGNORE INTO certificates
			(tenant_id, course_id, learner_id, enrollment_id, serial_number, learner_name, course_title, status, issued_at_utc, issued_local_date)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 'ACTIVE', ?, ?)`,
		tenantID, courseID, learnerID, enrollmentID,
		serialNumber, learnerName, courseTitle,
		issuedAtUTC.UTC(), issuedLocalDate,
	); err != nil {
		return 0, fmt.Errorf("insert seed certificate %s: %w", serialNumber, err)
	}
	var id int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM certificates WHERE tenant_id = ? AND enrollment_id = ?`,
		tenantID, enrollmentID,
	).Scan(&id); err != nil {
		return 0, fmt.Errorf("select seed certificate %s: %w", serialNumber, err)
	}
	return id, nil
}

func ensureAuditEvent(ctx context.Context, tx *sql.Tx, tenantID string, certID int64, actorEmail, eventType string, createdAt time.Time) error {
	if _, err := tx.ExecContext(ctx,
		`INSERT IGNORE INTO audit_events (tenant_id, certificate_id, actor, event_type, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		tenantID, certID, actorEmail, eventType, createdAt.UTC(),
	); err != nil {
		return fmt.Errorf("insert seed audit event cert=%d type=%s: %w", certID, eventType, err)
	}
	return nil
}
