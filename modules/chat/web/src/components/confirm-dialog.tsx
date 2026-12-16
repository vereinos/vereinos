import { useEffect, useId, useRef } from 'react';
import { Button } from '@vereinos/ui/components/button';

/**
 * Asks before something is removed, in a native modal <dialog> (no
 * library: those add <style> elements the CSP blocks), after the pattern
 * of modules/imkerei/web, which the workspaces keep apart. The focus starts on
 * cancel; Escape cancels too. Closed, the focus goes back to the element
 * that opened it, or, if that is gone (the member removed), to fallback.
 */
export function ConfirmDialog({
  open,
  title,
  text,
  confirm,
  cancel,
  busy = false,
  onConfirm,
  onCancel,
  fallback,
}: {
  open: boolean;
  title: string;
  text: string;
  confirm: string;
  cancel: string;
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
  fallback?: () => HTMLElement | null;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const opener = useRef<HTMLElement | null>(null);
  const fallbackRef = useRef(fallback);
  fallbackRef.current = fallback;
  const id = useId();

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) {
      opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      if (typeof dialog.showModal === 'function') dialog.showModal();
      else dialog.setAttribute('open', '');
      cancelRef.current?.focus();
    } else if (!open && dialog.open) {
      if (typeof dialog.close === 'function') dialog.close();
      else dialog.removeAttribute('open');
      const back = opener.current?.isConnected ? opener.current : fallbackRef.current?.();
      opener.current = null;
      back?.focus();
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
      data-confirm
    >
      {open && (
        <>
          <h2 id={`${id}-title`} className="text-headline-small mb-4 break-words">
            {title}
          </h2>
          <p id={`${id}-text`} className="text-body-medium text-on-surface-variant mb-6 break-words">
            {text}
          </p>
          <div className="flex flex-wrap justify-end gap-2">
            <Button ref={cancelRef} type="button" variant="ghost" onClick={onCancel}>
              {cancel}
            </Button>
            <Button type="button" variant="destructive" onClick={onConfirm} disabled={busy}>
              {confirm}
            </Button>
          </div>
        </>
      )}
    </dialog>
  );
}
