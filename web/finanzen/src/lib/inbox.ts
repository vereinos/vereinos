import { useQuery } from '@tanstack/react-query';
import type { TFunction } from 'i18next';
import type {
  BookInboxBody,
  CoreSource,
  CutoffChange,
  Disconnected,
  FetchResult,
  IgnoreReason,
  InboxCandidates,
  InboxDecision,
  InboxItem,
  InboxPage,
  InboxProposal,
  InboxSource,
  InboxSources,
  InboxSummary,
  InboxState,
  LedgerName,
} from '@/types';
import { INBOX_STATES, REOPEN_WHY, UNLINK_WHY } from '@/types';
import { ApiError, request } from './api';
import { errorKey } from './errors';
import type { Permissions } from './rights';

/** The help pages of the ledger inbox (docs/hilfe/<lang>/). */
export const INBOX_HELP = '/hilfe/finanzen-eingangskorb';
export const DECIDE_HELP = '/hilfe/finanzen-eingangskorb-entscheiden';
export const LINK_HELP = '/hilfe/finanzen-eingangskorb-verknuepfen';
export const DISCONNECT_HELP = '/hilfe/finanzen-eingangskorb-trennen';

/** How many proposals a page of the list loads. */
export const INBOX_PAGE = 50;

export const inboxApi = {
  sources: () => request<InboxSources>('GET', '/api/inbox/sources'),
  summary: () => request<InboxSummary>('GET', '/api/inbox/summary'),
  connect: (module: string, cutoffOn: string) => request<InboxSource>('POST', '/api/inbox/sources', { module, cutoff_on: cutoffOn }),
  /** One source, or every connected one without module; answers within about 30 s. */
  fetch: async (module?: string) =>
    (await request<{ results: FetchResult[] | null }>('POST', '/api/inbox/fetch', module ? { module } : {})).results ?? [],
  list: (f: InboxFilter, after?: number) => request<InboxPage>('GET', `/api/inbox?${listQuery(f, after)}`),
  proposal: (n: number) => request<InboxProposal>('GET', `/api/inbox/${n}`),
  book: (n: number, body: BookInboxBody) => request<InboxDecision>('POST', `/api/inbox/${n}/book`, body),
  candidates: (n: number, q: CandidateQuery) => request<InboxCandidates>('GET', `/api/inbox/${n}/candidates?${candidateParams(q)}`),
  match: (n: number, payloadSha256: string, entryId: string) =>
    request<InboxDecision>('POST', `/api/inbox/${n}/match`, { payload_sha256: payloadSha256, entry_id: entryId }),
  ignore: (n: number, payloadSha256: string, reason: IgnoreReason) =>
    request<InboxDecision>('POST', `/api/inbox/${n}/ignore`, { payload_sha256: payloadSha256, reason }),
  conflict: (n: number, conflictSha256: string, decision: 'keep' | 'ignore') =>
    request<InboxDecision>('POST', `/api/inbox/${n}/conflict`, { conflict_sha256: conflictSha256, decision }),
  /** With preview the counts of the change, nothing changed. */
  cutoff: (module: string, cutoffOn: string, preview: boolean) =>
    request<CutoffChange>('POST', `/api/inbox/sources/${encodeURIComponent(module)}/cutoff`, { cutoff_on: cutoffOn, preview }),
  /** The body is empty JSON: every POST of the module is JSON. */
  reopen: (n: number) => request<InboxDecision>('POST', `/api/inbox/${n}/reopen`, {}),
  unlink: (n: number) => request<InboxDecision>('POST', `/api/inbox/${n}/unlink`, {}),
  /** open is the number of open proposals the question named; another one answers 409 source_changed with the number now. */
  disconnect: (module: string, open: number) => request<Disconnected>('POST', `/api/inbox/sources/${encodeURIComponent(module)}/disconnect`, { open }),
};

// Texts of the sources are data of the club: gone with the page (gcTime 0).
export const inboxKeys = {
  all: ['inbox'] as const,
  sources: ['inbox', 'sources'] as const,
  summary: ['inbox', 'summary'] as const,
  list: (f: InboxFilter) => ['inbox', 'list', f.source, f.state, f.year, f.conflict] as const,
  proposal: (n: number) => ['inbox', 'one', n] as const,
};

