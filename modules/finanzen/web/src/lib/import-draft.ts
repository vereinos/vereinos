import { AREAS, IMPORT_COLUMN_FIELDS, type ImportColumnField, type ImportTarget } from '@/types';

/**
 * The draft of the import wizard (F2b-ii) in sessionStorage of this tab,
 * one per year: the step, the mapping, the stated end balances as typed
 * and the SHA-256 of the file. Never the file, never a row of it, never a
 * preview. It holds old texts of the columns account and category and
 * own text patterns; "Jetzt nicht" and a finished import delete it, and
 * it ends with the tab. Storage may be off (private mode): then the draft
 * holds for the page only.
 */
const PREFIX = 'finanzen.import.draft.';

/** The keys this file writes, for no-fixed-colors.test.ts. */
export const DRAFT_KEY_PATTERN = /^finanzen\.import\.draft\.\d{4}$/;

export interface ImportDraft {
  step: number;
  /** The SHA-256 of the file the mapping was made for, '' before one. */
  file_sha256: string;
  header_line: number;
  /** One column with a sign, or income and expense apart. */
  amount_mode: 'signed' | 'split';
  decimal: ',' | '.';
  /** The header text of each field, '' for none. */
  columns: Record<ImportColumnField, string>;
  /** The account of every row without a column account. */
  account_id: string;
  /** Text of the column account → account ID, as pairs (a text of the file is never a key of an object here). */
  accounts: [string, string][];
  /** Old category → target, as pairs. */
  categories: [string, ImportTarget][];
  patterns: { contains: string; target: ImportTarget | null }[];
  lines: { lines: number[]; target: ImportTarget }[];
  /** Account ID → end balance as typed. */
  ends: [string, string][];
}

export function emptyDraft(): ImportDraft {
  return {
    step: 1,
    file_sha256: '',
    header_line: 1,
    amount_mode: 'signed',
    decimal: ',',
    columns: Object.fromEntries(IMPORT_COLUMN_FIELDS.map((f) => [f, ''])) as Record<ImportColumnField, string>,
    account_id: '',
    accounts: [],
    categories: [],
    patterns: [],
    lines: [],
    ends: [],
  };
}

const str = (v: unknown, max = 200): v is string => typeof v === 'string' && v.length <= max;
const id = (v: unknown): v is string => str(v, 64);

/** A target as the server takes it, or null for anything else. */
export function cleanTarget(v: unknown): ImportTarget | null {
  if (typeof v !== 'object' || v === null) return null;
  const t = v as Record<string, unknown>;
  if (t.skip === true) return { skip: true };
  if (typeof t.transfer === 'object' && t.transfer !== null) {
    const c = (t.transfer as Record<string, unknown>).counter_account_id;
    return id(c) && c !== '' ? { transfer: { counter_account_id: c } } : { transfer: {} };
  }
  if (id(t.category_id) && t.category_id !== '' && (AREAS as readonly unknown[]).includes(t.area)) {
    const out: ImportTarget = { category_id: t.category_id, area: t.area as (typeof AREAS)[number] };
    if (id(t.cost_center_id) && t.cost_center_id !== '') out.cost_center_id = t.cost_center_id;
    return out;
  }
  return null;
}

function pairs<T>(v: unknown, value: (x: unknown) => T | null, max: number): [string, T][] {
  if (!Array.isArray(v)) return [];
  const out: [string, T][] = [];
  for (const p of v.slice(0, max)) {
    if (!Array.isArray(p) || !str(p[0])) continue;
    const x = value(p[1]);
    if (x !== null) out.push([p[0], x]);
  }
  return out;
}

/** Only what a draft may hold passes, whatever the storage holds. */
export function cleanDraft(v: unknown): ImportDraft | null {
  if (typeof v !== 'object' || v === null) return null;
  const d = v as Record<string, unknown>;
  const base = emptyDraft();
  const columns = (typeof d.columns === 'object' && d.columns !== null ? d.columns : {}) as Record<string, unknown>;
  for (const f of IMPORT_COLUMN_FIELDS) if (str(columns[f])) base.columns[f] = columns[f];
  return {
    step: Number.isInteger(d.step) && (d.step as number) >= 1 && (d.step as number) <= 7 ? (d.step as number) : 1,
    file_sha256: typeof d.file_sha256 === 'string' && /^[0-9a-f]{64}$/.test(d.file_sha256) ? d.file_sha256 : '',
    header_line: Number.isInteger(d.header_line) && (d.header_line as number) >= 1 && (d.header_line as number) <= 100 ? (d.header_line as number) : 1,
    amount_mode: d.amount_mode === 'split' ? 'split' : 'signed',
    decimal: d.decimal === '.' ? '.' : ',',
    columns: base.columns,
    account_id: id(d.account_id) ? d.account_id : '',
    accounts: pairs(d.accounts, (x) => (id(x) ? x : null), 100),
    categories: pairs(d.categories, cleanTarget, 1000),
    patterns: (Array.isArray(d.patterns) ? d.patterns : [])
      .slice(0, 100)
      .filter((p): p is Record<string, unknown> => typeof p === 'object' && p !== null && str(p.contains, 60))
      .map((p) => ({ contains: p.contains as string, target: cleanTarget(p.target) })),
    lines: (Array.isArray(d.lines) ? d.lines : [])
      .slice(0, 1000)
      .map((g) => (typeof g === 'object' && g !== null ? (g as Record<string, unknown>) : {}))
      .map((g) => ({
        lines: (Array.isArray(g.lines) ? g.lines : []).filter((l): l is number => Number.isInteger(l) && l >= 1 && l <= 100_000),
        target: cleanTarget(g.target),
      }))
      .filter((g): g is { lines: number[]; target: ImportTarget } => g.lines.length > 0 && g.target !== null),
    ends: pairs(d.ends, (x) => (str(x, 30) ? x : null), 100),
  };
}

// Only where the storage refuses: the page keeps the draft until it closes.
const memory = new Map<number, ImportDraft>();

export function loadDraft(year: number): ImportDraft | null {
  try {
    const raw = window.sessionStorage.getItem(PREFIX + year);
    if (raw) return cleanDraft(JSON.parse(raw));
  } catch {
    // Storage off or the draft broken: as without one.
  }
  return memory.get(year) ?? null;
}

export function saveDraft(year: number, d: ImportDraft): void {
  const clean = cleanDraft(d) ?? emptyDraft();
  try {
    window.sessionStorage.setItem(PREFIX + year, JSON.stringify(clean));
  } catch {
    memory.set(year, clean);
  }
}

export function clearDraft(year: number): void {
  memory.delete(year);
  try {
    window.sessionStorage.removeItem(PREFIX + year);
  } catch {
    // Nothing kept.
  }
}
