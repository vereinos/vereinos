// Member API of the core (/api/v1/members). Names and dates are personal
// data: they stay in memory and never go into URLs, storage or logs.
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';
import { DETAIL_FIELDS, type DetailField, type Details } from './member-fields';

const BASE = '/api/v1/members';

/** The list of people (members with their functions and access); /:id is the person page. */
export const MEMBERS_PATH = `${ADMIN_PATH}/personen`;
/** Largest page the API serves. */
export const PAGE_SIZE = 500;
/** listAllMembers stops after this many pages (10 000 members). */
export const MAX_PAGES = 20;

export type MemberStatus = 'active' | 'left';
export const STATUS_FILTERS = ['active', 'left', 'all'] as const;
export type StatusFilter = (typeof STATUS_FILTERS)[number];

export interface Member {
  id: string;
  givenName: string;
  familyName: string;
  /** YYYY-MM-DD */
  joinedOn: string;
  /** YYYY-MM-DD, null while the member has not left */
  leftOn: string | null;
  status: MemberStatus;
  /** Last day the data is kept (YYYY-MM-DD); only set once a leaving date exists. */
  eraseAfter?: string;
  /**
   * The optional fields the core shows to this account (turned on; the date
   * of birth only with its right), "" without a value. Fields that are off
   * are missing.
   */
  details: Details;
  /**
   * Only for an account that writes members only within a scope: whether
   * it may change this member (GET of one member). The core gives no reason.
   */
  editable?: boolean;
  /**
   * Only when asked for (include=departments): the departments the member
   * is in today; within a scope only those of the scope.
   */
  departments?: string[];
}

export interface MemberInput {
  givenName: string;
  familyName: string;
  joinedOn: string;
  /** Optional fields; only those given are sent. */
  details?: Details;
}

export interface MemberList {
  members: Member[];
  /** The page limit was reached; there may be more members. */
  truncated: boolean;
}

/** API field names to the names used in the UI. */
export const FIELD_NAMES = {
  given_name: 'givenName',
  family_name: 'familyName',
  joined_on: 'joinedOn',
  left_on: 'leftOn',
  department_id: 'departmentId',
  fee_type_id: 'feeTypeId',
} as const;

export function isStatusFilter(v: unknown): v is StatusFilter {
  return STATUS_FILTERS.includes(v as StatusFilter);
}

function call(method: 'GET' | 'POST' | 'PATCH' | 'DELETE', path: string, body?: unknown, signal?: AbortSignal) {
  return apiCall(method, BASE + path, body, signal);
}

const isDate = (v: unknown): v is string => typeof v === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v);

