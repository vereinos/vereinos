import { beforeEach, describe, expect, it } from 'vitest';
import de from './locales/de.json';
import { forgetCount } from './lib/count';
import { book, fillSimple } from './test/book';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, menu, openDialog, queryButton, renderApp, submit, type, until } from './test/helpers';
import { RIGHT_AUDIT, RIGHT_BOOK, RIGHT_READ, RIGHT_SUB_CASH } from './types';

const navItems = (root: HTMLElement) => [...root.querySelectorAll('vos-nav a')].map((a) => a.textContent);

/** Calls a sub cash box must never send: the server keeps these routes closed to it (F3b). */
const closedCalls = (s: FakeServer) =>
  s.calls.filter((c) => /^\/api\/(settings|sub-cash|roles|setup|departments|budgets|reserves|reserve-moves)\b|^\/api\/years\/\d+\/|^\/api\/accounts\/[^/]+\/sub-cash/.test(c.path));

let server: FakeServer;
beforeEach(() => {
  forgetCount();
  server = new FakeServer();
  // The sub cash box keeps the cash box B1 (acc-cash) only; K1 is the bank account of the club.
  server.rights = [RIGHT_SUB_CASH];
  server.subCash = ['acc-cash'];
  server.addEntry({ account_id: 'acc-bank', text: 'Beitrag Verein' });
  server.addEntry({ account_id: 'acc-cash', text: 'Kuchenverkauf', booked_on: '2026-11-20' });
});

describe('a sub cash box alone', () => {
  it('sees the cash book with its own account only, the menu without overview and setup', async () => {
    const app = await renderApp();
    await until(() => app.text().includes('Kuchenverkauf'));
    expect(controls(app.container)).toContain('B1 · Barkasse');
    expect(app.text()).not.toContain('K1 · Girokonto');
    expect(app.text()).not.toContain('Beitrag Verein');
    expect(app.text()).toContain(de.subCash.ledgerNote);
    expect(navItems(app.container)).toEqual(['Kassenbuch', 'Buchen']);
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-teilkasse#kassenbuch"]')).not.toBeNull();
    // No closing balance: it comes from the overview, closed to a sub cash box.
    expect(app.text()).not.toContain('Endbestand');
    expect(closedCalls(server)).toEqual([]);
  });

  it.each(['/overview', '/closing', '/budget', '/reserves', '/reserves/res-1', '/audit', '/settings', '/accounts', '/categories', '/setup'])('%s says why it is closed and loads nothing', async (path) => {
    const app = await renderApp({ path });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(app.text()).toContain(de.subCash.noAccess);
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-teilkasse#was-fehlt"]')).not.toBeNull();
    expect(closedCalls(server)).toEqual([]);
    await click(app.container.querySelector<HTMLAnchorElement>('main a[href="/"]')!);
    await until(() => app.text().includes('Kuchenverkauf'));
  });

  it('books on its account, reverses an entry of it and opens "Kasse zählen" for it', async () => {
    const app = await renderApp({ path: '/book?account=acc-cash' });
    await until(() => !!app.container.querySelector('form'));
    await fillSimple(app.container, { text: 'Kaffee' });
    await book(app.container);
    await until(() => server.callsTo('POST', '/api/entries').length === 1);
    expect(server.callsTo('POST', '/api/entries')[0]!.body).toMatchObject({ account_id: 'acc-cash', text: 'Kaffee' });
    await until(() => app.text().includes('B1-2026-0002'));

    const ledger = await renderApp({ path: '/?account=acc-cash' });
    await until(() => ledger.text().includes('Kuchenverkauf'));
    await click(button(ledger.container, 'Buchung B1-2026-0001 stornieren'));
    const dialog = openDialog();
    await type(field(dialog, 'Grund'), 'Doppelt');
    await submit(dialog, 'Stornieren');
    await until(() => server.callsTo('POST', /\/reverse$/).length === 1);
    await until(() => ledger.text().includes('Storniert:'));

    await click(button(ledger.container, 'Kasse zählen'));
    await until(() => !!ledger.container.querySelector('#count-50000'));
    await until(() => server.callsTo('GET', /^\/api\/accounts\/acc-cash\/count\?day=/).length > 0);
    expect(ledger.text()).not.toContain('K1 · Girokonto');
    expect(closedCalls(server)).toEqual([]);
  });

  it('without sub_cash: a message with "Erneut versuchen", which loads /api/me again; no page', async () => {
    server.subCash = null;
    const app = await renderApp();
    await until(() => app.text().includes(de.subCash.unavailable));
    expect(app.container.querySelector('vos-nav')).toBeNull();
    expect(server.callsTo('GET', /^\/api\/(accounts|entries|years)/)).toEqual([]);
    const before = server.callsTo('GET', '/api/me').length;
    server.subCash = ['acc-cash'];
    await click(button(app.container, 'Erneut versuchen'));
    await until(() => server.callsTo('GET', '/api/me').length === before + 1);
    await until(() => app.text().includes('Kuchenverkauf'));
  });

  it('without an account: who assigns one, that it takes a minute, and "Erneut prüfen"', async () => {
    server.subCash = [];
    const app = await renderApp();
    await until(() => app.text().includes(de.subCash.noneTitle));
    expect(app.text()).toContain(de.subCash.noneText);
    expect(de.subCash.noneText).toContain('bis zu einer Minute');
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-teilkasse#zuordnung"]')).not.toBeNull();
    expect(server.callsTo('GET', /^\/api\/(accounts|entries)/)).toEqual([]);
    const before = server.callsTo('GET', '/api/me').length;
    server.subCash = ['acc-cash'];
    await click(button(app.container, 'Erneut prüfen'));
    await until(() => server.callsTo('GET', '/api/me').length === before + 1);
    await until(() => app.text().includes('Kuchenverkauf'));
  });

  it('503 core_unavailable while loading entries says so, not "Gespeichert ist nichts"', async () => {
    server.failNext('GET', /^\/api\/entries/, 503, 'core_unavailable');
    const app = await renderApp();
    await until(() => !!app.container.querySelector('[role="alert"]'));
    const alert = app.container.querySelector('[role="alert"]')!.textContent!;
    expect(alert).toContain(de.error.coreUnavailable);
    expect(alert).not.toContain('Gespeichert ist nichts');
    expect(queryButton(app.container, 'Noch einmal')).toBeDefined();
  });
});

