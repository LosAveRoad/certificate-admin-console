# API Contract — Certificate Admin Console

Single source of truth for Frontend (Vite + React + TypeScript) and Backend (Go + Gin + GORM + MySQL).

---

## 1. General Conventions

- **Base Path**: `/api`
  - Backend listens on `http://localhost:8080` (configurable via `PORT`).
  - Frontend Vite dev server proxies `/api` -> `http://localhost:8080`.
- **Content Type**: `application/json` for all JSON requests and responses; `text/csv; charset=utf-8` for CSV export.
- **Actor Context Header**:
  - Required on all endpoints **except** `GET /api/actors` and `GET /api/health`.
  - Header name: `X-Actor-Token`
  - Seeded actors (bound strictly to a single tenant):

| Actor Email | Tenant ID | Tenant Name | Timezone | `X-Actor-Token` |
| --- | --- | --- | --- | --- |
| `alice@east.test` | `east` | `East` | `Australia/Sydney` | `east-alice-token` |
| `bob@west.test` | `west` | `West` | `Australia/Perth` | `west-bob-token` |

- **Unified Error Response**:
```json
{
  "error": {
    "code": "UNAUTHORIZED | BAD_REQUEST | NOT_FOUND | CONFLICT | INTERNAL_ERROR",
    "message": "Human-readable error description"
  }
}
```

- **Tenant-Local Time Rules (A5)**:
  - The backend computes tenant-local timestamps using the tenant's IANA timezone (`Australia/Sydney` / `Australia/Perth`), including DST rules.
  - Frontend **must display `issuedLocalDateTime` / `issuedLocalDate` directly as returned strings** without applying browser-local timezone conversion.
  - Example for UTC `2026-01-10T13:30:00Z`:
    - East (`Australia/Sydney`, AEDT): `issuedLocalDate = "2026-01-11"`, `issuedLocalDateTime = "2026-01-11 00:30"`
    - West (`Australia/Perth`, AWST): `issuedLocalDate = "2026-01-10"`, `issuedLocalDateTime = "2026-01-10 21:30"`

---

## 2. Endpoints

### 2.1 Health Check
`GET /api/health` *(no auth required)*

**Response `200 OK`**:
```json
{
  "status": "ok"
}
```

---

### 2.2 List Actors
`GET /api/actors` *(no auth required)*

Returns the seeded tenant admins for the UI Actor Switcher.

**Response `200 OK`**:
```json
{
  "actors": [
    {
      "email": "alice@east.test",
      "name": "Alice (East)",
      "tenantId": "east",
      "tenantName": "East",
      "timezone": "Australia/Sydney",
      "token": "east-alice-token"
    },
    {
      "email": "bob@west.test",
      "name": "Bob (West)",
      "tenantId": "west",
      "tenantName": "West",
      "timezone": "Australia/Perth",
      "token": "west-bob-token"
    }
  ]
}
```

---

### 2.3 List Courses (Tenant-Scoped)
`GET /api/courses` *(requires `X-Actor-Token`)*

Returns courses belonging only to the actor's tenant (for the Bulk Issue selector).

**Response `200 OK`**:
```json
{
  "items": [
    {
      "id": 1,
      "title": "Safety 101"
    }
  ]
}
```

---

### 2.4 List Certificates (Search, Sort, Paginate)
`GET /api/certificates` *(requires `X-Actor-Token`)*

Returns certificates belonging only to the actor's tenant.

**Query Parameters**:
| Param | Type | Default | Allowed / Notes |
| --- | --- | --- | --- |
| `q` | string | `""` | Substring search on `learner_name` or `serial_number` |
| `sortBy` | string | `issued_local_date` | `issued_local_date` \| `learner_name` \| `serial_number` |
| `sortOrder` | string | `desc` | `asc` \| `desc` |
| `page` | integer | `1` | `>= 1` |
| `pageSize` | integer | `20` | `1..100` |

