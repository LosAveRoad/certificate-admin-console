# Certificate Admin Console

Internal admin console for a multi-tenant training platform built with **Go + Gin + GORM + MySQL 8.0** and **Vite + React + TypeScript**.

Tenant admins review course completions, bulk-issue certificates idempotently, revoke certificates with audit logging, and stream-export up to 100,000+ certificate rows in CSV format.

---

## Prerequisites

- **Docker** (with `docker compose`) for MySQL 8.0
- **Go 1.22+** (built and verified on Go 1.27)
- **Node.js 20+** and **npm**

---

## Quick Start (One Command)

Installs/uses declared dependencies, starts MySQL 8.0 via Docker Compose, builds the React frontend, initializes the schema and idempotent demo data, and starts the full application at **`http://localhost:8080`**:

```bash
./start.sh
```

> For frontend hot-reload development, you can optionally run `cd frontend && npm run dev` on `http://localhost:5173` (proxies `/api` to `http://localhost:8080`).

---

## Verification Command (Second Command)

Runs `go vet`, the full **A1–A7 real-MySQL integration test suite** (with `-race`, against an isolated `cert_admin_test` database including a live 100,000-row streaming export test), frontend unit/component tests (`vitest`), and frontend production build (`tsc --noEmit && vite build`):

```bash
./verify.sh
```

---

## Actor Context (Header & Tokens)

No login UI is used. Every tenant-scoped API request identifies the actor via the **`X-Actor-Token`** header (populated automatically by the UI Actor Switcher):

| Tenant | IANA Timezone | Admin Email | `X-Actor-Token` |
| --- | --- | --- | --- |
| **East** (`east`) | `Australia/Sydney` | `alice@east.test` | `east-alice-token` |
| **West** (`west`) | `Australia/Perth` | `bob@west.test` | `west-bob-token` |

Full API specification: [docs/api-contract.md](./docs/api-contract.md)  
System & database design: [docs/design.md](./docs/design.md)

---

## Demo Data & 100,000-Row Generation

### Default Quick-Start Dataset (seeded idempotently on startup)
- **East (`Australia/Sydney`)**:
  - Courses: `Safety 101`, `Data Privacy 201`
  - `Safety 101` enrollments:
    - `Alex Lee` (`COMPLETED`, **already certified** as `CERT-EAST-000001` at UTC `2026-01-10T13:30:00Z` -> East local `2026-01-11 00:30`, with `ISSUED` audit event)
    - `Jordan Park` (`COMPLETED`, eligible)
    - `Maya Chen` (`COMPLETED`, eligible)
    - `Sam Rivera` (`INCOMPLETE`, ineligible)
  - `Data Privacy 201` enrollments: `Jordan Park` (`COMPLETED`, eligible), `Sam Rivera` (`INCOMPLETE`)
- **West (`Australia/Perth`)**:
  - Course: `Safety 101`
  - `Safety 101` enrollments:
    - `Alex Lee` (`COMPLETED`, **already certified** as `CERT-WEST-000001` at UTC `2026-01-10T13:30:00Z` -> West local `2026-01-10 21:30`, with `ISSUED` audit event)
    - `Liam Brooks` (`COMPLETED`, eligible)
    - `Chloe Kim` (`INCOMPLETE`, ineligible)

### Generate 100,000 Certificate Rows (Without Changing Default Demo Data)

Inserts 100,000 synthetic rows (`CERT-BULK-EAST-*`) into `certificates` for tenant `east` (with repeated `issued_local_date` and `learner_name` values for deterministic tie-breaking verification):

```bash
cd backend && go run ./cmd/seed100k -tenant=east -count=100000
```

To remove the synthetic 100,000 rows while preserving the default quick-start dataset:

```bash
cd backend && go run ./cmd/seed100k -tenant=east -clean
```

---

## Acceptance Scenarios (A1–A7) Reproduction Steps

All scenarios are verified automatically by `./verify.sh` (`backend/internal/server/acceptance_test.go`) and can also be reproduced manually against `http://localhost:8080` after running `./start.sh`.

