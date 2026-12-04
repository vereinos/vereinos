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
 * stand, the control be inert and the focus end on body. Is the part
 * already gone when restore comes (it awaited a reload that removed it),
 * there is no commit to wait for: the fallback takes a lost focus at once.
 *
 * Should a later drawing (the list loaded anew) take the control away,
 * or the whole part, before the person focused or pressed anything else,
 * the fallback takes the focus then.
 */
export function useReturnFocus() {
  const trigger = useRef<HTMLElement | null>(null);
  const wish = useRef<Wish | null>(null);
  const mounted = useRef(false);
  // The wish granted to the control, until the person focuses or presses anything else.
  const granted = useRef<Wish | null>(null);
  const release = useRef<(() => void) | null>(null);
  // Each restore draws the component once more, so the effect runs even without another state change.
  const [, setAsked] = useState(0);

  const grant = useCallback((w: Wish | null) => {
    release.current?.();
    release.current = null;
    granted.current = w;
    const el = w?.el;
    if (!el) return;
    const away = (e: Event) => {
      if (e.target instanceof Node && el.contains(e.target)) return;
      grant(null);
    };
    // Not blur on the control: browsers fire it as well when the control is removed.
    document.addEventListener('focusin', away, true);
    document.addEventListener('pointerdown', away, true);
    release.current = () => {
      document.removeEventListener('focusin', away, true);
      document.removeEventListener('pointerdown', away, true);
    };
  }, []);

  // The control itself, not document.activeElement: Safari does not focus a button on click.
  const remember = useCallback(
    (el: HTMLElement) => {
      trigger.current = el;
      grant(null);
    },
    [grant],
  );
  const restore = useCallback((fallback?: () => HTMLElement | null) => {
    const w = { el: trigger.current, fallback };
    if (!mounted.current) {
      if (!lost()) return;
      if (w.el?.isConnected) w.el.focus();
      else toFallback(w);
      return;
    }
    wish.current = w;
    setAsked((n) => n + 1);
  }, []);

  useEffect(() => {
    const w = wish.current;
    if (w) {
      wish.current = null;
      if (w.el?.isConnected) {
        w.el.focus();
        grant(w);
      } else {
        grant(null);
        toFallback(w);
      }
      return;
    }
    const g = granted.current;
    if (!g || g.el?.isConnected) return;
    grant(null);
    if (lost()) toFallback(g);
  });
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      const g = granted.current ?? wish.current;
      wish.current = null;
      grant(null);
      if (g && !g.el?.isConnected && lost()) toFallback(g);
    };
  }, [grant]);
  return { remember, restore };
}
