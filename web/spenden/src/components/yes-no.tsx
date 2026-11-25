import { useId } from 'react';
import { useTranslation } from 'react-i18next';

/**
 * A question with "Ja" and "Nein" and no answer chosen beforehand (null);
 * the error (already translated) stands at the question.
 */
export function YesNo({
  question,
  value,
  onChange,
  hint,
  error,
  disabled,
}: {
  question: string;
  /** What an answer means, shown under the question before anything is saved. */
  hint?: string;
  value: boolean | null;
  onChange: (v: boolean) => void;
  error?: string;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <fieldset
      className="flex flex-col gap-1"
      aria-invalid={error ? true : undefined}
      aria-describedby={[hint ? `${id}-hint` : '', error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined}
      data-invalid={error ? '' : undefined}
    >
      <legend className="text-body-large mb-1">{question}</legend>
      <div className="flex flex-wrap gap-x-6">
        {([true, false] as const).map((v) => (
          <label key={String(v)} className="text-body-large flex min-h-12 min-w-24 items-center gap-3">
            <input
              type="radio"
              name={`${id}-answer`}
              className="accent-primary size-5"
              checked={value === v}
              disabled={disabled}
              onChange={() => onChange(v)}
            />
            {t(v ? 'answer.yes' : 'answer.no')}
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

/** Moves the focus to the first field of form with an error, after React drew it. */
export function focusFirstError(form: HTMLElement | null) {
  window.setTimeout(() => {
    const bad = form?.querySelector<HTMLElement>('[aria-invalid="true"]');
    if (!bad) return;
    const target = bad.matches('fieldset') ? bad.querySelector<HTMLElement>('input') : bad;
    target?.focus();
  }, 0);
}
