import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from '@/App';
import { Actor, BulkIssueResponse, CertificateDetail, CertificatesResponse, Course } from '@/api/types';

const ACTORS: Actor[] = [
  {
    email: 'alice@east.test',
    name: 'Alice (East)',
    tenantId: 'east',
    tenantName: 'East',
    timezone: 'Australia/Sydney',
    token: 'east-alice-token',
  },
  {
    email: 'bob@west.test',
    name: 'Bob (West)',
    tenantId: 'west',
    tenantName: 'West',
    timezone: 'Australia/Perth',
    token: 'west-bob-token',
  },
];

const EAST_COURSES: Course[] = [
  { id: 1, title: 'Safety 101' },
  { id: 2, title: 'Data Privacy 201' },
];

const WEST_COURSES: Course[] = [{ id: 10, title: 'Safety 101' }];

const EAST_CERTS_PAGE_1: CertificatesResponse = {
  items: [
    {
      id: 1,
      serialNumber: 'CERT-EAST-000001',
      courseId: 1,
      courseTitle: 'Safety 101',
      learnerName: 'Alex Lee',
      status: 'ACTIVE',
      issuedAtUtc: '2026-01-10T13:30:00Z',
      issuedLocalDate: '2026-01-11',
      issuedLocalDateTime: '2026-01-11 00:30',
    },
  ],
  pagination: { page: 1, pageSize: 20, total: 25, totalPages: 2 },
};

const WEST_CERTS_PAGE_1: CertificatesResponse = {
  items: [
    {
      id: 101,
      serialNumber: 'CERT-WEST-000101',
      courseId: 10,
      courseTitle: 'Safety 101',
      learnerName: 'Alex Lee',
      status: 'ACTIVE',
      issuedAtUtc: '2026-01-10T13:30:00Z',
      issuedLocalDate: '2026-01-10',
      issuedLocalDateTime: '2026-01-10 21:30',
    },
  ],
  pagination: { page: 1, pageSize: 20, total: 1, totalPages: 1 },
};

