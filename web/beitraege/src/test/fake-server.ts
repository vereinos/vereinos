import { vi } from 'vitest';
import type { FeeRate, FeeType, HistoryCharge, HistoryPayment, Member, MemberReduction, OpenItem, Payer, Preview, Reduction, Settings, SetupState } from '@/types';
import { RIGHT_MANAGE, RIGHT_READ, RIGHT_SETUP } from '@/types';

/** A request the app sent. */
export interface Call {
  method: string;
  path: string;
  body: unknown;
}

type Answer = { status: number; body?: unknown };

/** Made-up members, as in the test core: no real names. */
export const MEMBERS: Member[] = [
  { member: 'm-anna', given_name: 'Anna', family_name: 'Ahorn', member_number: '1' },
  { member: 'm-bernd', given_name: 'Bernd', family_name: 'Birke', member_number: '2' },
  { member: 'm-clara', given_name: 'Clara', family_name: 'Ceder', member_number: null },
];

export const FEE_TYPES: FeeType[] = [
  { id: 'ft-erw', name: 'Erwachsene', department_id: 'dep-haupt', department_name: 'Hauptverein', current_rate: null },
  { id: 'ft-jug', name: 'Jugend', department_id: 'dep-haupt', department_name: 'Hauptverein', current_rate: null },
  { id: 'ft-tennis', name: 'Tennis', department_id: 'dep-tennis', department_name: 'Tennis', current_rate: null },
];

let ids = 0;
const newId = (prefix: string) => `${prefix}-${++ids}`;

/**
 * The module in memory, behind a stubbed fetch: enough of /api for the
 * pages. failNext makes the next matching request answer an error.
 */
export class FakeServer {
  rights: string[] = [RIGHT_READ, RIGHT_MANAGE];
  coreUrl = 'https://verein.example';
  feeTypes: FeeType[] = structuredClone(FEE_TYPES);
  members: Member[] = structuredClone(MEMBERS);
  rates: FeeRate[] = [];
  reductions: Reduction[] = [];
  memberReductions: MemberReduction[] = [];
  payers: Payer[] = [];
  openItems: OpenItem[] = [];
  /** Charges with their payments; when there are any, open items and histories come from them. */
  charges: HistoryCharge[] = [];
  /** Held members (erased in the core). */
  held: string[] = [];
  today = '2026-11-23';
  /** The previews in order; the last one repeats. */
  previews: Preview[] = [];
  previewCount = 0;
  /** The settings as GET /api/settings answers; settingsSaved is the step of the wizard. */
  settings: Settings = { proration: 'MONTHS', lead_days: 2, prenotice_days: 14, mandate_prefix: null, creditor: null };
  settingsSaved = false;
  setupState: SetupState = 'open';
  /** While set, every call waits for it: to see the page while a call runs. */
  hold: Promise<void> | null = null;
  calls: Call[] = [];
  private failures: { method: string; path: RegExp; answer: Answer }[] = [];

  constructor() {
    vi.stubGlobal('fetch', (input: string, init?: RequestInit) => this.fetch(input, init));
  }

  failNext(method: string, path: RegExp, status: number, code?: string) {
    this.failures.push({ method, path, answer: { status, body: code ? { error: code } : undefined } });
  }

  callsTo(method: string, path: string | RegExp): Call[] {
    return this.calls.filter((c) => c.method === method && (typeof path === 'string' ? c.path === path : path.test(c.path)));
  }

  setupInfo() {
    return {
      state: this.setupState,
      steps: {
        settings: this.settingsSaved,
        rates: this.rates.length > 0,
        creditor: this.settings.creditor !== null,
        prefix: this.settings.mandate_prefix !== null,
      },
    };
  }

  private keyCharges(member: string, feeType: string, period: string): HistoryCharge[] {
    return this.charges
      .filter((c) => c.member === member && c.fee_type_id === feeType && c.period === period)
      .sort((a, b) => a.revision - b.revision || Number(a.cancels_charge_id !== null) - Number(b.cancels_charge_id !== null));
  }

  /** The open items of every key, as the server computes them. */
  items(): OpenItem[] {
    const keys = new Map<string, HistoryCharge[]>();
    for (const c of this.charges) {
      const k = `${c.member} ${c.fee_type_id} ${c.period}`;
      keys.set(k, [...(keys.get(k) ?? []), c]);
    }
    return [...keys.values()].map(itemOf);
  }

  private cancel(c: HistoryCharge): HistoryCharge {
    c.cancelled = true;
    const cancellation: HistoryCharge = { ...c, id: newId('c'), amount_cents: -c.amount_cents, cancels_charge_id: c.id, cancelled: false, payments: [] };
    this.charges.push(cancellation);
    return cancellation;
  }

