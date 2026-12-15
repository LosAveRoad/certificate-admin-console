package main

import (
	"context"
	"flag"
	"log"
	"os"
	"strings"
	"time"

	"certificate-admin-console/backend/internal/db"
)

func main() {
	tenant := flag.String("tenant", "east", "Target tenant ID (east or west)")
	count := flag.Int("count", 100000, "Number of synthetic certificates to insert")
	clean := flag.Bool("clean", false, "Delete synthetic CERT-BULK-% rows for the target tenant and exit")
	flag.Parse()

	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		dsn = db.DefaultMySQLDSN
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	_, sqlDB, err := db.OpenWithRetry(ctx, dsn, 30*time.Second)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	if err := db.InitSchema(ctx, sqlDB); err != nil {
		log.Fatalf("schema initialization failed: %v", err)
	}

	start := time.Now()
	if *clean {
		deleted, err := db.CleanSyntheticCertificates(ctx, sqlDB, *tenant)
		if err != nil {
			log.Fatalf("clean failed: %v", err)
		}
		log.Printf("Cleaned %d synthetic certificates for tenant=%s in %s", deleted, *tenant, time.Since(start).Round(time.Millisecond))
		return
	}

	inserted, err := db.SeedSyntheticCertificates(ctx, sqlDB, *tenant, *count)
	if err != nil {
		log.Fatalf("seed100k failed: %v", err)
	}
	log.Printf("Seeded %d synthetic certificates for tenant=%s in %s", inserted, *tenant, time.Since(start).Round(time.Millisecond))
}
