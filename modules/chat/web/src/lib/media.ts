import { useCallback, useSyncExternalStore } from 'react';

/** M3 window size class "expanded" and up: list and conversation side by side. */
export const EXPANDED = '(min-width: 840px)';
/** Touch screens: Enter makes a new line, only the button sends. */
export const TOUCH = '(pointer: coarse)';
export const DARK = '(prefers-color-scheme: dark)';

export function matches(query: string): boolean {
  return typeof window.matchMedia === 'function' && window.matchMedia(query).matches;
}

export function useMedia(query: string): boolean {
  const subscribe = useCallback(
    (notify: () => void) => {
      if (typeof window.matchMedia !== 'function') return () => {};
      const mql = window.matchMedia(query);
      mql.addEventListener('change', notify);
      return () => mql.removeEventListener('change', notify);
    },
    [query],
  );
  return useSyncExternalStore(subscribe, () => matches(query));
}
