import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import helpDe from '../../../docs/hilfe/de/finanzen-eingangskorb.md?raw';
import helpDecideDe from '../../../docs/hilfe/de/finanzen-eingangskorb-entscheiden.md?raw';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { bookBlock, conflictDiff, filterOf, filterParams, INBOX_ERROR_CODES, inboxErrorKey, listQuery, resultText, sourceProblem } from './lib/inbox';
import { resetWizardDismissed } from './lib/inbox-hint';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type Rendered, type, until } from './test/helpers';
import { available, InboxFake, proposal, source } from './test/inbox-fake';
import { choose, status } from './test/setup-ui';
import { IGNORE_REASONS, RIGHT_BOOK, RIGHT_READ, RIGHT_SUB_CASH, SOURCE_ERRORS } from './types';

const t = createI18n('de').t;

let server: FakeServer;
let inbox: InboxFake;
beforeEach(() => {
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_BOOK];
  inbox = new InboxFake(server);
  resetWizardDismissed();
});
afterEach(() => resetWizardDismissed());

async function open(path = '/inbox'): Promise<Rendered> {
  const app = await renderApp({ path });
  await until(() => !!app.container.querySelector('h1') && !app.text().includes(t('state.loading')));
  return app;
}

const navItems = (root: HTMLElement) => [...root.querySelectorAll('vos-nav a')].map((a) => a.textContent);
const card = (root: ParentNode, module: string) => root.querySelector<HTMLElement>(`[data-inbox-source="${module}"]`)!;
const rows = (root: ParentNode) => [...root.querySelectorAll('[data-inbox-list] li')].map((li) => plain(li.textContent ?? ''));
/** Every button and link that writes something in the inbox. */
const DECIDING = [t('inbox.connect'), t('inbox.fetchAll'), t('inbox.sources.fetch'), t('inbox.book.submit'), t('inbox.ignore.open'), t('inbox.conflict.keep'), t('inbox.conflict.ignore')];

