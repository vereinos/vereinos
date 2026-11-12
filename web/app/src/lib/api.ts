// JSON requests to the admin APIs of the core (members, accounts).
import { ApiError, parseRetryAfter } from './auth';

const TIMEOUT_MS = 15_000;

export type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

/**
 * Sends one request and returns the parsed JSON answer, or null for 204.
 * Throws ApiError with the core's error code, 'network', 'aborted' (signal)
 * or 'invalid_response'. Times out after timeoutMs (15 seconds by default).
 */
export function apiCall(
  method: Method,
  url: string,
  body?: unknown,
  signal?: AbortSignal,
  timeoutMs = TIMEOUT_MS,
): Promise<unknown> {
  return send(method, url, body, signal, timeoutMs, false);
}

/**
 * GET like apiCall, for an API whose answer is the JSON null in an empty
 * state: returns null then instead of throwing 'invalid_response'.
 */
export function apiGetOrNull(url: string, signal?: AbortSignal): Promise<unknown> {
  return send('GET', url, undefined, signal, TIMEOUT_MS, true);
}

async function send(
  method: Method,
  url: string,
  body: unknown,
  signal: AbortSignal | undefined,
  timeoutMs: number,
  nullable: boolean,
): Promise<unknown> {
  // An abort that already happened fires no event, so the listener below would miss it.
  if (signal?.aborted) throw new ApiError(0, 'aborted');
  // Own controller instead of AbortSignal.any, which not every supported browser has.
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  const abort = () => controller.abort();
  signal?.addEventListener('abort', abort);
  try {
    let res: Response;
    try {
      res = await fetch(url, {
        method,
        headers:
          body === undefined
            ? { Accept: 'application/json' }
            : { Accept: 'application/json', 'Content-Type': 'application/json' },
        body: body === undefined ? undefined : JSON.stringify(body),
        credentials: 'same-origin',
        signal: controller.signal,
      });
    } catch {
      throw new ApiError(0, signal?.aborted ? 'aborted' : 'network');
    }
    if (res.status === 204) return null;
    let data: unknown = null;
    let parsed = false;
    try {
      data = await res.json();
      parsed = true;
    } catch {
      // handled below
    }
    if (!res.ok) {
      const err = (data ?? {}) as { error?: unknown; fields?: unknown };
      throw new ApiError(
        res.status,
        typeof err.error === 'string' ? err.error : 'http',
        typeof err.fields === 'object' && err.fields !== null ? (err.fields as Record<string, string>) : {},
        parseRetryAfter(res.headers?.get('Retry-After')),
        data ?? undefined,
      );
    }
    if (data === null && !(nullable && parsed)) throw new ApiError(res.status, 'invalid_response');
    return data;
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener('abort', abort);
  }
}
