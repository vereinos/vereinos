// Guests and helpers (docs/konzept-gastkonten.md): "My helpers" of a member
// (/api/v1/me/helpers), "My hosts" of a helper (/api/v1/me/hosts), the
// account itself (/api/v1/me) and the guest links (/api/v1/auth/guest-link).
// A guest link holds a token: it comes only from the fragment, lives only in
// memory and never goes into storage, logs or a URL of a request.
import { parseTopbar, type ModuleEntry } from '@vereinos/topbar/data';
import { apiCall } from './api';
import { ApiError, call } from './auth';

export const HELPERS_PATH = '/konto/helfer';
export const GUEST_PATH = '/gast';
export const GUEST_START_PATH = '/gast/start';
export const GUEST_ACCESS_PATH = '/gast/zugang';
export const GUEST_SIGN_OUT_PATH = '/gast/abmelden';

export const RIGHT_GUESTS_INVITE = 'core.guests.invite';

const ME = '/api/v1/me';
const HELPERS = '/api/v1/me/helpers';
const HOSTS = '/api/v1/me/hosts';
const TOPBAR = '/api/v1/topbar';

/** Whether pathname is one of the pages of a guest (/gast and below). */
export function isGuestPath(pathname: string): boolean {
  return pathname === GUEST_PATH || pathname.startsWith(`${GUEST_PATH}/`);
}

const isString = (v: unknown): v is string => typeof v === 'string';
const invalid = (): never => {
  throw new ApiError(200, 'invalid_response');
};

export interface Me {
  id: string;
  displayName: string;
  kind: 'regular' | 'guest';
  member: boolean;
  language: string | null;
}

function toMe(v: unknown): Me {
  const m = (v ?? {}) as Record<string, unknown>;
  if (!isString(m.id) || !isString(m.display_name) || (m.kind !== 'regular' && m.kind !== 'guest')) invalid();
  const me = m as { id: string; display_name: string; kind: Me['kind'] };
  return {
    id: me.id,
    displayName: me.display_name,
    kind: me.kind,
    member: m.member === true,
    language: isString(m.language) ? m.language : null,
  };
}

/** GET /me: the signed-in account, guests included; 401 without a session. */
export async function fetchMe(signal?: AbortSignal): Promise<Me> {
  return toMe(await apiCall('GET', ME, undefined, signal));
}

/** PATCH /me: a new display name (1–64 characters, checked by the core). */
export async function saveDisplayName(name: string): Promise<Me> {
  return toMe(await apiCall('PATCH', ME, { display_name: name }));
}

export interface Device {
  /** Coarse label such as "Android · Chrome"; "" when unknown. */
  name: string;
  since: string;
}

export interface Helper {
  id: string;
  name: string;
  /** The host's own note, from the label of the invitation. */
  note: string;
  kind: 'guest' | 'regular';
  since: string;
  /** For guests only. */
  devices: Device[];
  passkey: boolean;
  /** The signed-in member is the guest's primary host (sends new links). */
  primary: boolean;
  primaryHost: string;
  /** Expiry of an open sign-in link, if any. */
  linkExpiresAt: string | null;
}

export interface HelperInvite {
  id: string;
  label: string;
  expiresAt: string;
}

export interface HelperList {
  helpers: Helper[];
  invites: HelperInvite[];
}

function toHelper(v: unknown): Helper {
  const h = (v ?? {}) as Record<string, unknown>;
  if (!isString(h.id) || !isString(h.name) || !isString(h.since) || (h.kind !== 'guest' && h.kind !== 'regular')) invalid();
  const expires = (h.link as { expires_at?: unknown } | undefined)?.expires_at;
  const devices = Array.isArray(h.devices) ? h.devices : [];
  return {
    id: h.id as string,
    name: h.name as string,
    note: isString(h.note) ? h.note : '',
    kind: h.kind as Helper['kind'],
    since: h.since as string,
    devices: devices.flatMap((d: unknown) => {
      const x = (d ?? {}) as Record<string, unknown>;
      return isString(x.since) ? [{ name: isString(x.name) ? x.name : '', since: x.since }] : [];
    }),
    passkey: h.passkey === true,
    primary: h.primary === true,
    primaryHost: isString(h.primary_host) ? h.primary_host : '',
    linkExpiresAt: isString(expires) ? expires : null,
  };
}

