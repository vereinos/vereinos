import { useCallback, useRef } from 'react';

/**
 * Remembers the control that opened a dialog and gives it the focus back
 * once the dialog is gone (and the list drawn anew), as the dialog
 * pattern of the APG asks. When the control is gone, fallback (a
 * heading, say) takes the focus.
 */
export function useReturnFocus() {
  const trigger = useRef<HTMLElement | null>(null);
  // The control itself, not document.activeElement: Safari does not focus a button on click.
  const remember = useCallback((el: HTMLElement) => {
    trigger.current = el;
  }, []);
  const restore = useCallback((fallback?: () => HTMLElement | null) => {
    const el = trigger.current;
    window.setTimeout(() => {
      if (el?.isConnected) el.focus();
      else fallback?.()?.focus();
    }, 0);
  }, []);
  return { remember, restore };
}
