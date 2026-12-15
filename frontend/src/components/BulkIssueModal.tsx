import React, { useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  FilePlus2,
  KeyRound,
  Loader2,
  RefreshCw,
} from 'lucide-react';
import { bulkIssueCertificates, generateIdempotencyKey } from '@/api/client';
import { Actor, BulkIssueOutcomeStatus, BulkIssueResponse, Course } from '@/api/types';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { NativeSelect } from '@/components/ui/native-select';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';

type OperationStatus = 'idle' | 'submitting' | 'completed' | 'error';

interface BulkIssueModalProps {
  isOpen: boolean;
  actor: Actor;
  courses: Course[];
  coursesLoading: boolean;
  coursesError: string | null;
  onRetryCourses: () => void;
  onClose: () => void;
  onIssuedSuccess: () => void;
}

const STATUS_LABELS: Record<OperationStatus, string> = {
  idle: 'Idle',
  submitting: 'Issuing...',
  completed: 'Completed',
  error: 'Error',
};

const STATUS_BADGE_VARIANT: Record<
  OperationStatus,
  'secondary' | 'info' | 'success' | 'destructive'
> = {
  idle: 'secondary',
  submitting: 'info',
  completed: 'success',
  error: 'destructive',
};

const OUTCOME_BADGE_VARIANT: Record<
  BulkIssueOutcomeStatus,
  'success' | 'warning' | 'destructive'
> = {
  issued: 'success',
  skipped: 'warning',
  failed: 'destructive',
};

