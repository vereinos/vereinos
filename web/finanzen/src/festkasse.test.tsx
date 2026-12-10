import { beforeEach, describe, expect, it } from 'vitest';
import de from './locales/de.json';
import { errorOf } from './test/book';
import { forgetCount } from './lib/count';
import { FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { settle } from './test/setup-ui';
import { RIGHT_AUDIT, RIGHT_BOOK, RIGHT_READ, RIGHT_SETUP } from './types';

let server: FakeServer;
beforeEach(() => {
  forgetCount();
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_BOOK, RIGHT_SETUP];
});

const opens = () => server.callsTo('POST', '/api/festkassen');
const closes = () => server.callsTo('POST', /\/close$/);

async function openAccounts() {
  const app = await renderApp({ path: '/accounts' });
  await until(() => app.text().includes('Girokonto'));
  return app;
}

describe('Festkasse öffnen', () => {
  it('is there only with finanzen.einrichten and finanzen.buchen', async () => {
    server.rights = [RIGHT_READ, RIGHT_SETUP];
    const app = await openAccounts();
    expect(queryButton(app.container, de.festkasse.open)).toBeUndefined();
    expect(queryButton(app.container, de.accounts.create)).toBeDefined();
    expect(app.text()).toContain(de.festkasse.rightsNote);
  });

  it('suggests F1 and WGB, sends one call, names the document and offers the sub cash box', async () => {
    server.accounts.push({ ...server.accounts[1]!, id: 'acc-f1', code: 'F1', name: 'Altes Fest', active: false });
    const app = await openAccounts();
    await click(button(app.container, de.festkasse.open));
    const dialog = openDialog();
    expect(field(dialog, 'Kürzel').value).toBe('F2');
    expect(field(dialog, de.area.name.WGB).checked).toBe(true);
    expect(plain(dialog.textContent ?? '')).toContain('Weitere Angaben (Bereich: wirtschaftlicher Geschäftsbetrieb)');
    expect(field<HTMLSelectElement>(dialog, de.festkasse.from).value).toBe('acc-bank');
    expect(field(dialog, de.festkasse.day).value).toBe('2026-11-25');
    await submit(dialog, de.festkasse.submit);
    await settle();
    expect(errorOf(field(dialog, de.festkasse.name))).toBe(de.accounts.form.nameInvalid);
    expect(opens()).toEqual([]);
    await type(field(dialog, de.festkasse.name), 'Sommerfest');
    await type(field(dialog, de.festkasse.amount), '150');
    await submit(dialog, de.festkasse.submit);
    await until(() => opens().length === 1);
    expect(opens()[0]!.body).toEqual({ code: 'F2', name: 'Sommerfest', default_area: 'WGB', from_account_id: 'acc-bank', amount_cents: 15000, booked_on: '2026-11-25' });
    await until(() => plain(app.text()).includes('Festkasse F2 geöffnet, 150,00 € Wechselgeld umgebucht (Beleg F2-2026-0001).'));
    expect(app.text()).toContain(de.festkasse.whoKeeps);
    await click(button(app.container, de.festkasse.assign));
    await until(() => openDialog().textContent?.includes('Teilkasse F2: Funktionen zuordnen') ?? false);
  });

  it('says what the server refused and stays open', async () => {
    const app = await openAccounts();
    await click(button(app.container, de.festkasse.open));
    const dialog = openDialog();
    await type(field(dialog, de.festkasse.name), 'Sommerfest');
    await type(field<HTMLSelectElement>(dialog, de.festkasse.from), 'acc-cash');
    await type(field(dialog, de.festkasse.amount), '999');
    await submit(dialog, de.festkasse.submit);
    await until(() => plain(dialog.textContent ?? '').includes('Die Barkasse wäre am 25.11.2026 im Minus.'));
    server.failNext('POST', /\/api\/festkassen$/, 409, 'code_exists');
    await submit(dialog, de.festkasse.submit);
    await until(() => (dialog.textContent ?? '').includes(de.error.code.code_exists));
    expect(openDialog()).toBe(dialog);
  });
});