> Tie-breaking is deterministic and index-friendly: `ORDER BY <sortBy> ASC, id ASC` (or `DESC, id DESC` when `sortOrder=desc`).

**Response `200 OK`**:
```json
{
  "items": [
    {
      "id": 1,
      "serialNumber": "CERT-EAST-000001",
      "courseId": 1,
      "courseTitle": "Safety 101",
      "learnerName": "Alex Lee",
      "status": "ACTIVE",
      "issuedAtUtc": "2026-01-10T13:30:00Z",
      "issuedLocalDate": "2026-01-11",
      "issuedLocalDateTime": "2026-01-11 00:30"
    }
  ],
  "pagination": {
    "page": 1,
    "pageSize": 20,
    "total": 42,
    "totalPages": 3
  }
}
```

**Error Responses**:
- `400 Bad Request`: invalid `sortBy`, `sortOrder`, `page`, or `pageSize`
- `401 Unauthorized`: missing or invalid `X-Actor-Token`

---

### 2.5 Certificate Detail (with Audit Trail)
`GET /api/certificates/:id` *(requires `X-Actor-Token`)*

Returns a single certificate and its audit events if and only if it belongs to the actor's tenant.

**Response `200 OK`**:
```json
{
  "id": 1,
  "serialNumber": "CERT-EAST-000001",
  "courseId": 1,
  "courseTitle": "Safety 101",
  "learnerId": 1,
  "learnerName": "Alex Lee",
  "status": "ACTIVE",
  "issuedAtUtc": "2026-01-10T13:30:00Z",
  "issuedLocalDate": "2026-01-11",
  "issuedLocalDateTime": "2026-01-11 00:30",
  "revokedAtUtc": null,
  "revokedLocalDateTime": null,
  "auditEvents": [
    {
      "id": 1,
      "eventType": "ISSUED",
      "actor": "alice@east.test",
      "createdAtUtc": "2026-01-10T13:30:00Z",
      "createdLocalDateTime": "2026-01-11 00:30"
    }
  ]
}
```

**Error Responses**:
- `404 Not Found`: certificate does not exist **or belongs to another tenant** (non-revealing, A1)

---

### 2.6 Bulk Issue Certificates (Idempotent)
`POST /api/certificates/bulk-issue` *(requires `X-Actor-Token` and `Idempotency-Key`)*

Issues certificates to all eligible (completed & not yet certified) learners in the chosen course within the actor's tenant.

**Required Headers**:
- `X-Actor-Token`: actor token
- `Idempotency-Key`: non-empty string (max 128 chars). Frontend generates a fresh UUID per new bulk-issue action and disables duplicate UI submission while in flight.

**Request Body**:
```json
{
  "courseId": 1
}
```

**Response `200 OK`**:
```json
{
  "idempotencyKey": "550e8400-e29b-41d4-a716-446655440000",
  "replayed": false,
  "courseId": 1,
  "courseTitle": "Safety 101",
  "summary": {
    "total": 3,
    "issued": 1,
    "skipped": 2,
    "failed": 0
  },
  "outcomes": [
    {
      "learnerId": 2,
      "learnerName": "Jordan Park",
      "outcome": "issued",
      "reason": null,
      "certificateId": 5,
      "serialNumber": "CERT-EAST-000005"
    },
    {
      "learnerId": 3,
      "learnerName": "Sam Rivera",
      "outcome": "skipped",
      "reason": "enrollment_incomplete",
      "certificateId": null,
      "serialNumber": null
    },
    {
      "learnerId": 1,
      "learnerName": "Alex Lee",
      "outcome": "skipped",
      "reason": "already_certified",
      "certificateId": 1,
      "serialNumber": "CERT-EAST-000001"
    }
  ]
}
```

**Outcome Values**:
- `outcome`: `"issued"` | `"skipped"` | `"failed"`
- Common `reason` values when skipped: `"enrollment_incomplete"`, `"already_certified"`