describe('pure rules', () => {
  it('reads the filters from the address and writes only what differs from "open"', () => {
    expect(filterOf(new URLSearchParams(''))).toEqual({ source: '', state: 'NEW', year: null, conflict: false });
    const f = filterOf(new URLSearchParams('source=spenden&state=IGNORED&year=2026&conflict=true'));
    expect(f).toEqual({ source: 'spenden', state: 'IGNORED', year: 2026, conflict: true });
    expect(filterParams(f)).toEqual({ source: 'spenden', state: 'IGNORED', year: '2026', conflict: 'true' });
    expect(filterOf(new URLSearchParams('source=Bad!&state=weird&year=x&conflict=1'))).toEqual({ source: '', state: 'NEW', year: null, conflict: false });
    expect(listQuery({ source: '', state: 'all', year: null, conflict: false }, 12)).toBe('limit=50&after=12');
    expect(listQuery(f)).toBe('limit=50&source=spenden&state=IGNORED&year=2026&conflict=true');
  });

  it('names every disturbance by its cause; storage and a core away are no fault of the source', () => {
    const cases: [Partial<Parameters<typeof source>[0]>, string | null, string?][] = [
      [{}, null],
      [{ last_error: 'invalid', failures: 2, failing_since: '2026-11-24T08:00:00Z' }, 'inbox.source.error.invalid', 'error'],
      [{ last_error: 'unavailable', failures: 1, failing_since: '2026-11-24T08:00:00Z' }, 'inbox.source.error.unavailable', 'error'],
      [{ last_error: 'missing', failures: 1, failing_since: '2026-11-24T08:00:00Z' }, 'inbox.source.error.missing', 'error'],
      [{ last_error: 'storage', failures: 3, failing_since: '2026-11-24T08:00:00Z' }, 'inbox.source.error.storage', 'neutral'],
      [{ reachable: false }, 'inbox.source.unreachable', 'error'],
      [{ reachable: false, name: null, kinds: null }, 'inbox.source.notListed', 'error'],
      [{ reachable: null, name: null, kinds: null }, 'inbox.source.coreDown', 'neutral'],
    ];
    for (const [extra, key, tone] of cases) {
      const p = sourceProblem(source(extra));
      expect(p?.key ?? null).toBe(key);
      if (tone) expect(p?.tone).toBe(tone);
    }
  });

  it('gives every code of a fetch its text, and storage is never "invalid data"', () => {
    for (const code of SOURCE_ERRORS) {
      const { key } = resultText({ module: 'spenden', stored: 0, ignored: 0, superseded: 0, conflicts: 0, more: code === 'storage', error: code });
      expect(key).toBe(`inbox.fetch.error.${code}`);
      expect(t(key, { name: 'Spenden' })).not.toBe(key);
    }
    const storage = t(resultText({ module: 'm', stored: 0, ignored: 0, superseded: 0, conflicts: 0, more: true, error: 'storage' }).key, { name: 'Spenden' });
    expect(storage).toContain('konnte gerade nicht speichern');
    expect(storage).not.toMatch(/ungültig/);
    expect(t('inbox.source.error.storage')).not.toMatch(/ungültig/);
    expect(resultText({ module: 'm', stored: 2, ignored: 1, superseded: 0, conflicts: 0, more: false }).key).toBe('inbox.fetch.result');
    expect(resultText({ module: 'm', stored: 0, ignored: 0, superseded: 0, conflicts: 0, more: false }).key).toBe('inbox.fetch.nothing');
  });

  it('has a text for every code of the page, in German and English', () => {
    const en = createI18n('en').t;
    for (const code of INBOX_ERROR_CODES) {
      const key = inboxErrorKey(new ApiError(409, code));
      expect(key).toBe(`inbox.error.${code}`);
      expect(t(key)).not.toBe(key);
      expect(en(key)).not.toBe(key);
    }
    expect(inboxErrorKey(new ApiError(403, 'forbidden'))).toBe('inbox.error.forbidden');
    // The other codes of booking keep the texts of the booking form.
    expect(inboxErrorKey(new ApiError(409, 'year_closed'))).toBe('error.code.year_closed');
    expect(inboxErrorKey(new ApiError(422, 'category_direction'))).toBe('error.code.category_direction');
  });

  it('compares only the fields of a conflict that differ', () => {
    const p = proposal(1, { conflict_payload: { id: 'x', rev: 1, kind: 'donations.free', date: '2026-11-21', direction: 'IN', amount_cents: 11119, account_hint: 'BANK', area_hint: 'IDEELL', category_hint: 'fees', text: 'Sammelbox 1', count: 3, bank_ref: { line_key: 'k-1' }, doc_ref: 'SP-1' } });
    expect(conflictDiff(p).map((d) => [d.field, d.stored, d.delivered])).toEqual([['date', '2026-11-20', '2026-11-21']]);
  });

  it('knows why a proposal cannot be booked', () => {
    expect(bookBlock(proposal(1))).toBeNull();
    expect(bookBlock(proposal(1, {}, { locked: 'decided' }))).toEqual({ kind: 'locked', reason: 'decided' });
    expect(bookBlock(proposal(1, {}, { reverse: { entry_id: 'e1', reversed_by_id: null, approval_id: null } }))).toEqual({ kind: 'reverse', entryId: 'e1' });
    expect(bookBlock(proposal(1, {}, { line_key_entry: { id: 'e2', doc_no: 'K1-2026-0001', account_id: 'acc-bank', booked_on: '2026-11-19' } }))).toEqual({ kind: 'lineKey', entryId: 'e2' });
    expect(bookBlock(proposal(1, { reverses: '00000000-0000-4000-8000-000000000009' }))).toEqual({ kind: 'reversal' });
  });
});