describe('other rights', () => {
  it('without finanzen.lesen and without a sub cash box: no access', async () => {
    server.rights = [RIGHT_AUDIT];
    const app = await renderApp();
    await until(() => app.text().includes('Kein Zugriff'));
    expect(app.text()).toContain(de.noAccess.text);
    expect(app.container.querySelector('vos-nav')).toBeNull();
  });

  it('buchen without finanzen.lesen: the page of the missing right, no menu', async () => {
    server.rights = [RIGHT_BOOK];
    const app = await renderApp();
    await until(() => app.text().includes(de.missingRead.right));
    expect(app.text()).not.toContain(de.noAccess.title);
    expect(app.container.querySelector('vos-nav')).toBeNull();
  });

  it('finanzen.lesen with a sub cash box stays as before: every account, the overview', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK, RIGHT_SUB_CASH];
    const app = await renderApp();
    await until(() => app.text().includes('Beitrag Verein'));
    expect(app.text()).toContain('B1 · Barkasse');
    expect(app.text()).not.toContain(de.subCash.ledgerNote);
    expect(navItems(app.container)).toEqual(['Kassenbuch', 'Buchen', 'Übersicht', 'Eingangskorb']);
    await until(() => app.text().includes('Endbestand'));
    await menu(app.container, 'Übersicht');
    await until(() => server.callsTo('GET', '/api/years/2026/overview').length > 0);
    expect(app.text()).not.toContain('Kein Zugriff');
  });
});
