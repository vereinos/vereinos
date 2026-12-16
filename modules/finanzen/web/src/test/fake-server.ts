import { vi } from 'vitest';
import type {
  Account,
  AccountChangePayload,
  AccountInput,
  Approval,
  CashMode,
  CloseCashBoxPayload,
  CountDifferencePayload,
  SettingChangePayload,
  CloseYearPayload,
  OpenCashBoxPayload,
  AuditDraft,
  AuditNote,
  AuditPage,
  AuditReconciliation,
  RecordedReconciliation,
  Budget,
  BudgetDetail,
  BudgetLine,
  Category,
  CheckItem,
  CostCenter,
  Count,
  CountPreview,
  Department,
  Draft,
  Entry,
  EntryInput,
  Light,
  Overview,
  Reopening,
  Reserve,
  ReserveDetail,
  ReserveInYear,
  ReserveMove,
  ReserveYear,
  ReserveYearFigures,
  Restore,
  ReversePayload,
  Role,
  RoleName,
  Settings,
  SetupInfo,
  SetupState,
  SubCash,
  Year,
  YearChecklist,
  YearClosing,
} from '@/types';
import { adds } from '@/lib/balance';
import { AREAS, AUDITOR_RIGHTS, CHECK_KEYS, CLOSING_LOCKS, RIGHT_AUDIT, RIGHT_BOOK, RIGHT_CLOSE, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP, RIGHT_SUB_CASH } from '@/types';

/** A request the app sent. */
export interface Call {
  method: string;
  path: string;
  body: any;
}

type Answer = { status: number; body?: unknown; file?: { text: string; type: string }; headers?: Record<string, string> };

let ids = 0;
const newId = (prefix: string) => `${prefix}-${++ids}`;

/** A bank account and a cash box with a ledger, made up. */
export function bank(extra: Partial<Account> = {}): Account {
  return {
    id: 'acc-bank',
    code: 'K1',
    name: 'Girokonto',
    kind: 'BANK',
    cash_mode: null,
    default_area: 'IDEELL',
    iban_last4: null,
    active: true,
    created_at: '2026-01-02T10:00:00Z',
    opening_cents: 100000,
    opening_locked: false,
    opening_carried: false,
    ...extra,
  };
}

export function cash(extra: Partial<Account> = {}): Account {
  return { ...bank(), id: 'acc-cash', code: 'B1', name: 'Barkasse', kind: 'CASH', cash_mode: 'LEDGER', default_area: null, opening_cents: 5000, ...extra };
}

const marks = { taxable_turnover: false, sport_event: false, chart_account: null };

export const CATEGORIES: Category[] = [
  { id: 'cat-fee', key: 'fees', name_de: 'Mitgliedsbeiträge', name_en: 'Membership fees', direction: 'IN', default_area: 'IDEELL', active: true, ...marks },
  { id: 'cat-bar', key: 'bar', name_de: 'Getränkeverkauf', name_en: 'Drinks sold', direction: 'IN', default_area: 'WGB', active: true, ...marks, taxable_turnover: true },
  { id: 'cat-rent', key: 'rent', name_de: 'Hallenmiete', name_en: null, direction: 'OUT', default_area: 'ZB', active: true, ...marks },
  { id: 'cat-misc', key: 'misc', name_de: 'Sonstiges', name_en: 'Other', direction: 'BOTH', default_area: 'VV', active: true, ...marks },
  { id: 'cat-old', key: 'old', name_de: 'Alte Kategorie', name_en: null, direction: 'IN', default_area: 'IDEELL', active: false, ...marks },
];

/** The keys a template adds (a few of the real ones, made up). */
const TEMPLATE_KEYS: Record<string, string[]> = {
  SPORT: ['fees', 'donations', 'entry_fees'],
  CULTURE: ['fees', 'donations', 'event_admission', 'music_lessons'],
  SUPPORT: ['fees', 'donations', 'forwarding'],
  EMPTY: [],
};

/** The lights of a year without bookings (made up, as limits.Lights would give them). */
export function quietLights(year: number): Light[] {
  const light = (key: Light['key'], law: string, limit: number): Light => ({ key, state: 'green', reason: null, basis_cents: 0, limit_cents: limit, law, limits_year: year });
  return [
    light('wgb', '§ 64 Abs. 3 AO', 5_000_000),
    light('sport_events', '§ 67a Abs. 1 S. 1 AO', 5_000_000),
    { ...light('small_business_prior', '§ 19 Abs. 1 UStG', 2_500_000), state: 'grey', reason: 'prior_year_missing', limit_cents: null, limits_year: null },
    light('small_business_current', '§ 19 Abs. 1 UStG', 10_000_000),
    light('timely_use', '§ 55 Abs. 1 Nr. 5 S. 4 AO', 4_500_000),
  ];
}

/** The 15 denominations in cents (store.Denominations). */
const DENOMS = [50000, 20000, 10000, 5000, 2000, 1000, 500, 200, 100, 50, 20, 10, 5, 2, 1];

/** The categories a count suggests (from the templates, made up as there). */
export const COUNT_CATEGORIES: Category[] = [
  { id: 'cat-bar-sales', key: 'bar_sales', name_de: 'Theke, Speisen, Getränke', name_en: 'Bar, food, drinks', direction: 'IN', default_area: 'WGB', active: true, ...marks, taxable_turnover: true },
  { id: 'cat-cash-diff', key: 'cash_difference', name_de: 'Kassendifferenz', name_en: 'Cash difference', direction: 'BOTH', default_area: 'IDEELL', active: true, ...marks },
];

export const COST_CENTERS: CostCenter[] = [{ id: 'cc-fest', name: 'Sommerfest', department_id: null, active: true }];

/**
 * The module in memory, behind a stubbed fetch: the routes of /api the
 * pages use, with the rights the server checks. failNext makes the next
 * matching request answer an error.
 */
export class FakeServer {
  rights: string[] = [RIGHT_READ, RIGHT_BOOK, RIGHT_CLOSE];
  coreUrl = 'https://verein.example';
  today = '2026-11-25';
  clubName = 'TSV Musterstadt e. V.';
  /** approval_notice of GET /api/me: whether a waiting approval reaches the role for notifications. */
  approvalNotice = true;
  /** notified of the next answers 202 of a request; null follows approvalNotice. */
  notified: boolean | null = null;
  settings: Settings = {
    notify_role: 'vorstand',
    small_business: true,
    four_eyes: false,
    template: 'SPORT',
    created_at: '2026-01-01T10:00:00Z',
    updated_at: null,
    key_state: 'ok',
    restore_pending: false,
  };
  /** The roles of the club (notify_role, GET /api/roles). */
  roles: Role[] = [
    { id: 'vorstand', name: 'Vorstand' },
    { id: 'kassenwart', name: 'Kassenwart' },
  ];
  /** GET /api/me with finanzen.teilkasse: the accounts of the session's roles; null leaves sub_cash out, as when the core does not answer. */
  subCash: string[] | null = [];
  /** The roles of the sub cash boxes (GET /api/sub-cash). */
  assignments: SubCash[] = [];
  departments: Department[] = [
    { id: 'dep-ball', name: 'Fußball' },
    { id: 'dep-chor', name: 'Chor' },
  ];
  /** The core does not answer: notify_role, the departments and the roles get 503 core_unavailable. */
  coreDown = false;
  years: Year[] = [
    { year: 2025, state: 'OPEN', opened_at: '2025-01-01T10:00:00Z' },
    { year: 2026, state: 'OPEN', opened_at: '2026-01-01T10:00:00Z' },
  ];
  accounts: Account[] = [bank(), cash()];
  categories: Category[] = structuredClone(CATEGORIES);
  costCenters: CostCenter[] = structuredClone(COST_CENTERS);
  entries: Entry[] = [];
  drafts: Draft[] = [];
  /** The counts of the cash boxes, in the order saved. */
  counts: Count[] = [];
  restore: Restore = { restored_at: null, acknowledged_at: null, locked: false, next_numbers: [] };
  /** How many entries a page of GET /api/entries holds. */
  pageSize = 100;
  /** While set, every call waits for it: to see the page while a call runs. */
  hold: Promise<void> | null = null;
  calls: Call[] = [];
  /** Overrides parts of GET /api/years/{year}/overview; the balances of the accounts come from the entries. */
  overview: Partial<Overview> = {};
  /** The state of the setup wizard; its steps come from the data, as on the server. */
  setupState: SetupState = 'open';
  /** Overrides parts of GET /api/years/{year}/closing; checks named in failing are not met, with their accounts (the row numbers for inbox_clear). */
  closingOverride: Record<number, Partial<YearChecklist>> = {};
  /** Points of the checklist not met, by year, with their accounts. */
  failing: Record<number, Partial<Record<string, string[]>>> = {};
  /** The closings of the years, oldest first. */
  closings: YearClosing[] = [];
  /** The requests to reopen, oldest first; mine marks the session's own. */
  reopenings: Reopening[] = [];
  /** Overrides parts of GET /api/years/{year}/audit (the facts). */
  auditOverride: Record<number, Partial<AuditPage>> = {};
  /** The session kept the books of the year (me.conflict): it may not create, sign or discard. */
  auditConflict = false;
  /** Raised to change facts_sha256: what a draft or the page saw is stale. */
  factsRevision = 0;
  /** The drafts of the audit, oldest first; signedByMe marks the session's signature. */
  auditDrafts: (AuditDraft & { signedByMe?: boolean })[] = [];
  /** The audit notes. */
  audits: AuditNote[] = [];
  /** GET /api/years/{year}/audit/reconciliation by year (F8-iv); without one: no source connected. */
  reconciliation: Record<number, AuditReconciliation> = {};
  /** While set, the reconciliation waits for it (only that call). */
  reconciliationHold: Promise<void> | null = null;
  /** The checked_at of the last reconciliation answered per year: only that one can be recorded (F8-iv-b). */
  heldCheckedAt: Record<number, string> = {};
  /** The recorded state of the reconciliation by year (F8-iv-b). */
  recorded: Record<number, RecordedReconciliation> = {};
  /** The versions of the budgets, oldest first, each with its lines (F5-i). */
  budgets: (Omit<Budget, 'in_cents' | 'out_cents' | 'lines_sha256'> & { lines: BudgetLine[] })[] = [];
  /** The reserves (F6-i) without their moves, in the order created. */
  reserves: Omit<Reserve, 'has_moves' | 'hints'>[] = [];
  /** The moves of the reserves, in the order recorded; reversed_by is computed. */
  reserveMoves: Omit<ReserveMove, 'reversed_by' | 'hints'>[] = [];
  /** The closing balances of every account together (funds_cents). */
  reserveFunds = 1_000_000;
  /** The light timely_use is within its limit: the list of every year names timely_use_exempt. */
  reserveTimelyExempt = false;
  /** The approvals (F4d), oldest first, with the accounts their entry touches; mine marks the session's own. */
  approvals: (Approval & { accounts: string[] })[] = [];
  /** Changes the checklist hash once: the next close answers checklist_changed. */
  checklistRevision = 0;
  private failures: { method: string; path: RegExp; answer: Answer }[] = [];
  private slow: { method: string; path: RegExp; ms: number }[] = [];

  constructor() {
    vi.stubGlobal('fetch', (input: string, init?: RequestInit) => this.fetch(input, init));
  }

  failNext(method: string, path: RegExp, status: number, code?: string, extra: Record<string, unknown> = {}, headers?: Record<string, string>) {
    this.failures.push({ method, path, answer: { status, body: code ? { error: code, ...extra } : undefined, headers } });
  }

  /** Every later answer to method and path comes ms late, as over a real network (the others in microtasks). */
  delay(method: string, path: RegExp, ms: number) {
    this.slow.push({ method, path, ms });
  }

  callsTo(method: string, path: string | RegExp): Call[] {
    return this.calls.filter((c) => c.method === method && (typeof path === 'string' ? c.path === path : path.test(c.path)));
  }

  /** Locks booking as after a restore, with the numbers to confirm. */
  lock() {
    this.settings.restore_pending = true;
    this.restore = {
      restored_at: '2026-11-20T10:00:00Z',
      acknowledged_at: null,
      locked: true,
      next_numbers: [
        { account_id: 'acc-bank', code: 'K1', year: 2026, next: 4 },
        { account_id: 'acc-cash', code: 'B1', year: 2026, next: 1 },
      ],
    };
  }

  /** GET /api/setup as the server computes it. */
  setupInfo(): SetupInfo {
    const open = this.years.filter((y) => y.state === 'OPEN').map((y) => y.year);
    const year = open.length > 0 ? Math.max(...open) : null;
    const active = this.accounts.filter((a) => a.active);
    const booked = (a: Account) => this.entries.some((e) => e.account_id === a.id && e.year === year);
    return {
      state: this.setupState,
      steps: {
        fiscal_year: year !== null,
        accounts: year !== null && active.length > 0 && active.every((a) => a.opening_cents !== null || booked(a)),
        categories: this.categories.some((c) => c.active),
        settings: this.settings.updated_at !== null,
      },
      year,
    };
  }

  /** GET /api/years/{year}/overview: the balances from the entries as store/overview.go counts them, the rest from overview. */
  overviewOf(year: number): Overview {
    const accounts = this.accounts
      .filter((a) => a.active || a.opening_cents !== null || this.entries.some((e) => e.account_id === a.id && e.year === year))
      .map((a) => {
        const mine = this.entries.filter((e) => e.account_id === a.id && e.year === year);
        const inCents = mine.filter((e) => adds(e.kind)).reduce((s, e) => s + e.amount_cents, 0);
        const outCents = mine.filter((e) => !adds(e.kind)).reduce((s, e) => s + e.amount_cents, 0);
        const opening = a.opening_cents ?? 0;
        return {
          id: a.id,
          code: a.code,
          name: a.name,
          kind: a.kind,
          opening_cents: opening,
          opening_missing: a.opening_cents === null,
          in_cents: inCents,
          out_cents: outCents,
          closing_cents: opening + inCents - outCents,
        };
      });
    return {
      year,
      state: this.years.find((y) => y.year === year)?.state ?? 'OPEN',
      as_of: this.today,
      chain: { head: 'ab'.repeat(32), count: this.entries.length, broken_at: null },
      accounts,
      areas: (['IDEELL', 'VV', 'ZB', 'WGB'] as const).map((area) => ({ area, in_cents: 0, out_cents: 0, surplus_cents: 0 })),
      categories: [],
      cost_centers: [],
      totals: { in_cents: 0, out_cents: 0, surplus_cents: 0 },
      transfers_cents: 0,
      lights: quietLights(year),
      notes: ['no_tax_advice', 'no_depreciation', 'vat_not_in_module'],
      budget: null,
      ...structuredClone(this.overview),
    };
  }

