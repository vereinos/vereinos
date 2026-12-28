// The export of member list, roles, role assignments, club events and the
// kinds of modules (/api/v1/club-export, docs/export.md): a wizard picks
// kind, columns, filter and format; the browser downloads the file after a
// fresh confirmation. The kinds and what each offers come from the core
// (GET /kinds), which leaves out what the account may not export. "Later"
// keeps the choice per account, so the desk can offer to continue (source
// core.export).
import { ADMIN_PATH } from './admin';
import { apiCall, apiGetOrNull } from './api';
import { ApiError } from './auth';
import { isContactField } from './club-import';
import { RIGHT_MEMBERS_READ, RIGHT_ROLES_READ } from './roles';

const BASE = '/api/v1/club-export';

export const EXPORT_PATH = `${ADMIN_PATH}/export`;
/** Opens the wizard with what is needed to add contact data in the file and import it again. */
export const EXPORT_CONTACTS_PATH = `${EXPORT_PATH}?auswahl=kontaktdaten`;
/** The desk source of the wizard; its card has "Not now". */
export const EXPORT_SOURCE = 'core.export';

/** The key of a kind: one of the core (members, …) or "<module>.<kind>". */
export type Kind = string;

export const FORMATS = ['xlsx', 'csv', 'json', 'vcard', 'ics'] as const;
export type Format = (typeof FORMATS)[number];

/** The columns an iCalendar file cannot do without (clubexport.ICSColumns). */
export const ICS_COLUMNS = ['title', 'start', 'end'] as const;

/** Names by language, as a manifest gives them ({"de","en"}). */
export type Names = Record<string, string>;

/** A kind as GET /kinds lists it. */
export interface KindSpec {
  key: Kind;
  path: string;
  columns: string[];
  /** As few as make sense; IDs only on request. */
  preselected: string[];
  formats: Format[];
  /** Whether the status filter applies. */
  status: boolean;
  /** Whether the texts, or for members the headers in CSV and XLSX, come in the language of the interface. */
  lang: boolean;
  /** The kind of a module; its texts come from the manifest, not from i18n. */
  module?: {
    id: string;
    name: Names;
    kindName: Names;
    columnNames: Record<string, Names>;
    /** Columns that may hold personal data. */
    personal: string[];
  };
}

/**
 * One of them opens the wizard without asking the core. A right of a
 * module may open it too: then GET /kinds says so (wizardAccess).
 */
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

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

const isString = (v: unknown): v is string => typeof v === 'string';
const isStrings = (v: unknown): v is string[] => Array.isArray(v) && v.every(isString);

function toNames(v: unknown): Names {
  if (!isRecord(v)) return {};
  return Object.fromEntries(Object.entries(v).filter((e): e is [string, string] => isString(e[1]) && e[1] !== ''));
}

/** A kind of GET /kinds; null for one this version cannot offer. */
function toKindSpec(v: unknown): KindSpec | null {
  if (!isRecord(v)) return null;
  const { key, path, columns, preselected, formats, status, lang, module } = v;
  if (!isString(key) || key === '' || !isString(path) || path === '' || !isStrings(columns) || columns.length === 0) return null;
  if (!isStrings(preselected) || !isStrings(formats)) return null;
  const known = FORMATS.filter((f) => formats.includes(f));
  if (known.length === 0) return null;
  const spec: KindSpec = {
    key,
    path,
    columns,
    preselected: preselected.filter((c) => columns.includes(c)),
    formats: known,
    status: status === true,
    lang: lang === true,
  };
  if (module !== undefined) {
    if (!isString(module) || module === '') return null;
    const columnNames = isRecord(v.column_names) ? v.column_names : {};
    spec.module = {
      id: module,
      name: toNames(v.module_name),
      kindName: toNames(v.name),
      columnNames: Object.fromEntries(columns.map((c) => [c, toNames(columnNames[c])])),
      personal: isStrings(v.personal) ? v.personal.filter((c) => columns.includes(c)) : [],
    };
  }
  return spec;
}

