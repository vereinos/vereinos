/**
 * Whether the notice "Entscheiden braucht Leserecht" (2026.11.71) was
 * acknowledged in this browser: one flag, nothing of a person. Storage
 * may be off (private mode): then it holds for the page only.
 */
const KEY = 'finanzen.readNotice';

let seen = false;

export function readNoticeSeen(): boolean {
  if (seen) return true;
  try {
    return window.localStorage.getItem(KEY) === 'seen';
  } catch {
    return false;
  }
}

export function acknowledgeReadNotice(): void {
  seen = true;
  try {
    window.localStorage.setItem(KEY, 'seen');
  } catch {
    // Held in memory for the page then.
  }
}

/** For tests: forgets the flag. */
export function resetReadNotice(): void {
  seen = false;
  try {
    window.localStorage.removeItem(KEY);
  } catch {
    // Nothing kept.
  }
}