  /** GET /api/years/{year}/closing as store.YearChecklist gives it: every point met unless failing names it, the bank list from the bank accounts. */
  checklistOf(year: number): YearChecklist {
    const state = this.years.find((y) => y.year === year)?.state ?? 'OPEN';
    const failing = this.failing[year] ?? {};
    const checks: CheckItem[] = CHECK_KEYS.map((key) => {
      const listed = failing[key];
      // inbox_clear names the rows of the ledger inbox (n), no accounts.
      if (key === 'inbox_clear') return { key, ok: listed === undefined, accounts: [], ids: listed ?? [] };
      return { key, ok: listed === undefined, accounts: listed ?? [], ids: [] };
    });
    const o = this.overviewOf(year);
    const bank = o.accounts.filter((a) => a.kind === 'BANK').map((a) => ({ account_id: a.id, closing_cents: a.closing_cents }));
    const reopenings = this.reopenings.filter((r) => r.year === year);
    const blocked = state === 'OPEN' ? 'year_open' : this.audits.some((a) => a.year === year) ? 'audited' : reopenings.some((r) => r.state === 'PENDING') ? 'pending' : null;
    return {
      year,
      state,
      checks,
      bank,
      locks: [...CLOSING_LOCKS],
      carry: o.accounts.map((a) => ({ account_id: a.id, current_cents: null, current_source: null, carried_cents: a.closing_cents, conflict: false })),
      next_year_created: !this.years.some((y) => y.year === year + 1),
      chain_head: 'ab'.repeat(32),
      entry_count: o.chain.count,
      count_count: 0,
      counts_sha256: 'cd'.repeat(32),
      checklist_sha256: `sha-${year}-${this.checklistRevision}`,
      closings: this.closings.filter((c) => c.year === year),
      reopenings: structuredClone(reopenings),
      reopen_blocked: blocked,
      // The rows of a failing inbox_clear count as NEW without a conflict unless closingOverride says otherwise.
      inbox: { new: failing.inbox_clear ?? [], conflicts: [] },
      disturbed_sources: [],
      ...structuredClone(this.closingOverride[year] ?? {}),
    };
  }

  /** Adds a request to reopen year (PENDING unless state says otherwise). */
  addReopening(r: Partial<Reopening> & { year: number }): Reopening {
    const closing = this.closings.filter((c) => c.year === r.year).at(-1);
    const out: Reopening = {
      id: newId('ro'),
      closing_id: closing?.id ?? 'cl-x',
      state: 'PENDING',
      reason: 'Beleg vergessen',
      requested_at: '2026-11-24T10:00:00Z',
      expires_at: '2026-12-01T10:00:00Z',
      decided_at: null,
      mine: false,
      ...r,
    };
    this.reopenings.push(out);
    return out;
  }

  /** Closes year as the server would: CLOSED, a closing with the balances of the overview. */
  closeYear(year: number, statements: Record<string, number> = {}): YearClosing {
    const o = this.overviewOf(year);
    const c: YearClosing = {
      id: newId('cl'),
      year,
      closed_at: '2027-01-05T10:00:00Z',
      chain_head: 'ab'.repeat(32),
      entry_count: o.chain.count,
      counts_sha256: 'cd'.repeat(32),
      count_count: 0,
      balances: o.accounts.map((a) => ({ account_id: a.id, closing_cents: a.closing_cents, ...(a.kind === 'BANK' ? { statement_cents: statements[a.id] ?? a.closing_cents } : {}) })),
      checklist_sha256: `sha-${year}-${this.checklistRevision}`,
    };
    this.closings.push(c);
    this.years = this.years.map((y) => (y.year === year ? { ...y, state: 'CLOSED' } : y));
    if (!this.years.some((y) => y.year === year + 1)) this.years.push({ year: year + 1, state: 'OPEN', opened_at: '2027-01-05T10:00:00Z' });
    return c;
  }

  /** The routes of the closing and of reopening (F4a, F4a-ii). */
  private closingAnswer(method: string, seg: string[], body: any): Answer | null {
    const ok = (b: unknown, status = 200): Answer => ({ status, body: structuredClone(b) });
    const no = (status: number, code: string, extra: Record<string, unknown> = {}): Answer => ({ status, body: { error: code, ...extra } });
    const close = this.rights.includes(RIGHT_CLOSE);
    const confirm = this.rights.includes(RIGHT_CONFIRM);
    if (seg[2] === 'years' && seg[3] && ['closing', 'close', 'reopenings'].includes(seg[4] ?? '')) {
      const year = Number(seg[3]);
      if (!this.years.some((y) => y.year === year)) return no(404, 'year_not_found');
      const c = this.checklistOf(year);
      if (method === 'GET' && seg[4] === 'closing') return ok(c);
      if (!close) return no(403, 'forbidden');
      if (method === 'POST' && seg[4] === 'close') {
        if (!body?.checklist_sha256 || !Array.isArray(body.bank)) return no(400, 'invalid');
        if (body.confirm !== true) return no(400, 'unconfirmed');
        if (c.state === 'CLOSED') return no(409, 'year_closed');
        if (body.checklist_sha256 !== c.checklist_sha256) return no(409, 'checklist_changed');
        // Carry corrections (F4a-iii): each one of a correctable conflict, once, with a reason of 1–140 characters.
        const corr = (Array.isArray(body.corrections) ? body.corrections : []) as { account_id: string; area?: string; reason?: string }[];
        const conflicts = (c.carry ?? []).filter((k) => k.conflict);
        for (const x of corr) {
          const reason = typeof x.reason === 'string' ? x.reason.trim() : '';
          const twice = corr.filter((y) => y.account_id === x.account_id).length > 1;
          if (!reason || [...reason].length > 140 || twice || (x.area !== undefined && !(AREAS as readonly string[]).includes(x.area))) return no(400, 'invalid');
          if (!conflicts.some((k) => k.account_id === x.account_id && k.correctable)) return no(400, 'invalid');
        }
        const covered = conflicts.length > 0 && conflicts.every((k) => k.correctable && corr.some((x) => x.account_id === k.account_id));
        const failed = c.checks.filter((it) => !it.ok && !(it.key === 'carry_possible' && covered)).map((it) => it.key);
        if (failed.length > 0) return no(409, 'checklist_failed', { keys: failed });
        const given = Object.fromEntries((body.bank as { account_id: string; statement_cents: number }[]).map((b) => [b.account_id, b.statement_cents]));
        const off = (c.bank ?? []).filter((b) => given[b.account_id] !== b.closing_cents).map((b) => b.account_id);
        if (off.length > 0) return no(409, 'bank_mismatch', { accounts: off });
        if (corr.length > 0 && !this.categories.some((x) => x.key === 'cash_difference')) return no(409, 'category_missing');
        if (this.settings.four_eyes) {
          // Four eyes (F4d-ii): the closing becomes an approval, the year stays open.
          if (this.approvals.some((a) => a.state === 'PENDING' && a.action === 'CLOSE_YEAR' && a.object_id === String(year))) return no(409, 'approval_pending');
          const bank = Object.entries(given).map(([account_id, statement_cents]) => ({ account_id, statement_cents })).sort((x, y) => x.account_id.localeCompare(y.account_id));
          const corrections = corr.map((x) => ({ account_id: x.account_id, area: x.area ?? '', reason: x.reason!.trim() })).sort((x, y) => x.account_id.localeCompare(y.account_id));
          const a = this.addApproval({
            action: 'CLOSE_YEAR',
            object_id: String(year),
            payload: { action: 'CLOSE_YEAR', year, checklist_sha256: c.checklist_sha256, bank, corrections },
            mine: true,
          });
          return ok({ approval: FakeServer.view(a), notified: this.notifiedNow() }, 202);
        }
        const closed = this.closeYear(year, given);
        if (corr.length === 0) return ok(closed);
        const carry_corrections = corr.map((x, i) => ({
          account_id: x.account_id,
          entry_id: `carry-${i}`,
          doc_no: `B1-${year + 1}-${String(i + 1).padStart(4, '0')}`,
          amount_cents: conflicts.find((k) => k.account_id === x.account_id)?.difference_cents ?? 0,
        }));
        return ok({ ...closed, carry_corrections });
      }
      if (method === 'POST' && seg[4] === 'reopenings') {
        const reason = typeof body?.reason === 'string' ? body.reason.trim() : '';
        if (!reason || [...reason].length > 140 || !body?.closing_id) return no(400, 'invalid');
        if (body.confirm !== true) return no(400, 'unconfirmed');
        if (c.state === 'OPEN') return no(409, 'year_open');
        if (c.reopen_blocked === 'audited') return no(409, 'audited');
        if (c.reopen_blocked === 'next_year_closed') return no(409, 'next_year_closed');
        if (c.reopen_blocked === 'pending') return no(409, 'reopening_pending');
        if (body.closing_id !== (c.closings ?? []).at(-1)?.id) return no(409, 'closing_changed');
        return ok(this.addReopening({ year, reason, closing_id: body.closing_id, requested_at: '2027-01-06T10:00:00Z', expires_at: '2027-01-13T10:00:00Z', mine: true }), 201);
      }
      return null;
    }
    if (method === 'POST' && seg[2] === 'reopenings' && seg[3] && (seg[4] === 'confirm' || seg[4] === 'cancel')) {
      if (!close && !confirm) return no(403, 'forbidden');
      if (body?.confirm !== true) return no(400, 'unconfirmed');
      const r = this.reopenings.find((x) => x.id === seg[3]);
      if (!r) return no(404, 'not_found');
      if (r.state !== 'PENDING') return no(409, 'reopening_closed');
      if (seg[4] === 'confirm') {
        if (r.mine) return no(403, 'same_person');
        r.state = 'CONFIRMED';
        this.years = this.years.map((y) => (y.year === r.year ? { ...y, state: 'OPEN' } : y));
      } else r.state = r.mine ? 'WITHDRAWN' : 'DECLINED';
      r.decided_at = '2027-01-07T10:00:00Z';
      return ok(r);
    }
    return null;
  }

  /** Adds a version of the budget of year as the server keeps it; DRAFT unless state says otherwise. */
  addBudget(b: Partial<FakeServer['budgets'][number]> & { year: number }): BudgetDetail {
    const version = Math.max(0, ...this.budgets.filter((x) => x.year === b.year).map((x) => x.version)) + 1;
    const out = {
      id: newId('bud'),
      version,
      state: 'DRAFT' as const,
      adopted_on: null,
      adopted_body: null,
      adopted_ref: null,
      created_at: '2026-11-20T10:00:00Z',
      adopted_at: null,
      lines: [],
      ...b,
    };
    this.budgets.push(out);
    return this.budgetOf(out.id)!;
  }

  /** A version as GET /api/budgets/{id} gives it: lines in the order of the hash, sums of the four areas and the hash of the lines. */
  budgetOf(id: string): BudgetDetail | null {
    const b = this.budgets.find((x) => x.id === id);
    if (!b) return null;
    const lines = [...b.lines].sort((x, y) => `${x.category_id}|${x.area}|${x.direction}`.localeCompare(`${y.category_id}|${y.area}|${y.direction}`));
    const sum = (dir: string, area?: string) => lines.filter((l) => l.direction === dir && (!area || l.area === area)).reduce((n, l) => n + l.amount_cents, 0);
    const canonical = JSON.stringify(lines.map((l) => [l.category_id, l.area, l.direction, l.amount_cents]));
    let hash = 0;
    for (const ch of canonical) hash = (hash * 31 + ch.charCodeAt(0)) >>> 0;
    return structuredClone({
      ...b,
      lines,
      areas: AREAS.map((area) => ({ area, in_cents: sum('IN', area), out_cents: sum('OUT', area) })),
      in_cents: sum('IN'),
      out_cents: sum('OUT'),
      lines_sha256: `lines-${hash.toString(16)}-${lines.length}`,
    });
  }

