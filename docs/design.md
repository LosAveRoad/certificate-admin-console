# System Design — Certificate Admin Console

Architecture, database schema, indexing strategy, idempotency protocol, timezone handling, and export design for the multi-tenant Certificate Admin Console.

- **Backend**: Go (`1.27`), Gin, GORM, MySQL 8.0 (`docker-compose`)
- **Frontend**: Vite + React + TypeScript
- **API Contract**: See [docs/api-contract.md](./api-contract.md)

---

## 1. Multi-Tenant & Actor Model (A1, A5)

Tenants and tenant admins are fixed and seeded in application code (no `tenants`/`admins` tables required):

| Tenant ID | Name | IANA Timezone | Admin Email | `X-Actor-Token` |
| --- | --- | --- | --- | --- |
| `east` | East | `Australia/Sydney` | `alice@east.test` | `east-alice-token` |
| `west` | West | `Australia/Perth` | `bob@west.test` | `west-bob-token` |

- Middleware resolves `X-Actor-Token` into an immutable `Actor{Email, TenantID, Timezone}` placed in Gin context.
- Every DB query and mutation explicitly filters by `tenant_id = actor.TenantID`.
- Cross-tenant detail (`GET /api/certificates/:id`), revoke (`POST /api/certificates/:id/revoke`), and bulk issue (`POST /api/certificates/bulk-issue`) return non-revealing `404 Not Found` before any mutation occurs, creating zero certificates, audit events, or idempotency rows.

---

## 2. Database Schema (6 Tables)

```sql
CREATE TABLE courses (
  id        BIGINT AUTO_INCREMENT PRIMARY KEY,
  tenant_id VARCHAR(32)  NOT NULL,
  title     VARCHAR(255) NOT NULL,
  UNIQUE KEY uk_courses_tenant_title (tenant_id, title)
);

CREATE TABLE learners (
  id        BIGINT AUTO_INCREMENT PRIMARY KEY,
  tenant_id VARCHAR(32)  NOT NULL,
  name      VARCHAR(255) NOT NULL,
  email     VARCHAR(255) NOT NULL,
  UNIQUE KEY uk_learners_tenant_email (tenant_id, email)
);

CREATE TABLE enrollments (
  id         BIGINT AUTO_INCREMENT PRIMARY KEY,
  tenant_id  VARCHAR(32) NOT NULL,
  course_id  BIGINT      NOT NULL,
  learner_id BIGINT      NOT NULL,
  status     VARCHAR(16) NOT NULL, -- 'COMPLETED' | 'INCOMPLETE'
  UNIQUE KEY uk_enrollments_tenant_course_learner (tenant_id, course_id, learner_id)
);

CREATE TABLE certificates (
  id                BIGINT AUTO_INCREMENT PRIMARY KEY,
  tenant_id         VARCHAR(32)  NOT NULL,
  course_id         BIGINT       NULL,
  learner_id        BIGINT       NULL,
  enrollment_id     BIGINT       NULL,
  serial_number     VARCHAR(64)  NOT NULL,
  learner_name      VARCHAR(255) NOT NULL,
  course_title      VARCHAR(255) NOT NULL,
  status            VARCHAR(16)  NOT NULL, -- 'ACTIVE' | 'REVOKED'
  issued_at_utc     DATETIME(3)  NOT NULL,
  issued_local_date CHAR(10)     NOT NULL, -- 'YYYY-MM-DD' in tenant IANA tz
  revoked_at_utc    DATETIME(3)  NULL,
  UNIQUE KEY uk_certs_tenant_enrollment (tenant_id, enrollment_id),
  UNIQUE KEY uk_certs_serial (serial_number),
  KEY idx_certs_tenant_date (tenant_id, issued_local_date, id),
  KEY idx_certs_tenant_learner (tenant_id, learner_name, id),
  KEY idx_certs_tenant_serial (tenant_id, serial_number, id)
);

CREATE TABLE audit_events (
  id             BIGINT AUTO_INCREMENT PRIMARY KEY,
  tenant_id      VARCHAR(32)  NOT NULL,
  certificate_id BIGINT       NOT NULL,
  actor          VARCHAR(128) NOT NULL,
  event_type     VARCHAR(16)  NOT NULL, -- 'ISSUED' | 'REVOKED'
  created_at     DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_audit_cert_event (certificate_id, event_type)
);

CREATE TABLE idempotency_records (
  id              BIGINT AUTO_INCREMENT PRIMARY KEY,
  tenant_id       VARCHAR(32)  NOT NULL,
  idempotency_key VARCHAR(128) NOT NULL,
  request_hash    CHAR(64)     NOT NULL,
  response_body   MEDIUMTEXT   NOT NULL,
  created_at      DATETIME(3)  NOT NULL,
  UNIQUE KEY uk_idem_tenant_key (tenant_id, idempotency_key)
);
```

