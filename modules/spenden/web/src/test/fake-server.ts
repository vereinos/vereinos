import { vi } from 'vitest';
import type { Address, Donation, Donor, Exemption, InKind, ExemptionStatus, ImportPreview, MailCounts, Member, NumberList, Receipt, RunNote, Settings, SetupInfo, SetupState, SimpleProof } from '@/types';
import { RIGHT_CONFIRM, RIGHT_MANAGE, RIGHT_READ, RIGHT_SETUP } from '@/types';
import type { MyData } from '@/lib/mine';

/** A request the app sent. */
export interface Call {
  method: string;
  path: string;
  body: unknown;
}

type Answer = { status: number; body?: unknown; html?: string; headers?: Record<string, string> };

/** Made-up members, as in the test core: no real names. */
export const MEMBERS: Member[] = [
  { member: 'm-anna', given_name: 'Anna', family_name: 'Ahorn', member_number: '1' },
  { member: 'm-bernd', given_name: 'Bernd', family_name: 'Birke', member_number: '2' },
  { member: 'm-clara', given_name: 'Clara', family_name: 'Ceder', member_number: null },
];

/**
 * The first rule a gift in kind breaks, in the order of the server
 * (README "Sachspende", store.validateInKind): [status, code, field].
 */
function inKindProblem(k: any, value: number): [number, string, string] | null {
  if (typeof k !== 'object' || k === null) return [400, 'invalid', 'in_kind'];
  const text = (v: unknown, max: number) => typeof v === 'string' && v.trim().length >= 1 && [...v.trim()].length <= max;
  if (!text(k.description, 300)) return [400, 'invalid', 'in_kind.description'];
  if (!text(k.age, 50)) return [400, 'invalid', 'in_kind.age'];
  if (!text(k.condition, 100)) return [400, 'invalid', 'in_kind.condition'];
  if (typeof k.business_assets !== 'boolean') return [400, 'question_unanswered', 'in_kind.business_assets'];
  if (typeof k.held_under_year !== 'boolean') return [400, 'question_unanswered', 'in_kind.held_under_year'];
  const price = k.purchase_price_cents;
  if (price != null && (!Number.isInteger(price) || price < 1 || price > 999_999_999)) return [400, 'invalid', 'in_kind.purchase_price_cents'];
  if (k.held_under_year && price == null) return [400, 'invalid', 'in_kind.purchase_price_cents'];
  if (!['INVOICE', 'COMPARISON', 'APPRAISAL', 'OTHER'].includes(k.valuation_basis)) return [400, 'invalid', 'in_kind.valuation_basis'];
  if ((k.valuation_note != null && !text(k.valuation_note, 200)) || (k.valuation_basis === 'OTHER' && k.valuation_note == null)) {
    return [400, 'invalid', 'in_kind.valuation_note'];
  }
  if (typeof k.valuation_present !== 'boolean') return [400, 'question_unanswered', 'in_kind.valuation_present'];
  if (k.not_service !== true) return [400, 'invalid', 'in_kind.not_service'];
  if (k.held_under_year && value > price) return [400, 'value_above_cost', 'amount_cents'];
  return null;
}

let ids = 0;
const newId = (prefix: string) => `${prefix}-${++ids}`;

export const EMPTY_SETTINGS: Settings = {
  club_name: null,
  club_address: null,
  tax_office: null,
  tax_number: null,
  signer_name: null,
  notify_role: 'vorstand',
  fee_clause: null,
  member_mail: false,
  backup_confirmed_at: null,
  updated_at: null,
  key_state: 'ok',
  restore_pending: false,
  restored_at: null,
  next_numbers: {},
};

/**
 * The module in memory, behind a stubbed fetch: the routes of /api the
 * pages use, with the rights the server checks. failNext makes the next
 * matching request answer an error.
 */
