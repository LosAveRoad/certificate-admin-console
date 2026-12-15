package db

import (
	"context"
	"database/sql"
	"fmt"
)

// schemaStatements defines the exact 6-table schema from docs/design.md.
var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS courses (
		id        BIGINT AUTO_INCREMENT PRIMARY KEY,
		tenant_id VARCHAR(32)  NOT NULL,
		title     VARCHAR(255) NOT NULL,
		UNIQUE KEY uk_courses_tenant_title (tenant_id, title)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS learners (
		id        BIGINT AUTO_INCREMENT PRIMARY KEY,
		tenant_id VARCHAR(32)  NOT NULL,
		name      VARCHAR(255) NOT NULL,
		email     VARCHAR(255) NOT NULL,
		UNIQUE KEY uk_learners_tenant_email (tenant_id, email)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS enrollments (
		id         BIGINT AUTO_INCREMENT PRIMARY KEY,
		tenant_id  VARCHAR(32) NOT NULL,
		course_id  BIGINT      NOT NULL,
		learner_id BIGINT      NOT NULL,
		status     VARCHAR(16) NOT NULL,
		UNIQUE KEY uk_enrollments_tenant_course_learner (tenant_id, course_id, learner_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS certificates (
		id                BIGINT AUTO_INCREMENT PRIMARY KEY,
		tenant_id         VARCHAR(32)  NOT NULL,
		course_id         BIGINT       NULL,
		learner_id        BIGINT       NULL,
		enrollment_id     BIGINT       NULL,
		serial_number     VARCHAR(64)  NOT NULL,
		learner_name      VARCHAR(255) NOT NULL,
		course_title      VARCHAR(255) NOT NULL,
		status            VARCHAR(16)  NOT NULL,
		issued_at_utc     DATETIME(3)  NOT NULL,
		issued_local_date CHAR(10)     NOT NULL,
		revoked_at_utc    DATETIME(3)  NULL,
		UNIQUE KEY uk_certs_tenant_enrollment (tenant_id, enrollment_id),
		UNIQUE KEY uk_certs_serial (serial_number),
		KEY idx_certs_tenant_date (tenant_id, issued_local_date, id),
		KEY idx_certs_tenant_learner (tenant_id, learner_name, id),
		KEY idx_certs_tenant_serial (tenant_id, serial_number, id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS audit_events (
		id             BIGINT AUTO_INCREMENT PRIMARY KEY,
		tenant_id      VARCHAR(32)  NOT NULL,
		certificate_id BIGINT       NOT NULL,
		actor          VARCHAR(128) NOT NULL,
		event_type     VARCHAR(16)  NOT NULL,
		created_at     DATETIME(3)  NOT NULL,
		UNIQUE KEY uk_audit_cert_event (certificate_id, event_type)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,

	`CREATE TABLE IF NOT EXISTS idempotency_records (
		id              BIGINT AUTO_INCREMENT PRIMARY KEY,
		tenant_id       VARCHAR(32)  NOT NULL,
		idempotency_key VARCHAR(128) NOT NULL,
		request_hash    CHAR(64)     NOT NULL,
		response_body   MEDIUMTEXT   NOT NULL,
		created_at      DATETIME(3)  NOT NULL,
		UNIQUE KEY uk_idem_tenant_key (tenant_id, idempotency_key)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
}

// InitSchema applies the 6-table DDL idempotently.
func InitSchema(ctx context.Context, sqlDB *sql.DB) error {
	for i, stmt := range schemaStatements {
		if _, err := sqlDB.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("failed executing schema statement %d: %w", i, err)
		}
	}
	return nil
}
