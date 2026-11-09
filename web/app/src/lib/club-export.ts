// The export of member list, roles, role assignments and club events
// (/api/v1/club-export, docs/export.md): a wizard picks kind, columns,
// filter and format; the browser downloads the file after a fresh
// confirmation. "Later" keeps the choice per account, so the desk can offer
// to continue (source core.export).
import { ADMIN_PATH } from './admin';
import { apiCall, apiGetOrNull } from './api';
import { hasRight, RIGHT_MEMBERS_READ, RIGHT_ROLES_READ, type Grants } from './roles';

const BASE = '/api/v1/club-export';

export const EXPORT_PATH = `${ADMIN_PATH}/export`;
/** The desk source of the wizard; its card has "Not now". */
export const EXPORT_SOURCE = 'core.export';

export const KINDS = ['members', 'roles', 'role_assignments', 'calendar'] as const;
export type Kind = (typeof KINDS)[number];

export const FORMATS = ['xlsx', 'csv', 'json', 'vcard', 'ics'] as const;
export type Format = (typeof FORMATS)[number];

/** The columns an iCalendar file cannot do without (clubexport.ICSColumns). */
export const ICS_COLUMNS = ['title', 'start', 'end'] as const;

/** What each kind offers; the same as clubexport.Kinds in the core. */
export const KIND_SPECS: Record<
  Kind,
  {
    path: string;
    columns: readonly string[];
    /** As few as make sense; IDs only on request. */
    preselected: readonly string[];
    formats: readonly Format[];
    /** Empty: every account that opens the wizard may export it. */
    rights: readonly string[];
    /** Whether the status filter applies. */
    status: boolean;
    /** Whether the texts come in the language of the interface. */
    lang: boolean;
  }
> = {
  members: {
    path: 'members',
    columns: ['given_name', 'family_name', 'joined_on', 'left_on', 'status', 'id'],
    preselected: ['given_name', 'family_name', 'status'],
    formats: ['xlsx', 'csv', 'json', 'vcard'],
    rights: [RIGHT_MEMBERS_READ],
    status: true,
    lang: false,
  },
  roles: {
    path: 'roles',
    columns: ['id', 'name', 'builtin', 'rights'],
    preselected: ['name', 'rights'],
    formats: ['xlsx', 'csv', 'json'],
    rights: [RIGHT_ROLES_READ],
    status: false,
    lang: false,
  },
  role_assignments: {
    path: 'role-assignments',
    columns: ['role_id', 'role_name', 'given_name', 'family_name', 'member_id', 'account_id'],
    preselected: ['role_name', 'given_name', 'family_name'],
    formats: ['xlsx', 'csv', 'json'],
    rights: [RIGHT_ROLES_READ, RIGHT_MEMBERS_READ],
    status: false,
    lang: false,
  },
  calendar: {
    path: 'calendar',
    columns: ['start', 'end', 'all_day', 'title', 'location', 'description', 'url', 'source'],
    preselected: ['start', 'end', 'title', 'location'],
    formats: ['xlsx', 'csv', 'json', 'ics'],
    rights: [],
    status: false,
    lang: true,
  },
};

/** One of them opens the wizard. */
export const EXPORT_RIGHTS = [RIGHT_MEMBERS_READ, RIGHT_ROLES_READ] as const;

export const STATUSES = ['active', 'left', 'all'] as const;
export type Status = (typeof STATUSES)[number];

export const SEPARATORS = [';', ','] as const;
export type Separator = (typeof SEPARATORS)[number];

/** Kind of data, columns and filter, format. */
export const STEPS = 3;

/** The choices of the wizard; also what "Later" stores. */
export interface ExportChoice {
  kind: Kind;
  step: number;
  columns: string[];
  status: Status;
  format: Format;
  sep: Separator;
}

/** The kinds the account may export, in their order. */
export function allowedKinds(grants: Grants): Kind[] {
  return KINDS.filter((k) => KIND_SPECS[k].rights.every((r) => hasRight(grants, r)));
}

/** A new wizard: the smallest preselection, XLSX, ";" for German spreadsheets. */
export function defaultChoice(language: string, kind: Kind = 'members'): ExportChoice {
  return {
    kind,
    step: 0,
    columns: [...KIND_SPECS[kind].preselected],
    status: 'active',
    format: 'xlsx',
    sep: language.split('-')[0] === 'de' ? ';' : ',',
  };
}

