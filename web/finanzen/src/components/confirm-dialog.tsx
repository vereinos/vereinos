import { type ReactNode, useEffect, useId, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useOnline } from '@/lib/online';

/**
 * Asks before something is deleted or created, in a native modal <dialog>
 * (no library: those add <style> elements the CSP blocks). The focus
 * starts on "Abbrechen"; Escape cancels too. Without network the confirm
 * button is off. tone "default" is for a confirm that loses nothing.
 * With hold both buttons are off while busy, and Escape waits too.
 * ready false keeps the confirm button off, e.g. until a box is ticked.
 * lead stands between the title and the text, e.g. the note of four eyes.
 * extra goes left of the buttons (e.g. a help link). A question higher
 * than the screen scrolls; the buttons stay at its lower edge.
 */
export function ConfirmDialog({
  open,
  title,
  text,
  confirm,
  busy = false,
  tone = 'destructive',
  hold = false,
  ready = true,
  onConfirm,
  onCancel,
  lead,
  extra,
  children,
}: {
  open: boolean;
  title: string;
  text: string;
  confirm: string;
  busy?: boolean;
  tone?: 'destructive' | 'default';
  hold?: boolean;
  ready?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
  lead?: ReactNode;
  extra?: ReactNode;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const online = useOnline();
  const ref = useRef<HTMLDialogElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const id = useId();
  const held = hold && busy;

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
        if (!held) onCancel();
      }}
      className="bg-surface-container-high text-on-surface backdrop:bg-scrim/32 m-auto max-h-[calc(100dvh-2rem)] w-[min(100%-2rem,28rem)] overflow-y-auto rounded-extra-large p-6"
    >
      {open && (
        <>
          <h2 id={`${id}-title`} className="text-headline-small mb-4">
            {title}
          </h2>
          {lead && <div className="mb-4">{lead}</div>}
          <p id={`${id}-text`} className="text-body-medium text-on-surface-variant mb-6">
            {text}
          </p>
          {children}
          {/* Sticks to the lower edge; the fade above it shows that a long question scrolls on. */}
          <div className="bg-surface-container-high before:from-surface-container-high sticky -bottom-6 -mb-6 flex flex-wrap items-center justify-end gap-2 pb-6 before:pointer-events-none before:absolute before:inset-x-0 before:-top-6 before:h-6 before:bg-linear-to-t before:to-transparent">
            {extra && <div className="me-auto">{extra}</div>}
            <Button ref={cancelRef} type="button" variant="ghost" onClick={onCancel} disabled={held} autoFocus>
              {t('action.cancel')}
            </Button>
            <Button type="button" variant={tone} onClick={onConfirm} disabled={busy || !online || !ready}>
              {confirm}
            </Button>
          </div>
        </>
      )}
    </dialog>
  );
}