describe('rights', () => {
  it('the menu shows the inbox only with finanzen.lesen, after the overview', async () => {
    const app = await open('/');
    expect(navItems(app.container)).toEqual(['Kassenbuch', 'Buchen', 'Übersicht', 'Eingangskorb']);
    const active = await open('/inbox/3');
    expect(active.container.querySelector('vos-nav a[aria-current="page"]')?.textContent).toBe('Eingangskorb');
  });

  it('a sub cash box alone has no entry, and /inbox says why without asking the server', async () => {
    server.rights = [RIGHT_SUB_CASH];
    server.subCash = ['acc-cash'];
    const app = await renderApp({ path: '/inbox' });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(navItems(app.container)).not.toContain('Eingangskorb');
    expect(app.text()).toContain(t('subCash.noAccess'));
    expect(inbox.calls).toEqual([]);
  });

  it('finanzen.lesen alone reads everything and finds no button that decides', async () => {
    server.rights = [RIGHT_READ];
    inbox.sources = [source({ conflicts: 1 })];
    inbox.items = [
      proposal(1),
      proposal(2, { conflict_sha256: 'c'.repeat(64), conflict_at: '2026-11-24T08:00:00Z', conflict_payload: { ...proposal(2), amount_cents: 1 } }, { locked: 'conflict' }),
    ];
    const app = await open();
    await until(() => rows(app.container).length === 2);
    expect(app.text()).toContain(t('inbox.readOnly'));
    for (const name of DECIDING) expect(controls(app.container)).not.toContain(name);
    for (const n of [1, 2]) {
      const entry = await open(`/inbox/${n}`);
      await until(() => entry.text().includes(t('inbox.entry.data')));
      expect(entry.text()).toContain(`Sammelbox ${n}`);
      for (const name of DECIDING) expect(controls(entry.container)).not.toContain(name);
      expect(entry.container.querySelector('form')).toBeNull();
    }
    expect(inbox.calls.filter((c) => c.method !== 'GET')).toEqual([]);
  });
});

describe('without a source', () => {
  it('opens the wizard: "Später" keeps the hint, "Jetzt nicht" makes it a line with a button', async () => {
    const app = await open();
    expect(app.container.querySelector('[data-setup-wizard]')).not.toBeNull();
    expect(controls(app.container)).toEqual(expect.arrayContaining([t('inbox.wizard.later'), t('inbox.wizard.notNow')]));
    await click(button(app.container, t('inbox.wizard.later')));
    expect(app.container.querySelector('[data-setup-wizard]')).toBeNull();
    expect(app.container.querySelector('[data-inbox-hint="card"]')?.textContent).toContain(t('inbox.empty.title'));

    await click(button(app.container, t('inbox.connect')));
    await click(button(app.container, t('inbox.wizard.notNow')));
    expect(app.container.querySelector('[data-inbox-hint="card"]')).toBeNull();
    expect(app.container.querySelector('[data-inbox-hint="line"]')?.textContent).toContain(t('inbox.empty.line'));
    // "Jetzt nicht" holds on the next visit, without the wizard.
    const again = await open();
    expect(again.container.querySelector('[data-setup-wizard]')).toBeNull();
    expect(again.container.querySelector('[data-inbox-hint="line"]')).not.toBeNull();
    expect(inbox.calls.filter((c) => c.method !== 'GET')).toEqual([]);
  });

  it('connects with the cutoff of the server and offers "Jetzt abholen"', async () => {
    inbox.available = [available(), available({ module: 'spenden', name: { de: 'Spenden', en: 'Donations' }, reachable: false })];
    const app = await open();
    // Not reachable: still offered, with a hint.
    expect(app.text()).toContain(t('inbox.wizard.source.unreachable'));
    await click(button(app.container, t('action.next')));
    expect(app.text()).toContain(t('inbox.wizard.source.need'));
    await choose(app.container, t('inbox.wizard.source.legend'), 'Beiträge');
    await click(button(app.container, t('action.next')));
    expect(field(app.container, t('inbox.wizard.cutoff.label')).value).toBe('2025-01-01');
    await type(field(app.container, t('inbox.wizard.cutoff.label')), '2026-01-01');
    await click(button(app.container, t('action.next')));
    expect(app.text()).toContain('01.01.2026');
    await click(button(app.container, t('inbox.wizard.connect')));
    await until(() => app.text().includes(t('inbox.wizard.done', { name: 'Beiträge' })));
    expect(inbox.callsTo('POST', '/api/inbox/sources').map((c) => c.body)).toEqual([{ module: 'beitraege', cutoff_on: '2026-01-01' }]);
    await click(button(app.container, t('inbox.wizard.fetchNow')));
    await until(() => inbox.callsTo('POST', '/api/inbox/fetch').length === 1);
    expect(inbox.callsTo('POST', '/api/inbox/fetch')[0]!.body).toEqual({ module: 'beitraege' });
    await until(() => app.text().includes(t('inbox.fetch.nothing', { name: 'Beiträge' })));
  });

  it.each(['invalid_cutoff', 'no_open_year', 'already_connected', 'too_many_sources', 'unknown_source', 'core_unavailable', 'invalid', 'restore_unconfirmed'])(
    'connecting shows the text of %s and keeps the wizard',
    async (code) => {
      inbox.failNext('POST', /^\/api\/inbox\/sources$/, code === 'core_unavailable' ? 503 : 409, code);
      const app = await open();
      await click(button(app.container, t('action.next')));
      await click(button(app.container, t('action.next')));
      await click(button(app.container, t('inbox.wizard.connect')));
      await until(() => app.text().includes(t(`inbox.error.${code}`)));
      expect(app.container.querySelector('[data-setup-wizard]')).not.toBeNull();
    },
  );

  it('says why there is nothing to connect, and to a reader who connects', async () => {
    inbox.available = [];
    const app = await open();
    expect(app.text()).toContain(t('inbox.empty.noneAvailable'));
    server.rights = [RIGHT_READ];
    inbox.available = [available()];
    const reader = await open();
    expect(reader.text()).toContain(t('inbox.empty.readOnly'));
    expect(reader.container.querySelector('[data-setup-wizard]')).toBeNull();
  });
});

