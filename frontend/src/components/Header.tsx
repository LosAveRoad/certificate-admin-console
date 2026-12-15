import React from 'react';
import { Award, Building2, Clock, UserCheck } from 'lucide-react';
import { Actor } from '@/api/types';
import { Badge } from '@/components/ui/badge';
import { NativeSelect } from '@/components/ui/native-select';

interface HeaderProps {
  actors: Actor[];
  selectedActor: Actor | null;
  actorsLoading: boolean;
  onSelectActor: (token: string) => void;
}

export const Header: React.FC<HeaderProps> = ({
  actors,
  selectedActor,
  actorsLoading,
  onSelectActor,
}) => {
  return (
    <header className="sticky top-0 z-30 border-b border-slate-200/90 bg-white/95 backdrop-blur-sm">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-4 py-3.5 sm:px-6 lg:px-8">
        <div className="flex items-center gap-3">
          <div
            className="flex h-10 w-10 items-center justify-center rounded-lg bg-[#0056D2] text-white shadow-xs"
            aria-hidden="true"
          >
            <Award className="h-5 w-5" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-base font-bold tracking-tight text-slate-900 sm:text-lg">
                Certificate Admin Console
              </h1>
              <span className="hidden rounded bg-[#EEF3FB] px-1.5 py-0.5 text-[11px] font-semibold uppercase tracking-wide text-[#0056D2] sm:inline-block">
                Admin
              </span>
            </div>
            <p className="text-xs text-slate-500">
              Multi-tenant credential issuance, audit &amp; revocation
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          {selectedActor && (
            <div
              className="flex flex-wrap items-center gap-2"
              aria-label="Active tenant context"
            >
              <Badge variant="info" className="gap-1.5 py-1">
                <Building2 className="h-3.5 w-3.5" aria-hidden="true" />
                Tenant: {selectedActor.tenantName}
              </Badge>
              <Badge variant="secondary" className="gap-1.5 py-1 font-mono text-[11px]">
                <Clock className="h-3.5 w-3.5 text-slate-500" aria-hidden="true" />
                {selectedActor.timezone}
              </Badge>
            </div>
          )}

          <div className="flex items-center gap-2 pl-1">
            <label
              htmlFor="actor-select"
              className="inline-flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-slate-500"
            >
              <UserCheck className="h-3.5 w-3.5 text-[#0056D2]" aria-hidden="true" />
              Actor
            </label>
            <NativeSelect
              id="actor-select"
              aria-label="Active actor"
              wrapperClassName="min-w-[220px]"
              value={selectedActor?.token ?? ''}
              disabled={actorsLoading || actors.length === 0}
              onChange={(e) => onSelectActor(e.target.value)}
            >
              {actorsLoading && <option value="">Loading actors…</option>}
              {!actorsLoading && actors.length === 0 && (
                <option value="">No actors available</option>
              )}
              {actors.map((actor) => (
                <option key={actor.token} value={actor.token}>
                  {actor.name} ({actor.email})
                </option>
              ))}
            </NativeSelect>
          </div>
        </div>
      </div>
    </header>
  );
};
