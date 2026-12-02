import { vi } from 'vitest';
import type { CoreSource, CutoffChange, FetchResult, InboxCandidate, InboxProposal, InboxSource } from '@/types';
import { ACTION_REVERSE, RIGHT_BOOK, RIGHT_READ } from '@/types';
import { permissionsOf } from '@/lib/rights';
import type { Call, FakeServer } from './fake-server';

type Answer = { status: number; body?: unknown };

/** A connected source as GET /api/inbox/sources shows it, made up. */
export function source(extra: Partial<InboxSource> = {}): InboxSource {
  return {
    module: 'spenden',
    cutoff_on: '2026-01-01',
    connected_at: '2026-11-20T10:00:00Z',
    cursor: 3,
    head: 3,
    last_ok_at: '2026-11-24T08:00:00Z',
    last_error: null,
    failures: 0,
    failing_since: null,
    notified_at: null,
    reset_at: null,
    counts: { NEW: 2, BOOKED: 1 },
    conflicts: 0,
    cutoff_fixed: false,
    disconnected_at: null,
    name: { de: 'Spenden', en: 'Donations' },
    kinds: [{ kind: 'donations.free', name: { de: 'Geldspenden', en: 'Donations' }, personal: true }],
    reachable: true,
    ...extra,
  };
}

/** A source the core offers, made up. */
export function available(extra: Partial<CoreSource> = {}): CoreSource {
  return {
    module: 'beitraege',
    name: { de: 'Beiträge', en: 'Fees' },
    reachable: true,
    kinds: [{ kind: 'fees.collection', name: { de: 'Beitragseinzug', en: 'Fee collection' }, personal: true }],
    ...extra,
  };
}

/** A proposal with its suggestion, made up, no person named. */
export function proposal(n: number, extra: Partial<InboxProposal> = {}, p: Partial<InboxProposal['proposal']> = {}): InboxProposal {
  return {
    n,
    source: 'spenden',
    id: `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`,
    rev: 1,
    kind: 'donations.free',
    date: '2026-11-20',
    direction: 'IN',
    amount_cents: 11118 + n,
    account_hint: 'BANK',
    area_hint: 'IDEELL',
    category_hint: 'fees',
    text: `Sammelbox ${n}`,
    count: 3,
    bank_ref: { line_key: `k-${n}` },
    reverses: null,
    doc_ref: `SP-${n}`,
    payload_sha256: String(n % 10).repeat(64),
    state: 'NEW',
    reason: null,
    entry_id: null,
    decided_at: null,
    conflict_sha256: null,
    conflict_payload: null,
    conflict_at: null,
    conflict_decided_at: null,
    fetched_at: '2026-11-24T08:00:00Z',
    retain_until: '2036-12-31',
    reopen: null,
    unlink: null,
    unlink_next: null,
    ...extra,
    proposal: {
      account_id: 'acc-bank',
      kind: 'IN',
      booked_on: '2026-11-20',
      closed_year: false,
      future: false,
      text: `Sammelbox ${n}`,
      lines: [{ area: 'IDEELL', category_id: 'cat-fee', cost_center_id: null, amount_cents: 11118 + n }],
      line_key_entry: null,
      duplicates: [],
      reverse: null,
      locked: null,
      ...p,
    },
  };
}

/**
 * The routes /api/inbox* in memory beside the FakeServer, with the rights
 * the server checks: reading finanzen.lesen, deciding finanzen.lesen and
 * finanzen.buchen, nothing for a sub cash box alone.
 */
