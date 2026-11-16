// Guards the jump from the sign-in page to a module's authorize endpoint for
// a person who is already signed in: if the browser does not send the
// session cookie there, the core sends it straight back, and the page must
// not bounce forever.

/** Holds the authorize path (no personal data) and a timestamp, per tab. */
export const CONTINUE_KEY = 'vereinos.continueModule';

/** A second arrival with the same target within this time counts as a loop. */
export const CONTINUE_WINDOW_MS = 30_000;

/**
 * Whether the page may follow `target` on its own now. Records the jump, so
 * the same target coming back shortly afterwards gets false. Without
 * sessionStorage a loop cannot be told apart, so the answer is false.
 */
export function claimContinue(target: string, now = Date.now()): boolean {
  let storage: Storage;
  try {
    storage = window.sessionStorage;
    const raw = storage.getItem(CONTINUE_KEY);
    if (raw && recent(raw, target, now)) return false;
    storage.setItem(CONTINUE_KEY, JSON.stringify({ target, at: now }));
    return true;
  } catch {
    return false; // blocked or full
  }
}

function recent(raw: string, target: string, now: number): boolean {
  try {
    const v = JSON.parse(raw) as { target?: unknown; at?: unknown } | null;
    return v?.target === target && typeof v.at === 'number' && now - v.at >= 0 && now - v.at < CONTINUE_WINDOW_MS;
  } catch {
    return false; // unreadable: as if there was no jump
  }
}
