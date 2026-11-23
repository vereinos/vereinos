import { vi } from 'vitest';
import type { FeeRate, FeeType, Member, MemberReduction, OpenItem, Payer, Preview, Reduction } from '@/types';
import { RIGHT_MANAGE, RIGHT_READ } from '@/types';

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
  /** The previews in order; the last one repeats. */
  previews: Preview[] = [];
  previewCount = 0;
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

  private async fetch(input: string, init?: RequestInit): Promise<Response> {
    const method = init?.method ?? 'GET';
    const body = typeof init?.body === 'string' ? JSON.parse(init.body) : undefined;
    this.calls.push({ method, path: input, body });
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
    if (route === 'GET /api/me') return this.rights.includes(RIGHT_READ) ? ok({ rights: this.rights, coreUrl: this.coreUrl }) : ok({ error: 'forbidden' }, 403);
    if (route === 'GET /api/fee-types') {
      return ok(
        this.feeTypes.map((f) => ({ ...f, current_rate: this.rates.filter((r) => r.fee_type_id === f.id).sort((a, b) => b.valid_from.localeCompare(a.valid_from))[0] ?? null })),
      );
    }
    if (route === 'GET /api/members') return ok(this.members);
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
