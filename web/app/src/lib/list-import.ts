// The import into lists of modules (/api/v1/club-import/lists,
// docs/import.md): the wizard of components/list-import. The core reads the
// file, finds the members and asks the module. Without a mapping in the
// request it only describes the file and the module gets nothing, so only
// checkList and saveList send one, and only after the person saw what goes out.
import { apiCall, apiGetOrNull } from './api';
import { ApiError } from './auth';
import { CONSENT_STATES, type ConsentState } from './modules';
import { MAX_HEADER, MAX_SHEETS, IMPORT_PATH, postForm, readFields, SEPARATORS, type Separator } from './club-import';

const BASE = '/api/v1/club-import';

/** The parameters of the import page that open a list, as the desk links it (clubimport/desk.go). */
export const MODULE_PARAM = 'modul';
export const LIST_PARAM = 'liste';
/** The value of LIST_PARAM without a module: the member list. */
export const MEMBER_LIST = 'mitglieder';
export const IMPORT_MEMBERS_PATH = `${IMPORT_PATH}?${LIST_PARAM}=${MEMBER_LIST}`;

export function listPath(module: string, kind: string): string {
  return `${IMPORT_PATH}?${new URLSearchParams({ [MODULE_PARAM]: module, [LIST_PARAM]: kind }).toString()}`;
}

/** The list a link to the import page opens; null for any other link. */
export function listOfPath(url: string): { module: string; kind: string } | null {
  const [path, query = ''] = url.split('?');
  const params = new URLSearchParams(query);
  const module = params.get(MODULE_PARAM);
  const kind = params.get(LIST_PARAM);
  return path === IMPORT_PATH && module && kind ? { module, kind } : null;
}

/** File, columns, what goes out, preview. */
export const LIST_STEPS = 4;
export const LIST_COLUMNS = 1;
export const LIST_OUT = 2;
export const LIST_PREVIEW = 3;

/** By language; the core has at least German and English. */
export type Names = Record<string, string>;

export interface ListField {
  key: string;
  name: Names;
  description: Names;
  /** text, date or member. */
  type: string;
  required: boolean;
  /** 0 for a field without a limit of its own. */
  maxLength: number;
  /** The keys of the mapping. */
  targets: string[];
}

export interface ListInfo {
  module: string;
  moduleName: Names;
  kind: string;
  name: Names;
  description: Names;
  /** Lists of the same module that are best imported first. */
  after: string[];
  fields: ListField[];
  /** What an import has to wait for: members_read_missing, consent_missing. */
  blocked: string[];
  /** null for a list without a member field. */
  members: { canConsent: boolean; consent: ConsentState; numbers: boolean; visible: boolean | null } | null;
}

export type ListMapping = Record<string, string>;

/** What "Later" stores: never the file. */
export interface ListChoice {
  step: number;
  sep: Separator;
  sheet: number;
  mapping: ListMapping;
}

export interface ListRowError {
  line: number;
  /** "" for the row, the key of a field or one of its targets. */
  field: string;
  code: string;
  value: string;
  /** The text of the module for the code "module". */
  message: Names;
}

export interface ListPreview {
  sheets: string[];
  sheet: number;
  header: string[];
  mapping: ListMapping;
  missing: string[];
  rows: number;
  checked: boolean;
  new: number;
  existing: number;
  failed: number;
  errors: ListRowError[];
  errorsTruncated: boolean;
  warnings: ListRowError[];
  warningsTruncated: boolean;
  sample: { line: number; cells: string[]; members: Names }[];
  state: string;
  digest: string;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}
const records = (v: unknown) => (Array.isArray(v) ? v : []).filter(isRecord);
const strings = (v: unknown) => (Array.isArray(v) ? v : []).filter((x): x is string => typeof x === 'string');
const text = (v: unknown) => (typeof v === 'string' ? v : '');
const count = (v: unknown) => (typeof v === 'number' && Number.isInteger(v) && v >= 0 ? v : 0);

function names(v: unknown): Names {
  if (!isRecord(v)) return {};
  return Object.fromEntries(Object.entries(v).filter((e): e is [string, string] => typeof e[1] === 'string'));
}

/** The text in the language of the page, otherwise the English one. */
export function nameIn(n: Names, language: string, fallback = ''): string {
  return n[language] || n[language.split('-')[0]!] || n.en || n.de || fallback;
}

function toListInfo(v: Record<string, unknown>): ListInfo {
  if (typeof v.module !== 'string' || typeof v.kind !== 'string') throw new ApiError(200, 'invalid_response');
  const m = isRecord(v.members) ? v.members : null;
  return {
    module: v.module,
    moduleName: names(v.module_name),
    kind: v.kind,
    name: names(v.name),
    description: names(v.description),
    after: strings(v.after),
    fields: records(v.fields).map((f) => ({
      key: text(f.key),
      name: names(f.name),
      description: names(f.description),
      type: text(f.type),
      required: f.required === true,
      maxLength: count(f.max_length),
      targets: strings(f.targets),
    })),
    blocked: records(v.blocked).map((b) => text(b.reason)),
    members: m && {
      canConsent: m.can_consent === true,
      // An unknown state is none that allows.
      consent: CONSENT_STATES.includes(m.consent as ConsentState) ? (m.consent as ConsentState) : 'missing',
      numbers: m.numbers === true,
      visible: typeof m.visible === 'boolean' ? m.visible : null,
    },
  };
}

