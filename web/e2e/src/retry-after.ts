/** A 429 and the time (Date.now()) its answer came. */
export interface Busy {
  /** The Retry-After header as sent, in seconds. */
  retryAfter: string | undefined;
  at: number;
}

/**
 * How long, from now, a 429 asks to wait: its Retry-After counted from the
 * moment the answer came, not from when a flow noticed it (under load that
 * can be seconds later). A 429 without a Retry-After in seconds is an
 * error of the server, not something to guess a wait for.
 */
export function restOf(busy: Busy, now = Date.now()): number {
  const s = busy.retryAfter === undefined || busy.retryAfter.trim() === '' ? NaN : Number(busy.retryAfter);
  if (!Number.isFinite(s) || s < 0) throw new Error(`429 without Retry-After in seconds: ${JSON.stringify(busy.retryAfter)}`);
  return Math.max(0, s * 1000 - (now - busy.at));
}