  /** The six routes of the budget (F5-i) with the checks of the server the page must show, POST with copy_from too (F5-iv). */
  private budgetAnswer(method: string, seg: string[], body: any): Answer | null {
    const ok = (b: unknown, status = 200): Answer => ({ status, body: structuredClone(b) });
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const close = this.rights.includes(RIGHT_CLOSE);
    if (seg[2] === 'years' && seg[3] && seg[4] === 'budgets' && !seg[5]) {
      const year = Number(seg[3]);
      if (method !== 'GET' && !close) return no(403, 'forbidden');
      // A fiscal year or the year after the last one, not opened yet (store/budgets.go budgetYear).
      const opened = this.years.some((y) => y.year === year);
      if (!opened && (this.years.length === 0 || year !== Math.max(...this.years.map((y) => y.year)) + 1)) return no(404, 'year_not_found');
      const mine = this.budgets.filter((b) => b.year === year).sort((a, b) => a.version - b.version);
      if (method === 'GET') {
        const current = mine.filter((b) => b.state === 'ADOPTED').at(-1)?.id ?? null;
        return ok({ year, opened, budgets: mine.map((b) => { const { lines: _, areas: __, ...rest } = this.budgetOf(b.id)!; return rest; }), current });
      }
      if (method === 'POST') {
        if (body?.copy_from !== undefined) {
          if (typeof body.copy_from !== 'string' || !body.copy_from) return no(400, 'invalid');
          if (mine.length > 0) return no(409, 'budget_exists');
          const prev = this.budgets.filter((b) => b.year === year - 1 && b.state === 'ADOPTED').sort((a, b) => a.version - b.version).at(-1);
          if (!prev || prev.id !== body.copy_from) return no(409, 'budget_changed');
          return ok(this.addBudget({ year, lines: structuredClone(prev.lines) }), 201);
        }
        if (mine.some((b) => b.state === 'DRAFT')) return no(409, 'budget_draft_exists');
        if (mine.length >= 20) return no(409, 'too_many_versions');
        const valid = mine.filter((b) => b.state === 'ADOPTED').at(-1);
        return ok(this.addBudget({ year, lines: structuredClone(valid?.lines ?? []) }), 201);
      }
      return null;
    }
    if (seg[2] !== 'budgets' || !seg[3]) return null;
    // Unlike the real server, 404 and budget_adopted come before the 400 of
    // a malformed body here (PUT lines and adopt); no test sends both.
    if (method !== 'GET' && !close) return no(403, 'forbidden');
    const b = this.budgets.find((x) => x.id === seg[3]);
    if (!b) return no(404, 'not_found');
    if (method === 'GET' && !seg[4]) return ok(this.budgetOf(b.id));
    if (b.state !== 'DRAFT') return no(409, 'budget_adopted');
    if (method === 'DELETE' && !seg[4]) {
      this.budgets = this.budgets.filter((x) => x !== b);
      return { status: 204 };
    }
    if (method === 'PUT' && seg[4] === 'lines') {
      const lines = body?.lines;
      if (!Array.isArray(lines) || lines.length > 300 || typeof body?.lines_sha256 !== 'string') return no(400, 'invalid');
      const seen = new Set<string>();
      const out: BudgetLine[] = [];
      for (const l of lines) {
        const key = `${l.category_id}|${l.area}|${l.direction}`;
        if (!(AREAS as readonly string[]).includes(l.area) || !['IN', 'OUT'].includes(l.direction) || !Number.isInteger(l.amount_cents) || l.amount_cents < 1 || l.amount_cents > 100_000_000_000 || seen.has(key)) {
          return no(400, 'invalid');
        }
        seen.add(key);
      }
      if (body.lines_sha256 !== this.budgetOf(b.id)!.lines_sha256) return no(409, 'budget_changed');
      for (const l of lines) {
        const c = this.categories.find((x) => x.id === l.category_id);
        if (!c) return no(422, 'unknown_category');
        if (c.direction !== 'BOTH' && c.direction !== l.direction) return no(422, 'direction_mismatch');
        out.push({ category_id: c.id, key: c.key, name_de: c.name_de, name_en: c.name_en, area: l.area, direction: l.direction, amount_cents: l.amount_cents });
      }
      b.lines = out;
      return ok(this.budgetOf(b.id));
    }
    if (method === 'POST' && seg[4] === 'adopt') {
      const day = typeof body?.adopted_on === 'string' ? body.adopted_on : '';
      const ref = typeof body?.adopted_ref === 'string' ? body.adopted_ref.trim() : '';
      if (!day || !body?.adopted_body || !body?.lines_sha256) return no(400, 'invalid');
      if (body.confirm !== true) return no(400, 'unconfirmed');
      if (!['MEMBERS_MEETING', 'BOARD', 'OTHER'].includes(body.adopted_body) || [...ref].length > 200) return no(400, 'invalid');
      if (this.restore.locked) return no(409, 'restore_unconfirmed');
      if (day < `${b.year - 1}-01-01` || day > this.today) return no(400, 'invalid');
      const d = this.budgetOf(b.id)!;
      if (body.lines_sha256 !== d.lines_sha256) return no(409, 'budget_changed');
      if (d.lines.length === 0) return no(409, 'budget_empty');
      Object.assign(b, { state: 'ADOPTED', adopted_on: day, adopted_body: body.adopted_body, adopted_ref: ref || null, adopted_at: '2026-11-25T10:00:00Z' });
      return ok(this.budgetOf(b.id));
    }
    return null;
  }

  /** Adds a reserve as the server keeps it. */
  addReserve(r: Partial<FakeServer['reserves'][number]> & Pick<Reserve, 'name'>): Reserve {
    const out = { id: newId('res'), kind: 'PURPOSE' as const, purpose: '', planned_year: null, created_year: Number(this.today.slice(0, 4)), created_at: '2026-11-20T10:00:00Z', ...r };
    this.reserves.push(out);
    return out as Reserve;
  }

  /** Adds a move of a reserve as the server keeps it; an allocation of 2026 decided on 2026-03-12 by the board unless m says otherwise. */
  addReserveMove(m: Partial<FakeServer['reserveMoves'][number]> & Pick<ReserveMove, 'reserve_id' | 'amount_cents'>): ReserveMove {
    const out = {
      id: newId('mov'),
      year: 2026,
      kind: 'ALLOCATE' as const,
      decided_on: m.reverses_id ? null : '2026-03-12',
      decided_body: m.reverses_id ? null : ('BOARD' as const),
      decided_ref: null,
      reverses_id: null,
      reason: null,
      recorded_at: '2026-11-20T10:00:00Z',
      after_audit: false,
      ...m,
    };
    this.reserveMoves.push(out);
    return out as ReserveMove;
  }

  private moveOut(m: FakeServer['reserveMoves'][number]): ReserveMove {
    const late = m.kind === 'ALLOCATE' && !m.reverses_id && !!m.decided_on && m.decided_on > `${m.year + 2}-12-31`;
    return { ...m, reversed_by: this.reserveMoves.find((x) => x.reverses_id === m.id)?.id ?? null, hints: late ? ['late_allocation'] : [] };
  }

  private static signed(m: Pick<ReserveMove, 'kind' | 'amount_cents' | 'reverses_id'>): number {
    return (m.kind === 'RELEASE' ? -1 : 1) * (m.reverses_id ? -1 : 1) * m.amount_cents;
  }

  /** GET /api/years/{year}/reserves as store.YearReserves computes it. */
  reservesOf(year: number): ReserveYear {
    const out: ReserveYear = { year, reserves: [], totals: { opening_cents: 0, allocated_cents: 0, released_cents: 0, closing_cents: 0 }, funds_cents: this.reserveFunds, hints: [] };
    const allocates = new Set<string>();
    for (const r of this.reserves) {
      const moves = this.reserveMoves.filter((m) => m.reserve_id === r.id && m.year <= year).map((m) => this.moveOut(m));
      const hasMoves = this.reserveMoves.some((m) => m.reserve_id === r.id);
      const item: ReserveInYear = {
        ...r,
        has_moves: hasMoves,
        hints: r.kind === 'PURPOSE' && r.planned_year === null ? ['no_plan'] : [],
        opening_cents: 0,
        allocated_cents: 0,
        released_cents: 0,
        closing_cents: 0,
        moves: [],
      };
      for (const m of moves) {
        const v = FakeServer.signed(m);
        if (m.year < year) {
          item.opening_cents += v;
          continue;
        }
        item.moves.push(m);
        if (m.kind === 'ALLOCATE') {
          item.allocated_cents += v;
          if (!m.reverses_id && !m.reversed_by) allocates.add(r.kind);
        } else item.released_cents -= v;
      }
      item.closing_cents = item.opening_cents + item.allocated_cents - item.released_cents;
      if (hasMoves && item.opening_cents === 0 && item.moves.length === 0) continue;
      for (const k of ['opening_cents', 'allocated_cents', 'released_cents', 'closing_cents'] as const) out.totals[k] += item[k];
      out.reserves.push(item);
    }
    const order = (k: string) => ['PURPOSE', 'REPLACEMENT', 'FREE'].indexOf(k);
    out.reserves.sort((a, b) => order(a.kind) - order(b.kind) || a.name.localeCompare(b.name) || a.id.localeCompare(b.id));
    if (this.reserveTimelyExempt) out.hints.push('timely_use_exempt');
    if (allocates.has('FREE')) out.hints.push('free_cap');
    if (allocates.has('REPLACEMENT')) out.hints.push('replacement_cap');
    if (out.totals.closing_cents > out.funds_cents) out.hints.push('exceeds_funds');
    return structuredClone(out);
  }

  /** GET /api/reserves/{id} as store.Reserve computes it: every move, the balance and the figures of every year from the first move to the last. */
  reserveDetail(id: string): ReserveDetail | null {
    const r = this.reserves.find((x) => x.id === id);
    if (!r) return null;
    const moves = this.reserveMoves.filter((m) => m.reserve_id === id).map((m) => this.moveOut(m));
    moves.sort((a, b) => a.year - b.year);
    const years: ReserveYearFigures[] = [];
    let balance = 0;
    for (const m of moves) {
      while (years.length === 0 || years.at(-1)!.year < m.year) {
        const last = years.at(-1);
        years.push(last ? { year: last.year + 1, opening_cents: last.closing_cents, allocated_cents: 0, released_cents: 0, closing_cents: last.closing_cents } : { year: m.year, opening_cents: 0, allocated_cents: 0, released_cents: 0, closing_cents: 0 });
      }
      const y = years.at(-1)!;
      const v = FakeServer.signed(m);
      if (m.kind === 'ALLOCATE') y.allocated_cents += v;
      else y.released_cents -= v;
      y.closing_cents += v;
      balance += v;
    }
    return structuredClone({ ...r, has_moves: moves.length > 0, hints: r.kind === 'PURPOSE' && r.planned_year === null ? ['no_plan'] : [], balance_cents: balance, moves, years });
  }

  /** Whether the reserve id ends every year at 0 or above with delta added in year. */
  private reserveStaysPositive(id: string, year: number, delta: number): boolean {
    const deltas = new Map<number, number>([[year, delta]]);
    for (const m of this.reserveMoves.filter((x) => x.reserve_id === id)) deltas.set(m.year, (deltas.get(m.year) ?? 0) + FakeServer.signed(m));
    let state = 0;
    for (const y of [...deltas.keys()].sort((a, b) => a - b)) {
      state += deltas.get(y)!;
      if (state < 0) return false;
    }
    return true;
  }

  /** The routes of the reserves (F6-i to F6-iv) with the checks of the server the page must show. */
  private reserveAnswer(method: string, seg: string[], body: any): Answer | null {
    const ok = (b: unknown, status = 200): Answer => ({ status, body: structuredClone(b) });
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const close = this.rights.includes(RIGHT_CLOSE);
    const text = (v: unknown, lo: number, hi: number) => typeof v === 'string' && [...v.trim()].length >= lo && [...v.trim()].length <= hi;
    if (method === 'GET' && seg[2] === 'years' && seg[3] && seg[4] === 'reserves' && !seg[5]) {
      const year = Number(seg[3]);
      if (!this.years.some((y) => y.year === year)) return no(404, 'year_not_found');
      return ok(this.reservesOf(year));
    }
    if (method === 'GET' && seg[2] === 'years' && seg[3] && seg[4] === 'reserves.csv') {
      const year = Number(seg[3]);
      if (!this.years.some((y) => y.year === year)) return no(404, 'year_not_found');
      const rows = this.reservesOf(year).reserves.filter((r) => r.has_moves).map((r) => `${r.kind};${r.closing_cents}\r\n`);
      return { status: 200, file: { text: `\uFEFFArt;Stand 31.12.\r\n${rows.join('')}`, type: 'text/csv; charset=utf-8' } };
    }
    const reserveRoute = seg[2] === 'reserves' || seg[2] === 'reserve-moves';
    if (!reserveRoute) return null;
    if (method !== 'GET' && !close) return no(403, 'forbidden');
    if (method === 'POST' && seg[2] === 'reserves' && !seg[3]) {
      if (!['PURPOSE', 'REPLACEMENT', 'FREE'].includes(body?.kind) || !text(body?.name, 1, 80) || !text(body?.purpose ?? '', 0, 500)) return no(400, 'invalid');
      const p = body.planned_year;
      if (p !== undefined && p !== null && (!Number.isInteger(p) || p < 2000 || p > 2100)) return no(400, 'invalid');
      if (this.restore.locked) return no(409, 'restore_unconfirmed');
      const r = this.addReserve({ kind: body.kind, name: body.name.trim(), purpose: (body.purpose ?? '').trim(), planned_year: p ?? null });
      return ok({ ...r, has_moves: false, hints: [], balance_cents: 0, moves: [] }, 201);
    }
    if (seg[2] === 'reserves' && seg[3]) {
      const r = this.reserves.find((x) => x.id === seg[3]);
      if (method === 'GET' && !seg[4]) {
        const d = this.reserveDetail(seg[3]);
        return d ? ok(d) : no(404, 'not_found');
      }
      if (method === 'GET' && seg[4] === 'moves.csv' && !seg[5]) {
        const d = this.reserveDetail(seg[3]);
        if (!d) return no(404, 'not_found');
        const rows = d.moves.map((m) => `${m.year};${m.reverses_id ? 'Gegeneintrag ' : ''}${m.kind};${m.amount_cents}\r\n`);
        const balance = d.moves.length > 0 ? `;Stand;${d.balance_cents}\r\n` : '';
        return { status: 200, file: { text: `\uFEFFJahr;Art;Betrag\r\n${rows.join('')}${balance}`, type: 'text/csv; charset=utf-8' } };
      }
      if (method === 'DELETE' && !seg[4]) {
        if (!r) return no(404, 'not_found');
        if (this.restore.locked) return no(409, 'restore_unconfirmed');
        if (this.reserveMoves.some((m) => m.reserve_id === r.id)) return no(409, 'reserve_has_moves');
        this.reserves = this.reserves.filter((x) => x !== r);
        return { status: 204 };
      }
      if (method === 'POST' && seg[4] === 'moves') {
        if (!Number.isInteger(body?.year) || !body?.kind || !Number.isInteger(body?.amount_cents) || typeof body?.decided_on !== 'string' || !body?.decided_body) return no(400, 'invalid');
        if (body.confirm !== true) return no(400, 'unconfirmed');
        if (!['ALLOCATE', 'RELEASE'].includes(body.kind) || body.amount_cents < 1 || body.amount_cents > 100_000_000_000) return no(400, 'invalid');
        if (!['MEMBERS_MEETING', 'BOARD', 'OTHER'].includes(body.decided_body) || (body.decided_ref !== undefined && !text(body.decided_ref, 0, 200))) return no(400, 'invalid');
        if (!r) return no(404, 'not_found');
        if (this.restore.locked) return no(409, 'restore_unconfirmed');
        if (!this.years.some((y) => y.year === body.year)) return no(404, 'year_not_found');
        if (body.decided_on < `${body.year}-01-01` || body.decided_on > this.today) return no(400, 'invalid');
        if (!this.reserveStaysPositive(r.id, body.year, body.kind === 'RELEASE' ? -body.amount_cents : body.amount_cents)) return no(409, 'reserve_negative');
        const ref = typeof body.decided_ref === 'string' && body.decided_ref.trim() ? body.decided_ref.trim() : null;
        this.addReserveMove({ reserve_id: r.id, year: body.year, kind: body.kind, amount_cents: body.amount_cents, decided_on: body.decided_on, decided_body: body.decided_body, decided_ref: ref });
        return ok({ id: r.id }, 201);
      }
      return null;
    }
    if (method === 'POST' && seg[2] === 'reserve-moves' && seg[3] && seg[4] === 'reverse') {
      if (typeof body?.reason !== 'string') return no(400, 'invalid');
      if (body.confirm !== true) return no(400, 'unconfirmed');
      if (!text(body.reason, 1, 200)) return no(400, 'invalid');
      const m = this.reserveMoves.find((x) => x.id === seg[3]);
      if (!m) return no(404, 'not_found');
      if (this.restore.locked) return no(409, 'restore_unconfirmed');
      if (m.reverses_id) return no(409, 'is_reversal');
      if (this.reserveMoves.some((x) => x.reverses_id === m.id)) return no(409, 'move_reversed');
      if (!this.reserveStaysPositive(m.reserve_id, m.year, -FakeServer.signed(m))) return no(409, 'reserve_negative');
      this.addReserveMove({ reserve_id: m.reserve_id, year: m.year, kind: m.kind, amount_cents: m.amount_cents, reverses_id: m.id, reason: body.reason.trim(), recorded_at: `${this.today}T10:00:00Z` });
      return ok({ id: m.reserve_id }, 201);
    }
    return null;
  }

