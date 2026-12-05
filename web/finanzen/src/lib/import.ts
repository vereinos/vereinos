import { useCallback, useEffect, useRef, useState } from 'react';
import type { TFunction } from 'i18next';
import { ApiError, api } from './api';
import { formatTime } from './format';
import type { ImportDraft } from './import-draft';
import {
  IMPORT_ANSWER_CODES,
  IMPORT_FIELDS,
  IMPORT_FILE_CODES,
  IMPORT_ROW_CODES,
  type ImportAccount,
  type ImportColumnField,
  type ImportItem,
  type ImportMapping,
  type ImportPreview,
  type ImportRef,
  type ImportRowError,
  type ImportTarget,
} from '@/types';

/** The help pages of the import. */
export const IMPORT_HELP = '/hilfe/finanzen-import';
export const IMPORT_MAP_HELP = '/hilfe/finanzen-import-zuordnen';

/** The largest file the server reads (importcsv.MaxBytes): 1 MiB. */
export const MAX_IMPORT_BYTES = 1 << 20;

/** How long the wizard waits after a change before it asks for a preview. */
export const PREVIEW_DELAY_MS = 800;

/** After this many answers 429 in a row the wizard stops and offers "Erneut versuchen". */
export const MAX_BUSY_TRIES = 3;

/** At most this many patterns, each 1 to 60 characters (importcsv). */
export const MAX_PATTERNS = 100;
export const MAX_CONTAINS = 60;

/** The steps of the wizard. */
export const STEPS = ['file', 'columns', 'accounts', 'categories', 'preview', 'balances', 'commit'] as const;
export type StepName = (typeof STEPS)[number];

/** The bytes of a file as base64, without a data: URL or a copy outside this page. */
export function base64Of(bytes: Uint8Array): string {
  let binary = '';
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  return btoa(binary);
}

// Embeddings, overrides and isolates (U+202A–U+202E, U+2066–U+2069): a PDI of the cell would end the isolation early.
const BIDI_CONTROLS = /[\u202A-\u202E\u2066-\u2069]/g;

/**
 * A text of the file isolated for a place that cannot hold <bdi> (an
 * option, a label): FSI … PDI around the text without its own bidi
 * controls, so nothing inside turns the text around it.
 */
export function isolate(s: string): string {
  return `⁨${s.replace(BIDI_CONTROLS, '')}⁩`;
}

/** Header texts as the server compares them: trimmed, without regard to case. */
export const fold = (s: string) => s.trim().toLowerCase();

/** Common headers of an Excel cash book, by field (German and English). */
const SUGGESTIONS: Record<ImportColumnField, string[]> = {
  date: ['datum', 'date', 'buchungstag', 'tag'],
  text: ['text', 'buchungstext', 'verwendungszweck', 'beschreibung', 'description'],
  amount: ['betrag', 'amount', 'betrag eur', 'betrag (eur)'],
  income: ['einnahme', 'einnahmen', 'income'],
  expense: ['ausgabe', 'ausgaben', 'expense', 'expenses'],
  account: ['konto', 'account', 'kasse'],
  category: ['kategorie', 'category', 'buchungsart'],
  doc_no: ['beleg', 'beleg-nr.', 'beleg-nr', 'belegnr', 'belegnummer', 'receipt'],
};

/** The headers of columns a person can choose: each text once, none empty. */
export function choosable(columns: readonly string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const c of columns) {
    const f = fold(c);
    if (f === '' || seen.has(f)) continue;
    seen.add(f);
    out.push(c);
  }
  return out;
}

/** The suggested header of every field found among columns. */
export function suggest(columns: readonly string[]): Partial<Record<ImportColumnField, string>> {
  const out: Partial<Record<ImportColumnField, string>> = {};
  for (const [field, names] of Object.entries(SUGGESTIONS) as [ImportColumnField, string[]][]) {
    const hit = columns.find((c) => names.includes(fold(c)));
    if (hit !== undefined) out[field] = hit;
  }
  return out;
}

/** The draft with the suggestions for every field still empty; split when income and expense are found and amount is not. */
export function withSuggestions(d: ImportDraft, columns: readonly string[]): ImportDraft {
  const s = suggest(columns);
  const next = { ...d, columns: { ...d.columns } };
  for (const [f, v] of Object.entries(s) as [ImportColumnField, string][]) if (next.columns[f] === '') next.columns[f] = v;
  if (d.columns.amount === '' && d.columns.income === '' && !s.amount && s.income && s.expense) next.amount_mode = 'split';
  return next;
}

