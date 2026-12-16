import { describe, expect, it } from 'vitest';
import { createI18n } from './i18n';
import { fill } from './test/data';
import { FakeServer } from './test/fake-server';
import { answer, button, click, eventually, field, openDialog, plain, question, queryButton, renderApp, submit, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_MANAGE, RIGHT_READ } from './types';

const de = createI18n('de').t;
const Q_CONS = de('question.consideration');
const Q_OBL = de('question.member_obligation');

async function openEntry(path = '/') {
  const app = await renderApp({ path });
  await click(await eventually(() => button(app.container, 'Zuwendung erfassen')));
  return { app, d: openDialog() };
}

async function fillDonation(d: HTMLElement, donor: string, amount = '12,5') {
  await answerKind(d, 'Geld');
  await type(field<HTMLSelectElement>(d, 'Spender'), donor);
  await type(field(d, 'Betrag in Euro'), amount);
  await type(field<HTMLSelectElement>(d, 'Zahlart'), 'TRANSFER');
}

/** Picks the kind of the donation ("Geld" or "Sache"). */
async function answerKind(d: HTMLElement, label: 'Geld' | 'Sache') {
  await click([...question(d, de('donation.form.kind')).querySelectorAll('label')].find((l) => l.textContent?.trim() === label)?.querySelector('input'));
}

describe('entering a donation (R11)', () => {
  it('answers nothing beforehand and sends nothing unanswered; an external has no question on obligations', async () => {
    const server = new FakeServer();
    fill(server);
    const { app, d } = await openEntry();
    await fillDonation(d, 'donor-erika');
    expect(question(d, Q_CONS).querySelectorAll('input:checked')).toHaveLength(0);
    expect(() => question(d, Q_OBL)).toThrow();
    expect(d.textContent).toContain(de('donation.final'));
    // What "Ja" means stands at the question before anything is saved.
    expect(question(d, Q_CONS).textContent).toContain('Auch eine teilweise Gegenleistung');
    expect(question(d, Q_CONS).textContent).toContain('keine Zuwendungsbestätigung');
    await submit(d, 'Erfassen');
    expect(server.callsTo('POST', '/api/donations')).toHaveLength(0);
    const cons = question(d, Q_CONS);
    expect(cons.getAttribute('aria-invalid')).toBe('true');
    expect(cons.textContent).toContain('Bitte mit Ja oder Nein beantworten.');
    await answer(d, Q_CONS, false);
    await submit(d, 'Erfassen');
    await until(() => server.callsTo('POST', '/api/donations').length === 1);
    const body = server.callsTo('POST', '/api/donations')[0]!.body as Record<string, unknown>;
    expect(body).toEqual({ donor_id: 'donor-erika', received_on: '2026-11-24', amount_cents: 1250, method: 'TRANSFER', earmark: null, consideration: false });
    expect('member_obligation' in body).toBe(false);
    await until(() => app.text().includes('Zuwendung erfasst.'));
  });

  it('asks a member both questions; "ja" brings the notice of the README', async () => {
    for (const [cons, obl, notice] of [
      [true, false, 'sponsoring'],
      [false, true, 'member_obligation'],
    ] as const) {
      const server = new FakeServer();
      fill(server);
      const { app, d } = await openEntry();
      await fillDonation(d, 'donor-anna');
      expect(question(d, Q_OBL).querySelectorAll('input:checked')).toHaveLength(0);
      expect(question(d, Q_OBL).textContent).toContain(de('question.member_obligationHint'));
      await answer(d, Q_CONS, cons);
      await submit(d, 'Erfassen');
      expect(server.callsTo('POST', '/api/donations')).toHaveLength(0);
      expect(question(d, Q_OBL).getAttribute('aria-invalid')).toBe('true');
      await answer(d, Q_OBL, obl);
      await submit(d, 'Erfassen');
      await until(() => app.text().includes(de(`notice.${notice}`)));
      expect(server.callsTo('POST', '/api/donations')[0]!.body).toMatchObject({ consideration: cons, member_obligation: obl });
    }
  });

  it('refuses 0,005 €, a day in the future and a day before the retention period', async () => {
    const server = new FakeServer();
    fill(server);
    const { d } = await openEntry();
    await fillDonation(d, 'donor-erika', '0,005');
    await answer(d, Q_CONS, false);
    await submit(d, 'Erfassen');
    expect(d.textContent).toContain(de('donation.form.amountInvalid'));
    await type(field(d, 'Betrag in Euro'), '10');
    for (const day of ['2026-11-25', '2017-12-31']) {
      await type(field(d, 'Eingangstag'), day);
      await submit(d, 'Erfassen');
      expect(field(d, 'Eingangstag').getAttribute('aria-invalid')).toBe('true');
    }
    expect(server.callsTo('POST', '/api/donations')).toHaveLength(0);
    await type(field(d, 'Eingangstag'), '2018-01-01');
    await submit(d, 'Erfassen');
    await until(() => server.callsTo('POST', '/api/donations').length === 1);
  });

  it('enters a new donor on the way and comes back with it chosen', async () => {
    const server = new FakeServer();
    fill(server);
    const { app } = await openEntry();
    await click(button(openDialog(), 'Neuen Spender anlegen'));
    const d = openDialog();
    await click(d.querySelectorAll('input[type="radio"]')[1]);
    await type(field(d, 'Name'), 'Hans Neu');
    await submit(d, 'Anlegen');
    await until(() => server.donors.some((x) => x.name === 'Hans Neu'));
    await eventually(() => expect(field<HTMLSelectElement>(openDialog(), 'Spender').value).toBe(server.donors.at(-1)!.id));
    expect(app.text()).toContain(de('donation.title'));
  });
});