function toHelperInvite(v: unknown): HelperInvite {
  const i = (v ?? {}) as Record<string, unknown>;
  if (!isString(i.id) || !isString(i.expires_at)) invalid();
  return { id: i.id as string, label: isString(i.label) ? i.label : '', expiresAt: i.expires_at as string };
}

/** GET /me/helpers: the helpers of the signed-in member and its open invitations. */
export async function listHelpers(signal?: AbortSignal): Promise<HelperList> {
  const body = (await apiCall('GET', HELPERS, undefined, signal)) as Record<string, unknown>;
  if (!Array.isArray(body.helpers) || !Array.isArray(body.invites)) invalid();
  return { helpers: (body.helpers as unknown[]).map(toHelper), invites: (body.invites as unknown[]).map(toHelperInvite) };
}

/** A new guest link; link and QR code are shown only this once. */
export interface IssuedLink {
  id: string;
  label: string;
  expiresAt: string;
  link: string;
  qr: { size: number; modules: string };
}

function toIssued(v: unknown): IssuedLink {
  const b = (v ?? {}) as Record<string, unknown>;
  const qr = b.qr as { size?: unknown; modules?: unknown } | undefined;
  if (!isString(b.id) || !isString(b.expires_at) || !isString(b.link) || typeof qr?.size !== 'number' || !isString(qr.modules)) {
    invalid();
  }
  return {
    id: b.id as string,
    label: isString(b.label) ? b.label : '',
    expiresAt: b.expires_at as string,
    link: b.link as string,
    qr: { size: qr!.size as number, modules: qr!.modules as string },
  };
}

/**
 * POST /me/helpers/invites: an invitation for a new helper, valid 7 days.
 * Needs a fresh confirmation (403 reauth_required, see useReauth).
 */
export async function createHelperInvite(label: string): Promise<IssuedLink> {
  return toIssued(await apiCall('POST', `${HELPERS}/invites`, label ? { label } : {}));
}

export async function revokeHelperInvite(id: string): Promise<void> {
  await apiCall('DELETE', `${HELPERS}/invites/${encodeURIComponent(id)}`);
}

/**
 * POST /me/helpers/{id}/link: a new sign-in link for a guest, valid 24
 * hours; only the primary host. Needs a fresh confirmation.
 */
export async function createSignInLink(helperId: string): Promise<IssuedLink> {
  return toIssued(await apiCall('POST', `${HELPERS}/${encodeURIComponent(helperId)}/link`, {}));
}

/** Signs the guest out everywhere and deletes its passkeys; the relation stays. */
export async function resetHelper(helperId: string): Promise<void> {
  await apiCall('POST', `${HELPERS}/${encodeURIComponent(helperId)}/reset`, {});
}

/** Ends the relation ("Zugang beenden"). */
export async function removeHelper(helperId: string): Promise<void> {
  await apiCall('DELETE', `${HELPERS}/${encodeURIComponent(helperId)}`);
}

export interface Host {
  id: string;
  name: string;
  since: string;
}

function toHost(v: unknown): Host {
  const h = (v ?? {}) as Record<string, unknown>;
  if (!isString(h.id) || !isString(h.name) || !isString(h.since)) invalid();
  return { id: h.id as string, name: h.name as string, since: h.since as string };
}

/** GET /me/hosts: the hosts of the signed-in account, oldest relation first. */
export async function listHosts(signal?: AbortSignal): Promise<Host[]> {
  const body = (await apiCall('GET', HOSTS, undefined, signal)) as Record<string, unknown>;
  if (!Array.isArray(body.hosts)) invalid();
  return (body.hosts as unknown[]).map(toHost).sort((a, b) => a.since.localeCompare(b.since));
}

/**
 * POST /me/hosts: accepts an invitation with the signed-in account. An
 * account with a factor needs a fresh confirmation (403 reauth_required).
 */
export async function acceptAsSignedIn(token: string): Promise<Host> {
  return toHost(await apiCall('POST', HOSTS, { token }));
}

/** DELETE /me/hosts/{id}: leaves a host; leaving the last one locks a guest. */
export async function leaveHost(id: string): Promise<void> {
  await apiCall('DELETE', `${HOSTS}/${encodeURIComponent(id)}`);
}

export interface GuestLinkInfo {
  kind: 'invite' | 'signin';
  club: string;
  host: string;
  /** The guest's name, for a sign-in link. */
  guest: string;
  /** The page runs in the built-in browser of a messenger. */
  inApp: boolean;
}