/** What the search for an entry to link asks for (GET /api/inbox/{n}/candidates). */
export interface CandidateQuery {
  from: string;
  to: string;
  q: string;
  limit: number;
}

/** How many candidates a search shows first, and at most ("Mehr laden" adds a page up to it). */
export const CANDIDATES_PAGE = 20;
export const CANDIDATES_MAX = 50;
/** The longest text of the search, as the server takes it. */
export const CANDIDATE_TEXT_MAX = 60;

/** iso moved by days, as an ISO day. */
function addDays(iso: string, days: number): string {
  const [y, m, d] = iso.split('-').map(Number) as [number, number, number];
  return new Date(Date.UTC(y, m - 1, d + days)).toISOString().slice(0, 10);
}

/** The search as it starts: the day of the entry −30/+60 days, as the server without from and to, no text. */
export function candidateQueryOf(p: Pick<InboxProposal, 'date'>): CandidateQuery {
  return { from: addDays(p.date, -30), to: addDays(p.date, 60), q: '', limit: CANDIDATES_PAGE };
}

/** The query string of q; an empty text stays out. */
export function candidateParams(q: CandidateQuery): string {
  const out = new URLSearchParams({ from: q.from, to: q.to, limit: String(q.limit) });
  if (q.q.trim()) out.set('q', q.q.trim());
  return out.toString();
}

/** The checks of the search as i18n keys: both days, from not after to, at most 366 days apart, the text at most 60 characters. */
export function checkCandidateQuery(q: CandidateQuery): Partial<Record<'from' | 'to' | 'q', string>> {
  const e: Partial<Record<'from' | 'to' | 'q', string>> = {};
  const day = /^\d{4}-\d{2}-\d{2}$/;
  if (!day.test(q.from)) e.from = 'inbox.link.need.from';
  if (!day.test(q.to)) e.to = 'inbox.link.need.to';
  else if (!e.from && q.to < q.from) e.to = 'inbox.link.need.toBeforeFrom';
  else if (!e.from && addDays(q.from, 366) < q.to) e.to = 'inbox.link.need.tooLong';
  if ([...q.q.trim()].length > CANDIDATE_TEXT_MAX) e.q = 'inbox.link.need.textLong';
  return e;
}

export function useInboxSources() {
  return useQuery({ queryKey: inboxKeys.sources, queryFn: inboxApi.sources, gcTime: 0, staleTime: 0 });
}

/** May decide proposals: connect, fetch, book, ignore, decide a conflict (finanzen.lesen and finanzen.buchen, as the server). */
export function mayDecide(may: Permissions): boolean {
  return may.read && may.bookAccounts === 'all';
}

/** The filters of the list, as they stand in the address. state 'all' shows every state. */
export interface InboxFilter {
  source: string;
  state: InboxState | 'all';
  year: number | null;
  conflict: boolean;
}

/** The filters of ?source=&state=&year=&conflict=; anything unknown counts as not set, the state is NEW without one. */
export function filterOf(params: URLSearchParams): InboxFilter {
  const state = params.get('state');
  const year = Number(params.get('year'));
  return {
    source: /^[a-z][a-z0-9-]{1,31}$/.test(params.get('source') ?? '') ? params.get('source')! : '',
    state: state === 'all' || (INBOX_STATES as readonly string[]).includes(state ?? '') ? (state as InboxFilter['state']) : 'NEW',
    year: Number.isInteger(year) && year >= 2000 && year <= 9999 ? year : null,
    conflict: params.get('conflict') === 'true',
  };
}

/** The address parameters of f; the defaults stay out. */
export function filterParams(f: InboxFilter): Record<string, string> {
  const out: Record<string, string> = {};
  if (f.source) out.source = f.source;
  if (f.state !== 'NEW') out.state = f.state;
  if (f.year !== null) out.year = String(f.year);
  if (f.conflict) out.conflict = 'true';
  return out;
}

/** The query of GET /api/inbox for f, after the number after. */
export function listQuery(f: InboxFilter, after?: number): string {
  const q = new URLSearchParams({ limit: String(INBOX_PAGE) });
  if (f.source) q.set('source', f.source);
  if (f.state !== 'all') q.set('state', f.state);
  if (f.year !== null) q.set('year', String(f.year));
  if (f.conflict) q.set('conflict', 'true');
  if (after !== undefined) q.set('after', String(after));
  return q.toString();
}

