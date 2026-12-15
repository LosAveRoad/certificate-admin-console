import React from 'react';
import {
  AlertCircle,
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronLeft,
  ChevronRight,
  Download,
  FileCheck2,
  FilePlus2,
  Loader2,
  RefreshCw,
  Search,
  X,
} from 'lucide-react';
import {
  Actor,
  CertificateListItem,
  Pagination,
  SortBy,
  SortOrder,
} from '@/api/types';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { NativeSelect } from '@/components/ui/native-select';
import { Skeleton } from '@/components/ui/skeleton';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';

interface CertificateListProps {
  actor: Actor;
  items: CertificateListItem[];
  pagination: Pagination;
  loading: boolean;
  error: string | null;
  searchInput: string;
  appliedQuery: string;
  sortBy: SortBy;
  sortOrder: SortOrder;
  exporting: boolean;
  exportError: string | null;
  onSearchInputChange: (value: string) => void;
  onSearchSubmit: (e: React.FormEvent) => void;
  onClearSearch: () => void;
  onSortByChange: (sortBy: SortBy) => void;
  onSortOrderChange: (sortOrder: SortOrder) => void;
  onColumnSortClick: (column: SortBy) => void;
  onPageChange: (page: number) => void;
  onPageSizeChange: (pageSize: number) => void;
  onRetry: () => void;
  onSelectCertificate: (certificateId: number) => void;
  onOpenBulkIssue: () => void;
  onExportCsv: () => void;
  onDismissExportError: () => void;
}

const SORT_LABELS: Record<SortBy, string> = {
  issued_local_date: 'Issue Date (Tenant Local)',
  learner_name: 'Learner Name',
  serial_number: 'Serial Number',
};