### Schema Rationale
- **`certificates` denormalized snapshots (`learner_name`, `course_title`, `issued_local_date`)**: Preserves historical accuracy at issuance time and allows 100,000-row list/CSV export to scan a single table with zero JOINs.
- **Nullable `course_id`, `learner_id`, `enrollment_id` on `certificates`**: Allows the 100k dataset generator to insert 100,000 synthetic rows cleanly into `certificates` without polluting demo courses, learners, or enrollments (MySQL allows multiple `NULL`s in `uk_certs_tenant_enrollment` while strictly enforcing uniqueness for all real enrollments).

---

## 3. Idempotency & Concurrency Protocol (A2, A3, A4, A7)

### 3.1 Bulk Issue (`POST /api/certificates/bulk-issue`)
- **Key**: `(tenant_id, idempotency_key)` enforced by `uk_idem_tenant_key`.
- **Fingerprint**: `request_hash = SHA256("bulk-issue|courseId=<id>")`.
- **Flow**:
  1. **Fast-path lookup (outside tx)**: Query `idempotency_records` by `(tenant_id, idempotency_key)`.
     - Found + `request_hash` mismatch -> return `409 Conflict` (A3; checked before course lookup so key reuse never executes or overwrites).
     - Found + `request_hash` match -> return `200 OK` with stored `response_body` (`replayed: true`).
  2. **Tenant course check (outside tx)**: Query `courses` by `(tenant_id, course_id)`. Not found -> return `404 Not Found` (A1; writes nothing).
  3. **Single ACID Transaction (InnoDB Lock-and-Replay)**:
     - `INSERT INTO idempotency_records (tenant_id, idempotency_key, request_hash, response_body, created_at) VALUES (?, ?, ?, '', NOW(3))`
     - Concurrent callers with the same key automatically block in InnoDB on the unique key until the winning transaction commits or rolls back (no polling loop or stuck `IN_PROGRESS` states).
     - **Winner**: Runs eligibility query, issues certificates to eligible learners (`INSERT IGNORE` with deterministic enrollment-bound serial `CERT-<TENANT>-E<enrollmentId>`), inserts `ISSUED` audit event only when `RowsAffected == 1`, writes final JSON to `idempotency_records.response_body`, and commits.
     - **Loser (`Error 1062`)**: Rolls back tx and performs a **fresh autocommit `SELECT`** (fresh MVCC snapshot outside `REPEATABLE READ`) on `(tenant_id, idempotency_key)` -> returns `409` on hash mismatch or `200` (`replayed: true`) with exact stored `response_body`.
     - **Deadlock (`Error 1213`)**: Retries Step 3 up to 3 times.

### 3.2 Eligibility Query & Indexing (A4)
Bulk issue must report per-learner outcomes (`issued`, `skipped` with `enrollment_incomplete` / `already_certified`, `failed`) for all learners enrolled in the course:

```sql
SELECT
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
ORDER BY e.learner_id ASC;
```

- `enrollments`: `ref` scan on leftmost prefix `(tenant_id, course_id)` of `uk_enrollments_tenant_course_learner`; `ORDER BY e.learner_id ASC` matches index order (no filesort).
- `learners`: `eq_ref` via `PRIMARY KEY (id)`.
- `certificates`: `eq_ref` via `uk_certs_tenant_enrollment (tenant_id, enrollment_id)` — constant B+Tree lookup cost even with 100k+ certificate rows.