export class FakeServer {
  rights: string[] = [RIGHT_READ, RIGHT_MANAGE, RIGHT_CONFIRM, RIGHT_SETUP];
  coreUrl = 'https://verein.example';
  today = '2026-11-24';
  settings: Settings = structuredClone(EMPTY_SETTINGS);
  exemptions: Exemption[] = [];
  status: ExemptionStatus = { state: 'missing', valid_until: null, warn_from: null, basis_id: null };
  members: Member[] = structuredClone(MEMBERS);
  donors: Donor[] = [];
  /** The full addresses of externals, only the server knows them. */
  addresses = new Map<string, Address | null>();
  donations: Donation[] = [];
  /** Receipts as the server keeps them (without page and recipient). */
  receipts: Receipt[] = [];
  /** The IDs of receipts printed at least once. */
  printed = new Set<string>();
  /** Members (pseudonyms) whose address the core knows (K-A). */
  coreAddresses = new Set<string>();
  /** Roles of the club for notify_role. */
  roles = ['vorstand', 'kasse'];
  /** The answers of POST /api/imports/preview in order; the last one repeats. */
  previews: ImportPreview[] = [];
  /** Simplified proofs as the server keeps them (without page). */
  proofs: SimpleProof[] = [];
  /** How many receipts one call of a run issues at most (the server: 500). */
  runBatch = 500;
  /** Set: the next call of a run stops after its part with this code. */
  stopNext: string | null = null;
  /** The list of numbers to answer; null derives it from the receipts. */
  numberList: NumberList | null = null;
  /** The state of the setup wizard; its steps come from the data, as on the server. */
  setupState: SetupState = 'open';
  /** While set, every call waits for it: to see the page while a call runs. */
  hold: Promise<void> | null = null;
  private gates: { method: string; path: RegExp; open: Promise<void> }[] = [];
  /** "Meine Spenden" of the session: null when it belongs to no member who is a donor (self false). */
  mine: MyData | null = null;
  /** The name of the club at the core, GET /api/settings/core-club. */
  coreClub: string | null = null;
  /** GET /api/settings/mail. */
  mailCounts: MailCounts = { pending: 0, queued: 0, skipped: 0, failed: 0 };
  calls: Call[] = [];
  private failures: { method: string; path: RegExp; answer: Answer }[] = [];

  constructor() {
    vi.stubGlobal('fetch', (input: string, init?: RequestInit) => this.fetch(input, init));
  }

  failNext(method: string, path: RegExp, status: number, code?: string, extra: Record<string, unknown> = {}) {
    this.failures.push({ method, path, answer: { status, body: code ? { error: code, ...extra } : undefined } });
  }

  /** Holds every call that matches until the returned release: to answer one call after another. */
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

  /** Adds a donor; for an external with its address. */
  addDonor(d: Partial<Donor> & { id: string; kind: Donor['kind'] }, address: Address | null = null): Donor {
    const donor: Donor = { member: null, name: null, address: null, blocked: false, created_at: '2026-11-01T09:00:00Z', donation_count: 0, ...d };
    if (donor.kind === 'external') {
      this.addresses.set(donor.id, address);
      donor.address = address ? { street: null, postcode: address.postcode, city: address.city } : null;
    }
    this.donors.push(donor);
    return donor;
  }

  /** Adds a donation as the server would store it. */
  addDonation(d: Partial<Donation> & { id: string; donor_id: string }): Donation {
    const donation: Donation = {
      kind: 'MONEY',
      received_on: '2026-03-01',
      amount_cents: 5000,
      method: 'TRANSFER',
      earmark: null,
      consideration: false,
      member_obligation: null,
      cancels_id: null,
      cancel_reason: null,
      cancelled: false,
      receiptable: true,
      notice: null,
      source: 'MANUAL',
      import_id: null,
      created_at: '2026-03-01T10:00:00Z',
      retain_until: '2036-12-31',
      in_kind: null,
      covered: null,
      ...d,
    };
    this.donations.push(donation);
    this.count();
    return donation;
  }

  /** GET /api/setup as the server computes it. */
  setupInfo(): SetupInfo {
    const s = this.settings;
    return {
      state: this.setupState,
      steps: {
        club: !!(s.club_name && s.club_address && s.tax_office && s.tax_number),
        fee: s.fee_clause !== null,
        backup: s.backup_confirmed_at !== null,
        exemption: this.status.state !== 'missing' && this.status.state !== 'expired',
      },
    };
  }

  private count() {
    for (const d of this.donors) d.donation_count = this.donations.filter((x) => x.donor_id === d.id && x.cancels_id === null).length;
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
    if (answer.html !== undefined) {
      return new Response(answer.html, { status: answer.status, headers: { 'Content-Type': 'text/html; charset=utf-8', ...answer.headers } });
    }
    return new Response(answer.body === undefined ? '' : JSON.stringify(answer.body), {
      status: answer.status,
      headers: answer.body === undefined ? {} : { 'Content-Type': 'application/json' },
    });
  }