describe('Kasse schließen', () => {
  async function counted() {
    const till = server.addTill({ opening_cents: 0 });
    server.addEntry({ account_id: 'acc-cash', booked_on: '2026-11-25', kind: 'TRANSFER_IN', amount_cents: 500, transfer_pair_id: 'p0', lines: [] });
    server.addEntry({ account_id: 'acc-bank', booked_on: '2026-11-25', kind: 'TRANSFER_OUT', amount_cents: 2000, transfer_pair_id: 'p1', lines: [] });
    server.addEntry({ account_id: till.id, booked_on: '2026-11-25', kind: 'TRANSFER_IN', amount_cents: 2000, transfer_pair_id: 'p1', lines: [] });
    const app = await renderApp({ path: `/count?account=${till.id}` });
    await until(() => !!app.container.querySelector('#count-50000') && !!app.container.querySelector('details'));
    await type(app.container.querySelector<HTMLInputElement>('#count-1000')!, '2');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.noEntry));
    return app;
  }

  it('is offered after a count only with finanzen.einrichten and finanzen.buchen', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    const app = await counted();
    expect(queryButton(app.container, de.closeBox.button)).toBeUndefined();
  });

  it('suggests the source of the change money, names what follows and closes in one call', async () => {
    const app = await counted();
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    expect(field<HTMLSelectElement>(dialog, de.closeBox.target).value).toBe('acc-bank');
    expect(plain(dialog.textContent ?? '')).toContain('Das bucht den gezählten Bestand von 20,00 € am 25.11.2026 auf K1 · Girokonto zurück und deaktiviert die Kasse.');
    await type(field<HTMLSelectElement>(dialog, de.closeBox.target), 'acc-cash');
    expect(plain(dialog.textContent ?? '')).toContain('auf B1 · Barkasse zurück');
    expect(button(dialog, de.closeBox.confirm).className).toContain('bg-destructive');
    await click(button(dialog, de.closeBox.confirm));
    await until(() => closes().length === 1);
    expect(closes()[0]!.body).toEqual({ to_account_id: 'acc-cash', day: '2026-11-25' });
    await until(() => plain(app.text()).includes('Kasse T1 geschlossen: 20,00 € auf B1 · Barkasse zurückgebucht, die Kasse ist deaktiviert.'));
    expect(queryButton(app.container, de.closeBox.button)).toBeUndefined();
    expect(server.accounts.find((a) => a.id === 'acc-till')!.active).toBe(false);
    expect(document.activeElement?.getAttribute('role')).toBe('status');
    expect(plain(app.text())).toContain('T1 · Theke am 25.11.2026');
    expect(button(app.container, de.closeBox.toLedger).getAttribute('href')).toBe('/?account=acc-cash&year=2026');
  });

  it('shows each refusal with its own text and stays open', async () => {
    const app = await counted();
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    for (const code of ['not_counted', 'count_stale'] as const) {
      server.failNext('POST', /\/close$/, 409, code);
      await click(button(dialog, de.closeBox.confirm));
      await until(() => (dialog.textContent ?? '').includes(de.error.code[code]));
    }
    server.failNext('POST', /\/close$/, 409, 'target_counted', { day: '2026-11-25' });
    await click(button(dialog, de.closeBox.confirm));
    await until(() => !!queryButton(dialog, de.closeBox.countAgain));
        server.failNext('POST', /\/close$/, 400, 'invalid');
    await click(button(dialog, de.closeBox.confirm));
    await until(() => (dialog.textContent ?? '').includes(de.error.code.invalid_close));
    expect(openDialog()).toBe(dialog);
  });

  it('starts a new count today from a refusal that needs one', async () => {
    const app = await counted();
    expect(app.text()).toContain(de.closeBox.section);
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    server.failNext('POST', /\/close$/, 409, 'count_new_year');
    await click(button(dialog, de.closeBox.confirm));
    await until(() => !!queryButton(dialog, de.closeBox.countAgain));
    await click(button(dialog, de.closeBox.countAgain));
    await until(() => !!app.container.querySelector('#count-50000'));
    expect(app.text()).not.toContain(de.count.noEntry);
  });

  it('is marked on the audit page among the late entries', async () => {
    server.rights = [RIGHT_READ, RIGHT_AUDIT];
    const late = { doc_no: 'T1-2026-0003', account_id: 'acc-bank', booked_on: '2026-11-21', written_on: '2026-11-25', days: 4 };
    server.auditOverride = { 2026: { late: { items: [{ ...late, closing: true }, { ...late, doc_no: 'B1-2026-0009' }], count: 2, truncated: false } } };
    const app = await renderApp({ path: '/audit?year=2026' });
    await until(() => app.container.querySelectorAll('[data-section="late"] li').length === 2);
    const items = [...app.container.querySelectorAll<HTMLElement>('[data-section="late"] li')];
    expect(items[0]!.textContent).toContain(de.audit.facts.lateClosing);
    expect(items[1]!.textContent).not.toContain(de.audit.facts.lateClosing);
  });
});

