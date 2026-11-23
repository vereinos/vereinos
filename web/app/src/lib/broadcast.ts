// Club mail to a department or a group (/api/v1/mail/broadcasts,
// docs/e-mail.md "Rundmail"). Needs core.mail.broadcast, for a group
// club-wide; sending needs a freshly confirmed session. The core sends one
// mail per member and never returns addresses, names or contents.
import { ADMIN_PATH } from './admin';
import { apiCall, apiGetOrNull } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/mail/broadcasts';
const UNSUBSCRIBE = '/api/v1/mail/unsubscribe';

export const BROADCAST_PATH = `${ADMIN_PATH}/rundmail`;
/** The page of the link in every club mail; reachable without signing in. */
export const UNSUBSCRIBE_PATH = '/abmelden';

export const RIGHT_MAIL_BROADCAST = 'core.mail.broadcast';
export const RIGHT_MAIL_MANDATORY = 'core.mail.mandatory';

/** Limits of the core (broadcast.MaxSubjectLen, MaxTextLen). */
export const MAX_SUBJECT = 200;
export const MAX_TEXT = 20_000;
/** broadcast.MaxBasisLen: the basis of a mandatory notice ("§ 9 Abteilungsordnung"). */
export const MAX_BASIS = 120;

/** 'club' (all active members) only for a mandatory notice, with id "". */
export type TargetKind = 'department' | 'group' | 'club';
export interface Target {
  kind: TargetKind;
  id: string;
}
export interface TargetOption {
  id: string;
  /** For a department its path from the top, "Fußball / Jugend". */
  name: string;
  /** Departments only: whether this account may send a mandatory notice to it. */
  mandatory?: boolean;
}
export type MailboxState = 'ready' | 'not_configured' | 'password_missing';
/**
 * Where this account may send a mandatory notice: 'club' with
 * core.mail.broadcast club-wide (any target, "All members" too),
 * 'departments' with core.mail.mandatory as well (only departments with
 * mandatory: true, with a basis), else 'none'.
 */
export type MandatoryReach = 'club' | 'departments' | 'none';
export interface Targets {
  departments: TargetOption[];
  /** Only with the right club-wide. */
  groups: TargetOption[];
  mailbox: MailboxState;
  mandatory: MandatoryReach;
}
export interface Preview {
  recipients: number;
  noAddress: number;
  objected: number;
}
export const RUN_STATUSES = ['queued', 'sending', 'done', 'cancelled', 'aborted'] as const;
export type RunStatus = (typeof RUN_STATUSES)[number];
export interface Run {
  id: string;
  target: Target;
  /** "" once the target was deleted. */
  targetName: string;
  status: RunStatus;
  recipients: number;
  sent: number;
  failed: number;
  skippedObjection: number;
  skippedNoAddress: number;
  createdAt: string;
  finishedAt: string | null;
  /** A mandatory notice under the statutes; false from an older core. */
  mandatory: boolean;
  /** RFC 3339: the earliest time a member waits after a temporary failure; null when nobody waits. */
  retryAt: string | null;
  /** RFC 3339: since when the open run is paused; null when it is not (or from an older core). */
  pausedAt: string | null;
}

const isString = (v: unknown): v is string => typeof v === 'string';
const isNumber = (v: unknown): v is number => typeof v === 'number';
const bad = () => new ApiError(200, 'invalid_response');

function toOptions(v: unknown): TargetOption[] {
  if (!Array.isArray(v)) throw bad();
  return v.map((o) => {
    const r = (o ?? {}) as Record<string, unknown>;
    if (!isString(r.id) || !isString(r.name) || !(r.mandatory === undefined || typeof r.mandatory === 'boolean')) throw bad();
    return r.mandatory === undefined ? { id: r.id, name: r.name } : { id: r.id, name: r.name, mandatory: r.mandatory };
  });
}

