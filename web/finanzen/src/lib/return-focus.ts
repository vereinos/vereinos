import { useCallback, useEffect, useRef, useState } from 'react';

type Wish = { el: HTMLElement | null; fallback?: () => HTMLElement | null };

const pageHeading = () => document.querySelector<HTMLElement>('#main h1');
const lost = () => document.activeElement === null || document.activeElement === document.body;
const toFallback = (w: Wish) => (w.fallback?.() ?? pageHeading())?.focus();

/**
 * Remembers the control that opened a dialog and gives it the focus back
 * once the dialog is gone (and the list drawn anew), as the dialog
 * pattern of the APG asks. When the control is gone, fallback (a
 * heading, say) takes the focus, without one the heading of the page.
 *
 * restore only notes the wish; an effect grants it after the commit that
 * holds the state change made together with restore (the dialog closed).
 * A timer could run before that commit: the modal dialog would still
 * stand, the control be inert and the focus end on body. Should a later
 * drawing (the list loaded anew) take the control away, or the whole
 * part, while it still has the focus, the fallback takes it then.
 */
export function useReturnFocus() {
  const trigger = useRef<HTMLElement | null>(null);
  const wish = useRef<Wish | null>(null);
  // The wish granted to the control, until the focus moves on.
  const granted = useRef<Wish | null>(null);
  // Each restore draws the component once more, so the effect runs even without another state change.
  const [, setAsked] = useState(0);
  // The control itself, not document.activeElement: Safari does not focus a button on click.
  const remember = useCallback((el: HTMLElement) => {
    trigger.current = el;
    granted.current = null;
  }, []);
  const restore = useCallback((fallback?: () => HTMLElement | null) => {
    wish.current = { el: trigger.current, fallback };
    setAsked((n) => n + 1);
  }, []);
  useEffect(() => {
    const w = wish.current;
    if (w) {
      wish.current = null;
      granted.current = null;
      if (w.el?.isConnected) {
        w.el.focus();
        granted.current = w;
      } else toFallback(w);
      return;
    }
    const g = granted.current;
    if (!g || g.el?.isConnected) return;
    granted.current = null;
    if (lost()) toFallback(g);
  });
  useEffect(
    () => () => {
      const g = granted.current;
      if (g && !g.el?.isConnected && lost()) toFallback(g);
    },
    [],
  );
  return { remember, restore };
}
