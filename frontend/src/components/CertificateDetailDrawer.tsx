import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  AlertTriangle,
  Award,
  Ban,
  CheckCircle2,
  Clock,
  History,
  Loader2,
  RefreshCw,
  ShieldAlert,
} from 'lucide-react';
import { getCertificateDetail, revokeCertificate } from '@/api/client';
import { Actor, CertificateDetail } from '@/api/types';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet';

interface CertificateDetailDrawerProps {
  certificateId: number | null;
  actor: Actor;
  onClose: () => void;
  onCertificateRevoked: () => void;
}

export const CertificateDetailDrawer: React.FC<CertificateDetailDrawerProps> = ({
  certificateId,
  actor,
  onClose,
  onCertificateRevoked,
}) => {
  const [detail, setDetail] = useState<CertificateDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [confirmingRevoke, setConfirmingRevoke] = useState(false);
  const [revoking, setRevoking] = useState(false);
  const [revokeError, setRevokeError] = useState<string | null>(null);
  const revokingRef = useRef(false);

  const loadDetail = useCallback(
    async (id: number, token: string, signal?: AbortSignal) => {
      setLoading(true);
      setError(null);
      setDetail(null);
      setConfirmingRevoke(false);
      setRevokeError(null);
      try {
        const data = await getCertificateDetail(token, id, signal);
        if (!signal?.aborted) {
          setDetail(data);
        }
      } catch (err) {
        if (signal?.aborted) return;
        setError(err instanceof Error ? err.message : 'Failed to load certificate details');
      } finally {
        if (!signal?.aborted) {
          setLoading(false);
        }
      }
    },
    [],
  );

  useEffect(() => {
    if (certificateId === null) {
      setDetail(null);
      setError(null);
      setConfirmingRevoke(false);
      setRevokeError(null);
      return;
    }

    const controller = new AbortController();
    void loadDetail(certificateId, actor.token, controller.signal);

    return () => {
      controller.abort();
    };
  }, [certificateId, actor.token, loadDetail]);

  const handleOpenChange = (open: boolean) => {
    if (!open && !revokingRef.current) {
      onClose();
    }
  };

  const handleConfirmRevoke = async () => {
    if (!detail || revokingRef.current) {
      return;
    }
    revokingRef.current = true;
    setRevoking(true);
    setRevokeError(null);

    try {
      const updated = await revokeCertificate(actor.token, detail.id);
      setDetail(updated);
      setConfirmingRevoke(false);
      onCertificateRevoked();
    } catch (err) {
      setRevokeError(err instanceof Error ? err.message : 'Failed to revoke certificate');
    } finally {
      revokingRef.current = false;
      setRevoking(false);
    }
  };

  return (
    <Sheet open={certificateId !== null} onOpenChange={handleOpenChange}>
      <SheetContent
        disableClose={revoking}
        onEscapeKeyDown={(e) => {
          if (revoking) e.preventDefault();
        }}
        onPointerDownOutside={(e) => {
          if (revoking) e.preventDefault();
        }}
      >
        <SheetHeader>
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-md bg-[#EEF3FB] text-[#0056D2]">
              <Award className="h-4 w-4" aria-hidden="true" />
            </div>
            <div>
              <SheetTitle>Certificate Detail</SheetTitle>
              <SheetDescription className="font-mono text-xs">
                {detail ? detail.serialNumber : `Certificate #${certificateId ?? ''}`}
              </SheetDescription>
            </div>
          </div>
        </SheetHeader>

        <div className="flex-1 space-y-6 overflow-y-auto px-6 py-5">
          {loading && (
            <div
              className="flex flex-col items-center justify-center py-16 text-center"
              role="status"
              aria-live="polite"
            >
              <Loader2 className="h-6 w-6 animate-spin text-[#0056D2]" aria-hidden="true" />
              <p className="mt-3 text-sm font-medium text-slate-600">
                Loading certificate details…
              </p>
            </div>
          )}

          {!loading && error && (
            <div
              className="flex flex-col items-center justify-center py-14 text-center"
              role="alert"
            >
              <div className="mb-3 flex h-11 w-11 items-center justify-center rounded-full bg-red-50 text-red-600">
                <AlertCircle className="h-5 w-5" aria-hidden="true" />
              </div>
              <h3 className="text-sm font-semibold text-slate-900">Could not load certificate</h3>
              <p className="mt-1 text-sm text-slate-500">{error}</p>
              {certificateId !== null && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="mt-4"
                  onClick={() => void loadDetail(certificateId, actor.token)}
                >
                  <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
                  Retry
                </Button>
              )}
            </div>
          )}

          {!loading && !error && detail && (
            <>
              {/* Status & Tenant TZ strip */}
              <div className="flex flex-wrap items-center justify-between gap-2">
                <Badge
                  variant={detail.status === 'ACTIVE' ? 'success' : 'destructive'}
                  className="px-3 py-1 text-xs"
                >
                  <span
                    className={`h-1.5 w-1.5 rounded-full ${
                      detail.status === 'ACTIVE' ? 'bg-emerald-600' : 'bg-red-600'
                    }`}
                    aria-hidden="true"
                  />
                  {detail.status}
                </Badge>
                <Badge variant="secondary" className="gap-1.5 font-mono text-[11px]">
                  <Clock className="h-3 w-3 text-slate-500" aria-hidden="true" />
                  {actor.timezone}
                </Badge>
              </div>

              {/* Metadata Grid */}
              <dl className="grid grid-cols-1 gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 sm:grid-cols-2">
                <div className="sm:col-span-2">
                  <dt className="text-xs font-medium uppercase tracking-wide text-slate-500">
                    Serial Number
                  </dt>
                  <dd className="mt-1 font-mono text-sm font-semibold text-slate-900">
                    {detail.serialNumber}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs font-medium uppercase tracking-wide text-slate-500">
                    Learner
                  </dt>
                  <dd className="mt-1 text-sm font-semibold text-slate-900">
                    {detail.learnerName}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs font-medium uppercase tracking-wide text-slate-500">
                    Course
                  </dt>
                  <dd className="mt-1 text-sm font-medium text-slate-800">{detail.courseTitle}</dd>
                </div>
                <div>
                  <dt className="text-xs font-medium uppercase tracking-wide text-slate-500">
                    Issued (Tenant Local)
                  </dt>
                  <dd className="mt-1 text-sm font-semibold tabular-nums text-slate-900">
                    {detail.issuedLocalDateTime}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs font-medium uppercase tracking-wide text-slate-500">
                    Issue Date (Tenant Local)
                  </dt>
                  <dd className="mt-1 text-sm font-medium tabular-nums text-slate-700">
                    {detail.issuedLocalDate}
                  </dd>
                </div>
                {detail.revokedLocalDateTime && (
                  <div className="sm:col-span-2 border-t border-slate-200/80 pt-3">
                    <dt className="text-xs font-medium uppercase tracking-wide text-red-600">
                      Revoked (Tenant Local)
                    </dt>
                    <dd className="mt-1 text-sm font-semibold tabular-nums text-red-800">
                      {detail.revokedLocalDateTime}
                    </dd>
                  </div>
                )}
              </dl>

              {/* Revocation Section */}
              <section aria-label="Certificate actions" className="space-y-3">
                {detail.status === 'ACTIVE' ? (
                  !confirmingRevoke ? (
                    <Button
                      type="button"
                      variant="destructive"
                      className="w-full sm:w-auto"
                      onClick={() => {
                        setRevokeError(null);
                        setConfirmingRevoke(true);
                      }}
                    >
                      <Ban className="h-4 w-4" aria-hidden="true" />
                      Revoke Certificate
                    </Button>
                  ) : (
                    <div
                      className="rounded-xl border border-red-200 bg-red-50/75 p-4 space-y-3"
                      role="region"
                      aria-label="Confirm revocation"
                    >
                      <div className="flex items-start gap-2.5">
                        <AlertTriangle
                          className="mt-0.5 h-5 w-5 shrink-0 text-red-600"
                          aria-hidden="true"
                        />
                        <div className="space-y-1">
                          <p className="text-sm font-semibold text-red-900">
                            Are you sure you want to revoke certificate{' '}
                            <span className="font-mono">{detail.serialNumber}</span>?
                          </p>
                          <p className="text-xs leading-relaxed text-red-800/90">
                            This marks the certificate as REVOKED and appends a REVOKED audit
                            event.
                          </p>
                        </div>
                      </div>
                      <div className="flex items-center justify-end gap-2 pt-1">
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          disabled={revoking}
                          onClick={() => setConfirmingRevoke(false)}
                        >
                          Cancel
                        </Button>
                        <Button
                          type="button"
                          variant="destructive"
                          size="sm"
                          disabled={revoking}
                          onClick={() => void handleConfirmRevoke()}
                        >
                          {revoking && (
                            <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                          )}
                          {revoking ? 'Revoking...' : 'Confirm Revoke'}
                        </Button>
                      </div>
                    </div>
                  )
                ) : (
                  <Alert variant="destructive" className="items-center">
                    <ShieldAlert className="h-4 w-4 shrink-0" aria-hidden="true" />
                    <div>
                      <AlertTitle>Certificate Revoked</AlertTitle>
                      <AlertDescription className="text-xs">
                        This certificate has been revoked and cannot be revoked again.
                      </AlertDescription>
                    </div>
                  </Alert>
                )}

                {revokeError && (
                  <Alert variant="destructive">
                    <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" aria-hidden="true" />
                    <AlertDescription>{revokeError}</AlertDescription>
                  </Alert>
                )}
              </section>

              {/* Audit Trail Timeline */}
              <section aria-label="Audit trail" className="space-y-3 border-t border-slate-200 pt-5">
                <div className="flex items-center justify-between">
                  <h3 className="flex items-center gap-2 text-sm font-bold text-slate-900">
                    <History className="h-4 w-4 text-[#0056D2]" aria-hidden="true" />
                    Audit Trail ({detail.auditEvents.length})
                  </h3>
                </div>

                {detail.auditEvents.length === 0 ? (
                  <p className="text-sm text-slate-500">No audit events recorded.</p>
                ) : (
                  <ol className="relative ml-2.5 space-y-4 border-l-2 border-slate-200 pl-5">
                    {detail.auditEvents.map((event) => {
                      const isIssued = event.eventType === 'ISSUED';
                      return (
                        <li key={event.id} className="relative">
                          <span
                            className={`absolute -left-[29px] top-1 flex h-4 w-4 items-center justify-center rounded-full ring-4 ring-white ${
                              isIssued
                                ? 'bg-emerald-100 text-emerald-700'
                                : 'bg-red-100 text-red-700'
                            }`}
                            aria-hidden="true"
                          >
                            {isIssued ? (
                              <CheckCircle2 className="h-3 w-3" />
                            ) : (
                              <Ban className="h-3 w-3" />
                            )}
                          </span>
                          <div className="rounded-lg border border-slate-200/90 bg-white p-3 shadow-2xs">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <Badge variant={isIssued ? 'success' : 'destructive'}>
                                {event.eventType}
                              </Badge>
                              <span className="text-xs font-medium tabular-nums text-slate-500">
                                {event.createdLocalDateTime}
                              </span>
                            </div>
                            <p className="mt-1.5 text-xs text-slate-600">
                              Actor: <span className="font-mono text-slate-800">{event.actor}</span>
                            </p>
                          </div>
                        </li>
                      );
                    })}
                  </ol>
                )}
              </section>
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
};
