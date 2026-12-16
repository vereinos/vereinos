import { useId } from 'react';
import { cn } from '@vereinos/ui/lib/utils';

export interface Option<T extends string> {
  value: T;
  label: string;
  /** A sentence that explains the option, under its label. */
  hint?: string;
}

/**
 * One of a few options as radio buttons in a fieldset, each a target of
 * at least 48 px; nothing chosen is value ''. The error (already
 * translated) stands at the question.
 */
export function Choice<T extends string>({
  legend,
  options,
  value,
  onChange,
  error,
  hint,
  inline = false,
  hideLegend = false,
}: {
  legend: string;
  options: readonly Option<T>[];
  value: T | '';
  onChange: (v: T) => void;
  error?: string;
  hint?: string;
  /** Side by side, for short labels without hints. */
  inline?: boolean;
  /** The legend for screen readers only, where a heading just above says the same. */
  hideLegend?: boolean;
}) {
  const id = useId();
  return (
    <fieldset
      className="flex min-w-0 flex-col gap-1"
      aria-invalid={error ? true : undefined}
      aria-describedby={[hint ? `${id}-hint` : '', error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined}
    >
      <legend className={hideLegend ? 'sr-only' : 'text-label-large mb-1'}>{legend}</legend>
      <div className={cn('flex', inline ? 'flex-wrap gap-x-6' : 'flex-col')}>
        {options.map((o) => (
          <label key={o.value} className="flex min-h-12 items-start gap-3 py-3">
            <input
              type="radio"
              name={`${id}-choice`}
              className="accent-primary mt-0.5 size-5 shrink-0"
              checked={value === o.value}
              onChange={() => onChange(o.value)}
              aria-describedby={o.hint ? `${id}-${o.value}-hint` : undefined}
            />
            <span className="flex min-w-0 flex-col gap-0.5">
              <span className="text-body-large">{o.label}</span>
              {/* Out of the name of the radio, which the label gives; read as its description. */}
              {o.hint && (
                <span id={`${id}-${o.value}-hint`} aria-hidden="true" className="text-body-small text-on-surface-variant">
                  {o.hint}
                </span>
              )}
            </span>
          </label>
        ))}
      </div>
      {hint && (
        <p id={`${id}-hint`} className="text-body-small text-on-surface-variant">
          {hint}
        </p>
      )}
      {error && (
        <p id={`${id}-error`} className="text-body-small text-error">
          {error}
        </p>
      )}
    </fieldset>
  );
}
