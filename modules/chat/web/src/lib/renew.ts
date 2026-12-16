/**
 * Web Storage of the silent renewal. A session lives one hour; on 401 the
 * page goes to /login?silent=1 and comes back. Route and draft of the open
 * conversation wait in sessionStorage (this tab only) for that round trip
 * and are removed as soon as the page is back. Nothing else of the chat is
 * ever stored: no message, no name.
 */

export const KEYS = {
  /** Time of the last renewal attempt in this tab (loop guard). */
  attempt: 'chat.renew.at',
  route: 'chat.renew.route',
  draft: 'chat.renew.draft',
  /** Set by "Sign out", in localStorage: no silent renewal in any tab. */
  signedOut: 'chat.signedOut',
} as const;

/** At most one renewal attempt per tab in this time. */
export const RENEW_INTERVAL = 2 * 60_000;

// Storage may be unavailable (private mode, blocked); the chat works without.
function get(store: () => Storage, key: string): string | null {
  try {
    return store().getItem(key);
  } catch {
    return null;
  }
}

function put(store: () => Storage, key: string, value: string) {
  try {
    store().setItem(key, value);
  } catch {
    // ignore
  }
}

function remove(store: () => Storage, key: string) {
  try {
    store().removeItem(key);
  } catch {
    // ignore
  }
}

const session = () => window.sessionStorage;
const local = () => window.localStorage;

/** Routes a renewal may come back to: the app's own, nothing else. */
const ROUTE = /^\/(?:c\/[1-9]\d{0,15}|neu)?$/;

/**
 * An unsent text, bound to the pseudonymous subject of the account that
 * wrote it: on a shared device it must not show up for someone else.
 */
export interface Draft {
  subject: string;
  conversation: number;
  text: string;
}

export function isSignedOut(): boolean {
  return get(local, KEYS.signedOut) !== null;
}

export function setSignedOut() {
  put(local, KEYS.signedOut, '1');
}

export function clearSignedOut() {
  remove(local, KEYS.signedOut);
}

/** Whether this tab tried a renewal less than RENEW_INTERVAL ago. */
export function triedRecently(now: number): boolean {
  const at = Number(get(session, KEYS.attempt));
  return at > 0 && now - at >= 0 && now - at < RENEW_INTERVAL;
}

/** Remembers the attempt, the route and the draft before the page leaves. */
export function save(now: number, route: string, draft: Draft | null) {
  put(session, KEYS.attempt, String(now));
  if (ROUTE.test(route)) put(session, KEYS.route, route);
  if (draft && draft.text !== '') put(session, KEYS.draft, JSON.stringify(draft));
}

/**
 * Takes route and draft back after a renewal and removes them at once. An
 * attempt older than RENEW_INTERVAL is forgotten too; a recent one stays as
 * loop guard (a number, no text). The draft is only handed back: the caller
 * uses it once /me names the same subject. One without subject (the form
 * before it was bound to the account) is dropped.
 */
export function take(now: number): { route: string | null; draft: Draft | null } {
  const route = get(session, KEYS.route);
  const raw = get(session, KEYS.draft);
  remove(session, KEYS.route);
  remove(session, KEYS.draft);
  if (!triedRecently(now)) remove(session, KEYS.attempt);
  let draft: Draft | null = null;
  if (raw) {
    try {
      const d = JSON.parse(raw) as Partial<Draft>;
      if (
        typeof d.subject === 'string' &&
        d.subject !== '' &&
        typeof d.conversation === 'number' &&
        typeof d.text === 'string'
      ) {
        draft = { subject: d.subject, conversation: d.conversation, text: d.text };
      }
    } catch {
      // ignore
    }
  }
  return { route: route && ROUTE.test(route) ? route : null, draft };
}
