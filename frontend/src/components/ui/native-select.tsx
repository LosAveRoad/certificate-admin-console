import * as React from 'react';
import { ChevronDown } from 'lucide-react';
import { cn } from '@/lib/utils';

export interface NativeSelectProps extends React.SelectHTMLAttributes<HTMLSelectElement> {
  wrapperClassName?: string;
}

const NativeSelect = React.forwardRef<HTMLSelectElement, NativeSelectProps>(
  ({ className, wrapperClassName, children, ...props }, ref) => {
    return (
      <div className={cn('relative inline-flex items-center', wrapperClassName)}>
        <select
          ref={ref}
          className={cn(
            'h-9 w-full appearance-none rounded-md border border-slate-300 bg-white py-1.5 pl-3 pr-8 text-sm font-medium text-slate-800 shadow-2xs transition-colors hover:border-slate-400 focus-visible:border-[#0056D2] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#0056D2]/20 disabled:cursor-not-allowed disabled:bg-slate-50 disabled:opacity-60',
            className,
          )}
          {...props}
        >
          {children}
        </select>
        <ChevronDown
          className="pointer-events-none absolute right-2.5 h-4 w-4 text-slate-500"
          aria-hidden="true"
        />
      </div>
    );
  },
);
NativeSelect.displayName = 'NativeSelect';

export { NativeSelect };