### A1. Tenant Isolation
1. **UI**: Switch actor to **Bob (West)** — only West certificates (`CERT-WEST-000001`) and West courses appear.
2. **API**: Fetch an East certificate ID (`EAST_CERT_ID`, e.g., `1`) and East course ID (`EAST_COURSE_ID`, e.g., `1`) as Alice, then attempt access as Bob:
   ```bash
   # Cross-tenant detail -> 404 Not Found
   curl -i -H "X-Actor-Token: west-bob-token" http://localhost:8080/api/certificates/1

   # Cross-tenant bulk issue -> 404 Not Found (creates 0 certificates and 0 audit events)
   curl -i -X POST http://localhost:8080/api/certificates/bulk-issue \
     -H "X-Actor-Token: west-bob-token" \
     -H "Idempotency-Key: a1-cross-tenant-test" \
     -H "Content-Type: application/json" \
     -d '{"courseId": 1}'

   # Export as Bob -> contains only West rows
   curl -s -H "X-Actor-Token: west-bob-token" "http://localhost:8080/api/certificates/export"
   ```

### A2. Retry Safety (Sequential & Concurrent Bulk Issue)
Send the same `Idempotency-Key` sequentially and concurrently as Alice (use East `Safety 101` course ID from `GET /api/courses`):
```bash
# Concurrent requests with identical Idempotency-Key
for i in 1 2 3 4 5; do
  curl -s -X POST http://localhost:8080/api/certificates/bulk-issue \
    -H "X-Actor-Token: east-alice-token" \
    -H "Idempotency-Key: a2-safety-101-key" \
    -H "Content-Type: application/json" \
    -d '{"courseId": 1}' &
done
wait

# Sequential replay
curl -s -X POST http://localhost:8080/api/certificates/bulk-issue \
  -H "X-Actor-Token: east-alice-token" \
  -H "Idempotency-Key: a2-safety-101-key" \
  -H "Content-Type: application/json" \
  -d '{"courseId": 1}'
```
Expected: All responses return `200` with the exact same logical outcome (`issued: 2`, `skipped: 2`, `failed: 0`). Each eligible learner (`Jordan Park`, `Maya Chen`) has at most 1 certificate and 1 `ISSUED` audit event.

### A3. Idempotency Key Misuse
Reuse `a2-safety-101-key` with a different course (`Data Privacy 201`, e.g., `courseId: 2`):
```bash
curl -i -X POST http://localhost:8080/api/certificates/bulk-issue \
  -H "X-Actor-Token: east-alice-token" \
  -H "Idempotency-Key: a2-safety-101-key" \
  -H "Content-Type: application/json" \
  -d '{"courseId": 2}'
```
Expected: `409 Conflict`. No certificates are issued for `Data Privacy 201`, and replaying with `courseId: 1` still returns the original cached outcome.

### A4. Learner Outcomes
In the UI (**Bulk Issue** modal) or from the A2 response for `Safety 101`:
- `Jordan Park` & `Maya Chen` (completed, uncertified) -> `outcome: "issued"` with generated serial numbers
- `Alex Lee` (already certified) -> `outcome: "skipped"`, `reason: "already_certified"`
- `Sam Rivera` (incomplete) -> `outcome: "skipped"`, `reason: "enrollment_incomplete"`

### A5. DST and Tenant-Local Calendar Date
Both tenants contain `Alex Lee` certified at UTC `2026-01-10T13:30:00Z`:
```bash
# East (Australia/Sydney, AEDT UTC+11) -> issuedLocalDateTime: "2026-01-11 00:30", issuedLocalDate: "2026-01-11"
curl -s -H "X-Actor-Token: east-alice-token" "http://localhost:8080/api/certificates?q=Alex%20Lee"

# West (Australia/Perth, AWST UTC+8) -> issuedLocalDateTime: "2026-01-10 21:30", issuedLocalDate: "2026-01-10"
curl -s -H "X-Actor-Token: west-bob-token" "http://localhost:8080/api/certificates?q=Alex%20Lee"
```
Verify in UI (switch between Alice and Bob) and in CSV export (`issued_local_date` is `2026-01-11` for East and `2026-01-10` for West).

