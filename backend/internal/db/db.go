package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const DefaultMySQLDSN = "cert_user:cert_pass@tcp(127.0.0.1:3306)/cert_admin?parseTime=true&loc=UTC&charset=utf8mb4"

// Open opens a GORM + MySQL connection pool configured for concurrent list/export workloads.
func Open(dsn string) (*gorm.DB, *sql.DB, error) {
	gormDB, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, nil, err
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		return nil, nil, err
	}

	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, nil, err
	}

	return gormDB, sqlDB, nil
}

// OpenWithRetry retries connecting to MySQL until it succeeds or maxWait expires.
func OpenWithRetry(ctx context.Context, dsn string, maxWait time.Duration) (*gorm.DB, *sql.DB, error) {
	deadline := time.Now().Add(maxWait)
	var lastErr error

	for {
		gormDB, sqlDB, err := Open(dsn)
		if err == nil {
			return gormDB, sqlDB, nil
		}
		lastErr = err

		if time.Now().After(deadline) {
			return nil, nil, fmt.Errorf("failed to connect to MySQL within %s: %w", maxWait, lastErr)
		}

		select {
		case <-ctx.Done():
			return nil, nil, errors.Join(ctx.Err(), lastErr)
		case <-time.After(1 * time.Second):
		}
	}
}