describe('cancelling a donation', () => {
  for (const wide of [false, true]) {
    it(`needs a reason, sends once and shows original and cancellation (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const server = new FakeServer();
      fill(server);
      const app = await renderApp({ path: '/' });
      const label = 'Zuwendung vom 15.03.2026 über 120,00 € stornieren';
      const find = () => [...app.container.querySelectorAll('button')].find((b) => plain(b.getAttribute('aria-label') ?? '') === label);
      await until(() => find() !== undefined);
      await click(find());
      const d = openDialog();
      await submit(d, 'Stornieren');
      expect(d.textContent).toContain(de('donations.cancelReasonMissing'));
      expect(server.callsTo('POST', /cancel/)).toHaveLength(0);
      await click(d.querySelectorAll('input[type="radio"]')[0]);
      let release!: () => void;
      server.hold = new Promise((r) => (release = r));
      await submit(d, 'Stornieren');
      await submit(d, 'Stornieren');
      server.hold = null;
      release();
      await until(() => app.text().includes('Zuwendung storniert. Für eine Korrektur jetzt neu erfassen.'));
      expect(server.callsTo('POST', '/api/donations/don-2/cancel')).toHaveLength(1);
      expect(server.callsTo('POST', '/api/donations/don-2/cancel')[0]!.body).toEqual({ reason: 'ENTRY_ERROR' });
      await until(() => app.text().includes('storniert') && app.text().includes('Storno: Erfassungsfehler'));
      expect(find()).toBeUndefined();
      expect(plain(app.text())).toContain('-120,00 €');
      // Only Anna's donation is left to cancel.
      expect([...app.container.querySelectorAll('button')].filter((b) => b.textContent === 'Stornieren')).toHaveLength(1);
    });
  }

  it.each([
    ['already_cancelled', 'Diese Zuwendung ist schon storniert.'],
    ['is_cancellation', 'Ein Storno lässt sich nicht stornieren.'],
    ['donation_receipted', 'Für diese Zuwendung gibt es schon eine gültige Bestätigung.'],
    ['already_proven', 'Für diese Zuwendung gibt es schon einen vereinfachten Nachweis; sie lässt sich weder bestätigen noch stornieren.'],
  ])('%s shows its text', async (code, text) => {
    const server = new FakeServer();
    fill(server);
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Erika Muster'));
    await click([...app.container.querySelectorAll('button')].find((b) => b.textContent === 'Stornieren'));
    const d = openDialog();
    await click(d.querySelectorAll('input[type="radio"]')[2]);
    server.failNext('POST', /cancel/, 409, code);
    await submit(d, 'Stornieren');
    await until(() => d.textContent?.includes(text) ?? false);
  });
});

describe('the list', () => {
  it('shows year, state, method and source; the year is in the address', async () => {
    const server = new FakeServer();
    fill(server);
    server.addDonation({ id: 'don-3', donor_id: 'donor-anna', received_on: '2025-06-01', amount_cents: 3000, consideration: true, receiptable: false, notice: 'sponsoring', source: 'IMPORT' });
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Erika Muster'));
    expect(app.text()).toContain('bestätigungsfähig');
    expect(app.text()).toContain('bar');
    expect(app.text()).not.toContain('30,00');
    await type(field<HTMLSelectElement>(app.container, 'Jahr'), '2025');
    await until(() => app.text().includes('Sponsoring – keine Bestätigung'));
    expect(app.text()).toContain('Import');
    expect(app.path()).toBe('/?year=2025');
    expect(queryButton(app.container, 'Zuwendung erfassen')).toBeDefined();
  });

  it('leads to the setup wizard while the setup is incomplete, without spenden.einrichten to the settings', async () => {
    const server = new FakeServer();
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Einrichtung unvollständig'));
    expect(app.container.querySelector('main a[href="/setup"]')?.textContent).toBe('Zur Einrichtung');
    expect(app.text()).toContain(de('banner.exemption.missing'));
    server.rights = [RIGHT_READ, RIGHT_MANAGE];
    const reader = await renderApp({ path: '/' });
    await until(() => reader.text().includes('Einrichtung unvollständig'));
    expect(reader.container.querySelector('main a[href="/settings"]')?.textContent).toBe('Zu den Einstellungen');
    expect(reader.container.querySelector('main a[href="/setup"]')).toBeNull();
  });
});
