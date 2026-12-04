import { vi } from 'vitest';
import type { ImportAccount, ImportItem, ImportMapping, ImportRow, ImportRowError, ImportTarget } from '@/types';
import { RIGHT_BOOK, RIGHT_READ } from '@/types';
import type { Call, FakeServer } from './fake-server';

type Answer = { status: number; body?: unknown; headers?: Record<string, string> };

const fold = (s: string) => s.trim().toLowerCase();

/** Cells of a line of a CSV with sep, quotes as Excel writes them. */
function cells(line: string, sep: string): string[] {
  const out: string[] = [];
  let cur = '';
  let quoted = false;
  for (let i = 0; i < line.length; i++) {
    const c = line[i]!;
    if (quoted) {
      if (c === '"' && line[i + 1] === '"') {
        cur += '"';
        i++;
      } else if (c === '"') quoted = false;
      else cur += c;
    } else if (c === '"') quoted = true;
    else if (c === sep) {
      out.push(cur);
      cur = '';
    } else cur += c;
  }
  out.push(cur);
  return out;
}

/** An amount as importcsv.ParseAmount reads it: cents, or the code of what is wrong ('' is 0). */
function amount(s: string, dec: string): { cents: number; code?: string } {
  const v = s.trim();
  if (v === '') return { cents: 0 };
  const group = dec === ',' ? '.' : ',';
  const plain = v.split(group).join('').replace(dec, '.');
  const m = /^(-?)(\d+)(?:\.(\d{1,2}))?$/.exec(plain);
  if (!m) return { cents: 0, code: 'invalid_amount' };
  const cents = Number(m[2]) * 100 + Number((m[3] ?? '').padEnd(2, '0'));
  return { cents: m[1] ? -cents : cents };
}

function day(s: string, year: number): { day?: string; code?: string } {
  const v = s.trim();
  if (v === '') return { code: 'date_missing' };
  const m = /^(\d{1,2})\.(\d{1,2})\.(\d{4})$/.exec(v);
  if (!m) return { code: 'invalid_date' };
  if (Number(m[3]) !== year) return { code: 'wrong_year' };
  return { day: `${m[3]}-${m[2]!.padStart(2, '0')}-${m[1]!.padStart(2, '0')}` };
}

/**
 * The routes of the import (F1c) in memory beside the FakeServer, as
 * importcsv and store map a UTF-8 file: header and columns, values,
 * targets by lines, patterns and categories, the errors of the sample
 * files, pairs of transfers, balances and the digest. Rights as the
 * server: finanzen.lesen and finanzen.buchen, never a sub cash box.
 */
export class ImportFake {
  imports: ImportRow[] = [];
  calls: Call[] = [];
  /** Every answer 200 of a preview, in order. */
  previews: any[] = [];
  private failures: { method: string; path: RegExp; answer: Answer }[] = [];
  private gates: Promise<void>[] = [];

  constructor(readonly server: FakeServer) {
    const inner = globalThis.fetch;
    vi.stubGlobal('fetch', (input: string, init?: RequestInit) => (/^\/api\/years\/\d+\/imports/.test(input) ? this.fetch(input, init) : inner(input, init)));
  }

