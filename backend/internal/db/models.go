package db

import "time"

type Course struct {
	ID       int64  `gorm:"column:id;primaryKey;autoIncrement"`
	TenantID string `gorm:"column:tenant_id"`
	Title    string `gorm:"column:title"`
}

func (Course) TableName() string { return "courses" }

type Learner struct {
	ID       int64  `gorm:"column:id;primaryKey;autoIncrement"`
	TenantID string `gorm:"column:tenant_id"`
	Name     string `gorm:"column:name"`
	Email    string `gorm:"column:email"`
}

func (Learner) TableName() string { return "learners" }

type Enrollment struct {
	ID        int64  `gorm:"column:id;primaryKey;autoIncrement"`
	TenantID  string `gorm:"column:tenant_id"`
	CourseID  int64  `gorm:"column:course_id"`
	LearnerID int64  `gorm:"column:learner_id"`
	Status    string `gorm:"column:status"`
}

func (Enrollment) TableName() string { return "enrollments" }

type Certificate struct {
	ID              int64      `gorm:"column:id;primaryKey;autoIncrement"`
	TenantID        string     `gorm:"column:tenant_id"`
	CourseID        *int64     `gorm:"column:course_id"`
	LearnerID       *int64     `gorm:"column:learner_id"`
	EnrollmentID    *int64     `gorm:"column:enrollment_id"`
	SerialNumber    string     `gorm:"column:serial_number"`
	LearnerName     string     `gorm:"column:learner_name"`
	CourseTitle     string     `gorm:"column:course_title"`
	Status          string     `gorm:"column:status"`
	IssuedAtUTC     time.Time  `gorm:"column:issued_at_utc"`
	IssuedLocalDate string     `gorm:"column:issued_local_date"`
	RevokedAtUTC    *time.Time `gorm:"column:revoked_at_utc"`
}

func (Certificate) TableName() string { return "certificates" }

type AuditEvent struct {
	ID            int64     `gorm:"column:id;primaryKey;autoIncrement"`
	TenantID      string    `gorm:"column:tenant_id"`
	CertificateID int64     `gorm:"column:certificate_id"`
	Actor         string    `gorm:"column:actor"`
	EventType     string    `gorm:"column:event_type"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (AuditEvent) TableName() string { return "audit_events" }

type IdempotencyRecord struct {
	ID             int64     `gorm:"column:id;primaryKey;autoIncrement"`
	TenantID       string    `gorm:"column:tenant_id"`
	IdempotencyKey string    `gorm:"column:idempotency_key"`
	RequestHash    string    `gorm:"column:request_hash"`
	ResponseBody   string    `gorm:"column:response_body"`
	CreatedAt      time.Time `gorm:"column:created_at"`
}

func (IdempotencyRecord) TableName() string { return "idempotency_records" }