### 3.3 Revocation Idempotency (A7)
Inside a short transaction:
1. `SELECT id, status FROM certificates WHERE tenant_id = ? AND id = ? FOR UPDATE`.
2. Not found -> `404 Not Found` (A1).
3. Already `REVOKED` -> commit & return `200` (`alreadyRevoked: true`, zero new audit events).
4. `ACTIVE` -> `UPDATE certificates SET status='REVOKED', revoked_at_utc=? WHERE id=? AND tenant_id=?` + `INSERT INTO audit_events (..., event_type='REVOKED')` -> commit & return `200` (`alreadyRevoked: false`).
5. Backed by `UNIQUE(certificate_id, event_type)` on `audit_events`.

---

## 4. DST & Tenant-Local Calendar Date (A5)

- Go embeds IANA tzdata via `_ "time/tzdata"`.
- MySQL DSN uses `parseTime=true&loc=UTC`; all `issued_at_utc` and `revoked_at_utc` values are converted via `.UTC()`.
- At issuance time, Go computes `issued_local_date = issuedAtUTC.In(loc).Format("2006-01-02")` and stores it as `CHAR(10)` (avoids MySQL driver `DATE` timezone conversion quirks).
- For API display, Go formats `issuedLocalDateTime = issuedAtUTC.In(loc).Format("2006-01-02 15:04")`.
  - UTC `2026-01-10T13:30:00Z` -> East (`Australia/Sydney`, AEDT UTC+11): `2026-01-11 00:30` (`issuedLocalDate = 2026-01-11`).
  - UTC `2026-01-10T13:30:00Z` -> West (`Australia/Perth`, AWST UTC+8): `2026-01-10 21:30` (`issuedLocalDate = 2026-01-10`).

---

## 5. High-Volume Streaming CSV Export (A6)

- **Deterministic, index-friendly ordering**: `ORDER BY <sortBy> ASC, id ASC` (or `DESC, id DESC`) matches the composite index direction (`idx_certs_tenant_date`, `idx_certs_tenant_learner`, `idx_certs_tenant_serial`), avoiding MySQL 8.0 filesorts while guaranteeing stable tie-breaking across repeated exports.
- **Non-blocking streaming**:
  - Uses raw `sql.DB` `QueryContext` (`sql.Rows`) without an open transaction and streams row-by-row directly into `encoding/csv.Writer` (flushing every 1,000 rows to the HTTP response writer).
  - Connection pool configured with `SetMaxOpenConns(25)` / `SetMaxIdleConns(10)` so concurrent `GET /api/certificates` list requests succeed immediately while a 100k-row export is in progress.

---

## 6. Demo Data & 100k Generator

### Default Quick-Start Dataset (idempotent seed on server startup)
- Both `east` and `west` tenants have:
  - Course `Safety 101` (plus a second course `Data Privacy 201` in East to support A3 key-misuse testing across courses)
  - Learner `Alex Lee` — **already certified** in `Safety 101` with exact UTC timestamp **`2026-01-10T13:30:00Z`** (and corresponding `ISSUED` audit event) to enable immediate A5 verification
  - Eligible (`COMPLETED`, not yet certified) learner(s) in `Safety 101`
  - Incomplete (`INCOMPLETE`) learner(s) in `Safety 101`

### 100,000-Row Generator (`cmd/seed100k`)
- Standalone CLI command (never runs during default quick-start): inserts 100,000 synthetic rows into `certificates` for a specified tenant (default `east`) in 2,000-row batches (~1–3s).
- Intentionally creates ties on `issued_local_date`, `learner_name`, and searchable prefixes (e.g. `Bulk Learner 0001`..`Bulk Learner 0500`) to thoroughly test A6 search + sort + deterministic tie-breaking.
- Supports `--clean` flag to remove synthetic rows without disturbing default demo data.