  private payment(c: HistoryCharge, amount: number, paidOn: string, method: HistoryPayment['method'], note: string | null): HistoryPayment {
    const p: HistoryPayment = { id: newId('p'), charge_id: c.id, amount_cents: amount, paid_on: paidOn, method, note, created_at: '2026-11-23T10:00:00.000Z' };
    c.payments.push(p);
    return p;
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
    const url = new URL(input, 'https://beitraege.example');
    const path = url.pathname;
    const ok = (b: unknown, status = 200): Answer => ({ status, body: b });
    const route = `${method} ${path}`;
    if (route === 'GET /api/me') return this.rights.includes(RIGHT_READ) ? ok({ rights: this.rights, coreUrl: this.coreUrl, today: this.today }) : ok({ error: 'forbidden' }, 403);
    if (route === 'GET /api/fee-types') {
      return ok(
        this.feeTypes.map((f) => ({ ...f, current_rate: this.rates.filter((r) => r.fee_type_id === f.id).sort((a, b) => b.valid_from.localeCompare(a.valid_from))[0] ?? null })),
      );
    }
    if (route === 'GET /api/members') return ok(this.members);
    if (route.endsWith(' /api/settings') || route.endsWith(' /api/settings/creditor') || route.endsWith(' /api/setup')) {
      if (method !== 'GET' && !this.rights.includes(RIGHT_SETUP)) return ok({ error: 'forbidden' }, 403);
      if (path === '/api/setup' && !this.rights.includes(RIGHT_SETUP)) return ok({ error: 'forbidden' }, 403);
    }
    if (route === 'GET /api/settings') return ok(structuredClone(this.settings));
    if (route === 'PUT /api/settings') {
      const { proration, lead_days, prenotice_days, mandate_prefix } = body;
      this.settings = { ...this.settings, proration, lead_days, prenotice_days, mandate_prefix };
      this.settingsSaved = true;
      return ok(body);
    }
    if (route === 'PUT /api/settings/creditor') {
      const iban = String(body.iban);
      this.settings.creditor = {
        name: body.name,
        address: body.address,
        creditor_id: body.creditor_id,
        iban: `${iban.slice(0, 4)} •••• ${iban.slice(-4)}`,
        changed_at: '2026-11-23T10:00:00.000Z',
      };
      return ok(this.settings.creditor);
    }
    if (route === 'GET /api/setup') return ok(this.setupInfo());
    if (route === 'PUT /api/setup') {
      if (!['later', 'dismissed', 'done'].includes(body?.state) || Object.keys(body).length !== 1) return ok({ error: 'invalid' }, 400);
      this.setupState = body.state;
      return ok(this.setupInfo());
    }
    if (route === 'GET /api/fee-rates') return ok(this.rates);
    if (route === 'POST /api/fee-rates') {
      const r = { ...body, id: newId('rate') };
      this.rates.push(r);
      return ok(r, 201);
    }
    if (method === 'PUT' && path.startsWith('/api/fee-rates/')) {
      const id = decodeURIComponent(path.split('/')[3]!);
      this.rates = this.rates.map((r) => (r.id === id ? { ...body, id } : r));
      return ok({ ...body, id });
    }
    if (method === 'DELETE' && path.startsWith('/api/fee-rates/')) {
      this.rates = this.rates.filter((r) => r.id !== decodeURIComponent(path.split('/')[3]!));
      return { status: 204 };
    }
    if (route === 'GET /api/reductions') return ok(this.reductions);
    if (route === 'POST /api/reductions') {
      const r = { ...body, id: newId('red') };
      this.reductions.push(r);
      return ok(r, 201);
    }
    if (method === 'PUT' && path.startsWith('/api/reductions/')) {
      const id = decodeURIComponent(path.split('/')[3]!);
      this.reductions = this.reductions.map((r) => (r.id === id ? { ...body, id } : r));
      return ok({ ...body, id });
    }
    if (method === 'DELETE' && path.startsWith('/api/reductions/')) {
      this.reductions = this.reductions.filter((r) => r.id !== decodeURIComponent(path.split('/')[3]!));
      return { status: 204 };
    }
    if (route === 'GET /api/member-reductions') return ok(this.memberReductions);
    if (route === 'POST /api/member-reductions') {
      const m = { ...body, id: newId('mr') };
      this.memberReductions.push(m);
      return ok(m, 201);
    }
    if (method === 'PUT' && path.startsWith('/api/member-reductions/')) {
      const id = decodeURIComponent(path.split('/')[3]!);
      this.memberReductions = this.memberReductions.map((m) => (m.id === id ? { ...body, id } : m));
      return ok({ ...body, id });
    }
    if (method === 'DELETE' && path.startsWith('/api/member-reductions/')) {
      this.memberReductions = this.memberReductions.filter((m) => m.id !== decodeURIComponent(path.split('/')[3]!));
      return { status: 204 };
    }
    if (route === 'GET /api/payers') return ok(this.payers);
    if (method === 'PUT' && path.startsWith('/api/payers/')) {
      const member = decodeURIComponent(path.split('/')[3]!);
      const p = { member, payer_member: body.payer_member, method: body.method };
      this.payers = [...this.payers.filter((x) => x.member !== member), p];
      return ok(p);
    }
    if (method === 'DELETE' && path.startsWith('/api/payers/')) {
      this.payers = this.payers.filter((x) => x.member !== decodeURIComponent(path.split('/')[3]!));
      return { status: 204 };
    }
    if (route === 'GET /api/open-items' && this.charges.length > 0) {
      const member = url.searchParams.get('member');
      const state = url.searchParams.get('state') ?? 'open';
      const items = this.items()
        .filter((it) => !member || it.member === member)
        .filter((it) => state === 'all' || (state === 'open' ? it.balance_cents > 0 : it.balance_cents < 0));
      return ok({ items, next: null });
    }
    if (route === 'GET /api/charge-history') {
      const [member, feeType, period] = ['member', 'fee_type_id', 'period'].map((k) => url.searchParams.get(k) ?? '');
      const charges = this.keyCharges(member!, feeType!, period!);
      if (charges.length === 0) return ok({ error: 'not_found' }, 404);
      return ok({ item: itemOf(charges), held: this.held.includes(member!), charges: structuredClone(charges) });
    }
    if (route === 'POST /api/payments') {
      const c = this.charges.find((x) => x.id === body.charge_id);
      if (!c) return ok({ error: 'unknown_charge' }, 422);
      const p = this.payment(c, body.amount_cents, body.paid_on, body.method, body.note ?? null);
      return ok(p, 201);
    }
    if (method === 'POST' && /^\/api\/charges\/[^/]+\/cancel$/.test(path)) {
      const c = this.charges.find((x) => x.id === decodeURIComponent(path.split('/')[3]!));
      if (!c) return ok({ error: 'not_found' }, 404);
      if (c.cancels_charge_id) return ok({ error: 'is_cancellation' }, 409);
      if (c.cancelled) return ok({ error: 'already_cancelled' }, 409);
      return ok(this.cancel(c), 201);
    }
    if (method === 'POST' && /^\/api\/charges\/[^/]+\/correct$/.test(path)) {
      const c = this.charges.find((x) => x.id === decodeURIComponent(path.split('/')[3]!));
      if (!c) return ok({ error: 'not_found' }, 404);
      const cancellation = this.cancel(c);
      const charge: HistoryCharge = {
        ...c,
        id: newId('c'),
        revision: c.revision + 1,
        due_on: body.due_on ?? c.due_on,
        base_cents: body.amount_cents,
        amount_cents: body.amount_cents,
        reduction: null,
        cancelled: false,
        cancels_charge_id: null,
        payments: [],
      };
      this.charges.push(charge);
      return ok({ cancellation, charge }, 201);
    }
    if (route === 'POST /api/offsets') {
      const from = this.charges.find((x) => x.id === body.from_charge_id)!;
      const to = this.charges.find((x) => x.id === body.to_charge_id)!;
      return ok([this.payment(from, -body.amount_cents, this.today, 'OFFSET', null), this.payment(to, body.amount_cents, this.today, 'OFFSET', null)], 201);
    }
    if (route === 'POST /api/refunds') {
      const c = this.charges.find((x) => x.id === body.charge_id)!;
      return ok(this.payment(c, -body.amount_cents, body.paid_on, 'REFUND', null), 201);
    }
    if (route === 'GET /api/open-items') {
      const limit = Number(url.searchParams.get('limit') ?? 100);
      const start = Number(url.searchParams.get('after') ?? 0);
      const items = this.openItems.slice(start, start + limit);
      return ok({ items, next: start + limit < this.openItems.length ? String(start + limit) : null });
    }
    if (route === 'POST /api/charge-runs/preview') {
      const pv = this.previews[Math.min(this.previewCount, this.previews.length - 1)];
      this.previewCount++;
      return pv ? ok({ ...pv, period: body.period }) : ok({ error: 'invalid' }, 400);
    }
    if (route === 'POST /api/charge-runs') return ok({ created: body.expect.count, total_cents: body.expect.total_cents });
    return ok({ error: 'not_found' }, 404);
  }
}

