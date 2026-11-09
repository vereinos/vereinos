// The export of the member list (/api/v1/club-export, docs/export.md): a
// wizard picks kind, columns, filter and format; the browser downloads the
// file after a fresh confirmation. "Later" keeps the choice per account,
// so the desk can offer to continue (source core.export).
import { ADMIN_PATH } from './admin';
import { apiCall, apiGetOrNull } from './api';

const BASE = '/api/v1/club-export';

export const EXPORT_PATH = `${ADMIN_PATH}/export`;
/** The desk source of the wizard; its card has "Not now". */
export const EXPORT_SOURCE = 'core.export';

export const COLUMNS = ['given_name', 'family_name', 'joined_on', 'left_on', 'status', 'id'] as const;
export type Column = (typeof COLUMNS)[number];
/** As few as make sense; the ID only on request. */
export const DEFAULT_COLUMNS: readonly Column[] = ['given_name', 'family_name', 'status'];

export const STATUSES = ['active', 'left', 'all'] as const;
export type Status = (typeof STATUSES)[number];

export const FORMATS = ['csv', 'json', 'vcard'] as const;
export type Format = (typeof FORMATS)[number];

export const SEPARATORS = [';', ','] as const;
export type Separator = (typeof SEPARATORS)[number];

/** Kind of data, columns and filter, format. */
export const STEPS = 3;

/** The choices of the wizard; also what "Later" stores. */
export interface ExportChoice {
  kind: 'members';
  step: number;
  columns: Column[];
  status: Status;
  format: Format;
  sep: Separator;
}

/** A new wizard: the smallest preselection, ";" for German spreadsheets. */
export function defaultChoice(language: string): ExportChoice {
  return {
    kind: 'members',
    step: 0,
    columns: [...DEFAULT_COLUMNS],
    status: 'active',
    format: 'csv',
    sep: language.split('-')[0] === 'de' ? ';' : ',',
  };
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/** Reads a stored state; null for anything this version does not know. */
export function parseChoice(v: unknown): ExportChoice | null {
  if (!isRecord(v) || v.kind !== 'members') return null;
  const { step, columns, status, format, sep } = v;
  if (typeof step !== 'number' || !Number.isInteger(step) || step < 0 || step >= STEPS) return null;
  if (!Array.isArray(columns) || !columns.every((c) => COLUMNS.includes(c as Column))) return null;
  if (new Set(columns).size !== columns.length) return null;
  if (!STATUSES.includes(status as Status) || !FORMATS.includes(format as Format) || !SEPARATORS.includes(sep as Separator)) {
    return null;
  }
  return {
    kind: 'members',
    step,
    columns: columns as Column[],
    status: status as Status,
    format: format as Format,
    sep: sep as Separator,
  };
}

/** The columns in their usual order, whatever order they were ticked in. */
export function ordered(columns: readonly Column[]): Column[] {
  return COLUMNS.filter((c) => columns.includes(c));
}

/** The query of a download; vCard ignores the separator, CSV needs it. */
export function exportQuery(c: ExportChoice): string {
  const q = new URLSearchParams({ format: c.format, columns: ordered(c.columns).join(','), status: c.status });
  if (c.format === 'csv') q.set('sep', c.sep);
  return q.toString();
}

export function downloadUrl(c: ExportChoice): string {
  return `${BASE}/members?${exportQuery(c)}`;
}

/** 204 if the download would start; 403 reauth_required without a fresh confirmation. */
export async function checkDownload(c: ExportChoice): Promise<void> {
  await apiCall('GET', `${BASE}/members/check?${exportQuery(c)}`);
}

/** The stored state of the account, null without one (the core answers 200 null). */
export async function getWizard(signal?: AbortSignal): Promise<ExportChoice | null> {
  return parseChoice(await apiGetOrNull(`${BASE}/wizard`, signal));
}

export async function saveWizard(c: ExportChoice): Promise<void> {
  await apiCall('PUT', `${BASE}/wizard`, { ...c, columns: ordered(c.columns) });
}

/** Deletes the stored state; without one the core answers 204 as well. */
export async function deleteWizard(): Promise<void> {
  await apiCall('DELETE', `${BASE}/wizard`);
}
