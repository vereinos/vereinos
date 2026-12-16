import { vi } from 'vitest';
import type {
  CoreClub,
  AuditReport,
  DepartmentReport,
  Collection,
  CollectionPreview,
  FeeRate,
  FeeType,
  HistoryCharge,
  HistoryPayment,
  Mandate,
  Member,
  MemberReduction,
  OpenItem,
  Payer,
  Prenotice,
  Preview,
  Reduction,
  Settings,
  SetupState,
} from '@/types';
import { RIGHT_COLLECT, RIGHT_MANAGE, RIGHT_READ, RIGHT_SETUP } from '@/types';

/** A request the app sent. */
export interface Call {
  method: string;
  path: string;
  body: unknown;
}

/** An answer: JSON body, or raw text with its content type (pages to print, the file for the bank). */
type Answer = { status: number; body?: unknown; raw?: string; type?: string; disposition?: string };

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
  /** Mandates as GET /api/mandates shows them; the full IBAN of each in ibans. */
  mandates: Mandate[] = [];
  ibans = new Map<string, string>();
  prenotices = new Map<string, Prenotice[]>();
  /** The preview of a collection, whatever the day; days in badDays answer 400 invalid. */
  collectionPreview: CollectionPreview | null = null;
  badDays: string[] = [];
  collections: Collection[] = [];
  /** What the server takes as the members of an item (collection_item_charges) when it differs from item.members; a fee_member outside answers 400 invalid. */
  itemMembers = new Map<string, string[]>();
  /** What booking sums up as DEBIT payments; null: the control sum, as it should be. */
  bookedCents: number | null = null;
  /** GET /api/audit-report without since; with since the same entries, since set to it. */
  auditReport: AuditReport = { since: null, entries: [], created: 0, changed: 0 };
  /** GET /api/department-report, whatever within; within set to the one asked. */
  departmentReport: DepartmentReport = {
    within: '',
    departments: [],
    total: { members: 0, charged_cents: 0, received_cents: 0, returned_cents: 0, returned_count: 0, refunded_cents: 0, offset_cents: 0, paid_cents: 0, open_cents: 0, credit_cents: 0 },
  };
  /** The bodies of POST /api/prenotices/list that got a list. */
  prenoticeLists: unknown[] = [];
  /** While set, every call waits for it: to see the page while a call runs. */
  hold: Promise<void> | null = null;
  /** Requests that wait until their gate opens (holdOnly). */
  private gates: { method: string; path: RegExp; open: Promise<void> }[] = [];
  /** GET /api/settings/core-club. */
  coreClub: CoreClub = { name: null, fits: false };
  calls: Call[] = [];
  private failures: { method: string; path: RegExp; answer: Answer }[] = [];

  constructor() {
    vi.stubGlobal('fetch', (input: string, init?: RequestInit) => this.fetch(input, init));
  }

  failNext(method: string, path: RegExp, status: number, code?: string) {
    this.failures.push({ method, path, answer: { status, body: code ? { error: code } : undefined } });
  }

  /** Makes the matching requests wait until the returned function is called. */
  holdOnly(method: string, path: RegExp): () => void {
    let release!: () => void;
    const gate = { method, path, open: new Promise<void>((r) => (release = r)) };
    this.gates.push(gate);
    return () => {
      this.gates = this.gates.filter((g) => g !== gate);
      release();
    };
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
    const gate = this.gates.find((g) => g.method === method && g.path.test(input));
    if (gate) await gate.open;
    const i = this.failures.findIndex((f) => f.method === method && f.path.test(input));
    const answer = i >= 0 ? this.failures.splice(i, 1)[0]!.answer : this.answer(method, input, body);
    if (answer.status === 204) return new Response(null, { status: 204 });
    if (answer.raw !== undefined) {
      const headers: Record<string, string> = { 'Content-Type': answer.type ?? 'text/plain' };
      if (answer.disposition) headers['Content-Disposition'] = answer.disposition;
      return new Response(answer.raw, { status: answer.status, headers });
    }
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
    if (route === 'GET /api/settings/core-club') return this.rights.includes(RIGHT_SETUP) ? ok({ ...this.coreClub }) : ok({ error: 'forbidden' }, 403);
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
    if (method === 'POST' && /^\/api\/collection-items\/[^/]+\/return$/.test(path)) return this.returnItem(decodeURIComponent(path.split('/')[3]!), body);
    if (route === 'POST /api/prenotices/list') return this.prenoticeList(body);
    if (route === 'GET /api/audit-report') {
      const since = url.searchParams.get('since');
      return ok({ ...structuredClone(this.auditReport), ...(since ? { since } : {}) });
    }
    if (route === 'GET /api/audit-report/csv') {
      if (!['de', 'en'].includes(url.searchParams.get('lang') ?? '')) return ok({ error: 'invalid' }, 400);
      const name = url.searchParams.get('lang') === 'de' ? 'kassenpruefung-2026-11-23.csv' : 'audit-report-2026-11-23.csv';
      return { status: 200, raw: '\uFEFFat;sub\r\n', type: 'text/csv; charset=utf-8', disposition: `attachment; filename=${name}` };
    }
    if (route === 'GET /api/department-report') return ok({ ...structuredClone(this.departmentReport), within: url.searchParams.get('within') });
    if (route === 'GET /api/department-report/csv' || route === 'GET /api/department-report/print') {
      const lang = url.searchParams.get('lang') ?? '';
      if (!['de', 'en'].includes(lang)) return ok({ error: 'invalid', field: 'lang' }, 400);
      const within = url.searchParams.get('within') ?? '';
      if (route.endsWith('/print')) return { status: 200, raw: `<!doctype html><title>report ${within} ${lang}</title>`, type: 'text/html; charset=utf-8' };
      const name = `${lang === 'de' ? 'abrechnung-abteilungen' : 'department-report'}-${within}.csv`;
      return { status: 200, raw: '\uFEFFAbteilung;Beitragsart\r\n', type: 'text/csv; charset=utf-8', disposition: `attachment; filename=${name}` };
    }
    const collecting = path.startsWith('/api/mandates') || path.startsWith('/api/collections');
    if (collecting) return this.collect(method, path, url, body);
    return ok({ error: 'not_found' }, 404);
  }

  /** POST /api/prenotices/list (B3b-2): a page or CSV; afterwards the preview has no warnings left. */
  private prenoticeList(body: any): Answer {
    const fail = (status: number, error: string): Answer => ({ status, body: { error } });
    if (!this.rights.includes(RIGHT_COLLECT)) return fail(403, 'forbidden');
    if (!['html', 'csv'].includes(body?.format) || !['de', 'en'].includes(body?.lang)) return fail(400, 'invalid');
    if (this.settings.creditor === null) return fail(409, 'creditor_missing');
    if (!this.collectionPreview || this.badDays.includes(body.collection_date)) return fail(400, 'invalid');
    if (!this.withRecollect(this.collectionPreview, body.recollect_item_ids ?? [])) return fail(409, 'recollect_invalid');
    this.prenoticeLists.push(body);
    this.collectionPreview.prenotice_warnings = [];
    if (body.format === 'html') return { status: 200, raw: `<!doctype html><title>prenotice ${body.lang}</title>`, type: 'text/html; charset=utf-8' };
    const name = `${body.lang === 'de' ? 'vorabankuendigung' : 'prenotice'}-${body.collection_date}.csv`;
    return { status: 200, raw: '\uFEFFTSV-1;Anna Ahorn\r\n', type: 'text/csv; charset=utf-8', disposition: `attachment; filename=${name}` };
  }

  /** POST /api/collection-items/{id}/return (B3b-1), in the order of the server's checks. */
  private returnItem(id: string, body: any): Answer {
    const fail = (status: number, error: string): Answer => ({ status, body: { error } });
    if (!this.rights.includes(RIGHT_COLLECT)) return fail(403, 'forbidden');
    const c = this.collections.find((x) => (x.items ?? []).some((it) => it.id === id));
    const it = c?.items?.find((x) => x.id === id);
    if (!c || !it) return fail(404, 'not_found');
    if (!['AC04', 'AC06', 'AM04', 'MD01', 'MD06', 'MS02', 'SL01', 'OTHER'].includes(body?.reason)) return fail(400, 'invalid');
    if (typeof body.returned_on !== 'string' || body.returned_on > this.today) return fail(400, 'invalid');
    if (body.fee_cents === undefined) {
      if (body.fee_member !== undefined) return fail(400, 'invalid');
    } else {
      if (body.reason === 'MD01') return fail(400, 'fee_not_allowed');
      if (body.fee_cents < 1 || body.fee_cents > 5000) return fail(400, 'invalid');
      if (body.fee_actual !== true) return fail(400, 'fee_not_confirmed');
    }
    if (c.state !== 'BOOKED') return fail(409, 'collection_not_booked');
    if (it.returned) return fail(409, 'already_returned');
    if (body.returned_on < c.collection_date) return fail(400, 'invalid');
    const members = this.itemMembers.get(id) ?? it.members;
    if (body.fee_cents !== undefined && members && !members.includes(body.fee_member)) return fail(400, 'invalid');
    it.returned = { returned_on: body.returned_on, reason: body.reason };
    if (body.reason === 'MD01' || body.reason === 'AC04') {
      const m = this.mandates.find((x) => x.reference === it.mandate_reference);
      if (m && m.status === 'ACTIVE') {
        m.status = 'INVALID';
        m.ended_on = body.returned_on;
        m.expires_on = null;
      }
    }
    return { status: 201, body: { item: structuredClone(it), fee_charge_id: body.fee_cents === undefined ? null : newId('fee') } };
  }

  /** The preview with the returned items ids taken again; null when one is not offered (409 recollect_invalid). */
  private withRecollect(pv: CollectionPreview, ids: string[]): CollectionPreview | null {
    const offered = pv.recollect ?? [];
    const taken = ids.map((id) => offered.find((r) => r.id === id));
    if (taken.some((r) => !r)) return null;
    const extra = taken.reduce((sum, r) => sum + r!.amount_cents, 0);
    return { ...structuredClone(pv), nb_of_txs: pv.nb_of_txs + taken.length, ctrl_sum_cents: pv.ctrl_sum_cents + extra };
  }

  private locked(): boolean {
    return this.settings.restore?.locked ?? false;
  }

  /** Mandates and collections (B2a, B2b, B3a-1, B3a-2), as far as the pages need them. */
  private collect(method: string, path: string, url: URL, body: any): Answer {
    const ok = (b: unknown, status = 200): Answer => ({ status, body: b });
    const fail = (status: number, error: string) => ok({ error }, status);
    const reads = method === 'GET' && !path.endsWith('/preview');
    if (!reads && !this.rights.includes(RIGHT_COLLECT)) return fail(403, 'forbidden');
    const parts = path.split('/').map(decodeURIComponent);
    const route = `${method} ${path}`;
    if (route === 'GET /api/mandates') return ok(structuredClone(this.mandates));
    if (route === 'POST /api/mandates') {
      if (this.settings.mandate_prefix === null) return fail(409, 'setup_missing');
      const dup = this.mandates.find((m) => m.status === 'ACTIVE' && this.ibans.get(m.id) === body.iban);
      if (dup && !body.allow_duplicate) return ok({ error: 'iban_exists', reference: dup.reference }, 409);
      const id = newId('new-mandate');
      const m: Mandate = {
        id,
        reference: `${this.settings.mandate_prefix}-${this.mandates.length + 1}`,
        holder_name: body.holder_name,
        holder_member: body.holder_member,
        iban: mask(body.iban),
        status: 'ACTIVE',
        signed_on: body.signed_on,
        ended_on: null,
        payers: [...body.members].sort(),
        amend_pending: false,
        iban_changed_on: null,
        expires_on: '2029-11-30',
      };
      this.mandates.push(m);
      this.ibans.set(id, body.iban);
      return ok(m, 201);
    }
    if (path === '/api/collections/preview' && method === 'GET') {
      const date = url.searchParams.get('date') ?? '';
      if (this.badDays.includes(date) || !this.collectionPreview) return fail(400, 'invalid');
      const pv = this.withRecollect(this.collectionPreview, url.searchParams.getAll('recollect'));
      if (!pv) return fail(409, 'recollect_invalid');
      return ok({ ...pv, collection_date: date || pv.earliest_date, restore_locked: this.locked() });
    }
    if (route === 'POST /api/collections/restore-ack') {
      const r = this.settings.restore;
      if (!r?.restored_at || body.restored_at !== r.restored_at) return fail(400, 'invalid');
      this.settings.restore = { restored_at: r.restored_at, acknowledged_at: r.restored_at, locked: false };
      return ok(this.settings.restore);
    }
    if (route === 'GET /api/collections') return ok(this.collections.map(({ items: _items, booked_cents: _booked, ...c }) => structuredClone(c)));
    if (route === 'POST /api/collections') {
      if (this.locked()) return fail(409, 'restore_unconfirmed');
      if (this.settings.creditor === null) return fail(409, 'creditor_missing');
      const pv = this.withRecollect(this.collectionPreview!, body.recollect_item_ids ?? []);
      if (!pv) return fail(409, 'recollect_invalid');
      if (pv.creditor_change && body.creditor_confirmed_at !== pv.creditor_change.changed_at) return fail(409, 'creditor_unconfirmed');
      const c: Collection = {
        id: newId('new-coll'),
        collection_date: body.collection_date,
        state: 'CREATED',
        nb_of_txs: pv.nb_of_txs,
        ctrl_sum_cents: pv.ctrl_sum_cents,
        creditor_iban: '••••3000',
        file_sha256_prefix: '0a1b2c3d4e5f',
        file_sha256_hint: 'collections.compareHash',
        created_at: '2026-11-23T10:00:00Z',
        state_at: '2026-11-23T10:00:00Z',
        items: pv.items.map((it, i) => ({ id: `item-${i}`, mandate_reference: it.mandate_reference, iban: it.iban, amount_cents: it.amount_cents })),
      };
      this.collections.push(c);
      return ok(c, 201);
    }
    if (parts[2] === 'collections' && parts[3]) {
      const c = this.collections.find((x) => x.id === parts[3]);
      if (!c) return fail(404, 'not_found');
      if (method === 'GET' && parts.length === 4) return ok(structuredClone(c));
      if (method === 'POST' && parts[4] === 'file') {
        if (body?.confirm !== true) return fail(400, 'invalid');
        if (this.locked()) return fail(409, 'restore_unconfirmed');
        if (c.state !== 'CREATED') return fail(409, 'invalid_state');
        return { status: 200, raw: '<?xml version="1.0"?><Document/>', type: 'application/xml' };
      }
      if (method === 'POST' && parts[4] === 'state') {
        if (body.to === 'REJECTED' && body.statement_checked !== true) return fail(400, 'invalid');
        if (this.locked()) return fail(409, 'restore_unconfirmed');
        const next: Record<string, string[]> = { CREATED: ['SUBMITTED', 'DISCARDED'], SUBMITTED: ['BOOKED', 'REJECTED'] };
        if (!(next[c.state] ?? []).includes(body.to)) return fail(409, 'invalid_transition');
        if (body.to === 'BOOKED') {
          if (c.collection_date > this.today) return fail(409, 'not_due');
          c.booked_cents = this.bookedCents ?? c.ctrl_sum_cents;
        }
        c.state = body.to;
        return ok(structuredClone(c));
      }
    }
    if (parts[2] === 'mandates' && parts[3]) {
      const m = this.mandates.find((x) => x.id === parts[3]);
      if (!m) return fail(404, 'not_found');
      const sub = parts[4];
      const ended = m.status !== 'ACTIVE';
      if (method === 'GET' && !sub) return ok(structuredClone(m));
      if (method === 'GET' && sub === 'prenotices') return ok(this.prenotices.get(m.id) ?? []);
      if (method === 'POST' && sub === 'iban') return ok({ iban: this.ibans.get(m.id) });
      if (method === 'POST' && (sub === 'form' || sub === 'holder-report')) {
        if (!['de', 'en'].includes(body?.lang)) return fail(400, 'invalid');
        if (sub === 'form' && this.settings.creditor === null) return fail(409, 'creditor_missing');
        return { status: 200, raw: `<!doctype html><title>${sub} ${body.lang}</title>`, type: 'text/html; charset=utf-8' };
      }
      if (ended) return fail(409, 'mandate_ended');
      if (method === 'PATCH' && !sub) {
        if (body.iban !== undefined) {
          const dup = this.mandates.find((x) => x.id !== m.id && x.status === 'ACTIVE' && this.ibans.get(x.id) === body.iban);
          if (dup && !body.allow_duplicate) return ok({ error: 'iban_exists', reference: dup.reference }, 409);
          this.ibans.set(m.id, body.iban);
          m.iban = mask(body.iban);
          m.amend_pending = true;
          m.iban_changed_on = this.today;
        }
        if (body.holder_name !== undefined) m.holder_name = body.holder_name;
        return ok(structuredClone(m));
      }
      if (method === 'PUT' && sub === 'payers') {
        m.payers = [...body.members].sort();
        if (m.payers.length === 0) this.end(m, this.today);
        return ok(structuredClone(m));
      }
      if (method === 'POST' && sub === 'revoke') {
        if (body.on < m.signed_on || body.on > this.today) return fail(400, 'invalid');
        this.end(m, body.on);
        return ok(structuredClone(m));
      }
    }
    return fail(404, 'not_found');
  }

  /** Ends m on day as the server does: revoked, no expiry any more. */
  end(m: Mandate, day: string) {
    m.status = 'REVOKED';
    m.ended_on = day;
    m.expires_on = null;
  }
}

/** "DE89 •••• 3000", as the server masks an IBAN. */
export function mask(iban: string): string {
  return `${iban.slice(0, 4)} •••• ${iban.slice(-4)}`;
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
    kind: first.kind ?? 'fee',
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