  private answer(method: string, input: string, body: any): Answer {
    const url = new URL(input, 'https://spenden.example');
    const path = url.pathname;
    const ok = (b: unknown, status = 200): Answer => ({ status, body: b });
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const at = (status: number, code: string, field: string): Answer => ({ status, body: { error: code, field } });
    const route = `${method} ${path}`;
    const has = (r: string) => this.rights.includes(RIGHT_READ) && this.rights.includes(r);
    const seg = path.split('/').map(decodeURIComponent);
    // A session alone, like the server: the member is found by the session.
    if (route === 'GET /api/me') return ok({ rights: this.rights, coreUrl: this.coreUrl, today: this.today, self: this.mine !== null });
    if (route === 'GET /api/my') return ok(structuredClone(this.mine ?? { donations: [], receipts: [] }));
    if (method === 'POST' && seg[2] === 'my' && seg[3] === 'receipts' && seg[5] === 'copy') {
      const r = this.mine?.receipts.find((x) => x.id === seg[4] && x.state === 'ISSUED');
      if (!r) return no(404, 'not_found');
      if (this.settings.key_state !== 'ok') return no(this.settings.key_state === 'key_changed' ? 409 : 503, this.settings.key_state);
      return { status: 200, html: `<p>Abschrift ${r.number}</p>` };
    }
    if (!this.rights.includes(RIGHT_READ)) return no(403, 'forbidden');

    if (route === 'GET /api/settings') return ok(structuredClone(this.settings));
    if (route === 'PUT /api/settings') {
      if (!has(RIGHT_SETUP)) return no(403, 'forbidden');
      if (body.notify_role !== null && !this.roles.includes(body.notify_role)) return no(422, 'unknown_role');
      this.settings = { ...this.settings, ...body, notify_role: body.notify_role ?? 'vorstand', updated_at: '2026-11-24T10:00:00Z' };
      return ok(structuredClone(this.settings));
    }
    if (route === 'GET /api/settings/core-club') return has(RIGHT_SETUP) ? ok({ name: this.coreClub }) : no(403, 'forbidden');
    if (route === 'GET /api/settings/mail') return has(RIGHT_SETUP) ? ok({ ...this.mailCounts }) : no(403, 'forbidden');
    if (route === 'POST /api/settings/backup-confirmed') {
      if (!has(RIGHT_SETUP)) return no(403, 'forbidden');
      if (body?.confirm !== true) return no(400, 'unconfirmed');
      this.settings.backup_confirmed_at = '2026-11-24T10:00:00Z';
      return ok(structuredClone(this.settings));
    }
    if (route === 'GET /api/setup') return has(RIGHT_SETUP) ? ok(this.setupInfo()) : no(403, 'forbidden');
    if (route === 'PUT /api/setup') {
      if (!has(RIGHT_SETUP)) return no(403, 'forbidden');
      if (!['later', 'dismissed', 'done'].includes(body?.state) || Object.keys(body).length !== 1) return no(400, 'invalid');
      this.setupState = body.state;
      return ok(this.setupInfo());
    }
    if (route === 'GET /api/exemptions') return ok(this.exemptions);
    if (route === 'GET /api/exemptions/status') return ok(this.status);
    if (route === 'POST /api/exemptions') {
      if (!has(RIGHT_SETUP)) return no(403, 'forbidden');
      if (body.issued_on > this.today || body.purposes.length < 1 || body.purposes.length > 20) return no(400, 'invalid');
      const e = { ...body, id: newId('ex'), created_at: '2026-11-24T10:00:00Z' };
      this.exemptions.unshift(e);
      this.status = { state: 'ok', valid_until: '2031-03-01', warn_from: '2030-09-01', basis_id: e.id };
      return ok(e, 201);
    }
    if (method === 'DELETE' && seg[2] === 'exemptions') {
      if (!has(RIGHT_SETUP)) return no(403, 'forbidden');
      this.exemptions = this.exemptions.filter((e) => e.id !== seg[3]);
      return { status: 204 };
    }
    if (route === 'GET /api/members') return has(RIGHT_MANAGE) ? ok(this.members) : no(403, 'forbidden');
    if (route === 'GET /api/donors') return ok(this.donors);
    if (method === 'GET' && seg[2] === 'donors' && seg.length === 4) {
      const d = this.donors.find((x) => x.id === seg[3]);
      return d ? ok(d) : no(404, 'not_found');
    }
    if (method === 'GET' && seg[2] === 'donors' && seg[4] === 'address') {
      if (!has(RIGHT_CONFIRM)) return no(403, 'forbidden');
      const d = this.donors.find((x) => x.id === seg[3]);
      if (!d) return no(404, 'not_found');
      if (d.kind === 'member') return no(409, 'is_member');
      return ok({ id: d.id, name: d.name, address: this.addresses.get(d.id) ?? null });
    }
    if (route === 'POST /api/donors') {
      if (!has(RIGHT_MANAGE)) return no(403, 'forbidden');
      if (body.member !== undefined) {
        if (!this.members.some((m) => m.member === body.member)) return no(422, 'unknown_member');
        const there = this.donors.find((d) => d.member === body.member);
        if (there) return there.blocked ? no(409, 'donor_blocked') : ok({ ...there, possible_duplicates: [] }, 200);
        return ok({ ...this.addDonor({ id: newId('donor'), kind: 'member', member: body.member }), possible_duplicates: [] }, 201);
      }
      if (this.settings.key_state !== 'ok') return no(this.settings.key_state === 'key_changed' ? 409 : 503, this.settings.key_state);
      const dups = this.donors
        .filter((d) => d.kind === 'external' && d.name === body.name && (d.address?.postcode ?? '') === (body.address?.postcode ?? ''))
        .map((d) => d.id);
      return ok({ ...this.addDonor({ id: newId('donor'), kind: 'external', name: body.name }, body.address), possible_duplicates: dups }, 201);
    }
    if (method === 'PUT' && seg[2] === 'donors') {
      if (!has(RIGHT_MANAGE)) return no(403, 'forbidden');
      const d = this.donors.find((x) => x.id === seg[3]);
      if (!d) return no(404, 'not_found');
      if (d.kind === 'member') return no(409, 'is_member');
      d.name = body.name;
      this.addresses.set(d.id, body.address);
      d.address = body.address ? { street: null, postcode: body.address.postcode, city: body.address.city } : null;
      return ok(d);
    }
    if (method === 'DELETE' && seg[2] === 'donors') {
      if (!has(RIGHT_MANAGE)) return no(403, 'forbidden');
      const d = this.donors.find((x) => x.id === seg[3]);
      if (!d) return no(404, 'not_found');
      if (d.donation_count > 0) return no(409, 'in_use');
      this.donors = this.donors.filter((x) => x.id !== d.id);
      return { status: 204 };
    }
    if (route === 'GET /api/donations') {
      const year = url.searchParams.get('year');
      const donor = url.searchParams.get('donor_id');
      return ok(
        this.donations
          .filter((d) => (!year || d.received_on.startsWith(year)) && (!donor || d.donor_id === donor))
          .sort((a, b) => a.received_on.localeCompare(b.received_on)),
      );
    }
    if (route === 'POST /api/donations') {
      if (!has(RIGHT_MANAGE)) return no(403, 'forbidden');
      if (body.kind !== undefined && body.kind !== 'MONEY' && body.kind !== 'IN_KIND') return at(400, 'invalid', 'kind');
      const inKind = body.kind === 'IN_KIND';
      if (!inKind && body.in_kind !== undefined) return at(400, 'invalid', 'in_kind');
      const donor = this.donors.find((d) => d.id === body.donor_id);
      if (!donor) return no(404, 'not_found');
      if (donor.blocked) return no(409, 'donor_blocked');
      if (typeof body.consideration !== 'boolean') return no(400, 'question_unanswered');
      if (donor.kind === 'member' && typeof body.member_obligation !== 'boolean') return no(400, 'question_unanswered');
      if (donor.kind === 'external' && 'member_obligation' in body) return no(400, 'invalid');
      let details: InKind | null = null;
      if (inKind) {
        if (body.method !== undefined && body.method !== 'OTHER') return at(400, 'invalid', 'method');
        const problem = inKindProblem(body.in_kind, body.amount_cents);
        if (problem) return at(problem[0], problem[1], problem[2]);
        if (this.settings.key_state !== 'ok') return no(this.settings.key_state === 'key_changed' ? 409 : 503, this.settings.key_state);
        const k = body.in_kind;
        details = { ...k, valuation_note: k.valuation_note ?? null, purchase_price_cents: k.purchase_price_cents ?? null };
      }
      const notice = body.consideration
        ? 'sponsoring'
        : body.member_obligation
          ? 'member_obligation'
          : details?.business_assets
            ? 'in_kind_business_assets'
            : details && !details.valuation_present
              ? 'in_kind_valuation_missing'
              : null;
      const { in_kind: _in, ...rest } = body;
      const d = this.addDonation({
        ...rest,
        id: newId('don'),
        kind: inKind ? 'IN_KIND' : 'MONEY',
        method: inKind ? 'OTHER' : body.method,
        member_obligation: body.member_obligation ?? null,
        receiptable: notice === null,
        notice,
        in_kind: details,
      });
      return ok(d, 201);
    }
    if (method === 'POST' && seg[2] === 'donations' && seg[4] === 'cancel') {
      if (!has(RIGHT_MANAGE)) return no(403, 'forbidden');
      const d = this.donations.find((x) => x.id === seg[3]);
      if (!d) return no(404, 'not_found');
      if (d.cancels_id) return no(409, 'is_cancellation');
      if (d.cancelled) return no(409, 'already_cancelled');
      d.cancelled = true;
      d.receiptable = false;
      const c = this.addDonation({ ...d, id: newId('don'), amount_cents: -d.amount_cents, cancels_id: d.id, cancel_reason: body.reason, cancelled: false, receiptable: false, notice: null, in_kind: null });
      return ok(c, 201);
    }
    if (path.startsWith('/api/receipts')) return this.receipt(method, path, url, body);
    if (path.startsWith('/api/simple-proofs')) return this.proof(method, path, url, body);
    if (route === 'POST /api/imports/preview') {
      if (!has(RIGHT_MANAGE)) return no(403, 'forbidden');
      const p = this.previews.shift() ?? this.lastPreview;
      if (!p) return no(422, 'invalid_file');
      this.lastPreview = p;
      return ok(p);
    }
    if (route === 'POST /api/imports') {
      if (!has(RIGHT_MANAGE)) return no(403, 'forbidden');
      return ok({ import_id: 'imp-1', donations: this.lastPreview?.rows ?? 0, donors_created: this.lastPreview?.new_externals ?? 0 }, 201);
    }
    return no(404, 'not_found');
  }

