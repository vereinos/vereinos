// Account administration of the core (/api/v1/accounts): accounts and
// invitations. An invitation link holds a token; it lives only in memory
// and in the dialog that shows it once.
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/accounts';

export const ACCOUNTS_PATH = '/konten';

export interface AdminAccount {
  id: string;
  displayName: string;
  /** RFC 3339 */
  createdAt: string;
  /** The member the account belongs to; null for the first account. */
  memberId: string | null;
}

export interface Invite {
  id: string;
  memberId: string;
  /** RFC 3339 */
  createdAt: string;
  /** RFC 3339 */
  expiresAt: string;
}

/** A new invitation; link and QR code are shown only this once. */
export interface IssuedInvite extends Invite {
  link: string;
  qr: { size: number; modules: string };
}

const isString = (v: unknown): v is string => typeof v === 'string';

function toAccount(v: unknown): AdminAccount {
  const a = (v ?? {}) as Record<string, unknown>;
  if (
    !isString(a.id) ||
    !isString(a.display_name) ||
    !isString(a.created_at) ||
    !(a.member_id === null || isString(a.member_id))
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  return { id: a.id, displayName: a.display_name, createdAt: a.created_at, memberId: a.member_id };
}

function toInvite(v: unknown): Invite {
  const i = (v ?? {}) as Record<string, unknown>;
  if (!isString(i.id) || !isString(i.member_id) || !isString(i.created_at) || !isString(i.expires_at)) {
    throw new ApiError(200, 'invalid_response');
  }
  return { id: i.id, memberId: i.member_id, createdAt: i.created_at, expiresAt: i.expires_at };
}

/** All accounts, oldest first. */
export async function listAccounts(signal?: AbortSignal): Promise<AdminAccount[]> {
  const body = (await apiCall('GET', BASE, undefined, signal)) as { accounts?: unknown };
  if (!Array.isArray(body.accounts)) throw new ApiError(200, 'invalid_response');
  return body.accounts.map(toAccount);
}

/** Invitations that are still valid, oldest first. */
export async function listInvites(signal?: AbortSignal): Promise<Invite[]> {
  const body = (await apiCall('GET', `${BASE}/invites`, undefined, signal)) as { invites?: unknown };
  if (!Array.isArray(body.invites)) throw new ApiError(200, 'invalid_response');
  return body.invites.map(toInvite);
}

/**
 * Creates an invitation for a member; an open one of the same member stops
 * working. Needs a fresh confirmation (403 reauth_required, see useReauth).
 */
export async function createInvite(memberId: string): Promise<IssuedInvite> {
  const body = (await apiCall('POST', `${BASE}/invites`, { member_id: memberId })) as Record<string, unknown>;
  const invite = toInvite(body);
  const qr = body.qr as { size?: unknown; modules?: unknown } | undefined;
  if (!isString(body.link) || typeof qr?.size !== 'number' || !isString(qr.modules)) {
    throw new ApiError(200, 'invalid_response');
  }
  return { ...invite, link: body.link, qr: { size: qr.size, modules: qr.modules } };
}

export async function revokeInvite(id: string): Promise<void> {
  await apiCall('DELETE', `${BASE}/invites/${encodeURIComponent(id)}`);
}
