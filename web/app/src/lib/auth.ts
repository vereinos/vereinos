// Sign-in API of the core (/api/v1/auth) and the browser's WebAuthn API.
// Uses the native JSON helpers of PublicKeyCredential, no extra library.

const BASE = '/api/v1/auth';
const TIMEOUT_MS = 15_000;

export interface Factors {
  passkeys: number;
  totp: boolean;
}

export interface Account {
  id: string;
  displayName: string;
  /** How the account can sign in and confirm; only in GET /status. */
  factors?: Factors;
  /** The account belongs to a member; only in GET /status. */
  member?: boolean;
  /** Only in GET /status. */
  secondFactor?: SecondFactor;
}

/** The duty of a second factor for an account without passkey or authenticator app. */
export interface SecondFactor {
  /** The account has neither passkey nor authenticator app. */
  required: boolean;
  /** The session may only set up a factor (or sign out). */
  enforced: boolean;
  /** External sign-ins without a factor that are still allowed. */
  loginsLeft: number;
  /** The UI should ask for a factor now. */
  notice: boolean;
}

export interface AuthStatus {
  setupRequired: boolean;
  authenticated: boolean;
  account?: Account;
  /** public_url of the core: passkeys only work at this origin. */
  publicOrigin?: string;
}

/** An error answer of the core: HTTP status and error code. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly fields: Record<string, string> = {},
    /** Seconds from the Retry-After header, when the core sent one. */
    readonly retryAfter?: number,
    /** The whole JSON answer of the error, for answers with more than a code. */
    readonly body?: unknown,
  ) {
    super(`auth api: ${status} ${code}`);
    this.name = 'ApiError';
  }
}

/** Retry-After in seconds; only the delay form, not an HTTP date. */
export function parseRetryAfter(value: string | null | undefined): number | undefined {
  if (!value || !/^\d+$/.test(value.trim())) return undefined;
  const seconds = Number(value.trim());
  return seconds > 0 ? seconds : undefined;
}