/** The fields the mapping uses in the mode of the draft. */
export function usedFields(d: ImportDraft): ImportColumnField[] {
  const money: ImportColumnField[] = d.amount_mode === 'signed' ? ['amount'] : ['income', 'expense'];
  return ['date', 'text', ...money, 'account', 'category', 'doc_no'];
}

/** What is missing or twice among the columns: the i18n keys with the field, empty when the step is complete. */
export function columnProblems(d: ImportDraft): { field: ImportColumnField; key: string }[] {
  const out: { field: ImportColumnField; key: string }[] = [];
  const required: ImportColumnField[] = ['date', 'text', ...(d.amount_mode === 'signed' ? (['amount'] as const) : (['income', 'expense'] as const))];
  for (const f of required) if (d.columns[f] === '') out.push({ field: f, key: 'import.columns.missing' });
  const seen = new Map<string, ImportColumnField>();
  for (const f of usedFields(d)) {
    const v = fold(d.columns[f]);
    if (v === '') continue;
    if (seen.has(v)) out.push({ field: f, key: 'import.columns.twice' });
    else seen.set(v, f);
  }
  return out;
}

/**
 * The draft with every column as the header of the file spells it: a
 * name that differs only in case takes the spelling of the file, a name
 * the header lacks becomes none. The draft and the fields then agree,
 * and "keine" stays choosable.
 */
export function withColumnsOf(d: ImportDraft, columns: readonly string[]): ImportDraft {
  const options = choosable(columns);
  let changed = false;
  const next = { ...d.columns };
  for (const f of Object.keys(next) as ImportColumnField[]) {
    if (next[f] === '') continue;
    const hit = options.find((c) => fold(c) === fold(next[f])) ?? '';
    if (hit !== next[f]) {
      next[f] = hit;
      changed = true;
    }
  }
  return changed ? { ...d, columns: next } : d;
}

/** How many fields of the draft or the suggestions find their column among columns: how much a line looks like a header. */
export function headerHits(d: ImportDraft, columns: readonly string[]): number {
  const folded = new Set(columns.map(fold));
  const own = Object.values(d.columns).filter((c) => c !== '' && folded.has(fold(c))).length;
  return Math.max(own, Object.keys(suggest(columns)).length);
}

/** A target with everything the server needs. */
export function complete(t: ImportTarget | null | undefined): t is ImportTarget {
  return !!t && ('skip' in t || 'transfer' in t || (t.category_id !== '' && !!t.area));
}

// Header texts no file has: a first preview with them answers column_missing with the header of the file.
const PROBE_COLUMNS = { date: 'vos:date', text: 'vos:text', amount: 'vos:amount' };

/**
 * The mapping the server gets for the draft, always one it accepts
 * (no 400): while the columns are incomplete a probe that brings the
 * header back (422 column_missing), while no account is chosen a
 * placeholder (the first account) so the preview brings the texts of the
 * columns account and category; its errors stay hidden until the
 * preview step.
 */
export function apiMapping(d: ImportDraft, placeholder: string): ImportMapping {
  const base = { header_line: d.header_line, decimal: d.decimal };
  if (columnProblems(d).length > 0) return { ...base, columns: PROBE_COLUMNS, account_id: placeholder };
  const columns: ImportMapping['columns'] = { date: d.columns.date, text: d.columns.text };
  for (const f of usedFields(d)) if (d.columns[f] !== '') columns[f] = d.columns[f];
  const m: ImportMapping = { ...base, columns };
  if (columns.account) {
    const chosen = d.accounts.filter(([, a]) => a !== '');
    // "" matches no text of the column, only an empty cell.
    m.accounts = Object.fromEntries(chosen.length > 0 ? chosen : [['', placeholder]]);
  } else {
    m.account_id = d.account_id || placeholder;
  }
  if (columns.category) {
    const cats = d.categories.filter(([, t]) => complete(t));
    if (cats.length > 0) m.categories = Object.fromEntries(cats);
  }
  const patterns = d.patterns.filter((p) => p.contains.trim() !== '' && complete(p.target)) as { contains: string; target: ImportTarget }[];
  if (patterns.length > 0) m.patterns = patterns;
  if (d.lines.length > 0) m.lines = d.lines;
  return m;
}