  /** GET /api/years/{year}/audit as the server gives it: empty lists unless auditOverride says otherwise. */
  auditOf(year: number): AuditPage {
    const closing = this.closings.filter((c) => c.year === year).at(-1);
    const empty = { items: [], count: 0, truncated: false };
    const draft = this.auditDrafts.find((d) => d.year === year && d.state === 'OPEN') ?? null;
    const page: AuditPage = {
      year,
      closing: closing
        ? { id: closing.id, closed_at: closing.closed_at, chain_head: closing.chain_head, entry_count: closing.entry_count, count_count: closing.count_count, head_matches: true }
        : null,
      chain: { state: 'complete', broken_at: null, head: 'ab'.repeat(32), count: this.entries.filter((e) => e.year === year).length, gaps: [], counts_state: 'complete', counts_broken: [] },
      reversals: empty,
      differences: empty,
      late: empty,
      reopenings: { count: 0, closed_at: [] },
      changes: empty,
      imports: empty,
      facts_sha256: `facts-${year}-${this.factsRevision}`,
      hints: empty,
      draft: null,
      audit: this.audits.find((a) => a.year === year) ?? null,
      me: { conflict: this.auditConflict, held_rights: AUDITOR_RIGHTS.filter((r) => this.rights.includes(r)), signed: !!draft?.signedByMe },
      ...structuredClone(this.auditOverride[year] ?? {}),
    };
    if (draft) {
      const { signedByMe: _, ...shown } = draft;
      page.draft = structuredClone(shown);
    }
    return page;
  }

  /** Adds an open draft of year as the server would, with a sample of two entries. */
  addAuditDraft(d: Partial<AuditDraft> & { year: number }): AuditDraft {
    const out: AuditDraft = {
      id: newId('ad'),
      closing_id: this.closings.filter((c) => c.year === d.year).at(-1)?.id ?? 'cl-x',
      created_at: '2027-02-01T10:00:00Z',
      audited_on: '2027-02-01',
      result: 'CLEAN',
      findings: null,
      discharge: 'YES',
      auditors_expected: 2,
      snapshot_sha256: `facts-${d.year}-${this.factsRevision}`,
      sample: [
        { account_id: 'acc-bank', number: 1, doc_no: `K1-${d.year}-0001` },
        { account_id: 'acc-cash', number: 1, doc_no: `B1-${d.year}-0001` },
      ],
      state: 'OPEN',
      signatures: [],
      ...d,
    };
    this.auditDrafts.push(out);
    return out;
  }

  /** The routes of the audit (F4b): the page, drafts, signatures, discarding and the two pages to print. */
  private auditAnswer(method: string, seg: string[], body: any): Answer | null {
    const ok = (b: unknown, status = 200): Answer => ({ status, body: structuredClone(b) });
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const file = (text: string): Answer => ({ status: 200, file: { text, type: 'text/html; charset=utf-8' } });
    const audit = this.rights.includes(RIGHT_AUDIT);
    if (seg[2] === 'years' && seg[3] && seg[4] === 'audit') {
      const year = Number(seg[3]);
      if (!this.years.some((y) => y.year === year)) return no(404, 'year_not_found');
      if (method === 'GET' && seg[5] === 'report') {
        const note = this.audits.find((a) => a.year === year);
        return note ? file(`<!doctype html><title>Bericht der Kassenprüfung ${year}</title>`) : no(404, 'not_found');
      }
      if (seg[5] === 'reconciliation') {
        if (!audit || !this.rights.includes(RIGHT_READ)) return no(403, 'forbidden');
        if (method === 'GET' && !seg[6]) {
          const rec: AuditReconciliation = this.reconciliation[year] ?? { year, checked_at: '2027-02-10T09:30:00Z', verdict: 'no_sources', sources: [] };
          this.heldCheckedAt[year] = rec.checked_at;
          return ok(rec);
        }
        if (method === 'GET' && seg[6] === 'recorded') return ok({ recorded: this.recorded[year] ?? null });
        if (method === 'POST' && seg[6] === 'record') {
          const rec = this.reconciliation[year] ?? { year, checked_at: '2027-02-10T09:30:00Z', verdict: 'no_sources' as const, sources: [] };
          if (!body?.checked_at || body.checked_at !== this.heldCheckedAt[year]) return no(409, 'reconciliation_expired');
          const page = this.auditOf(year);
          if (this.years.find((y) => y.year === year)?.state !== 'CLOSED' || !page.closing) return no(409, 'year_open');
          if (page.audit) return no(409, 'audited');
          if (page.draft) return no(409, 'draft_open');
          if (this.auditConflict) return no(409, 'auditor_is_bookkeeper');
          this.recorded[year] = {
            year,
            closing_id: page.closing.id,
            checked_at: rec.checked_at,
            recorded_at: `${this.today}T10:00:00.000000Z`,
            verdict: rec.verdict,
            sources: rec.sources.map(({ module, name, cutoff_on, state, groups }) => ({ module, name, cutoff_on, state, groups: state === 'complete' ? groups : null })),
          };
          return ok({ recorded: this.recorded[year] });
        }
        return no(404, 'not_found');
      }
      if (!audit) return no(403, 'forbidden');
      const page = this.auditOf(year);
      if (method === 'GET' && !seg[5]) return ok(page);
      if (method === 'POST' && seg[5] === 'drafts') {
        if (!body?.facts_sha256 || !body?.audited_on || !body?.result || !body?.discharge || body?.auditors_expected === undefined) return no(400, 'invalid');
        if (body.confirm !== true) return no(400, 'unconfirmed');
        if (this.years.find((y) => y.year === year)?.state !== 'CLOSED') return no(409, 'year_open');
        if (page.audit) return no(409, 'audited');
        if (page.draft) return no(409, 'draft_open');
        if (this.auditConflict) return no(409, 'auditor_is_bookkeeper');
        if (body.facts_sha256 !== page.facts_sha256) return no(409, 'facts_changed');
        const findings = typeof body.findings === 'string' ? body.findings.trim() : null;
        if (body.result === 'FINDINGS' ? !findings || [...findings].length > 2000 : findings) return no(400, 'invalid');
        if (body.auditors_expected < 1 || body.auditors_expected > 3) return no(400, 'invalid');
        const d = this.addAuditDraft({ year, audited_on: body.audited_on, result: body.result, findings, discharge: body.discharge, auditors_expected: body.auditors_expected });
        return ok(d, 201);
      }
      return null;
    }
    if (method === 'GET' && seg[2] === 'audit-drafts' && seg[3] && seg[4] === 'report') {
      if (!audit) return no(403, 'forbidden');
      const d = this.auditDrafts.find((x) => x.id === seg[3]);
      return d ? file(`<!doctype html><title>Bericht der Kassenprüfung ${d.year} – Entwurf</title>`) : no(404, 'not_found');
    }
    if (method === 'POST' && seg[2] === 'audit-drafts' && seg[3] && (seg[4] === 'sign' || seg[4] === 'discard')) {
      if (!audit) return no(403, 'forbidden');
      const d = this.auditDrafts.find((x) => x.id === seg[3]);
      if (!d) return no(404, 'not_found');
      const name = typeof body?.display_name === 'string' ? body.display_name.trim() : '';
      if (seg[4] === 'sign' && (!name || [...name].length > 80)) return no(400, 'invalid');
      if (body?.confirm !== true) return no(400, 'unconfirmed');
      if (d.state !== 'OPEN') return no(409, 'draft_closed');
      if (this.auditConflict) return no(409, 'auditor_is_bookkeeper');
      if (seg[4] === 'discard') {
        d.state = 'DISCARDED';
        return ok(d);
      }
      if (d.signedByMe) return no(409, 'already_signed');
      if (d.snapshot_sha256 !== `facts-${d.year}-${this.factsRevision}`) return no(409, 'facts_changed');
      d.signatures = [...(d.signatures ?? []), { display_name: name, held_rights: AUDITOR_RIGHTS.filter((r) => this.rights.includes(r)), signed_at: '2027-02-02T10:00:00Z' }];
      d.signedByMe = true;
      let note: AuditNote | null = null;
      if (d.signatures.length === d.auditors_expected) {
        d.state = 'SIGNED';
        const closing = this.closings.filter((c) => c.year === d.year).at(-1);
        note = {
          id: newId('au'),
          year: d.year,
          audit_draft_id: d.id,
          audited_on: d.audited_on,
          auditors: d.signatures,
          result: d.result,
          findings: d.findings,
          discharge: d.discharge,
          snapshot_sha256: d.snapshot_sha256,
          chain_head: closing?.chain_head ?? 'ab'.repeat(32),
          closing_id: d.closing_id,
          created_at: '2027-02-02T10:00:00Z',
        };
        this.audits.push(note);
      }
      const { signedByMe: _, ...draft } = d;
      return ok({ draft, audit: note });
    }
    return null;
  }

  /** POST /api/festkassen and POST /api/accounts/{id}/close with the checks of the server the UI shows (F3a-ii); null for any other route. */
  private cashBoxAnswer(method: string, seg: string[], body: any): Answer | null {
    const opening = method === 'POST' && seg[2] === 'festkassen' && !seg[3];
    const closing = method === 'POST' && seg[2] === 'accounts' && !!seg[3] && seg[4] === 'close';
    if (!opening && !closing) return null;
    const ok = (b: unknown, status = 200): Answer => ({ status, body: structuredClone(b) });
    const no = (status: number, code: string, extra: Record<string, unknown> = {}): Answer => ({ status, body: { error: code, ...extra } });
    if (![RIGHT_READ, RIGHT_SETUP, RIGHT_BOOK].every((r) => this.rights.includes(r))) return no(403, 'forbidden');
    if (opening) {
      const refused = this.openRefused(body);
      if (refused) return refused;
      if (this.settings.four_eyes) {
        // Four eyes (F4d-viii): the opening becomes an approval, nothing is created.
        if (this.approvals.some((x) => x.state === 'PENDING' && x.action === 'OPEN_CASH_BOX' && x.object_id === body.code)) return no(409, 'approval_pending');
        const payload = { action: 'OPEN_CASH_BOX', code: body.code, name: body.name, default_area: body.default_area ?? 'WGB', from_account_id: body.from_account_id ?? '', amount_cents: body.amount_cents, booked_on: body.booked_on };
        const ap = this.addApproval({ action: 'OPEN_CASH_BOX', object_id: body.code, cash_box: body.code, payload, mine: true });
        return ok({ approval: FakeServer.view(ap), notified: this.notifiedNow() }, 202);
      }
      return ok(this.openNow(body), 201);
    }
    const a = this.accounts.find((x) => x.id === seg[3]);
    const refused = this.closeRefused(a, body);
    if (refused) return refused;
    if (this.settings.four_eyes) {
      if (this.approvals.some((x) => x.state === 'PENDING' && x.action === 'CLOSE_CASH_BOX' && x.object_id === a!.id)) return no(409, 'approval_pending');
      const last = this.lastCount(a!.id)!;
      const payload = { action: 'CLOSE_CASH_BOX', account_id: a!.id, to_account_id: body.to_account_id, day: body.day, count_id: last.id, amount_cents: last.counted_cents };
      const ap = this.addApproval({ action: 'CLOSE_CASH_BOX', object_id: a!.id, cash_box: a!.code, payload, mine: true });
      return ok({ approval: FakeServer.view(ap), notified: this.notifiedNow() }, 202);
    }
    return ok(this.closeNow(a!, body));
  }