**Error Responses**:
- `400 Bad Request`: missing `Idempotency-Key` or invalid `courseId`
- `404 Not Found`: course does not exist in actor's tenant (A1 — creates zero certificates and zero audit events)
- `409 Conflict`: `Idempotency-Key` was already used with a different `courseId` / request payload (A3 — does not execute or overwrite original result)

---

### 2.7 Revoke Certificate (Idempotent)
`POST /api/certificates/:id/revoke` *(requires `X-Actor-Token`)*

Revokes a certificate belonging to the actor's tenant. First call changes status to `REVOKED` and writes exactly one `REVOKED` audit event. Subsequent calls succeed idempotently without writing duplicate audit events (A7).

**Request Body**: none required (`{}` optional).

**Response `200 OK`**:
Same structure as `GET /api/certificates/:id`, plus:
```json
{
  "alreadyRevoked": false
}
```
(`false` on the first revocation, `true` on repeated calls)

**Error Responses**:
- `404 Not Found`: certificate does not exist or belongs to another tenant (A1)

---

### 2.8 Export Certificates CSV (Streaming)
`GET /api/certificates/export` *(requires `X-Actor-Token`)*

Streams matching tenant certificates as CSV, preserving current search and sort with deterministic tie-breaking (`ORDER BY <sortBy> <sortOrder>, id <sortOrder>`). Supports 100,000+ rows without blocking concurrent list queries (A6).

**Query Parameters**:
- `q` (optional string)
- `sortBy` (`issued_local_date` | `learner_name` | `serial_number`, default `issued_local_date`)
- `sortOrder` (`asc` | `desc`, default `desc`)

**Response `200 OK`**:
- `Content-Type: text/csv; charset=utf-8`
- `Content-Disposition: attachment; filename="certificates-<tenant>.csv"`
- Columns (exact order):
```csv
learner_name,course_title,serial_number,issued_local_date
Alex Lee,Safety 101,CERT-EAST-000001,2026-01-11
```

> **Frontend Download Note**: Because `X-Actor-Token` must be sent in request headers, use `fetch()` -> `response.blob()` -> `URL.createObjectURL(blob)` + programmatic `<a download>` click, while showing an exporting status and handling non-200 error JSON cleanly.

---

## 3. Frontend UI Checklist Mapped to Contract

1. **Actor Switcher** (`GET /api/actors`):
   - Persists selected actor token in memory/state and sends `X-Actor-Token` on every request.
   - Switching actors resets `page = 1`, clears selected certificate detail, clears previous bulk-issue results, and reloads courses & certificates.
2. **Certificate List** (`GET /api/certificates`):
   - Search input (`q`) for learner name or serial number.
   - Sort controls (`sortBy`, `sortOrder`) including tenant-local issue date.
   - Pagination controls (`page`, `pageSize`, `total`, `totalPages`).
   - Explicit **Loading**, **Empty**, and **Error** (with retry button) states.
3. **Bulk Issue Panel/Modal** (`GET /api/courses`, `POST /api/certificates/bulk-issue`):
   - Select course; generate UUID `Idempotency-Key` per submission.
   - Disable submit button while in flight; display clear operation status (`submitting`, `completed`, `error`).
   - Display summary counts and per-learner table (`learnerName`, `outcome`, `reason`, `serialNumber`).
   - Refresh certificate list on success.
4. **Certificate Detail Drawer/Modal & Revoke** (`GET /api/certificates/:id`, `POST /api/certificates/:id/revoke`):
   - Show serial number, course title, learner name, tenant-local issue date/time (`issuedLocalDateTime`), status, and audit trail (`ISSUED` / `REVOKED`).
   - Revoke action requires explicit user confirmation step (modal/inline confirmation) before calling `POST /api/certificates/:id/revoke`.
   - Disable revoke button if already `REVOKED` or while request is in flight; refresh detail & list on success.
5. **CSV Export** (`GET /api/certificates/export`):
   - Uses the exact current `q`, `sortBy`, `sortOrder` from the Certificate List.
   - Shows exporting status without locking the rest of the list UI.
