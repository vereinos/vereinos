import { useCallback, useSyncExternalStore } from 'react';

// From here on the lists are tables; below they are cards (360 px first).
const TABLES = 840;

function query(px: number) {
  return `(min-width: ${px}px)`;
}

/** Whether the window is wide enough for tables; px for a page whose table needs more room. */
export function useWide(px = TABLES): boolean {
  const q = query(px);
  const subscribe = useCallback(
    (notify: () => void) => {
      const m = window.matchMedia?.(q);
      m?.addEventListener('change', notify);
      return () => m?.removeEventListener('change', notify);
    },
    [q],
  );
  return useSyncExternalStore(subscribe, () => window.matchMedia?.(q).matches ?? false);
}