/** The end balances as cents for the server; a field empty or not a number is left out. */
export function endBalances(d: ImportDraft, parse: (accountId: string, text: string) => number | null): Record<string, number> {
  const out: [string, number][] = [];
  for (const [id, text] of d.ends) {
    const c = parse(id, text);
    if (c !== null) out.push([id, c]);
  }
  return Object.fromEntries(out);
}

/** Puts lines under target: they leave every other group, an empty group goes. */
export function assignLines(groups: ImportDraft['lines'], lines: readonly number[], target: ImportTarget): ImportDraft['lines'] {
  const set = new Set(lines);
  const rest = groups.map((g) => ({ ...g, lines: g.lines.filter((l) => !set.has(l)) })).filter((g) => g.lines.length > 0);
  return [...rest, { lines: [...set].sort((a, b) => a - b), target }];
}

/** How the preview counts: entries (every half of a transfer is one), transfers (pairs, or one alone with its counter account). */
export function counts(p: ImportPreview): { entries: number; transfers: number; skipped: number; errors: number } {
  const transfers = p.items.filter((i) => i.kind === 'TRANSFER_OUT' || (i.kind === 'TRANSFER_IN' && !i.pair_line)).length;
  return { entries: p.items.length, transfers, skipped: p.skipped.length, errors: p.error_count };
}

/** The errors of rows (and the file), without those of the accounts the step of the end balances shows. */
export function rowErrors(errors: readonly ImportRowError[]): ImportRowError[] {
  return errors.filter((e) => e.line > 0 || e.field === 'file');
}

export function accountErrors(errors: readonly ImportRowError[]): ImportRowError[] {
  return errors.filter((e) => e.line === 0 && e.field !== 'file');
}

/** One line of the list: what the preview says about it. */
export interface PreviewLine {
  line: number;
  item?: ImportItem;
  skipped?: 'no_amount' | 'skip';
  errors: ImportRowError[];
}

/** Every line the preview names, by line. */
export function previewLines(p: ImportPreview, errors: readonly ImportRowError[]): PreviewLine[] {
  const by = new Map<number, PreviewLine>();
  const at = (line: number) => {
    let l = by.get(line);
    if (!l) by.set(line, (l = { line, errors: [] }));
    return l;
  };
  for (const it of p.items) at(it.line).item = it;
  for (const s of p.skipped) at(s.line).skipped = s.reason;
  for (const e of errors) if (e.line > 0) at(e.line).errors.push(e);
  return [...by.values()].sort((a, b) => a.line - b.line);
}

/** The text of an error of a row: "Zeile 27 · Kategorie: …". */
export function rowErrorText(t: TFunction, e: ImportRowError): string {
  const code = (IMPORT_ROW_CODES as readonly string[]).includes(e.code) ? t(`import.code.${e.code}`) : t('import.code.other', { code: e.code });
  const field = (IMPORT_FIELDS as readonly string[]).includes(e.field) ? t(`import.field.${e.field}`) : e.field;
  return e.line > 0 ? t('import.preview.errorLine', { line: e.line, field, code }) : t('import.preview.errorFile', { field, code });
}

/** The day and time of an earlier import of the same file. */
export function alreadyText(t: TFunction, lang: string, ref: ImportRef): string {
  return t('import.answer.already_imported', { at: formatTime(ref.created_at, lang) });
}

/** The accounts of end_balance_mismatch, if the body names them. */
export function mismatchAccounts(e: unknown): ImportAccount[] | null {
  if (!(e instanceof ApiError) || e.code !== 'end_balance_mismatch' || !Array.isArray(e.body?.accounts)) return null;
  return e.body.accounts as ImportAccount[];
}

/** The errors of import_invalid, if the body names them. */
export function invalidErrors(e: unknown): { errors: ImportRowError[]; count: number } | null {
  if (!(e instanceof ApiError) || e.code !== 'import_invalid' || !Array.isArray(e.body?.errors)) return null;
  return { errors: e.body.errors as ImportRowError[], count: typeof e.body.error_count === 'number' ? e.body.error_count : 0 };
}

