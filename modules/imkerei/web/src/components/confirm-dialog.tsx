import { type ReactNode, useEffect, useId, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useOfflineReason } from './offline-reason';

/**
 * Asks before something is deleted, in a native modal <dialog> (no
 * library: those add <style> elements the CSP blocks). The focus starts on
 * "Cancel"; Escape cancels too. Without network the confirm button is off
 * and says why, unless it needs no network (offlineOk, e.g. leaving a
 * page); with queue it goes while the offline queue works (a step of the
 * batch inspection). lead goes between the title and the text, children
 * between the text and the buttons; tone "default" is for a confirm that
 * loses nothing (restoring).
 */
export function ConfirmDialog({
  open,
  title,
  text,
  confirm,
  busy = false,
  disabled = false,
  offlineOk = false,
  queue = false,
  offlineText,
  tone = 'destructive',
  onConfirm,
  onCancel,
  lead,
  children,
}: {
  open: boolean;
  title: string;
  text: string;
  confirm: string;
  busy?: boolean;
  disabled?: boolean;
  offlineOk?: boolean;
  queue?: boolean;
  /** The reason without network in the words of the page. */
  offlineText?: string;
  tone?: 'destructive' | 'default';
  onConfirm: () => void;
  onCancel: () => void;
  lead?: ReactNode;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const ref = useRef<HTMLDialogElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const id = useId();
  const offline = useOfflineReason({ queue, text: offlineText });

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
      aria-describedby={lead ? `${id}-lead ${id}-text` : `${id}-text`}
      onCancel={(e) => {
        e.preventDefault();
        onCancel();
      }}
      className="bg-surface-container-high text-on-surface backdrop:bg-scrim/32 m-auto w-[min(100%-2rem,28rem)] rounded-extra-large p-6"
    >
      <h2 id={`${id}-title`} className="text-headline-small mb-4">
        {title}
      </h2>
      {lead && <div id={`${id}-lead`}>{lead}</div>}
      <p id={`${id}-text`} className="text-body-medium text-on-surface-variant mb-6">
        {text}
      </p>
      {children}
      {!offlineOk && offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button ref={cancelRef} type="button" variant="ghost" onClick={onCancel} autoFocus>
          {t('action.cancel')}
        </Button>
        <Button
          type="button"
          variant={tone}
          onClick={onConfirm}
          disabled={busy || disabled || (!offlineOk && !offline.online)}
          aria-describedby={offlineOk ? undefined : offline.describedBy}
        >
          {confirm}
        </Button>
      </div>
    </dialog>
  );
}