/** Whether f filters more than the default "open". */
export function filtered(f: InboxFilter): boolean {
  return f.source !== '' || f.state !== 'NEW' || f.year !== null || f.conflict;
}

/** The name of a source in lang: of the core, else its module ID. */
export function sourceName(name: LedgerName | null | undefined, module: string, lang: string): string {
  if (!name) return module;
  return (lang === 'de' ? name.de : name.en) || name.de || module;
}

/**
 * The names of disturbed sources where the page has no list of the core at
 * hand (the year closing): the names their manifests give, kept in the
 * translations; the module ID, as sourceName, for a source not known there.
 */
export function knownSourceNames(modules: string[], lang: string, t: TFunction): string {
  const names = modules.map((m) => t(`inbox.knownSource.${m}`, { defaultValue: m }));
  return new Intl.ListFormat(lang, { type: 'conjunction' }).format(names);
}

/** A conflict not decided yet. */
export function openConflict(it: Pick<InboxItem, 'conflict_at' | 'conflict_decided_at'>): boolean {
  return it.conflict_at !== null && it.conflict_decided_at === null;
}

/** The disturbance of a connected source, as i18n keys with its tone; null without one. */
export interface SourceProblem {
  key: string;
  /** What to do and who can do it; null where the text says it already. */
  todo: string | null;
  /** neutral: the core, not the source, is the matter. */
  tone: 'error' | 'neutral';
  /** The text "Gestört seit …" goes with it. */
  since: boolean;
}

export function sourceProblem(src: InboxSource): SourceProblem | null {
  // A disconnected source is not fetched, so it is not disturbed either.
  if (src.disconnected_at) return null;
  if (src.last_error) {
    const code = ['invalid', 'unavailable', 'missing', 'storage'].includes(src.last_error) ? src.last_error : 'other';
    return {
      key: `inbox.source.error.${code}`,
      todo: `inbox.source.todo.${code}`,
      tone: src.last_error === 'storage' ? 'neutral' : 'error',
      since: src.failing_since !== null,
    };
  }
  if (src.reachable === null) return { key: 'inbox.source.coreDown', todo: null, tone: 'neutral', since: false };
  if (src.reachable === false) {
    return src.name === null
      ? { key: 'inbox.source.notListed', todo: 'inbox.source.todo.missing', tone: 'error', since: false }
      : { key: 'inbox.source.unreachable', todo: 'inbox.source.todo.unavailable', tone: 'error', since: false };
  }
  return null;
}

/** The i18n key and values of what a fetch did with one source. */
export function resultText(r: FetchResult): { key: string; values: Record<string, number> } {
  if (r.error) return { key: `inbox.fetch.error.${['invalid', 'unavailable', 'missing', 'storage'].includes(r.error) ? r.error : 'other'}`, values: {} };
  const values = { stored: r.stored, ignored: r.ignored, superseded: r.superseded, conflicts: r.conflicts };
  if (r.stored + r.ignored + r.superseded + r.conflicts === 0) return { key: r.more ? 'inbox.fetch.nothingYet' : 'inbox.fetch.nothing', values };
  return { key: 'inbox.fetch.result', values };
}

/** Codes of the inbox with a text of their own under inbox.error.<code>. */
export const INBOX_ERROR_CODES = [
  'invalid_cutoff',
  'no_open_year',
  'already_connected',
  'too_many_sources',
  'unknown_source',
  'core_unavailable',
  'fetch_running',
  'restore_unconfirmed',
  'not_found',
  'invalid',
  'amount_mismatch',
  'payload_mismatch',
  'conflict_mismatch',
  'inbox_decided',
  'inbox_conflict',
  'use_match',
  'reverse_first',
  'line_key_known',
  'possible_duplicate',
  'entry_mismatch',
  'entry_linked',
  'source_booked',
  'source_disconnected',
  'source_changed',
  'disconnect_booked',
  'not_ignored',
  'not_reopenable',
  'not_matched',
  'not_unlinkable',
] as const;

