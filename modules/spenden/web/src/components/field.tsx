import { cloneElement, type ReactElement, useId } from 'react';
import { Label } from '@vereinos/ui/components/label';
import { cn } from '@vereinos/ui/lib/utils';

type Control = ReactElement<{
  id?: string;
  'aria-invalid'?: boolean;
  'aria-describedby'?: string;
}>;

/**
 * A labelled form field: the label points at the control, a hint and the
 * error (already translated) are tied to it with aria-describedby. With
 * liveHint the hint stands in a polite live region that is there from the
 * first render, so a hint that comes late (an answer of the server) is
 * read out.
 */
export function Field({
  label,
  hint,
  liveHint = false,
  error,
  className,
  children,
}: {
  label: string;
  hint?: string;
  liveHint?: boolean;
  error?: string;
  className?: string;
  children: Control;
}) {
  const id = useId();
  const hintId = hint ? `${id}-hint` : undefined;
  const errorId = error ? `${id}-error` : undefined;
  const describedBy = [hintId, errorId].filter(Boolean).join(' ') || undefined;
  return (
    <div className={cn('flex min-w-0 flex-col gap-1.5', className)}>
      <Label htmlFor={id}>{label}</Label>
      {cloneElement(children, { id, 'aria-invalid': error ? true : undefined, 'aria-describedby': describedBy })}
      {liveHint ? (
        <p id={hintId} aria-live="polite" className="text-body-small break-words text-on-surface-variant empty:sr-only">
          {hint}
        </p>
      ) : (
        hint && (
          <p id={hintId} className="text-body-small break-words text-on-surface-variant">
            {hint}
          </p>
        )
      )}
      {error && (
        <p id={errorId} className="text-body-small text-error">
          {error}
        </p>
      )}
    </div>
  );
}
