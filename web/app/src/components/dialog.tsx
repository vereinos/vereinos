import { useEffect, useId, useRef, type ReactNode, type RefObject } from 'react';

interface DialogProps {
  open: boolean;
  title: string;
  /** Escape or a close button: the owner sets open to false. */
  onClose: () => void;
  children: ReactNode;
  /** alertdialog for a question that needs an answer now. */
  role?: 'dialog' | 'alertdialog';
  /** Gets the focus when it opens instead of the heading. */
  initialFocus?: RefObject<HTMLElement | null>;
  /** Where the focus goes when it closes, instead of where it was. */
  returnFocus?: () => void;
  /** The step of an assistant: a new step puts the focus on the heading again. */
  step?: string;
}

/**
 * Modal M3 dialog on the native <dialog> (showModal traps the focus and
 * makes the rest of the page inert). The heading gets the focus when it
 * opens; when it closes, the focus goes back to where it was.
 */
export function Dialog({ open, title, onClose, children, role, initialFocus, returnFocus, step }: DialogProps) {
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
      (initialFocus?.current ?? heading.current)?.focus();
    } else if (!open && dialog.open) {
      dialog.close();
      if (returnFocus) returnFocus();
      else returnTo.current?.focus();
      returnTo.current = null;
    }
    // initialFocus and returnFocus count when the dialog opens or closes.
  }, [open]);

  useEffect(() => {
    if (open && step !== undefined) heading.current?.focus();
    // Only a change of the step; opening is handled above.
  }, [step]);

  return (
    <dialog
      ref={ref}
      role={role}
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
