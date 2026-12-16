import { beforeEach, describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { forgetCount } from './lib/count';
import { book, fillSimple, kindRadio } from './test/book';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, menu, openDialog, queryButton, renderApp, submit, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_BOOK, RIGHT_READ, RIGHT_SUB_CASH } from './types';

// finanzen.lesen with a sub cash box, without finanzen.buchen: the whole
// cash book to read, the own cash boxes to book on. Here the own one is
// B1 (acc-cash), K1 (acc-bank) is the bank account of the club.
const navItems = (root: HTMLElement) => [...root.querySelectorAll('vos-nav a')].map((a) => a.textContent);
const selectOptions = (el: HTMLSelectElement) => [...el.options].map((o) => o.value).filter(Boolean);
/** Writing calls the server got on an account other than acc-cash and acc-till. */
const foreignWrites = (s: FakeServer) =>
  s.calls.filter(
    (c) =>
      (c.method !== 'GET' || /\/count\?/.test(c.path)) &&
      (/acc-bank/.test(c.path) || c.body?.account_id === 'acc-bank' || c.body?.to_account_id === 'acc-bank'),
  );
const readOnlyLink = (root: HTMLElement) => root.querySelector('a[href$="/hilfe/finanzen-teilkasse#mit-lesen"]');

let server: FakeServer;
beforeEach(() => {
  forgetCount();
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_SUB_CASH];
  server.subCash = ['acc-cash'];
  server.addEntry({ account_id: 'acc-bank', text: 'Beitrag Verein' });
  server.addEntry({ account_id: 'acc-cash', text: 'Kuchenverkauf', booked_on: '2026-11-20' });
  server.addDraft({ account_id: 'acc-cash', payload: { kind: 'IN', account_id: 'acc-cash', text: 'Entwurf Kasse' } });
  server.addDraft({ account_id: 'acc-bank', payload: { kind: 'IN', account_id: 'acc-bank', text: 'Entwurf Bank' } });
});

