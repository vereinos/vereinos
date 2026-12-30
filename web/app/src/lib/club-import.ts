// The import of the member list (/api/v1/club-import, docs/import.md): a
// wizard takes a CSV, XLSX or ODS file (one sheet of it), maps its columns to the fields of the register,
// asks once for all rows what the file leaves open, shows a preview with every error and every change of a member recognized by
// its id, and imports after a fresh confirmation.
// File and answers stay in the browser; "Later" keeps only step, separator, the
// index of the sheet and mapping per account, so the desk can offer to
// continue (source core.import).
import { ADMIN_PATH } from './admin';
import { apiCall, apiGetOrNull } from './api';
import { ApiError, parseRetryAfter } from './auth';
import { RIGHT_CLUB_WRITE } from './club';

const BASE = '/api/v1/club-import';

export const IMPORT_PATH = `${ADMIN_PATH}/import`;
/** The desk source of the wizard; its card has "Not now". */
export const IMPORT_SOURCE = 'core.import';

/** The optional details of a member an import and an export know; the date of birth is not one. */
export const CONTACT_FIELDS = ['member_number', 'email', 'phone', 'street', 'postal_code', 'city', 'country'] as const;
export type ContactField = (typeof CONTACT_FIELDS)[number];

export const FIELDS = [
  'given_name',
  'family_name',
  'joined_on',
  'left_on',
  'status',
  'department',
  'fee_type',
  ...CONTACT_FIELDS,
  'id',
] as const;
export type Field = (typeof FIELDS)[number];
/** Without a joining date the wizard asks for one for all rows. */
export const REQUIRED: readonly Field[] = ['given_name', 'family_name'];

export const isContactField = (v: unknown): v is ContactField => CONTACT_FIELDS.includes(v as ContactField);

/** "" lets the core take the separator the header holds most often. */
export const SEPARATORS = ['', ';', ',', '\t'] as const;
export type Separator = (typeof SEPARATORS)[number];

/** Limits of the core (clubimport.MaxFileSize, MaxHeader, MaxSheets). */
export const MAX_FILE_SIZE = 2 * 1024 * 1024;
export const MAX_HEADER = 100;
export const MAX_SHEETS = 64;

/** File, mapping, questions (only if there are any), preview. */
export const STEPS = 4;
export const STEP_MAPPING = 1;
export const STEP_QUESTIONS = 2;
export const STEP_PREVIEW = 3;

export type Mapping = Partial<Record<Field, string>>;

/** What "Later" stores: never the file, never the name of a sheet. */
export interface ImportChoice {
  step: number;
  sep: Separator;
  /** Index of the sheet of an XLSX or ODS file, from 0. */
  sheet: number;
  mapping: Mapping;
}

