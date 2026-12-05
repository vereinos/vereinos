import type {
  Account,
  Waiting,
  AdoptInput,
  Approval,
  ApprovalState,
  BudgetDetail,
  BudgetLineInput,
  Budgets,
  AccountInput,
  AccountList,
  AccountRequested,
  AccountPatch,
  CashBoxAnswer,
  FestkasseInput,
  AuditDraft,
  AuditDraftInput,
  AuditNote,
  AuditPage,
  AuditReconciliation,
  RecordedReconciliation,
  Category,
  Count,
  CountInput,
  CountPreview,
  CategoryInput,
  CloseInput,
  CloseResult,
  CategoryPatch,
  CostCenter,
  CostCenterInput,
  CostCenterPatch,
  Department,
  Draft,
  Entry,
  EntryInput,
  EntryPage,
  Me,
  NextNumber,
  Overview,
  Reopening,
  ReserveDetail,
  ReserveInput,
  ReserveMoveInput,
  ReserveYear,
  Restore,
  ReverseResult,
  Role,
  Settings,
  SettingsRequested,
  SettingsInput,
  SetupInfo,
  SetupState,
  SubCash,
  Template,
  Year,
  YearChecklist,
  ImportDone,
  ImportMapping,
  ImportPreview,
  ImportRow,
} from '@/types';
import { signIn } from './session';

/**
 * A failed call: the HTTP status, 0 without an answer (no network), the
 * code of {"error":"<code>"}, for cash_negative the first day the cash
 * would be below zero, for count_changed the current balance, for
 * checklist_failed the keys not met and for bank_mismatch the accounts.
 * The UI picks its own text by status and code, never the server's.
 */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code?: string,
    readonly day?: string,
    readonly bookCents?: number,
    readonly keys?: string[],
    readonly accounts?: string[],
    /** Why the inbox refused to take back an ignore (F8-ii-b). */
    readonly why?: string,
    /** The seconds of a Retry-After of a 429. */
    readonly retryAfter?: number,
    /** The open proposals of a source now, with source_changed (F8-ii-d). */
    readonly open?: number,
    /** The whole JSON body, for answers that carry more (the import, F2b-ii); read it with care, it is the server's. */
    readonly body?: Record<string, unknown>,
  ) {
    super(`HTTP ${status}${code ? ` ${code}` : ''}`);
  }
}

/** A list of strings of a body, undefined for anything else. */
function strings(v: unknown): string[] | undefined {
  return Array.isArray(v) && v.every((x) => typeof x === 'string') ? v : undefined;
}

async function failure(resp: Response): Promise<ApiError> {
  const wait = /^\d{1,4}$/.test(resp.headers.get('Retry-After') ?? '') ? Number(resp.headers.get('Retry-After')) : undefined;
  if (!(resp.headers.get('Content-Type') ?? '').includes('json')) return new ApiError(resp.status, undefined, undefined, undefined, undefined, undefined, undefined, wait);
  try {
    const body = (await resp.json()) as Record<string, unknown>;
    const str = (v: unknown) => (typeof v === 'string' ? v : undefined);
    const cents = typeof body.book_cents === 'number' && Number.isSafeInteger(body.book_cents) ? body.book_cents : undefined;
    const open = typeof body.open === 'number' && Number.isSafeInteger(body.open) ? body.open : undefined;
    return new ApiError(resp.status, str(body.error), str(body.day), cents, strings(body.keys), strings(body.accounts), str(body.why), wait, open, body);
  } catch {
    return new ApiError(resp.status, undefined, undefined, undefined, undefined, undefined, undefined, wait);
  }
}

/**
 * The one fetch of the UI, same origin, so writes carry the Origin of the
 * module the server checks; bodies go as JSON. A 401 starts the sign-in.
 */
async function send(method: string, path: string, body: unknown, accept: string): Promise<Response> {
  let resp: Response;
  try {
    resp = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? { Accept: accept } : { Accept: accept, 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0);
  }
  if (resp.status === 401) {
    signIn();
    throw new ApiError(401, 'unauthorized');
  }
  if (!resp.ok) throw await failure(resp);
  return resp;
}

