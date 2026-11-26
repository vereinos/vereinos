import { vi } from 'vitest';
import type { Account, Category, CostCenter, Draft, Entry, EntryInput, Restore, Settings, Year } from '@/types';
import { RIGHT_BOOK, RIGHT_CLOSE, RIGHT_READ } from '@/types';

/** A request the app sent. */
export interface Call {
  method: string;
  path: string;
  body: any;
}

type Answer = { status: number; body?: unknown };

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
    ...extra,
  };
}

export function cash(extra: Partial<Account> = {}): Account {
  return { ...bank(), id: 'acc-cash', code: 'B1', name: 'Barkasse', kind: 'CASH', cash_mode: 'LEDGER', default_area: null, opening_cents: 5000, ...extra };
}

export const CATEGORIES: Category[] = [
  { id: 'cat-fee', key: 'fees', name_de: 'Mitgliedsbeiträge', name_en: 'Membership fees', direction: 'IN', default_area: 'IDEELL', active: true },
  { id: 'cat-bar', key: 'bar', name_de: 'Getränkeverkauf', name_en: 'Drinks sold', direction: 'IN', default_area: 'WGB', active: true },
  { id: 'cat-rent', key: 'rent', name_de: 'Hallenmiete', name_en: null, direction: 'OUT', default_area: 'ZB', active: true },
  { id: 'cat-misc', key: 'misc', name_de: 'Sonstiges', name_en: 'Other', direction: 'BOTH', default_area: 'VV', active: true },
  { id: 'cat-old', key: 'old', name_de: 'Alte Kategorie', name_en: null, direction: 'IN', default_area: 'IDEELL', active: false },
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
  settings: Settings = { key_state: 'ok', restore_pending: false };
  years: Year[] = [
    { year: 2025, state: 'OPEN', opened_at: '2025-01-01T10:00:00Z' },
    { year: 2026, state: 'OPEN', opened_at: '2026-01-01T10:00:00Z' },
  ];
  accounts: Account[] = [bank(), cash()];
  categories: Category[] = structuredClone(CATEGORIES);
  costCenters: CostCenter[] = structuredClone(COST_CENTERS);
  entries: Entry[] = [];
  drafts: Draft[] = [];
  restore: Restore = { restored_at: null, acknowledged_at: null, locked: false, next_numbers: [] };
  /** How many entries a page of GET /api/entries holds. */
  pageSize = 100;
  /** While set, every call waits for it: to see the page while a call runs. */
  hold: Promise<void> | null = null;
  calls: Call[] = [];
  private failures: { method: string; path: RegExp; answer: Answer }[] = [];

  constructor() {
    vi.stubGlobal('fetch', (input: string, init?: RequestInit) => this.fetch(input, init));
  }

  failNext(method: string, path: RegExp, status: number, code?: string, extra: Record<string, unknown> = {}) {
    this.failures.push({ method, path, answer: { status, body: code ? { error: code, ...extra } : undefined } });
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

  private async fetch(input: string, init?: RequestInit): Promise<Response> {
    const method = init?.method ?? 'GET';
    const body = typeof init?.body === 'string' ? JSON.parse(init.body) : undefined;
    this.calls.push({ method, path: input, body });
    if (this.hold) await this.hold;
    const i = this.failures.findIndex((f) => f.method === method && f.path.test(input));
    const answer = i >= 0 ? this.failures.splice(i, 1)[0]!.answer : this.answer(method, input, body);
    if (answer.status === 204) return new Response(null, { status: 204 });
    return new Response(answer.body === undefined ? '' : JSON.stringify(answer.body), {
      status: answer.status,
      headers: answer.body === undefined ? {} : { 'Content-Type': 'application/json' },
    });
  }

  private answer(method: string, input: string, body: any): Answer {
    const url = new URL(input, 'https://finanzen.example');
    const path = url.pathname;
    const ok = (b: unknown, status = 200): Answer => ({ status, body: b });
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const route = `${method} ${path}`;
    const seg = path.split('/').map(decodeURIComponent);
    if (!this.rights.includes(RIGHT_READ)) return no(403, 'forbidden');
    const book = this.rights.includes(RIGHT_BOOK);

    if (route === 'GET /api/me') return ok({ rights: this.rights, coreUrl: this.coreUrl, today: this.today });
    if (route === 'GET /api/settings') return ok(structuredClone(this.settings));
    if (route === 'GET /api/years') return ok(this.years);
    if (route === 'GET /api/accounts') {
      const year = url.searchParams.get('year');
      if (year && !this.years.some((y) => String(y.year) === year)) return no(404, 'year_not_found');
      return ok({ year: year ? Number(year) : null, accounts: this.accounts.map((a) => ({ ...a, opening_cents: year ? a.opening_cents : null })) });
    }
    if (route === 'GET /api/categories') return ok(this.categories);
    if (route === 'GET /api/cost-centers') return ok(this.costCenters);
    if (route === 'GET /api/restore') return ok(structuredClone(this.restore));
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
      return ok({ entries: all.slice(0, this.pageSize), more: all.length > this.pageSize });
    }
    if (route === 'POST /api/entries') {
      if (!book) return no(403, 'forbidden');
      if (this.restore.locked) return no(409, 'restore_unconfirmed');
      if (body.draft_id !== undefined) {
        if (!this.drafts.some((d) => d.id === body.draft_id)) return no(404, 'draft_not_found');
        this.drafts = this.drafts.filter((d) => d.id !== body.draft_id);
      }
      if (body.kind === 'TRANSFER') {
        const pair = newId('pair');
        const out = this.addEntry({ account_id: body.account_id, booked_on: body.booked_on, kind: 'TRANSFER_OUT', amount_cents: body.amount_cents, text: body.text, transfer_pair_id: pair, lines: [] });
        const inn = this.addEntry({ account_id: body.to_account_id, booked_on: body.booked_on, kind: 'TRANSFER_IN', amount_cents: body.amount_cents, text: body.text, transfer_pair_id: pair, lines: [] });
        return ok({ entries: [out, inn] }, 201);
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
    if (method === 'POST' && seg[2] === 'entries' && seg[4] === 'reverse') {
      if (!book) return no(403, 'forbidden');
      if (this.restore.locked) return no(409, 'restore_unconfirmed');
      const orig = this.entries.find((e) => e.id === seg[3]);
      if (!orig) return no(404, 'not_found');
      if (orig.reverses_id) return no(409, 'is_reversal');
      const originals = orig.transfer_pair_id ? this.entries.filter((e) => e.transfer_pair_id === orig.transfer_pair_id && e.reverses_id === null) : [orig];
      if (originals.some((o) => o.reversed_by_id)) return no(409, 'already_reversed');
      const counter = { IN: 'OUT', OUT: 'IN', TRANSFER_OUT: 'TRANSFER_IN', TRANSFER_IN: 'TRANSFER_OUT', TAKINGS: 'OUT' } as const;
      const out = originals.map((o) => {
        const r = this.addEntry({
          account_id: o.account_id,
          booked_on: body.booked_on,
          kind: counter[o.kind],
          amount_cents: o.amount_cents,
          text: body.reason,
          transfer_pair_id: o.transfer_pair_id ? `${o.transfer_pair_id}-r` : null,
          reverses_id: o.id,
          lines: o.lines,
        });
        o.reversed_by_id = r.id;
        return r;
      });
      return ok({ entries: out }, 201);
    }
    if (path.startsWith('/api/drafts')) {
      if (!book) return no(403, 'forbidden');
      if (route === 'GET /api/drafts') return ok({ drafts: this.drafts });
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
}
