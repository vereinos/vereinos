import { useEffect, useId, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';

/**
 * Asks before something is deleted, in a native modal <dialog> (no
 * library: those add <style> elements the CSP blocks). The focus starts on
 * "Cancel"; Escape cancels too.
 */
export function ConfirmDialog({
  open,
  title,
  text,
  confirm,
  busy = false,
  disabled = false,
  onConfirm,
  onCancel,
}: {
  open: boolean;
  title: string;
  text: string;
  confirm: string;
  busy?: boolean;
  disabled?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const ref = useRef<HTMLDialogElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const id = useId();

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) {
      if (typeof dialog.showModal === 'function') dialog.showModal();
      else dialog.setAttribute('open', '');
      cancelRef.current?.focus();
    } else if (!open && dialog.open) {
      if (typeof dialog.close === 'function') dialog.close();
      else dialog.removeAttribute('open');
    }
  }, [open]);

  return (
    <dialog
      ref={ref}
      aria-labelledby={`${id}-title`}
      aria-describedby={`${id}-text`}
      onCancel={(e) => {
        e.preventDefault();
        onCancel();
      }}
      className="bg-surface-container-high text-on-surface backdrop:bg-scrim/32 m-auto w-[min(100%-2rem,28rem)] rounded-extra-large p-6"
    >
      <h2 id={`${id}-title`} className="text-headline-small mb-4">
        {title}
      </h2>
      <p id={`${id}-text`} className="text-body-medium text-on-surface-variant mb-6">
        {text}
      </p>
      <div className="flex flex-wrap justify-end gap-2">
        <Button ref={cancelRef} type="button" variant="ghost" onClick={onCancel} autoFocus>
          {t('action.cancel')}
        </Button>
        <Button type="button" variant="destructive" onClick={onConfirm} disabled={busy || disabled}>
          {confirm}
        </Button>
      </div>
    </dialog>
  );
}