export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const resp = await send(method, path, body, 'application/json');
  if (resp.status === 204 || !(resp.headers.get('Content-Type') ?? '').includes('json')) return undefined as T;
  return (await resp.json()) as T;
}

/** A file the server answered: a page to print or a CSV. */
export interface FileAnswer {
  blob: Blob;
}

/** A call of a year that answers text: a message, or a file. */
export type YearJob<T> = (year: number) => Promise<T>;

/**
 * A GET whose answer is a file (a page to print, a CSV): the body as
 * Blob, never parsed, never in the query cache.
 */
export async function getBlob(path: string, accept: string): Promise<FileAnswer> {
  const resp = await send('GET', path, undefined, accept);
  try {
    return { blob: await resp.blob() };
  } catch {
    throw new ApiError(0);
  }
}

/** The body of POST /api/entries: a complete booking, from a draft when draft_id is set. */
export type BookBody = Required<Pick<EntryInput, 'kind' | 'account_id' | 'booked_on' | 'text'>> &
  Pick<EntryInput, 'to_account_id' | 'amount_cents' | 'lines'> & { draft_id?: string };

const id = (s: string) => encodeURIComponent(s);

export const api = {
  me: () => request<Me>('GET', '/api/me'),
  settings: () => request<Settings>('GET', '/api/settings'),
  years: () => request<Year[]>('GET', '/api/years'),
  /** Every account; with a year also the opening balance of that year. */
  accounts: (year: number | null) => request<AccountList>('GET', year === null ? '/api/accounts' : `/api/accounts?year=${year}`),
  /** Every category, inactive ones too: old entries name them. */
  categories: () => request<Category[]>('GET', '/api/categories?active=all'),
  costCenters: () => request<CostCenter[]>('GET', '/api/cost-centers?active=all'),
  /** A page of the cash book of an account and year, after the number after. */
  entries: (accountId: string, year: number, after?: number) => {
    const q = new URLSearchParams({ account_id: accountId, year: String(year) });
    if (after !== undefined) q.set('after', String(after));
    return request<EntryPage>('GET', `/api/entries?${q}`);
  },
  book: (body: BookBody) => request<{ entries: Entry[] }>('POST', '/api/entries', body),
  /** One entry (the cash book of an approval); a sub cash box sees only its own (404 otherwise). */
  entry: (eid: string) => request<Entry>('GET', `/api/entries/${id(eid)}`),
  /** The reversals (201), or with four eyes on the approval waiting for a second person (202). */
  reverse: (eid: string, bookedOn: string, reason: string) =>
    request<ReverseResult>('POST', `/api/entries/${id(eid)}/reverse`, { booked_on: bookedOn, reason }),
  /** The approvals, oldest first, or those in one state; a sub cash box sees those on its accounts. */
  approvals: async (state?: ApprovalState) =>
    (await request<{ approvals: Approval[] | null }>('GET', state ? `/api/approvals?state=${state}` : '/api/approvals')).approvals ?? [],
  /** How many approvals wait, by action, and how many the session requested: counts only, nothing else. */
  waitingApprovals: () => request<Waiting>('GET', '/api/approvals/waiting'),
  /** Confirms exactly the content shown: payloadSha256 of the approval the dialog showed (409 payload_mismatch otherwise). */
  confirmApproval: (aid: string, payloadSha256: string) =>
    request<Approval>('POST', `/api/approvals/${id(aid)}/confirm`, { confirm: true, payload_sha256: payloadSha256 }),
  /** Withdraws the session's own approval, declines another's. */
  cancelApproval: (aid: string) => request<Approval>('POST', `/api/approvals/${id(aid)}/cancel`, { confirm: true }),
  drafts: async () => (await request<{ drafts: Draft[] }>('GET', '/api/drafts')).drafts,
  draft: (did: string) => request<Draft>('GET', `/api/drafts/${id(did)}`),
  createDraft: (accountId: string, payload: EntryInput) => request<Draft>('POST', '/api/drafts', { account_id: accountId, payload }),
  updateDraft: (did: string, accountId: string, payload: EntryInput) => request<Draft>('PUT', `/api/drafts/${id(did)}`, { account_id: accountId, payload }),
  deleteDraft: (did: string) => request<void>('DELETE', `/api/drafts/${id(did)}`),
  restore: () => request<Restore>('GET', '/api/restore'),
  ackRestore: (restoredAt: string, next: Pick<NextNumber, 'account_id' | 'year' | 'next'>[]) =>
    request<Restore>('POST', '/api/restore/ack', { restored_at: restoredAt, confirm: true, next_numbers: next }),
  /** The settings (200), or with four eyes on and four_eyes false the approval FOUR_EYES_OFF beside the saved settings (202). */
  putSettings: (body: SettingsInput) => request<Settings | SettingsRequested>('PUT', '/api/settings', body),
  setup: () => request<SetupInfo>('GET', '/api/setup'),
  putSetup: (state: Exclude<SetupState, 'open'>) => request<SetupInfo>('PUT', '/api/setup', { state }),
  openYear: (year: number) => request<Year>('POST', '/api/years', { year }),
  /** The account (201), or with four eyes on the approval ACCOUNT_CHANGE, nothing created (202). */
  createAccount: (body: AccountInput) => request<Account | AccountRequested>('POST', '/api/accounts', body),
  /** The account (200), or with four eyes on and a deactivation or another cash mode the approval ACCOUNT_CHANGE (202). */
  patchAccount: (aid: string, patch: AccountPatch) => request<Account | AccountRequested>('PATCH', `/api/accounts/${id(aid)}`, patch),
  /** Creates an open till and books its change money in one step (finanzen.einrichten and finanzen.buchen). */
  openFestkasse: (body: FestkasseInput) => request<CashBoxAnswer>('POST', '/api/festkassen', body),
  /** Books the counted balance of a cash box back to toId on day and deactivates it. */
  closeCashBox: (aid: string, toId: string, day: string) => request<CashBoxAnswer>('POST', `/api/accounts/${id(aid)}/close`, { to_account_id: toId, day }),
  /** The opening balance (200), or with four eyes on the approval ACCOUNT_CHANGE (202). */
  setOpening: (aid: string, year: number, cents: number) => request<unknown>('PUT', `/api/accounts/${id(aid)}/opening/${year}`, { amount_cents: cents }),
  applyTemplate: (template: Template) => request<{ template: string; created: number }>('POST', '/api/categories/template', { template }),
  createCategory: (body: CategoryInput) => request<Category>('POST', '/api/categories', body),
  patchCategory: (cid: string, patch: CategoryPatch) => request<Category>('PATCH', `/api/categories/${id(cid)}`, patch),
  createCostCenter: (body: CostCenterInput) => request<CostCenter>('POST', '/api/cost-centers', body),
  patchCostCenter: (cid: string, patch: CostCenterPatch) => request<CostCenter>('PATCH', `/api/cost-centers/${id(cid)}`, patch),
  overview: (year: number) => request<Overview>('GET', `/api/years/${year}/overview`),
  /** The cash report (draft) to print, HTML. */
  report: (year: number) => getBlob(`/api/years/${year}/report`, 'text/html'),
  /** The overview as working state to print, HTML. */
  overviewPage: (year: number) => getBlob(`/api/years/${year}/overview.html`, 'text/html'),
  overviewCSV: (year: number) => getBlob(`/api/years/${year}/overview.csv`, 'text/csv'),
  /** Soll und Ist as CSV; 404 not_found without an adopted budget. */
  budgetCSV: (year: number) => getBlob(`/api/years/${year}/soll-ist.csv`, 'text/csv'),
  /** The balance of a cash box at the end of day, to count against. */
  countPreview: (aid: string, day: string) => request<CountPreview>('GET', `/api/accounts/${id(aid)}/count?day=${encodeURIComponent(day)}`),
  /** The count (201), or with four eyes a ledger box with a difference: the approval COUNT_DIFFERENCE (202). */
  saveCount: (aid: string, body: CountInput) => request<Count | AccountRequested>('POST', `/api/accounts/${id(aid)}/counts`, body),
  /** The counts of an account in a year, newest first. */
  counts: async (aid: string, year: number) => (await request<{ counts: Count[] | null }>('GET', `/api/accounts/${id(aid)}/counts?year=${year}`)).counts ?? [],
  /** The daily report (open till) or the count record (ledger) to print, HTML. */
  countReport: (aid: string, cid: string) => getBlob(`/api/accounts/${id(aid)}/counts/${id(cid)}/report`, 'text/html'),
  /** The roles of the core, only ID and name; 503 core_unavailable without the core. */
  roles: async () => (await request<{ roles: Role[] }>('GET', '/api/roles')).roles,
  /** The accounts kept as sub cash boxes, each with its roles. */
  subCash: async () => (await request<{ assignments: SubCash[] | null }>('GET', '/api/sub-cash')).assignments ?? [],
  /** Replaces the roles of an account; an empty list ends the sub cash box. With four eyes on a change is the approval ACCOUNT_CHANGE (202). */
  setSubCash: (aid: string, roleIds: string[]) => request<SubCash | AccountRequested>('PUT', `/api/accounts/${id(aid)}/sub-cash`, { role_ids: roleIds }),
  /** The checklist, preview, closings and requests to reopen of a year. */
  closing: (year: number) => request<YearChecklist>('GET', `/api/years/${year}/closing`),
  /** The closing (200), or with four eyes on the approval CLOSE_YEAR, the year still open (202). */
  closeYear: (year: number, body: CloseInput) => request<CloseResult>('POST', `/api/years/${year}/close`, body),
  requestReopen: (year: number, reason: string, closingId: string) =>
    request<Reopening>('POST', `/api/years/${year}/reopenings`, { confirm: true, reason, closing_id: closingId }),
  confirmReopen: (rid: string) => request<Reopening>('POST', `/api/reopenings/${id(rid)}/confirm`, { confirm: true }),
  /** Withdraws the session's own request, declines another's. */
  cancelReopen: (rid: string) => request<Reopening>('POST', `/api/reopenings/${id(rid)}/cancel`, { confirm: true }),
  /** The audit page of a year (finanzen.pruefen), for an open year too. */
  audit: (year: number) => request<AuditPage>('GET', `/api/years/${year}/audit`),
  /** Opens a draft of the audit note; the server draws the sample. */
  createAuditDraft: (year: number, body: AuditDraftInput) => request<AuditDraft>('POST', `/api/years/${year}/audit/drafts`, body),
  /** Signs a draft with the name the auditor typed; the last signature makes the note. */
  signAuditDraft: (did: string, displayName: string) =>
    request<{ draft: AuditDraft; audit: AuditNote | null }>('POST', `/api/audit-drafts/${id(did)}/sign`, { confirm: true, display_name: displayName }),
  discardAuditDraft: (did: string) => request<AuditDraft>('POST', `/api/audit-drafts/${id(did)}/discard`, { confirm: true }),
  /** A draft of the audit to print, marked "Entwurf", HTML. */
  auditDraftReport: (did: string) => getBlob(`/api/audit-drafts/${id(did)}/report`, 'text/html'),
  /** The report of the audit note to print, HTML. */
  auditReport: (year: number) => getBlob(`/api/years/${year}/audit/report`, 'text/html'),
  /** The reconciliation of the year with the sources of the ledger inbox (finanzen.lesen and finanzen.pruefen), live, up to 20 s. */
  auditReconciliation: (year: number) => request<AuditReconciliation>('GET', `/api/years/${year}/audit/reconciliation`),
  /** Records the reconciliation the server holds for this account with exactly checkedAt; 409 reconciliation_expired without it (F8-iv-b). */
  recordReconciliation: (year: number, checkedAt: string) =>
    request<{ recorded: RecordedReconciliation }>('POST', `/api/years/${year}/audit/reconciliation/record`, { checked_at: checkedAt }),
  /** The recorded state of the reconciliation, null without one. */
  recordedReconciliation: (year: number) => request<{ recorded: RecordedReconciliation | null }>('GET', `/api/years/${year}/audit/reconciliation/recorded`),
  /** Every version of the budget of a year with its totals (F5-i). */
  budgets: (year: number) => request<Budgets>('GET', `/api/years/${year}/budgets`),
  budget: (bid: string) => request<BudgetDetail>('GET', `/api/budgets/${id(bid)}`),
  /** Opens a draft: empty, or a copy of the valid version (a supplement). */
  /** Opens a draft; with copyFrom, the valid version of year − 1, version 1 as its copy (F5-iv). */
  createBudget: (year: number, copyFrom?: string) => request<BudgetDetail>('POST', `/api/years/${year}/budgets`, copyFrom ? { copy_from: copyFrom } : {}),
  /** Replaces every line of the draft, if it still has the lines of linesSha256; 409 budget_changed otherwise. */
  putBudgetLines: (bid: string, lines: BudgetLineInput[], linesSha256: string) =>
    request<BudgetDetail>('PUT', `/api/budgets/${id(bid)}/lines`, { lines, lines_sha256: linesSha256 }),
  adoptBudget: (bid: string, body: AdoptInput) => request<BudgetDetail>('POST', `/api/budgets/${id(bid)}/adopt`, body),
  discardBudget: (bid: string) => request<void>('DELETE', `/api/budgets/${id(bid)}`),
  /** The departments of the core, only ID and name; 503 core_unavailable without the core. */
  departments: async () => (await request<{ departments: Department[] }>('GET', '/api/departments')).departments,
  /** The reserves of a year with their figures, the moves of the year and the hints (F6-i). */
  reserves: (year: number) => request<ReserveYear>('GET', `/api/years/${year}/reserves`),
  /** A reserve with every move and the figures of every year (F6-iii); 404 not_found. */
  reserve: (rid: string) => request<ReserveDetail>('GET', `/api/reserves/${id(rid)}`),
  /** The reserves of a year with a move as CSV, without purpose, reference or reason (F6-iii). */
  reservesCSV: (year: number) => getBlob(`/api/years/${year}/reserves.csv`, 'text/csv'),
  /** Every move of a reserve as CSV, without name, purpose, reference or reason (F6-iv); 404 not_found. */
  reserveMovesCSV: (rid: string) => getBlob(`/api/reserves/${id(rid)}/moves.csv`, 'text/csv'),
  createReserve: (body: ReserveInput) => request<unknown>('POST', '/api/reserves', body),
  /** Only without a move; 409 reserve_has_moves otherwise. */
  deleteReserve: (rid: string) => request<void>('DELETE', `/api/reserves/${id(rid)}`),
  /** An allocation or a release; 409 reserve_negative when a year would end below 0. */
  recordReserveMove: (rid: string, body: ReserveMoveInput) => request<unknown>('POST', `/api/reserves/${id(rid)}/moves`, body),
  /** The reversal of a move with its reason; 409 move_reversed, is_reversal or reserve_negative. */
  reverseReserveMove: (mid: string, reason: string) => request<unknown>('POST', `/api/reserve-moves/${id(mid)}/reverse`, { confirm: true, reason }),
  /** What an import would book (F1c), writing nothing; the file as base64, never kept by the UI beyond the page. */
  importPreview: (year: number, file: string, mapping: ImportMapping, endBalances: Record<string, number>) =>
    request<ImportPreview>('POST', `/api/years/${year}/imports/preview`, { file, mapping, end_balances: endBalances }),
  /** Books the import all or nothing, only with the digest of its preview. */
  importCommit: (year: number, file: string, mapping: ImportMapping, endBalances: Record<string, number>, digest: string) =>
    request<ImportDone>('POST', `/api/years/${year}/imports`, { file, mapping, end_balances: endBalances, digest }),
  /** The imports of a year: hash of the file and numbers only. */
  imports: async (year: number) => (await request<{ imports: ImportRow[] | null }>('GET', `/api/years/${year}/imports`)).imports ?? [],
};