export class InboxFake {
  sources: InboxSource[] = [];
  available: CoreSource[] = [available()];
  cutoffDefault: string | null = '2025-01-01';
  items: InboxProposal[] = [];
  /** What the next fetch answers; default one line per source. */
  results: FetchResult[] | null = null;
  /** The entry a booking creates gets this number. */
  docNo = 'K1-2026-0007';
  /** What a change of the cutoff answers, with preview and without. */
  cutoffChange: Omit<CutoffChange, 'cutoff_on'> = { ignored: 0, reopened: 0, superseded: 0 };
  /** What GET /api/inbox/{n}/candidates finds, filtered by from, to, q and limit (F8-iii-b). */
  candidates: InboxCandidate[] = [];
  /** Entries linked with a proposal already: a match answers entry_linked. */
  linked = new Set<string>();
  /** While set, every call of the inbox waits for it. */
  hold: Promise<void> | null = null;
  calls: Call[] = [];
  private failures: { method: string; path: RegExp; answer: Answer }[] = [];

  constructor(readonly server: FakeServer) {
    const inner = globalThis.fetch;
    vi.stubGlobal('fetch', (input: string, init?: RequestInit) => (input.startsWith('/api/inbox') ? this.fetch(input, init) : inner(input, init)));
  }

  failNext(method: string, path: RegExp, status: number, code?: string, extra: Record<string, unknown> = {}) {
    this.failures.push({ method, path, answer: { status, body: code ? { error: code, ...extra } : undefined } });
  }

  callsTo(method: string, path: string | RegExp): Call[] {
    return this.calls.filter((c) => c.method === method && (typeof path === 'string' ? c.path === path : path.test(c.path)));
  }

  private async fetch(input: string, init?: RequestInit): Promise<Response> {
    const method = init?.method ?? 'GET';
    const body = typeof init?.body === 'string' ? JSON.parse(init.body) : undefined;
    this.calls.push({ method, path: input, body });
    if (this.hold) await this.hold;
    const i = this.failures.findIndex((f) => f.method === method && f.path.test(input));
    const answer = i >= 0 ? this.failures.splice(i, 1)[0]!.answer : this.answer(method, input, body);
    return new Response(answer.body === undefined ? '' : JSON.stringify(answer.body), {
      status: answer.status,
      headers: answer.body === undefined ? {} : { 'Content-Type': 'application/json' },
    });
  }

