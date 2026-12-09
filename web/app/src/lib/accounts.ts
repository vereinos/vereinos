// Account administration of the core (/api/v1/accounts): accounts, locking,
// unlocking and deleting them, invitations and notices. An invitation link
// holds a token; it lives only in memory and in the dialog that shows it once.
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/accounts';

export const ACCOUNTS_PATH = `${ADMIN_PATH}/konten`;

/** The access report of an account (pages/account-data.tsx). */
export function accountDataPath(accountId: string): string {
  return `${ACCOUNTS_PATH}/${encodeURIComponent(accountId)}/auskunft`;
}

/**
 * What the page of the accounts hands the access report as router state,
 * so it names the account without loading the list again. It stays out of
 * the URL; after a reload the page names no one.
 */
export interface AccountDataState {
  name: string;
  kind: 'regular' | 'guest';
}

export function accountDataState(a: Pick<AdminAccount, 'displayName' | 'kind'>): AccountDataState {
  return { name: a.displayName, kind: a.kind };
}

/** The state of accountDataState, or undefined for anything else. */
export function toAccountDataState(state: unknown): AccountDataState | undefined {
  const s = state as Partial<AccountDataState> | null | undefined;
  if (typeof s?.name !== 'string' || s.name === '' || (s.kind !== 'regular' && s.kind !== 'guest')) return undefined;
  return { name: s.name, kind: s.kind };
}

export interface AdminAccount {
  id: string;
  displayName: string;
  /** RFC 3339 */
  createdAt: string;
  /** The member the account belongs to; null for the first account. */
  memberId: string | null;
  status: 'active' | 'disabled';
  /** RFC 3339; null while active. */
  disabledAt: string | null;
  /** Who locked it: the administration, or the core when the member left. */
  disabledReason: 'admin' | 'member_left' | null;
  /** Role ids taken on locking, offered again on unlocking; [] while active. */
  lockedRoles: string[];
  /**
   * Leaving date of the member (YYYY-MM-DD), ahead or past; null without a
   * member or date. While it is set, the account gets no new role.
   */
  memberLeftOn: string | null;
  /** A guest (docs/konzept-gastkonten.md); "regular" for a core without guests. */
  kind: 'regular' | 'guest';
  /** Number of hosts of a guest; null for other accounts. */
  hostCount: number | null;
}

export interface Invite {
  id: string;
  memberId: string;
  /** RFC 3339 */
  createdAt: string;
  /** RFC 3339 */
  expiresAt: string;
  /** Roles the new account gets on redemption; [] from an older core. */
  roles: InviteRole[];
}

/** A role an invitation gives: club-wide, or with department for that department and its sub-departments. */
export interface InviteRole {
  role: string;
  department?: string;
}

/** The most roles one invitation gives (auth.MaxInviteRoles). */
export const MAX_INVITE_ROLES = 10;

/** A new invitation; link and QR code are shown only this once. */
export interface IssuedInvite extends Invite {
  link: string;
  qr: { size: number; modules: string };
  /**
   * The result of sending it by mail, only if asked for: queued (the core
   * sends it in the background, see inviteMailResult), no_address,
   * not_configured, password_missing, rate_limited; a core from before
   * K5-ii-c also sent or a code of a failed delivery (SEND_ERRORS in
   * lib/mail).
   */
  mail?: string;
  /** With mail rate_limited: seconds until the next mail may go. */
  retryAfter?: number;
}

/** Whether an invitation can go by mail; never the address itself. */
export interface InviteMailStatus {
  available: boolean;
  reason: 'not_configured' | 'password_missing' | 'no_address' | null;
  /** A department leader set the address last; false from an older core. */
  addressFromScope: boolean;
}

const isString = (v: unknown): v is string => typeof v === 'string';
const isStatus = (v: unknown): v is AdminAccount['status'] => v === 'active' || v === 'disabled';
const isReason = (v: unknown): v is AdminAccount['disabledReason'] => v === null || v === 'admin' || v === 'member_left';
const isDate = (v: unknown): v is string => typeof v === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v);