/** Codes after which the shown proposal is no longer the one on the server: the page loads it anew. */
export const RELOAD_CODES = [
  'not_ignored',
  'not_reopenable',
  'not_matched',
  'not_unlinkable',
  'payload_mismatch',
  'conflict_mismatch',
  'inbox_decided',
  'inbox_conflict',
  'use_match',
  'reverse_first',
  'line_key_known',
  'possible_duplicate',
  'entry_mismatch',
  'entry_linked',
];

/** The i18n key of a failed call of the inbox; the other codes of booking take the texts of the booking form. A refused take-back or unlink names why. */
export function inboxErrorKey(error: unknown): string {
  if (error instanceof ApiError) {
    const why = error.why ?? '';
    if (error.code === 'not_reopenable' && (REOPEN_WHY as readonly string[]).includes(why)) return `inbox.reopen.why.${why}`;
    if (error.code === 'not_ignored' && (why === 'before_cutoff' || why === 'disconnected')) return `inbox.reopen.why.${why}`;
    if (error.code === 'not_unlinkable' && (UNLINK_WHY as readonly string[]).includes(why)) return `inbox.unlink.why.${why}`;
    if ((INBOX_ERROR_CODES as readonly string[]).includes(error.code ?? '')) return `inbox.error.${error.code}`;
    if (error.status === 403) return 'inbox.error.forbidden';
  }
  return errorKey(error);
}

/** Whether the shown proposal must be loaded anew after error. */
export function needsReload(error: unknown): boolean {
  return error instanceof ApiError && RELOAD_CODES.includes(error.code ?? '');
}

/** The fields of an entry the conflict view compares, in this order. */
export const CONFLICT_FIELDS = [
  'kind',
  'date',
  'direction',
  'amount_cents',
  'account_hint',
  'area_hint',
  'category_hint',
  'text',
  'count',
  'line_key',
  'reverses',
  'doc_ref',
] as const;
export type ConflictField = (typeof CONFLICT_FIELDS)[number];

/** A value of a field of the stored row or the delivered version; null when it is not there. */
function valueOf(src: Record<string, unknown>, f: ConflictField): string | number | null {
  const v = f === 'line_key' ? (src.bank_ref as { line_key?: unknown } | null | undefined)?.line_key : src[f];
  return typeof v === 'string' || typeof v === 'number' ? v : null;
}

/** Only the fields in which the delivered version differs from the stored one. */
export function conflictDiff(it: InboxItem): { field: ConflictField; stored: string | number | null; delivered: string | number | null }[] {
  if (!it.conflict_payload) return [];
  const stored = it as unknown as Record<string, unknown>;
  return CONFLICT_FIELDS.map((field) => ({ field, stored: valueOf(stored, field), delivered: valueOf(it.conflict_payload!, field) })).filter(
    (d) => d.stored !== d.delivered,
  );
}

/**
 * Why a proposal cannot be booked here: locked (decided, conflict, old
 * revision), a booked revision not reversed yet (step 1 of the guided
 * reversal), a reversal of the source (linked, never booked), or an entry
 * with its line_key; null when it can – also once the booked revision is
 * reversed (step 2).
 */
export type BookBlock =
  | { kind: 'locked'; reason: NonNullable<InboxProposal['proposal']['locked']> }
  | { kind: 'reverse'; entryId: string }
  | { kind: 'lineKey'; entryId: string }
  | { kind: 'reversal' };

export function bookBlock(p: InboxProposal): BookBlock | null {
  if (p.proposal.locked) return { kind: 'locked', reason: p.proposal.locked };
  const r = p.proposal.reverse;
  if (r && r.reversed_by_id === null) return { kind: 'reverse', entryId: r.entry_id };
  if (p.reverses) return { kind: 'reversal' };
  if (p.proposal.line_key_entry) return { kind: 'lineKey', entryId: p.proposal.line_key_entry.id };
  return null;
}

/**
 * The guided reversal of a proposal whose source changed (a newer
 * revision) or reversed (a reversal) an entry booked from it: step 1
 * reverses that booking – open, waiting for a second person, done, or
 * impossible in a closed year –, step 2 books the new revision or links
 * the reversal. null for any other proposal and one not open.
 */
export interface Guided {
  kind: 'changed' | 'reversed';
  entryId: string;
  reversedById: string | null;
  approvalId: string | null;
  step1: 'open' | 'waiting' | 'done' | 'closed';
}

