package server_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"certificate-admin-console/backend/internal/db"
	"certificate-admin-console/backend/internal/handlers"
	"certificate-admin-console/backend/internal/server"
)

const (
	defaultAdminDSN = "root:root_pass@tcp(127.0.0.1:3306)/?parseTime=true&loc=UTC&charset=utf8mb4"
	testDBName      = "cert_admin_test"
	eastToken       = "east-alice-token"
	westToken       = "west-bob-token"
)

type testEnv struct {
	gormDB *gorm.DB
	sqlDB  *sql.DB
	router *gin.Engine
	ts     *httptest.Server
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)

	adminDSN := strings.TrimSpace(os.Getenv("MYSQL_ADMIN_DSN"))
	if adminDSN == "" {
		adminDSN = defaultAdminDSN
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()

	// Wait up to 45s for MySQL to accept connections (e.g. while Docker container starts).
	var adminDB *sql.DB
	var lastErr error
	deadline := time.Now().Add(45 * time.Second)
	for {
		var err error
		adminDB, err = sql.Open("mysql", adminDSN)
		if err == nil {
			pingCtx, pingCancel := context.WithTimeout(ctx, 3*time.Second)
			err = adminDB.PingContext(pingCtx)
			pingCancel()
		}
		if err == nil {
			break
		}
		lastErr = err
		if adminDB != nil {
			_ = adminDB.Close()
		}
		if time.Now().After(deadline) {
			t.Fatalf("MySQL not reachable at MYSQL_ADMIN_DSN within 45s: %v", lastErr)
		}
		time.Sleep(1 * time.Second)
	}
	defer func() { _ = adminDB.Close() }()

	if _, err := adminDB.ExecContext(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`", testDBName)); err != nil {
		t.Fatalf("drop test database: %v", err)
	}
	if _, err := adminDB.ExecContext(ctx, fmt.Sprintf("CREATE DATABASE `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", testDBName)); err != nil {
		t.Fatalf("create test database: %v", err)
	}

	testDSN := strings.Replace(adminDSN, "/?", "/"+testDBName+"?", 1)
	if !strings.Contains(testDSN, "/"+testDBName) {
		t.Fatalf("could not construct test DSN from admin DSN %q", adminDSN)
	}

	gormDB, sqlDB, err := db.Open(testDSN)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}

	if err := db.InitSchema(ctx, sqlDB); err != nil {
		t.Fatalf("init schema: %v", err)
	}
	// Run SeedDemo twice to guarantee idempotency.
	if err := db.SeedDemo(ctx, sqlDB); err != nil {
		t.Fatalf("seed demo 1st run: %v", err)
	}
	if err := db.SeedDemo(ctx, sqlDB); err != nil {
		t.Fatalf("seed demo 2nd run: %v", err)
	}

	router := server.NewRouter(gormDB, sqlDB)
	ts := httptest.NewServer(router)

	t.Cleanup(func() {
		ts.Close()
		_ = sqlDB.Close()
	})

	return &testEnv{
		gormDB: gormDB,
		sqlDB:  sqlDB,
		router: router,
		ts:     ts,
	}
}

func (e *testEnv) doJSON(t *testing.T, method, path, token string, extraHeaders map[string]string, body any) (*http.Response, []byte) {
	t.Helper()
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, e.ts.URL+path, reqBody)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("X-Actor-Token", token)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := e.ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response %s %s: %v", method, path, err)
	}
	return resp, data
}

