import {
  Actor,
  ActorsResponse,
  ApiError,
  ApiErrorBody,
  BulkIssueResponse,
  CertificateDetail,
  CertificatesResponse,
  Course,
  CoursesResponse,
  ExportCertificatesParams,
  ListCertificatesParams,
  RevokeCertificateResponse,
} from './types';

const API_BASE = '/api';

async function parseApiError(response: Response): Promise<ApiError> {
  let code = 'INTERNAL_ERROR';
  let message = `Request failed with status ${response.status}`;

  try {
    const text = await response.text();
    if (text) {
      const parsed = JSON.parse(text) as Partial<ApiErrorBody>;
      if (parsed?.error?.code) {
        code = parsed.error.code;
      }
      if (parsed?.error?.message) {
        message = parsed.error.message;
      }
    }
  } catch {
    // Keep fallback status error message if body is not valid JSON
  }

  return new ApiError(response.status, code, message);
}

async function requestJson<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, init);
  if (!response.ok) {
    throw await parseApiError(response);
  }
  return (await response.json()) as T;
}

export function generateIdempotencyKey(): string {
  if (typeof globalThis.crypto !== 'undefined' && typeof globalThis.crypto.randomUUID === 'function') {
    return globalThis.crypto.randomUUID();
  }
  // RFC 4122 v4 fallback
  const hex = '0123456789abcdef';
  let uuid = '';
  for (let i = 0; i < 36; i++) {
    if (i === 8 || i === 13 || i === 18 || i === 23) {
      uuid += '-';
    } else if (i === 14) {
      uuid += '4';
    } else {
      const rand = Math.floor(Math.random() * 16);
      uuid += hex[i === 19 ? (rand & 0x3) | 0x8 : rand];
    }
  }
  return uuid;
}

export function extractFilenameFromContentDisposition(
  headerValue: string | null,
  fallback = 'certificates.csv',
): string {
  if (!headerValue) {
    return fallback;
  }

  // RFC 5987 filename*=UTF-8''...
  const starMatch = /filename\*\s*=\s*UTF-8''([^;]+)/i.exec(headerValue);
  if (starMatch?.[1]) {
    try {
      const decoded = decodeURIComponent(starMatch[1].trim());
      if (decoded) {
        return decoded;
      }
    } catch {
      // Fallback to regular filename match
    }
  }

  // Standard filename="..." or filename=...
  const quotedMatch = /filename\s*=\s*"([^"]+)"/i.exec(headerValue);
  if (quotedMatch?.[1]) {
    return quotedMatch[1].trim();
  }

  const unquotedMatch = /filename\s*=\s*([^;\s]+)/i.exec(headerValue);
  if (unquotedMatch?.[1]) {
    return unquotedMatch[1].trim();
  }

  return fallback;
}

export function triggerBlobDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  anchor.style.display = 'none';
  document.body.appendChild(anchor);
  anchor.click();
  document.body.removeChild(anchor);
  setTimeout(() => {
    URL.revokeObjectURL(url);
  }, 0);
}

export async function listActors(signal?: AbortSignal): Promise<Actor[]> {
  const data = await requestJson<ActorsResponse>(`${API_BASE}/actors`, {
    method: 'GET',
    signal,
  });
  return data.actors;
}

export async function listCourses(token: string, signal?: AbortSignal): Promise<Course[]> {
  const data = await requestJson<CoursesResponse>(`${API_BASE}/courses`, {
    method: 'GET',
    headers: {
      'X-Actor-Token': token,
    },
    signal,
  });
  return data.items;
}

export async function listCertificates(
  token: string,
  params: ListCertificatesParams,
  signal?: AbortSignal,
): Promise<CertificatesResponse> {
  const query = new URLSearchParams();
  if (params.q.trim() !== '') {
    query.set('q', params.q.trim());
  }
  query.set('sortBy', params.sortBy);
  query.set('sortOrder', params.sortOrder);
  query.set('page', String(params.page));
  query.set('pageSize', String(params.pageSize));

  return requestJson<CertificatesResponse>(`${API_BASE}/certificates?${query.toString()}`, {
    method: 'GET',
    headers: {
      'X-Actor-Token': token,
    },
    signal,
  });
}

export async function getCertificateDetail(
  token: string,
  id: number,
  signal?: AbortSignal,
): Promise<CertificateDetail> {
  return requestJson<CertificateDetail>(`${API_BASE}/certificates/${id}`, {
    method: 'GET',
    headers: {
      'X-Actor-Token': token,
    },
    signal,
  });
}

export async function bulkIssueCertificates(
  token: string,
  courseId: number,
  idempotencyKey: string,
): Promise<BulkIssueResponse> {
  return requestJson<BulkIssueResponse>(`${API_BASE}/certificates/bulk-issue`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-Actor-Token': token,
      'Idempotency-Key': idempotencyKey,
    },
    body: JSON.stringify({ courseId }),
  });
}

export async function revokeCertificate(
  token: string,
  id: number,
): Promise<RevokeCertificateResponse> {
  return requestJson<RevokeCertificateResponse>(`${API_BASE}/certificates/${id}/revoke`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-Actor-Token': token,
    },
    body: JSON.stringify({}),
  });
}

export async function exportCertificatesCsv(
  token: string,
  params: ExportCertificatesParams,
  signal?: AbortSignal,
): Promise<{ blob: Blob; filename: string }> {
  const query = new URLSearchParams();
  if (params.q.trim() !== '') {
    query.set('q', params.q.trim());
  }
  query.set('sortBy', params.sortBy);
  query.set('sortOrder', params.sortOrder);

  const response = await fetch(`${API_BASE}/certificates/export?${query.toString()}`, {
    method: 'GET',
    headers: {
      'X-Actor-Token': token,
    },
    signal,
  });

  if (!response.ok) {
    throw await parseApiError(response);
  }

  const blob = await response.blob();
  const contentDisposition = response.headers.get('Content-Disposition');
  const filename = extractFilenameFromContentDisposition(contentDisposition, 'certificates.csv');
  return { blob, filename };
}
