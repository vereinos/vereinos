import { vi } from 'vitest';
import type { Address, Donation, Donor, Exemption, ExemptionStatus, ImportPreview, Member, Settings } from '@/types';
import { RIGHT_CONFIRM, RIGHT_MANAGE, RIGHT_READ, RIGHT_SETUP } from '@/types';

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
  /** Roles of the club for notify_role. */
  roles = ['vorstand', 'kasse'];
  /** The answers of POST /api/imports/preview in order; the last one repeats. */
  previews: ImportPreview[] = [];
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
      ...d,
    };
    this.donations.push(donation);
    this.count();
    return donation;
  }

  private count() {
    for (const d of this.donors) d.donation_count = this.donations.filter((x) => x.donor_id === d.id && x.cancels_id === null).length;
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
    const url = new URL(input, 'https://spenden.example');
    const path = url.pathname;
    const ok = (b: unknown, status = 200): Answer => ({ status, body: b });
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const route = `${method} ${path}`;
    const has = (r: string) => this.rights.includes(RIGHT_READ) && this.rights.includes(r);
    if (!this.rights.includes(RIGHT_READ)) return no(403, 'forbidden');
    const seg = path.split('/').map(decodeURIComponent);

    if (route === 'GET /api/me') return ok({ rights: this.rights, coreUrl: this.coreUrl, today: this.today });
    if (route === 'GET /api/settings') return ok(structuredClone(this.settings));
    if (route === 'PUT /api/settings') {
      if (!has(RIGHT_SETUP)) return no(403, 'forbidden');
      if (body.notify_role !== null && !this.roles.includes(body.notify_role)) return no(422, 'unknown_role');
      this.settings = { ...this.settings, ...body, notify_role: body.notify_role ?? 'vorstand', updated_at: '2026-11-24T10:00:00Z' };
      return ok(structuredClone(this.settings));
    }
    if (route === 'POST /api/settings/backup-confirmed') {
      if (!has(RIGHT_SETUP)) return no(403, 'forbidden');
      if (body?.confirm !== true) return no(400, 'unconfirmed');
      this.settings.backup_confirmed_at = '2026-11-24T10:00:00Z';
      return ok(structuredClone(this.settings));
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
      const donor = this.donors.find((d) => d.id === body.donor_id);
      if (!donor) return no(404, 'not_found');
      if (donor.blocked) return no(409, 'donor_blocked');
      if (typeof body.consideration !== 'boolean') return no(400, 'question_unanswered');
      if (donor.kind === 'member' && typeof body.member_obligation !== 'boolean') return no(400, 'question_unanswered');
      if (donor.kind === 'external' && 'member_obligation' in body) return no(400, 'invalid');
      const notice = body.consideration ? 'sponsoring' : body.member_obligation ? 'member_obligation' : null;
      const d = this.addDonation({
        ...body,
        id: newId('don'),
        member_obligation: body.member_obligation ?? null,
        receiptable: notice === null,
        notice,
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
      const c = this.addDonation({ ...d, id: newId('don'), amount_cents: -d.amount_cents, cancels_id: d.id, cancel_reason: body.reason, cancelled: false, receiptable: false, notice: null });
      return ok(c, 201);
    }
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
