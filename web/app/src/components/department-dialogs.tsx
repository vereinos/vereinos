import { useCallback, useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Dialog } from '@/components/dialog';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { useApiError } from '@/lib/use-api-error';

/**
 * Turns a failed request on departments, fee types or memberships into one
 * sentence: the code of the first field, in_use with its reason, or a
 * general text. It never repeats the input.
 */
export function useDepartmentError(): (err: unknown) => string {
  const { t } = useTranslation();
  const handleError = useApiError();
  return useCallback(
    (err: unknown) => {
      const problem = handleError(err);
      if (problem === 'unauthenticated') return '';
      if (err instanceof ApiError) {
        if (err.status === 409 && err.code === 'in_use') {
          const reason = (err.body as { reason?: unknown } | undefined)?.reason;
          return t(`departments.inUse.${typeof reason === 'string' ? reason : 'memberships'}`, t('departments.inUse.memberships'));
        }
        if (err.status === 409 && err.code === 'exists') return t('departments.errors.exists');
        const code = Object.values(err.fields)[0];
        if ((err.status === 400 || err.status === 409) && code) {
          return t(`departments.errors.${code}`, t('departments.errors.invalid'));
        }
      }
      if (problem === 'forbidden') return t('departments.errors.forbidden');
      if (problem === 'notFound') return t('departments.errors.notFound');
      return t('departments.errors.generic');
    },
    [handleError, t],
  );
}

/** The error area of a dialog: read out at once, empty without error. */
export function DialogError({ message }: { message: string }) {
  return (
    <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:sr-only">
      {message}
    </div>
  );
}

/** The two buttons at the end of a dialog: Cancel first in the reading order, the action last. */
export function DialogButtons({
  submitLabel,
  onCancel,
  busy,
  cancelRef,
  children,
}: {
  submitLabel: string;
  onCancel: () => void;
  busy: boolean;
  cancelRef?: React.Ref<HTMLButtonElement>;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap justify-end gap-2">
      {children}
      <Button ref={cancelRef} type="button" variant="ghost" className={wrapButtonClass} onClick={onCancel}>
        {t('departments.dialog.cancel')}
      </Button>
      <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
        {submitLabel}
      </Button>
    </div>
  );
}

/**
 * Asks for a name: a new department, a new fee type or a new name. onSubmit
 * resolves to an error text, or '' when done (the owner closes the dialog).
 */
export function NameDialog({
  open,
  title,
  label,
  hint,
  initial = '',
  submitLabel,
  onClose,
  onSubmit,
  children,
}: {
  open: boolean;
  title: string;
  label: string;
  hint?: string;
  initial?: string;
  submitLabel: string;
  onClose: () => void;
  onSubmit: (name: string) => Promise<string>;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const input = useRef<HTMLInputElement>(null);
  const [name, setName] = useState(initial);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) {
      setName(initial);
      setError('');
    }
  }, [open, initial]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const trimmed = name.trim();
    if (!trimmed) {
      setError(t('departments.errors.required'));
      input.current?.focus();
      return;
    }
    setBusy(true);
    try {
      const message = await onSubmit(trimmed);
      setError(message);
      if (message) input.current?.focus();
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={title} onClose={onClose} initialFocus={input}>
      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <TextField
          ref={input}
          label={label}
          hint={hint}
          error={error || undefined}
          name="name"
          autoComplete="off"
          spellCheck={false}
          maxLength={64}
          required
          value={name}
          onChange={(e) => {
            setName(e.target.value);
            setError('');
          }}
        />
        {children}
        <DialogButtons submitLabel={submitLabel} onCancel={onClose} busy={busy} />
      </form>
    </Dialog>
  );
}

/**
 * Asks before something is deleted; Cancel has the focus, so Enter does not
 * delete by accident. onConfirm resolves to an error text or ''.
 */
export function ConfirmDialog({
  open,
  title,
  text,
  confirmLabel,
  onClose,
  onConfirm,
}: {
  open: boolean;
  title: string;
  text: string;
  confirmLabel: string;
  onClose: () => void;
  onConfirm: () => Promise<string>;
}) {
  const cancel = useRef<HTMLButtonElement>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) setError('');
  }, [open]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    try {
      setError(await onConfirm());
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={title} onClose={onClose} role="alertdialog" initialFocus={cancel}>
      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <p className="text-body-medium">{text}</p>
        <DialogError message={error} />
        <DialogButtons submitLabel={confirmLabel} onCancel={onClose} busy={busy} cancelRef={cancel} />
      </form>
    </Dialog>
  );
}

export interface ChoiceOption {
  value: string;
  label: string;
  /** Why it cannot be chosen. */
  blocked?: string;
}

/** Radio buttons with blocked options greyed out and their reason next to them. */
export function ChoiceList({
  legend,
  name,
  options,
  value,
  onChange,
}: {
  legend: string;
  name: string;
  options: ChoiceOption[];
  value: string;
  onChange: (value: string) => void;
}) {
  const id = useId();
  return (
    <fieldset className="flex flex-col">
      <legend className="mb-1 text-title-small text-on-surface-variant">{legend}</legend>
      {options.map((o, i) => {
        // A blocked option keeps its hint out of the name of the radio: the
        // row is no <label>, the hint is its description.
        const blocked = o.blocked !== undefined;
        const Row = blocked ? 'div' : 'label';
        const inputId = `${id}-${i}`;
        const hintId = `${id}-${i}-hint`;
        return (
          <Row
            key={o.value}
            className={cn(
              'flex min-h-12 items-center gap-3 rounded-small px-3 py-1 text-body-large has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring',
              blocked ? 'cursor-default' : 'cursor-pointer hover:bg-on-surface/8',
            )}
          >
            <input
              id={blocked ? inputId : undefined}
              type="radio"
              name={name}
              value={o.value}
              checked={value === o.value}
              disabled={blocked}
              aria-describedby={blocked ? hintId : undefined}
              onChange={() => onChange(o.value)}
              className="size-5 shrink-0 accent-primary"
            />
            <span className="flex min-w-0 flex-col">
              {blocked ? (
                <label htmlFor={inputId} className="wrap-anywhere opacity-38">
                  {o.label}
                </label>
              ) : (
                <span className="wrap-anywhere">{o.label}</span>
              )}
              {blocked && (
                <span id={hintId} className="text-body-small text-on-surface-variant">
                  {o.blocked}
                </span>
              )}
            </span>
          </Row>
        );
      })}
    </fieldset>
  );
}

export const selectClass =
  'min-h-14 w-full rounded-extra-small border border-outline bg-transparent px-4 text-body-large text-on-surface hover:border-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary aria-invalid:border-error';