  private lastPreview: ImportPreview | undefined;

  /** Adds a receipt as the server would store it and marks its donations covered. */
  addReceipt(r: Partial<Receipt> & { id: string; number: string; donor_id: string }, donationIds: string[] = []): Receipt {
    const receipt: Receipt = {
      kind: 'SINGLE_MONEY',
      total_cents: 5000,
      issued_on: `${this.today.slice(0, 4)}-03-10`,
      state: 'ISSUED',
      address_source: 'DONOR',
      sha256_prefix: '1a2b3c4d5e6f',
      replaces_id: null,
      replaced_by: null,
      ...r,
    };
    this.receipts.push(receipt);
    this.items.set(receipt.id, donationIds);
    if (receipt.state === 'ISSUED') {
      for (const d of this.donations) if (donationIds.includes(d.id)) d.covered = { kind: 'receipt', id: receipt.id, number: receipt.number };
    }
    return receipt;
  }

  /** The donations of each receipt. */
  private items = new Map<string, string[]>();

  /** A new receipt with the next number of this year over donations. */
  private issue(donor: Donor, donations: Donation[], kind: Receipt['kind'], source: Receipt['address_source'], replaces?: Receipt): Receipt {
    const year = this.today.slice(0, 4);
    const seq = Math.max(this.settings.next_numbers[year] ?? 1, this.receipts.filter((r) => r.number.startsWith(year)).length + 1);
    this.settings.next_numbers = { ...this.settings.next_numbers, [year]: seq + 1 };
    const r = this.addReceipt(
      {
        id: newId('rec'),
        number: `${year}-${String(seq).padStart(4, '0')}`,
        donor_id: donor.id,
        kind,
        total_cents: donations.reduce((n, d) => n + d.amount_cents, 0),
        issued_on: this.today,
        address_source: source,
        replaces_id: replaces?.id ?? null,
      },
      donations.map((d) => d.id),
    );
    if (replaces) replaces.replaced_by = r.id;
    return r;
  }