  private transfer(from: string, to: string, day: string, cents: number, text: string): Entry[] {
    const pair = newId('pair');
    const out = this.addEntry({ account_id: from, booked_on: day, kind: 'TRANSFER_OUT', amount_cents: cents, text, transfer_pair_id: pair, lines: [] });
    const inn = this.addEntry({ account_id: to, booked_on: day, kind: 'TRANSFER_IN', amount_cents: cents, text, transfer_pair_id: pair, lines: [] });
    return this.withPair([out, inn], true);
  }

  /** The refusal of opening the cash box of body, null when it may open. */
  private openRefused(body: any): Answer | null {
    const no = (status: number, code: string, extra: Record<string, unknown> = {}): Answer => ({ status, body: { error: code, ...extra } });
    if (this.restore.locked) return no(409, 'restore_unconfirmed');
    if (this.accounts.some((a) => a.code === body.code)) return no(409, 'code_exists');
    const from = this.accounts.find((a) => a.id === body.from_account_id);
    if (body.amount_cents > 0) {
      if (!from) return no(422, 'unknown_account');
      if (!from.active) return no(409, 'account_inactive');
      if (from.kind === 'CASH' && this.previewOf(from, body.booked_on).book_cents < body.amount_cents) return no(409, 'cash_negative', { day: body.booked_on });
    }
    return null;
  }

  private openNow(body: any): { account: Account; entries: Entry[] } {
    const a = cash({ id: newId('acc'), code: body.code, name: body.name, cash_mode: 'OPEN_TILL', default_area: body.default_area, opening_cents: null });
    this.accounts.push(a);
    const entries = body.amount_cents > 0 ? this.transfer(body.from_account_id, a.id, body.booked_on, body.amount_cents, `Wechselgeld ${a.name}`) : [];
    return { account: a, entries };
  }

  private lastCount(accountId: string): Count | undefined {
    return this.counts.filter((c) => c.account_id === accountId).sort((x, y) => x.counted_on.localeCompare(y.counted_on)).at(-1);
  }

  /** The refusal of closing a on body.day to body.to_account_id, null when it may close. */
  private closeRefused(a: Account | undefined, body: any): Answer | null {
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    if (this.restore.locked) return no(409, 'restore_unconfirmed');
    if (!a) return no(404, 'not_found');
    if (a.kind !== 'CASH') return no(409, 'not_cash');
    if (!a.active) return no(409, 'account_inactive');
    const to = this.accounts.find((x) => x.id === body.to_account_id);
    if (!to || to.id === a.id) return no(400, 'invalid');
    if (!to.active) return no(409, 'account_inactive');
    const last = this.lastCount(a.id);
    if (!last || last.counted_on !== body.day) return no(409, 'not_counted');
    const balance = this.previewOf(a, body.day).book_cents;
    if (balance !== last.counted_cents || this.entries.some((e) => e.account_id === a.id && e.booked_on > body.day)) return no(409, 'count_stale');
    return null;
  }

  private closeNow(a: Account, body: any): { account: Account; entries: Entry[] } {
    const balance = this.previewOf(a, body.day).book_cents;
    const entries = balance > 0 ? this.transfer(a.id, body.to_account_id, body.day, balance, `Kassenbestand bei Schließung ${a.name}`) : [];
    a.active = false;
    return { account: a, entries };
  }

  /** Adds an entry as the server would store it, with the next number of its account and year. */
  addEntry(e: Partial<Entry> & { account_id: string }): Entry {
    const year = Number((e.booked_on ?? '2026-03-01').slice(0, 4));
    const account = this.accounts.find((a) => a.id === e.account_id)!;
    const number = this.entries.filter((x) => x.account_id === e.account_id && x.year === year).length + 1;
    const entry: Entry = {
      id: newId('e'),
      year,
      number,
      doc_no: `${account.code}-${year}-${String(number).padStart(4, '0')}`,
      booked_on: '2026-03-01',
      kind: 'IN',
      amount_cents: 1000,
      text: 'Beleg',
      transfer_pair_id: null,
      pair_account_id: null,
      reverses_id: null,
      reversed_by_id: null,
      source: 'MANUAL',
      late: false,
      lines: [{ line_no: 1, area: 'IDEELL', category_id: 'cat-fee', cost_center_id: null, amount_cents: e.amount_cents ?? 1000 }],
      ...e,
    };
    this.entries.push(entry);
    return entry;
  }

  /** Adds a draft. */
  addDraft(d: Partial<Draft> & { payload: EntryInput }): Draft {
    const draft: Draft = {
      id: newId('d'),
      account_id: 'acc-bank',
      created_at: '2026-11-24T10:00:00Z',
      updated_at: '2026-11-24T10:00:00Z',
      expires_on: '2026-12-04',
      reminder: false,
      ...d,
    };
    this.drafts.push(draft);
    return draft;
  }

  /** Adds a count without difference, as saved after the others. */
  addCount(c: Pick<Count, 'account_id' | 'counted_on' | 'counted_cents'>): Count {
    const count: Count = {
      id: newId('count'),
      mode: 'OPEN_TILL',
      denominations: {},
      book_cents: c.counted_cents,
      diff_cents: 0,
      entry: null,
      reason: null,
      created_at: `2026-11-25T20:${String(this.counts.length).padStart(2, '0')}:00Z`,
      hash: 'cd'.repeat(32),
      ...c,
    };
    this.counts.push(count);
    return count;
  }

  /** The till as a cash box with an open till ("T1 · Theke"), the categories bar_sales and cash_difference. */
  addTill(extra: Partial<Account> = {}): Account {
    const till = cash({ id: 'acc-till', code: 'T1', name: 'Theke', cash_mode: 'OPEN_TILL', default_area: 'WGB', opening_cents: 10000, ...extra });
    this.accounts.push(till);
    for (const c of COUNT_CATEGORIES) if (!this.categories.some((x) => x.key === c.key)) this.categories.push(structuredClone(c));
    return till;
  }

  /** GET /api/accounts/{id}/count as store.preview computes it: a reversal counts negative on the side of its original. */
  previewOf(a: Account, day: string): CountPreview {
    const year = Number(day.slice(0, 4));
    const sides: Record<string, number> = { IN: 0, TAKINGS: 0, OUT: 0, TRANSFER_IN: 0, TRANSFER_OUT: 0 };
    for (const e of this.entries.filter((x) => x.account_id === a.id && x.year === year && x.booked_on <= day)) {
      const orig = e.reverses_id ? this.entries.find((o) => o.id === e.reverses_id) : undefined;
      sides[orig?.kind ?? e.kind]! += orig ? -e.amount_cents : e.amount_cents;
    }
    const opening = a.opening_cents ?? 0;
    const last = this.counts.filter((c) => c.account_id === a.id).map((c) => c.counted_on).sort().at(-1) ?? null;
    return {
      account_id: a.id,
      mode: a.cash_mode!,
      day,
      opening_cents: opening,
      in_cents: sides.IN!,
      takings_cents: sides.TAKINGS!,
      out_cents: sides.OUT!,
      transfer_in_cents: sides.TRANSFER_IN!,
      transfer_out_cents: sides.TRANSFER_OUT!,
      book_cents: opening + sides.IN! + sides.TAKINGS! + sides.TRANSFER_IN! - sides.OUT! - sides.TRANSFER_OUT!,
      last_counted_on: last,
      denominations: [...DENOMS],
    };
  }

  /** 409 day_counted: an open till counted after day. */
  private dayCounted(accountId: string | undefined, day: string): boolean {
    const a = this.accounts.find((x) => x.id === accountId);
    return a?.cash_mode === 'OPEN_TILL' && this.counts.some((c) => c.account_id === a.id && c.counted_on > day);
  }

  /** The routes of the counts (F3a), with the checks of store.SaveCount the UI must show. */
  private countAnswer(method: string, seg: string[], url: URL, body: any): Answer | null {
    if (seg[2] !== 'accounts' || !seg[3] || (seg[4] !== 'count' && seg[4] !== 'counts')) return null;
    const ok = (b: unknown, status = 200): Answer => ({ status, body: structuredClone(b) });
    const no = (status: number, code: string, extra: Record<string, unknown> = {}): Answer => ({ status, body: { error: code, ...extra } });
    const book = this.mayBookSomewhere();
    const a = this.accounts.find((x) => x.id === seg[3]);
    if (seg[4] === 'counts' && method === 'GET') {
      if (!a) return no(404, 'not_found');
      if (seg[5]) {
        const c = this.counts.find((x) => x.id === seg[5] && x.account_id === a.id);
        if (!c) return no(404, 'not_found');
        if (seg[6] === 'report') {
          const title = c.mode === 'OPEN_TILL' ? 'Kassenbericht Tag' : 'Zählprotokoll';
          return { status: 200, file: { text: `<!doctype html><title>${title} ${c.counted_on}</title>`, type: 'text/html; charset=utf-8' } };
        }
        return ok(c);
      }
      const year = url.searchParams.get('year');
      if (!year) return no(400, 'invalid');
      const list = this.counts.filter((c) => c.account_id === a.id && c.counted_on.startsWith(`${year}-`));
      return ok({ counts: [...list].sort((x, y) => y.counted_on.localeCompare(x.counted_on) || y.created_at.localeCompare(x.created_at)) });
    }
    if (!book) return no(403, 'forbidden');
    if (!a) return no(404, 'not_found');
    if (a.kind !== 'CASH' || !a.cash_mode) return no(409, 'not_cash');
    const day: string = seg[4] === 'count' ? (url.searchParams.get('day') ?? '') : body?.counted_on;
    if (!/^\d{4}-\d{2}-\d{2}$/.test(day ?? '') || day > this.today) return no(400, 'invalid');
    const year = Number(day.slice(0, 4));
    if (seg[4] === 'count' && method === 'GET') {
      if (!this.years.some((y) => y.year === year)) return no(404, 'year_not_found');
      return ok(this.previewOf(a, day));
    }
    if (seg[4] !== 'counts' || method !== 'POST') return null;
    return this.saveCount(a, day, body, this.settings.four_eyes);
  }

  /**
   * POST …/counts on a for day as store.saveCount; gated: with four eyes
   * a ledger box with a difference becomes the approval COUNT_DIFFERENCE
   * (202), nothing saved (F4d-vii).
   */
  private saveCount(a: Account, day: string, body: any, gated: boolean): Answer {
    const ok = (b: unknown, status = 200): Answer => ({ status, body: structuredClone(b) });
    const no = (status: number, code: string, extra: Record<string, unknown> = {}): Answer => ({ status, body: { error: code, ...extra } });
    if (a.kind !== 'CASH' || !a.cash_mode) return no(409, 'not_cash');
    const year = Number(day.slice(0, 4));
    const denoms = body.denominations as Record<string, number>;
    if (!denoms || Object.entries(denoms).some(([k, n]) => !DENOMS.includes(Number(k)) || !Number.isInteger(n) || n < 0 || n > 1_000_000)) return no(400, 'invalid');
    if (this.restore.locked) return no(409, 'restore_unconfirmed');
    if (!a.active) return no(409, 'account_inactive');
    const y = this.years.find((x) => x.year === year);
    if (!y) return no(422, 'year_not_open');
    if (y.state === 'CLOSED') return no(409, 'year_closed');
    const p = this.previewOf(a, day);
    if (p.last_counted_on && day < p.last_counted_on) return no(409, 'count_order');
    if (p.book_cents !== body.book_cents) return no(409, 'count_changed', { book_cents: p.book_cents });
    const counted = Object.entries(denoms).reduce((sum, [k, n]) => sum + Number(k) * n, 0);
    const diff = counted - p.book_cents;
    const lines = (body.lines ?? []) as { area: string; category_id: string; cost_center_id: string | null; amount_cents: number }[];
    const reason: string | undefined = body.reason;
    let kind: Entry['kind'] | null = null;
    if (a.cash_mode === 'OPEN_TILL') {
      if (diff < 0) return no(409, 'takings_negative');
      if (reason !== undefined) return no(400, 'invalid');
      if (diff > 0) kind = 'TAKINGS';
    } else if (diff !== 0) {
      if (!reason?.trim() || [...reason.trim()].length > 140) return no(400, 'invalid');
      kind = diff > 0 ? 'IN' : 'OUT';
    } else if (reason !== undefined) return no(400, 'invalid');
    if (kind === null && lines.length > 0) return no(400, 'invalid');
    let entry: Count['entry'] = null;
    if (kind !== null) {
      if (lines.reduce((sum, l) => sum + l.amount_cents, 0) !== Math.abs(diff) || lines.some((l) => !l.area)) return no(400, 'invalid');
      for (const l of lines) {
        const c = this.categories.find((x) => x.id === l.category_id);
        if (!c) return no(422, 'unknown_category');
        if (!(c.direction === 'BOTH' || c.direction === (kind === 'OUT' ? 'OUT' : 'IN'))) return no(422, 'category_direction');
      }
      if (gated && a.cash_mode === 'LEDGER') {
        if (this.approvals.some((x) => x.state === 'PENDING' && x.action === 'COUNT_DIFFERENCE' && x.object_id === a.id)) return no(409, 'approval_pending');
        const full = Object.fromEntries(DENOMS.map((d) => [String(d), denoms[String(d)] ?? 0]));
        const payload: CountDifferencePayload = {
          action: 'COUNT_DIFFERENCE',
          account_id: a.id,
          counted_on: day,
          mode: 'LEDGER',
          denominations: full,
          counted_cents: counted,
          book_cents: p.book_cents,
          diff_cents: diff,
          last_count_id: this.lastCount(a.id)?.id ?? null,
          lines: lines.map((l) => ({ area: l.area, category_id: l.category_id, cost_center_id: l.cost_center_id ?? null, amount_cents: l.amount_cents })),
          reason: reason!.trim(),
        };
        const categories = Object.fromEntries(
          lines.map((l) => {
            const c = this.categories.find((x) => x.id === l.category_id)!;
            return [c.id, { de: c.name_de, en: c.name_en }];
          }),
        );
        const ap = this.addApproval({ action: 'COUNT_DIFFERENCE', object_id: a.id, cash_box: a.code, payload, categories, mine: true, accounts: [a.id] });
        return ok({ approval: FakeServer.view(ap), notified: this.notifiedNow() }, 202);
      }
      const [dd, mm, yy] = [day.slice(8), day.slice(5, 7), day.slice(0, 4)];
      const text = `${kind === 'TAKINGS' ? 'Tageslosung' : 'Kassendifferenz Zählung'} ${dd}.${mm}.${yy}`;
      const e = this.addEntry({ account_id: a.id, booked_on: day, kind, amount_cents: Math.abs(diff), text, source: 'COUNT', lines: lines.map((l, i) => ({ line_no: i + 1, ...l })) as Entry['lines'] });
      entry = { id: e.id, doc_no: e.doc_no, kind: e.kind };
    }
    const full = Object.fromEntries(DENOMS.map((d) => [String(d), denoms[String(d)] ?? 0]));
    const c: Count = {
      id: newId('count'),
      account_id: a.id,
      counted_on: day,
      mode: a.cash_mode,
      denominations: full,
      counted_cents: counted,
      book_cents: p.book_cents,
      diff_cents: diff,
      entry,
      reason: reason?.trim() ?? null,
      created_at: `2026-11-25T20:${String(this.counts.length).padStart(2, '0')}:00Z`,
      hash: 'cd'.repeat(32),
    };
    this.counts.push(c);
    return ok(c, 201);
  }