/** The kinds the account may export, in the order of the core. */
export async function getKinds(signal?: AbortSignal): Promise<KindSpec[]> {
  const body = await apiCall('GET', `${BASE}/kinds`, undefined, signal);
  if (!isRecord(body) || !Array.isArray(body.kinds)) throw new ApiError(200, 'invalid_response');
  return body.kinds.map(toKindSpec).filter((k): k is KindSpec => k !== null);
}

/**
 * Whether the account may open the wizard: it holds every right of a kind
 * with rights, also of a kind of an active module ("wizard" of GET /kinds).
 */
export async function wizardAccess(signal?: AbortSignal): Promise<boolean> {
  const body = await apiCall('GET', `${BASE}/kinds`, undefined, signal);
  if (!isRecord(body) || typeof body.wizard !== 'boolean') throw new ApiError(200, 'invalid_response');
  return body.wizard;
}

/** The language of the texts: the core has German and English, the others read English. */
export function exportLang(language: string): 'de' | 'en' {
  return language.split('-')[0] === 'de' ? 'de' : 'en';
}

/** The name in the language of the interface, else English, else German, else fallback. */
export function localName(names: Names | undefined, language: string, fallback: string): string {
  return names?.[exportLang(language)] ?? names?.en ?? names?.de ?? fallback;
}

/** A new wizard: the smallest preselection, XLSX, ";" for German spreadsheets. */
export function defaultChoice(language: string, spec?: KindSpec): ExportChoice {
  return {
    kind: spec?.key ?? 'members',
    step: 0,
    columns: spec ? [...spec.preselected] : [],
    status: 'active',
    format: spec && !spec.formats.includes('xlsx') ? spec.formats[0]! : 'xlsx',
    sep: language.split('-')[0] === 'de' ? ';' : ',',
  };
}

/** What a file needs to be changed and imported again: id, names, joining date and the contact data that is turned on. */
function columnsToImport(spec: KindSpec): string[] {
  return spec.columns.filter((c) => ['id', 'given_name', 'family_name', 'joined_on'].includes(c) || isContactField(c));
}

/** The member list to change and import again (EXPORT_CONTACTS_PATH). */
export function contactsChoice(language: string, spec: KindSpec): ExportChoice {
  return { ...defaultChoice(language, spec), step: 1, columns: columnsToImport(spec) };
}

/** What the member list is for: looking at it, changing it and importing it again, or columns of one's own. */
export const PURPOSES = ['view', 'import', 'own'] as const;
export type Purpose = (typeof PURPOSES)[number];

/** The columns of a purpose; own keeps columns. */
export function purposeColumns(purpose: Purpose, spec: KindSpec, columns: string[]): string[] {
  if (purpose === 'own') return columns;
  return purpose === 'import' ? columnsToImport(spec) : [...spec.preselected];
}

/** The purpose follows from the columns; it is not stored. */
export function purposeOf(columns: readonly string[], spec: KindSpec): Purpose {
  const same = (p: Purpose) => ordered(spec, columns).join() === ordered(spec, purposeColumns(p, spec, [])).join();
  return (['view', 'import'] as const).find(same) ?? 'own';
}

/** Whether the import of the member list reads the format. */
export const canImportFormat = (f: Format): boolean => f === 'xlsx' || f === 'csv';

/** The contact data in the file of a choice; a vCard holds names only. */
export function contactColumns(c: ExportChoice, spec: KindSpec): string[] {
  return spec.key === 'members' && c.format !== 'vcard' ? ordered(spec, c.columns).filter(isContactField) : [];
}

/** Another kind: its preselection, and XLSX if it lacks the format. */
export function withKind(c: ExportChoice, spec: KindSpec): ExportChoice {
  if (spec.key === c.kind) return c;
  const format = spec.formats.includes(c.format) ? c.format : spec.formats.includes('xlsx') ? 'xlsx' : spec.formats[0]!;
  return { ...c, kind: spec.key, columns: [...spec.preselected], format };
}

