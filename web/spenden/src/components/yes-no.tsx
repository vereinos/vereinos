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
  notice,
  error,
  disabled,
}: {
  question: string;
  /** What an answer means, shown under the question before anything is saved. */
  hint?: string;
  /** A notice on the answer given (tertiary), tied to the question. */
  notice?: string;
  value: boolean | null;
  onChange: (v: boolean) => void;
  error?: string;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <Choice
      legend={question}
      options={[
        { value: true, label: t('answer.yes') },
        { value: false, label: t('answer.no') },
      ]}
      value={value}
      onChange={onChange}
      hint={hint}
      notice={notice}
      error={error}
      disabled={disabled}
    />
  );
}

/**
 * Radio buttons in a fieldset with no option chosen beforehand (null):
 * hint, notice (tertiary) and error (already translated) are tied to the
 * group with aria-describedby.
 */
export function Choice<T extends string | boolean>({
  legend,
  options,
  value,
  onChange,
  hint,
  notice,
  error,
  disabled,
}: {
  legend: string;
  options: readonly { value: T; label: string }[];
  value: T | null;
  onChange: (v: T) => void;
  hint?: string;
  notice?: string;
  error?: string;
  disabled?: boolean;
}) {
  const id = useId();
  return (
    <fieldset
      className="flex flex-col gap-1"
      aria-invalid={error ? true : undefined}
      aria-describedby={[hint ? `${id}-hint` : '', notice ? `${id}-notice` : '', error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined}
      data-invalid={error ? '' : undefined}
    >
      <legend className="text-body-large mb-1">{legend}</legend>
      <div className="flex flex-wrap gap-x-6">
        {options.map((o) => (
          <label key={String(o.value)} className="text-body-large flex min-h-12 min-w-24 items-center gap-3">
            <input
              type="radio"
              name={`${id}-answer`}
              className="accent-primary size-5"
              checked={value === o.value}
              disabled={disabled}
              onChange={() => onChange(o.value)}
            />
            {o.label}
          </label>
        ))}
      </div>
      {hint && (
        <p id={`${id}-hint`} className="text-body-small text-on-surface-variant">
          {hint}
        </p>
      )}
      {notice && <Notice id={`${id}-notice`} text={notice} />}
      {error && (
        <p id={`${id}-error`} className="text-body-small text-error">
          {error}
        </p>
      )}
    </fieldset>
  );
}

/** A notice in the tertiary container: something to know before saving, no error. */
export function Notice({ id, text }: { id?: string; text: string }) {
  return (
    <p id={id} className="bg-tertiary-container text-on-tertiary-container text-body-medium rounded-medium p-3">
      {text}
    </p>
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