describe('sources', () => {
  it('shows state, open suggestions, conflicts and every disturbance by cause', async () => {
    inbox.available = [];
    inbox.sources = [
      source({ counts: { NEW: 7 }, conflicts: 2 }),
      source({ module: 'beitraege', name: { de: 'Beiträge', en: 'Fees' }, last_error: 'unavailable', failures: 4, failing_since: '2026-11-22T08:00:00Z', last_ok_at: null }),
      source({ module: 'ehrenamt', name: { de: 'Ehrenamt', en: 'Volunteering' }, last_error: 'storage', failures: 1, failing_since: '2026-11-24T08:00:00Z' }),
      source({ module: 'alt', name: null, kinds: null, reachable: false }),
    ];
    const app = await open();
    const spenden = card(app.container, 'spenden');
    expect(spenden.querySelector('[data-inbox-open]')?.textContent).toBe('7');
    expect(spenden.textContent).toContain('01.01.2026');
    expect(spenden.textContent).not.toContain(t('inbox.source.error.unavailable'));
    const fees = card(app.container, 'beitraege');
    expect(fees.textContent).toContain(t('inbox.source.error.unavailable'));
    expect(fees.textContent).toContain('(4 Versuche)');
    expect(fees.textContent).toContain(t('inbox.sources.never'));
    const storage = card(app.container, 'ehrenamt').textContent ?? '';
    expect(storage).toContain(t('inbox.source.error.storage'));
    expect(storage).toContain('(1 Versuch)');
    expect(storage).not.toContain('ungültig');
    expect(card(app.container, 'alt').textContent).toContain(t('inbox.source.notListed'));
    expect(card(app.container, 'alt').querySelector('h3')?.textContent).toBe('alt');
    inbox.sources = [source({ reachable: null, name: null, kinds: null })];
    const down = await open();
    expect(card(down.container, 'spenden').textContent).toContain(t('inbox.source.coreDown'));
  });

  it('"Jetzt abholen" and "Alle abholen" are off while a fetch runs, then show each result and load anew', async () => {
    inbox.sources = [source(), source({ module: 'beitraege', name: { de: 'Beiträge', en: 'Fees' } })];
    const app = await open();
    const sourcesBefore = inbox.callsTo('GET', '/api/inbox/sources').length;
    const listBefore = inbox.callsTo('GET', /^\/api\/inbox\?/).length;
    let release!: () => void;
    inbox.hold = new Promise((r) => (release = r));
    inbox.results = [
      { module: 'spenden', stored: 3, ignored: 1, superseded: 0, conflicts: 0, more: true },
      { module: 'beitraege', stored: 0, ignored: 0, superseded: 0, conflicts: 0, more: true, error: 'storage' },
    ];
    await click(button(app.container, t('inbox.fetchAll')));
    expect(status(app.container)).toContain(t('inbox.fetch.running'));
    expect((button(app.container, t('inbox.fetchAll')) as HTMLButtonElement).disabled).toBe(true);
    for (const b of app.container.querySelectorAll<HTMLButtonElement>('[data-inbox-source] button')) expect(b.disabled).toBe(true);
    inbox.hold = null;
    release();
    await until(() => app.text().includes(t('inbox.fetch.title')));
    const text = plain(app.text());
    expect(text).toContain(t('inbox.fetch.result', { name: 'Spenden', stored: 3, ignored: 1, superseded: 0, conflicts: 0 }));
    expect(text).toContain(t('inbox.fetch.more'));
    expect(text).toContain(t('inbox.fetch.error.storage', { name: 'Beiträge' }));
    expect(inbox.callsTo('POST', '/api/inbox/fetch')[0]!.body).toEqual({});
    await until(() => inbox.callsTo('GET', '/api/inbox/sources').length > sourcesBefore && inbox.callsTo('GET', /^\/api\/inbox\?/).length > listBefore);
    await click(button(app.container, t('inbox.fetch.again')));
    await until(() => inbox.callsTo('POST', '/api/inbox/fetch').length === 2);
    inbox.results = null;
    await click(button(card(app.container, 'beitraege'), t('inbox.sources.fetchLabel', { name: 'Beiträge' })));
    await until(() => inbox.callsTo('POST', '/api/inbox/fetch').length === 3);
    expect(inbox.callsTo('POST', '/api/inbox/fetch')[2]!.body).toEqual({ module: 'beitraege' });
  });

  it.each([
    ['fetch_running', 409],
    ['restore_unconfirmed', 409],
    ['core_unavailable', 503],
  ])('a fetch refused with %s says why', async (code, statusCode) => {
    inbox.sources = [source()];
    inbox.failNext('POST', /^\/api\/inbox\/fetch$/, statusCode, code);
    const app = await open();
    await click(button(app.container, t('inbox.fetchAll')));
    await until(() => app.text().includes(t(`inbox.error.${code}`)));
    expect((button(app.container, t('inbox.fetchAll')) as HTMLButtonElement).disabled).toBe(false);
  });
});

