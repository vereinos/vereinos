export type Health =
  | { state: 'loading' }
  | { state: 'ok'; version: string }
  | { state: 'error' };

const TIMEOUT_MS = 10_000;

/** Reads GET /vos/health. Resolves to 'error' for every failure, never throws. */
export async function fetchHealth(signal: AbortSignal): Promise<Health> {
  const timeout = new AbortController();
  const timer = setTimeout(() => timeout.abort(), TIMEOUT_MS);
  const abort = () => timeout.abort();
  signal.addEventListener('abort', abort);
  try {
    const res = await fetch('/vos/health', {
      headers: { Accept: 'application/json' },
      signal: timeout.signal,
    });
    if (!res.ok) return { state: 'error' };
    const body: unknown = await res.json();
    if (
      typeof body === 'object' &&
      body !== null &&
      (body as { status?: unknown }).status === 'ok' &&
      typeof (body as { version?: unknown }).version === 'string'
    ) {
      return { state: 'ok', version: (body as { version: string }).version };
    }
    return { state: 'error' };
  } catch {
    return { state: 'error' };
  } finally {
    clearTimeout(timer);
    signal.removeEventListener('abort', abort);
  }
}