export const BulkIssueModal: React.FC<BulkIssueModalProps> = ({
  isOpen,
  actor,
  courses,
  coursesLoading,
  coursesError,
  onRetryCourses,
  onClose,
  onIssuedSuccess,
}) => {
  const [selectedCourseId, setSelectedCourseId] = useState<string>('');
  const [status, setStatus] = useState<OperationStatus>('idle');
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [result, setResult] = useState<BulkIssueResponse | null>(null);
  const submittingRef = useRef(false);

  // Reset state whenever actor switches (A1 tenant isolation in UI)
  useEffect(() => {
    setSelectedCourseId('');
    setStatus('idle');
    setErrorMessage(null);
    setResult(null);
    submittingRef.current = false;
  }, [actor.token]);

  // Default to first course once loaded
  useEffect(() => {
    if (courses.length > 0 && selectedCourseId === '') {
      setSelectedCourseId(String(courses[0].id));
    }
  }, [courses, selectedCourseId]);

  const isSubmitting = status === 'submitting';

  const handleOpenChange = (open: boolean) => {
    if (!open && !submittingRef.current) {
      onClose();
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (submittingRef.current || !selectedCourseId) {
      return;
    }

    const courseIdNum = Number(selectedCourseId);
    if (!Number.isFinite(courseIdNum) || courseIdNum <= 0) {
      return;
    }

    submittingRef.current = true;
    setStatus('submitting');
    setErrorMessage(null);
    setResult(null);

    const idempotencyKey = generateIdempotencyKey();

    try {
      const response = await bulkIssueCertificates(actor.token, courseIdNum, idempotencyKey);
      setResult(response);
      setStatus('completed');
      onIssuedSuccess();
    } catch (err) {
      setErrorMessage(err instanceof Error ? err.message : 'Bulk issue failed');
      setStatus('error');
    } finally {
      submittingRef.current = false;
    }
  };

  return (
    <Dialog open={isOpen} onOpenChange={handleOpenChange}>
      <DialogContent
        disableClose={isSubmitting}
        onEscapeKeyDown={(e) => {
          if (isSubmitting) e.preventDefault();
        }}
        onPointerDownOutside={(e) => {
          if (isSubmitting) e.preventDefault();
        }}
        className="flex flex-col p-0"
      >
        <DialogHeader>
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-md bg-[#EEF3FB] text-[#0056D2]">
              <FilePlus2 className="h-4 w-4" aria-hidden="true" />
            </div>
            <div>
              <DialogTitle>Bulk Issue Certificates</DialogTitle>
              <DialogDescription>
                Issue certificates to all eligible learners in{' '}
                <strong className="font-semibold text-slate-800">{actor.tenantName}</strong>
              </DialogDescription>
            </div>
          </div>
        </DialogHeader>

        <div className="flex-1 space-y-5 overflow-y-auto px-6 py-5">
          {/* Operation Status Bar */}
          <div
            className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3.5 py-2.5"
            aria-live="polite"
          >
            <div className="flex items-center gap-2">
              <span className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                Operation Status:
              </span>
              <Badge variant={STATUS_BADGE_VARIANT[status]}>
                {isSubmitting && <Loader2 className="h-3 w-3 animate-spin" aria-hidden="true" />}
                {status === 'completed' && (
                  <CheckCircle2 className="h-3 w-3" aria-hidden="true" />
                )}
                {STATUS_LABELS[status]}
              </Badge>
            </div>
            {result?.replayed && (
              <Badge variant="warning">Replayed (Idempotent)</Badge>
            )}
          </div>

          {/* Course Selection Form */}
          {coursesError ? (
            <Alert variant="destructive" className="items-center justify-between">
              <div className="flex items-center gap-2">
                <AlertCircle className="h-4 w-4 shrink-0" aria-hidden="true" />
                <AlertDescription>Failed to load courses: {coursesError}</AlertDescription>
              </div>
              <Button type="button" variant="outline" size="sm" onClick={onRetryCourses}>
                <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
                Retry
              </Button>
            </Alert>
          ) : (
            <form onSubmit={handleSubmit} className="space-y-4">
              <div className="space-y-1.5">
                <label
                  htmlFor="bulk-issue-course"
                  className="block text-sm font-semibold text-slate-800"
                >
                  Course
                </label>
                <NativeSelect
                  id="bulk-issue-course"
                  aria-label="Course"
                  wrapperClassName="w-full"
                  value={selectedCourseId}
                  disabled={coursesLoading || isSubmitting || courses.length === 0}
                  onChange={(e) => setSelectedCourseId(e.target.value)}
                >
                  {coursesLoading && <option value="">Loading courses…</option>}
                  {!coursesLoading && courses.length === 0 && (
                    <option value="">No courses available</option>
                  )}
                  {courses.map((course) => (
                    <option key={course.id} value={String(course.id)}>
                      {course.title}
                    </option>
                  ))}
                </NativeSelect>
              </div>

              <div className="flex items-center gap-2.5 pt-1">
                <Button
                  type="submit"
                  disabled={isSubmitting || coursesLoading || !selectedCourseId}
                >
                  {isSubmitting && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
                  {isSubmitting ? 'Issuing...' : 'Issue Certificates'}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  onClick={onClose}
                  disabled={isSubmitting}
                >
                  Close
                </Button>
              </div>
            </form>
          )}

          {/* Error Alert */}
          {errorMessage && (
            <Alert variant="destructive">
              <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" aria-hidden="true" />
              <AlertDescription>{errorMessage}</AlertDescription>
            </Alert>
          )}

          {/* Result Summary & Per-Learner Table */}
          {result && (
            <div className="space-y-4 border-t border-slate-200 pt-5">
              <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-600">
                <span>
                  Course: <strong className="font-semibold text-slate-900">{result.courseTitle}</strong>
                </span>
                <span className="inline-flex items-center gap-1 rounded bg-slate-100 px-2 py-0.5 font-mono text-[11px] text-slate-600">
                  <KeyRound className="h-3 w-3 text-slate-400" aria-hidden="true" />
                  Key: {result.idempotencyKey}
                </span>
              </div>

              <div
                className="grid grid-cols-2 gap-2.5 sm:grid-cols-4"
                aria-label="Bulk issue summary"
              >
                <div className="rounded-lg border border-slate-200 bg-slate-50/70 p-3">
                  <span className="block text-xs font-medium text-slate-500">Total</span>
                  <strong className="mt-1 block text-xl font-bold tabular-nums text-slate-900">
                    {result.summary.total}
                  </strong>
                </div>
                <div className="rounded-lg border border-emerald-200 bg-emerald-50/60 p-3">
                  <span className="block text-xs font-medium text-emerald-700">Issued</span>
                  <strong className="mt-1 block text-xl font-bold tabular-nums text-emerald-800">
                    {result.summary.issued}
                  </strong>
                </div>
                <div className="rounded-lg border border-amber-200 bg-amber-50/60 p-3">
                  <span className="block text-xs font-medium text-amber-800">Skipped</span>
                  <strong className="mt-1 block text-xl font-bold tabular-nums text-amber-900">
                    {result.summary.skipped}
                  </strong>
                </div>
                <div className="rounded-lg border border-red-200 bg-red-50/60 p-3">
                  <span className="block text-xs font-medium text-red-700">Failed</span>
                  <strong className="mt-1 block text-xl font-bold tabular-nums text-red-800">
                    {result.summary.failed}
                  </strong>
                </div>
              </div>

              <div className="overflow-hidden rounded-lg border border-slate-200">
                <Table>
                  <TableHeader>
                    <TableRow className="hover:bg-transparent">
                      <TableHead className="h-9">Learner</TableHead>
                      <TableHead className="h-9">Outcome</TableHead>
                      <TableHead className="h-9">Reason</TableHead>
                      <TableHead className="h-9">Serial Number</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {result.outcomes.length === 0 ? (
                      <TableRow>
                        <TableCell colSpan={4} className="py-6 text-center text-slate-500">
                          No learners enrolled in this course.
                        </TableCell>
                      </TableRow>
                    ) : (
                      result.outcomes.map((item) => (
                        <TableRow key={`${item.learnerId}-${item.serialNumber ?? item.outcome}`}>
                          <TableCell className="py-2.5 font-semibold text-slate-900">
                            {item.learnerName}
                          </TableCell>
                          <TableCell className="py-2.5">
                            <Badge variant={OUTCOME_BADGE_VARIANT[item.outcome]}>
                              {item.outcome}
                            </Badge>
                          </TableCell>
                          <TableCell className="py-2.5 font-mono text-xs text-slate-600">
                            {item.reason ?? '—'}
                          </TableCell>
                          <TableCell className="py-2.5 font-mono text-xs text-slate-700">
                            {item.serialNumber ?? '—'}
                          </TableCell>
                        </TableRow>
                      ))
                    )}
                  </TableBody>
                </Table>
              </div>
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
};