  /** The file_sha256 of the fake: a made-up hash of the base64, enough to tell files apart. */
  static shaOf(base64: string): string {
    return Array.from(base64).reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 7).toString(16).padStart(64, '0');
  }

  failNext(method: string, path: RegExp, status: number, body?: Record<string, unknown>, headers?: Record<string, string>) {
    this.failures.push({ method, path, answer: { status, body, headers } });
  }

  /** The next call waits until the returned function is called. */
  holdNext(): () => void {
    let release = () => {};
    this.gates.push(new Promise<void>((r) => (release = r)));
    return release;
  }

  callsTo(method: string, path: string | RegExp): Call[] {
    return this.calls.filter((c) => c.method === method && (typeof path === 'string' ? c.path === path : path.test(c.path)));
  }

  private async fetch(input: string, init?: RequestInit): Promise<Response> {
    const method = init?.method ?? 'GET';
    const body = typeof init?.body === 'string' ? JSON.parse(init.body) : undefined;
    this.calls.push({ method, path: input, body });
    const gate = this.gates.shift();
    if (gate) await gate;
    const i = this.failures.findIndex((f) => f.method === method && f.path.test(input));
    const answer = i >= 0 ? this.failures.splice(i, 1)[0]!.answer : this.answer(method, input, body);
    return new Response(answer.body === undefined ? '' : JSON.stringify(answer.body), {
      status: answer.status,
      headers: { ...(answer.body === undefined ? {} : { 'Content-Type': 'application/json' }), ...answer.headers },
    });
  }

  private answer(method: string, input: string, body: any): Answer {
    const no = (status: number, code: string, extra: object = {}): Answer => ({ status, body: { error: code, ...extra } });
    const rights = this.server.rights;
    if (!rights.includes(RIGHT_READ)) return no(403, 'forbidden');
    const [, , , y, , what] = input.split('?')[0]!.split('/');
    const year = Number(y);
    if (method === 'GET') return { status: 200, body: { imports: this.imports.filter((r) => r.year === year) } };
    if (!rights.includes(RIGHT_BOOK)) return no(403, 'forbidden');
    const st = this.server.years.find((x) => x.year === year)?.state;
    if (st !== 'OPEN') return no(409, st ? 'year_closed' : 'year_not_open');
    const r = this.map(year, body);
    if ('status' in r) return r as Answer;
    if (what === 'preview') {
      this.previews.push(r);
      return { status: 200, body: r };
    }
    if (body.digest !== r.digest) return no(409, 'preview_stale');
    if (r.already_imported) return no(409, 'already_imported', r.already_imported);
    if (r.errors.length > 0) return { status: 422, body: { error: 'import_invalid', errors: r.errors, error_count: r.error_count } };
    if (r.accounts.some((a) => a.difference_cents !== 0)) return { status: 422, body: { error: 'end_balance_mismatch', accounts: r.accounts } };
    const transfers = r.items.filter((it) => it.kind === 'TRANSFER_OUT').length;
    this.imports.push({
      id: `import-${this.imports.length + 1}`,
      year,
      file_sha256: r.file_sha256,
      row_count: r.items.length + r.skipped.length,
      entry_count: r.items.length,
      skipped_count: r.skipped.length,
      created_at: '2026-11-25T10:00:00Z',
    });
    return { status: 201, body: { import_id: `import-${this.imports.length}`, entries: r.items.length, transfers, skipped: r.skipped.length } };
  }

  private map(year: number, body: { file: string; mapping: ImportMapping; end_balances?: Record<string, number> }) {
    const m = body.mapping;
    const bytes = Uint8Array.from(atob(body.file), (c) => c.charCodeAt(0));
    const text = new TextDecoder().decode(bytes);
    if (text.trim() === '') return { status: 422, body: { error: 'invalid_file', code: 'file_empty' } };
    const lines = text.split(/\r?\n/);
    const head = lines[m.header_line - 1] ?? '';
    const sep = head.includes(';') ? ';' : ',';
    const header = cells(head, sep);
    const idx: Partial<Record<string, number>> = {};
    for (const [field, name] of Object.entries(m.columns)) {
      if (!name) continue;
      const at = header.findIndex((h) => fold(h) === fold(name));
      if (at < 0) return { status: 422, body: { error: 'invalid_file', code: 'column_missing', field, columns: header } };
      idx[field] = at;
    }
    const accounts = new Map(Object.entries(m.accounts ?? {}).map(([k, v]) => [fold(k), v]));
    const cats = new Map(Object.entries(m.categories ?? {}).map(([k, v]) => [fold(k), v]));
    const byLine = new Map<number, ImportTarget>();
    for (const g of m.lines ?? []) for (const l of g.lines) byLine.set(l, g.target);
    const items: ImportItem[] = [];
    const skipped: { line: number; reason: string }[] = [];
    const errors: ImportRowError[] = [];
    const accountValues = new Map<string, number>();
    const categoryValues = new Map<string, number>();
    const transfers: ImportItem[] = [];
    lines.slice(m.header_line).forEach((raw, i) => {
      const line = m.header_line + 1 + i;
      const row = cells(raw, sep);
      const cell = (f: string) => (idx[f] === undefined ? '' : (row[idx[f]!] ?? ''));
      if (!Object.keys(idx).some((f) => cell(f).trim() !== '')) return;
      const acc = cell('account').trim();
      if (acc) accountValues.set(acc, (accountValues.get(acc) ?? 0) + 1);
      const cat = cell('category').trim();
      if (cat) categoryValues.set(cat, (categoryValues.get(cat) ?? 0) + 1);
      let target: ImportTarget | undefined = byLine.get(line);
      let rule: ImportItem['rule'] = 'lines';
      let patternIndex: number | undefined;
      if (!target) {
        const pi = (m.patterns ?? []).findIndex((p) => fold(cell('text')).includes(fold(p.contains)));
        if (pi >= 0) [target, rule, patternIndex] = [m.patterns![pi]!.target, 'pattern', pi];
        else if (m.columns.category && cats.has(fold(cat))) [target, rule] = [cats.get(fold(cat)), 'category'];
      }
      if (target && 'skip' in target) return void skipped.push({ line, reason: 'skip' });
      const errs: ImportRowError[] = [];
      const fail = (field: string, code: string) => errs.push({ line, field, code });
      let cents = 0;
      if (m.columns.amount) {
        const a = amount(cell('amount'), m.decimal);
        if (a.code) fail('amount', a.code);
        cents = a.cents;
      } else {
        const inc = amount(cell('income'), m.decimal);
        const exp = amount(cell('expense'), m.decimal);
        if (inc.code) fail('income', inc.code);
        if (exp.code) fail('expense', exp.code);
        if (errs.length === 0 && inc.cents !== 0 && exp.cents !== 0) fail('amount', 'both_amounts');
        else if (errs.length === 0) cents = inc.cents !== 0 ? inc.cents : -exp.cents;
      }
      if (errs.length === 0 && cents === 0) return void skipped.push({ line, reason: 'no_amount' });
      const d = day(cell('date'), year);
      if (d.code === 'date_missing') return void errors.push({ line, field: 'date', code: 'date_missing' });
      if (d.code) errs.unshift({ line, field: 'date', code: d.code });
      const txt = cell('text').trim();
      if (txt.startsWith('=')) fail('text', 'formula');
      else if (txt === '') fail('text', 'text_missing');
      let account = m.account_id ?? '';
      if (m.columns.account) {
        account = accounts.get(fold(acc)) ?? '';
        if (!account) fail('account', 'unknown_account');
      }
      if (!target) fail('target', 'unmapped');
      if (errs.length > 0) return void errors.push(...errs);
      const doc = cell('doc_no').trim();
      const it: ImportItem = {
        line,
        booked_on: d.day!,
        kind: cents < 0 ? 'OUT' : 'IN',
        account_id: account,
        amount_cents: Math.abs(cents),
        text: doc ? `${txt} (Beleg alt ${doc})` : txt,
        rule,
        ...(patternIndex !== undefined ? { pattern_index: patternIndex } : {}),
      };
      const tg = target!;
      if ('transfer' in tg) {
        it.kind = cents < 0 ? 'TRANSFER_OUT' : 'TRANSFER_IN';
        if (tg.transfer.counter_account_id) it.counter_account_id = tg.transfer.counter_account_id;
        return void transfers.push(it);
      }
      if ('category_id' in tg) {
        const c = this.server.categories.find((x) => x.id === tg.category_id);
        if (!c) return void errors.push({ line, field: 'target', code: 'unknown_category' });
        if ((c.direction === 'IN' && cents < 0) || (c.direction === 'OUT' && cents > 0)) return void errors.push({ line, field: 'category', code: 'category_direction' });
        Object.assign(it, { category_id: tg.category_id, area: tg.area, ...(tg.cost_center_id ? { cost_center_id: tg.cost_center_id } : {}) });
      }
      items.push(it);
    });
    // Pairs by day and amount, an expense with an income on another account; alone only with a counter account.
    const used = new Set<ImportItem>();
    for (const o of transfers.filter((x) => x.kind === 'TRANSFER_OUT')) {
      const p = transfers.find((x) => !used.has(x) && x.kind === 'TRANSFER_IN' && x.booked_on === o.booked_on && x.amount_cents === o.amount_cents && x.account_id !== o.account_id);
      if (!p) continue;
      used.add(o).add(p);
      items.push({ ...o, counter_account_id: p.account_id, pair_line: p.line }, { ...p, counter_account_id: o.account_id, pair_line: o.line, text: o.text });
    }
    for (const x of transfers.filter((x) => !used.has(x))) {
      if (x.counter_account_id) items.push(x);
      else errors.push({ line: x.line, field: 'target', code: 'transfer_unpaired' });
    }
    items.sort((a, b) => a.line - b.line);
    const stated = body.end_balances ?? {};
    const ids = [...new Set([...items.map((x) => x.account_id), ...Object.keys(stated)])];
    const required = new Set(items.map((x) => x.account_id));
    const accountRows: ImportAccount[] = ids.map((id) => {
      const a = this.server.accounts.find((x) => x.id === id);
      const mine = items.filter((x) => x.account_id === id);
      const inC = mine.filter((x) => x.kind === 'IN' || x.kind === 'TRANSFER_IN').reduce((s, x) => s + x.amount_cents, 0);
      const outC = mine.filter((x) => x.kind === 'OUT' || x.kind === 'TRANSFER_OUT').reduce((s, x) => s + x.amount_cents, 0);
      const after = (a?.opening_cents ?? 0) + inC - outC;
      const st = stated[id] ?? null;
      return {
        account_id: id,
        code: a?.code ?? id,
        required: required.has(id),
        opening_cents: a?.opening_cents ?? null,
        existing_count: 0,
        existing_cents: 0,
        import_in_cents: inC,
        import_out_cents: outC,
        balance_after_cents: after,
        stated_cents: st,
        difference_cents: st === null ? null : st - after,
      };
    });
    for (const r of accountRows) {
      if (r.opening_cents === null && r.required) errors.push({ line: 0, field: 'opening', code: 'opening_missing', account_id: r.account_id });
      if (r.required && r.stated_cents === null) errors.push({ line: 0, field: 'end_balance', code: 'end_balance_missing', account_id: r.account_id });
    }
    errors.sort((a, b) => a.line - b.line);
    const sha = ImportFake.shaOf(body.file);
    const digest = JSON.stringify({ file: sha, mapping: m, stated, year });
    const already = this.imports.find((r) => r.year === year && r.file_sha256 === sha);
    const ready = errors.length === 0 && !already && items.length > 0 && accountRows.every((r) => !r.difference_cents);
    const values = (v: Map<string, number>) => [...v].map(([value, count]) => ({ value, count })).sort((a, b) => (a.value < b.value ? -1 : 1));
    return {
      digest,
      file_sha256: sha,
      columns: header,
      values: { accounts: values(accountValues), categories: values(categoryValues) },
      items,
      skipped,
      errors: errors.slice(0, 200),
      error_count: errors.length,
      accounts: accountRows,
      already_imported: already ? { import_id: already.id, created_at: already.created_at } : null,
      ready,
      notice: 'r16',
    };
  }
}