/** Whether the account has the right of a list; answers at once. */
export async function listsAccess(signal?: AbortSignal): Promise<boolean> {
  const body = await apiCall('GET', `${BASE}/access`, undefined, signal);
  if (!isRecord(body) || typeof body.lists !== 'boolean') throw new ApiError(200, 'invalid_response');
  return body.lists;
}

/** The core may wait 15 seconds for the supervisor. */
const LISTS_TIMEOUT_MS = 30_000;

export async function getLists(signal?: AbortSignal): Promise<ListInfo[]> {
  const body = await apiCall('GET', `${BASE}/lists`, undefined, signal, LISTS_TIMEOUT_MS);
  if (!isRecord(body) || !Array.isArray(body.lists)) throw new ApiError(200, 'invalid_response');
  return records(body.lists).map(toListInfo);
}

const listUrl = (l: Pick<ListInfo, 'module' | 'kind'>) => `/lists/${encodeURIComponent(l.module)}/${encodeURIComponent(l.kind)}`;

export function templateHref(l: ListInfo, lang: 'de' | 'en'): string {
  return `${BASE}${listUrl(l)}/template?lang=${lang}`;
}

export function defaultListChoice(): ListChoice {
  return { step: 0, sep: '', sheet: 0, mapping: {} };
}

function parseListChoice(v: unknown): ListChoice | null {
  if (!isRecord(v) || !SEPARATORS.includes(v.sep as Separator)) return null;
  const sheet = count(v.sheet);
  const mapping = Object.entries(names(v.mapping)).filter(([, h]) => h !== '' && h.length <= MAX_HEADER);
  return { step: Math.min(count(v.step), LIST_STEPS - 1), sep: v.sep as Separator, sheet: sheet < MAX_SHEETS ? sheet : 0, mapping: Object.fromEntries(mapping) };
}

export async function getListWizard(l: ListInfo, signal?: AbortSignal): Promise<ListChoice | null> {
  return parseListChoice(await apiGetOrNull(`${BASE}${listUrl(l)}/wizard`, signal));
}

/** Stores the choice; the core refuses a column at two fields, so only the first keeps it. */
export async function saveListWizard(l: ListInfo, c: ListChoice): Promise<void> {
  const mapping: ListMapping = {};
  for (const [target, header] of Object.entries(c.mapping)) {
    if (!Object.values(mapping).includes(header)) mapping[target] = header;
  }
  await apiCall('PUT', `${BASE}${listUrl(l)}/wizard`, { ...c, mapping });
}

export async function deleteListWizard(l: Pick<ListInfo, 'module' | 'kind'>): Promise<void> {
  await apiCall('DELETE', `${BASE}${listUrl(l)}/wizard`);
}

function parseErrors(v: unknown): ListRowError[] {
  return records(v).map((e) => ({ line: count(e.line), field: text(e.field), code: text(e.code), value: text(e.value), message: names(e.message) }));
}

function parseListPreview(v: unknown): ListPreview {
  if (!isRecord(v) || !Array.isArray(v.header)) throw new ApiError(200, 'invalid_response');
  return {
    sheets: strings(v.sheets),
    sheet: count(v.sheet),
    header: strings(v.header),
    mapping: names(v.mapping),
    missing: strings(v.missing),
    rows: count(v.rows),
    checked: v.checked === true,
    new: count(v.new),
    existing: count(v.existing),
    failed: count(v.failed),
    errors: parseErrors(v.errors),
    errorsTruncated: v.errors_truncated === true,
    warnings: parseErrors(v.warnings),
    warningsTruncated: v.warnings_truncated === true,
    sample: records(v.sample).map((s) => ({ line: count(s.line), cells: strings(s.cells), members: names(s.members) })),
    state: text(v.state),
    digest: text(v.digest),
  };
}

/**
 * Longer than the core may take: the supervisor 15 seconds, the upload 30,
 * the module and what is around it 70 (listAnswerTime).
 */
const LIST_TIMEOUT_MS = 150_000;

function listForm(file: File, sep: Separator, sheet: number, more: Record<string, string>): FormData {
  const form = new FormData();
  readFields(form, file, sep, sheet);
  for (const [k, v] of Object.entries(more)) form.append(k, v);
  form.append('file', file, file.name);
  return form;
}

/** Reads the file and suggests a mapping. Nothing of it goes to the module. */
export async function describeList(l: ListInfo, file: File, sep: Separator, sheet: number): Promise<ListPreview> {
  return parseListPreview(await postForm(`${listUrl(l)}/preview`, listForm(file, sep, sheet, {}), undefined, LIST_TIMEOUT_MS));
}

/** Checks every row, also at the module: the mapped columns go out. */
export async function checkList(l: ListInfo, file: File, c: ListChoice): Promise<ListPreview> {
  const form = listForm(file, c.sep, c.sheet, { mapping: JSON.stringify(c.mapping) });
  return parseListPreview(await postForm(`${listUrl(l)}/preview`, form, undefined, LIST_TIMEOUT_MS));
}