### A6. Export Growth (100,000 Rows, Deterministic Tie-Breaking, Non-Blocking)
```bash
# 1. Generate 100,000 East certificates (with repeated dates & learner names)
(cd backend && go run ./cmd/seed100k -tenant=east -count=100000)

# 2. Run filtered & sorted export twice while concurrently hitting the certificate list
time curl -s -H "X-Actor-Token: east-alice-token" \
  "http://localhost:8080/api/certificates/export?q=Bulk%20Learner%2000&sortBy=issued_local_date&sortOrder=asc" \
  -o /tmp/export1.csv &
EXPORT_PID=$!

curl -s -o /dev/null -w "Concurrent list HTTP %{http_code} in %{time_total}s\n" \
  -H "X-Actor-Token: east-alice-token" \
  "http://localhost:8080/api/certificates?page=1&pageSize=20"

wait $EXPORT_PID

time curl -s -H "X-Actor-Token: east-alice-token" \
  "http://localhost:8080/api/certificates/export?q=Bulk%20Learner%2000&sortBy=issued_local_date&sortOrder=asc" \
  -o /tmp/export2.csv

# 3. Verify identical deterministic ordering across exports
shasum -a 256 /tmp/export1.csv /tmp/export2.csv

# 4. Optional cleanup back to default dataset
(cd backend && go run ./cmd/seed100k -tenant=east -clean)
```
Expected: Both exports finish well under 60 seconds (~1–2s full 100k, ~0.3s filtered), SHA-256 hashes match byte-for-byte, and the concurrent list request returns HTTP `200`.

### A7. Revocation Audit Idempotency
In the UI, open a certificate detail drawer, click **Revoke**, and confirm in the confirmation dialog; or via API:
```bash
# First revoke -> status: REVOKED, alreadyRevoked: false, 1 REVOKED audit event
curl -s -X POST -H "X-Actor-Token: east-alice-token" http://localhost:8080/api/certificates/1/revoke

# Repeat revoke -> status: REVOKED, alreadyRevoked: true, still exactly 1 REVOKED audit event
curl -s -X POST -H "X-Actor-Token: east-alice-token" http://localhost:8080/api/certificates/1/revoke
```

---

## Known Defects & Unfinished Work

- **Substring search (`LIKE '%q%'`) at very large scale**: Filtering with leading wildcard `LIKE '%q%'` scans tenant rows sequentially rather than using a full-text index. At 100,000 rows this completes in ~0.3s (well within A6's 60s budget), but multi-million-row tenants would warrant a MySQL `FULLTEXT` index or dedicated search index.
- **No re-issuance after revocation**: `certificates` enforces `UNIQUE(tenant_id, enrollment_id)`, so revoking a certificate does not allow issuing a replacement certificate for the same enrollment (not requested in scope, but noted as an intentional design constraint).
- **Hardcoded tenant/actor registry**: Tenants (`east`, `west`) and admins (`alice@east.test`, `bob@west.test`) are encoded in Go rather than stored in DB tables per scope decision; adding new tenants requires a code change.
- **Colima macOS port-forward workaround**: `start.sh` and `verify.sh` include an automatic Colima SSH port-forward fallback if `0.0.0.0:3306` does not bind automatically on host macOS environments using Colima.

---

## Submission Artifacts

- API contract: [docs/api-contract.md](./docs/api-contract.md)
- System design: [docs/design.md](./docs/design.md)
- AI session exports: `ai/sessions/`
- AI session index: [ai/session-index.csv](./ai/session-index.csv)
- Decision log: [ai/decision-log.md](./ai/decision-log.md)
- Completeness declaration: [ai/completeness-declaration.md](./ai/completeness-declaration.md)
- Written technical answers (no AI assistance): [written-answers.md](./written-answers.md)
