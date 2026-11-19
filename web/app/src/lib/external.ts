// Sign-in with an external OpenID Connect provider (/api/v1/auth/external)
// and the second step that follows it for accounts with an own factor.
import { ApiError, call, credentialJSON } from './auth';
import { goTo } from './reload';

export interface Provider {
  id: string;
  name: string;
}

export type ExternalPurpose = 'login' | 'invite' | 'link';

/** GET /external/providers: the enabled providers, by name. Needs no session. */
export async function listProviders(): Promise<Provider[]> {
  const body = await call<unknown>('GET', '/external/providers');
  if (!Array.isArray(body)) throw new ApiError(200, 'invalid_response');
  return body.flatMap((v: unknown) => {
    const p = v as Record<string, unknown> | null;
    return typeof p?.id === 'string' && typeof p.name === 'string' ? [{ id: p.id, name: p.name }] : [];
  });
}

/**
 * Whether url may be followed: only http(s), so an odd answer can never run
 * script. It comes from the core's own answer, never from the address.
 */
function safeURL(url: unknown): url is string {
  if (typeof url !== 'string' || url === '') return false;
  try {
    const parsed = new URL(url, window.location.origin);
    return parsed.protocol === 'https:' || parsed.protocol === 'http:';
  } catch {
    return false;
  }
}

/**
 * POST /external/begin, then leaves for the provider. A provider that is
 * unknown or switched off (404) throws ApiError with code provider_off.
 */
export async function beginExternal({
  provider,
  purpose,
  inviteToken,
  displayName,
}: {
  provider: string;
  purpose: ExternalPurpose;
  inviteToken?: string;
  displayName?: string;
}): Promise<void> {
  const body: Record<string, string> = { provider, purpose };
  if (inviteToken !== undefined) body.invite_token = inviteToken;
  if (displayName !== undefined) body.display_name = displayName;
  let res: { url?: unknown };
  try {
    res = await call<{ url?: unknown }>('POST', '/external/begin', body);
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) throw new ApiError(404, 'provider_off');
    throw e;
  }
  if (!safeURL(res.url)) throw new ApiError(200, 'invalid_response');
  goTo(res.url);
}

export interface SecondStep {
  ceremony: string;
  /** Options for one of the account's passkeys; null without passkeys. */
  options: PublicKeyCredentialRequestOptionsJSON | null;
  /** Whether a code of the authenticator app works. */
  totp: boolean;
}

/** POST /external/second/begin: what the second step after the provider offers. */
export async function secondBegin(ceremony: string): Promise<SecondStep> {
  const body = await call<Record<string, unknown>>('POST', '/external/second/begin', { ceremony });
  if (typeof body.ceremony !== 'string' || typeof body.totp !== 'boolean') {
    throw new ApiError(200, 'invalid_response');
  }
  const options =
    typeof body.options === 'object' && body.options !== null
      ? (body.options as PublicKeyCredentialRequestOptionsJSON)
      : null;
  return { ceremony: body.ceremony, options, totp: body.totp };
}

/** Finishes the second step with one of the account's passkeys and signs in. */
export async function secondFinishPasskey(
  ceremony: string,
  options: PublicKeyCredentialRequestOptionsJSON,
  signal?: AbortSignal,
): Promise<void> {
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options);
  const cred = await navigator.credentials.get({ publicKey, signal });
  await call('POST', '/external/second/finish', { ceremony, credential: credentialJSON(cred) });
}

/** Finishes the second step with a code of the authenticator app and signs in. */
export async function secondFinishCode(ceremony: string, code: string): Promise<void> {
  await call('POST', '/external/second/finish', { ceremony, code });
}

export interface Identity {
  /** ID of the provider */
  provider: string;
  /** Name of the provider */
  name: string;
  createdAt: string;
  lastUsedAt?: string;
}

/** GET /external/identities: the providers the signed-in account is linked with. */
export async function listIdentities(): Promise<Identity[]> {
  const body = await call<{ identities?: unknown }>('GET', '/external/identities');
  if (!Array.isArray(body.identities)) throw new ApiError(200, 'invalid_response');
  return body.identities.flatMap((v: unknown) => {
    const i = v as Record<string, unknown> | null;
    if (typeof i?.provider !== 'string' || typeof i.name !== 'string' || typeof i.created_at !== 'string') return [];
    return [
      {
        provider: i.provider,
        name: i.name,
        createdAt: i.created_at,
        lastUsedAt: typeof i.last_used_at === 'string' ? i.last_used_at : undefined,
      },
    ];
  });
}

/** DELETE /external/identities/{provider}: needs a fresh confirmation. */
export async function unlinkIdentity(provider: string): Promise<void> {
  await call('DELETE', `/external/identities/${encodeURIComponent(provider)}`);
}

/** Codes the core puts into ?fehler= after the provider; anything else is shown as "general". */
const CALLBACK_ERRORS = {
  external_failed: 'externalFailed',
  external_unknown: 'externalUnknown',
  external_in_use: 'externalInUse',
  external_exists: 'externalExists',
  invalid_token: 'invalidToken',
  invite_rights_changed: 'inviteRightsChanged',
} as const;

export type CallbackError = (typeof CALLBACK_ERRORS)[keyof typeof CALLBACK_ERRORS] | 'general';

/** The i18n key part for ?fehler=code: only from the fixed list above. */
export function callbackError(code: string): CallbackError {
  return Object.hasOwn(CALLBACK_ERRORS, code) ? CALLBACK_ERRORS[code as keyof typeof CALLBACK_ERRORS] : 'general';
}