func (e *testEnv) findCourseID(t *testing.T, token, title string) int64 {
	t.Helper()
	resp, data := e.doJSON(t, http.MethodGet, "/api/courses", token, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list courses failed: %d %s", resp.StatusCode, string(data))
	}
	var parsed struct {
		Items []handlers.CourseItem `json:"items"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal courses: %v", err)
	}
	for _, c := range parsed.Items {
		if c.Title == title {
			return c.ID
		}
	}
	t.Fatalf("course %q not found for token %s", title, token)
	return 0
}

func (e *testEnv) findCertificateBySerial(t *testing.T, token, serial string) handlers.CertificateListItem {
	t.Helper()
	resp, data := e.doJSON(t, http.MethodGet, "/api/certificates?q="+serial, token, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list certs failed: %d %s", resp.StatusCode, string(data))
	}
	var parsed handlers.CertificateListResponse
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal certs: %v", err)
	}
	for _, item := range parsed.Items {
		if item.SerialNumber == serial {
			return item
		}
	}
	t.Fatalf("certificate %q not found for token %s", serial, token)
	return handlers.CertificateListItem{}
}

func TestAcceptanceSuite(t *testing.T) {
	env := setupTestEnv(t)

	t.Run("HealthActorsAndValidation", func(t *testing.T) {
		resp, data := env.doJSON(t, http.MethodGet, "/api/health", "", nil, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(data), `"status":"ok"`) {
			t.Fatalf("unexpected health response: %d %s", resp.StatusCode, string(data))
		}

		resp, data = env.doJSON(t, http.MethodGet, "/api/actors", "", nil, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("unexpected actors status: %d %s", resp.StatusCode, string(data))
		}
		var actorsResp struct {
			Actors []struct {
				Email    string `json:"email"`
				TenantID string `json:"tenantId"`
				Timezone string `json:"timezone"`
				Token    string `json:"token"`
			} `json:"actors"`
		}
		if err := json.Unmarshal(data, &actorsResp); err != nil || len(actorsResp.Actors) != 2 {
			t.Fatalf("expected 2 seeded actors, got: %s", string(data))
		}

		// Missing and invalid tokens -> 401 UNAUTHORIZED
		resp, data = env.doJSON(t, http.MethodGet, "/api/certificates", "", nil, nil)
		if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(string(data), `"UNAUTHORIZED"`) {
			t.Fatalf("expected 401 UNAUTHORIZED, got %d %s", resp.StatusCode, string(data))
		}
		resp, _ = env.doJSON(t, http.MethodGet, "/api/courses", "bad-token", nil, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for bad token, got %d", resp.StatusCode)
		}

		// Invalid query parameters -> 400 BAD_REQUEST
		for _, badPath := range []string{
			"/api/certificates?sortBy=evil_col",
			"/api/certificates?sortOrder=sideways",
			"/api/certificates?page=0",
			"/api/certificates?pageSize=101",
			"/api/certificates/export?sortBy=bad",
		} {
			resp, data = env.doJSON(t, http.MethodGet, badPath, eastToken, nil, nil)
			if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(data), `"BAD_REQUEST"`) {
				t.Fatalf("expected 400 for %s, got %d %s", badPath, resp.StatusCode, string(data))
			}
		}

		// Missing Idempotency-Key -> 400 BAD_REQUEST
		resp, data = env.doJSON(t, http.MethodPost, "/api/certificates/bulk-issue", eastToken, nil, map[string]any{"courseId": 1})
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(data), `"BAD_REQUEST"`) {
			t.Fatalf("expected 400 for missing Idempotency-Key, got %d %s", resp.StatusCode, string(data))
		}
	})

	t.Run("A1_StrictTenantIsolation", func(t *testing.T) {
		eastCert := env.findCertificateBySerial(t, eastToken, "CERT-EAST-000001")
		westCert := env.findCertificateBySerial(t, westToken, "CERT-WEST-000001")
		eastPrivacyCourseID := env.findCourseID(t, eastToken, "Data Privacy 201")

		// East list never includes West certs and vice versa.
		_, eastListBytes := env.doJSON(t, http.MethodGet, "/api/certificates", eastToken, nil, nil)
		if strings.Contains(string(eastListBytes), "CERT-WEST-") {
			t.Fatalf("East list leaked West certificate: %s", string(eastListBytes))
		}
		_, westListBytes := env.doJSON(t, http.MethodGet, "/api/certificates", westToken, nil, nil)
		if strings.Contains(string(westListBytes), "CERT-EAST-") {
			t.Fatalf("West list leaked East certificate: %s", string(westListBytes))
		}

		// Cross-tenant detail -> 404 NOT_FOUND
		resp, data := env.doJSON(t, http.MethodGet, fmt.Sprintf("/api/certificates/%d", eastCert.ID), westToken, nil, nil)
		if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(data), `"NOT_FOUND"`) {
			t.Fatalf("expected 404 on cross-tenant detail, got %d %s", resp.StatusCode, string(data))
		}
		resp, _ = env.doJSON(t, http.MethodGet, fmt.Sprintf("/api/certificates/%d", westCert.ID), eastToken, nil, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 on East fetching West cert, got %d", resp.StatusCode)
		}

		// Cross-tenant revoke -> 404 NOT_FOUND and leaves East cert ACTIVE with 1 audit event
		resp, _ = env.doJSON(t, http.MethodPost, fmt.Sprintf("/api/certificates/%d/revoke", eastCert.ID), westToken, nil, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 on cross-tenant revoke, got %d", resp.StatusCode)
		}
		resp, detailBytes := env.doJSON(t, http.MethodGet, fmt.Sprintf("/api/certificates/%d", eastCert.ID), eastToken, nil, nil)
		var eastDetail handlers.CertificateDetailResponse
		_ = json.Unmarshal(detailBytes, &eastDetail)
		if resp.StatusCode != http.StatusOK || eastDetail.Status != "ACTIVE" || len(eastDetail.AuditEvents) != 1 {
			t.Fatalf("cross-tenant revoke mutated East cert: %+v", eastDetail)
		}

		// Cross-tenant bulk-issue -> 404 NOT_FOUND, creating zero certs, audit events, or idempotency records
		var certsBefore, auditsBefore, idemsBefore int64
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM certificates`).Scan(&certsBefore)
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM audit_events`).Scan(&auditsBefore)
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM idempotency_records`).Scan(&idemsBefore)

		resp, data = env.doJSON(
			t, http.MethodPost, "/api/certificates/bulk-issue", westToken,
			map[string]string{"Idempotency-Key": "cross-tenant-attempt-1"},
			map[string]any{"courseId": eastPrivacyCourseID},
		)
		if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(data), `"NOT_FOUND"`) {
			t.Fatalf("expected 404 on cross-tenant bulk-issue, got %d %s", resp.StatusCode, string(data))
		}

		var certsAfter, auditsAfter, idemsAfter int64
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM certificates`).Scan(&certsAfter)
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM audit_events`).Scan(&auditsAfter)
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM idempotency_records`).Scan(&idemsAfter)
		if certsBefore != certsAfter || auditsBefore != auditsAfter || idemsBefore != idemsAfter {
			t.Fatalf("cross-tenant bulk-issue mutated DB: certs %d->%d, audits %d->%d, idems %d->%d",
				certsBefore, certsAfter, auditsBefore, auditsAfter, idemsBefore, idemsAfter)
		}
	})

	t.Run("A5_TenantLocalDateAndDST", func(t *testing.T) {
		eastCert := env.findCertificateBySerial(t, eastToken, "CERT-EAST-000001")
		westCert := env.findCertificateBySerial(t, westToken, "CERT-WEST-000001")

		if eastCert.IssuedAtUTC != "2026-01-10T13:30:00Z" ||
			eastCert.IssuedLocalDate != "2026-01-11" ||
			eastCert.IssuedLocalDateTime != "2026-01-11 00:30" {
			t.Fatalf("A5 East list mismatch: %+v", eastCert)
		}
		if westCert.IssuedAtUTC != "2026-01-10T13:30:00Z" ||
			westCert.IssuedLocalDate != "2026-01-10" ||
			westCert.IssuedLocalDateTime != "2026-01-10 21:30" {
			t.Fatalf("A5 West list mismatch: %+v", westCert)
		}

		// Verify detail endpoint local timestamps as well.
		_, eastDetailBytes := env.doJSON(t, http.MethodGet, fmt.Sprintf("/api/certificates/%d", eastCert.ID), eastToken, nil, nil)
		var eastDetail handlers.CertificateDetailResponse
		_ = json.Unmarshal(eastDetailBytes, &eastDetail)
		if eastDetail.IssuedLocalDate != "2026-01-11" || eastDetail.IssuedLocalDateTime != "2026-01-11 00:30" ||
			len(eastDetail.AuditEvents) != 1 || eastDetail.AuditEvents[0].CreatedLocalDateTime != "2026-01-11 00:30" {
			t.Fatalf("A5 East detail mismatch: %+v", eastDetail)
		}

		// Verify CSV export outputs tenant-local calendar date.
		_, eastCSV := env.doJSON(t, http.MethodGet, "/api/certificates/export", eastToken, nil, nil)
		if !strings.Contains(string(eastCSV), "Alex Lee,Safety 101,CERT-EAST-000001,2026-01-11") {
			t.Fatalf("A5 East CSV missing expected local date row:\n%s", string(eastCSV))
		}
		_, westCSV := env.doJSON(t, http.MethodGet, "/api/certificates/export", westToken, nil, nil)
		if !strings.Contains(string(westCSV), "Alex Lee,Safety 101,CERT-WEST-000001,2026-01-10") {
			t.Fatalf("A5 West CSV missing expected local date row:\n%s", string(westCSV))
		}
	})

	t.Run("A2_A4_BulkIssueSequentialReplayAndEligibility", func(t *testing.T) {
		eastSafetyID := env.findCourseID(t, eastToken, "Safety 101")
		idemKey := "idem-east-safety-seq-1"

		resp1, data1 := env.doJSON(
			t, http.MethodPost, "/api/certificates/bulk-issue", eastToken,
			map[string]string{"Idempotency-Key": idemKey},
			map[string]any{"courseId": eastSafetyID},
		)
		if resp1.StatusCode != http.StatusOK {
			t.Fatalf("first bulk-issue failed: %d %s", resp1.StatusCode, string(data1))
		}
		var body1 handlers.BulkIssueResponse
		if err := json.Unmarshal(data1, &body1); err != nil {
			t.Fatalf("unmarshal body1: %v", err)
		}
		if body1.Replayed {
			t.Fatalf("expected replayed=false on first call")
		}
		if body1.Summary.Total != 4 || body1.Summary.Issued != 2 || body1.Summary.Skipped != 2 || body1.Summary.Failed != 0 {
			t.Fatalf("unexpected summary: %+v", body1.Summary)
		}

		// Verify per-learner outcomes (A4).
		byName := map[string]handlers.BulkIssueOutcome{}
		for _, o := range body1.Outcomes {
			byName[o.LearnerName] = o
		}
		if byName["Alex Lee"].Outcome != "skipped" || byName["Alex Lee"].Reason == nil || *byName["Alex Lee"].Reason != "already_certified" {
			t.Fatalf("expected Alex Lee already_certified, got %+v", byName["Alex Lee"])
		}
		if byName["Sam Rivera"].Outcome != "skipped" || byName["Sam Rivera"].Reason == nil || *byName["Sam Rivera"].Reason != "enrollment_incomplete" {
			t.Fatalf("expected Sam Rivera enrollment_incomplete, got %+v", byName["Sam Rivera"])
		}
		if byName["Jordan Park"].Outcome != "issued" || byName["Jordan Park"].CertificateID == nil || byName["Jordan Park"].SerialNumber == nil {
			t.Fatalf("expected Jordan Park issued, got %+v", byName["Jordan Park"])
		}
		if byName["Maya Chen"].Outcome != "issued" || byName["Maya Chen"].CertificateID == nil || byName["Maya Chen"].SerialNumber == nil {
			t.Fatalf("expected Maya Chen issued, got %+v", byName["Maya Chen"])
		}

		// Sequential replay with same key -> replayed=true, identical summary & outcomes, zero duplicate rows.
		resp2, data2 := env.doJSON(
			t, http.MethodPost, "/api/certificates/bulk-issue", eastToken,
			map[string]string{"Idempotency-Key": idemKey},
			map[string]any{"courseId": eastSafetyID},
		)
		if resp2.StatusCode != http.StatusOK {
			t.Fatalf("replay bulk-issue failed: %d %s", resp2.StatusCode, string(data2))
		}
		var body2 handlers.BulkIssueResponse
		_ = json.Unmarshal(data2, &body2)
		if !body2.Replayed {
			t.Fatalf("expected replayed=true on second call")
		}
		if body2.Summary != body1.Summary || len(body2.Outcomes) != len(body1.Outcomes) {
			t.Fatalf("replay response diverged:\nfirst=%+v\nsecond=%+v", body1, body2)
		}

		var eastCertCount, eastIssuedAuditCount int64
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM certificates WHERE tenant_id = 'east'`).Scan(&eastCertCount)
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE tenant_id = 'east' AND event_type = 'ISSUED'`).Scan(&eastIssuedAuditCount)
		if eastCertCount != 3 || eastIssuedAuditCount != 3 {
			t.Fatalf("expected 3 East certs and 3 ISSUED audits, got certs=%d audits=%d", eastCertCount, eastIssuedAuditCount)
		}
	})

	t.Run("A2_BulkIssueConcurrent10Goroutines", func(t *testing.T) {
		westSafetyID := env.findCourseID(t, westToken, "Safety 101")
		idemKey := "idem-west-safety-concurrent-10"

		const n = 10
		startCh := make(chan struct{})
		type result struct {
			status int
			body   handlers.BulkIssueResponse
			raw    string
		}
		results := make([]result, n)
		var wg sync.WaitGroup
		wg.Add(n)
		for i := 0; i < n; i++ {
			go func(idx int) {
				defer wg.Done()
				<-startCh
				resp, data := env.doJSON(
					t, http.MethodPost, "/api/certificates/bulk-issue", westToken,
					map[string]string{"Idempotency-Key": idemKey},
					map[string]any{"courseId": westSafetyID},
				)
				var parsed handlers.BulkIssueResponse
				_ = json.Unmarshal(data, &parsed)
				results[idx] = result{status: resp.StatusCode, body: parsed, raw: string(data)}
			}(i)
		}
		close(startCh)
		wg.Wait()

		winners := 0
		replays := 0
		for i, r := range results {
			if r.status != http.StatusOK {
				t.Fatalf("goroutine %d failed: %d %s", i, r.status, r.raw)
			}
			if r.body.Summary.Total != 3 || r.body.Summary.Issued != 1 || r.body.Summary.Skipped != 2 || r.body.Summary.Failed != 0 {
				t.Fatalf("goroutine %d unexpected summary: %+v", i, r.body.Summary)
			}
			if r.body.Replayed {
				replays++
			} else {
				winners++
			}
		}
		if winners != 1 || replays != n-1 {
			t.Fatalf("expected 1 winner and %d replays, got winners=%d replays=%d", n-1, winners, replays)
		}

		var westCertCount, westAuditCount int64
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM certificates WHERE tenant_id = 'west'`).Scan(&westCertCount)
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE tenant_id = 'west' AND event_type = 'ISSUED'`).Scan(&westAuditCount)
		if westCertCount != 2 || westAuditCount != 2 {
			t.Fatalf("expected 2 West certs and 2 ISSUED audits, got certs=%d audits=%d", westCertCount, westAuditCount)
		}
	})

	t.Run("A3_IdempotencyKeyConflictSequentialAndConcurrent", func(t *testing.T) {
		eastSafetyID := env.findCourseID(t, eastToken, "Safety 101")
		eastPrivacyID := env.findCourseID(t, eastToken, "Data Privacy 201")

		// Sequential: reuse idem-east-safety-seq-1 with Data Privacy 201 -> 409 CONFLICT, zero new certs.
		resp, data := env.doJSON(
			t, http.MethodPost, "/api/certificates/bulk-issue", eastToken,
			map[string]string{"Idempotency-Key": "idem-east-safety-seq-1"},
			map[string]any{"courseId": eastPrivacyID},
		)
		if resp.StatusCode != http.StatusConflict || !strings.Contains(string(data), `"CONFLICT"`) {
			t.Fatalf("expected 409 CONFLICT on sequential key misuse, got %d %s", resp.StatusCode, string(data))
		}

		var privacyCertCount int64
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM certificates WHERE tenant_id = 'east' AND course_id = ?`, eastPrivacyID).Scan(&privacyCertCount)
		if privacyCertCount != 0 {
			t.Fatalf("expected 0 Data Privacy 201 certs after 409 conflict, got %d", privacyCertCount)
		}

		// Original key still replays original Safety 101 result cleanly.
		resp, data = env.doJSON(
			t, http.MethodPost, "/api/certificates/bulk-issue", eastToken,
			map[string]string{"Idempotency-Key": "idem-east-safety-seq-1"},
			map[string]any{"courseId": eastSafetyID},
		)
		var orig handlers.BulkIssueResponse
		_ = json.Unmarshal(data, &orig)
		if resp.StatusCode != http.StatusOK || !orig.Replayed || orig.CourseID != eastSafetyID {
			t.Fatalf("original idempotency result was corrupted: %d %s", resp.StatusCode, string(data))
		}

		// Concurrent: 6 goroutines share a fresh key, 3 send Safety 101 and 3 send Data Privacy 201.
		raceKey := "idem-east-race-conflict"
		startCh := make(chan struct{})
		type raceRes struct {
			courseID int64
			status   int
		}
		resCh := make(chan raceRes, 6)
		var wg sync.WaitGroup
		for i := 0; i < 6; i++ {
			cid := eastSafetyID
			if i%2 == 1 {
				cid = eastPrivacyID
			}
			wg.Add(1)
			go func(courseID int64) {
				defer wg.Done()
				<-startCh
				r, _ := env.doJSON(
					t, http.MethodPost, "/api/certificates/bulk-issue", eastToken,
					map[string]string{"Idempotency-Key": raceKey},
					map[string]any{"courseId": courseID},
				)
				resCh <- raceRes{courseID: courseID, status: r.StatusCode}
			}(cid)
		}
		close(startCh)
		wg.Wait()
		close(resCh)

		okByCourse := map[int64]int{}
		conflictByCourse := map[int64]int{}
		for r := range resCh {
			switch r.status {
			case http.StatusOK:
				okByCourse[r.courseID]++
			case http.StatusConflict:
				conflictByCourse[r.courseID]++
			default:
				t.Fatalf("unexpected status %d in concurrent A3 test", r.status)
			}
		}
		if len(okByCourse) != 1 || len(conflictByCourse) != 1 {
			t.Fatalf("expected exactly one winning course (3x 200) and one conflicting course (3x 409); ok=%v conflict=%v",
				okByCourse, conflictByCourse)
		}
		for cid, cnt := range okByCourse {
			if cnt != 3 {
				t.Fatalf("expected 3 OK responses for winning course %d, got %d", cid, cnt)
			}
		}
		for cid, cnt := range conflictByCourse {
			if cnt != 3 {
				t.Fatalf("expected 3 CONFLICT responses for losing course %d, got %d", cid, cnt)
			}
		}
	})

	t.Run("A7_IdempotentRevocationSequentialAndConcurrent", func(t *testing.T) {
		// Sequential repeat revoke on East Alex Lee cert.
		eastCert := env.findCertificateBySerial(t, eastToken, "CERT-EAST-000001")

		resp1, data1 := env.doJSON(t, http.MethodPost, fmt.Sprintf("/api/certificates/%d/revoke", eastCert.ID), eastToken, nil, nil)
		if resp1.StatusCode != http.StatusOK {
			t.Fatalf("first revoke failed: %d %s", resp1.StatusCode, string(data1))
		}
		var rev1 handlers.RevokeResponse
		_ = json.Unmarshal(data1, &rev1)
		if rev1.Status != "REVOKED" || rev1.AlreadyRevoked || rev1.RevokedAtUTC == nil || rev1.RevokedLocalDateTime == nil || len(rev1.AuditEvents) != 2 {
			t.Fatalf("unexpected 1st revoke response: %+v", rev1)
		}

		resp2, data2 := env.doJSON(t, http.MethodPost, fmt.Sprintf("/api/certificates/%d/revoke", eastCert.ID), eastToken, nil, nil)
		if resp2.StatusCode != http.StatusOK {
			t.Fatalf("second revoke failed: %d %s", resp2.StatusCode, string(data2))
		}
		var rev2 handlers.RevokeResponse
		_ = json.Unmarshal(data2, &rev2)
		if rev2.Status != "REVOKED" || !rev2.AlreadyRevoked || len(rev2.AuditEvents) != 2 {
			t.Fatalf("unexpected 2nd revoke response: %+v", rev2)
		}

		// Concurrent 10 goroutines revoking West Alex Lee cert simultaneously.
		westCert := env.findCertificateBySerial(t, westToken, "CERT-WEST-000001")
		const n = 10
		startCh := make(chan struct{})
		type revRes struct {
			status         int
			alreadyRevoked bool
			auditCount     int
		}
		results := make([]revRes, n)
		var wg sync.WaitGroup
		wg.Add(n)
		for i := 0; i < n; i++ {
			go func(idx int) {
				defer wg.Done()
				<-startCh
				r, d := env.doJSON(t, http.MethodPost, fmt.Sprintf("/api/certificates/%d/revoke", westCert.ID), westToken, nil, nil)
				var parsed handlers.RevokeResponse
				_ = json.Unmarshal(d, &parsed)
				results[idx] = revRes{
					status:         r.StatusCode,
					alreadyRevoked: parsed.AlreadyRevoked,
					auditCount:     len(parsed.AuditEvents),
				}
			}(i)
		}
		close(startCh)
		wg.Wait()

		firstCount := 0
		repeatCount := 0
		for i, r := range results {
			if r.status != http.StatusOK || r.auditCount != 2 {
				t.Fatalf("concurrent revoke %d unexpected: %+v", i, r)
			}
			if r.alreadyRevoked {
				repeatCount++
			} else {
				firstCount++
			}
		}
		if firstCount != 1 || repeatCount != n-1 {
			t.Fatalf("expected 1 first revoke and %d repeat revokes, got first=%d repeat=%d", n-1, firstCount, repeatCount)
		}

		var revokedEvents int64
		_ = env.sqlDB.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE certificate_id = ? AND event_type = 'REVOKED'`, westCert.ID).Scan(&revokedEvents)
		if revokedEvents != 1 {
			t.Fatalf("expected strictly 1 REVOKED audit event, got %d", revokedEvents)
		}
	})

	t.Run("A6_100kStreamingExportDeterministicAndNonBlocking", func(t *testing.T) {
		ctx := context.Background()

		seedStart := time.Now()
		inserted, err := db.SeedSyntheticCertificates(ctx, env.sqlDB, "east", 100000)
		if err != nil || inserted != 100000 {
			t.Fatalf("seed 100k failed: inserted=%d err=%v", inserted, err)
		}
		t.Logf("Seeded 100,000 East certificates in %s", time.Since(seedStart).Round(time.Millisecond))

		var expectedTotal int64
		if err := env.sqlDB.QueryRow(`SELECT COUNT(*) FROM certificates WHERE tenant_id = 'east'`).Scan(&expectedTotal); err != nil {
			t.Fatalf("count east certs: %v", err)
		}
		if expectedTotal < 100001 {
			t.Fatalf("expected >= 100001 East certificates, got %d", expectedTotal)
		}

		downloadExport := func(query string) ([]byte, time.Duration, string) {
			t.Helper()
			start := time.Now()
			req, err := http.NewRequest(http.MethodGet, env.ts.URL+"/api/certificates/export"+query, nil)
			if err != nil {
				t.Fatalf("new export req: %v", err)
			}
			req.Header.Set("X-Actor-Token", eastToken)
			resp, err := env.ts.Client().Do(req)
			if err != nil {
				t.Fatalf("export request failed: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusOK {
				b, _ := io.ReadAll(resp.Body)
				t.Fatalf("export returned %d: %s", resp.StatusCode, string(b))
			}
			if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
				t.Fatalf("unexpected Content-Type: %q", ct)
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("read export body: %v", err)
			}
			dur := time.Since(start)
			sum := sha256.Sum256(body)
			return body, dur, hex.EncodeToString(sum[:])
		}

		// 1. Full 100k+ export twice with concurrent list queries running during the first export.
		listErrCh := make(chan error, 5)
		exportDone := make(chan struct{})
		go func() {
			for i := 0; i < 5; i++ {
				req, err := http.NewRequest(http.MethodGet, env.ts.URL+"/api/certificates?page=1&pageSize=20&sortBy=issued_local_date&sortOrder=desc", nil)
				if err != nil {
					listErrCh <- err
					return
				}
				req.Header.Set("X-Actor-Token", eastToken)
				r, err := env.ts.Client().Do(req)
				if err != nil {
					listErrCh <- err
					return
				}
				_, _ = io.ReadAll(r.Body)
				_ = r.Body.Close()
				if r.StatusCode != http.StatusOK {
					listErrCh <- fmt.Errorf("concurrent list returned %d", r.StatusCode)
					return
				}
				select {
				case <-exportDone:
					listErrCh <- nil
					return
				default:
					time.Sleep(15 * time.Millisecond)
				}
			}
			listErrCh <- nil
		}()

		full1, dur1, hash1 := downloadExport("?sortBy=issued_local_date&sortOrder=desc")
		close(exportDone)
		if listErr := <-listErrCh; listErr != nil {
			t.Fatalf("concurrent list query failed during 100k export: %v", listErr)
		}

		full2, dur2, hash2 := downloadExport("?sortBy=issued_local_date&sortOrder=desc")

		t.Logf("A6 Full 100k+ export #1: %d bytes in %s (sha256=%s...)", len(full1), dur1.Round(time.Millisecond), hash1[:12])
		t.Logf("A6 Full 100k+ export #2: %d bytes in %s (sha256=%s...)", len(full2), dur2.Round(time.Millisecond), hash2[:12])

		if dur1 >= 60*time.Second || dur2 >= 60*time.Second {
			t.Fatalf("A6 full 100k export exceeded 60s target: dur1=%s dur2=%s", dur1, dur2)
		}
		if hash1 != hash2 {
			t.Fatalf("A6 full 100k exports were NOT byte-for-byte identical: %s != %s", hash1, hash2)
		}

		// Verify CSV header and exact row count.
		records, err := csv.NewReader(bytes.NewReader(full1)).ReadAll()
		if err != nil {
			t.Fatalf("parse full CSV: %v", err)
		}
		if len(records) != int(expectedTotal)+1 {
			t.Fatalf("expected %d CSV rows (header + %d data), got %d", expectedTotal+1, expectedTotal, len(records))
		}
		expectedHeader := []string{"learner_name", "course_title", "serial_number", "issued_local_date"}
		if strings.Join(records[0], ",") != strings.Join(expectedHeader, ",") {
			t.Fatalf("unexpected CSV header: %v", records[0])
		}

		// 2. Filtered + sorted export (many ties on both issued_local_date and learner_name) twice -> byte-for-byte identical.
		filt1, fDur1, fHash1 := downloadExport("?q=Bulk+Learner+00&sortBy=issued_local_date&sortOrder=asc")
		filt2, fDur2, fHash2 := downloadExport("?q=Bulk+Learner+00&sortBy=issued_local_date&sortOrder=asc")
		t.Logf("A6 Filtered export #1: %d bytes in %s; #2: %d bytes in %s", len(filt1), fDur1.Round(time.Millisecond), len(filt2), fDur2.Round(time.Millisecond))
		if fHash1 != fHash2 {
			t.Fatalf("A6 filtered exports were NOT byte-for-byte identical")
		}
		filtRecords, err := csv.NewReader(bytes.NewReader(filt1)).ReadAll()
		if err != nil || len(filtRecords) < 1000 {
			t.Fatalf("expected >= 1000 filtered rows matching 'Bulk Learner 00', got %d (err=%v)", len(filtRecords), err)
		}

		// 3. Clean synthetic rows without disturbing default demo data.
		deleted, err := db.CleanSyntheticCertificates(ctx, env.sqlDB, "east")
		if err != nil || deleted != 100000 {
			t.Fatalf("clean synthetic rows failed: deleted=%d err=%v", deleted, err)
		}
		_ = env.findCertificateBySerial(t, eastToken, "CERT-EAST-000001")
	})
}
