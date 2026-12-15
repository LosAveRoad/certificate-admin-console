# AI Decision Log

Real material decisions made during planning, implementation, review, and verification, linked to the corresponding session IDs, verification evidence, and git commits.

---

## Decision 1: Denormalized Certificate Snapshots & Streaming CSV Export for A5/A6 (Accepted)

- **Type**: Accepted AI Suggestion
- **Session ID**: `68247101-492b-4058-99d6-515fcab27b65`, `4b245ee3-d32c-43ee-ada0-c3d026d3dc60`
- **Commits**: `9debcbf`, `b48737e`
- **Context & Decision**:
  - Accepted storing denormalized `learner_name`, `course_title`, and `issued_local_date` (`CHAR(10)`, computed in Go via embedded IANA `time/tzdata`) directly on `certificates`, paired with composite indexes `(tenant_id, issued_local_date, id)`, `(tenant_id, learner_name, id)`, and `(tenant_id, serial_number, id)`.
  - Accepted matching the secondary tie-breaker direction (`ORDER BY <col> ASC, id ASC` / `DESC, id DESC`) to avoid MySQL 8.0 filesorts on 100k rows and streaming CSV row-by-row over raw `sql.Rows` (no open transaction, flushing every 1,000 rows, connection pool `MaxOpenConns=25`).
- **Verification Evidence**:
  - `./verify.sh` (`TestAcceptanceSuite/A5_TenantLocalDateAndDST` and `TestAcceptanceSuite/A6_100kStreamingExportDeterministicAndNonBlocking`):
    - UTC `2026-01-10T13:30:00Z` verified as East `2026-01-11 00:30` (`2026-01-11`) and West `2026-01-10 21:30` (`2026-01-10`) in API, UI, and CSV.
    - Full 100,000+ East CSV export completed in **1.132s** and **755ms** (6,800,245 bytes), with identical SHA-256 checksums across both runs (`66a16e2e0047...`) while concurrent `GET /api/certificates` requests returned HTTP `200`.

---

## Decision 2: Removing `AGENTS.md`, `tenants`/`admins` Tables, and 14 Over-Engineered Schema Columns (Rejected / Corrected)

- **Type**: Rejected / Corrected
- **Session ID**: `68247101-492b-4058-99d6-515fcab27b65`, `4b245ee3-d32c-43ee-ada0-c3d026d3dc60`
- **Commits**: `696a20f`, `ea030d2`, `9debcbf`
- **Context & Decision**:
  - **Candidate rejection #1**: Rejected generating `AGENTS.md` and premature code scaffolding during repository initialization; initialized only required repo structure and templates first (`696a20f`).
  - **Candidate correction #2**: Rejected the AI's initial 8-table proposal that included `tenants` and `admins` tables, directing that fixed demo tenants and admins be encoded directly in Go (`backend/internal/actors/actors.go`), reducing the schema to 6 tables.
  - **Subagent audit correction #3**: Candidate requested a dedicated schema over-engineering review subagent (`4b245ee3-d32c-43ee-ada0-c3d026d3dc60`), which cut 14 unused columns (`courses.code/created_at`, `learners.created_at`, `enrollments.completed_at/created_at`, `certificates.issued_by_admin/revoked_by_admin/revoked_reason/created_at/updated_at`, `audit_events.idempotency_key/metadata`, `idempotency_records.course_id/status/http_status/created_by/updated_at`), 1 redundant index (`enrollments(tenant_id, course_id, status)` — already covered by `uk_enrollments_tenant_course_learner`), and an unnecessary `IN_PROGRESS` polling state machine on `idempotency_records`.
- **Verification Evidence**:
  - Updated [docs/api-contract.md](../docs/api-contract.md) (`ea030d2`) and [docs/design.md](../docs/design.md) (`9debcbf`) before implementation.
  - All A1–A7 backend integration tests and 6/6 frontend tests pass against the simplified 6-table schema (`./verify.sh`).

---

## Decision 3: Fixing InnoDB `REPEATABLE READ` Stale Snapshot Bug in Cross-Key Bulk Issue (Corrected During Code Review)

- **Type**: Corrected Defect
- **Session ID**: `68247101-492b-4058-99d6-515fcab27b65` (reviewing output of `b772e321-c970-42af-9e37-0b6017ba83a2`)
- **Commits**: `a917966`
- **Context & Decision**:
  - During post-implementation code review of `backend/internal/handlers/bulk_issue.go`, spotted a subtle MySQL InnoDB `REPEATABLE READ` bug: when two concurrent bulk-issue requests use *different* idempotency keys on the same course, `INSERT IGNORE INTO certificates` returns `RowsAffected == 0` for the second transaction, which then ran a plain `SELECT id, serial_number FROM certificates ...` inside the same transaction. Because the transaction had already opened a read snapshot earlier, the plain `SELECT` could fail to see the newly committed row (`sql.ErrNoRows` -> HTTP 500).
  - Corrected the query to `SELECT ... FOR SHARE` so InnoDB performs a locking current read and reliably retrieves the committed certificate metadata to return `skipped (already_certified)`.
- **Verification Evidence**:
  - Re-ran `./verify.sh` (`go test -v -race -timeout 180s ./...`): all 8 backend integration test groups passed (`14.86s`).

---

## Decision 4: Nullable FKs on `certificates` & Single-Port SPA Hosting (Scope / Design Tradeoff)

- **Type**: Scope / Design Tradeoff
- **Session ID**: `68247101-492b-4058-99d6-515fcab27b65`, `4b245ee3-d32c-43ee-ada0-c3d026d3dc60`
- **Commits**: `9debcbf`, `b48737e`, `a917966`
- **Context & Decision**:
  - **Tradeoff A (100k dataset isolation vs re-issuance)**: Kept `UNIQUE(tenant_id, enrollment_id)` on `certificates` while making `course_id`, `learner_id`, and `enrollment_id` nullable. This lets `cmd/seed100k` batch-insert 100,000 synthetic rows directly into `certificates` without polluting default demo courses/learners/enrollments, while preserving hard DB uniqueness for real enrollments. Tradeoff: revoking a certificate does not permit re-issuance for the same enrollment (explicitly documented in `README.md` under Known Defects & Unfinished Work).
  - **Tradeoff B (Single-command startup simplicity)**: In `./start.sh`, the built React bundle (`frontend/dist`) is served directly by the Go Gin server via `STATIC_DIR` on `http://localhost:8080`, eliminating multi-process orchestration and CORS fragility during assessment verification while retaining Vite dev server proxy support (`npm run dev`) for local iteration.
- **Verification Evidence**:
  - Live smoke test of `./start.sh` verified HTTP `200 text/html` on `http://localhost:8080/`, `{"status":"ok"}` on `/api/health`, East/West A5 timestamps, and Bob cross-tenant `404` on `/api/certificates/1`.
  - `./verify.sh` verified isolated `cmd/seed100k` generation and cleanup without altering default demo data.
