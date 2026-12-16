import { type ReactNode, useEffect, useRef } from 'react';
import { cn } from '@vereinos/ui/lib/utils';

const FOCUSABLE = 'input:not([type="hidden"]):not([disabled]), select:not([disabled]), textarea:not([disabled]), button:not([disabled])';

/**
 * A native modal <dialog> (no library, see the CSP): the browser keeps the
 * focus inside and Escape closes it. On opening the focus goes to the
 * element with data-autofocus, else to the first field.
 */
export function Modal({
  open,
  labelledBy,
  describedBy,
  onClose,
  className,
  children,
}: {
  open: boolean;
  labelledBy: string;
  describedBy?: string;
  onClose: () => void;
  className?: string;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) {
      if (typeof dialog.showModal === 'function') dialog.showModal();
      else dialog.setAttribute('open', '');
      const first = dialog.querySelector<HTMLElement>('[data-autofocus]') ?? dialog.querySelector<HTMLElement>(FOCUSABLE);
      first?.focus();
    } else if (!open && dialog.open) {
      if (typeof dialog.close === 'function') dialog.close();
      else dialog.removeAttribute('open');
    }
  }, [open]);

  return (
    <dialog
      ref={ref}
      aria-labelledby={labelledBy}
      aria-describedby={describedBy}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      className={cn(
        'bg-surface-container-high text-on-surface backdrop:bg-scrim/32 m-auto max-h-[calc(100dvh-2rem)] w-[min(100%-2rem,32rem)] overflow-y-auto rounded-extra-large p-6',
        className,
      )}
    >
      {open && children}
    </dialog>
  );
}