describe('the cash book with finanzen.lesen and a sub cash box', () => {
  it('offers booking, counting, drafts and reversal on the own cash box only', async () => {
    const app = await renderApp({ path: '/?account=acc-cash' });
    await until(() => app.text().includes('Kuchenverkauf') && app.text().includes('Entwurf Kasse'));
    for (const c of ['Buchen', 'Kasse zählen', 'Verwerfen', 'Buchung B1-2026-0001 stornieren']) expect(queryButton(app.container, c), c).toBeDefined();
    expect(app.text()).toContain(de.subCash.mixedNote);
    expect(app.text()).not.toContain(de.subCash.readOnly);
    expect(app.text()).not.toContain('Entwurf Bank');
    expect(navItems(app.container)).toEqual(['Kassenbuch', 'Buchen', 'Übersicht', 'Eingangskorb']);

    await click(button(app.container, 'K1 · Girokonto'));
    await until(() => app.text().includes('Beitrag Verein'));
    await until(() => app.text().includes('Endbestand'));
    for (const c of ['Buchen', 'Kasse zählen', 'Verwerfen', 'Buchung K1-2026-0001 stornieren']) expect(queryButton(app.container, c), c).toBeUndefined();
    expect(controls(app.container).some((c) => /stornieren|fortsetzen/i.test(c))).toBe(false);
    expect(app.text()).toContain(de.subCash.readOnly);
    expect(readOnlyLink(app.container)).not.toBeNull();
    expect(app.text()).not.toContain('Entwurf');
    expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
  });

  it('without sub_cash: reads on, says why booking waits and loads /api/me again', async () => {
    server.subCash = null;
    const app = await renderApp({ path: '/?account=acc-cash' });
    await until(() => app.text().includes('Kuchenverkauf'));
    await until(() => app.text().includes(de.subCash.mixedUnavailable));
    expect(navItems(app.container)).toEqual(['Kassenbuch', 'Übersicht', 'Eingangskorb']);
    expect(queryButton(app.container, 'Buchen')).toBeUndefined();
    expect(app.text()).not.toContain(de.subCash.readOnly);
    expect(server.callsTo('GET', /^\/api\/drafts/)).toEqual([]);
    const before = server.callsTo('GET', '/api/me').length;
    server.subCash = ['acc-cash'];
    await click(button(app.container, 'Erneut versuchen'));
    await until(() => server.callsTo('GET', '/api/me').length === before + 1);
    await until(() => !!queryButton(app.container, 'Buchen'));
    expect(app.text()).not.toContain(de.subCash.mixedUnavailable);
    expect(navItems(app.container)).toEqual(['Kassenbuch', 'Buchen', 'Übersicht', 'Eingangskorb']);
  });

  it.each([
    ['[]', [] as string[]],
    ['no sub_cash', null],
  ])('with %s: no "Buchen" in the menu, /book and /count closed', async (_, subCash) => {
    server.subCash = subCash;
    const app = await renderApp();
    await until(() => app.text().includes('Beitrag Verein'));
    expect(navItems(app.container)).toEqual(['Kassenbuch', 'Übersicht', 'Eingangskorb']);
    if (subCash) expect(app.text()).toContain(de.subCash.readOnly);
    for (const [path, text] of [
      ['/book', de.subCash.noOwnBook],
      ['/count', de.subCash.noOwnCount],
    ] as const) {
      const page = await renderApp({ path });
      await until(() => page.text().includes('Kein Zugriff'));
      expect(page.text()).toContain(text);
      expect(page.container.querySelector('main form')).toBeNull();
      const before = server.callsTo('GET', '/api/me').length;
      await click(button(page.container, 'Erneut versuchen'));
      await until(() => server.callsTo('GET', '/api/me').length === before + 1);
    }
    expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
    expect(server.callsTo('GET', /\/count\?/)).toEqual([]);
  });

  it('keeps the overview and the closing to read, the audit closed', async () => {
    const app = await renderApp();
    await until(() => app.text().includes('Kuchenverkauf'));
    await menu(app.container, 'Übersicht');
    await until(() => server.callsTo('GET', '/api/years/2026/overview').length > 0);
    expect(app.text()).not.toContain('Kein Zugriff');
    const closing = await renderApp({ path: '/closing' });
    await until(() => server.callsTo('GET', /\/closing$/).length > 0);
    expect(closing.text()).not.toContain('Kein Zugriff');
    const audit = await renderApp({ path: '/audit' });
    await until(() => audit.text().includes('Kein Zugriff'));
    expect(server.callsTo('GET', /\/audit$/)).toEqual([]);
  });
});

describe('booking with finanzen.lesen and a sub cash box', () => {
  it('offers only the own cash box, also for ?account= of another', async () => {
    const app = await renderApp({ path: '/book?account=acc-bank' });
    await until(() => !!app.container.querySelector('form'));
    const account = field<HTMLSelectElement>(app.container, 'Konto');
    expect(selectOptions(account)).toEqual(['acc-cash']);
    expect(account.value).toBe('acc-cash');
    await click(kindRadio(app.container, 'Umbuchung'));
    expect(selectOptions(field<HTMLSelectElement>(app.container, 'Auf Konto'))).toEqual([]);
    await click(kindRadio(app.container, 'Einnahme'));
    await fillSimple(app.container, { text: 'Kaffee' });
    await book(app.container);
    await until(() => app.text().includes('B1-2026-0002'));
    expect(server.callsTo('POST', '/api/entries')[0]!.body).toMatchObject({ account_id: 'acc-cash', text: 'Kaffee' });
    expect(foreignWrites(server)).toEqual([]);
  });

  it('transfers between two own cash boxes', async () => {
    server.addTill();
    server.subCash = ['acc-cash', 'acc-till'];
    const app = await renderApp({ path: '/book' });
    await until(() => !!app.container.querySelector('form'));
    expect(selectOptions(field<HTMLSelectElement>(app.container, 'Konto'))).toEqual(['acc-cash', 'acc-till']);
    await click(kindRadio(app.container, 'Umbuchung'));
    const to = field<HTMLSelectElement>(app.container, 'Auf Konto');
    expect(selectOptions(to)).toEqual(['acc-till']);
    await type(to, 'acc-till');
    await type(field(app.container, 'Betrag in Euro'), '5,00');
    await type(field(app.container, 'Text'), 'Wechselgeld');
    await book(app.container);
    await until(() => app.text().includes('T1-2026-0001'));
    expect(server.callsTo('POST', '/api/entries')[0]!.body).toMatchObject({ kind: 'TRANSFER', account_id: 'acc-cash', to_account_id: 'acc-till' });
    expect(foreignWrites(server)).toEqual([]);
  });

  it('opens a draft with a foreign target with an empty target and says why', async () => {
    server.addTill();
    server.subCash = ['acc-cash', 'acc-till'];
    const d = server.addDraft({ account_id: 'acc-cash', payload: { kind: 'TRANSFER', account_id: 'acc-cash', to_account_id: 'acc-bank', amount_cents: 500, text: 'Zur Bank' } });
    const app = await renderApp({ path: `/book?draft=${d.id}` });
    await until(() => !!app.container.querySelector('form') && field(app.container, 'Text').value === 'Zur Bank');
    const to = field<HTMLSelectElement>(app.container, 'Auf Konto');
    expect(to.value).toBe('');
    expect(selectOptions(to)).toEqual(['acc-till']);
    expect(app.text()).toContain(de.book.toForeign);
    await type(to, 'acc-till');
    expect(app.text()).not.toContain(de.book.toForeign);
  });

  it('with finanzen.buchen keeps the target of a draft as before', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    const d = server.addDraft({ account_id: 'acc-cash', payload: { kind: 'TRANSFER', account_id: 'acc-cash', to_account_id: 'acc-bank', amount_cents: 500, text: 'Zur Bank' } });
    const app = await renderApp({ path: `/book?draft=${d.id}` });
    await until(() => !!app.container.querySelector('form') && field(app.container, 'Text').value === 'Zur Bank');
    expect(field<HTMLSelectElement>(app.container, 'Auf Konto').value).toBe('acc-bank');
    expect(selectOptions(field<HTMLSelectElement>(app.container, 'Von Konto'))).toEqual(['acc-bank', 'acc-cash']);
    expect(app.text()).not.toContain(de.book.toForeign);
  });
});