  /** The code of the first lock a run, a receipt or a proof meets before its subject. */
  private lock(): Answer | null {
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    if (this.settings.restore_pending) return no(409, 'restore_unconfirmed');
    if (this.settings.key_state !== 'ok') return no(this.settings.key_state === 'key_changed' ? 409 : 503, this.settings.key_state);
    if (this.status.state === 'expired') return no(409, 'exemption_expired');
    return null;
  }

  /** The donors with open donations in year, by id, each with its donations and what stands in the way. */
  private runDonors(year: number) {
    const open = this.donations.filter((d) => d.kind === 'MONEY' && d.received_on.startsWith(String(year)) && d.receiptable && !d.covered && d.cancels_id === null);
    return [...new Set(open.map((d) => d.donor_id))].sort().map((id) => {
      const donor = this.donors.find((d) => d.id === id)!;
      const donations = open.filter((d) => d.donor_id === id);
      let state: 'blocked' | 'unknown' | 'missing' | Receipt['address_source'];
      let name = donor.name ?? '';
      if (donor.blocked) state = 'blocked';
      else if (donor.kind === 'external') state = this.addresses.get(id) ? 'DONOR' : 'missing';
      else {
        const m = this.members.find((x) => x.member === donor.member);
        if (!m) state = 'unknown';
        else {
          name = `${m.given_name} ${m.family_name}`;
          state = this.coreAddresses.has(m.member) ? 'CORE' : 'missing';
        }
      }
      return { donor, donations, state, name, kind: (donations.length === 1 ? 'SINGLE_MONEY' : 'COLLECTIVE') as Receipt['kind'] };
    });
  }