describe('list', () => {
  beforeEach(() => {
    inbox.sources = [source(), source({ module: 'beitraege', name: { de: 'Beiträge', en: 'Fees' } })];
    inbox.available = [];
  });

  it('filters by source, state, year and open conflict; the filters stand in the address', async () => {
    inbox.items = [
      proposal(1),
      proposal(2, { source: 'beitraege', text: 'Einzug' }),
      proposal(3, { state: 'IGNORED', reason: 'before_cutoff', date: '2024-01-15' }),
      proposal(4, { conflict_sha256: 'c'.repeat(64), conflict_at: '2026-11-24T08:00:00Z', conflict_payload: {} }),
    ];
    const app = await open();
    await until(() => rows(app.container).length === 3);
    expect(rows(app.container)[0]).toContain('+ 111,19 €');
    expect(rows(app.container)[1]).toContain('Beiträge');
    expect(rows(app.container)[2]).toContain(t('inbox.list.conflictMark'));
    await type(field(app.container, t('inbox.list.source')) as unknown as HTMLSelectElement, 'beitraege');
    await until(() => rows(app.container).length === 1);
    expect(app.path()).toBe('/inbox?source=beitraege');
    await type(field(app.container, t('inbox.list.source')) as unknown as HTMLSelectElement, '');
    await type(field(app.container, t('inbox.list.state')) as unknown as HTMLSelectElement, 'IGNORED');
    await until(() => rows(app.container).length === 1 && rows(app.container)[0]!.includes(t('inbox.reason.before_cutoff')));
    await type(field(app.container, t('inbox.list.year')) as unknown as HTMLSelectElement, '2026');
    await until(() => app.text().includes(t('inbox.empty.noMatch')));
    expect(app.path()).toBe('/inbox?state=IGNORED&year=2026');
    await click(button(app.container, t('inbox.empty.reset')));
    await until(() => rows(app.container).length === 3);
    await click(app.container.querySelector('input[type="checkbox"]'));
    await until(() => rows(app.container).length === 1);
    expect(app.path()).toBe('/inbox?conflict=true');
    // Reloading keeps them.
    const again = await open('/inbox?state=IGNORED&source=spenden');
    await until(() => rows(again.container).length === 1);
    expect((field(again.container, t('inbox.list.state')) as unknown as HTMLSelectElement).value).toBe('IGNORED');
    expect(inbox.calls.at(-1)!.path).toContain('source=spenden&state=IGNORED');
  });

  it('"Mehr laden" appends the next page after the last number', async () => {
    inbox.items = Array.from({ length: 55 }, (_, i) => proposal(i + 1));
    const app = await open();
    await until(() => rows(app.container).length === 50);
    await click(button(app.container, t('inbox.list.more')));
    await until(() => rows(app.container).length === 55);
    expect(inbox.callsTo('GET', /^\/api\/inbox\?/).at(-1)!.path).toContain('after=50');
    expect(queryButton(app.container, t('inbox.list.more'))).toBeUndefined();
  });

  it('says when nothing is open', async () => {
    const app = await open();
    await until(() => app.text().includes(t('inbox.empty.nothingOpen')));
    expect(app.text()).toContain(t('inbox.empty.nothingOpenText'));
  });
});