export function guidedOf(p: InboxProposal, yearClosed: boolean): Guided | null {
  const r = p.proposal.reverse;
  if (!r || p.state !== 'NEW' || p.proposal.locked) return null;
  const step1 = r.reversed_by_id !== null ? 'done' : r.approval_id !== null ? 'waiting' : yearClosed ? 'closed' : 'open';
  return { kind: p.reverses ? 'reversed' : 'changed', entryId: r.entry_id, reversedById: r.reversed_by_id, approvalId: r.approval_id, step1 };
}

/**
 * Whether "Schon gebucht?" shows: for those who decide, on an open
 * proposal without an open conflict, not locked, no reversal of the
 * source, and no step 1 still to do.
 */
export function linkOffered(p: InboxProposal, decide: boolean): boolean {
  const r = p.proposal.reverse;
  return decide && p.state === 'NEW' && !openConflict(p) && !p.proposal.locked && p.reverses === null && !(r && r.reversed_by_id === null);
}

/** The form of a booking from the inbox: one line over the whole amount. */
export interface InboxBookForm {
  accountId: string;
  bookedOn: string;
  text: string;
  area: string;
  categoryId: string;
  costCenterId: string;
}

/** The form filled from the proposal. */
export function bookFormOf(p: InboxProposal): InboxBookForm {
  const line = p.proposal.lines[0];
  return {
    accountId: p.proposal.account_id ?? '',
    bookedOn: p.proposal.booked_on ?? '',
    text: p.proposal.text,
    area: line?.area ?? '',
    categoryId: line?.category_id ?? '',
    costCenterId: line?.cost_center_id ?? '',
  };
}

export type InboxBookErrors = Partial<Record<'accountId' | 'bookedOn' | 'text' | 'area' | 'categoryId', string>>;

/** The checks of the form, as i18n keys: every field but the cost centre, a day not before the entry and not after today. */
export function checkBookForm(f: InboxBookForm, entryDate: string, today: string): InboxBookErrors {
  const e: InboxBookErrors = {};
  if (!f.accountId) e.accountId = 'inbox.book.need.account';
  if (!f.bookedOn) e.bookedOn = 'inbox.book.need.day';
  else if (f.bookedOn < entryDate) e.bookedOn = 'inbox.book.need.dayAfterEntry';
  else if (today && f.bookedOn > today) e.bookedOn = 'inbox.book.need.dayNotAhead';
  if (!f.text.trim()) e.text = 'inbox.book.need.text';
  else if (f.text.trim().length > 140) e.text = 'inbox.book.need.textLength';
  if (!f.area) e.area = 'inbox.book.need.area';
  if (!f.categoryId) e.categoryId = 'inbox.book.need.category';
  return e;
}

/** The body of POST /api/inbox/{n}/book from the form; amount and hash from the shown proposal. */
export function bookBody(p: InboxProposal, f: InboxBookForm, confirmDuplicate: boolean): BookInboxBody {
  return {
    payload_sha256: p.payload_sha256,
    account_id: f.accountId,
    booked_on: f.bookedOn,
    text: f.text.trim(),
    lines: [{ amount_cents: p.amount_cents, area: f.area as BookInboxBody['lines'][number]['area'], category_id: f.categoryId, cost_center_id: f.costCenterId || null }],
    confirm_duplicate: confirmDuplicate,
  };
}

/** The open proposals of a source: those disconnecting ignores. */
export function openOf(src: Pick<InboxSource, 'counts'>): number {
  return src.counts?.NEW ?? 0;
}

/** Whether nothing of src is booked or linked, so it may be disconnected (the rule of the cutoff). */
export function mayDisconnect(src: Pick<InboxSource, 'cutoff_fixed' | 'disconnected_at'>): boolean {
  return !src.cutoff_fixed && !src.disconnected_at;
}

/** A disconnected source as the wizard offers it to connect it again. */
export function coreSourceOf(src: InboxSource): CoreSource {
  return { module: src.module, name: src.name ?? { de: src.module, en: src.module }, reachable: src.reachable === true, kinds: src.kinds ?? [] };
}

/** The available sources the wizard offers, the reachable ones first. */
export function offered(available: CoreSource[]): CoreSource[] {
  return [...available].sort((a, b) => Number(b.reachable) - Number(a.reachable) || a.module.localeCompare(b.module));
}
