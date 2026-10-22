import { useEffect, useId, useRef, type ReactNode } from 'react';

interface DialogProps {
  open: boolean;
  title: string;
  /** Escape or a close button: the owner sets open to false. */
  onClose: () => void;
  children: ReactNode;
}

/**
 * Modal M3 dialog on the native <dialog> (showModal traps the focus and
 * makes the rest of the page inert). The heading gets the focus when it
 * opens; when it closes, the focus goes back to where it was.
 */
export function Dialog({ open, title, onClose, children }: DialogProps) {
  const ref = useRef<HTMLDialogElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const returnTo = useRef<HTMLElement | null>(null);
  const titleId = useId();

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) {
      returnTo.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      dialog.showModal();
      heading.current?.focus();
    } else if (!open && dialog.open) {
      dialog.close();
      returnTo.current?.focus();
      returnTo.current = null;
    }
  }, [open]);

  return (
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      onCancel={(e) => {
        // Escape: let React state close the dialog, so both stay in step.
        e.preventDefault();
        onClose();
      }}
      className="m-auto max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] max-w-lg overflow-y-auto rounded-extra-large bg-surface-container-high p-6 text-on-surface shadow-lg shadow-shadow/30 backdrop:bg-scrim/40"
    >
      {open && (
        <div className="flex flex-col gap-4">
          <h2 ref={heading} id={titleId} tabIndex={-1} className="text-headline-small focus:outline-hidden">
            {title}
          </h2>
          {children}
        </div>
      )}
    </dialog>
  );
}
