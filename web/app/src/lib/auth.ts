// Sign-in API of the core (/api/v1/auth) and the browser's WebAuthn API.
// Uses the native JSON helpers of PublicKeyCredential, no extra library.

const BASE = '/api/v1/auth';
const TIMEOUT_MS = 15_000;

export interface Account {
  id: string;
  displayName: string;
}

export interface AuthStatus {
  setupRequired: boolean;
  authenticated: boolean;
  account?: Account;
}

/** An error answer of the core: HTTP status and error code. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly fields: Record<string, string> = {},
  ) {
    super(`auth api: ${status} ${code}`);
    this.name = 'ApiError';
  }
}

async function call<T>(method: 'GET' | 'POST', path: string, body?: unknown): Promise<T> {
  const timeout = AbortSignal.timeout(TIMEOUT_MS);
  let res: Response;
  try {
    res = await fetch(BASE + path, {
      method,
      headers:
        method === 'POST'
          ? { Accept: 'application/json', 'Content-Type': 'application/json' }
          : { Accept: 'application/json' },
      body: method === 'POST' ? JSON.stringify(body ?? {}) : undefined,
      credentials: 'same-origin',
      signal: timeout,
    });
  } catch {
    throw new ApiError(0, 'network');
  }
  let data: unknown = null;
  try {
    data = await res.json();
  } catch {
    // handled below
  }
  if (!res.ok) {
    const err = (data ?? {}) as { error?: unknown; fields?: unknown };
    throw new ApiError(
      res.status,
      typeof err.error === 'string' ? err.error : 'http',
      typeof err.fields === 'object' && err.fields !== null ? (err.fields as Record<string, string>) : {},
    );
  }
  if (data === null) throw new ApiError(res.status, 'invalid_response');
  return data as T;
}

function toAccount(v: unknown): Account | undefined {
  const a = v as { id?: unknown; display_name?: unknown } | null | undefined;
  if (typeof a?.id === 'string' && typeof a.display_name === 'string') {
    return { id: a.id, displayName: a.display_name };
  }
  return undefined;
}

/** GET /status. Throws ApiError on any failure. */
export async function fetchStatus(): Promise<AuthStatus> {
  const body = await call<Record<string, unknown>>('GET', '/status');
  if (typeof body.setup_required !== 'boolean' || typeof body.authenticated !== 'boolean') {
    throw new ApiError(200, 'invalid_response');
  }
  const status: AuthStatus = { setupRequired: body.setup_required, authenticated: body.authenticated };
  const account = toAccount(body.account);
  if (status.authenticated && account) status.account = account;
  return status;
}

/** Whether the browser has the WebAuthn JSON helpers this app relies on. */
export function passkeysSupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.PublicKeyCredential === 'function' &&
    typeof window.PublicKeyCredential.parseCreationOptionsFromJSON === 'function' &&
    typeof window.PublicKeyCredential.parseRequestOptionsFromJSON === 'function' &&
    typeof navigator.credentials?.create === 'function'
  );
}

interface Begin<T> {
  ceremony: string;
  options: T;
}

function credentialJSON(cred: Credential | null): unknown {
  if (!cred || typeof (cred as PublicKeyCredential).toJSON !== 'function') {
    throw new DOMException('no credential', 'NotAllowedError');
  }
  return (cred as PublicKeyCredential).toJSON();
}

/**
 * Creates the first account: checks the code, creates a passkey and signs in.
 * `signal` cancels a passkey prompt that is still open.
 */
export async function setUp(code: string, displayName: string, signal?: AbortSignal): Promise<Account> {
  const begin = await call<Begin<PublicKeyCredentialCreationOptionsJSON>>('POST', '/setup/begin', {
    code,
    display_name: displayName,
  });
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(begin.options);
  const cred = await navigator.credentials.create({ publicKey, signal });
  const res = await call<{ account: unknown }>('POST', '/setup/finish', {
    ceremony: begin.ceremony,
    credential: credentialJSON(cred),
  });
  return toAccount(res.account) ?? { id: '', displayName };
}

/** Signs in with a passkey the browser offers for this site. */
export async function signIn(signal?: AbortSignal): Promise<Account | undefined> {
  const begin = await call<Begin<PublicKeyCredentialRequestOptionsJSON>>('POST', '/login/begin');
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(begin.options);
  const cred = await navigator.credentials.get({ publicKey, signal });
  const res = await call<{ account: unknown }>('POST', '/login/finish', {
    ceremony: begin.ceremony,
    credential: credentialJSON(cred),
  });
  return toAccount(res.account);
}

/** Ends this session. A session that is already gone counts as success. */
export async function signOut(everywhere = false): Promise<void> {
  try {
    await call('POST', everywhere ? '/logout-all' : '/logout');
  } catch (e) {
    if (!(e instanceof ApiError && e.status === 401)) throw e;
  }
}

/** What went wrong, as the UI explains it. */
export type AuthErrorKind =
  | 'cancelled'
  | 'invalidCode'
  | 'setupDone'
  | 'expired'
  | 'verification'
  | 'loginFailed'
  | 'rateLimited'
  | 'busy'
  | 'network'
  | 'security'
  | 'invalidInput'
  | 'unknown';

export function errorKind(e: unknown): AuthErrorKind {
  if (e instanceof ApiError) {
    switch (e.code) {
      case 'invalid_code':
        return 'invalidCode';
      case 'setup_done':
        return 'setupDone';
      case 'ceremony_expired':
        return 'expired';
      case 'verification_failed':
        return 'verification';
      case 'login_failed':
        return 'loginFailed';
      case 'too_many_requests':
        return 'rateLimited';
      case 'busy':
        return 'busy';
      case 'network':
        return 'network';
      case 'invalid':
        return 'invalidInput';
    }
    return 'unknown';
  }
  if (e instanceof DOMException) {
    switch (e.name) {
      // Cancelled by the person, timed out, or no matching passkey.
      case 'NotAllowedError':
      case 'AbortError':
        return 'cancelled';
      // The page is not opened under the configured address.
      case 'SecurityError':
        return 'security';
    }
  }
  return 'unknown';
}
