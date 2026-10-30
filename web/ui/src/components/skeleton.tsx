import * as React from 'react';
import { cn } from '../lib/utils';

// Placeholder while loading; hidden from assistive technology, the caller
// announces the loading state itself.
function Skeleton({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="skeleton"
      aria-hidden="true"
      className={cn('bg-surface-container-highest animate-pulse rounded-small motion-reduce:animate-none', className)}
      {...props}
    />
  );
}

export { Skeleton };
