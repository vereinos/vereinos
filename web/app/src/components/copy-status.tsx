import { cn } from '@vereinos/ui/lib/utils';
import type { CopyState } from '@/lib/clipboard';

/** The live region of useCopy: always in the page, so the first message is announced too. */
export function CopyStatus({ copy }: { copy: CopyState }) {
  const { text, n } = copy.message;
  return (
    <p role="status" aria-live="polite" className={cn('text-body-medium text-on-surface-variant', !text && 'sr-only')} data-copy-status="">
      <span key={n}>{text}</span>
    </p>
  );
}