describe('Kasse schließen im Kassenbuch', () => {
  function countTill(counted: number, day = '2026-11-24') {
    const till = server.addTill({ opening_cents: 0 });
    server.addEntry({ account_id: 'acc-bank', booked_on: day, kind: 'TRANSFER_OUT', amount_cents: 2000, transfer_pair_id: 'p1', lines: [] });
    server.addEntry({ account_id: till.id, booked_on: day, kind: 'TRANSFER_IN', amount_cents: 2000, transfer_pair_id: 'p1', lines: [] });
    const takings = server.addEntry({ account_id: till.id, booked_on: day, kind: 'TAKINGS', amount_cents: counted - 2000, source: 'COUNT', lines: [] });
    server.counts.push({
      id: 'count-1',
      account_id: till.id,
      counted_on: day,
      mode: 'OPEN_TILL',
      denominations: {},
      counted_cents: counted,
      book_cents: 2000,
      diff_cents: counted - 2000,
      entry: { id: takings.id, doc_no: takings.doc_no, kind: 'TAKINGS' },
      reason: null,
      created_at: `${day}T20:00:00Z`,
      hash: 'ab'.repeat(32),
    });
    return till;
  }

  async function ledger() {
    const app = await renderApp({ path: '/?account=acc-till&year=2026' });
    await until(() => app.text().includes(de.ledger.entries) && !!app.container.querySelector('details summary h2'));
    return app;
  }

  /** Opens the folded section "Kasse nicht mehr gebraucht?". */
  async function unfold(app: Awaited<ReturnType<typeof renderApp>>) {
    const details = [...app.container.querySelectorAll('details')].find((d) => d.querySelector('summary')?.textContent === de.closeBox.section)!;
    expect(details.open).toBe(false);
    await click(details.querySelector('summary')!);
    expect(details.open).toBe(true);
  }

  it('closes on the last count a day later, says the counted balance goes back and moves to where it went', async () => {
    countTill(5000);
    const app = await ledger();
    await unfold(app);
    expect(plain(app.text())).toContain(de.closeBox.intro);
    expect(plain(app.text())).toContain('Sie ist zuletzt am 24.11.2026 gezählt');
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    expect(plain(dialog.textContent ?? '')).toContain('Das bucht den gezählten Bestand von 50,00 € am 24.11.2026 (Tag der Zählung) auf K1 · Girokonto zurück');
    expect(dialog.textContent).not.toContain(de.closeBox.lateNote);
    expect(plain(dialog.textContent ?? '')).toContain('Den Unterschied zum Kassenbuch hat die Zählung schon gebucht (Beleg T1-2026-0002).');
    await click(button(dialog, de.closeBox.confirm));
    await until(() => closes().length === 1);
    expect(closes()[0]!.body).toEqual({ to_account_id: 'acc-bank', day: '2026-11-24' });
    await until(() => plain(app.text()).includes('Kasse T1 geschlossen: 50,00 € am 24.11.2026 (Tag der Zählung) auf K1 · Girokonto zurückgebucht'));
    expect(document.activeElement?.getAttribute('role')).toBe('status');
    await until(() => app.container.querySelector('[aria-pressed="true"]')?.textContent === 'K1 · Girokonto');
  });

  it('says to count first, with a link, while there is no count to close on', async () => {
    server.addTill({ opening_cents: 0 });
    const app = await ledger();
    expect(queryButton(app.container, de.closeBox.button)).toBeUndefined();
    expect(button(app.container, de.closeBox.toCount).getAttribute('href')).toBe('/count?account=acc-till');
  });

  it('says to count again when the balance moved after the count', async () => {
    countTill(5000);
    server.addEntry({ account_id: 'acc-till', booked_on: '2026-11-25', kind: 'OUT', amount_cents: 300, lines: [] });
    const app = await ledger();
    expect(queryButton(app.container, de.closeBox.button)).toBeUndefined();
    expect(app.text()).toContain(de.closeBox.needCount);
  });

  it('links to the count page when the server finds the count stale', async () => {
    countTill(5000);
    const app = await ledger();
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    server.failNext('POST', /\/close$/, 409, 'count_stale');
    await click(button(dialog, de.closeBox.confirm));
    await until(() => (dialog.textContent ?? '').includes(de.error.code.count_stale));
    expect(button(dialog, de.closeBox.toCount).getAttribute('href')).toBe('/count?account=acc-till');
  });

  it('says the return is a late entry when closed more than a day after the count', async () => {
    countTill(5000, '2026-11-23');
    const app = await ledger();
    await unfold(app);
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    expect(plain(dialog.textContent ?? '')).toContain('am 23.11.2026 (Tag der Zählung) auf K1 · Girokonto zurück');
    expect(dialog.textContent).toContain(de.closeBox.lateNote);
    await click(button(dialog, de.closeBox.confirm));
    await until(() => closes().length === 1);
    expect(closes()[0]!.body).toEqual({ to_account_id: 'acc-bank', day: '2026-11-23' });
  });

  it('says to count again today, with a link, when the year of the count is closed', async () => {
    countTill(5000, '2026-12-31');
    server.today = '2027-01-05';
    server.closeYear(2026);
    const app = await ledger();
    await unfold(app);
    expect(queryButton(app.container, de.closeBox.button)).toBeUndefined();
    expect(plain(app.text())).toContain('Sie ist zuletzt am 31.12.2026 gezählt, in einem inzwischen abgeschlossenen Jahr.');
    expect(button(app.container, de.closeBox.toCount).getAttribute('href')).toBe('/count?account=acc-till');
  });

  it('closes into the old year while the new one is not opened yet', async () => {
    countTill(5000, '2026-12-31');
    server.today = '2027-01-04';
    const app = await ledger();
    await unfold(app);
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    expect(plain(dialog.textContent ?? '')).toContain('am 31.12.2026 (Tag der Zählung)');
    expect(dialog.textContent).toContain(de.closeBox.lateNote);
  });

  it('gives each new refusal a text to follow and the way to the count', async () => {
    countTill(5000);
    const app = await ledger();
    await unfold(app);
    await click(button(app.container, de.closeBox.button));
    const dialog = openDialog();
    for (const [code, extra, want] of [
      ['target_counted', { day: '2026-11-25' }, 'Die Zielkasse ist schon am 25.11.2026 gezählt, also nach dieser Zählung.'],
      ['count_new_year', {}, de.error.code.count_new_year],
      ['year_closed', {}, de.error.code.year_closed_close],
    ] as const) {
      server.failNext('POST', /\/close$/, 409, code, extra);
      await click(button(dialog, de.closeBox.confirm));
      await until(() => plain(dialog.textContent ?? '').includes(want));
      expect(button(dialog, de.closeBox.toCount).getAttribute('href')).toBe('/count?account=acc-till');
    }
    expect(openDialog()).toBe(dialog);
  });

  it('is not there without finanzen.einrichten', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    countTill(5000);
    const app = await renderApp({ path: '/?account=acc-till&year=2026' });
    await until(() => app.text().includes('T1-2026-0002'));
    expect(app.text()).not.toContain(de.closeBox.button);
  });
});