export function defaultChoice(): ImportChoice {
  return { step: 0, sep: '', sheet: 0, mapping: {} };
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/** Reads a stored state; null for anything this version does not know. */
export function parseChoice(v: unknown): ImportChoice | null {
  if (!isRecord(v)) return null;
  const { step, sep, mapping } = v;
  // A state saved before there was a sheet reads as the first.
  const sheet = v.sheet ?? 0;
  if (typeof step !== 'number' || !Number.isInteger(step) || step < 0 || step >= STEPS) return null;
  if (!SEPARATORS.includes(sep as Separator)) return null;
  if (typeof sheet !== 'number' || !Number.isInteger(sheet) || sheet < 0 || sheet >= MAX_SHEETS) return null;
  if (!isRecord(mapping)) return null;
  const out: Mapping = {};
  for (const [field, header] of Object.entries(mapping)) {
    if (!FIELDS.includes(field as Field) || typeof header !== 'string' || header === '' || header.length > MAX_HEADER) return null;
    out[field as Field] = header;
  }
  return { step, sep: sep as Separator, sheet, mapping: out };
}

/** What the file input offers: CSV, XLSX and ODS by extension and media type. */
export const FILE_ACCEPT =
  '.csv,.xlsx,.ods,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,application/vnd.oasis.opendocument.spreadsheet';

/** Whether a file is a workbook (XLSX or ODS): the core reads one sheet of it, without a separator. */
export function isWorkbook(file: File): boolean {
  return /\.(xlsx|ods)$/i.test(file.name);
}

/** Why a file cannot be imported, before it is sent; undefined if it can. */
export function fileProblem(file: File): 'type' | 'empty' | 'size' | undefined {
  if (!/\.(csv|xlsx|ods)$/i.test(file.name)) return 'type';
  if (file.size === 0) return 'empty';
  if (file.size > MAX_FILE_SIZE) return 'size';
  return undefined;
}

/** The required fields without a column. */
export function missingFields(m: Mapping): Field[] {
  return REQUIRED.filter((f) => !m[f]);
}

/** Whether two fields share a column. */
export function hasRepeated(m: Mapping): boolean {
  const used = Object.values(m).filter(Boolean);
  return new Set(used).size !== used.length;
}

export interface RowError {
  line: number;
  /** "" for the row as a whole (twice in the file). */
  field: string;
  code: string;
  cells: string[];
}

/** A field a recognized member would change; old and new are cut to 200 characters by the core. */
export interface Change {
  line: number;
  field: string;
  old: string;
  new: string;
}

/** What the core asks once for all rows, with what yes would do to up to three values. */
export interface Question {
  count: number;
  examples: { from: string; to: string }[];
}

/** A row whose name and joining date another row has too, or had before the answers. */
export interface DuplicateRow {
  line: number;
  /** Rows of one group have the same name. */
  group: number;
  name: string;
  joinedOn: string;
  /** The date before the answers for single rows: of the rows with the same one, one has to stay. */
  baseJoinedOn: string;
  /** The cells in which the rows of the group differ, "" for an empty one. */
  details: Partial<Record<Field, string>>;
  /** The date is the common one, so the row can get its own. */
  shared: boolean;
  /** Still a duplicate. */
  open: boolean;
  /** Another row of the person stays that is not in the list. */
  more: boolean;
}

/** A new row whose name the register has with another joining date. */
export interface NameWarning {
  line: number;
  name: string;
  joinedOn: string;
  registerJoinedOn: string;
}

export interface Preview {
  format: 'csv' | 'xlsx' | 'ods';
  /** The names of the sheets of a workbook, "" for a sheet without one; empty for CSV. */
  sheets: string[];
  /** The index of the sheet read. */
  sheet: number;
  sep: string;
  header: string[];
  mapping: Mapping;
  missing: Field[];
  rows: number;
  /** Rows to create; unknownId of them carry an id the register does not have. */
  new: number;
  unknownId: number;
  /** Rows with the id of a member that change it, or match it already. */
  updated: number;
  unchanged: number;
  /** Rows without a known id whose name and joining date a member has. */
  existing: number;
  invalid: number;
  /** Rows without errors that add a department membership. */
  departments: number;
  errors: RowError[];
  errorsTruncated: boolean;
  changes: Change[];
  changesTruncated: boolean;
  sample: string[][];
  /** Rows left out because the person said so. */
  omitted: number;
  /** Mapped details with a value in the file that the club has not turned on. */
  disabled: ContactField[];
  /** Those of disabled the import turns on, as the answers say. */
  enabling: ContactField[];
  /** Rows with contact data the import does not take. */
  withoutContacts: number;
  /** Those of them whose person is in the register already, and their details that are turned off. */
  existingContacts: number;
  existingDisabled: ContactField[];
  /** The rows of withoutContacts. */
  contactRows: { line: number; name: string }[];
  contactRowsTruncated: boolean;
  /** null: nothing to ask. A question stays when it is answered. */
  questions: { joinedOn: Question | null; postalCode: Question | null; phone: Question | null };
  duplicates: DuplicateRow[];
  duplicatesTruncated: boolean;
  /** Phone numbers that start with 49. */
  checkPhones: { line: number; phone: string }[];
  checkPhonesTruncated: boolean;
  nameWarnings: NameWarning[];
  nameWarningsTruncated: boolean;
  /** How many new rows with a name of the register the import wants confirmed; 0 for none. */
  confirmNames: number;
  /** Membership numbers come from number cells, so zeros may be missing. */
  numberHint: boolean;
  /** Rows with postal code and place in one cell. */
  combinedAddress: number;
  digest: string;
}

function strings(v: unknown): string[] {
  return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [];
}

function count(v: unknown): number {
  return typeof v === 'number' && Number.isInteger(v) && v >= 0 ? v : 0;
}

function text(v: unknown): string {
  return typeof v === 'string' ? v : '';
}

function records(v: unknown): Record<string, unknown>[] {
  return (Array.isArray(v) ? v : []).filter(isRecord);
}

function cells(v: unknown): Partial<Record<Field, string>> {
  const out: Partial<Record<Field, string>> = {};
  if (!isRecord(v)) return out;
  for (const f of FIELDS) if (typeof v[f] === 'string') out[f] = v[f];
  return out;
}

function question(v: unknown): Question | null {
  if (!isRecord(v)) return null;
  return { count: count(v.count), examples: records(v.examples).map((e) => ({ from: text(e.from), to: text(e.to) })) };
}

export function parsePreview(v: unknown): Preview {
  if (!isRecord(v) || typeof v.digest !== 'string') throw new ApiError(200, 'invalid_response');
  const mapping: Mapping = {};
  if (isRecord(v.mapping)) {
    for (const f of FIELDS) {
      const h = v.mapping[f];
      if (typeof h === 'string' && h !== '') mapping[f] = h;
    }
  }
  const questions = isRecord(v.questions) ? v.questions : {};
  return {
    format: v.format === 'xlsx' || v.format === 'ods' ? v.format : 'csv',
    sheets: strings(v.sheets),
    sheet: count(v.sheet),
    sep: typeof v.sep === 'string' ? v.sep : '',
    header: strings(v.header),
    mapping,
    missing: strings(v.missing).filter((f): f is Field => FIELDS.includes(f as Field)),
    rows: count(v.rows),
    new: count(v.new),
    unknownId: count(v.unknown_id),
    updated: count(v.updated),
    unchanged: count(v.unchanged),
    existing: count(v.existing),
    invalid: count(v.invalid),
    departments: count(v.departments),
    errors: (Array.isArray(v.errors) ? v.errors : []).filter(isRecord).map((e) => ({
      line: count(e.line),
      field: typeof e.field === 'string' ? e.field : '',
      code: typeof e.code === 'string' ? e.code : '',
      cells: strings(e.cells),
    })),
    errorsTruncated: v.errors_truncated === true,
    changes: (Array.isArray(v.changes) ? v.changes : []).filter(isRecord).map((c) => ({
      line: count(c.line),
      field: typeof c.field === 'string' ? c.field : '',
      old: typeof c.old === 'string' ? c.old : '',
      new: typeof c.new === 'string' ? c.new : '',
    })),
    changesTruncated: v.changes_truncated === true,
    sample: (Array.isArray(v.sample) ? v.sample : []).map(strings),
    omitted: count(v.omitted),
    disabled: strings(v.disabled).filter(isContactField),
    enabling: strings(v.enabling).filter(isContactField),
    withoutContacts: count(v.without_contacts),
    existingContacts: count(v.existing_contacts),
    existingDisabled: strings(v.existing_disabled).filter(isContactField),
    contactRows: records(v.contact_rows).map((r) => ({ line: count(r.line), name: text(r.name) })),
    contactRowsTruncated: v.contact_rows_truncated === true,
    questions: {
      joinedOn: question(questions.joined_on),
      postalCode: question(questions.postal_code),
      phone: question(questions.phone),
    },
    duplicates: records(v.duplicates).map((d) => ({
      line: count(d.line),
      group: count(d.group),
      name: text(d.name),
      joinedOn: text(d.joined_on),
      baseJoinedOn: text(d.base_joined_on),
      details: cells(d.details),
      shared: d.shared === true,
      open: d.open === true,
      more: d.more === true,
    })),
    duplicatesTruncated: v.duplicates_truncated === true,
    checkPhones: records(v.check_phones).map((r) => ({ line: count(r.line), phone: text(r.phone) })),
    checkPhonesTruncated: v.check_phones_truncated === true,
    nameWarnings: records(v.name_warnings).map((w) => ({
      line: count(w.line),
      name: text(w.name),
      joinedOn: text(w.joined_on),
      registerJoinedOn: text(w.register_joined_on),
    })),
    nameWarningsTruncated: v.name_warnings_truncated === true,
    confirmNames: count(v.confirm_names),
    numberHint: v.number_hint === true,
    combinedAddress: count(v.combined_address),
    digest: v.digest,
  };
}

/** Leaving the row out, or an own joining date ("" until it is entered), another person than the rows like it, or both. */
export interface RowAnswer {
  omit?: true;
  joinedOn?: string;
  distinct?: true;
}

/** The answers to the questions; null is not answered. They live in this page only. */
export interface Answers {
  /** The details the import turns on in the club; [] is no. */
  enable: ContactField[] | null;
  /** YYYY-MM-DD for the rows without a joining date. */
  joinedOn: string;
  fillPostal: boolean | null;
  fillPhone: boolean | null;
  /** By line of the file. */
  rows: Record<number, RowAnswer>;
}

export function noAnswers(): Answers {
  return { enable: null, joinedOn: '', fillPostal: null, fillPhone: null, rows: {} };
}

export type QuestionKey = 'enable' | 'joined_on' | 'duplicates' | 'postal_code' | 'phone';

/** The questions of a preview in the order the wizard asks them. */
export function questionsOf(p: Preview): QuestionKey[] {
  const keys: QuestionKey[] = [];
  if (p.disabled.length > 0) keys.push('enable');
  if (p.questions.joinedOn) keys.push('joined_on');
  if (p.duplicates.length > 0) keys.push('duplicates');
  if (p.questions.postalCode) keys.push('postal_code');
  if (p.questions.phone) keys.push('phone');
  return keys;
}

/** Whether yes or no still fits: a yes is for the details that were named with the question. */
export function enableAnswered(p: Preview, a: Answers): boolean {
  return a.enable !== null && (a.enable.length === 0 || p.disabled.every((f) => a.enable!.includes(f)));
}

/** The details with values in the file that stay turned off. */
export function staysOff(p: Preview): ContactField[] {
  return p.disabled.filter((f) => !p.enabling.includes(f));
}

/** The lines that are still duplicates. */
export function openLines(p: Preview): number[] {
  return p.duplicates.filter((d) => d.open).map((d) => d.line);
}

/**
 * The questions without an answer. Duplicate rows may stay as they are
 * (then the preview lists them as errors), but not with a date that was
 * chosen and never entered.
 */
export function unanswered(p: Preview, a: Answers, canEnable: boolean): QuestionKey[] {
  return questionsOf(p).filter((key) => {
    switch (key) {
      case 'enable':
        return canEnable && !enableAnswered(p, a);
      case 'joined_on':
        return a.joinedOn === '';
      case 'duplicates':
        return Object.values(a.rows).some((r) => r.joinedOn === '');
      case 'postal_code':
        return a.fillPostal === null;
      case 'phone':
        return a.fillPhone === null;
    }
  });
}

/** The date of a row without an own one; the common date may have changed since the preview. */
export function baseDate(a: Answers, row: DuplicateRow): string {
  return row.shared ? a.joinedOn : row.baseJoinedOn;
}

/** Whether every other row of the person is left out already: one row has to stay. */
export function isLastRow(p: Preview, a: Answers, row: DuplicateRow): boolean {
  if (row.more) return false;
  const base = baseDate(a, row);
  return !p.duplicates.some((d) => {
    if (d.group !== row.group || d.line === row.line) return false;
    const r = a.rows[d.line];
    if (r?.omit) return false;
    return baseDate(a, d) === base || r?.joinedOn === base;
  });
}

/** The listed duplicates by name and date of the file or common date: what the wizard shows and answers together. */
export function duplicateSets(p: Preview, a: Answers): DuplicateRow[][] {
  const sets = new Map<string, DuplicateRow[]>();
  for (const row of p.duplicates) {
    const key = `${row.group} ${baseDate(a, row)}`;
    sets.set(key, [...(sets.get(key) ?? []), row]);
  }
  return [...sets.values()];
}

/** The date a row counts with; null if it is left out or its own date is not entered yet. */
function countedDate(a: Answers, row: DuplicateRow): string | null {
  const r = a.rows[row.line];
  if (r?.omit || r?.joinedOn === '') return null;
  return r?.joinedOn ?? baseDate(a, row);
}

/**
 * The listed lines that have to be different people for the rows of set to
 * be no duplicates; empty if none is one with the answers so far. An own
 * date can make a row the same as one of another set of its name.
 */
export function distinctLines(p: Preview, a: Answers, set: readonly DuplicateRow[]): number[] {
  const group = p.duplicates.filter((d) => d.group === set[0]?.group);
  const dates = set
    .filter((row) => {
      const date = countedDate(a, row);
      return date !== null && (row.more || group.some((d) => d.line !== row.line && countedDate(a, d) === date));
    })
    .map((row) => countedDate(a, row));
  return group.filter((d) => dates.includes(countedDate(a, d))).map((d) => d.line);
}

export function areDistinct(a: Answers, lines: readonly number[]): boolean {
  return lines.length > 0 && lines.every((line) => a.rows[line]?.distinct);
}

/** Says of lines that they are different people, or takes it back. */
export function setDistinct(a: Answers, lines: readonly number[], on: boolean): Answers {
  const rows = { ...a.rows };
  for (const line of lines) {
    const { distinct: _, ...rest } = rows[line] ?? {};
    if (on) rows[line] = { ...rest, distinct: true };
    else if (Object.keys(rest).length > 0) rows[line] = rest;
    else delete rows[line];
  }
  return { ...a, rows };
}

/** Answers one row, null for no answer. The rows it was or is the same as are no longer said to be different people. */
export function answerRow(p: Preview, a: Answers, row: DuplicateRow, answer: RowAnswer | null): Answers {
  const rows = { ...a.rows };
  if (answer) rows[row.line] = answer;
  else delete rows[row.line];
  const next = { ...a, rows };
  const dates = [countedDate(a, row), countedDate(next, row), baseDate(a, row)];
  const touched = p.duplicates.filter((d) => d.group === row.group && (dates.includes(countedDate(a, d)) || baseDate(a, d) === baseDate(a, row)));
  return setDistinct(
    next,
    touched.map((d) => d.line),
    false,
  );
}

/** The groups with rows of the common date and of the file: another common date changes who is a duplicate of whom. */
export function mixedGroups(p: Preview): Set<number> {
  const shared = new Set(p.duplicates.filter((d) => d.shared).map((d) => d.group));
  return new Set(p.duplicates.filter((d) => !d.shared && shared.has(d.group)).map((d) => d.group));
}

/** Another common date; dropped tells whether answers to single rows went with it. */
export function answerDate(p: Preview, a: Answers, joinedOn: string): { answers: Answers; dropped: boolean } {
  const mixed = mixedGroups(p);
  const rows = { ...a.rows };
  let dropped = false;
  for (const d of p.duplicates) {
    if (!mixed.has(d.group) || !rows[d.line]) continue;
    delete rows[d.line];
    dropped = true;
  }
  return { answers: { ...a, joinedOn, rows }, dropped };
}

/** Whether err is the refusal to turn on details: a refused leaving date names no right. */
export function isEnableRefused(err: unknown): boolean {
  return (
    err instanceof ApiError &&
    err.status === 403 &&
    err.code === 'forbidden' &&
    isRecord(err.body) &&
    strings(err.body.rights).includes(RIGHT_CLUB_WRITE)
  );
}

/** Whether another answer can solve errors of the preview. */
export function answersCanHelp(p: Preview, a: Answers): boolean {
  return (
    (p.questions.postalCode !== null && a.fillPostal !== true) || openLines(p).length > 0 || p.errors.some((e) => e.code === 'namesake_in_register')
  );
}

/** The form field options; "" without an answer. */
export function answersJson(a: Answers): string {
  const rows = Object.entries(a.rows).map(([line, r]) => [
    line,
    r.omit ? { omit: true } : { ...(r.joinedOn !== undefined && { joined_on: r.joinedOn }), ...(r.distinct && { distinct: true }) },
  ]);
  const out = {
    ...(a.enable?.length && { enable: a.enable }),
    ...(a.joinedOn && { joined_on: a.joinedOn }),
    ...(a.fillPostal !== null && { fill_postal: a.fillPostal }),
    ...(a.fillPhone !== null && { fill_phone: a.fillPhone }),
    ...(rows.length > 0 && { rows: Object.fromEntries(rows) }),
  };
  return Object.keys(out).length > 0 ? JSON.stringify(out) : '';
}

const UPLOAD_TIMEOUT_MS = 60_000;
/** The core gives the AI 60 seconds (ai.CallTimeout); reading the file comes on top. */
const SUGGEST_TIMEOUT_MS = 90_000;

/** One multipart request below /api/v1/club-import; throws ApiError like apiCall. */
export async function postForm(path: string, form: FormData, signal?: AbortSignal, timeoutMs = UPLOAD_TIMEOUT_MS): Promise<unknown> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  const abort = () => controller.abort();
  signal?.addEventListener('abort', abort);
  try {
    let res: Response;
    try {
      res = await fetch(`${BASE}${path}`, {
        method: 'POST',
        headers: { Accept: 'application/json' },
        body: form,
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
      const err = isRecord(data) ? data : {};
      throw new ApiError(
        res.status,
        typeof err.error === 'string' ? err.error : 'http',
        isRecord(err.fields) ? (err.fields as Record<string, string>) : {},
        parseRetryAfter(res.headers?.get('Retry-After')),
        data,
      );
    }
    return data;
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener('abort', abort);
  }
}

/** The fields that say how to read the file: the separator of a CSV file, the sheet of a workbook. */
export function readFields(form: FormData, file: File, sep: Separator, sheet: number) {
  if (isWorkbook(file)) form.append('sheet', String(sheet));
  else if (sep !== '') form.append('sep', sep);
}

function uploadForm(file: File, sep: Separator, sheet: number, mapping: Mapping | null, options: string, digest?: string): FormData {
  const form = new FormData();
  readFields(form, file, sep, sheet);
  if (mapping) form.append('mapping', JSON.stringify(mapping));
  if (options) form.append('options', options);
  if (digest) form.append('digest', digest);
  form.append('file', file, file.name);
  return form;
}

/** Checks sheet (of a workbook) of the file; without mapping the core suggests one. */
export async function previewImport(
  file: File,
  sep: Separator,
  sheet: number,
  mapping: Mapping | null,
  answers: Answers = noAnswers(),
): Promise<Preview> {
  return parsePreview(await postForm('/members/preview', uploadForm(file, sep, sheet, mapping, answersJson(answers))));
}

export interface ImportResult {
  created: number;
  updated: number;
  /** Rows already in the register or without a change. */
  skipped: number;
  /** Department memberships added. */
  departments: number;
}

/** Whether the preview allows an import: no errors and something to create or change. */
export function canImport(p: Preview): boolean {
  return p.invalid === 0 && (p.new > 0 || p.updated > 0 || p.departments > 0);
}

/**
 * Imports what the preview with digest showed. confirmNames is the number of
 * Preview.confirmNames once the person has confirmed it, 0 for none. 403 reauth_required without a fresh confirmation.
 */
export async function runImport(
  file: File,
  sep: Separator,
  sheet: number,
  mapping: Mapping,
  answers: Answers,
  digest: string,
  confirmNames = 0,
): Promise<ImportResult> {
  const form = uploadForm(file, sep, sheet, mapping, answersJson(answers), digest);
  if (confirmNames > 0) form.append('confirm_names', String(confirmNames));
  const data = await postForm('/members', form);
  if (!isRecord(data)) throw new ApiError(200, 'invalid_response');
  return { created: count(data.created), updated: count(data.updated), skipped: count(data.skipped), departments: count(data.departments) };
}

/** Whether the AI may suggest a mapping, and who would get the request. */
export interface SuggestStatus {
  available: boolean;
  /** May be empty; then the host names the provider. */
  recipient: string;
  host: string;
  /** ISO 3166 code or 'local' for a service in the club's own network. */
  country: string;
  thirdCountry: boolean;
}

/** Error codes of the AI suggestion with their own text. */
export const SUGGEST_ERRORS = ['ai_unavailable', 'ai_busy', 'ai_timeout', 'ai_failed'] as const;

export function parseSuggestStatus(v: unknown): SuggestStatus {
  if (!isRecord(v) || v.available !== true) return { available: false, recipient: '', host: '', country: '', thirdCountry: false };
  return {
    available: true,
    recipient: typeof v.recipient === 'string' ? v.recipient : '',
    host: typeof v.host === 'string' ? v.host : '',
    country: typeof v.country === 'string' ? v.country : '',
    thirdCountry: v.third_country === true,
  };
}

export async function getSuggestStatus(signal?: AbortSignal): Promise<SuggestStatus> {
  return parseSuggestStatus(await apiCall('GET', `${BASE}/suggestion`, undefined, signal));
}

/**
 * Asks the AI for a mapping of the file; nothing is stored. Without
 * headerConfirmed every header the core does not know goes out as a
 * placeholder. Only fields with a header of the file come back.
 */
export async function suggestMapping(
  file: File,
  sep: Separator,
  sheet: number,
  headerConfirmed: boolean,
  header: string[],
): Promise<Mapping> {
  const form = new FormData();
  readFields(form, file, sep, sheet);
  if (headerConfirmed) form.append('header_confirmed', 'true');
  form.append('file', file, file.name);
  const data = await postForm('/members/suggestion', form, undefined, SUGGEST_TIMEOUT_MS);
  if (!isRecord(data) || !isRecord(data.mapping)) throw new ApiError(200, 'invalid_response');
  const out: Mapping = {};
  for (const f of FIELDS) {
    const h = data.mapping[f];
    if (typeof h === 'string' && header.includes(h)) out[f] = h;
  }
  return out;
}

/** The stored state of the account, null without one (the core answers 200 null). */
export async function getWizard(signal?: AbortSignal): Promise<ImportChoice | null> {
  return parseChoice(await apiGetOrNull(`${BASE}/wizard`, signal));
}

export async function saveWizard(c: ImportChoice): Promise<void> {
  await apiCall('PUT', `${BASE}/wizard`, c);
}

/** Deletes the stored state; without one the core answers 204 as well. */
export async function deleteWizard(): Promise<void> {
  await apiCall('DELETE', `${BASE}/wizard`);
}