/** The header of the file of 422 invalid_file column_missing or column_duplicate, null for any other answer. */
export function fileColumns(e: unknown): string[] | null {
  if (!(e instanceof ApiError) || e.code !== 'invalid_file' || !Array.isArray(e.body?.columns)) return null;
  return (e.body.columns as unknown[]).filter((c): c is string => typeof c === 'string');
}

/** What keeps the accounts from being complete for the values of preview, as an i18n key; null when every value has a chosen account. */
export function accountsProblem(d: ImportDraft, preview: ImportPreview | null): string | null {
  const p = placeholderProblem(d, preview);
  if (p || d.columns.account === '') return p;
  if (!preview) return 'import.need.wait';
  const chosen = new Map(d.accounts);
  return preview.values.accounts.every((v) => chosen.get(v.value)) ? null : 'import.need.accounts';
}

/**
 * Whether apiMapping would put the placeholder in for the accounts (no
 * account chosen at all, or a column account empty in every row), as an
 * i18n key; null when it would not. A value left without an account is
 * no such case: its rows come back as unknown_account and book nothing.
 */
export function placeholderProblem(d: ImportDraft, preview: ImportPreview | null): string | null {
  if (d.columns.account === '') return d.account_id ? null : 'import.need.accounts';
  if (preview && preview.values.accounts.length === 0) return 'import.need.accountColumnEmpty';
  return d.accounts.some(([, a]) => a !== '') ? null : 'import.need.accounts';
}

/** A failure that may pass by itself (offline, the server, a timeout): "Erneut versuchen" helps, a change of the mapping does not. */
export function isTransient(e: unknown): boolean {
  if (!(e instanceof ApiError)) return true;
  return e.status === 0 || e.status >= 500 || e.code === 'import_timeout';
}

/** The answer is the probe's own: columns missing that the wizard asked for on purpose. */
export function isProbeAnswer(e: unknown): boolean {
  return e instanceof ApiError && e.code === 'invalid_file' && e.body?.code === 'column_missing';
}

/** The text of a failed preview or import, with what its body says; null when the caller shows it otherwise. */
export function failureText(t: TFunction, lang: string, e: unknown, retryIn?: number): string {
  if (!(e instanceof ApiError)) return t('error.save');
  if (e.status === 0) return t('error.offline');
  if (e.status === 413) return t('import.answer.too_large');
  const code = e.code ?? '';
  if (code === 'invalid_file') {
    const fc = typeof e.body?.code === 'string' && (IMPORT_FILE_CODES as readonly string[]).includes(e.body.code) ? e.body.code : 'other';
    const field = typeof e.body?.field === 'string' && (IMPORT_FIELDS as readonly string[]).includes(e.body.field) ? t(`import.field.${e.body.field}`) : '';
    const reason = t(`import.fileCode.${fc}`, { field });
    const line = typeof e.body?.line === 'number' && e.body.line > 0 ? e.body.line : 0;
    return line ? t('import.answer.invalid_file_line', { reason, line }) : t('import.answer.invalid_file', { reason });
  }
  if (code === 'already_imported') {
    const at = typeof e.body?.created_at === 'string' ? e.body.created_at : '';
    return t('import.answer.already_imported', { at: at ? formatTime(at, lang) : '' });
  }
  if (code === 'import_busy') return t('import.answer.import_busy', { count: retryIn ?? e.retryAfter ?? 5 });
  if ((IMPORT_ANSWER_CODES as readonly string[]).includes(code)) return t(`import.answer.${code}`);
  if (e.status === 403) return t('error.forbidden');
  if (e.status === 400) return t('import.answer.invalid');
  return t('error.save');
}

/** What the preview hook knows. */
export interface PreviewState {
  /** The last answer 200 for the input now, null while none or after a change. */
  answer: ImportPreview | null;
  /** The last answer 200 of this file, even for an older input: for columns and values while a new one runs. */
  last: ImportPreview | null;
  /** The header of the file from the last answer that had one. */
  columns: string[] | null;
  /** The failure of the last call for the input now. */
  error: unknown;
  /** A change waits or a call runs. */
  pending: boolean;
  /** Seconds until the next try after 429 import_busy. */
  busyWait: number | null;
  /** Three answers 429 in a row: the wizard waits for "Erneut versuchen". */
  busyStopped: boolean;
  /** The input of the last answer that was the current one then. */
  settledKey: string;
}