/** Another kind: its preselection, and XLSX if it lacks the format. */
export function withKind(c: ExportChoice, kind: Kind): ExportChoice {
  if (kind === c.kind) return c;
  const spec = KIND_SPECS[kind];
  return { ...c, kind, columns: [...spec.preselected], format: spec.formats.includes(c.format) ? c.format : 'xlsx' };
}

/** Columns iCalendar has no place for; they do not change the file. */
export const ICS_UNUSED = ['all_day', 'source'] as const;

/** The columns the file will have, in their usual order. */
export function fileColumns(c: ExportChoice): string[] {
  const cols = ordered(c.kind, c.columns);
  return c.format === 'ics' ? cols.filter((col) => !(ICS_UNUSED as readonly string[]).includes(col)) : cols;
}

/** For iCalendar the columns it needs are added; the core refuses it without them. */
export function withRequiredColumns(c: ExportChoice): ExportChoice {
  if (c.format !== 'ics' || ICS_COLUMNS.every((col) => c.columns.includes(col))) return c;
  return { ...c, columns: ordered(c.kind, [...c.columns, ...ICS_COLUMNS]) };
}

/** The language of the texts: the core has German and English, the others read English. */
export function exportLang(language: string): 'de' | 'en' {
  return language.split('-')[0] === 'de' ? 'de' : 'en';
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/** Reads a stored state; null for anything this version does not know. */
export function parseChoice(v: unknown): ExportChoice | null {
  if (!isRecord(v) || !KINDS.includes(v.kind as Kind)) return null;
  const kind = v.kind as Kind;
  const spec = KIND_SPECS[kind];
  const { step, columns, status, format, sep } = v;
  if (typeof step !== 'number' || !Number.isInteger(step) || step < 0 || step >= STEPS) return null;
  if (!Array.isArray(columns) || !columns.every((c) => spec.columns.includes(c as string))) return null;
  if (new Set(columns).size !== columns.length) return null;
  if (!STATUSES.includes(status as Status) || !spec.formats.includes(format as Format) || !SEPARATORS.includes(sep as Separator)) {
    return null;
  }
  return {
    kind,
    step,
    columns: columns as string[],
    status: status as Status,
    format: format as Format,
    sep: sep as Separator,
  };
}

/** The columns of kind in their usual order, whatever order they were ticked in. */
export function ordered(kind: Kind, columns: readonly string[]): string[] {
  return KIND_SPECS[kind].columns.filter((c) => columns.includes(c));
}

/**
 * The query of a download: status only for members, the language of the
 * interface only for club events, the separator only for CSV.
 */
export function exportQuery(c: ExportChoice, language: string): string {
  const q = new URLSearchParams({ format: c.format, columns: ordered(c.kind, c.columns).join(',') });
  if (KIND_SPECS[c.kind].status) q.set('status', c.status);
  if (KIND_SPECS[c.kind].lang) q.set('lang', exportLang(language));
  if (c.format === 'csv') q.set('sep', c.sep);
  return q.toString();
}

export function downloadUrl(c: ExportChoice, language: string): string {
  return `${BASE}/${KIND_SPECS[c.kind].path}?${exportQuery(c, language)}`;
}

/** 204 if the download would start; 403 reauth_required without a fresh confirmation. */
export async function checkDownload(c: ExportChoice, language: string): Promise<void> {
  await apiCall('GET', `${BASE}/${KIND_SPECS[c.kind].path}/check?${exportQuery(c, language)}`);
}

/** The stored state of the account, null without one (the core answers 200 null). */
export async function getWizard(signal?: AbortSignal): Promise<ExportChoice | null> {
  return parseChoice(await apiGetOrNull(`${BASE}/wizard`, signal));
}

export async function saveWizard(c: ExportChoice): Promise<void> {
  await apiCall('PUT', `${BASE}/wizard`, { ...c, columns: ordered(c.kind, c.columns) });
}

/** Deletes the stored state; without one the core answers 204 as well. */
export async function deleteWizard(): Promise<void> {
  await apiCall('DELETE', `${BASE}/wizard`);
}