  private runPreview(body: any): Answer {
    const locked = this.lock();
    if (locked) return locked;
    const list = this.runDonors(body.year);
    const out = {
      year: body.year,
      donors: list.length,
      donations: list.reduce((n, d) => n + d.donations.length, 0),
      total_cents: list.reduce((n, d) => n + d.donations.reduce((m, x) => m + x.amount_cents, 0), 0),
      ready: [] as unknown[],
      missing: [] as unknown[],
      skipped: [] as RunNote[],
    };
    for (const d of list) {
      if (d.state === 'blocked') out.skipped.push({ donor_id: d.donor.id, code: 'donor_blocked' });
      else if (d.state === 'unknown') out.skipped.push({ donor_id: d.donor.id, code: 'unknown_member' });
      else if (d.state === 'missing') out.missing.push({ donor_id: d.donor.id, name: d.name });
      else out.ready.push({ donor_id: d.donor.id, kind: d.kind, address_source: d.state });
    }
    return { status: 200, body: out };
  }

  private run(body: any): Answer {
    if (body?.confirm !== true || body?.liability_ack !== true) return { status: 400, body: { error: 'unconfirmed' } };
    const manual = (body.manual ?? {}) as Record<string, Address>;
    for (const a of Object.values(manual)) if (!a.street || !a.postcode || !a.city) return { status: 400, body: { error: 'invalid' } };
    const locked = this.lock();
    if (locked) return locked;
    const list = this.runDonors(body.year);
    const out = { year: body.year, issued: [] as unknown[], skipped: [] as RunNote[], warnings: [] as RunNote[], remaining: 0, stopped: undefined as string | undefined };
    let examined = 0;
    for (const d of list) {
      if (out.issued.length >= this.runBatch) break;
      examined++;
      if (d.state === 'blocked') {
        out.skipped.push({ donor_id: d.donor.id, code: 'donor_blocked' });
        continue;
      }
      if (d.state === 'unknown') {
        out.skipped.push({ donor_id: d.donor.id, code: 'unknown_member' });
        continue;
      }
      if (d.state === 'missing' && (!manual[d.donor.id] || d.donor.kind === 'external')) {
        out.skipped.push({ donor_id: d.donor.id, code: 'address_missing' });
        continue;
      }
      if (manual[d.donor.id] && (d.state === 'CORE' || d.donor.kind === 'external')) out.warnings.push({ donor_id: d.donor.id, code: 'address_ignored' });
      const r = this.issue(d.donor, d.donations, d.kind, d.state === 'missing' ? 'MANUAL' : d.state);
      out.issued.push({ id: r.id, number: r.number, donor_id: r.donor_id, kind: r.kind });
    }
    out.remaining = list.length - examined;
    if (this.stopNext) {
      out.stopped = this.stopNext;
      this.stopNext = null;
    }
    return { status: 200, body: out };
  }

  /** The list of numbers of year: numberList if set, else the receipts of the year without gaps. */
  private numbers(year: number): NumberList {
    if (this.numberList) return structuredClone(this.numberList);
    const rows = this.receipts
      .filter((r) => r.number.startsWith(String(year)))
      .sort((a, b) => a.number.localeCompare(b.number))
      .map((r) => ({
        receipt: {
          number: r.number,
          issued_on: r.issued_on,
          kind: r.kind,
          state: r.state,
          total_cents: r.total_cents,
          replaces: this.receipts.find((x) => x.id === r.replaces_id)?.number ?? null,
          replaced_by: this.receipts.find((x) => x.id === r.replaced_by)?.number ?? null,
        },
      }));
    return { year, chain: { state: 'complete', broken_at: '', copies_checked: true }, rows };
  }

  /** Adds a simplified proof as the server would store it and marks its donation covered. */
  addProof(p: Partial<SimpleProof> & { id: string; donation_id: string }): SimpleProof {
    const d = this.donations.find((x) => x.id === p.donation_id)!;
    const proof: SimpleProof = { donor_id: d.donor_id, issued_on: this.today, sha256_prefix: 'abcdef123456', ...p };
    this.proofs.push(proof);
    d.covered = { kind: 'proof', id: proof.id };
    return proof;
  }

