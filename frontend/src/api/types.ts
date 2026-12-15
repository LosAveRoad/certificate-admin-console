export type ApiErrorCode =
  | 'UNAUTHORIZED'
  | 'BAD_REQUEST'
  | 'NOT_FOUND'
  | 'CONFLICT'
  | 'INTERNAL_ERROR'
  | (string & {});

export interface ApiErrorBody {
  error: {
    code: ApiErrorCode;
    message: string;
  };
}

export class ApiError extends Error {
  public readonly status: number;
  public readonly code: ApiErrorCode;

  constructor(status: number, code: ApiErrorCode, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

export interface Actor {
  email: string;
  name: string;
  tenantId: string;
  tenantName: string;
  timezone: string;
  token: string;
}

export interface ActorsResponse {
  actors: Actor[];
}

export interface Course {
  id: number;
  title: string;
}

export interface CoursesResponse {
  items: Course[];
}

export type CertificateStatus = 'ACTIVE' | 'REVOKED';

export type SortBy = 'issued_local_date' | 'learner_name' | 'serial_number';

export type SortOrder = 'asc' | 'desc';

export interface CertificateListItem {
  id: number;
  serialNumber: string;
  courseId: number;
  courseTitle: string;
  learnerName: string;
  status: CertificateStatus;
  issuedAtUtc: string;
  issuedLocalDate: string;
  issuedLocalDateTime: string;
}

export interface Pagination {
  page: number;
  pageSize: number;
  total: number;
  totalPages: number;
}

export interface CertificatesResponse {
  items: CertificateListItem[];
  pagination: Pagination;
}

export interface ListCertificatesParams {
  q: string;
  sortBy: SortBy;
  sortOrder: SortOrder;
  page: number;
  pageSize: number;
}

export type AuditEventType = 'ISSUED' | 'REVOKED';

export interface AuditEvent {
  id: number;
  eventType: AuditEventType;
  actor: string;
  createdAtUtc: string;
  createdLocalDateTime: string;
}

export interface CertificateDetail {
  id: number;
  serialNumber: string;
  courseId: number;
  courseTitle: string;
  learnerId: number;
  learnerName: string;
  status: CertificateStatus;
  issuedAtUtc: string;
  issuedLocalDate: string;
  issuedLocalDateTime: string;
  revokedAtUtc: string | null;
  revokedLocalDateTime: string | null;
  auditEvents: AuditEvent[];
}

export interface RevokeCertificateResponse extends CertificateDetail {
  alreadyRevoked: boolean;
}

export type BulkIssueOutcomeStatus = 'issued' | 'skipped' | 'failed';

export interface BulkIssueOutcome {
  learnerId: number;
  learnerName: string;
  outcome: BulkIssueOutcomeStatus;
  reason: string | null;
  certificateId: number | null;
  serialNumber: string | null;
}

export interface BulkIssueSummary {
  total: number;
  issued: number;
  skipped: number;
  failed: number;
}

export interface BulkIssueResponse {
  idempotencyKey: string;
  replayed: boolean;
  courseId: number;
  courseTitle: string;
  summary: BulkIssueSummary;
  outcomes: BulkIssueOutcome[];
}

export interface ExportCertificatesParams {
  q: string;
  sortBy: SortBy;
  sortOrder: SortOrder;
}
