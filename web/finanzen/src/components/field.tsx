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
 * error (already translated) are tied to it with aria-describedby.
 * suffix extends the label for screen readers only, e.g. the line of a
 * split booking that the card around it shows.
 */
export function Field({
  label,
  suffix,
  hint,
  error,
  className,
  children,
}: {
  label: string;
  suffix?: string;
  hint?: string;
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
      <Label htmlFor={id}>
        {label}
        {suffix && <span className="sr-only">{suffix}</span>}
      </Label>
      {cloneElement(children, { id, 'aria-invalid': error ? true : undefined, 'aria-describedby': describedBy })}
      {hint && (
        <p id={hintId} className="text-body-small text-on-surface-variant">
          {hint}
        </p>
      )}
      {error && (
        <p id={errorId} className="text-body-small text-error">
          {error}
        </p>
      )}
    </div>
  );
}