  private proof(method: string, path: string, url: URL, body: any): Answer {
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const seg = path.split('/').map(decodeURIComponent);
    if (method === 'GET' && path === '/api/simple-proofs') {
      const year = url.searchParams.get('year') ?? '';
      return { status: 200, body: this.proofs.filter((p) => p.issued_on.startsWith(year)) };
    }
    if (!this.rights.includes(RIGHT_CONFIRM)) return no(403, 'forbidden');
    if (method === 'POST' && seg[3] && seg[4] === 'print') {
      if (body?.confirm !== true) return no(400, 'unconfirmed');
      const p = this.proofs.find((x) => x.id === seg[3]);
      if (!p) return no(404, 'not_found');
      return { status: 200, html: `<p>Zweitschrift · Prüfwert ${p.sha256_prefix}</p>` };
    }
    const preview = path === '/api/simple-proofs/preview';
    if (method !== 'POST' || (!preview && path !== '/api/simple-proofs')) return no(404, 'not_found');
    if (!preview && body?.confirm !== true) return no(400, 'unconfirmed');
    const locked = this.lock();
    if (locked) return locked;
    const d = this.donations.find((x) => x.id === body.donation_id);
    if (!d) return no(404, 'not_found');
    if (this.donors.find((x) => x.id === d.donor_id)?.blocked) return no(409, 'donor_blocked');
    if (d.kind !== 'MONEY') return no(409, 'not_money');
    if (!['TRANSFER', 'DEBIT', 'BANK_DEPOSIT'].includes(d.method)) return no(409, 'method_not_allowed');
    if (d.amount_cents > 30000) return no(409, 'over_limit');
    if (!d.receiptable) return no(409, 'not_receiptable');
    if (d.covered) return no(409, d.covered.kind === 'receipt' ? 'donation_receipted' : 'already_proven');
    if (preview) return { status: 200, html: '<p>Vereinfachter Nachweis – Vorschau</p>' };
    const p = this.addProof({ id: newId('proof'), donation_id: d.id });
    return { status: 201, html: `<p>Vereinfachter Nachweis · Prüfwert ${p.sha256_prefix}</p>`, headers: { 'X-Proof-Id': p.id } };
  }