/** POST guest-link/peek: what the link is, without using it up. */
export async function peekGuestLink(token: string): Promise<GuestLinkInfo> {
  const b = await call<Record<string, unknown>>('POST', '/guest-link/peek', { token });
  if ((b.kind !== 'invite' && b.kind !== 'signin') || !isString(b.club) || !isString(b.host)) invalid();
  return {
    kind: b.kind as GuestLinkInfo['kind'],
    club: b.club as string,
    host: b.host as string,
    guest: isString(b.guest) ? b.guest : '',
    inApp: b.in_app === true,
  };
}

/**
 * POST guest-link/accept: redeems the link and signs in on this device; an
 * invitation needs the display name.
 */
export async function acceptGuestLink(token: string, displayName?: string): Promise<void> {
  await call('POST', '/guest-link/accept', displayName === undefined ? { token } : { token, display_name: displayName });
}

/** The i18n key of an error of the guest APIs, under guests.error. */
export function guestErrorKey(err: unknown): string {
  if (err instanceof ApiError) {
    switch (err.code) {
      case 'invalid_token':
      case 'guests_disabled':
      case 'no_member':
      case 'member_leaving':
      case 'limit':
      case 'not_primary':
      case 'self':
      case 'exists':
      case 'not_found':
        return `guests.error.${err.code}`;
      case 'too_many_requests':
        return 'guests.error.rateLimited';
      case 'network':
        return 'guests.error.network';
    }
    if (err.status === 429) return 'guests.error.rateLimited';
    if (err.status === 403) return 'guests.error.forbidden';
  }
  return 'guests.error.unknown';
}

/**
 * What the person chose in an assistant ("later" reminds, "notNow" does
 * not), kept in this browser per account. Holds only the account id and
 * the choice.
 */
export type WizardChoice = 'later' | 'notNow';

export const INVITE_WIZARD_KEY = 'vereinos.helperInvite';
export const PASSKEY_WIZARD_KEY = 'vereinos.guestPasskey';

function storage(): Storage | undefined {
  try {
    return window.localStorage;
  } catch {
    return undefined; // blocked, e.g. by privacy settings
  }
}

export function loadChoice(key: string, account: string): WizardChoice | null {
  try {
    const v = JSON.parse(storage()?.getItem(key) ?? 'null') as { account?: unknown; choice?: unknown } | null;
    if (v?.account === account && (v.choice === 'later' || v.choice === 'notNow')) return v.choice;
  } catch {
    // unreadable: as if nothing was chosen
  }
  return null;
}

export function saveChoice(key: string, account: string, choice: WizardChoice | null): void {
  try {
    if (choice === null) storage()?.removeItem(key);
    else storage()?.setItem(key, JSON.stringify({ account, choice }));
  } catch {
    // full or blocked: the assistant simply comes again
  }
}

/**
 * GET /api/v1/topbar: the modules where the guest has an effective guest
 * right, the only source of the addresses a guest is sent to. parseTopbar
 * keeps only absolute http(s) URLs.
 */
export async function listGuestApps(signal?: AbortSignal): Promise<ModuleEntry[]> {
  const data = parseTopbar(await apiCall('GET', TOPBAR, undefined, signal));
  if (!data) invalid();
  return data!.modules;
}

/**
 * The module the guest chose last, kept only in this browser per account
 * (like saveChoice); the core stores nothing about it.
 */
export const GUEST_APP_KEY = 'vereinos.guestApp';

export function loadLastApp(account: string): string | null {
  try {
    const v = JSON.parse(storage()?.getItem(GUEST_APP_KEY) ?? 'null') as { account?: unknown; app?: unknown } | null;
    if (v?.account === account && typeof v.app === 'string') return v.app;
  } catch {
    // unreadable: as if nothing was chosen
  }
  return null;
}

export function saveLastApp(account: string, app: string): void {
  try {
    storage()?.setItem(GUEST_APP_KEY, JSON.stringify({ account, app }));
  } catch {
    // full or blocked: the guest chooses again next time
  }
}

/**
 * Where the waiting page sends a guest: the only module, else the one
 * chosen last if it is still in the list; undefined lets the guest choose
 * (or wait, without modules).
 */
export function pickGuestApp(apps: ModuleEntry[], last: string | null): ModuleEntry | undefined {
  if (apps.length === 1) return apps[0];
  return apps.find((a) => a.id === last);
}