  private answer(method: string, input: string, body: any): Answer {
    const url = new URL(input, 'https://finanzen.example');
    const seg = url.pathname.split('/');
    const no = (status: number, code: string): Answer => ({ status, body: { error: code } });
    const rights = this.server.rights;
    if (!rights.includes(RIGHT_READ)) return no(403, 'forbidden');
    if (method !== 'GET' && !rights.includes(RIGHT_BOOK)) return no(403, 'forbidden');
    const route = `${method} ${url.pathname}`;
    if (route === 'GET /api/inbox/sources') return { status: 200, body: { sources: this.sources, available: this.available, cutoff_default: this.cutoffDefault } };
    if (route === 'GET /api/inbox/summary') {
      return {
        status: 200,
        body: { open: this.items.filter((it) => it.state === 'NEW').length, conflicts: this.items.filter((it) => it.conflict_at !== null && it.conflict_decided_at === null).length },
      };
    }
    if (route === 'POST /api/inbox/sources') {
      const gone = this.sources.find((x) => x.module === body.module && x.disconnected_at);
      if (gone) {
        // Connected again: the rows disconnecting ignored are open again.
        Object.assign(gone, { disconnected_at: null, cutoff_on: body.cutoff_on, cursor: 0 });
        for (const it of this.items) if (it.source === gone.module && it.state === 'IGNORED' && it.reason === 'disconnected') Object.assign(it, { state: 'NEW', reason: null });
        return { status: 201, body: gone };
      }
      const a = this.available.find((x) => x.module === body.module);
      if (!a) return no(404, 'unknown_source');
      this.available = this.available.filter((x) => x !== a);
      const s = source({ module: a.module, name: a.name, kinds: a.kinds, reachable: a.reachable, cutoff_on: body.cutoff_on, last_ok_at: null, counts: {} });
      this.sources.push(s);
      return { status: 201, body: s };
    }
    if (route === 'POST /api/inbox/fetch') {
      const results = this.results ?? this.sources.filter((s) => !body.module || s.module === body.module).map((s) => ({ module: s.module, stored: 0, ignored: 0, superseded: 0, conflicts: 0, more: false }));
      return { status: 200, body: { results } };
    }
    const disconnect = /^POST \/api\/inbox\/sources\/([a-z0-9-]+)\/disconnect$/.exec(route);
    if (disconnect) {
      const src = this.sources.find((x) => x.module === disconnect[1]);
      if (!src) return no(404, 'not_found');
      if (src.disconnected_at) return no(409, 'source_disconnected');
      if (src.cutoff_fixed) return no(409, 'source_booked');
      const open = src.counts?.NEW ?? 0;
      if (body.open !== open) return { status: 409, body: { error: 'source_changed', open } };
      src.disconnected_at = '2026-11-25T10:00:00Z';
      src.counts = { ...src.counts, NEW: 0, IGNORED: (src.counts?.IGNORED ?? 0) + open };
      for (const it of this.items) if (it.source === src.module && it.state === 'NEW') Object.assign(it, { state: 'IGNORED', reason: 'disconnected' });
      return { status: 200, body: { ignored: open } };
    }
    const cutoff = /^POST \/api\/inbox\/sources\/([a-z0-9-]+)\/cutoff$/.exec(route);
    if (cutoff) {
      const src = this.sources.find((x) => x.module === cutoff[1]);
      if (!src) return no(404, 'not_found');
      if (src.disconnected_at) return no(409, 'source_disconnected');
      if (src.cutoff_fixed) return no(409, 'source_booked');
      if (!/^\d{4}-\d{2}-\d{2}$/.test(body.cutoff_on ?? '')) return no(400, 'invalid_cutoff');
      if (!body.preview) src.cutoff_on = body.cutoff_on;
      return { status: 200, body: { cutoff_on: body.cutoff_on, ...this.cutoffChange } };
    }
    if (route === 'GET /api/inbox') {
      const q = url.searchParams;
      const after = Number(q.get('after') ?? 0);
      const limit = Number(q.get('limit') ?? 50);
      const list = this.items.filter(
        (it) =>
          it.n > after &&
          (!q.get('source') || it.source === q.get('source')) &&
          (!q.get('state') || it.state === q.get('state')) &&
          (!q.get('year') || it.date.startsWith(q.get('year')!)) &&
          (q.get('conflict') !== 'true' || (it.conflict_at !== null && it.conflict_decided_at === null)),
      );
      const entries = list.slice(0, limit).map(({ proposal: _, ...it }) => it);
      return { status: 200, body: { entries, more: list.length > limit } };
    }
    const n = Number(seg[3]);
    const it = this.items.find((x) => x.n === n);
    if (!it) return no(404, 'not_found');
    if (method === 'GET' && seg.length === 4) return { status: 200, body: this.withReverse(it) };
    if (method === 'GET' && seg[4] === 'candidates') {
      const q = url.searchParams;
      const limit = Number(q.get('limit') ?? 20);
      const text = (q.get('q') ?? '').toLowerCase();
      if (!Number.isInteger(limit) || limit < 1 || limit > 50) return no(400, 'invalid');
      const list =
        it.state !== 'NEW'
          ? []
          : this.candidates.filter(
              (c) =>
                !this.linked.has(c.id) &&
                c.booked_on >= (q.get('from') ?? '') &&
                c.booked_on <= (q.get('to') ?? '9999') &&
                (!text || c.text.toLowerCase().includes(text) || c.doc_no.toLowerCase().includes(text)),
            );
      return { status: 200, body: { entries: list.slice(0, limit), more: list.length > limit } };
    }
    if (seg[4] === 'match') {
      if (body.payload_sha256 !== it.payload_sha256) return no(409, 'payload_mismatch');
      if (it.state !== 'NEW') return no(409, 'inbox_decided');
      if (this.linked.has(body.entry_id)) return no(409, 'entry_linked');
      const r = this.withReverse(it).proposal.reverse;
      if (r && r.reversed_by_id === null) return { status: 409, body: { error: 'reverse_first', entry_id: r.entry_id } };
      if (it.reverses && body.entry_id !== r?.reversed_by_id) return no(409, 'entry_mismatch');
      Object.assign(it, { state: 'MATCHED', entry_id: body.entry_id, decided_at: '2026-11-25T10:00:00Z', unlink: 'ok' });
      it.proposal.locked = 'decided';
      this.linked.add(body.entry_id);
      return { status: 200, body: { item: it, entry: null } };
    }
    if (seg[4] === 'book' || seg[4] === 'ignore') {
      if (body.payload_sha256 !== it.payload_sha256) return no(409, 'payload_mismatch');
      if (it.state !== 'NEW') return no(409, 'inbox_decided');
      if (seg[4] === 'book') {
        if (it.proposal.duplicates.length > 0 && !body.confirm_duplicate) return { status: 409, body: { error: 'possible_duplicate', duplicates: it.proposal.duplicates } };
        it.state = 'BOOKED';
        it.entry_id = 'e-booked';
        return { status: 201, body: { item: it, entry: { id: 'e-booked', doc_no: this.docNo } } };
      }
      it.state = 'IGNORED';
      it.reason = body.reason;
      return { status: 200, body: { item: it, entry: null } };
    }
    if (seg[4] === 'reopen') {
      if (it.state !== 'IGNORED') return no(409, 'not_ignored');
      if (it.reason === 'before_cutoff') return { status: 409, body: { error: 'not_ignored', why: 'before_cutoff' } };
      if (it.reopen !== 'ok') return { status: 409, body: { error: 'not_reopenable', why: it.reopen } };
      if (it.reason === 'conflict') {
        it.conflict_decided_at = null;
        it.proposal.locked = 'conflict';
      } else it.proposal.locked = null;
      Object.assign(it, { state: 'NEW', reason: null, decided_at: null, reopen: null });
      return { status: 200, body: { item: it, entry: null } };
    }
    if (seg[4] === 'unlink') {
      if (it.state !== 'MATCHED') return no(409, 'not_matched');
      if (it.unlink !== 'ok') return { status: 409, body: { error: 'not_unlinkable', why: it.unlink } };
      if (it.entry_id) this.linked.delete(it.entry_id);
      Object.assign(it, { state: 'NEW', entry_id: null, decided_at: null, unlink: null });
      it.proposal.locked = null;
      return { status: 200, body: { item: it, entry: null } };
    }
    if (seg[4] === 'conflict') {
      if (body.conflict_sha256 !== it.conflict_sha256) return no(409, 'conflict_mismatch');
      it.conflict_decided_at = '2026-11-25T10:00:00Z';
      if (body.decision === 'ignore') {
        it.state = 'IGNORED';
        it.reason = 'conflict';
      }
      return { status: 200, body: { item: it, entry: null } };
    }
    return no(404, 'not_found');
  }

  /**
   * it with the entry to reverse as the server sees it now: its reversal, or an approval of it still pending;
   * the id of that approval only for one who may decide it, as GET /api/inbox/{n}.
   */
  private withReverse(it: InboxProposal): InboxProposal {
    const r = it.proposal.reverse;
    if (!r) return it;
    const e = this.server.entries.find((x) => x.id === r.entry_id);
    const approval = this.server.approvals.find((a) => a.state === 'PENDING' && a.object_id === r.entry_id);
    const pending = e ? approval !== undefined : r.approval_pending;
    const id = e ? (approval?.id ?? null) : r.approval_id;
    const decide = permissionsOf(this.server.rights).mayDecide(ACTION_REVERSE);
    it.proposal.reverse = { ...r, reversed_by_id: e ? e.reversed_by_id : r.reversed_by_id, approval_id: decide ? id : null, approval_pending: pending };
    return it;
  }
}
