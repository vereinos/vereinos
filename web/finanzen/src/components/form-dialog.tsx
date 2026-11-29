import { type FormEvent, type ReactNode, useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useOnline } from '@/lib/online';
import { Modal } from './modal';
import { ChangeError } from './states';

/**
 * A form in a modal dialog: title, fields, the error of the last try
 * (it stays open then) and "Abbrechen"/"Speichern". extra goes left of
 * the buttons (e.g. "Entfernen"). With hold every button is off while
 * busy, and Escape waits too; disabled keeps "Speichern" off (e.g. until
 * a box is ticked). A local form (it only notes something in
 * the page) may be sent offline.
 */
export function FormDialog({
  open,
  title,
  submit,
  busy,
  error,
  errorContext,
  onSubmit,
  onClose,
  extra,
  hold = false,
  local = false,
  disabled = false,
  className,
  children,
}: {
  open: boolean;
  title: string;
  submit: string;
  busy: boolean;
  error: unknown;
  errorContext?: string;
  onSubmit: () => void;
  onClose: () => void;
  extra?: ReactNode;
  hold?: boolean;
  local?: boolean;
  disabled?: boolean;
  /** Passed on to the modal, e.g. to fill a phone. */
  className?: string;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const online = useOnline();
  const id = useId();
  const send = (e: FormEvent) => {
    e.preventDefault();
    if (!busy) onSubmit();
  };
  const held = hold && busy;
  return (
    <Modal open={open} labelledBy={`${id}-title`} onClose={() => !held && onClose()} className={className}>
      <form noValidate onSubmit={send} className="flex flex-col gap-4">
        <h2 id={`${id}-title`} className="text-headline-small">
          {title}
        </h2>
        {children}
        <ChangeError error={error} context={errorContext} />
        <div className="flex flex-wrap items-center justify-end gap-2">
          {extra && <div className="me-auto">{extra}</div>}
          <Button type="button" variant="ghost" onClick={onClose} disabled={held}>
            {t('action.cancel')}
          </Button>
          <Button type="submit" disabled={busy || disabled || (!local && !online)}>
            {submit}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