/** Columns iCalendar has no place for; they do not change the file. */
export const ICS_UNUSED = ['all_day', 'source'] as const;

/** The columns of spec in their usual order, whatever order they were ticked in. */
export function ordered(spec: KindSpec, columns: readonly string[]): string[] {
  return spec.columns.filter((c) => columns.includes(c));
}

/** The columns the file will have, in their usual order. */
export function fileColumns(c: ExportChoice, spec: KindSpec): string[] {
  const cols = ordered(spec, c.columns);
  return c.format === 'ics' ? cols.filter((col) => !(ICS_UNUSED as readonly string[]).includes(col)) : cols;
}

/** For iCalendar the columns it needs are added; the core refuses it without them. */
export function withRequiredColumns(c: ExportChoice, spec: KindSpec): ExportChoice {
  if (c.format !== 'ics' || ICS_COLUMNS.every((col) => c.columns.includes(col))) return c;
  return { ...c, columns: ordered(spec, [...c.columns, ...ICS_COLUMNS]) };
}

/**
 * Reads a stored state; null for anything this version does not know or a
 * kind that is not among kinds (the module is gone or the right).
 */
export function parseChoice(v: unknown, kinds: readonly KindSpec[]): ExportChoice | null {
  if (!isRecord(v) || !isString(v.kind)) return null;
  const spec = kinds.find((k) => k.key === v.kind);
  if (!spec) return null;
  const { step, status, format, sep } = v;
  // Contact data turned off since is no longer a column; the rest of the choice still holds.
  const columns = isStrings(v.columns)
    ? v.columns.filter((c) => spec.columns.includes(c) || !(spec.key === 'members' && isContactField(c)))
    : v.columns;
  if (typeof step !== 'number' || !Number.isInteger(step) || step < 0 || step >= STEPS) return null;
  if (!isStrings(columns) || (columns.length === 0 && isStrings(v.columns) && v.columns.length > 0)) return null;
  if (!columns.every((c) => spec.columns.includes(c))) return null;
  if (new Set(columns).size !== columns.length) return null;
  if (!STATUSES.includes(status as Status) || !spec.formats.includes(format as Format) || !SEPARATORS.includes(sep as Separator)) {
    return null;
  }
  return {
    kind: spec.key,
    step,
    columns,
    status: status as Status,
    format: format as Format,
    sep: sep as Separator,
  };
}

/**
 * The query of a download: status only where the kind has the filter, the
 * language of the interface only where its texts have one, the separator
 * only for CSV.
 */
export function exportQuery(c: ExportChoice, spec: KindSpec, language: string): string {
  const q = new URLSearchParams({ format: c.format, columns: ordered(spec, c.columns).join(',') });
  if (spec.status) q.set('status', c.status);
  if (spec.lang) q.set('lang', exportLang(language));
  if (c.format === 'csv') q.set('sep', c.sep);
  return q.toString();
}

export function downloadUrl(c: ExportChoice, spec: KindSpec, language: string): string {
  return `${BASE}/${encodeURIComponent(spec.path)}?${exportQuery(c, spec, language)}`;
}

/** 204 if the download would start; 403 reauth_required without a fresh confirmation. */
export async function checkDownload(c: ExportChoice, spec: KindSpec, language: string): Promise<void> {
  await apiCall('GET', `${BASE}/${encodeURIComponent(spec.path)}/check?${exportQuery(c, spec, language)}`);
}

/** The stored state of the account as stored, null without one (the core answers 200 null). */
export async function getWizard(signal?: AbortSignal): Promise<unknown> {
  return apiGetOrNull(`${BASE}/wizard`, signal);
}

export async function saveWizard(c: ExportChoice, spec: KindSpec): Promise<void> {
  await apiCall('PUT', `${BASE}/wizard`, { ...c, columns: ordered(spec, c.columns) });
}

/** Deletes the stored state; without one the core answers 204 as well. */
export async function deleteWizard(): Promise<void> {
  await apiCall('DELETE', `${BASE}/wizard`);
}