export interface ListResult {
  created: number;
  existing: number;
}

/** Saves what p showed. Never call it again by itself: after isUnclear only a new preview tells what is there. */
export async function saveList(l: ListInfo, file: File, c: ListChoice, p: ListPreview): Promise<ListResult> {
  const form = listForm(file, c.sep, c.sheet, { mapping: JSON.stringify(c.mapping), digest: p.digest, state: p.state });
  const body = await postForm(listUrl(l), form, undefined, LIST_TIMEOUT_MS);
  if (!isRecord(body) || typeof body.created !== 'number') throw new ApiError(200, 'invalid_response');
  return { created: count(body.created), existing: count(body.existing) };
}

/**
 * Whether nobody knows if a save went through: the module gave no clear
 * answer, the connection broke, or something in between answered.
 */
export function isUnclear(err: unknown): boolean {
  return err instanceof ApiError && err.code !== 'module_unavailable' && (err.status < 400 || err.status >= 500);
}

/** The targets the wizard offers for a field, the whole name last; no number while the club has none. */
export function offeredTargets(l: ListInfo, f: ListField): string[] {
  const offered = f.targets.filter((t) => partOf(f, t) !== 'number' || l.members?.numbers === true);
  return [...offered.filter((t) => partOf(f, t) !== 'name'), ...offered.filter((t) => partOf(f, t) === 'name')];
}

export type MemberPart = 'number' | 'name' | 'given_name' | 'family_name';
const PARTS: readonly string[] = ['number', 'name', 'given_name', 'family_name'];

/** Which part of a member the target is; null for a field with one column. */
export function partOf(f: ListField, target: string): MemberPart | null {
  const part = target.slice(f.key.length + 1);
  return f.type === 'member' && target.startsWith(`${f.key}.`) && PARTS.includes(part) ? (part as MemberPart) : null;
}

/** The field a target or an error is about. */
export function fieldOf(l: ListInfo, target: string): ListField | undefined {
  return l.fields.find((f) => f.key === target || f.targets.includes(target));
}

/** target is the select to correct. */
export type MappingProblem = { kind: 'repeated' | 'both' | 'missing' | 'half'; field: ListField; target: string };

/** What the core would refuse in m, so nothing is sent for it. */
export function mappingProblem(l: ListInfo, m: ListMapping): MappingProblem | null {
  const used = new Set<string>();
  for (const field of l.fields) {
    for (const target of offeredTargets(l, field)) {
      const header = m[target];
      if (header && used.has(header)) return { kind: 'repeated', field, target };
      if (header) used.add(header);
    }
  }
  for (const field of l.fields) {
    if (field.type === 'member') {
      const given = `${field.key}.given_name`;
      const family = `${field.key}.family_name`;
      if (m[`${field.key}.name`] && (m[given] || m[family])) return { kind: 'both', field, target: `${field.key}.name` };
      if (!m[given] !== !m[family]) return { kind: 'half', field, target: m[given] ? family : given };
    }
    if (field.required && !field.targets.some((t) => m[t])) return { kind: 'missing', field, target: offeredTargets(l, field)[0]! };
  }
  return null;
}

/**
 * The mapping to start with for a file: the remembered one if all of its
 * columns are there, otherwise what fits of it, completed by the
 * suggestion for the fields it leaves empty.
 */
export function startMapping(l: ListInfo, remembered: ListMapping, p: ListPreview): ListMapping {
  const offered = l.fields.flatMap((f) => offeredTargets(l, f));
  const known = Object.entries(remembered).filter(([t]) => offered.includes(t));
  const fits = known.filter(([, h]) => p.header.includes(h));
  const out: ListMapping = Object.fromEntries(fits);
  if (known.length > 0 && fits.length === known.length) return out;
  for (const f of l.fields) {
    if (f.targets.some((t) => out[t])) continue;
    for (const t of offeredTargets(l, f)) {
      const h = p.mapping[t];
      if (h && !Object.values(out).includes(h)) out[t] = h;
    }
  }
  return out;
}

/** Whether p can be saved: every row is fine and something is new. */
export function canSaveList(p: ListPreview): boolean {
  return p.checked && p.failed === 0 && p.new > 0 && p.digest !== '';
}

/**
 * How long a save the browser lost may still run in the core: 15 seconds
 * for the supervisor and 40 for the module (importgate.LockFor). For those 40
 * a check ends with busy; before them, rows that are still new do not mean
 * that nothing was saved.
 */
export const SETTLE_MS = 60_000;

/** What a check or save sends, to tell whether a check repeats a save; the same file may have been chosen again. */
export function runOf(file: File, c: ListChoice): string {
  return JSON.stringify([file.name, file.size, file.lastModified, c.sep, c.sheet, Object.entries(c.mapping).sort(([a], [b]) => (a < b ? -1 : 1))]);
}

/** Every row is in the module already. */
export function allThere(p: ListPreview): boolean {
  return p.checked && p.failed === 0 && p.new === 0 && p.existing > 0;
}
