import { useEffect, useState } from 'react';
import { fetchHealth, type Health } from './health';

export type CoreVersion = Health;

/** The version of the running core once known; kept for the life of the page. */
let known: string | null = null;
/** The request in flight, shared by every caller (rail and club page ask together). */
let pending: Promise<CoreVersion> | null = null;

/**
 * Asks GET /vos/health once per page load. A version is kept until the page
 * reloads (after a core update the reload shows the new one); a failure is
 * not kept, so the next caller asks again.
 */
export function loadCoreVersion(): Promise<CoreVersion> {
  if (known !== null) return Promise.resolve({ state: 'ok', version: known });
  // Not tied to one caller: the rail may unmount while the club page still waits.
  pending ??= fetchHealth(new AbortController().signal).then((result) => {
    pending = null;
    if (result.state === 'ok') known = result.version;
    return result;
  });
  return pending;
}

/** For tests: forgets the kept version, as a reload would. */
export function resetCoreVersion() {
  known = null;
  pending = null;
}

/** The version of the core from GET /vos/health: loading, ok or error. */
export function useCoreVersion(): CoreVersion {
  const [value, setValue] = useState<CoreVersion>(() =>
    known !== null ? { state: 'ok', version: known } : { state: 'loading' },
  );
  useEffect(() => {
    if (known !== null) return;
    let live = true;
    void loadCoreVersion().then((result) => {
      if (live) setValue(result);
    });
    return () => {
      live = false;
    };
  }, []);
  return value;
}