/** The open item of the charges of one key (store.itemOf). */
export function itemOf(charges: HistoryCharge[]): OpenItem {
  const first = charges[0]!;
  const charged = charges.reduce((sum, c) => sum + c.amount_cents, 0);
  const paid = charges.reduce((sum, c) => sum + c.payments.reduce((s, p) => s + p.amount_cents, 0), 0);
  const cur = charges.filter((c) => c.cancels_charge_id === null).sort((a, b) => b.revision - a.revision)[0]!;
  return {
    member: first.member,
    fee_type_id: first.fee_type_id,
    period: first.period,
    department_id: cur.department_id,
    due_on: cur.due_on,
    charged_cents: charged,
    paid_cents: paid,
    balance_cents: charged - paid,
    current_charge_id: cur.cancelled ? null : cur.id,
  };
}

/** A charge of revision 1 without payments. */
export function charge(id: string, member: string, period: string, amount: number, extra: Partial<HistoryCharge> = {}): HistoryCharge {
  return {
    id,
    member,
    fee_type_id: 'ft-erw',
    department_id: 'dep-haupt',
    period,
    revision: 1,
    due_on: `${period.slice(0, 4)}-01-31`,
    base_cents: amount,
    reduction: null,
    amount_cents: amount,
    cancels_charge_id: null,
    cancelled: false,
    created_at: '2026-11-01T09:00:00.000Z',
    payments: [],
    ...extra,
  };
}