const EAST_DETAIL_ACTIVE: CertificateDetail = {
  id: 1,
  serialNumber: 'CERT-EAST-000001',
  courseId: 1,
  courseTitle: 'Safety 101',
  learnerId: 1,
  learnerName: 'Alex Lee',
  status: 'ACTIVE',
  issuedAtUtc: '2026-01-10T13:30:00Z',
  issuedLocalDate: '2026-01-11',
  issuedLocalDateTime: '2026-01-11 00:30',
  revokedAtUtc: null,
  revokedLocalDateTime: null,
  auditEvents: [
    {
      id: 1,
      eventType: 'ISSUED',
      actor: 'alice@east.test',
      createdAtUtc: '2026-01-10T13:30:00Z',
      createdLocalDateTime: '2026-01-11 00:30',
    },
  ],
};

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('Certificate Admin Console', () => {
  const fetchMock = vi.fn<typeof fetch>();

  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('loads actors, displays tenant-local timestamps verbatim, and resets state on actor switch (A1, A5)', async () => {
    const user = userEvent.setup();

    fetchMock.mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      const headers = new Headers(init?.headers);
      const token = headers.get('X-Actor-Token');

      if (url === '/api/actors') return jsonResponse({ actors: ACTORS });
      if (url === '/api/courses') {
        return jsonResponse({ items: token === 'west-bob-token' ? WEST_COURSES : EAST_COURSES });
      }
      if (url.startsWith('/api/certificates?')) {
        return jsonResponse(token === 'west-bob-token' ? WEST_CERTS_PAGE_1 : EAST_CERTS_PAGE_1);
      }
      return jsonResponse({ error: { code: 'NOT_FOUND', message: 'Not found' } }, 404);
    });

    render(<App />);

    // East tenant renders exact Sydney local time string without browser TZ conversion
    expect(await screen.findByText('CERT-EAST-000001')).toBeInTheDocument();
    expect(screen.getByText('2026-01-11 00:30')).toBeInTheDocument();
    expect(screen.getByText('2026-01-11')).toBeInTheDocument();

    // Advance to page 2 before switching actor
    await user.click(screen.getByRole('button', { name: /Next/i }));
    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([url]) => String(url).includes('page=2')),
      ).toBe(true);
    });

    // Switch actor to Bob (West)
    await user.selectOptions(screen.getByLabelText('Active actor'), 'west-bob-token');

    // West tenant renders Perth local time string verbatim and resets to page=1
    expect(await screen.findByText('CERT-WEST-000101')).toBeInTheDocument();
    expect(screen.getByText('2026-01-10 21:30')).toBeInTheDocument();
    expect(screen.getByText('2026-01-10')).toBeInTheDocument();

    const westCertCalls = fetchMock.mock.calls.filter(([url, init]) => {
      const token = new Headers(init?.headers).get('X-Actor-Token');
      return String(url).startsWith('/api/certificates?') && token === 'west-bob-token';
    });
    expect(westCertCalls.length).toBeGreaterThan(0);
    expect(String(westCertCalls[0][0])).toContain('page=1');
  });

  it('supports search, empty state, and error state with retry', async () => {
    const user = userEvent.setup();
    let failFirstCertRequest = true;

    fetchMock.mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url === '/api/actors') return jsonResponse({ actors: ACTORS });
      if (url === '/api/courses') return jsonResponse({ items: EAST_COURSES });
      if (url.startsWith('/api/certificates?')) {
        if (failFirstCertRequest) {
          failFirstCertRequest = false;
          return jsonResponse(
            { error: { code: 'INTERNAL_ERROR', message: 'Database unavailable' } },
            500,
          );
        }
        if (url.includes('q=Nobody')) {
          return jsonResponse({
            items: [],
            pagination: { page: 1, pageSize: 20, total: 0, totalPages: 0 },
          });
        }
        return jsonResponse(EAST_CERTS_PAGE_1);
      }
      return jsonResponse({}, 404);
    });

    render(<App />);

    // Error state shows message and Retry button
    expect(await screen.findByText('Failed to load certificates')).toBeInTheDocument();
    expect(screen.getByText('Database unavailable')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /Retry/i }));
    expect(await screen.findByText('CERT-EAST-000001')).toBeInTheDocument();

    // Search returning zero rows shows Empty state with Clear search
    await user.type(screen.getByLabelText('Search by learner name or serial number'), 'Nobody');
    await user.click(screen.getByRole('button', { name: 'Search' }));

    expect(await screen.findByText('No certificates matched "Nobody"')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(await screen.findByText('CERT-EAST-000001')).toBeInTheDocument();
  });

  it('runs bulk issue with UUID Idempotency-Key, disables duplicate submit, and renders outcomes (A2, A4)', async () => {
    const user = userEvent.setup();

    let resolveBulk!: (res: Response) => void;
    let capturedIdempotencyKey: string | null = null;

    const bulkPayload: BulkIssueResponse = {
      idempotencyKey: 'test-uuid-1234',
      replayed: false,
      courseId: 1,
      courseTitle: 'Safety 101',
      summary: { total: 3, issued: 1, skipped: 2, failed: 0 },
      outcomes: [
        {
          learnerId: 2,
          learnerName: 'Jordan Park',
          outcome: 'issued',
          reason: null,
          certificateId: 5,
          serialNumber: 'CERT-EAST-000005',
        },
        {
          learnerId: 3,
          learnerName: 'Sam Rivera',
          outcome: 'skipped',
          reason: 'enrollment_incomplete',
          certificateId: null,
          serialNumber: null,
        },
        {
          learnerId: 1,
          learnerName: 'Alex Lee',
          outcome: 'skipped',
          reason: 'already_certified',
          certificateId: 1,
          serialNumber: 'CERT-EAST-000001',
        },
      ],
    };

    fetchMock.mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url === '/api/actors') return jsonResponse({ actors: ACTORS });
      if (url === '/api/courses') return jsonResponse({ items: EAST_COURSES });
      if (url.startsWith('/api/certificates?')) return jsonResponse(EAST_CERTS_PAGE_1);
      if (url === '/api/certificates/bulk-issue') {
        capturedIdempotencyKey = new Headers(init?.headers).get('Idempotency-Key');
        return new Promise<Response>((resolve) => {
          resolveBulk = resolve;
        });
      }
      return jsonResponse({}, 404);
    });

    render(<App />);
    expect(await screen.findByText('CERT-EAST-000001')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /Bulk Issue/i }));
    const dialog = await screen.findByRole('dialog');

    const submitBtn = within(dialog).getByRole('button', { name: 'Issue Certificates' });
    await user.click(submitBtn);

    // Button disabled while in flight & status shows Issuing...
    await waitFor(() => {
      expect(within(dialog).getByRole('button', { name: 'Issuing...' })).toBeDisabled();
    });
    expect(capturedIdempotencyKey).toBeTruthy();

    resolveBulk(jsonResponse(bulkPayload));

    expect(await within(dialog).findByText('Completed')).toBeInTheDocument();
    expect(within(dialog).getByText('Jordan Park')).toBeInTheDocument();
    expect(within(dialog).getByText('enrollment_incomplete')).toBeInTheDocument();
    expect(within(dialog).getByText('already_certified')).toBeInTheDocument();
    expect(within(dialog).getByText('CERT-EAST-000005')).toBeInTheDocument();
  });

  it('opens certificate detail drawer, requires confirmation before revoke, and renders audit trail (A7)', async () => {
    const user = userEvent.setup();

    fetchMock.mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url === '/api/actors') return jsonResponse({ actors: ACTORS });
      if (url === '/api/courses') return jsonResponse({ items: EAST_COURSES });
      if (url.startsWith('/api/certificates?')) return jsonResponse(EAST_CERTS_PAGE_1);
      if (url === '/api/certificates/1') return jsonResponse(EAST_DETAIL_ACTIVE);
      if (url === '/api/certificates/1/revoke') {
        return jsonResponse({
          ...EAST_DETAIL_ACTIVE,
          status: 'REVOKED',
          revokedAtUtc: '2026-01-11T01:00:00Z',
          revokedLocalDateTime: '2026-01-11 12:00',
          alreadyRevoked: false,
          auditEvents: [
            ...EAST_DETAIL_ACTIVE.auditEvents,
            {
              id: 2,
              eventType: 'REVOKED',
              actor: 'alice@east.test',
              createdAtUtc: '2026-01-11T01:00:00Z',
              createdLocalDateTime: '2026-01-11 12:00',
            },
          ],
        });
      }
      return jsonResponse({}, 404);
    });

    render(<App />);
    expect(await screen.findByText('CERT-EAST-000001')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'View' }));
    const drawer = await screen.findByRole('dialog');

    expect(within(drawer).getByText('Audit Trail (1)')).toBeInTheDocument();
    expect(within(drawer).getByText('ISSUED')).toBeInTheDocument();

    // First click opens confirmation without calling revoke endpoint yet
    await user.click(within(drawer).getByRole('button', { name: /Revoke Certificate/i }));
    expect(
      fetchMock.mock.calls.some(([url]) => String(url).includes('/revoke')),
    ).toBe(false);
    expect(
      within(drawer).getByText(/Are you sure you want to revoke certificate/i),
    ).toBeInTheDocument();

    // Confirm triggers revoke and appends REVOKED audit event
    await user.click(within(drawer).getByRole('button', { name: 'Confirm Revoke' }));

    expect(await within(drawer).findByText('Audit Trail (2)')).toBeInTheDocument();
    expect(within(drawer).getByText('Certificate Revoked')).toBeInTheDocument();
    expect(within(drawer).getAllByText('2026-01-11 12:00')).toHaveLength(2);
    expect(
      within(drawer).queryByRole('button', { name: /Revoke Certificate/i }),
    ).not.toBeInTheDocument();
  });

  it('displays 409 Conflict error cleanly during bulk issue (A3)', async () => {
    const user = userEvent.setup();

    fetchMock.mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url === '/api/actors') return jsonResponse({ actors: ACTORS });
      if (url === '/api/courses') return jsonResponse({ items: EAST_COURSES });
      if (url.startsWith('/api/certificates?')) return jsonResponse(EAST_CERTS_PAGE_1);
      if (url === '/api/certificates/bulk-issue') {
        return jsonResponse(
          {
            error: {
              code: 'CONFLICT',
              message: 'Idempotency-Key was already used with a different request payload',
            },
          },
          409,
        );
      }
      return jsonResponse({}, 404);
    });

    render(<App />);
    expect(await screen.findByText('CERT-EAST-000001')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /Bulk Issue/i }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Issue Certificates' }));

    expect(
      await within(dialog).findByText(
        'Idempotency-Key was already used with a different request payload',
      ),
    ).toBeInTheDocument();
    expect(within(dialog).getByText('Error')).toBeInTheDocument();
  });

  it('exports CSV preserving current search and sort without blocking list interactions (A6)', async () => {
    const user = userEvent.setup();
    let exportUrl = '';
    let exportToken: string | null = null;

    const createObjectURLSpy = vi.fn(() => 'blob:mock-csv');
    const revokeObjectURLSpy = vi.fn();
    vi.stubGlobal('URL', {
      ...URL,
      createObjectURL: createObjectURLSpy,
      revokeObjectURL: revokeObjectURLSpy,
    });
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});

    fetchMock.mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url === '/api/actors') return jsonResponse({ actors: ACTORS });
      if (url === '/api/courses') return jsonResponse({ items: EAST_COURSES });
      if (url.startsWith('/api/certificates?')) return jsonResponse(EAST_CERTS_PAGE_1);
      if (url.startsWith('/api/certificates/export?')) {
        exportUrl = url;
        exportToken = new Headers(init?.headers).get('X-Actor-Token');
        return new Response(
          'learner_name,course_title,serial_number,issued_local_date\nAlex Lee,Safety 101,CERT-EAST-000001,2026-01-11\n',
          {
            status: 200,
            headers: {
              'Content-Type': 'text/csv; charset=utf-8',
              'Content-Disposition': 'attachment; filename="certificates-east.csv"',
            },
          },
        );
      }
      return jsonResponse({}, 404);
    });

    render(<App />);
    expect(await screen.findByText('CERT-EAST-000001')).toBeInTheDocument();

    // Apply search + sort
    await user.type(screen.getByLabelText('Search by learner name or serial number'), 'Alex');
    await user.click(screen.getByRole('button', { name: 'Search' }));
    await user.selectOptions(screen.getByLabelText('Sort by'), 'learner_name');
    await user.selectOptions(screen.getByLabelText('Sort order'), 'asc');

    await user.click(screen.getByRole('button', { name: /Export CSV/i }));

    await waitFor(() => {
      expect(clickSpy).toHaveBeenCalledTimes(1);
    });
    expect(exportToken).toBe('east-alice-token');
    expect(exportUrl).toContain('q=Alex');
    expect(exportUrl).toContain('sortBy=learner_name');
    expect(exportUrl).toContain('sortOrder=asc');
  });
});