export async function getTargets(signal?: AbortSignal): Promise<Targets> {
  const b = ((await apiCall('GET', `${BASE}/targets`, undefined, signal)) ?? {}) as Record<string, unknown>;
  const mailbox = b.mailbox;
  if (mailbox !== 'ready' && mailbox !== 'not_configured' && mailbox !== 'password_missing') throw bad();
  const mandatory = b.mandatory ?? 'none';
  if (mandatory !== 'club' && mandatory !== 'departments' && mandatory !== 'none') throw bad();
  return { departments: toOptions(b.departments), groups: toOptions(b.groups), mailbox, mandatory };
}

export async function previewBroadcast(target: Target, mandatory = false): Promise<Preview> {
  const req = mandatory ? { target, mandatory: true } : { target };
  const b = ((await apiCall('POST', `${BASE}/preview`, req)) ?? {}) as Record<string, unknown>;
  if (!isNumber(b.recipients) || !isNumber(b.no_address) || !isNumber(b.objected)) throw bad();
  return { recipients: b.recipients, noAddress: b.no_address, objected: b.objected };
}

/**
 * Queues the run; 403 reauth_required without a fresh session. A mandatory
 * notice also reaches members who objected; it needs the right club-wide,
 * or core.mail.mandatory for the department and a basis (400 fields.basis).
 */
export async function sendBroadcast(input: {
  target: Target;
  subject: string;
  text: string;
  lang: 'de' | 'en';
  mandatory?: boolean;
  basis?: string;
}): Promise<string> {
  const { mandatory, basis, ...rest } = input;
  const body = mandatory ? { ...rest, mandatory: true, ...(basis?.trim() ? { basis: basis.trim() } : {}) } : rest;
  const b = ((await apiCall('POST', BASE, body)) ?? {}) as Record<string, unknown>;
  if (!isString(b.id)) throw bad();
  return b.id;
}

function toRun(v: unknown): Run {
  const r = (v ?? {}) as Record<string, unknown>;
  const t = (r.target ?? {}) as Record<string, unknown>;
  if (
    !isString(r.id) ||
    (t.kind !== 'department' && t.kind !== 'group' && t.kind !== 'club') ||
    !isString(t.id) ||
    !isString(r.target_name) ||
    !RUN_STATUSES.includes(r.status as RunStatus) ||
    !isNumber(r.recipients) ||
    !isNumber(r.sent) ||
    !isNumber(r.failed) ||
    !isNumber(r.skipped_objection) ||
    !isNumber(r.skipped_no_address) ||
    !isString(r.created_at) ||
    !(r.finished_at === null || isString(r.finished_at)) ||
    !(r.mandatory === undefined || typeof r.mandatory === 'boolean') ||
    !(r.retry_at === undefined || r.retry_at === null || isString(r.retry_at)) ||
    !(r.paused_at === undefined || r.paused_at === null || isString(r.paused_at))
  ) {
    throw bad();
  }
  return {
    id: r.id,
    target: { kind: t.kind, id: t.id },
    targetName: r.target_name,
    status: r.status as RunStatus,
    recipients: r.recipients,
    sent: r.sent,
    failed: r.failed,
    skippedObjection: r.skipped_objection,
    skippedNoAddress: r.skipped_no_address,
    createdAt: r.created_at,
    finishedAt: r.finished_at,
    mandatory: r.mandatory === true,
    retryAt: isString(r.retry_at) ? r.retry_at : null,
    pausedAt: isString(r.paused_at) ? r.paused_at : null,
  };
}

export async function listBroadcasts(signal?: AbortSignal): Promise<Run[]> {
  const b = ((await apiCall('GET', BASE, undefined, signal)) ?? {}) as Record<string, unknown>;
  if (!Array.isArray(b.runs)) throw bad();
  return b.runs.map(toRun);
}

export async function cancelBroadcast(id: string): Promise<void> {
  await apiCall('POST', `${BASE}/${encodeURIComponent(id)}/cancel`);
}

/** Pauses an open run: the mail being sent goes on, no further one until resume. 409 finished once it has ended. */
export async function pauseBroadcast(id: string): Promise<void> {
  await apiCall('POST', `${BASE}/${encodeURIComponent(id)}/pause`);
}

/** Resumes a paused run; 409 finished once it has ended. */
export async function resumeBroadcast(id: string): Promise<void> {
  await apiCall('POST', `${BASE}/${encodeURIComponent(id)}/resume`);
}

