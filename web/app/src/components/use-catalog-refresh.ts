import { useCallback, useEffect, useRef, useState } from 'react';
import { getPublishers, refreshPublishers, type FetchResult } from '@/lib/publishers';

/** How long after a "pending" fetch the list is read again, and how often at most. */
export const PENDING_RECHECK_MS = 20_000;
export const PENDING_RECHECKS = 3;

/** How a fetch that was "pending" ended; late: still no result after the last look. */
export type PendingOutcome = { publisher: string; result: FetchResult | 'late' };

type Waiting = { publisher: string; since: string | null; tries: number };

/**
 * The catalog fetches of the modules page. Once, when the page opens, it
 * asks the core to fetch the catalogs that are due, quietly: no spinner,
 * no error. A fetch that ended "pending" (there, after "Fetch now" or
 * after adding a publisher: watch) is looked at again every 20 seconds,
 * at most three times, until its last fetch changed. It lives with the
 * page, so it goes on when the tab changes. Whenever a catalog may have
 * come, onChanged runs; outcomes says how the watched fetches ended.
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

  const [waiting, setWaiting] = useState<Waiting[]>([]);
  const [outcomes, setOutcomes] = useState<readonly PendingOutcome[]>([]);
  /** Looks at the fetch of publisher again until its last fetch is no longer since. */
  const watch = useCallback((publisher: string, since: string | null) => {
    setWaiting((ws) => [...ws.filter((w) => w.publisher !== publisher), { publisher, since, tries: 0 }]);
  }, []);

  // Kept across the second mount of StrictMode: the core is asked once.
  const asked = useRef(false);
  useEffect(() => {
    if (!enabled || asked.current) return;
    asked.current = true;
    void (async () => {
      const results = await refreshPublishers();
      if (!mounted.current || Object.keys(results).length === 0) return;
      changed.current();
      const pending = Object.keys(results).filter((p) => results[p] === 'pending');
      if (pending.length === 0) return;
      const list = await getPublishers();
      if (!mounted.current) return;
      for (const p of pending) watch(p, list.find((x) => x.publisher === p)?.lastFetchAt ?? null);
    })().catch(() => undefined);
  }, [enabled, watch]);

  useEffect(() => {
    if (waiting.length === 0) return;
    let live = true;
    const timer = setTimeout(() => {
      const settle = (list: Awaited<ReturnType<typeof getPublishers>> | null) => {
        if (!live) return;
        const done: PendingOutcome[] = [];
        const still: Waiting[] = [];
        for (const w of waiting) {
          const now = list?.find((x) => x.publisher === w.publisher);
          // Ended meanwhile: nothing to wait for.
          if (list && !now) continue;
          if (now && now.lastFetchAt !== w.since) done.push({ publisher: w.publisher, result: now.lastFetchResult || 'late' });
          else if (w.tries + 1 >= PENDING_RECHECKS) done.push({ publisher: w.publisher, result: 'late' });
          else still.push({ ...w, tries: w.tries + 1 });
        }
        setWaiting(still);
        if (done.length > 0) {
          setOutcomes(done);
          changed.current();
        }
      };
      getPublishers().then(settle, () => settle(null));
    }, PENDING_RECHECK_MS);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [waiting]);

  return { watch, outcomes };
}