describe('counting with finanzen.lesen and a sub cash box', () => {
  it('offers only the own cash box and saves its takings', async () => {
    server.addTill();
    server.subCash = ['acc-till'];
    const app = await renderApp({ path: '/count?account=acc-cash' });
    await until(() => !!app.container.querySelector('#count-50000'));
    const chips = [...app.container.querySelectorAll('[aria-labelledby="count-account"] button')].map((b) => b.textContent);
    expect(chips).toEqual(['T1 · Theke']);
    await until(() => server.callsTo('GET', /^\/api\/accounts\/acc-till\/count\?day=/).length > 0);
    await until(() => !app.container.querySelector('[aria-busy="true"]') && !!app.container.querySelector('details'));
    await type(app.container.querySelector<HTMLInputElement>('#count-5000')!, '3');
    await until(() => field<HTMLSelectElement>(app.container, 'Kategorie').value === 'cat-bar-sales');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.doneTitle));
    expect(server.counts).toHaveLength(1);
    expect(server.counts[0]!.account_id).toBe('acc-till');
    expect(server.calls.filter((c) => /acc-cash|acc-bank/.test(c.path))).toEqual([]);
  });
});

describe('the own cash boxes in the cash book', () => {
  const chip = (root: HTMLElement, code: string) =>
    [...root.querySelectorAll<HTMLButtonElement>('[aria-labelledby="ledger-account"] button')].find((b) => b.textContent!.startsWith(code))!;

  it('opens the first own cash box without ?account= and marks the own chips', async () => {
    const app = await renderApp();
    await until(() => app.text().includes('Kuchenverkauf'));
    expect(chip(app.container, 'B1').getAttribute('aria-pressed')).toBe('true');
    expect(chip(app.container, 'B1').textContent).toBe(`B1 · Barkasse, ${de.subCash.ownMark}`);
    expect(chip(app.container, 'K1').textContent).toBe('K1 · Girokonto');
    expect(queryButton(app.container, 'Buchen')).toBeDefined();
  });

  it('on a foreign account: the note above the entries as status, "Zu meiner Kasse" leads back', async () => {
    const app = await renderApp({ path: '/?account=acc-bank' });
    await until(() => app.text().includes('Beitrag Verein'));
    const note = [...app.container.querySelectorAll('[role="status"]')].find((e) => e.textContent!.includes(de.subCash.readOnly))!;
    expect(note.querySelector('a[href$="/hilfe/finanzen-teilkasse#mit-lesen"]')).not.toBeNull();
    expect(note.compareDocumentPosition(app.container.querySelector('#entries-title')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    await click(button(app.container, de.subCash.toOwn));
    await until(() => app.text().includes('Kuchenverkauf'));
    expect(chip(app.container, 'B1').getAttribute('aria-pressed')).toBe('true');
    expect(app.text()).not.toContain(de.subCash.readOnly);
  });

  it('with two own cash boxes: no "Zu meiner Kasse", both marked', async () => {
    server.addTill();
    server.subCash = ['acc-cash', 'acc-till'];
    const app = await renderApp({ path: '/?account=acc-bank' });
    await until(() => app.text().includes(de.subCash.readOnly));
    expect(queryButton(app.container, de.subCash.toOwn)).toBeUndefined();
    expect(chip(app.container, 'T1').textContent).toBe(`T1 · Theke, ${de.subCash.ownMark}`);
  });

  it.each([
    ['lesen + buchen + teilkasse', [RIGHT_READ, RIGHT_BOOK, RIGHT_SUB_CASH]],
    ['teilkasse alone', [RIGHT_SUB_CASH]],
  ])('%s: no mark at the chips', async (_, rights) => {
    server.rights = rights;
    const app = await renderApp({ path: '/?account=acc-cash' });
    await until(() => app.text().includes('Kuchenverkauf'));
    expect(chip(app.container, 'B1').textContent).toBe('B1 · Barkasse');
    expect(queryButton(app.container, de.subCash.toOwn)).toBeUndefined();
  });
});

describe('reversing with a sub cash box', () => {
  const whyLinks = (root: HTMLElement) => root.querySelectorAll('a[href$="/hilfe/finanzen-teilkasse#umbuchung"]');

  /** A transfer from the bank (K1) into the own cash box (B1). */
  function transferIn() {
    server.addEntry({ account_id: 'acc-bank', kind: 'TRANSFER_OUT', text: 'Wechselgeld', transfer_pair_id: 'pair-x', lines: [], booked_on: '2026-11-21' });
    return server.addEntry({ account_id: 'acc-cash', kind: 'TRANSFER_IN', text: 'Wechselgeld', transfer_pair_id: 'pair-x', lines: [], booked_on: '2026-11-21' });
  }

  /** A transfer from the own till (T1) into the own cash box (B1). */
  function transferOwn() {
    server.addTill();
    server.subCash = ['acc-cash', 'acc-till'];
    server.addEntry({ account_id: 'acc-till', kind: 'TRANSFER_OUT', text: 'Abschöpfung', transfer_pair_id: 'pair-own', lines: [], booked_on: '2026-11-21' });
    return server.addEntry({ account_id: 'acc-cash', kind: 'TRANSFER_IN', text: 'Abschöpfung', transfer_pair_id: 'pair-own', lines: [], booked_on: '2026-11-21' });
  }

  for (const wide of [false, true]) {
    it.each([
      ['lesen + teilkasse', [RIGHT_READ, RIGHT_SUB_CASH]],
      ['teilkasse alone', [RIGHT_SUB_CASH]],
    ])(`%s (${wide ? 'table' : 'cards'}): "Stornieren" for two own cash boxes, a note instead for a foreign half`, async (_, rights) => {
      setWide(wide);
      server.rights = rights;
      const own = transferOwn();
      const foreign = transferIn();
      const app = await renderApp({ path: '/?account=acc-cash' });
      await until(() => !!queryButton(app.container, `Buchung ${own.doc_no} stornieren`));
      expect(app.container.querySelector(wide ? 'table' : 'ul li')).not.toBeNull();
      expect(queryButton(app.container, `Buchung ${foreign.doc_no} stornieren`)).toBeUndefined();
      expect(app.text()).toContain(de.ledger.reversePairForeign);
      const links = whyLinks(app.container);
      expect(links).toHaveLength(1);
      expect(links[0]!.textContent).toBe(de.ledger.reversePairWhy);
      expect(links[0]!.getAttribute('aria-label')).toBe(`Warum? (Buchung ${foreign.doc_no})`);
      const row = links[0]!.closest(wide ? 'tr' : 'li')!;
      expect(row.textContent).toContain(foreign.doc_no);

      await click(button(app.container, `Buchung ${own.doc_no} stornieren`));
      const dialog = openDialog();
      expect(dialog.textContent).toContain(de.reverse.pair);
      expect(dialog.textContent).not.toContain('beide Kassen');
      await type(field(dialog, 'Grund'), 'Irrtum');
      await submit(dialog, 'Stornieren');
      await until(() => app.text().includes('Storniert:'));
      expect(server.entries.filter((x) => x.reverses_id !== null).map((x) => x.account_id).sort()).toEqual(['acc-cash', 'acc-till']);
    });
  }

  it('with finanzen.buchen: "Stornieren" at both, no note, no note in the dialog', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    const own = transferOwn();
    const e = transferIn();
    const app = await renderApp({ path: '/?account=acc-cash' });
    await until(() => !!queryButton(app.container, `Buchung ${e.doc_no} stornieren`));
    expect(queryButton(app.container, `Buchung ${own.doc_no} stornieren`)).toBeDefined();
    expect(app.text()).not.toContain(de.ledger.reversePairForeign);
    expect(whyLinks(app.container)).toHaveLength(0);
    await click(button(app.container, `Buchung ${e.doc_no} stornieren`));
    const dialog = openDialog();
    expect(dialog.textContent).toContain(de.reverse.pair);
    expect(dialog.textContent).not.toContain('beide Kassen');
  });

  it.each([
    ['lesen + teilkasse', [RIGHT_READ, RIGHT_SUB_CASH]],
    ['teilkasse alone', [RIGHT_SUB_CASH]],
  ])('%s: a 404 after a change of roles still says that the counter entry is foreign', async (_, rights) => {
    server.rights = rights;
    const own = transferOwn();
    const app = await renderApp({ path: '/?account=acc-cash' });
    await until(() => !!queryButton(app.container, `Buchung ${own.doc_no} stornieren`));
    server.subCash = ['acc-cash'];
    await click(button(app.container, `Buchung ${own.doc_no} stornieren`));
    const dialog = openDialog();
    await type(field(dialog, 'Grund'), 'Irrtum');
    await submit(dialog, 'Stornieren');
    await until(() => dialog.textContent!.includes(de.error.code.not_found_pair));
    expect(server.entries.filter((x) => x.reverses_id !== null)).toEqual([]);
  });

  it('the note of F3c-iii in the dialog is gone in both languages', () => {
    expect(Object.keys(de.reverse)).not.toContain('pairScoped');
    expect(Object.keys(en.reverse)).not.toContain('pairScoped');
  });

  it('a reversal of an own entry still goes through', async () => {
    const app = await renderApp({ path: '/?account=acc-cash' });
    await until(() => !!queryButton(app.container, 'Buchung B1-2026-0001 stornieren'));
    await click(button(app.container, 'Buchung B1-2026-0001 stornieren'));
    const dialog = openDialog();
    expect(dialog.textContent).not.toContain(de.reverse.pair);
    await type(field(dialog, 'Grund'), 'Doppelt');
    await submit(dialog, 'Stornieren');
    await until(() => app.text().includes('Storniert:'));
  });
});

describe('the others stay as they were', () => {
  it('lesen + buchen + teilkasse books everywhere, without a read-only note', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK, RIGHT_SUB_CASH];
    server.subCash = [];
    const app = await renderApp({ path: '/?account=acc-bank' });
    await until(() => app.text().includes('Beitrag Verein'));
    expect(queryButton(app.container, 'Buchen')).toBeDefined();
    expect(queryButton(app.container, 'Buchung K1-2026-0001 stornieren')).toBeDefined();
    expect(app.text()).not.toContain(de.subCash.readOnly);
    expect(app.text()).not.toContain(de.subCash.mixedNote);
    expect(readOnlyLink(app.container)).toBeNull();
  });

  it('lesen alone: no read-only note, nothing to book', async () => {
    server.rights = [RIGHT_READ];
    const app = await renderApp({ path: '/?account=acc-cash' });
    await until(() => app.text().includes('Kuchenverkauf'));
    expect(app.text()).not.toContain(de.subCash.readOnly);
    expect(queryButton(app.container, 'Buchen')).toBeUndefined();
  });
});
