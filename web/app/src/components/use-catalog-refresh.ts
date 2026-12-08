import { useEffect, useRef } from 'react';
import { refreshPublishers } from '@/lib/publishers';

/**
 * Asks the core once, when the modules page opens, to fetch the catalogs
 * of the publishers that are due, quietly in the background: no spinner,
 * no error. When it fetched any, onChanged runs, so the lists show what
 * came.
 */
export function useCatalogRefresh(enabled: boolean, onChanged: () => void) {
  const changed = useRef(onChanged);
  useEffect(() => {
    changed.current = onChanged;
  });
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  // Kept across the second mount of StrictMode: the core is asked once.
  const asked = useRef(false);
  useEffect(() => {
    if (!enabled || asked.current) return;
    asked.current = true;
    refreshPublishers().then(
      (results) => {
        if (mounted.current && Object.keys(results).length > 0) changed.current();
      },
      () => undefined,
    );
  }, [enabled]);
}