  private receipt(method: string, path: string, url: URL, body: any): Answer {
    const ok = (b: unknown, status = 200): Answer => ({ status, body: b });
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const confirm = this.rights.includes(RIGHT_CONFIRM);
    const seg = path.split('/').map(decodeURIComponent);
    if (method === 'GET' && path === '/api/receipts') {
      const year = url.searchParams.get('year');
      const donor = url.searchParams.get('donor_id');
      return ok(
        this.receipts
          .filter((r) => (!year || r.issued_on.startsWith(year)) && (!donor || r.donor_id === donor))
          .sort((a, b) => a.number.localeCompare(b.number)),
      );
    }
    if (method === 'GET' && path === '/api/receipts/numbers') return ok(this.numbers(Number(url.searchParams.get('year'))));
    if (method === 'GET' && path === '/api/receipts/numbers/print') {
      const list = this.numbers(Number(url.searchParams.get('year')));
      return { status: 200, html: `<p>Nummernliste ${list.year}: ${list.rows.length} Zeilen</p>` };
    }
    if (!confirm) return no(403, 'forbidden');
    if (method === 'POST' && path === '/api/receipts/runs/preview') return this.runPreview(body);
    if (method === 'POST' && path === '/api/receipts/runs') return this.run(body);
    if (method === 'POST' && path === '/api/receipts/restore-ack') {
      if (body?.confirm !== true) return no(400, 'unconfirmed');
      if (!this.settings.restore_pending) return no(409, 'restore_not_pending');
      if (body.restored_at !== this.settings.restored_at) return no(400, 'invalid');
      for (const [y, n] of Object.entries(body.next_numbers as Record<string, number>)) {
        if (n < (this.settings.next_numbers[y] ?? 1)) return no(400, 'invalid');
      }
      this.settings = { ...this.settings, restore_pending: false, restored_at: null, next_numbers: { ...this.settings.next_numbers, ...body.next_numbers } };
      return ok(structuredClone(this.settings));
    }
    if (method === 'POST' && path === '/api/receipts/print') {
      if (body?.confirm !== true) return no(400, 'unconfirmed');
      const ids = body.ids as string[];
      if (!Array.isArray(ids) || ids.length < 1 || ids.length > 50 || new Set(ids).size !== ids.length) return no(400, 'invalid');
      const list = ids.map((id) => this.receipts.find((r) => r.id === id));
      if (list.some((r) => !r)) return no(404, 'not_found');
      if (list.some((r) => r!.state === 'REVOKED')) return no(409, 'revoked');
      const html = list.map((r) => `<p>${this.printed.has(r!.id) ? 'Zweitschrift' : 'Original'} ${r!.number}</p>`).join('');
      for (const r of list) this.printed.add(r!.id);
      return { status: 200, html };
    }
    if (method === 'POST' && seg[2] === 'receipts' && seg[4] === 'revoke') {
      const r = this.receipts.find((x) => x.id === seg[3]);
      if (!r) return no(404, 'not_found');
      if (body?.confirm !== true) return no(400, 'unconfirmed');
      if (typeof body.reason !== 'string' || body.reason.trim().length < 1 || body.reason.length > 200) return no(400, 'invalid');
      if (this.settings.restore_pending) return no(409, 'restore_unconfirmed');
      if (r.state === 'REVOKED') return no(409, 'already_revoked');
      r.state = 'REVOKED';
      for (const d of this.donations) if (d.covered?.kind === 'receipt' && d.covered.id === r.id) d.covered = null;
      return ok({ receipt: r, hints: ['reclaim_original'] });
    }
    const collective = path.startsWith('/api/receipts/collective');
    const preview = path.endsWith('/preview');
    if (method !== 'POST' || ![`/api/receipts`, `/api/receipts/preview`, `/api/receipts/collective`, `/api/receipts/collective/preview`].includes(path)) {
      return no(404, 'not_found');
    }
    if (!preview && (body?.confirm !== true || body?.liability_ack !== true)) return no(400, 'unconfirmed');
    const locked = this.lock();
    if (locked) return locked;
    let donor: Donor | undefined;
    let donations: Donation[];
    if (collective) {
      if (body.kind !== undefined) return no(400, 'invalid');
      donor = this.donors.find((d) => d.id === body.donor_id);
      if (!donor) return no(404, 'not_found');
      donations = this.donations.filter((d) => d.kind === 'MONEY' && d.donor_id === donor!.id && d.received_on.startsWith(String(body.year)) && d.receiptable && !d.covered);
      if (donations.length === 0) return no(409, 'nothing_to_receipt');
    } else {
      const d = this.donations.find((x) => x.id === body.donation_id);
      if (!d) return no(404, 'not_found');
      donor = this.donors.find((x) => x.id === d.donor_id)!;
      if ((body.kind ?? 'SINGLE_MONEY') !== (d.kind === 'IN_KIND' ? 'SINGLE_IN_KIND' : 'SINGLE_MONEY')) return no(400, 'invalid');
      if (!d.receiptable) return no(409, 'not_receiptable');
      if (d.covered) return no(409, d.covered.kind === 'receipt' ? 'donation_receipted' : 'already_proven');
      donations = [d];
    }
    if (donor.blocked) return no(409, 'donor_blocked');
    let replaces: Receipt | undefined;
    if (body.replaces_id !== undefined) {
      replaces = this.receipts.find((r) => r.id === body.replaces_id);
      if (!replaces || replaces.state !== 'REVOKED' || replaces.donor_id !== donor.id) return no(409, 'replace_invalid');
      if (replaces.replaced_by) return no(409, 'already_replaced');
    }
    const hints: string[] = [];
    let source: Receipt['address_source'];
    if (donations.some((d) => d.covered?.kind === 'proof')) return no(409, 'already_proven');
    if (donor.kind === 'external') {
      if (body.recipient !== undefined) return no(400, 'invalid');
      if (!this.addresses.get(donor.id)) return no(409, 'address_missing');
      source = 'DONOR';
    } else if (this.coreAddresses.has(donor.member ?? '')) {
      source = 'CORE';
      if (body.recipient !== undefined) hints.push('address_ignored');
    } else {
      if (!body.recipient) return no(409, 'address_missing');
      source = 'MANUAL';
    }
    if (preview) return { status: 200, html: `<p>Vorschau – keine Zuwendungsbestätigung</p>` };
    const r = this.issue(donor, donations, collective ? 'COLLECTIVE' : donations[0]!.kind === 'IN_KIND' ? 'SINGLE_IN_KIND' : 'SINGLE_MONEY', source, replaces);
    this.printed.add(r.id);
    return {
      status: 201,
      html: `<p>Nr. ${r.number}</p>`,
      headers: { 'X-Receipt-Id': r.id, 'X-Receipt-Number': r.number, 'X-Address-Source': source, ...(hints.length ? { 'X-Receipt-Hints': hints.join(',') } : {}) },
    };
  }
}

/** A clean preview of two rows: a member and a new external, both without their own answers. */
export function preview(extra: Partial<ImportPreview> = {}): ImportPreview {
  return {
    digest: 'd1',
    rows: 2,
    members: 1,
    existing_externals: 0,
    new_externals: 1,
    unanswered: { consideration: 2, member_obligation: 1 },
    items: [
      { line: 2, donor_kind: 'member', donor_match: 'member', donor_id: null, received_on: '2025-03-01', amount_cents: 5000, method: 'TRANSFER' },
      { line: 3, donor_kind: 'external', donor_match: 'new', donor_id: null, received_on: '2025-04-01', amount_cents: 12345, method: 'CASH' },
    ],
    errors: [],
    error_count: 0,
    warnings: [{ line: 3, code: 'no_address' }],
    ...extra,
  };
}