  private async fetch(input: string, init?: RequestInit): Promise<Response> {
    const method = init?.method ?? 'GET';
    const body = typeof init?.body === 'string' ? JSON.parse(init.body) : undefined;
    this.calls.push({ method, path: input, body });
    if (this.hold) await this.hold;
    const late = this.slow.find((d) => d.method === method && d.path.test(input));
    if (late) await new Promise((r) => setTimeout(r, late.ms));
    if (this.reconciliationHold && input.endsWith('/audit/reconciliation')) await this.reconciliationHold;
    const i = this.failures.findIndex((f) => f.method === method && f.path.test(input));
    const answer = i >= 0 ? this.failures.splice(i, 1)[0]!.answer : this.answer(method, input, body);
    if (answer.status === 204) return new Response(null, { status: 204 });
    if (answer.file) return new Response(answer.file.text, { status: answer.status, headers: { 'Content-Type': answer.file.type } });
    return new Response(answer.body === undefined ? '' : JSON.stringify(answer.body), {
      status: answer.status,
      headers: { ...(answer.body === undefined ? {} : { 'Content-Type': 'application/json' }), ...answer.headers },
    });
  }

  private answer(method: string, input: string, body: any): Answer {
    const url = new URL(input, 'https://finanzen.example');
    const path = url.pathname;
    const ok = (b: unknown, status = 200): Answer => ({ status, body: b });
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const route = `${method} ${path}`;
    const seg = path.split('/').map(decodeURIComponent);
    const sub = this.subCashOnly();
    if (!this.rights.includes(RIGHT_READ) && !sub) {
      // A right to decide without finanzen.lesen opens GET /api/me and the approvals (only its own, and the counts).
      const decider = [RIGHT_BOOK, RIGHT_CONFIRM, RIGHT_CLOSE, RIGHT_SETUP].some((r) => this.rights.includes(r));
      if (decider && route === 'GET /api/me') return this.meAnswer();
      if (decider && seg[2] === 'approvals') return this.approvalAnswer(method, seg, url, body) ?? no(404, 'not_found');
      return no(403, 'forbidden');
    }
    if (sub) {
      const closed = this.subCashClosed(method, route, seg, url, body);
      if (closed) return closed;
    } else if (this.scoped()) {
      // finanzen.lesen with a sub cash box: reads club-wide, writes on its accounts only.
      const outside = this.outOfScope(method, route, seg, body);
      if (outside) return outside;
    }
    const counting = this.countAnswer(method, seg, url, body);
    if (counting) return counting;
    const closing = this.closingAnswer(method, seg, body);
    if (closing) return closing;
    const auditing = this.auditAnswer(method, seg, body);
    if (auditing) return auditing;
    const cashBox = this.cashBoxAnswer(method, seg, body);
    if (cashBox) return cashBox;
    const reserve = this.reserveAnswer(method, seg, body);
    if (reserve) return reserve;
    const budget = this.budgetAnswer(method, seg, body);
    if (budget) return budget;
    const approval = this.approvalAnswer(method, seg, url, body);
    if (approval) return approval;
    const book = this.mayBookSomewhere();
    const setup = this.rights.includes(RIGHT_SETUP);
    const setupRoute =
      path === '/api/setup' ||
      route === 'PUT /api/settings' ||
      route === 'POST /api/years' ||
      route === 'GET /api/departments' ||
      route === 'GET /api/roles' ||
      route === 'GET /api/sub-cash' ||
      (method !== 'GET' && ['accounts', 'categories', 'cost-centers'].includes(seg[2] ?? ''));
    if (setupRoute) {
      if (!setup) return no(403, 'forbidden');
      return this.setupAnswer(method, route, seg, body);
    }

    if (route === 'GET /api/me') return this.meAnswer();
    if (route === 'GET /api/settings') return ok(structuredClone(this.settings));
    if (route === 'GET /api/years') return ok(this.years);
    if (route === 'GET /api/accounts') {
      const year = url.searchParams.get('year');
      if (year && !this.years.some((y) => String(y.year) === year)) return no(404, 'year_not_found');
      const booked = (a: Account) => !!year && this.entries.some((e) => e.account_id === a.id && e.year === Number(year));
      return ok({
        year: year ? Number(year) : null,
        accounts: this.accounts
          .filter((a) => !sub || this.inScope(a.id))
          .map((a) => ({
            ...a,
            opening_cents: year ? a.opening_cents : null,
            opening_locked: booked(a) || (!!year && a.opening_carried),
            opening_carried: !!year && a.opening_carried,
          })),
      });
    }
    if (method === 'GET' && seg[2] === 'years' && seg[3] && seg[4]) {
      const year = Number(seg[3]);
      if (!this.years.some((y) => y.year === year)) return no(404, 'year_not_found');
      const file = (text: string, type: string): Answer => ({ status: 200, file: { text, type } });
      if (seg[4] === 'overview') return ok(this.overviewOf(year));
      if (seg[4] === 'report') return file(`<!doctype html><title>Kassenbericht ${year} – Entwurf</title>`, 'text/html; charset=utf-8');
      if (seg[4] === 'overview.html') return file(`<!doctype html><title>Jahresübersicht ${year} – Arbeitsstand</title>`, 'text/html; charset=utf-8');
      if (seg[4] === 'overview.csv') return file(`\uFEFFAbschnitt;Bereich\r\nSumme;${year}\r\n`, 'text/csv; charset=utf-8');
      if (seg[4] === 'soll-ist.csv') {
        return this.overviewOf(year).budget ? file(`\uFEFFAbschnitt;Bereich\r\nHaushaltsplan;${year}\r\n`, 'text/csv; charset=utf-8') : no(404, 'not_found');
      }
    }
    if (route === 'GET /api/categories') return ok(this.categories);
    if (route === 'GET /api/cost-centers') return ok(this.costCenters);
    if (route === 'GET /api/restore') {
      const r = structuredClone(this.restore);
      return ok(sub ? { ...r, next_numbers: r.next_numbers.filter((n) => this.inScope(n.account_id)) } : r);
    }
    if (route === 'POST /api/restore/ack') {
      if (!this.rights.includes(RIGHT_CLOSE)) return no(403, 'forbidden');
      if (!this.restore.locked) return no(409, 'restore_not_pending');
      if (body.confirm !== true) return no(400, 'unconfirmed');
      this.restore = { ...this.restore, locked: false, acknowledged_at: this.restore.restored_at };
      this.settings.restore_pending = false;
      return ok(structuredClone(this.restore));
    }
    if (route === 'GET /api/entries') {
      const account = url.searchParams.get('account_id');
      const year = Number(url.searchParams.get('year'));
      const after = Number(url.searchParams.get('after') ?? 0);
      const all = this.entries.filter((e) => e.account_id === account && e.year === year && e.number > after).sort((a, b) => a.number - b.number);
      return ok({ entries: this.withPair(all.slice(0, this.pageSize), this.rights.includes(RIGHT_READ)), more: all.length > this.pageSize });
    }
    if (route === 'POST /api/entries') {
      if (!book) return no(403, 'forbidden');
      if (this.restore.locked) return no(409, 'restore_unconfirmed');
      if (this.dayCounted(body.account_id, body.booked_on) || this.dayCounted(body.to_account_id, body.booked_on)) return no(409, 'day_counted');
      if (body.draft_id !== undefined) {
        if (!this.drafts.some((d) => d.id === body.draft_id)) return no(404, 'draft_not_found');
        this.drafts = this.drafts.filter((d) => d.id !== body.draft_id);
      }
      if (body.kind === 'TRANSFER') {
        const pair = newId('pair');
        const out = this.addEntry({ account_id: body.account_id, booked_on: body.booked_on, kind: 'TRANSFER_OUT', amount_cents: body.amount_cents, text: body.text, transfer_pair_id: pair, lines: [] });
        const inn = this.addEntry({ account_id: body.to_account_id, booked_on: body.booked_on, kind: 'TRANSFER_IN', amount_cents: body.amount_cents, text: body.text, transfer_pair_id: pair, lines: [] });
        return ok({ entries: this.withPair([out, inn], !this.scoped()) }, 201);
      }
      const lines = (body.lines as any[]).map((l, i) => ({ line_no: i + 1, ...l }));
      const e = this.addEntry({
        account_id: body.account_id,
        booked_on: body.booked_on,
        kind: body.kind,
        text: body.text,
        amount_cents: lines.reduce((s, l) => s + l.amount_cents, 0),
        lines,
      });
      return ok({ entries: [e] }, 201);
    }
    if (method === 'GET' && seg[2] === 'entries' && seg[3] && !seg[4]) {
      const e = this.entries.find((x) => x.id === seg[3]);
      return e ? ok(this.withPair([e], this.rights.includes(RIGHT_READ))[0]) : no(404, 'not_found');
    }
    if (method === 'POST' && seg[2] === 'entries' && seg[4] === 'reverse') {
      if (!book) return no(403, 'forbidden');
      const orig = this.entries.find((e) => e.id === seg[3]);
      const refused = this.reverseRefused(orig, body.booked_on);
      if (refused) return refused;
      if (this.settings.four_eyes) return this.requestReverse(orig!, body.booked_on, body.reason);
      return ok({ entries: this.withPair(this.reverseNow(orig!, body.booked_on, body.reason), !this.scoped()) }, 201);
    }
    if (path.startsWith('/api/drafts')) {
      if (!book) return no(403, 'forbidden');
      if (route === 'GET /api/drafts') return ok({ drafts: this.drafts.filter((d) => !this.scoped() || this.inScope(d.account_id)) });
      if (route === 'POST /api/drafts') {
        if (!body.account_id) return no(400, 'invalid');
        return ok(this.addDraft({ account_id: body.account_id, payload: body.payload }), 201);
      }
      const d = this.drafts.find((x) => x.id === seg[3]);
      if (!d) return no(404, 'draft_not_found');
      if (method === 'GET') return ok(d);
      if (method === 'PUT') {
        d.account_id = body.account_id;
        d.payload = body.payload;
        return ok(d);
      }
      if (method === 'DELETE') {
        this.drafts = this.drafts.filter((x) => x.id !== d.id);
        return { status: 204 };
      }
    }
    return no(404, 'not_found');
  }

  /** Why a reversal of orig on day cannot be made now, as store.ReverseEntry checks it; null when it can. */
  private reverseRefused(orig: Entry | undefined, day: string): Answer | null {
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    if (this.restore.locked) return no(409, 'restore_unconfirmed');
    if (!orig) return no(404, 'not_found');
    if (orig.reverses_id) return no(409, 'is_reversal');
    if (orig.carry_correction) return no(409, 'carry_correction');
    if (this.years.find((y) => y.year === orig.year)?.state === 'CLOSED') return no(409, 'year_closed');
    const originals = this.pairOf(orig);
    if (originals.some((o) => o.reversed_by_id)) return no(409, 'already_reversed');
    if (originals.some((o) => this.dayCounted(o.account_id, day))) return no(409, 'day_counted');
    return null;
  }

  /** The entry and, for a transfer, its other half (not reversals). */
  private pairOf(orig: Entry): Entry[] {
    return orig.transfer_pair_id ? this.entries.filter((e) => e.transfer_pair_id === orig.transfer_pair_id && e.reverses_id === null) : [orig];
  }

  /** Books the reversal of orig (both halves of a transfer) and returns the new entries. */
  private reverseNow(orig: Entry, day: string, reason: string): Entry[] {
    const counter = { IN: 'OUT', OUT: 'IN', TRANSFER_OUT: 'TRANSFER_IN', TRANSFER_IN: 'TRANSFER_OUT', TAKINGS: 'OUT' } as const;
    return this.pairOf(orig).map((o) => {
      const r = this.addEntry({
        account_id: o.account_id,
        booked_on: day,
        kind: counter[o.kind],
        amount_cents: o.amount_cents,
        text: reason,
        transfer_pair_id: o.transfer_pair_id ? `${o.transfer_pair_id}-r` : null,
        reverses_id: o.id,
        lines: o.lines,
      });
      o.reversed_by_id = r.id;
      return r;
    });
  }

  /** notified of an answer 202: as set, otherwise whether approvals reach the role (approvalNotice). */
  private notifiedNow(): boolean {
    return this.notified ?? this.approvalNotice;
  }

