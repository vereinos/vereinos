import { useSyncExternalStore } from 'react';

// From here on the lists are tables; below they are cards (360 px first).
const QUERY = '(min-width: 840px)';

function subscribe(notify: () => void) {
  const m = window.matchMedia?.(QUERY);
  m?.addEventListener('change', notify);
  return () => m?.removeEventListener('change', notify);
}

/** Whether the window is wide enough for tables. */
export function useWide(): boolean {
  return useSyncExternalStore(subscribe, () => window.matchMedia?.(QUERY).matches ?? false);
}