/** Checks the shape of one member of an answer; throws invalid_response otherwise. */
function toMember(v: unknown): Member {
  const m = (v ?? {}) as Record<string, unknown>;
  if (
    typeof m.id !== 'string' ||
    typeof m.given_name !== 'string' ||
    typeof m.family_name !== 'string' ||
    !isDate(m.joined_on) ||
    !(m.left_on === null || m.left_on === undefined || isDate(m.left_on)) ||
    (m.status !== 'active' && m.status !== 'left') ||
    !(m.erase_after === undefined || isDate(m.erase_after)) ||
    !(m.editable === undefined || typeof m.editable === 'boolean') ||
    !(m.departments === undefined || (Array.isArray(m.departments) && m.departments.every((d) => typeof d === 'string')))
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  const member: Member = {
    id: m.id,
    givenName: m.given_name,
    familyName: m.family_name,
    joinedOn: m.joined_on,
    leftOn: m.left_on ?? null,
    status: m.status,
    details: {},
  };
  if (m.erase_after !== undefined) member.eraseAfter = m.erase_after;
  if (m.editable !== undefined) member.editable = m.editable;
  if (m.departments !== undefined) member.departments = m.departments as string[];
  for (const f of DETAIL_FIELDS) {
    const v = m[f];
    if (v === undefined) continue;
    if (v !== null && typeof v !== 'string') throw new ApiError(200, 'invalid_response');
    member.details[f] = v ?? '';
  }
  return member;
}

/** The given optional fields for the API; "" erases (null), with erase false it is left out. */
function detailsBody(details: Details | undefined, erase: boolean): Record<string, string | null> {
  const out: Record<string, string | null> = {};
  for (const f of DETAIL_FIELDS) {
    const v = details?.[f];
    if (v === undefined) continue;
    const trimmed = v.trim();
    if (trimmed) out[f] = trimmed;
    else if (erase) out[f] = null;
  }
  return out;
}

/**
 * Loads every member, page by page, until a page is not full. Stops after
 * MAX_PAGES and reports truncated then. Filtering and sorting happen in the
 * UI (see sortMembers), because the API has neither a total nor a collation.
 */
export async function listAllMembers(
  signal?: AbortSignal,
  status: 'all' | 'active' = 'all',
  options: { departments?: boolean } = {},
): Promise<MemberList> {
  const members: Member[] = [];
  const include = options.departments ? '&include=departments' : '';
  for (let page = 0; page < MAX_PAGES; page++) {
    const body = (await call(
      'GET',
      `?status=${status}${include}&limit=${PAGE_SIZE}&offset=${page * PAGE_SIZE}`,
      undefined,
      signal,
    )) as { members?: unknown };
    if (!Array.isArray(body.members)) throw new ApiError(200, 'invalid_response');
    members.push(...body.members.map(toMember));
    if (body.members.length < PAGE_SIZE) return { members, truncated: false };
  }
  return { members, truncated: true };
}

export async function getMember(id: string, signal?: AbortSignal): Promise<Member> {
  return toMember(await call('GET', `/${encodeURIComponent(id)}`, undefined, signal));
}

/**
 * POST /members. With membership the member gets it from the joining day
 * in the same transaction; if it fails, there is no member either.
 */
export async function createMember(input: MemberInput, membership?: { departmentId: string; feeTypeId: string | null }): Promise<Member> {
  return toMember(
    await call('POST', '', {
      given_name: input.givenName,
      family_name: input.familyName,
      joined_on: input.joinedOn,
      ...detailsBody(input.details, false),
      ...(membership && { department_id: membership.departmentId }),
      ...(membership?.feeTypeId && { fee_type_id: membership.feeTypeId }),
    }),
  );
}

/**
 * POST /members/self: creates a member for the signed-in account and binds
 * the account to it (the first person after the setup). 409
 * account_has_member when the account has one already.
 */
export async function createSelfMember(input: MemberInput): Promise<Member> {
  return toMember(
    await call('POST', '/self', {
      given_name: input.givenName,
      family_name: input.familyName,
      joined_on: input.joinedOn,
    }),
  );
}

/** PATCH with exactly the given fields. */
export async function updateMember(id: string, changes: Partial<MemberInput>): Promise<Member> {
  const body: Record<string, string | null> = detailsBody(changes.details, true);
  if (changes.givenName !== undefined) body.given_name = changes.givenName;
  if (changes.familyName !== undefined) body.family_name = changes.familyName;
  if (changes.joinedOn !== undefined) body.joined_on = changes.joinedOn;
  return toMember(await call('PATCH', `/${encodeURIComponent(id)}`, body));
}

/** Sets or replaces the leaving date. */
export async function leaveMember(id: string, leftOn: string): Promise<Member> {
  return toMember(await call('POST', `/${encodeURIComponent(id)}/leave`, { left_on: leftOn }));
}

/**
 * Removes a leaving date that lies ahead. From the leaving day on the core
 * answers 409 member_left; it needs the same rights as recording it.
 */
export async function cancelLeave(id: string): Promise<Member> {
  return toMember(await call('DELETE', `/${encodeURIComponent(id)}/leave`));
}

/** The fields of input that differ from member. */
export function changedFields(member: Member, input: MemberInput): Partial<MemberInput> {
  const changes: Partial<MemberInput> = {};
  for (const key of ['givenName', 'familyName', 'joinedOn'] as const) {
    if (input[key] !== member[key]) changes[key] = input[key];
  }
  const details: Details = {};
  for (const f of Object.keys(input.details ?? {}) as DetailField[]) {
    if ((input.details?.[f] ?? '').trim() !== (member.details[f] ?? '')) details[f] = input.details?.[f] ?? '';
  }
  if (Object.keys(details).length > 0) changes.details = details;
  return changes;
}

/** Sorts by family name, given name and id, in the order of the UI language (Ö with O). */
export function sortMembers(members: readonly Member[], language: string): Member[] {
  const collator = new Intl.Collator(language, { sensitivity: 'base', numeric: true });
  return [...members].sort(
    (a, b) =>
      collator.compare(a.familyName, b.familyName) ||
      collator.compare(a.givenName, b.givenName) ||
      (a.id < b.id ? -1 : a.id > b.id ? 1 : 0),
  );
}

export function filterMembers(members: readonly Member[], filter: StatusFilter): Member[] {
  return filter === 'all' ? [...members] : members.filter((m) => m.status === filter);
}

/**
 * Formats YYYY-MM-DD for the UI language. The date is read and shown in UTC,
 * so no time zone can move it to the day before.
 */
export function formatDate(iso: string, language: string): string {
  const [y, m, d] = iso.split('-').map(Number);
  return new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeZone: 'UTC' }).format(
    Date.UTC(y ?? 0, (m ?? 1) - 1, d ?? 1),
  );
}

/** Today in the device's time zone as YYYY-MM-DD. */
export function today(now = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}
