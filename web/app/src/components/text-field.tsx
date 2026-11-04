import { useId, type ComponentProps } from 'react';
import { cn } from '@vereinos/ui/lib/utils';

interface TextFieldProps extends Omit<ComponentProps<'input'>, 'id'> {
  label: string;
  /** Help below the field; replaced by the error while there is one. */
  hint?: string;
  error?: string;
}

/** M3 outlined text field with a visible label, hint and error text. */
export function TextField({ label, hint, error, className, ...props }: TextFieldProps) {
  const id = useId();
  const describedBy = error ? `${id}-error` : hint ? `${id}-hint` : undefined;
  return (
    <div className={cn('flex flex-col gap-1', className)}>
      <label htmlFor={id} className="text-body-medium text-on-surface-variant">
        {label}
      </label>
      <input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className="min-h-14 w-full rounded-extra-small border border-outline bg-transparent px-4 text-body-large text-on-surface hover:border-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary aria-invalid:border-error aria-invalid:focus-visible:outline-error disabled:opacity-38"
        {...props}
      />
      {error ? (
        <p id={`${id}-error`} className="text-body-small text-error">
          {error}
        </p>
      ) : (
        hint && (
          <p id={`${id}-hint`} className="text-body-small text-on-surface-variant">
            {hint}
          </p>
        )
      )}
    </div>
  );
}

interface TextAreaFieldProps extends Omit<ComponentProps<'textarea'>, 'id'> {
  label: string;
  /** Help below the field; replaced by the error while there is one. */
  hint?: string;
  error?: string;
}

/** TextField for text over several lines. */
export function TextAreaField({ label, hint, error, className, ...props }: TextAreaFieldProps) {
  const id = useId();
  const describedBy = error ? `${id}-error` : hint ? `${id}-hint` : undefined;
  return (
    <div className={cn('flex flex-col gap-1', className)}>
      <label htmlFor={id} className="text-body-medium text-on-surface-variant">
        {label}
      </label>
      <textarea
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className="min-h-24 w-full rounded-extra-small border border-outline bg-transparent px-4 py-3 text-body-large text-on-surface hover:border-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary aria-invalid:border-error aria-invalid:focus-visible:outline-error disabled:opacity-38"
        {...props}
      />
      {error ? (
        <p id={`${id}-error`} className="text-body-small text-error">
          {error}
        </p>
      ) : (
        hint && (
          <p id={`${id}-hint`} className="text-body-small text-on-surface-variant">
            {hint}
          </p>
        )
      )}
    </div>
  );
}