  /** With four eyes on: an approval of the reversal instead (202), naming the outgoing half of a transfer. */
  private requestReverse(orig: Entry, day: string, reason: string): Answer {
    const pair = this.pairOf(orig);
    if (this.approvals.some((a) => a.state === 'PENDING' && pair.some((o) => o.id === a.object_id))) return { status: 409, body: { error: 'approval_pending' } };
    const object = pair.find((o) => o.kind === 'TRANSFER_OUT') ?? orig;
    const a = this.addApproval({ object_id: object.id, payload: { action: 'REVERSE', entry_id: object.id, booked_on: day, reason }, mine: true });
    return { status: 202, body: { approval: FakeServer.view(a), notified: this.notifiedNow() } };
  }

  /** A change of an account with four eyes on (F4d-vi): 409 approval_pending while one of the code is open, else 202. */
  private requestAccountChange(p: Omit<AccountChangePayload, 'action'>): Answer {
    if (this.approvals.some((x) => x.state === 'PENDING' && x.action === 'ACCOUNT_CHANGE' && x.object_id === p.code)) {
      return { status: 409, body: { error: 'approval_pending' } };
    }
    const ap = this.addApproval({ action: 'ACCOUNT_CHANGE', object_id: p.code, payload: { action: 'ACCOUNT_CHANGE', ...p }, mine: true });
    return { status: 202, body: { approval: FakeServer.view(ap), notified: this.notifiedNow() } };
  }

  /** The balance of an account at the end of the latest year, as the overview has it. */
  private balanceOf(a: Account): number {
    const year = this.years.length ? Math.max(...this.years.map((y) => y.year)) : null;
    if (year === null) return 0;
    return this.overviewOf(year).accounts.find((x) => x.id === a.id)?.closing_cents ?? 0;
  }

  /** The effect of a confirmed ACCOUNT_CHANGE after its check value; the refusal, null when it took effect. */
  private applyAccountChange(p: AccountChangePayload): Answer | null {
    const no = (code: string): Answer => ({ status: 409, body: { error: code } });
    if (p.field === 'CREATE') {
      if (this.accounts.some((x) => x.code === p.code)) return no('code_exists');
      this.accounts.push({ id: newId('acc'), active: true, created_at: '2026-11-25T10:00:00Z', opening_cents: null, opening_locked: false, opening_carried: false, ...(p.after as AccountInput) });
      return null;
    }
    const a = this.accounts.find((x) => x.id === p.account_id);
    if (!a) return no('account_changed');
    if (p.field === 'ACTIVE') {
      if (a.active !== p.before || this.balanceOf(a) !== p.balance_cents) return no('account_changed');
      a.active = p.after === true;
    } else if (p.field === 'CASH_MODE') {
      if (a.cash_mode !== p.before) return no('account_changed');
      a.cash_mode = p.after as CashMode;
    } else if (p.field === 'SUB_CASH') {
      const have = this.assignments.find((s) => s.account_id === a.id)?.role_ids ?? [];
      const ids = (list: unknown) => (list as RoleName[]).map((r) => r.role_id);
      if (have.join() !== ids(p.before).join()) return no('account_changed');
      this.assignments = [...this.assignments.filter((s) => s.account_id !== a.id), { account_id: a.id, role_ids: ids(p.after) }];
    } else if (p.field === 'OPENING') {
      if (a.opening_cents !== p.before) return no('account_changed');
      if (this.entries.some((e) => e.account_id === a.id && e.year === p.year)) return no('opening_locked');
      a.opening_cents = p.after as number;
    }
    return null;
  }

  /** GET /api/me: rights, links, today and the switches, nothing of the books. */
  private meAnswer(): Answer {
    const me: Record<string, unknown> = { rights: this.rights, coreUrl: this.coreUrl, today: this.today, clubName: this.clubName, four_eyes: this.settings.four_eyes, approval_notice: this.approvalNotice };
    if (this.rights.includes(RIGHT_SUB_CASH) && this.subCash !== null) me.sub_cash = { account_ids: [...this.subCash] };
    return { status: 200, body: me };
  }

  /** Adds an approval (PENDING, of another account unless mine): of the reversal of an entry unless action says otherwise. */
  addApproval(a: Partial<Approval & { accounts: string[] }> & { object_id: string }): Approval & { accounts: string[] } {
    const e = (a.action ?? 'REVERSE') === 'REVERSE' ? this.entries.find((x) => x.id === a.object_id) : undefined;
    const accounts = e ? [...new Set(this.pairOf(e).map((o) => o.account_id))].sort() : [];
    const out = {
      id: newId('ap'),
      action: 'REVERSE',
      payload: { action: 'REVERSE', entry_id: a.object_id, booked_on: this.today, reason: 'Betrag falsch' },
      payload_sha256: `sha-ap-${ids}`,
      state: 'PENDING' as const,
      requested_at: '2026-11-24T10:00:00Z',
      expires_at: '2026-12-01T10:00:00Z',
      decided_at: null,
      mine: false,
      accounts,
      ...a,
    };
    this.approvals.push(out);
    return out;
  }

  private static view(a: Approval & { accounts: string[] }): Approval {
    const { accounts: _, ...rest } = a;
    return structuredClone(rest);
  }

  /** The routes of the approvals (F4d) with the checks of the server the UI must show; null for any other route. */
  private approvalAnswer(method: string, seg: string[], url: URL, body: any): Answer | null {
    if (seg[2] !== 'approvals') return null;
    const ok = (b: unknown, status = 200): Answer => ({ status, body: b });
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const has = (...r: string[]) => r.some((x) => this.rights.includes(x));
    const whole = has(RIGHT_BOOK, RIGHT_CONFIRM, RIGHT_CLOSE, RIGHT_SETUP);
    if (!whole && !this.rights.includes(RIGHT_SUB_CASH)) return no(403, 'forbidden');
    // mayDecide of the server (F4d-ii).
    const all = (...r: string[]) => r.every((x) => this.rights.includes(x));
    const inGroup = (action: string) =>
      action === 'REVERSE'
        ? has(RIGHT_BOOK, RIGHT_CONFIRM)
        : action === 'FOUR_EYES_OFF'
          ? has(RIGHT_CONFIRM, RIGHT_SETUP)
          : action === 'CLOSE_YEAR'
            ? has(RIGHT_CLOSE, RIGHT_CONFIRM)
            : action === 'OPEN_CASH_BOX' || action === 'CLOSE_CASH_BOX'
              ? has(RIGHT_CONFIRM) || all(RIGHT_SETUP, RIGHT_BOOK)
              : action === 'ACCOUNT_CHANGE' || action === 'SETTING_CHANGE'
                ? has(RIGHT_CONFIRM, RIGHT_SETUP)
                : action === 'COUNT_DIFFERENCE'
                  ? has(RIGHT_BOOK, RIGHT_CONFIRM)
                  : false;
    const mayDecide = (action: string) => this.rights.includes(RIGHT_READ) && inGroup(action);
    if (method === 'GET' && seg[3] === 'waiting') {
      if (!whole) return no(403, 'forbidden');
      const counts = new Map<string, number>();
      let mine = 0;
      for (const a of this.approvals.filter((x) => x.state === 'PENDING')) {
        if (a.mine) mine++;
        else if (inGroup(a.action)) counts.set(a.action, (counts.get(a.action) ?? 0) + 1);
      }
      return ok({ waiting: [...counts].sort(([x], [y]) => (x < y ? -1 : 1)).map(([action, count]) => ({ action, count })), mine });
    }
    const seen = (a: Approval & { accounts: string[] }) =>
      whole ? a.mine || mayDecide(a.action) : a.accounts.length > 0 && a.accounts.every((x) => this.inScope(x));
    if (method === 'GET' && !seg[3]) {
      const state = url.searchParams.get('state');
      return ok({ approvals: this.approvals.filter((a) => seen(a) && (!state || a.state === state)).map(FakeServer.view) });
    }
    const a = this.approvals.find((x) => x.id === seg[3]);
    if (method === 'POST' && seg[4] === 'confirm' && !whole) return no(403, 'forbidden');
    if (method === 'POST' && whole && a && !a.mine && !mayDecide(a.action)) return no(403, inGroup(a.action) ? 'read_required' : 'forbidden');
    if (!a || !seen(a)) return no(404, 'not_found');
    if (method === 'GET' && !seg[4]) return ok(FakeServer.view(a));
    if (method !== 'POST' || body?.confirm !== true) return no(400, 'unconfirmed');
    if (a.state === 'EXPIRED') return no(409, 'expired');
    if (a.state !== 'PENDING') return no(409, 'approval_closed');
    if (seg[4] === 'cancel') {
      if (!a.mine && !whole) return no(403, 'forbidden');
      a.state = a.mine ? 'WITHDRAWN' : 'DECLINED';
      a.decided_at = `${this.today}T12:00:00Z`;
      return ok(FakeServer.view(a));
    }
    if (seg[4] !== 'confirm') return no(404, 'not_found');
    if (a.mine) return no(403, 'same_person');
    if (body.payload_sha256 !== a.payload_sha256) return no(409, 'payload_mismatch');
    if (a.action === 'FOUR_EYES_OFF') {
      this.settings = { ...this.settings, four_eyes: false };
    } else if (a.action === 'CLOSE_YEAR') {
      const p = a.payload as CloseYearPayload;
      const c = this.checklistOf(p.year);
      if (c.state === 'CLOSED') return no(409, 'year_closed');
      if (p.checklist_sha256 !== c.checklist_sha256) return no(409, 'checklist_changed');
      this.closeYear(p.year, Object.fromEntries(p.bank.map((b) => [b.account_id, b.statement_cents])));
    } else if (a.action === 'OPEN_CASH_BOX') {
      const p = a.payload as OpenCashBoxPayload;
      const refused = this.openRefused(p);
      if (refused) return refused;
      this.openNow(p);
    } else if (a.action === 'ACCOUNT_CHANGE') {
      const refused = this.applyAccountChange(a.payload as AccountChangePayload);
      if (refused) return refused;
    } else if (a.action === 'SETTING_CHANGE') {
      // The core is asked again for the role, then the check value (F4d-ix).
      const p = a.payload as SettingChangePayload;
      if (p.after !== null) {
        if (this.coreDown) return no(503, 'core_unavailable');
        if (!this.roles.some((r) => r.id === p.after)) return no(422, 'unknown_role');
      }
      if ((p.before ?? 'vorstand') !== this.settings.notify_role) return no(409, 'setting_changed');
      this.settings = { ...this.settings, notify_role: p.after ?? 'vorstand' };
    } else if (a.action === 'COUNT_DIFFERENCE') {
      // The check value first, then the checks of the count, as the requesting account.
      const p = a.payload as CountDifferencePayload;
      const box = this.accounts.find((x) => x.id === p.account_id);
      if (!box || box.cash_mode !== p.mode || this.previewOf(box, p.counted_on).book_cents !== p.book_cents || (this.lastCount(box.id)?.id ?? null) !== p.last_count_id) {
        return no(409, 'count_changed');
      }
      const saved = this.saveCount(box, p.counted_on, p, false);
      if (saved.status !== 201) return saved;
    } else if (a.action === 'CLOSE_CASH_BOX') {
      const p = a.payload as CloseCashBoxPayload;
      const box = this.accounts.find((x) => x.id === p.account_id);
      const last = this.lastCount(p.account_id);
      if (!box || last?.id !== p.count_id || this.previewOf(box, p.day).book_cents !== p.amount_cents) return no(409, 'cash_box_changed');
      const refused = this.closeRefused(box, p);
      if (refused) return refused;
      this.closeNow(box, p);
    } else {
      const p = a.payload as ReversePayload;
      const orig = this.entries.find((x) => x.id === a.object_id);
      const refused = this.reverseRefused(orig, p.booked_on);
      if (refused) return refused;
      this.reverseNow(orig!, p.booked_on, p.reason);
    }
    a.state = 'CONFIRMED';
    a.decided_at = `${this.today}T12:00:00Z`;
    return ok(FakeServer.view(a));
  }

  /** finanzen.teilkasse without finanzen.lesen. */
  private subCashOnly(): boolean {
    return !this.rights.includes(RIGHT_READ) && this.rights.includes(RIGHT_SUB_CASH);
  }

  /** Books through a sub cash box only: finanzen.teilkasse without finanzen.lesen and finanzen.buchen together. */
  private scoped(): boolean {
    return this.rights.includes(RIGHT_SUB_CASH) && !(this.rights.includes(RIGHT_READ) && this.rights.includes(RIGHT_BOOK));
  }

  /** The writing routes are open (finanzen.buchen or a sub cash box); the scope decides per account. */
  private mayBookSomewhere(): boolean {
    return this.rights.includes(RIGHT_BOOK) || this.rights.includes(RIGHT_SUB_CASH);
  }

  /**
   * The entries with pair_account_id as the server sets it: the account of
   * the other half of a transfer when the route reads every account (all)
   * or it is in the scope, else null.
   */
  private withPair(list: Entry[], all: boolean): Entry[] {
    return list.map((e) => {
      const other = e.transfer_pair_id ? this.entries.find((x) => x.transfer_pair_id === e.transfer_pair_id && x.id !== e.id) : undefined;
      const pair = other && (all || this.inScope(other.account_id)) ? other.account_id : null;
      return { ...e, pair_account_id: pair };
    });
  }

  /** Both halves of a transfer, or the entry alone, are in the scope. */
  private pairInScope(id: string | undefined): boolean {
    const e = this.entries.find((x) => x.id === id);
    const pair = e?.transfer_pair_id ? this.entries.filter((x) => x.transfer_pair_id === e.transfer_pair_id) : e ? [e] : [];
    return pair.length > 0 && pair.every((x) => this.inScope(x.account_id));
  }