export const CertificateList: React.FC<CertificateListProps> = ({
  actor,
  items,
  pagination,
  loading,
  error,
  searchInput,
  appliedQuery,
  sortBy,
  sortOrder,
  exporting,
  exportError,
  onSearchInputChange,
  onSearchSubmit,
  onClearSearch,
  onSortByChange,
  onSortOrderChange,
  onColumnSortClick,
  onPageChange,
  onPageSizeChange,
  onRetry,
  onSelectCertificate,
  onOpenBulkIssue,
  onExportCsv,
  onDismissExportError,
}) => {
  const renderSortIndicator = (column: SortBy) => {
    if (sortBy !== column) {
      return <ArrowUpDown className="h-3.5 w-3.5 text-slate-400" aria-hidden="true" />;
    }
    return sortOrder === 'asc' ? (
      <ArrowUp className="h-3.5 w-3.5 text-[#0056D2]" aria-hidden="true" />
    ) : (
      <ArrowDown className="h-3.5 w-3.5 text-[#0056D2]" aria-hidden="true" />
    );
  };

  const getAriaSort = (column: SortBy): 'ascending' | 'descending' | 'none' => {
    if (sortBy !== column) {
      return 'none';
    }
    return sortOrder === 'asc' ? 'ascending' : 'descending';
  };

  const rangeStart = pagination.total === 0 ? 0 : (pagination.page - 1) * pagination.pageSize + 1;
  const rangeEnd = Math.min(pagination.page * pagination.pageSize, pagination.total);

  return (
    <section aria-label="Certificates" className="space-y-5">
      {/* Page Hero / Action Header */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div className="space-y-1">
          <div className="flex items-center gap-2.5">
            <h2 className="text-2xl font-bold tracking-tight text-slate-900">Certificates</h2>
            {!loading && !error && (
              <Badge variant="secondary" className="tabular-nums">
                {pagination.total.toLocaleString()} total
              </Badge>
            )}
          </div>
          <p className="text-sm text-slate-600">
            Showing tenant-local dates for{' '}
            <strong className="font-semibold text-slate-900">{actor.tenantName}</strong>{' '}
            <span className="font-mono text-xs text-slate-500">({actor.timezone})</span>
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <Button
            type="button"
            variant="outline"
            onClick={onExportCsv}
            disabled={exporting}
          >
            {exporting ? (
              <Loader2 className="h-4 w-4 animate-spin text-[#0056D2]" aria-hidden="true" />
            ) : (
              <Download className="h-4 w-4" aria-hidden="true" />
            )}
            {exporting ? 'Exporting CSV…' : 'Export CSV'}
          </Button>
          <Button type="button" onClick={onOpenBulkIssue}>
            <FilePlus2 className="h-4 w-4" aria-hidden="true" />
            Bulk Issue
          </Button>
        </div>
      </div>

      {/* Non-blocking CSV export error banner */}
      {exportError && (
        <Alert variant="destructive" className="items-center justify-between">
          <div className="flex items-center gap-2.5">
            <AlertCircle className="h-4 w-4 shrink-0" aria-hidden="true" />
            <AlertDescription>CSV export failed: {exportError}</AlertDescription>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={onDismissExportError}
            aria-label="Dismiss export error"
            className="h-7 px-2 text-red-700 hover:bg-red-100 hover:text-red-900"
          >
            <X className="h-3.5 w-3.5" />
            Dismiss
          </Button>
        </Alert>
      )}

      {/* Main Registry Card */}
      <Card className="overflow-hidden">
        {/* Search & Sort Toolbar */}
        <div className="flex flex-col gap-3 border-b border-slate-200 bg-white p-4 lg:flex-row lg:items-center lg:justify-between">
          <form
            className="flex flex-1 flex-wrap items-center gap-2"
            onSubmit={onSearchSubmit}
            role="search"
          >
            <div className="relative min-w-[240px] flex-1 sm:max-w-md">
              <Search
                className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400"
                aria-hidden="true"
              />
              <Input
                type="search"
                aria-label="Search by learner name or serial number"
                className="pl-9"
                placeholder="Search by learner name or serial number…"
                value={searchInput}
                onChange={(e) => onSearchInputChange(e.target.value)}
              />
            </div>
            <Button type="submit" variant="secondary">
              Search
            </Button>
            {(searchInput !== '' || appliedQuery !== '') && (
              <Button type="button" variant="ghost" onClick={onClearSearch}>
                Clear
              </Button>
            )}
          </form>

          <div className="flex flex-wrap items-center gap-3">
            <label className="flex items-center gap-2">
              <span className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                Sort by
              </span>
              <NativeSelect
                aria-label="Sort by"
                value={sortBy}
                onChange={(e) => onSortByChange(e.target.value as SortBy)}
              >
                {(Object.keys(SORT_LABELS) as SortBy[]).map((key) => (
                  <option key={key} value={key}>
                    {SORT_LABELS[key]}
                  </option>
                ))}
              </NativeSelect>
            </label>

            <label className="flex items-center gap-2">
              <span className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                Order
              </span>
              <NativeSelect
                aria-label="Sort order"
                value={sortOrder}
                onChange={(e) => onSortOrderChange(e.target.value as SortOrder)}
              >
                <option value="desc">Descending</option>
                <option value="asc">Ascending</option>
              </NativeSelect>
            </label>
          </div>
        </div>

        {/* Loading State */}
        {loading && (
          <div className="p-6" role="status" aria-live="polite">
            <div className="mb-5 flex items-center gap-2.5 text-sm font-medium text-slate-600">
              <Loader2 className="h-4 w-4 animate-spin text-[#0056D2]" aria-hidden="true" />
              <span>Loading certificates for {actor.tenantName}…</span>
            </div>
            <div className="space-y-3">
              {[0, 1, 2, 3, 4].map((idx) => (
                <div key={idx} className="grid grid-cols-12 items-center gap-4 py-1">
                  <Skeleton className="col-span-3 h-5" />
                  <Skeleton className="col-span-2 h-5" />
                  <Skeleton className="col-span-3 h-5" />
                  <Skeleton className="col-span-2 h-5" />
                  <Skeleton className="col-span-2 h-5" />
                </div>
              ))}
            </div>
          </div>
        )}

        {/* Error State */}
        {!loading && error && (
          <div
            className="flex flex-col items-center justify-center px-6 py-14 text-center"
            role="alert"
          >
            <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-red-50 text-red-600">
              <AlertCircle className="h-6 w-6" aria-hidden="true" />
            </div>
            <h3 className="text-base font-semibold text-slate-900">
              Failed to load certificates
            </h3>
            <p className="mt-1 max-w-md text-sm text-slate-500">{error}</p>
            <Button type="button" variant="outline" className="mt-4" onClick={onRetry}>
              <RefreshCw className="h-4 w-4" aria-hidden="true" />
              Retry
            </Button>
          </div>
        )}

        {/* Empty State */}
        {!loading && !error && items.length === 0 && (
          <div className="flex flex-col items-center justify-center px-6 py-16 text-center">
            <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-[#EFF6FF] text-[#0056D2]">
              <FileCheck2 className="h-6 w-6" aria-hidden="true" />
            </div>
            <h3 className="text-base font-semibold text-slate-900">
              {appliedQuery
                ? `No certificates matched "${appliedQuery}"`
                : 'No certificates found'}
            </h3>
            <p className="mt-1 max-w-md text-sm text-slate-500">
              {appliedQuery
                ? 'Try another learner name or serial number, or clear the search filter.'
                : 'Issue certificates for a course using the Bulk Issue button above.'}
            </p>
            {appliedQuery && (
              <Button type="button" variant="outline" className="mt-4" onClick={onClearSearch}>
                Clear search
              </Button>
            )}
          </div>
        )}

        {/* Data Table & Pagination */}
        {!loading && !error && items.length > 0 && (
          <>
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead aria-sort={getAriaSort('serial_number')}>
                    <button
                      type="button"
                      className="inline-flex items-center gap-1.5 font-semibold text-slate-600 hover:text-[#0056D2] cursor-pointer"
                      onClick={() => onColumnSortClick('serial_number')}
                    >
                      Serial Number {renderSortIndicator('serial_number')}
                    </button>
                  </TableHead>
                  <TableHead aria-sort={getAriaSort('learner_name')}>
                    <button
                      type="button"
                      className="inline-flex items-center gap-1.5 font-semibold text-slate-600 hover:text-[#0056D2] cursor-pointer"
                      onClick={() => onColumnSortClick('learner_name')}
                    >
                      Learner {renderSortIndicator('learner_name')}
                    </button>
                  </TableHead>
                  <TableHead>Course</TableHead>
                  <TableHead aria-sort={getAriaSort('issued_local_date')}>
                    <button
                      type="button"
                      className="inline-flex items-center gap-1.5 font-semibold text-slate-600 hover:text-[#0056D2] cursor-pointer"
                      onClick={() => onColumnSortClick('issued_local_date')}
                    >
                      Issued ({actor.timezone}) {renderSortIndicator('issued_local_date')}
                    </button>
                  </TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead className="text-right">Action</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((cert) => (
                  <TableRow
                    key={cert.id}
                    className="cursor-pointer"
                    onClick={() => onSelectCertificate(cert.id)}
                  >
                    <TableCell>
                      <span className="rounded bg-slate-100 px-2 py-0.5 font-mono text-xs font-medium text-slate-700">
                        {cert.serialNumber}
                      </span>
                    </TableCell>
                    <TableCell className="font-semibold text-slate-900">
                      {cert.learnerName}
                    </TableCell>
                    <TableCell className="text-slate-700">{cert.courseTitle}</TableCell>
                    <TableCell>
                      <div className="font-medium tabular-nums text-slate-900">
                        {cert.issuedLocalDateTime}
                      </div>
                      <div className="text-xs tabular-nums text-slate-500">
                        {cert.issuedLocalDate}
                      </div>
                    </TableCell>
                    <TableCell>
                      <Badge variant={cert.status === 'ACTIVE' ? 'success' : 'destructive'}>
                        <span
                          className={`h-1.5 w-1.5 rounded-full ${
                            cert.status === 'ACTIVE' ? 'bg-emerald-600' : 'bg-red-600'
                          }`}
                          aria-hidden="true"
                        />
                        {cert.status}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-right">
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        className="text-[#0056D2] hover:bg-[#EFF6FF] hover:text-[#00419E]"
                        onClick={(e) => {
                          e.stopPropagation();
                          onSelectCertificate(cert.id);
                        }}
                      >
                        View
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>

            {/* Pagination Bar */}
            <div
              className="flex flex-col gap-3 border-t border-slate-200 bg-slate-50/60 px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
              aria-label="Pagination"
            >
              <div className="flex flex-wrap items-center gap-4 text-sm text-slate-600">
                <span className="tabular-nums">
                  Showing <strong className="font-semibold text-slate-900">{rangeStart}</strong>–
                  <strong className="font-semibold text-slate-900">{rangeEnd}</strong> of{' '}
                  <strong className="font-semibold text-slate-900">
                    {pagination.total.toLocaleString()}
                  </strong>
                </span>
                <label className="flex items-center gap-2">
                  <span className="text-xs font-medium text-slate-500">Per page</span>
                  <NativeSelect
                    aria-label="Page size"
                    className="h-8 py-1 text-xs"
                    value={pagination.pageSize}
                    onChange={(e) => onPageSizeChange(Number(e.target.value))}
                  >
                    {[10, 20, 50, 100].map((size) => (
                      <option key={size} value={size}>
                        {size}
                      </option>
                    ))}
                  </NativeSelect>
                </label>
              </div>

              <div className="flex items-center gap-2">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={pagination.page <= 1}
                  onClick={() => onPageChange(pagination.page - 1)}
                >
                  <ChevronLeft className="h-4 w-4" aria-hidden="true" />
                  Previous
                </Button>
                <span className="px-2 text-xs font-medium tabular-nums text-slate-600">
                  Page <strong className="text-slate-900">{pagination.page}</strong> of{' '}
                  <strong className="text-slate-900">{Math.max(pagination.totalPages, 1)}</strong>
                </span>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={pagination.page >= pagination.totalPages}
                  onClick={() => onPageChange(pagination.page + 1)}
                >
                  Next
                  <ChevronRight className="h-4 w-4" aria-hidden="true" />
                </Button>
              </div>
            </div>
          </>
        )}
      </Card>
    </section>
  );
};