/** Records the objection of the member of token; the core answers the same for any token. */
export async function unsubscribe(token: string): Promise<void> {
  await apiCall('POST', UNSUBSCRIBE, { token });
}

/** An objection to club mail (Art. 21 GDPR): since when and who recorded it. */
export interface Objection {
  /** RFC 3339 */
  since: string;
  source: 'link' | 'admin' | 'self';
}

function toObjection(v: unknown): Objection | null {
  if (v === null) return null;
  const o = (v ?? {}) as Record<string, unknown>;
  if (!isString(o.since) || (o.source !== 'link' && o.source !== 'admin' && o.source !== 'self')) throw bad();
  return { since: o.since, source: o.source };
}

const OWN_OBJECTION = '/api/v1/me/mail-objection';

/** The own objection; 404 not_found when the account is not linked to a member. */
export async function getOwnObjection(signal?: AbortSignal): Promise<Objection | null> {
  return toObjection(await apiGetOrNull(OWN_OBJECTION, signal));
}

/** Objects to club mail for the own member. */
export async function objectOwn(): Promise<Objection> {
  const o = toObjection(await apiCall('PUT', OWN_OBJECTION));
  if (!o) throw bad();
  return o;
}

/** Withdraws the own objection. */
export async function withdrawOwnObjection(): Promise<void> {
  await apiCall('DELETE', OWN_OBJECTION);
}

/**
 * Records an objection of a member on its request (core.members.write in
 * scope; 404 outside): source admin. An objection that is there stays.
 */
export async function objectForMember(memberId: string): Promise<Objection> {
  const o = toObjection(await apiCall('PUT', `/api/v1/mail/objections/${encodeURIComponent(memberId)}`));
  if (!o) throw bad();
  return o;
}

/**
 * Withdraws an objection the administration recorded (core.members.write
 * club-wide, fresh session: 403 reauth_required). One of the member
 * itself (link, self) is 409 not_admin_source.
 */
export async function withdrawMemberObjection(memberId: string): Promise<void> {
  await apiCall('DELETE', `/api/v1/mail/objections/${encodeURIComponent(memberId)}`);
}

/** The objection of a member as the register shows it, with what this account may do. */
export interface MemberObjection {
  objection: Objection | null;
  /** core.members.write with a scope that covers the member: may record an objection. */
  canSet: boolean;
  /** core.members.write club-wide and an objection the administration recorded: may withdraw it. */
  canWithdraw: boolean;
  /** Only with canSet: the member has an account and can withdraw an objection itself. */
  hasAccount: boolean;
}

/** The objection of a member (core.members.read in scope; 403 without, 404 outside). */
export async function getMemberObjection(memberId: string, signal?: AbortSignal): Promise<MemberObjection> {
  const b = ((await apiCall('GET', `/api/v1/mail/objections/${encodeURIComponent(memberId)}`, undefined, signal)) ?? {}) as Record<
    string,
    unknown
  >;
  if (typeof b.can_set !== 'boolean' || typeof b.can_withdraw !== 'boolean' || typeof b.has_account !== 'boolean') throw bad();
  return { objection: toObjection(b.objection), canSet: b.can_set, canWithdraw: b.can_withdraw, hasAccount: b.has_account };
}

/** Whether the run is still open. */
export const isOpen = (r: Run) => r.status === 'queued' || r.status === 'sending';

// The introduction of the page: "later" hides it for this visit, "not now"
// for good in this browser; the page has a button to show it again. Only a
// flag, no personal data.
const INTRO_KEY = 'vereinos.broadcastIntro';
export type IntroState = 'open' | 'dismissed';

export function loadIntro(): IntroState {
  try {
    return window.localStorage.getItem(INTRO_KEY) === 'dismissed' ? 'dismissed' : 'open';
  } catch {
    return 'open';
  }
}

export function saveIntro(state: IntroState): void {
  try {
    if (state === 'dismissed') window.localStorage.setItem(INTRO_KEY, state);
    else window.localStorage.removeItem(INTRO_KEY);
  } catch {
    // Blocked storage: the choice holds for this visit.
  }
}
