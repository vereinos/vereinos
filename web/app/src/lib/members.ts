// Member API of the core (/api/v1/members). Names and dates are personal
// data: they stay in memory and never go into URLs, storage or logs.
import { ApiError } from './auth';

const BASE = '/api/v1/members';
const TIMEOUT_MS = 15_000;

export const MEMBERS_PATH = '/mitglieder';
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
}

export interface MemberInput {
  givenName: string;
  familyName: string;
  joinedOn: string;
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
} as const;

export function isStatusFilter(v: unknown): v is StatusFilter {
  return STATUS_FILTERS.includes(v as StatusFilter);
}

async function call(
  method: 'GET' | 'POST' | 'PATCH',
  path: string,
  body?: unknown,
  signal?: AbortSignal,
): Promise<unknown> {
  // An abort that already happened fires no event, so the listener below would miss it.
  if (signal?.aborted) throw new ApiError(0, 'aborted');
  // Own controller instead of AbortSignal.any, which not every supported browser has.
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), TIMEOUT_MS);
  const abort = () => controller.abort();
  signal?.addEventListener('abort', abort);
  try {
    let res: Response;
    try {
      res = await fetch(BASE + path, {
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
    return data;
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener('abort', abort);
  }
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
    !(m.erase_after === undefined || isDate(m.erase_after))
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
  };
  if (m.erase_after !== undefined) member.eraseAfter = m.erase_after;
  return member;
}

/**
 * Loads every member, page by page, until a page is not full. Stops after
 * MAX_PAGES and reports truncated then. Filtering and sorting happen in the
 * UI (see sortMembers), because the API has neither a total nor a collation.
 */
export async function listAllMembers(signal?: AbortSignal): Promise<MemberList> {
  const members: Member[] = [];
  for (let page = 0; page < MAX_PAGES; page++) {
    const body = (await call(
      'GET',
      `?status=all&limit=${PAGE_SIZE}&offset=${page * PAGE_SIZE}`,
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

export async function createMember(input: MemberInput): Promise<Member> {
  return toMember(
    await call('POST', '', {
      given_name: input.givenName,
      family_name: input.familyName,
      joined_on: input.joinedOn,
    }),
  );
}

/** PATCH with exactly the given fields. */
export async function updateMember(id: string, changes: Partial<MemberInput>): Promise<Member> {
  const body: Record<string, string> = {};
  if (changes.givenName !== undefined) body.given_name = changes.givenName;
  if (changes.familyName !== undefined) body.family_name = changes.familyName;
  if (changes.joinedOn !== undefined) body.joined_on = changes.joinedOn;
  return toMember(await call('PATCH', `/${encodeURIComponent(id)}`, body));
}

/** Sets or replaces the leaving date. */
export async function leaveMember(id: string, leftOn: string): Promise<Member> {
  return toMember(await call('POST', `/${encodeURIComponent(id)}/leave`, { left_on: leftOn }));
}

/** The fields of input that differ from member. */
export function changedFields(member: Member, input: MemberInput): Partial<MemberInput> {
  const changes: Partial<MemberInput> = {};
  for (const key of ['givenName', 'familyName', 'joinedOn'] as const) {
    if (input[key] !== member[key]) changes[key] = input[key];
  }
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
