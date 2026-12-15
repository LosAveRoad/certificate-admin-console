import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AlertCircle, Loader2, RefreshCw } from 'lucide-react';
import {
  exportCertificatesCsv,
  listActors,
  listCertificates,
  listCourses,
  triggerBlobDownload,
} from '@/api/client';
import {
  Actor,
  CertificateListItem,
  Course,
  Pagination,
  SortBy,
  SortOrder,
} from '@/api/types';
import { BulkIssueModal } from '@/components/BulkIssueModal';
import { CertificateDetailDrawer } from '@/components/CertificateDetailDrawer';
import { CertificateList } from '@/components/CertificateList';
import { Header } from '@/components/Header';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';

const DEFAULT_PAGINATION: Pagination = {
  page: 1,
  pageSize: 20,
  total: 0,
  totalPages: 1,
};

export const App: React.FC = () => {
  // Actor context state
  const [actors, setActors] = useState<Actor[]>([]);
  const [selectedToken, setSelectedToken] = useState<string>('');
  const [actorsLoading, setActorsLoading] = useState<boolean>(true);
  const [actorsError, setActorsError] = useState<string | null>(null);

  // Courses state (tenant-scoped)
  const [courses, setCourses] = useState<Course[]>([]);
  const [coursesLoading, setCoursesLoading] = useState<boolean>(false);
  const [coursesError, setCoursesError] = useState<string | null>(null);

  // Certificate list query & data state
  const [searchInput, setSearchInput] = useState<string>('');
  const [appliedQuery, setAppliedQuery] = useState<string>('');
  const [sortBy, setSortBy] = useState<SortBy>('issued_local_date');
  const [sortOrder, setSortOrder] = useState<SortOrder>('desc');
  const [page, setPage] = useState<number>(1);
  const [pageSize, setPageSize] = useState<number>(20);
  const [listReloadKey, setListReloadKey] = useState<number>(0);

  const [certificates, setCertificates] = useState<CertificateListItem[]>([]);
  const [pagination, setPagination] = useState<Pagination>(DEFAULT_PAGINATION);
  const [listLoading, setListLoading] = useState<boolean>(false);
  const [listError, setListError] = useState<string | null>(null);

  // Detail drawer & Bulk issue modal state
  const [selectedCertificateId, setSelectedCertificateId] = useState<number | null>(null);
  const [bulkModalOpen, setBulkModalOpen] = useState<boolean>(false);

  // Non-blocking CSV export state
  const [exporting, setExporting] = useState<boolean>(false);
  const [exportError, setExportError] = useState<string | null>(null);
  const exportAbortRef = useRef<AbortController | null>(null);

  const selectedActor = useMemo(
    () => actors.find((a) => a.token === selectedToken) ?? null,
    [actors, selectedToken],
  );

  // Load actors on mount
  const fetchActors = useCallback(async (signal?: AbortSignal) => {
    setActorsLoading(true);
    setActorsError(null);
    try {
      const list = await listActors(signal);
      if (signal?.aborted) return;
      setActors(list);
      setSelectedToken((prev) => {
        if (prev && list.some((a) => a.token === prev)) {
          return prev;
        }
        return list[0]?.token ?? '';
      });
    } catch (err) {
      if (signal?.aborted) return;
      setActorsError(err instanceof Error ? err.message : 'Failed to load actors');
    } finally {
      if (!signal?.aborted) {
        setActorsLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void fetchActors(controller.signal);
    return () => controller.abort();
  }, [fetchActors]);

  // Load tenant-scoped courses whenever actor changes
  const fetchCourses = useCallback(async (token: string, signal?: AbortSignal) => {
    setCoursesLoading(true);
    setCoursesError(null);
    try {
      const items = await listCourses(token, signal);
      if (!signal?.aborted) {
        setCourses(items);
      }
    } catch (err) {
      if (signal?.aborted) return;
      setCourses([]);
      setCoursesError(err instanceof Error ? err.message : 'Failed to load courses');
    } finally {
      if (!signal?.aborted) {
        setCoursesLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    if (!selectedToken) {
      setCourses([]);
      return;
    }
    const controller = new AbortController();
    void fetchCourses(selectedToken, controller.signal);
    return () => controller.abort();
  }, [selectedToken, fetchCourses]);

  // Load tenant-scoped certificates whenever actor or query params change
  useEffect(() => {
    if (!selectedToken) {
      setCertificates([]);
      setPagination(DEFAULT_PAGINATION);
      return;
    }

    const controller = new AbortController();
    setListLoading(true);
    setListError(null);

    listCertificates(
      selectedToken,
      {
        q: appliedQuery,
        sortBy,
        sortOrder,
        page,
        pageSize,
      },
      controller.signal,
    )
      .then((res) => {
        if (controller.signal.aborted) return;
        setCertificates(res.items);
        setPagination(res.pagination);
      })
      .catch((err: unknown) => {
        if (controller.signal.aborted) return;
        setListError(err instanceof Error ? err.message : 'Failed to load certificates');
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setListLoading(false);
        }
      });

    return () => controller.abort();
  }, [selectedToken, appliedQuery, sortBy, sortOrder, page, pageSize, listReloadKey]);

  // Abort any in-flight export on unmount
  useEffect(() => {
    return () => {
      exportAbortRef.current?.abort();
    };
  }, []);

  const handleSelectActor = (nextToken: string) => {
    if (nextToken === selectedToken) return;
    exportAbortRef.current?.abort();
    exportAbortRef.current = null;
    setExporting(false);
    setExportError(null);

    // Contract requirement: reset page=1, clear search/detail/bulk-issue results, reload courses & certs
    setSelectedToken(nextToken);
    setPage(1);
    setSearchInput('');
    setAppliedQuery('');
    setSelectedCertificateId(null);
    setBulkModalOpen(false);
  };

  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = searchInput.trim();
    setPage(1);
    if (trimmed === appliedQuery) {
      setListReloadKey((k) => k + 1);
    } else {
      setAppliedQuery(trimmed);
    }
  };

  const handleClearSearch = () => {
    setSearchInput('');
    setAppliedQuery('');
    setPage(1);
  };

  const handleSortByChange = (nextSortBy: SortBy) => {
    setSortBy(nextSortBy);
    setPage(1);
  };

  const handleSortOrderChange = (nextSortOrder: SortOrder) => {
    setSortOrder(nextSortOrder);
    setPage(1);
  };

  const handleColumnSortClick = (column: SortBy) => {
    if (sortBy === column) {
      setSortOrder((prev) => (prev === 'asc' ? 'desc' : 'asc'));
    } else {
      setSortBy(column);
      setSortOrder(column === 'issued_local_date' ? 'desc' : 'asc');
    }
    setPage(1);
  };

  const handlePageSizeChange = (nextSize: number) => {
    setPageSize(nextSize);
    setPage(1);
  };

  const handleExportCsv = async () => {
    if (!selectedToken || exporting) return;
    exportAbortRef.current?.abort();
    const controller = new AbortController();
    exportAbortRef.current = controller;

    setExporting(true);
    setExportError(null);
    try {
      const { blob, filename } = await exportCertificatesCsv(
        selectedToken,
        {
          q: appliedQuery,
          sortBy,
          sortOrder,
        },
        controller.signal,
      );
      if (controller.signal.aborted) return;
      triggerBlobDownload(blob, filename);
    } catch (err) {
      if (controller.signal.aborted) return;
      setExportError(err instanceof Error ? err.message : 'Export failed');
    } finally {
      if (!controller.signal.aborted) {
        setExporting(false);
      }
    }
  };

  const triggerListRefresh = useCallback(() => {
    setListReloadKey((k) => k + 1);
  }, []);

  return (
    <div className="min-h-screen bg-[#F5F7FA] text-[#1F1F1F]">
      <Header
        actors={actors}
        selectedActor={selectedActor}
        actorsLoading={actorsLoading}
        onSelectActor={handleSelectActor}
      />

      <main className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:px-8">
        {actorsLoading && !selectedActor && (
          <Card className="flex flex-col items-center justify-center px-6 py-16 text-center">
            <Loader2 className="h-6 w-6 animate-spin text-[#0056D2]" aria-hidden="true" />
            <p className="mt-3 text-sm font-medium text-slate-600">
              Loading tenant actor context…
            </p>
          </Card>
        )}

        {!actorsLoading && actorsError && (
          <Card className="flex flex-col items-center justify-center px-6 py-16 text-center" role="alert">
            <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-red-50 text-red-600">
              <AlertCircle className="h-6 w-6" aria-hidden="true" />
            </div>
            <h2 className="text-base font-semibold text-slate-900">Unable to reach backend API</h2>
            <p className="mt-1 max-w-md text-sm text-slate-500">{actorsError}</p>
            <Button
              type="button"
              variant="outline"
              className="mt-4"
              onClick={() => void fetchActors()}
            >
              <RefreshCw className="h-4 w-4" aria-hidden="true" />
              Retry
            </Button>
          </Card>
        )}

        {selectedActor && (
          <>
            <CertificateList
              actor={selectedActor}
              items={certificates}
              pagination={pagination}
              loading={listLoading}
              error={listError}
              searchInput={searchInput}
              appliedQuery={appliedQuery}
              sortBy={sortBy}
              sortOrder={sortOrder}
              exporting={exporting}
              exportError={exportError}
              onSearchInputChange={setSearchInput}
              onSearchSubmit={handleSearchSubmit}
              onClearSearch={handleClearSearch}
              onSortByChange={handleSortByChange}
              onSortOrderChange={handleSortOrderChange}
              onColumnSortClick={handleColumnSortClick}
              onPageChange={setPage}
              onPageSizeChange={handlePageSizeChange}
              onRetry={triggerListRefresh}
              onSelectCertificate={setSelectedCertificateId}
              onOpenBulkIssue={() => setBulkModalOpen(true)}
              onExportCsv={() => void handleExportCsv()}
              onDismissExportError={() => setExportError(null)}
            />

            <BulkIssueModal
              isOpen={bulkModalOpen}
              actor={selectedActor}
              courses={courses}
              coursesLoading={coursesLoading}
              coursesError={coursesError}
              onRetryCourses={() => void fetchCourses(selectedActor.token)}
              onClose={() => setBulkModalOpen(false)}
              onIssuedSuccess={triggerListRefresh}
            />

            <CertificateDetailDrawer
              certificateId={selectedCertificateId}
              actor={selectedActor}
              onClose={() => setSelectedCertificateId(null)}
              onCertificateRevoked={triggerListRefresh}
            />
          </>
        )}
      </main>
    </div>
  );
};

export default App;