  /**
   * The writing routes of F3b on accounts outside the scope: the count
   * preview and saving a count 404, booking 403 (a draft of another
   * account 404), reversing 404, the drafts 403 or 404. Null for an
   * account in the scope, undefined for any other route.
   */
  private outOfScope(method: string, route: string, seg: string[], body: any): Answer | null | undefined {
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    if (seg[2] === 'accounts' && seg[3] && ((method === 'GET' && seg[4] === 'count') || (method === 'POST' && seg[4] === 'counts' && !seg[5]))) {
      return this.inScope(seg[3]) ? null : no(404, 'not_found');
    }
    if (route === 'POST /api/entries') {
      if (!this.inScope(body?.account_id) || (body?.to_account_id && !this.inScope(body.to_account_id))) return no(403, 'forbidden');
      if (body?.draft_id !== undefined && !this.inScope(this.drafts.find((d) => d.id === body.draft_id)?.account_id)) return no(404, 'draft_not_found');
      return null;
    }
    if (method === 'POST' && seg[2] === 'entries' && seg[3] && seg[4] === 'reverse') return this.pairInScope(seg[3]) ? null : no(404, 'not_found');
    if (route === 'POST /api/drafts') return this.inScope(body?.account_id) ? null : no(403, 'forbidden');
    if (seg[2] === 'drafts' && seg[3] && ['GET', 'PUT', 'DELETE'].includes(method)) {
      if (!this.inScope(this.drafts.find((d) => d.id === seg[3])?.account_id)) return no(404, 'draft_not_found');
      if (method === 'PUT' && !this.inScope(body?.account_id)) return no(403, 'forbidden');
      return null;
    }
    return undefined;
  }

  private inScope(accountId: string | undefined | null): boolean {
    return !!accountId && (this.subCash ?? []).includes(accountId);
  }

  /**
   * The route table of F3b for a sub cash box alone: what it answers for a
   * route closed to it or an account outside its scope, null to serve the
   * route (lists are filtered there).
   */
  private subCashClosed(method: string, route: string, seg: string[], url: URL, body: any): Answer | null {
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    if (['GET /api/me', 'GET /api/years', 'GET /api/categories', 'GET /api/cost-centers', 'GET /api/accounts', 'GET /api/restore', 'GET /api/drafts'].includes(route)) return null;
    // The approvals filter by the scope themselves (approvalAnswer).
    if (seg[2] === 'approvals') return null;
    const writing = this.outOfScope(method, route, seg, body);
    if (writing !== undefined) return writing;
    if (seg[2] === 'accounts' && seg[3] && seg[4] === 'counts' && method === 'GET') return this.inScope(seg[3]) ? null : no(404, 'not_found');
    if (route === 'GET /api/entries') return this.inScope(url.searchParams.get('account_id')) ? null : no(403, 'forbidden');
    if (method === 'GET' && seg[2] === 'entries' && seg[3] && !seg[4]) return this.pairInScope(seg[3]) ? null : no(404, 'not_found');
    return no(403, 'forbidden');
  }

  /** The routes of finanzen.einrichten, with the checks of the server that the UI must show. */
  private setupAnswer(method: string, route: string, seg: string[], body: any): Answer {
    const ok = (b: unknown, status = 200): Answer => ({ status, body: structuredClone(b) });
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const year = Number(this.today.slice(0, 4));
    if (route === 'GET /api/setup') return ok(this.setupInfo());
    if (route === 'PUT /api/setup') {
      if (!['later', 'dismissed', 'done'].includes(body?.state) || Object.keys(body).length !== 1) return no(400, 'invalid');
      this.setupState = body.state;
      return ok(this.setupInfo());
    }
    if (route === 'PUT /api/settings') {
      if (typeof body.small_business !== 'boolean') return no(400, 'invalid');
      if (body.notify_role !== null) {
        if (this.coreDown) return no(503, 'core_unavailable');
        if (!this.roles.some((r) => r.id === body.notify_role)) return no(422, 'unknown_role');
      }
      if (body.four_eyes !== undefined && typeof body.four_eyes !== 'boolean') return no(400, 'invalid');
      if (this.settings.four_eyes && (body.notify_role ?? 'vorstand') !== this.settings.notify_role) {
        // Four eyes (F4d-ix): another role is an approval; the other fields are saved, the role stays.
        if (body.four_eyes === false) return no(400, 'invalid');
        if (this.approvals.some((a) => a.state === 'PENDING' && a.action === 'SETTING_CHANGE')) return no(409, 'approval_pending');
        const before = this.settings.notify_role === 'vorstand' ? null : this.settings.notify_role;
        this.settings = { ...this.settings, small_business: body.small_business, updated_at: '2026-11-25T10:00:00Z' };
        const payload = { action: 'SETTING_CHANGE', field: 'notify_role', before, after: body.notify_role };
        const a = this.addApproval({ action: 'SETTING_CHANGE', object_id: 'notify_role', payload, mine: true });
        return ok({ settings: this.settings, approval: FakeServer.view(a), notified: this.notifiedNow() }, 202);
      }
      if (this.settings.four_eyes && body.four_eyes === false) {
        // Four eyes (F4d-ii): switching off is an approval; the other fields are saved, the switch stays on.
        if (this.approvals.some((a) => a.state === 'PENDING' && a.action === 'FOUR_EYES_OFF')) return no(409, 'approval_pending');
        this.settings = { ...this.settings, small_business: body.small_business, notify_role: body.notify_role ?? 'vorstand', updated_at: '2026-11-25T10:00:00Z' };
        const a = this.addApproval({ action: 'FOUR_EYES_OFF', object_id: 'settings', payload: { action: 'FOUR_EYES_OFF' }, mine: true });
        return ok({ settings: this.settings, approval: FakeServer.view(a), notified: this.notifiedNow() }, 202);
      }
      this.settings = {
        ...this.settings,
        small_business: body.small_business,
        notify_role: body.notify_role ?? 'vorstand',
        four_eyes: body.four_eyes ?? this.settings.four_eyes,
        updated_at: '2026-11-25T10:00:00Z',
      };
      return ok(this.settings);
    }
    if (route === 'GET /api/roles') {
      if (this.coreDown) return no(503, 'core_unavailable');
      return ok({ roles: this.roles });
    }
    if (route === 'GET /api/sub-cash') {
      const list = this.assignments.filter((s) => s.role_ids.length > 0).sort((a, b) => a.account_id.localeCompare(b.account_id));
      return ok({ assignments: list });
    }
    if (method === 'PUT' && seg[2] === 'accounts' && seg[4] === 'sub-cash') {
      const ids = body?.role_ids;
      if (!Array.isArray(ids) || new Set(ids).size !== ids.length) return no(400, 'invalid');
      if (ids.length > 8) return no(409, 'too_many_roles');
      if (ids.length > 0 && this.coreDown) return no(503, 'core_unavailable');
      if (ids.some((r: string) => !this.roles.some((x) => x.id === r))) return no(422, 'unknown_role');
      if (!this.accounts.some((a) => a.id === seg[3])) return no(404, 'not_found');
      const sorted = [...ids].sort();
      const have = this.assignments.find((s) => s.account_id === seg[3])?.role_ids ?? [];
      if (this.settings.four_eyes && have.join() !== sorted.join()) {
        const named = (list: readonly string[]) => list.map((r) => ({ role_id: r, name: this.roles.find((x) => x.id === r)?.name ?? '' }));
        const a = this.accounts.find((x) => x.id === seg[3])!;
        return this.requestAccountChange({ code: a.code, account_id: a.id, field: 'SUB_CASH', year: null, before: named(have), after: named(sorted), balance_cents: null, open_balances: null });
      }
      this.assignments = [...this.assignments.filter((s) => s.account_id !== seg[3]), { account_id: seg[3]!, role_ids: sorted }];
      return ok({ account_id: seg[3], role_ids: sorted });
    }
    if (route === 'GET /api/departments') {
      if (this.coreDown) return no(503, 'core_unavailable');
      return ok({ departments: this.departments });
    }
    if (route === 'POST /api/years') {
      const y = body.year;
      if (this.years.some((x) => x.year === y)) return no(409, 'year_exists');
      const last = this.years.length ? Math.max(...this.years.map((x) => x.year)) : null;
      if (last === null ? y < 2000 || y > year : y > year + 1) return no(400, 'invalid');
      if (last !== null && y !== last + 1) return no(409, 'year_not_next');
      const opened = { year: y, state: 'OPEN', opened_at: '2026-11-25T10:00:00Z' };
      this.years.push(opened);
      return ok(opened, 201);
    }
    if (route === 'POST /api/accounts') {
      if (this.accounts.some((a) => a.code === body.code)) return no(409, 'code_exists');
      if (this.accounts.length >= 50) return no(409, 'too_many_accounts');
      if (this.settings.four_eyes) return this.requestAccountChange({ code: body.code, account_id: null, field: 'CREATE', year: null, before: null, after: body, balance_cents: null, open_balances: null });
      const a: Account = { id: newId('acc'), active: true, created_at: '2026-11-25T10:00:00Z', opening_cents: null, opening_locked: false, opening_carried: false, ...body };
      this.accounts.push(a);
      return ok(a, 201);
    }
    if (method === 'PATCH' && seg[2] === 'accounts') {
      const a = this.accounts.find((x) => x.id === seg[3]);
      if (!a) return no(404, 'not_found');
      if ('code' in body || 'kind' in body) return no(400, 'invalid');
      if (this.settings.four_eyes) {
        // F4d-vi: deactivating, reactivating or another cash mode is a request and may change nothing else.
        const active = 'active' in body && body.active !== a.active;
        const mode = 'cash_mode' in body && body.cash_mode !== a.cash_mode;
        if (active || mode) {
          const free = Object.entries(body).some(([k, v]) => !['active', 'cash_mode'].includes(k) && v !== (a as unknown as Record<string, unknown>)[k]);
          if (free || (active && mode)) return no(400, 'invalid');
          const base = { code: a.code, account_id: a.id, year: null };
          const balance = this.balanceOf(a);
          return this.requestAccountChange(
            active
              ? { ...base, field: 'ACTIVE', before: a.active, after: body.active, balance_cents: balance, open_balances: [{ year: 2026, balance_cents: balance }] }
              : { ...base, field: 'CASH_MODE', before: a.cash_mode, after: body.cash_mode, balance_cents: null, open_balances: null },
          );
        }
      }
      Object.assign(a, body);
      return ok(a);
    }
    if (method === 'PUT' && seg[2] === 'accounts' && seg[4] === 'opening') {
      const a = this.accounts.find((x) => x.id === seg[3]);
      if (!a) return no(404, 'not_found');
      const y = Number(seg[5]);
      if (!this.years.some((x) => x.year === y)) return no(404, 'year_not_found');
      const cents = body.amount_cents;
      if (!Number.isInteger(cents) || Math.abs(cents) > 100_000_000_000 || (a.kind === 'CASH' && cents < 0)) return no(400, 'invalid');
      if (a.opening_carried) return no(409, 'opening_carried');
      if (this.entries.some((e) => e.account_id === a.id && e.year === y)) return no(409, 'opening_locked');
      if (this.settings.four_eyes && cents !== a.opening_cents) {
        return this.requestAccountChange({ code: a.code, account_id: a.id, field: 'OPENING', year: y, before: a.opening_cents, after: cents, balance_cents: null, open_balances: null });
      }
      a.opening_cents = cents;
      return ok({ account_id: a.id, year: y, amount_cents: cents, source: 'MANUAL', set_at: '2026-11-25T10:00:00Z' });
    }
    if (route === 'POST /api/categories/template') {
      const keys = TEMPLATE_KEYS[body.template];
      if (!keys) return no(400, 'invalid');
      let created = 0;
      for (const key of keys) {
        if (this.categories.some((c) => c.key === key)) continue;
        this.categories.push({ id: newId('cat'), key, name_de: `Vorlage ${key}`, name_en: null, direction: 'IN', default_area: 'IDEELL', active: true, ...marks });
        created++;
      }
      this.settings.template = body.template;
      return ok({ template: body.template, created });
    }
    if (route === 'POST /api/categories') {
      if (this.categories.some((c) => c.key === body.key)) return no(409, 'key_exists');
      if (this.categories.length >= 200) return no(409, 'too_many_categories');
      if (body.direction !== 'IN' && (body.taxable_turnover || body.sport_event)) return no(400, 'invalid');
      const c: Category = { id: newId('cat'), active: true, ...body };
      this.categories.push(c);
      return ok(c, 201);
    }
    if (method === 'PATCH' && seg[2] === 'categories') {
      const c = this.categories.find((x) => x.id === seg[3]);
      if (!c) return no(404, 'not_found');
      if ('key' in body || 'direction' in body) return no(400, 'invalid');
      Object.assign(c, body);
      return ok(c);
    }
    if (route === 'POST /api/cost-centers' || (method === 'PATCH' && seg[2] === 'cost-centers')) {
      const have = method === 'PATCH' ? this.costCenters.find((x) => x.id === seg[3]) : undefined;
      if (method === 'PATCH' && !have) return no(404, 'not_found');
      const name: string | undefined = body.name;
      if (name !== undefined && this.costCenters.some((c) => c !== have && c.name.toLowerCase() === name.toLowerCase())) return no(409, 'name_exists');
      const dep: string | null | undefined = body.department_id;
      if (dep && dep !== have?.department_id) {
        if (this.coreDown) return no(503, 'core_unavailable');
        if (!this.departments.some((d) => d.id === dep)) return no(422, 'unknown_department');
        if (this.costCenters.some((c) => c !== have && c.department_id === dep)) return no(409, 'department_taken');
      }
      if (have) {
        Object.assign(have, body);
        return ok(have);
      }
      if (this.costCenters.length >= 200) return no(409, 'too_many_cost_centers');
      const c: CostCenter = { id: newId('cc'), department_id: null, active: true, ...body };
      this.costCenters.push(c);
      return ok(c, 201);
    }
    return no(404, 'not_found');
  }
}