export interface PreviewInput {
  year: number;
  file: string;
  mapping: ImportMapping;
  ends: Record<string, number>;
}

const EMPTY: PreviewState = { answer: null, last: null, columns: null, error: null, pending: false, busyWait: null, busyStopped: false, settledKey: '' };

/**
 * The preview of the import, run after every change of input: debounced
 * (PREVIEW_DELAY_MS), at most one call at a time, an answer for an older
 * input never shown as the current one. 429 import_busy waits its
 * Retry-After and tries again, up to MAX_BUSY_TRIES, then retry() starts
 * again. input null (no file) clears everything; fileKey tells files
 * apart, so a new one forgets columns and values of the old.
 */
export function useImportPreview(input: PreviewInput | null, fileKey: string): PreviewState & { retry: () => void; settled: boolean } {
  const [state, setState] = useState<PreviewState>(EMPTY);
  const key = input ? JSON.stringify(input) : '';
  const current = useRef({ key, input });
  current.current = { key, input };
  const running = useRef(false);
  const again = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const busyTries = useRef(0);
  const file = useRef(fileKey);
  const alive = useRef(true);

  const run = useCallback(async () => {
    timer.current = null;
    if (running.current) {
      again.current = true;
      return;
    }
    const { key: k, input: inp } = current.current;
    if (!inp) return;
    running.current = true;
    const forFile = file.current;
    let busy: number | null = null;
    try {
      const p = await api.importPreview(inp.year, inp.file, inp.mapping, inp.ends);
      busyTries.current = 0;
      if (forFile === file.current) {
        setState((s) => ({
          ...s,
          last: p,
          columns: p.columns,
          ...(k === current.current.key ? { answer: p, error: null, busyWait: null, busyStopped: false, settledKey: k } : {}),
        }));
      }
    } catch (e) {
      const cols = fileColumns(e);
      if (e instanceof ApiError && e.code === 'import_busy') {
        busyTries.current++;
        busy = e.retryAfter ?? 5;
      } else {
        busyTries.current = 0;
      }
      if (forFile === file.current) {
        const stopped = busy !== null && busyTries.current >= MAX_BUSY_TRIES;
        setState((s) => ({
          ...s,
          ...(cols ? { columns: cols } : {}),
          ...(k === current.current.key ? { answer: null, error: e, busyWait: stopped ? null : busy, busyStopped: stopped, settledKey: busy === null ? k : '' } : {}),
        }));
      }
    } finally {
      running.current = false;
    }
    // Left the page meanwhile: no more calls.
    if (!alive.current || !current.current.input) return;
    const stale = k !== current.current.key;
    if (again.current || stale) {
      again.current = false;
      // After 429 the next call waits its Retry-After, whatever the input.
      if (!timer.current) {
        if (busy !== null) timer.current = setTimeout(() => void run(), busy * 1000);
        else void run();
      }
      return;
    }
    if (busy !== null && busyTries.current < MAX_BUSY_TRIES) {
      timer.current = setTimeout(() => void run(), busy * 1000);
      return;
    }
    setState((s) => ({ ...s, pending: false }));
  }, []);

  useEffect(() => {
    if (file.current !== fileKey) {
      file.current = fileKey;
      busyTries.current = 0;
      setState(EMPTY);
    }
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    if (!key) {
      setState(EMPTY);
      return;
    }
    busyTries.current = 0;
    // An error of the input before is no longer true: it goes until the new answer.
    setState((s) => ({ ...s, pending: true, answer: null, error: null, busyWait: null, busyStopped: false }));
    timer.current = setTimeout(() => void run(), PREVIEW_DELAY_MS);
  }, [key, fileKey, run]);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      if (timer.current) clearTimeout(timer.current);
      timer.current = null;
      file.current = '';
    };
  }, []);

  const retry = useCallback(() => {
    busyTries.current = 0;
    setState((s) => ({ ...s, pending: true, busyStopped: false, busyWait: null, error: null }));
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    void run();
  }, [run]);

  // Settled: the answer (or failure) shown is the one for the input of this render.
  return { ...state, retry, settled: key !== '' && !state.pending && state.settledKey === key };
}
