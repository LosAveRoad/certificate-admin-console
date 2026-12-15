package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"certificate-admin-console/backend/internal/actors"
)

const syntheticBatchSize = 2000

// CleanSyntheticCertificates deletes only synthetic CERT-BULK-<TENANT>-% rows for the given tenant,
// leaving all default demo certificates and enrollments untouched.
func CleanSyntheticCertificates(ctx context.Context, sqlDB *sql.DB, tenantID string) (int64, error) {
	prefix := fmt.Sprintf("CERT-BULK-%s-%%", strings.ToUpper(tenantID))
	res, err := sqlDB.ExecContext(ctx,
		`DELETE FROM certificates WHERE tenant_id = ? AND serial_number LIKE ?`,
		tenantID, prefix,
	)
	if err != nil {
		return 0, fmt.Errorf("clean synthetic certificates for tenant %s: %w", tenantID, err)
	}
	affected, _ := res.RowsAffected()
	return affected, nil
}

// SeedSyntheticCertificates idempotently replaces synthetic CERT-BULK-<TENANT>-% rows for a tenant
// with exactly `count` rows using 2,000-row batched multi-value INSERTs.
func SeedSyntheticCertificates(ctx context.Context, sqlDB *sql.DB, tenantID string, count int) (int, error) {
	actor, ok := actors.LookupByTenant(tenantID)
	if !ok {
		return 0, fmt.Errorf("unknown tenant %q (expected east or west)", tenantID)
	}
	if count < 0 {
		return 0, fmt.Errorf("count must be >= 0, got %d", count)
	}

	if _, err := CleanSyntheticCertificates(ctx, sqlDB, tenantID); err != nil {
		return 0, err
	}
	if count == 0 {
		return 0, nil
	}

	tenantUpper := strings.ToUpper(tenantID)
	courses := []string{"Safety 101", "Data Privacy 201", "Compliance Foundations"}
	baseDate := time.Date(2025, time.December, 1, 0, 0, 0, 0, time.UTC)

	// Pre-compute the 30*24 timestamp slots to avoid repeated timezone conversions across 100k rows.
	type timeSlot struct {
		utc       time.Time
		localDate string
	}
	slots := make([]timeSlot, 30*24)
	for d := 0; d < 30; d++ {
		for h := 0; h < 24; h++ {
			ts := baseDate.AddDate(0, 0, d).Add(time.Duration(h) * time.Hour)
			slots[d*24+h] = timeSlot{
				utc:       ts,
				localDate: actors.FormatLocalDate(ts, actor.Location),
			}
		}
	}

	inserted := 0
	for start := 0; start < count; start += syntheticBatchSize {
		end := start + syntheticBatchSize
		if end > count {
			end = count
		}
		batchLen := end - start

		var sb strings.Builder
		sb.Grow(batchLen*42 + 180)
		sb.WriteString(`INSERT INTO certificates (tenant_id, course_id, learner_id, enrollment_id, serial_number, learner_name, course_title, status, issued_at_utc, issued_local_date) VALUES `)

		args := make([]any, 0, batchLen*7)
		for i := start; i < end; i++ {
			if i > start {
				sb.WriteByte(',')
			}
			sb.WriteString(`(?,NULL,NULL,NULL,?,?,?,'ACTIVE',?,?)`)

			serial := fmt.Sprintf("CERT-BULK-%s-%06d", tenantUpper, i+1)
			learnerName := fmt.Sprintf("Bulk Learner %04d", (i%500)+1)
			courseTitle := courses[i%len(courses)]
			slot := slots[(i%30)*24+(i%24)]

			args = append(args,
				tenantID,
				serial,
				learnerName,
				courseTitle,
				slot.utc,
				slot.localDate,
			)
		}

		if _, err := sqlDB.ExecContext(ctx, sb.String(), args...); err != nil {
			return inserted, fmt.Errorf("insert synthetic batch [%d..%d): %w", start, end, err)
		}
		inserted += batchLen
	}

	return inserted, nil
}