describe('a proposal', () => {
  beforeEach(() => {
    inbox.sources = [source()];
  });

  async function openEntry(n: number) {
    const app = await open(`/inbox/${n}`);
    await until(() => app.text().includes(t('inbox.entry.data')) || app.text().includes(t('inbox.entry.notFound')));
    return app;
  }

  it('shows the entry with only the line_key of the bank and the suggestion filled in', async () => {
    inbox.items = [proposal(5, { bank_ref: { line_key: 'k-5', end_to_end_id: 'E2E-SECRET' } as never })];
    const app = await openEntry(5);
    expect(app.text()).toContain('Geldspenden');
    expect(app.text()).toContain('k-5');
    expect(app.text()).not.toContain('E2E-SECRET');
    expect((field(app.container, t('inbox.book.account')) as unknown as HTMLSelectElement).value).toBe('acc-bank');
    expect(field(app.container, t('inbox.book.day')).value).toBe('2026-11-20');
    expect(field(app.container, t('inbox.book.text')).value).toBe('Sammelbox 5');
    expect((field(app.container, t('inbox.book.category')) as unknown as HTMLSelectElement).value).toBe('cat-fee');
  });

  it('an unknown number says "nicht gefunden"', async () => {
    const app = await openEntry(99);
    expect(app.text()).toContain(t('inbox.entry.notFound'));
    const bad = await openEntry(0);
    expect(bad.text()).toContain(t('inbox.entry.notFound'));
  });

  it.each([
    ['locked decided', proposal(6, { state: 'BOOKED', entry_id: 'e1', decided_at: 'x' }, { locked: 'decided' }), 'inbox.entry.block.decided', false],
    ['an older revision', proposal(6, { state: 'SUPERSEDED', reason: 'new_rev', decided_at: 'x' }, { locked: 'old_rev' }), 'inbox.entry.block.old_rev', false],
    ['a booked revision', proposal(6, {}, { reverse: { entry_id: 'e1', reversed_by_id: null, approval_id: null } }), 'inbox.entry.block.reverse', true],
    ['a known bank line', proposal(6, {}, { line_key_entry: { id: 'e1', doc_no: 'K1-2026-0003', account_id: 'acc-bank', booked_on: '2026-11-19' } }), 'inbox.entry.block.lineKey', true],
    ['a reversal of the source', proposal(6, { reverses: '00000000-0000-4000-8000-000000000009' }), 'inbox.entry.block.reversal', true],
  ])('%s: no booking, the reason, and ignoring only while open', async (_, p, key, ignore) => {
    inbox.items = [p];
    const app = await openEntry(6);
    expect(app.text()).toContain(t(key));
    expect(app.container.querySelector('form')).toBeNull();
    expect(controls(app.container).includes(t('inbox.ignore.open'))).toBe(ignore);
    if (key === 'inbox.entry.block.lineKey') expect(app.text()).toContain(t('inbox.entry.toEntry', { docNo: 'K1-2026-0003' }));
  });

  it.each([
    ['closed_year', { closed_year: true, booked_on: null }, 'inbox.entry.closedYear'],
    ['future', { future: true, booked_on: null }, 'inbox.entry.future'],
  ])('%s: says why and asks for the booking day', async (_, p, key) => {
    inbox.items = [proposal(7, {}, p as never)];
    const app = await openEntry(7);
    expect(app.text()).toContain(t(key));
    expect(field(app.container, t('inbox.book.day')).value).toBe('');
    await submit(app.container, t('inbox.book.submit'));
    expect(app.text()).toContain(t('inbox.book.need.day'));
    expect(inbox.callsTo('POST', /book$/)).toEqual([]);
  });

  it('books with the hash of the shown version and the line, and names the number', async () => {
    inbox.items = [proposal(8)];
    const app = await openEntry(8);
    await type(field(app.container, t('inbox.book.text')), 'Spenden Sammelbox');
    await submit(app.container, t('inbox.book.submit'));
    await until(() => app.path().startsWith('/inbox') && app.text().includes(t('inbox.book.done', { docNo: 'K1-2026-0007' })));
    expect(inbox.callsTo('POST', '/api/inbox/8/book').map((c) => c.body)).toEqual([
      {
        payload_sha256: '8'.repeat(64),
        account_id: 'acc-bank',
        booked_on: '2026-11-20',
        text: 'Spenden Sammelbox',
        lines: [{ amount_cents: 11126, area: 'IDEELL', category_id: 'cat-fee', cost_center_id: null }],
        confirm_duplicate: false,
      },
    ]);
    expect(app.path()).toBe('/inbox');
  });

  it('a possible duplicate shows the candidates; "Trotzdem buchen" sends confirm_duplicate', async () => {
    inbox.items = [proposal(9, {}, { duplicates: [{ id: 'e1', doc_no: 'K1-2026-0004', account_id: 'acc-bank', booked_on: '2026-11-21' }] })];
    const app = await openEntry(9);
    await submit(app.container, t('inbox.book.submit'));
    const dialog = openDialog();
    expect(plain(dialog.textContent ?? '')).toContain('K1-2026-0004');
    expect(dialog.textContent).toContain('K1 · Girokonto');
    expect(inbox.callsTo('POST', /book$/)).toEqual([]);
    await click(button(dialog, t('inbox.duplicate.confirm')));
    await until(() => inbox.callsTo('POST', /book$/).length === 1);
    expect(inbox.callsTo('POST', /book$/)[0]!.body.confirm_duplicate).toBe(true);
  });

  it('a duplicate that appears meanwhile (409) loads the proposal and asks', async () => {
    inbox.items = [proposal(10)];
    const app = await openEntry(10);
    inbox.items[0]!.proposal.duplicates = [{ id: 'e1', doc_no: 'K1-2026-0005', account_id: 'acc-bank', booked_on: '2026-11-21' }];
    await submit(app.container, t('inbox.book.submit'));
    await until(() => !!document.querySelector('dialog[open]'));
    expect(openDialog().textContent).toContain('K1-2026-0005');
  });

  it.each([
    'payload_mismatch',
    'inbox_decided',
    'inbox_conflict',
    'use_match',
    'reverse_first',
    'line_key_known',
    'amount_mismatch',
    'restore_unconfirmed',
    'year_closed',
    'year_not_open',
    'cash_negative',
    'account_inactive',
    'category_inactive',
    'unknown_cost_center',
    'invalid',
  ])('booking refused with %s shows its text', async (code) => {
    inbox.items = [proposal(11)];
    inbox.failNext('POST', /book$/, 409, code, code === 'cash_negative' ? { day: '2026-11-20' } : {});
    const app = await openEntry(11);
    await submit(app.container, t('inbox.book.submit'));
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')!.textContent).toBe(
      t(inboxErrorKey(new ApiError(409, code)), code === 'cash_negative' ? { day: '20.11.2026' } : {}),
    );
  });

  it('payload_mismatch loads the proposal anew and says it changed', async () => {
    inbox.items = [proposal(12)];
    const app = await openEntry(12);
    const loads = inbox.callsTo('GET', '/api/inbox/12').length;
    inbox.items[0]!.payload_sha256 = 'f'.repeat(64);
    inbox.items[0]!.text = 'Geänderte Fassung';
    await submit(app.container, t('inbox.book.submit'));
    await until(() => app.text().includes(t('inbox.error.payload_mismatch')));
    await until(() => inbox.callsTo('GET', '/api/inbox/12').length > loads && app.text().includes('Geänderte Fassung'));
  });

  it('ignoring needs one of the four reasons and sends it with the hash', async () => {
    inbox.items = [proposal(13)];
    const app = await openEntry(13);
    await click(button(app.container, t('inbox.ignore.open')));
    const dialog = openDialog();
    expect([...dialog.querySelectorAll('input[type="radio"]')]).toHaveLength(IGNORE_REASONS.length);
    await submit(dialog, t('inbox.ignore.submit'));
    expect(dialog.textContent).toContain(t('inbox.ignore.need'));
    expect(inbox.callsTo('POST', /ignore$/)).toEqual([]);
    await choose(dialog, t('inbox.ignore.legend'), t('inbox.reason.booked_by_hand'));
    await submit(dialog, t('inbox.ignore.submit'));
    await until(() => inbox.callsTo('POST', /ignore$/).length === 1);
    expect(inbox.callsTo('POST', /ignore$/)[0]!.body).toEqual({ payload_sha256: '3'.repeat(64), reason: 'booked_by_hand' });
    await until(() => app.text().includes(t('inbox.ignore.done')));
  });

  it('a conflict shows the differing fields; keep and ignore send the hash of the conflict', async () => {
    const conflict = { conflict_sha256: 'c'.repeat(64), conflict_at: '2026-11-24T08:00:00Z', conflict_payload: { kind: 'donations.free', date: '2026-11-20', direction: 'IN', amount_cents: 99, account_hint: 'BANK', area_hint: 'IDEELL', category_hint: 'fees', text: 'Sammelbox 14', count: 3, bank_ref: { line_key: 'k-14' }, doc_ref: 'SP-14' } };
    inbox.items = [proposal(14, conflict, { locked: 'conflict' }), proposal(15, { ...conflict, state: 'BOOKED', entry_id: 'e1', decided_at: 'x' }, { locked: 'decided' })];
    const app = await openEntry(14);
    const section = app.container.querySelector('[data-inbox-conflict]')!;
    expect(section.querySelectorAll('li')).toHaveLength(1);
    expect(plain(section.textContent ?? '')).toContain('111,32 €');
    expect(plain(section.textContent ?? '')).toContain('0,99 €');
    // Only the "Ignorieren" of the conflict: the plain one waits for its decision.
    expect(controls(app.container).filter((c) => c === t('inbox.ignore.open'))).toHaveLength(1);
    expect(controls(section)).toContain(t('inbox.conflict.ignore'));
    expect(app.text()).toContain(t('inbox.entry.block.conflict'));
    await click(button(section, t('inbox.conflict.ignore')));
    await until(() => inbox.callsTo('POST', /conflict$/).length === 1);
    expect(inbox.callsTo('POST', /conflict$/)[0]!.body).toEqual({ conflict_sha256: 'c'.repeat(64), decision: 'ignore' });

    const booked = await openEntry(15);
    const kept = booked.container.querySelector('[data-inbox-conflict]')!;
    expect(controls(kept)).toEqual([t('inbox.conflict.help'), t('inbox.conflict.keep')]);
    await click(button(kept, t('inbox.conflict.keep')));
    await until(() => inbox.callsTo('POST', /conflict$/).length === 2);
    expect(inbox.callsTo('POST', /conflict$/)[1]!.body).toEqual({ conflict_sha256: 'c'.repeat(64), decision: 'keep' });
  });

  it('conflict_mismatch loads the proposal anew', async () => {
    inbox.items = [proposal(16, { conflict_sha256: 'c'.repeat(64), conflict_at: '2026-11-24T08:00:00Z', conflict_payload: { amount_cents: 1 } }, { locked: 'conflict' })];
    const app = await openEntry(16);
    const loads = inbox.callsTo('GET', '/api/inbox/16').length;
    inbox.items[0]!.conflict_sha256 = 'd'.repeat(64);
    await click(button(app.container, t('inbox.conflict.keep')));
    await until(() => app.text().includes(t('inbox.error.conflict_mismatch')));
    await until(() => inbox.callsTo('GET', '/api/inbox/16').length > loads);
  });
});

describe('help', () => {
  it('has the sections the page links to, each page at most 60 lines', () => {
    for (const s of ['quellen', 'stichtag', 'abholen', 'stoerungen']) expect(helpDe).toContain(`{#${s}}`);
    for (const s of ['buchen', 'doppelbuchung', 'ignorieren', 'konflikt']) expect(helpDecideDe).toContain(`{#${s}}`);
    expect(helpDe.split('\n').length).toBeLessThanOrEqual(60);
    expect(helpDecideDe.split('\n').length).toBeLessThanOrEqual(60);
  });
});