function toAccount(v: unknown): AdminAccount {
  const a = (v ?? {}) as Record<string, unknown>;
  if (
    !isString(a.id) ||
    !isString(a.display_name) ||
    !isString(a.created_at) ||
    !(a.member_id === null || isString(a.member_id)) ||
    !isStatus(a.status) ||
    !(a.disabled_at === null || isString(a.disabled_at)) ||
    !isReason(a.disabled_reason) ||
    !Array.isArray(a.locked_roles) ||
    !a.locked_roles.every(isString) ||
    // A core from before member_left_on sends none.
    !(a.member_left_on === undefined || a.member_left_on === null || isDate(a.member_left_on))
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  return {
    id: a.id,
    displayName: a.display_name,
    createdAt: a.created_at,
    memberId: a.member_id,
    status: a.status,
    disabledAt: a.disabled_at,
    disabledReason: a.disabled_reason,
    lockedRoles: a.locked_roles,
    memberLeftOn: a.member_left_on ?? null,
    kind: a.kind === 'guest' ? 'guest' : 'regular',
    hostCount: typeof a.host_count === 'number' ? a.host_count : null,
  };
}

function toInviteRole(v: unknown): InviteRole {
  const r = (v ?? {}) as Record<string, unknown>;
  if (!isString(r.role) || !(r.department === undefined || isString(r.department))) throw new ApiError(200, 'invalid_response');
  return r.department ? { role: r.role, department: r.department } : { role: r.role };
}

function toInvite(v: unknown): Invite {
  const i = (v ?? {}) as Record<string, unknown>;
  if (!isString(i.id) || !isString(i.member_id) || !isString(i.created_at) || !isString(i.expires_at) || !(i.roles === undefined || Array.isArray(i.roles))) {
    throw new ApiError(200, 'invalid_response');
  }
  return {
    id: i.id,
    memberId: i.member_id,
    createdAt: i.created_at,
    expiresAt: i.expires_at,
    roles: Array.isArray(i.roles) ? i.roles.map(toInviteRole) : [],
  };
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
 * With roles the new account gets them on redemption; that needs
 * core.roles.write and the right to give each role (403 otherwise).
 */
export async function createInvite(memberId: string, mail?: { lang: string }, roles?: readonly InviteRole[]): Promise<IssuedInvite> {
  const req: Record<string, unknown> = mail ? { member_id: memberId, send_mail: true, lang: mail.lang } : { member_id: memberId };
  if (roles && roles.length > 0) req.roles = roles;
  const body = (await apiCall('POST', `${BASE}/invites`, req)) as Record<string, unknown>;
  const invite = toInvite(body);
  const qr = body.qr as { size?: unknown; modules?: unknown } | undefined;
  if (!isString(body.link) || typeof qr?.size !== 'number' || !isString(qr.modules) || !(body.mail === undefined || isString(body.mail))) {
    throw new ApiError(200, 'invalid_response');
  }
  const issued: IssuedInvite = { ...invite, link: body.link, qr: { size: qr.size, modules: qr.modules } };
  if (isString(body.mail)) issued.mail = body.mail;
  const retry = ((body.fields ?? {}) as Record<string, unknown>).retry_after;
  if (typeof retry === 'number' && retry > 0) issued.retryAfter = retry;
  return issued;
}

/**
 * Whether an invitation of the member can go by mail (core.accounts.invite).
 * Without a member only whether the club's mailbox is ready: for a person
 * not created yet, whose address the assistant asks for itself.
 */
export async function inviteMailStatus(memberId: string | null, signal?: AbortSignal): Promise<InviteMailStatus> {
  const query = memberId ? `?member_id=${encodeURIComponent(memberId)}` : '';
  const body = (await apiCall('GET', `${BASE}/invites/mail${query}`, undefined, signal)) as Record<string, unknown>;
  const reason = body.reason;
  if (typeof body.available !== 'boolean' || !(reason === null || reason === 'not_configured' || reason === 'password_missing' || reason === 'no_address')) {
    throw new ApiError(200, 'invalid_response');
  }
  return { available: body.available, reason, addressFromScope: body.address_from_scope === true };
}

/**
 * Where the mail of an invitation is: queued, retrying (with retryAt),
 * sent, revoked, interrupted, a code of a failed delivery, or unknown
 * after a restart of the core. The core keeps it 24 hours after the end.
 */
export interface InviteMailResult {
  status: string;
  /** RFC 3339, with retrying only. */
  retryAt: string | null;
}

/** The state of the mail of invitation id (core.accounts.invite); 404 for an unknown invitation. */
export async function inviteMailResult(id: string, signal?: AbortSignal): Promise<InviteMailResult> {
  const body = (await apiCall('GET', `${BASE}/invites/${encodeURIComponent(id)}/mail`, undefined, signal)) as Record<string, unknown>;
  if (!isString(body.status) || !(body.retry_at === undefined || body.retry_at === null || isString(body.retry_at))) {
    throw new ApiError(200, 'invalid_response');
  }
  return { status: body.status, retryAt: body.retry_at ?? null };
}

export async function revokeInvite(id: string): Promise<void> {
  await apiCall('DELETE', `${BASE}/invites/${encodeURIComponent(id)}`);
}

const accountPath = (id: string) => `${BASE}/${encodeURIComponent(id)}`;

/**
 * Locks the account: the core takes and remembers its roles and ends its
 * sessions. Needs a fresh confirmation (403 reauth_required, see useReauth).
 */
export async function lockAccount(id: string): Promise<AdminAccount> {
  return toAccount(await apiCall('POST', `${accountPath(id)}/lock`));
}

/** Unlocks the account and gives back those remembered roles listed in restoreRoles. */
export async function unlockAccount(id: string, restoreRoles: readonly string[]): Promise<AdminAccount> {
  return toAccount(await apiCall('POST', `${accountPath(id)}/unlock`, { restore_roles: [...restoreRoles] }));
}

/** Deletes the account for good, with its passkeys, authenticator app, sessions and roles. */
export async function deleteAccount(id: string): Promise<void> {
  await apiCall('DELETE', accountPath(id));
}

/**
 * A condition the administration has to act on. last_admin_left: no
 * account is an effective administrator, but an active account with the
 * role admin belongs to a member with a leaving date (member_left) or who
 * was erased (member_erased). It goes away by itself once the leaving is
 * undone or another account has admin.
 */
export interface Notice {
  id: 'last_admin_left';
  accountId: string;
  reason: 'member_left' | 'member_erased';
}

function toNotice(v: unknown): Notice {
  const n = (v ?? {}) as Record<string, unknown>;
  if (
    n.id !== 'last_admin_left' ||
    !isString(n.account_id) ||
    !(n.reason === 'member_left' || n.reason === 'member_erased')
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  return { id: n.id, accountId: n.account_id, reason: n.reason };
}

/** Current notices for the administration; needs core.accounts.read. */
export async function listNotices(signal?: AbortSignal): Promise<Notice[]> {
  const body = (await apiCall('GET', `${BASE}/notices`, undefined, signal)) as { notices?: unknown };
  if (!Array.isArray(body.notices)) throw new ApiError(200, 'invalid_response');
  return body.notices.map(toNotice);
}