/** One request to the sign-in API under /api/v1/auth. */
export async function call<T>(method: 'GET' | 'POST' | 'PATCH' | 'DELETE', path: string, body?: unknown): Promise<T> {
  const timeout = AbortSignal.timeout(TIMEOUT_MS);
  const withBody = method === 'POST' || method === 'PATCH';
  let res: Response;
  try {
    res = await fetch(BASE + path, {
      method,
      headers: withBody
        ? { Accept: 'application/json', 'Content-Type': 'application/json' }
        : { Accept: 'application/json' },
      body: withBody ? JSON.stringify(body ?? {}) : undefined,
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
      parseRetryAfter(res.headers?.get('Retry-After')),
    );
  }
  if (data === null) throw new ApiError(res.status, 'invalid_response');
  return data as T;
}

function toAccount(v: unknown): Account | undefined {
  const a = v as { id?: unknown; display_name?: unknown; factors?: unknown; member?: unknown } | null | undefined;
  if (typeof a?.id === 'string' && typeof a.display_name === 'string') {
    const account: Account = { id: a.id, displayName: a.display_name };
    if (typeof a.member === 'boolean') account.member = a.member;
    const f = a.factors as { passkeys?: unknown; totp?: unknown } | null | undefined;
    if (typeof f?.passkeys === 'number' && typeof f.totp === 'boolean') {
      account.factors = { passkeys: f.passkeys, totp: f.totp };
    }
    return account;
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
  if (typeof body.public_origin === 'string' && body.public_origin) status.publicOrigin = body.public_origin;
  const account = toAccount(body.account);
  if (status.authenticated && account) {
    const sf = body.second_factor as Record<string, unknown> | null | undefined;
    if (
      typeof sf?.required === 'boolean' &&
      typeof sf.enforced === 'boolean' &&
      typeof sf.logins_left === 'number' &&
      typeof sf.notice === 'boolean'
    ) {
      account.secondFactor = { required: sf.required, enforced: sf.enforced, loginsLeft: sf.logins_left, notice: sf.notice };
    }
    status.account = account;
  }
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

export function credentialJSON(cred: Credential | null): unknown {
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

/**
 * Signs in with a passkey the browser offers for this site. With remember
 * the session stays on this device (90 days from the last use).
 */
export async function signIn(signal?: AbortSignal, remember = false): Promise<Account | undefined> {
  const begin = await call<Begin<PublicKeyCredentialRequestOptionsJSON>>('POST', '/login/begin');
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(begin.options);
  const cred = await navigator.credentials.get({ publicKey, signal });
  const res = await call<{ account: unknown }>('POST', '/login/finish', {
    ceremony: begin.ceremony,
    credential: credentialJSON(cred),
    remember,
  });
  return toAccount(res.account);
}

export interface SessionInfo {
  id: string;
  /** Coarse label such as "Android · Chrome"; "" for an unknown device. */
  deviceName: string;
  /** The session stays signed in on its device. */
  remember: boolean;
  /** The session of this browser. */
  current: boolean;
  createdAt: string;
  lastSeenAt: string;
  /** When the session ends unless it is used before. */
  expiresAt: string;
}

/** GET /sessions: the valid sessions of the signed-in account, newest first. */
export async function listSessions(): Promise<SessionInfo[]> {
  const body = await call<{ sessions?: unknown }>('GET', '/sessions');
  if (!Array.isArray(body.sessions)) throw new ApiError(200, 'invalid_response');
  return body.sessions.flatMap((v: unknown) => {
    const s = v as Record<string, unknown> | null;
    if (
      typeof s?.id !== 'string' ||
      typeof s.created_at !== 'string' ||
      typeof s.last_seen_at !== 'string' ||
      typeof s.expires_at !== 'string'
    ) {
      return [];
    }
    return [
      {
        id: s.id,
        deviceName: typeof s.device_name === 'string' ? s.device_name : '',
        remember: s.remember === true,
        current: s.current === true,
        createdAt: s.created_at,
        lastSeenAt: s.last_seen_at,
        expiresAt: s.expires_at,
      },
    ];
  });
}

/** DELETE /sessions/{id}: signs one session of the account out. */
export async function revokeSession(id: string): Promise<void> {
  await call('DELETE', `/sessions/${encodeURIComponent(id)}`);
}

/** Ends this session. A session that is already gone counts as success. */
export async function signOut(everywhere = false): Promise<void> {
  try {
    await call('POST', everywhere ? '/logout-all' : '/logout');
  } catch (e) {
    if (!(e instanceof ApiError && e.status === 401)) throw e;
  }
}

export interface PasskeyInfo {
  /** base64url of the credential ID */
  id: string;
  name: string;
  createdAt: string;
  lastUsedAt?: string;
  synced: boolean;
}

/** GET /passkeys: the passkeys of the signed-in account, oldest first. */
export async function listPasskeys(): Promise<PasskeyInfo[]> {
  const body = await call<{ passkeys?: unknown }>('GET', '/passkeys');
  if (!Array.isArray(body.passkeys)) throw new ApiError(200, 'invalid_response');
  return body.passkeys.flatMap((v: unknown) => {
    const p = v as Record<string, unknown> | null;
    if (typeof p?.id !== 'string' || typeof p.name !== 'string' || typeof p.created_at !== 'string') return [];
    return [
      {
        id: p.id,
        name: p.name,
        createdAt: p.created_at,
        lastUsedAt: typeof p.last_used_at === 'string' ? p.last_used_at : undefined,
        synced: p.synced === true,
      },
    ];
  });
}

/** Registers another passkey for the signed-in account. */
export async function addPasskey(name: string, signal?: AbortSignal): Promise<void> {
  const begin = await call<Begin<PublicKeyCredentialCreationOptionsJSON>>('POST', '/passkeys/begin');
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(begin.options);
  const cred = await navigator.credentials.create({ publicKey, signal });
  await call('POST', '/passkeys/finish', { ceremony: begin.ceremony, credential: credentialJSON(cred), name });
}

export async function renamePasskey(id: string, name: string): Promise<void> {
  await call('PATCH', `/passkeys/${encodeURIComponent(id)}`, { name });
}

export async function removePasskey(id: string): Promise<void> {
  await call('DELETE', `/passkeys/${encodeURIComponent(id)}`);
}

export interface TOTPSetup {
  ceremony: string;
  /** base32 secret for typing it in by hand */
  secret: string;
  qr: { size: number; modules: string };
}

/** POST /totp/begin: a new secret with its QR code. */
export async function beginTOTP(): Promise<TOTPSetup> {
  const body = await call<Record<string, unknown>>('POST', '/totp/begin');
  const qr = body.qr as { size?: unknown; modules?: unknown } | undefined;
  if (
    typeof body.ceremony !== 'string' ||
    typeof body.secret !== 'string' ||
    typeof qr?.size !== 'number' ||
    typeof qr.modules !== 'string'
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  return { ceremony: body.ceremony, secret: body.secret, qr: { size: qr.size, modules: qr.modules } };
}

export async function finishTOTP(ceremony: string, code: string): Promise<void> {
  await call('POST', '/totp/finish', { ceremony, code });
}

export async function removeTOTP(): Promise<void> {
  await call('DELETE', '/totp');
}

export interface CLICode {
  code: string;
  /** RFC 3339 */
  expiresAt: string;
}

/**
 * POST /cli/code: a one-time code for `vos login`. Needs a fresh
 * confirmation; the core keeps only its hash, so it can be shown once.
 */
export async function createCLICode(): Promise<CLICode> {
  const body = await call<Record<string, unknown>>('POST', '/cli/code');
  if (typeof body.code !== 'string' || typeof body.expires_at !== 'string') {
    throw new ApiError(201, 'invalid_response');
  }
  return { code: body.code, expiresAt: body.expires_at };
}

/** Confirms the session with one of the account's passkeys. */
export async function confirmWithPasskey(signal?: AbortSignal): Promise<void> {
  const begin = await call<Begin<PublicKeyCredentialRequestOptionsJSON>>('POST', '/reauth/begin');
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(begin.options);
  const cred = await navigator.credentials.get({ publicKey, signal });
  await call('POST', '/reauth/finish', { ceremony: begin.ceremony, credential: credentialJSON(cred) });
}

/** Confirms the session with a code of the authenticator app. */
export async function confirmWithCode(code: string): Promise<void> {
  await call('POST', '/reauth/totp', { code });
}

/** Redeems a recovery link: creates a new passkey and signs in. */
export async function recover(token: string, name: string, signal?: AbortSignal): Promise<Account | undefined> {
  const begin = await call<Begin<PublicKeyCredentialCreationOptionsJSON>>('POST', '/recover/begin', { token });
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(begin.options);
  const cred = await navigator.credentials.create({ publicKey, signal });
  const res = await call<{ account: unknown }>('POST', '/recover/finish', {
    ceremony: begin.ceremony,
    credential: credentialJSON(cred),
    name,
  });
  return toAccount(res.account);
}

/**
 * Accepts an invitation: creates an account with a passkey for the member
 * the link belongs to and signs in.
 */
export async function acceptInvite(token: string, displayName: string, signal?: AbortSignal): Promise<Account | undefined> {
  const begin = await call<Begin<PublicKeyCredentialCreationOptionsJSON>>('POST', '/invite/begin', {
    token,
    display_name: displayName,
  });
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(begin.options);
  const cred = await navigator.credentials.create({ publicKey, signal });
  const res = await call<{ account: unknown }>('POST', '/invite/finish', {
    ceremony: begin.ceremony,
    credential: credentialJSON(cred),
  });
  return toAccount(res.account);
}

/** Whether e says the session may only set up a second factor. */
export function needsSecondFactor(e: unknown): boolean {
  return e instanceof ApiError && e.status === 403 && e.code === 'second_factor_required';
}

/** Whether e asks for a fresh confirmation before the action. */
export function needsReauth(e: unknown): boolean {
  return e instanceof ApiError && e.status === 403 && e.code === 'reauth_required';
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
  | 'codeInvalid'
  | 'codeUsed'
  | 'codeLocked'
  | 'lastPasskey'
  | 'tooManyPasskeys'
  | 'passkeyExists'
  | 'invalidLink'
  | 'inviteRightsChanged'
  | 'notFound'
  | 'externalFailed'
  | 'externalUnknown'
  | 'externalInUse'
  | 'externalExists'
  | 'providerUnavailable'
  | 'providerOff'
  | 'lastSignIn'
  | 'lastFactor'
  | 'secondFactorRequired'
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
      case 'totp_invalid':
        return 'codeInvalid';
      case 'totp_replay':
        return 'codeUsed';
      case 'totp_locked':
        return 'codeLocked';
      case 'last_passkey':
        return 'lastPasskey';
      case 'too_many_passkeys':
        return 'tooManyPasskeys';
      case 'passkey_exists':
        return 'passkeyExists';
      case 'invalid_token':
        return 'invalidLink';
      case 'invite_rights_changed':
        return 'inviteRightsChanged';
      case 'not_found':
        return 'notFound';
      case 'provider_off':
        return 'providerOff';
      case 'external_failed':
        return 'externalFailed';
      case 'external_unknown':
        return 'externalUnknown';
      case 'external_in_use':
        return 'externalInUse';
      case 'external_exists':
        return 'externalExists';
      case 'provider_unavailable':
        return 'providerUnavailable';
      case 'last_sign_in':
        return 'lastSignIn';
      case 'last_factor':
        return 'lastFactor';
      case 'second_factor_required':
        return 'secondFactorRequired';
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
      // The authenticator holds a passkey of this account already.
      case 'InvalidStateError':
        return 'passkeyExists';
    }
  }
  return 'unknown';
}
