import { cloneElement, type ReactElement, useId } from 'react';
import type { FieldError } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { fieldClass } from '@vereinos/ui/components/input';
import { Label } from '@vereinos/ui/components/label';
import { cn } from '@vereinos/ui/lib/utils';

type Control = ReactElement<{
  id?: string;
  'aria-invalid'?: boolean;
  'aria-describedby'?: string;
}>;

/**
 * A labelled form field: the label points at the control, a hint and the
 * error are tied to it with aria-describedby. Error messages are i18n
 * keys from the zod schema.
 */
export function Field({
  label,
  hint,
  error,
  className,
  children,
}: {
  label: string;
  hint?: string;
  error?: FieldError;
  className?: string;
  children: Control;
}) {
  const { t } = useTranslation();
  const id = useId();
  const hintId = hint ? `${id}-hint` : undefined;
  const errorId = error ? `${id}-error` : undefined;
  const describedBy = [hintId, errorId].filter(Boolean).join(' ') || undefined;
  return (
    <div className={cn('flex flex-col gap-1.5', className)}>
      <Label htmlFor={id}>{label}</Label>
      {cloneElement(children, { id, 'aria-invalid': error ? true : undefined, 'aria-describedby': describedBy })}
      {hint && (
        <p id={hintId} className="text-body-small text-on-surface-variant">
          {hint}
        </p>
      )}
      {error?.message && (
        <p id={errorId} className="text-body-small text-error">
          {t(error.message)}
        </p>
      )}
    </div>
  );
}

/** A native <select> in the look of the text fields (no Radix, see the CSP). */
export function selectClass(className?: string) {
  return cn(fieldClass, 'min-h-12 py-2 pe-8', className);
}
