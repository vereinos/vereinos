import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { fillCollect } from './test/data';
import { charge, FakeServer } from './test/fake-server';
import { button, click, controls, field, queryButton, renderApp, submit, type, until } from './test/helpers';
import { RIGHT_READ } from './types';

const plain = (s: string) => s.replace(/\s/g, ' ');
const ANNA_2027 = '/item?member=m-anna&fee_type=ft-erw&period=2027';

/** The open dialog. */
function dialog(root: ParentNode): HTMLElement {
  const d = root.querySelector<HTMLElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** Anna owes 120,00 € for 2027 and paid 20,00 € of it. */
function open(server: FakeServer) {
  const c = charge('c-1', 'm-anna', '2027', 12000);
  c.payments.push({ id: 'p-1', charge_id: 'c-1', amount_cents: 2000, paid_on: '2027-02-01', method: 'TRANSFER', note: null, created_at: '2027-02-02T08:00:00.000Z' });
  server.charges = [c];
}

/** Revision 1 (cancelled), its cancellation and revision 2 of 90,00 €, current. */
function corrected(server: FakeServer) {
  server.charges = [
    charge('c-1', 'm-anna', '2027', 12000, { cancelled: true, reduction: { name: 'Schüler', kind: 'PERCENT', value: 50 }, base_cents: 24000 }),
    charge('c-2', 'm-anna', '2027', -12000, { cancels_charge_id: 'c-1' }),
    charge('c-3', 'm-anna', '2027', 9000, { revision: 2 }),
  ];
}

/** Anna paid 120,00 € on 2027, which is all cancelled: 120,00 € credit. Open: 2028 (120,00 €) and 2029 (50,00 €); Bernd 2028. */
function credit(server: FakeServer) {
  const c = charge('c-1', 'm-anna', '2027', 12000, { cancelled: true });
  c.payments.push({ id: 'p-1', charge_id: 'c-1', amount_cents: 12000, paid_on: '2027-02-01', method: 'CASH', note: null, created_at: '2027-02-02T08:00:00.000Z' });
  server.charges = [
    c,
    charge('c-2', 'm-anna', '2027', -12000, { cancels_charge_id: 'c-1' }),
    charge('c-3', 'm-anna', '2028', 12000),
    charge('c-4', 'm-anna', '2029', 5000),
    charge('c-5', 'm-bernd', '2028', 12000),
  ];
}

async function openItem(path = ANNA_2027) {
  const app = await renderApp({ path });
  await until(() => app.text().includes('Verlauf'));
  return app;
}

/** Fills the fields and goes to the questions. */
async function toQuestion(app: { container: HTMLElement }) {
  await submit(dialog(app.container), 'Weiter');
}

describe('item page', () => {
  it('shows the head, the balance and the timeline with cancellation, reduction and payments', async () => {
    const server = new FakeServer();
    corrected(server);
    server.charges[2]!.payments.push({ id: 'p-9', charge_id: 'c-3', amount_cents: 3000, paid_on: '2027-03-01', method: 'OFFSET', note: 'aus 2026', created_at: '' });
    const app = await openItem();
    const text = plain(app.text());
    expect(app.container.querySelector('h1')?.textContent).toBe('Anna Ahorn');
    expect(text).toContain('Erwachsene · Hauptverein · 2027');
    expect(text).toContain('Soll90,00 €Ist30,00 €Saldo60,00 €Fällig am31.01.2027');
    expect(text).toContain('Posten, Fassung 1storniert');
    expect(text).toContain('Grundbetrag240,00 €ErmäßigungSchüler (50 %)Betrag120,00 €');
    expect(text).toContain('Storno zu Fassung 1');
    expect(text).toContain('Posten, Fassung 2');
    expect(text).toContain('Verrechnung, 01.03.202730,00 €aus 2026');
    expect(text).not.toContain('Noch keine Zahlung');
    expect(server.callsTo('GET', /^\/api\/charge-history/)[0]!.path).toBe('/api/charge-history?member=m-anna&fee_type_id=ft-erw&period=2027');
    expect(app.container.querySelector('a[target="_blank"]')?.getAttribute('href')).toBe('https://verein.example/hilfe/beitraege#zahlungen');
  });

  it('says "Noch keine Zahlung", "gelöschtes Mitglied" and the hint of a held member', async () => {
    const server = new FakeServer();
    server.charges = [charge('c-1', 'm-gone', '2027', 12000)];
    server.held = ['m-gone'];
    const app = await openItem('/item?member=m-gone&fee_type=ft-erw&period=2027');
    expect(app.container.querySelector('h1')?.textContent).toBe('gelöschtes Mitglied');
    expect(app.text()).toContain('Noch keine Zahlung');
    expect(app.text()).toContain('nicht mehr korrigieren');
    // Held: settle, cancel, but no correction.
    expect(queryButton(app.container, 'Fassung 1 korrigieren')).toBeUndefined();
    expect(queryButton(app.container, 'Fassung 1 stornieren')).toBeDefined();
  });

  it('a key without charges is not found', async () => {
    new FakeServer();
    const app = await renderApp({ path: '/item?member=m-anna&fee_type=ft-erw&period=2030' });
    await until(() => app.text().includes('Diesen Posten gibt es nicht'));
  });
});

describe('payment', () => {
  it('sends the current charge, 12,50 as 1250, day, method and note after the question; the history shows it', async () => {
    const server = new FakeServer();
    open(server);
    const app = await openItem();
    await click(button(app.container, 'Zahlung erfassen'));
    const d = dialog(app.container);
    expect(field(d, 'Betrag in Euro').value).toBe('100,00');
    expect(field(d, 'Zahltag').value).toBe('2026-11-23');
    expect(plain(d.textContent ?? '')).toContain('Vom 01.01.2000 bis 23.11.2027');
    await type(field(d, 'Betrag in Euro'), '12,50');
    await type(field<HTMLSelectElement>(d, 'Zahlart'), 'CASH');
    await type(field<HTMLTextAreaElement>(d, 'Notiz (freiwillig)'), 'Sommerfest');
    expect(d.textContent).toContain('10 von 200 Zeichen');
    await toQuestion(app);
    expect(plain(dialog(app.container).textContent ?? '')).toContain(
      'Zahlung 12,50 € bar am 23.11.2026 für Anna Ahorn, Erwachsene 2027 erfassen? Zahlungen lassen sich danach nicht ändern, nur ausgleichen.',
    );
    expect(server.callsTo('POST', '/api/payments')).toHaveLength(0);
    await click(button(dialog(app.container), 'Erfassen'));
    await until(() => app.container.querySelector('dialog[open]') === null);
    expect(server.callsTo('POST', '/api/payments').map((c) => c.body)).toEqual([
      { charge_id: 'c-1', amount_cents: 1250, paid_on: '2026-11-23', method: 'CASH', note: 'Sommerfest' },
    ]);
    await until(() => plain(app.text()).includes('Saldo87,50 €'));
    expect(plain(app.text())).toContain('bar, 23.11.202612,50 €Sommerfest');
  });

  it.each([
    ['a note over 200 characters', 'note', 'x'.repeat(201), 'Höchstens 200 Zeichen'],
    ['a day before 2000', 'day', '1999-12-31', 'Wähle einen Tag vom 01.01.2000 bis 23.11.2027.'],
    ['a day after today + 1 year', 'day', '2027-11-24', 'Wähle einen Tag vom 01.01.2000 bis 23.11.2027.'],
    ['no amount', 'amount', '0', 'Gib einen Betrag von 0,01 € bis 100.000,00 € ein'],
    ['too much', 'amount', '100000,01', 'Gib einen Betrag von 0,01 € bis 100.000,00 € ein'],
  ])('refuses %s before sending', async (_, which, value, text) => {
    const server = new FakeServer();
    open(server);
    const app = await openItem();
    await click(button(app.container, 'Zahlung erfassen'));
    const d = dialog(app.container);
    const label = { note: 'Notiz (freiwillig)', day: 'Zahltag', amount: 'Betrag in Euro' }[which]!;
    await type(field<HTMLInputElement>(d, label), value);
    await toQuestion(app);
    expect(plain(dialog(app.container).textContent ?? '')).toContain(text);
    expect(queryButton(dialog(app.container), 'Erfassen')).toBeUndefined();
    expect(server.callsTo('POST', '/api/payments')).toHaveLength(0);
  });

  it('400 invalid from the server names the bounds in the dialog', async () => {
    const server = new FakeServer();
    open(server);
    server.failNext('POST', /^\/api\/payments$/, 400, 'invalid');
    const app = await openItem();
    await click(button(app.container, 'Zahlung erfassen'));
    await toQuestion(app);
    await click(button(dialog(app.container), 'Erfassen'));
    await until(() => plain(app.text()).includes('Betrag 0,01 € bis 100.000,00 €, Zahltag vom 01.01.2000 bis 23.11.2027, Notiz höchstens 200 Zeichen'));
    expect(app.container.querySelector('dialog[open]')).not.toBeNull();
  });

  it('a day after today asks once more', async () => {
    const server = new FakeServer();
    open(server);
    const app = await openItem();
    await click(button(app.container, 'Zahlung erfassen'));
    await type(field(dialog(app.container), 'Zahltag'), '2026-12-01');
    await toQuestion(app);
    expect(plain(dialog(app.container).textContent ?? '')).toContain('Der Zahltag 01.12.2026 liegt in der Zukunft.');
    await click(button(dialog(app.container), 'Ja, Datum stimmt'));
    expect(plain(dialog(app.container).textContent ?? '')).toContain('am 01.12.2026 für Anna Ahorn');
    expect(server.callsTo('POST', '/api/payments')).toHaveLength(0);
    await click(button(dialog(app.container), 'Erfassen'));
    await until(() => server.callsTo('POST', '/api/payments').length === 1);
    expect(server.callsTo('POST', '/api/payments')[0]!.body).toMatchObject({ paid_on: '2026-12-01' });
  });

  it('there is no payment without anything open', async () => {
    const server = new FakeServer();
    server.charges = [charge('c-1', 'm-anna', '2027', 0)];
    const app = await openItem();
    expect(queryButton(app.container, 'Zahlung erfassen')).toBeUndefined();
    expect(app.text()).toContain('Nichts offen: Der Posten ist ausgeglichen, darum gibt es keine Zahlung zu erfassen.');
  });

  it('the dialog keeps its charge and its text when a 409 reloads a history without anything open', async () => {
    const server = new FakeServer();
    open(server);
    const app = await openItem();
    await click(button(app.container, 'Zahlung erfassen'));
    await toQuestion(app);
    // Meanwhile someone else paid the rest.
    server.charges[0]!.payments.push({ id: 'p-2', charge_id: 'c-1', amount_cents: 10000, paid_on: '2027-02-03', method: 'CASH', note: null, created_at: '' });
    server.failNext('POST', /^\/api\/payments$/, 409, 'conflict');
    await click(button(dialog(app.container), 'Erfassen'));
    await until(() => plain(app.text()).includes('Saldo0,00 €'));
    expect(queryButton(app.container, 'Zahlung erfassen')).toBeUndefined();
    expect(app.container.querySelector('dialog[open]')).not.toBeNull();
    expect(dialog(app.container).querySelector('[role="alert"]')?.textContent).toContain('Jemand anderes hat das gerade geändert.');
  });
});

describe('cancellation and correction', () => {
  it('offers a correction only at the highest revision not cancelled, a cancellation at no cancellation and no cancelled charge', async () => {
    const server = new FakeServer();
    corrected(server);
    const app = await openItem();
    expect(queryButton(app.container, 'Fassung 2 stornieren')).toBeDefined();
    expect(queryButton(app.container, 'Fassung 2 korrigieren')).toBeDefined();
    expect(queryButton(app.container, 'Fassung 1 stornieren')).toBeUndefined();
    expect(queryButton(app.container, 'Fassung 1 korrigieren')).toBeUndefined();
    expect(app.container.querySelectorAll('button[aria-label$="stornieren"]')).toHaveLength(1);
  });

  it('cancels only after the question, once on a double click', async () => {
    const server = new FakeServer();
    corrected(server);
    const app = await openItem();
    await click(button(app.container, 'Fassung 2 stornieren'));
    expect(plain(dialog(app.container).textContent ?? '')).toContain('Fassung 2 über 90,00 € von Anna Ahorn, Erwachsene 2027 stornieren?');
    expect(dialog(app.container).textContent).not.toContain('Danach hat der Posten');
    expect(server.callsTo('POST', /cancel$/)).toHaveLength(0);
    const yes = button(dialog(app.container), 'Stornieren');
    await act(async () => {
      yes.click();
      yes.click();
    });
    await until(() => app.container.querySelector('dialog[open]') === null);
    expect(server.callsTo('POST', /cancel$/).map((c) => c.path)).toEqual(['/api/charges/c-3/cancel']);
    await until(() => app.text().includes('Storno zu Fassung 2'));
  });

  it('names the credit a cancellation leaves of what was paid', async () => {
    const server = new FakeServer();
    open(server);
    const app = await openItem();
    await click(button(app.container, 'Fassung 1 stornieren'));
    expect(plain(dialog(app.container).textContent ?? '')).toContain('Danach hat der Posten 20,00 € Guthaben, das du verrechnen oder erstatten kannst.');
  });

  it('corrects only after the question, once on a double click, with amount and due day', async () => {
    const server = new FakeServer();
    corrected(server);
    const app = await openItem();
    await click(button(app.container, 'Fassung 2 korrigieren'));
    const d = dialog(app.container);
    expect(d.textContent).toContain('ein Storno dieses Postens und ein neuer Posten mit dem neuen Betrag, ohne Ermäßigung');
    expect(field(d, 'Neuer Betrag in Euro').value).toBe('90,00');
    await type(field(d, 'Neuer Betrag in Euro'), '80');
    await type(field(d, 'Neue Fälligkeit (freiwillig)'), '2027-03-31');
    await toQuestion(app);
    expect(plain(dialog(app.container).textContent ?? '')).toContain('Anna Ahorn, Erwachsene 2027 auf 80,00 € korrigieren, fällig am 31.03.2027?');
    expect(server.callsTo('POST', /correct$/)).toHaveLength(0);
    const yes = button(dialog(app.container), 'Korrigieren');
    await act(async () => {
      yes.click();
      yes.click();
    });
    await until(() => app.container.querySelector('dialog[open]') === null);
    expect(server.callsTo('POST', /correct$/).map((c) => [c.path, c.body])).toEqual([['/api/charges/c-3/correct', { amount_cents: 8000, due_on: '2027-03-31' }]]);
    await until(() => app.text().includes('Posten, Fassung 3'));
  });

  it('refuses a due day after two years past the period and an amount below 0', async () => {
    const server = new FakeServer();
    corrected(server);
    const app = await openItem();
    await click(button(app.container, 'Fassung 2 korrigieren'));
    const d = dialog(app.container);
    await type(field(d, 'Neuer Betrag in Euro'), '-1');
    await type(field(d, 'Neue Fälligkeit (freiwillig)'), '2030-01-01');
    await toQuestion(app);
    const text = plain(dialog(app.container).textContent ?? '');
    expect(text).toContain('Gib einen Betrag von 0,00 € bis 100.000,00 € ein');
    expect(text).toContain('Wähle einen Tag vom 01.01.2000 bis 31.12.2029.');
  });

  it.each([
    ['cancel', 'already_cancelled', 'Dieser Posten ist schon storniert.'],
    ['cancel', 'is_cancellation', 'Ein Storno lässt sich weder stornieren noch korrigieren'],
    ['correct', 'not_latest', 'Korrigieren geht nur an der neuesten Fassung'],
    ['correct', 'member_held', 'Das Mitglied ist im Verein gelöscht. Seine Posten lassen sich noch stornieren'],
  ] as const)('%s: 409 %s has its own text, the history loads anew, the dialog stays', async (what, code, text) => {
    const server = new FakeServer();
    corrected(server);
    const app = await openItem();
    const loads = server.callsTo('GET', /^\/api\/charge-history/).length;
    server.failNext('POST', new RegExp(`/${what}$`), 409, code);
    if (what === 'cancel') {
      await click(button(app.container, 'Fassung 2 stornieren'));
      await click(button(dialog(app.container), 'Stornieren'));
    } else {
      await click(button(app.container, 'Fassung 2 korrigieren'));
      await toQuestion(app);
      await click(button(dialog(app.container), 'Korrigieren'));
    }
    await until(() => plain(app.text()).includes(text));
    await until(() => server.callsTo('GET', /^\/api\/charge-history/).length > loads);
    expect(app.container.querySelector('dialog[open]')).not.toBeNull();
  });
});

describe('credit', () => {
  it('offsets against an open item of the same member only, filled with min(credit, open)', async () => {
    const server = new FakeServer();
    credit(server);
    const app = await openItem();
    expect(plain(app.text())).toContain('Guthaben 120,00 €: verrechnen oder erstatten.');
    expect(queryButton(app.container, 'Zahlung erfassen')).toBeUndefined();
    await click(button(app.container, 'Verrechnen'));
    await until(() => dialog(app.container).querySelector('select') !== null);
    const d = dialog(app.container);
    expect(server.callsTo('GET', /^\/api\/open-items/).at(-1)!.path).toBe('/api/open-items?state=open&member=m-anna&limit=500');
    const target = field<HTMLSelectElement>(d, 'Mit offenem Posten');
    expect([...target.options].map((o) => plain(o.textContent ?? ''))).toEqual(['Erwachsene 2028, offen 120,00 €', 'Erwachsene 2029, offen 50,00 €']);
    expect(field(d, 'Betrag in Euro').value).toBe('120,00');
    await type(target, 'c-4');
    expect(field(d, 'Betrag in Euro').value).toBe('50,00');
    await toQuestion(app);
    expect(plain(dialog(app.container).textContent ?? '')).toContain('50,00 € Guthaben von Anna Ahorn, Erwachsene 2027 mit Erwachsene 2029, offen 50,00 € verrechnen, mit Datum 23.11.2026?');
    await click(button(dialog(app.container), 'Verrechnen'));
    await until(() => app.container.querySelector('dialog[open]') === null);
    // All of 2027 is cancelled: the credit is booked from the highest revision that is no cancellation.
    expect(server.callsTo('POST', '/api/offsets').map((c) => c.body)).toEqual([{ from_charge_id: 'c-1', to_charge_id: 'c-4', amount_cents: 5000 }]);
    await until(() => plain(app.text()).includes('Saldo-70,00 €'));
  });

  it('refunds at most the credit', async () => {
    const server = new FakeServer();
    credit(server);
    const app = await openItem();
    await click(button(app.container, 'Erstatten'));
    const d = dialog(app.container);
    expect(field(d, 'Betrag in Euro').value).toBe('120,00');
    await type(field(d, 'Betrag in Euro'), '120,01');
    await toQuestion(app);
    expect(plain(dialog(app.container).textContent ?? '')).toContain('Gib einen Betrag von 0,01 € bis 120,00 € ein');
    await type(field(dialog(app.container), 'Betrag in Euro'), '100');
    await toQuestion(app);
    expect(plain(dialog(app.container).textContent ?? '')).toContain('100,00 € am 23.11.2026 an Anna Ahorn, Erwachsene 2027 erstatten?');
    await click(button(dialog(app.container), 'Erstatten'));
    await until(() => server.callsTo('POST', '/api/refunds').length === 1);
    expect(server.callsTo('POST', '/api/refunds')[0]!.body).toEqual({ charge_id: 'c-1', amount_cents: 10000, paid_on: '2026-11-23' });
  });

  it.each([
    ['offset', 'insufficient', 'So viel lässt sich nicht verrechnen'],
    ['offset', 'different_members', 'Verrechnen geht nur zwischen Posten desselben Mitglieds.'],
    ['refund', 'insufficient', 'So viel Guthaben gibt es nicht mehr.'],
  ] as const)('%s: 409 %s has its own text', async (what, code, text) => {
    const server = new FakeServer();
    credit(server);
    const app = await openItem();
    server.failNext('POST', new RegExp(`/api/${what}s$`), 409, code);
    await click(button(app.container, what === 'offset' ? 'Verrechnen' : 'Erstatten'));
    await until(() => dialog(app.container).querySelector('input') !== null);
    expect(dialog(app.container).textContent).toContain('Verrechnen: Das Guthaben bleibt im Verein und deckt einen offenen Posten. Erstatten: Das Geld geht an das Mitglied zurück.');
    await toQuestion(app);
    await click(button(dialog(app.container), what === 'offset' ? 'Verrechnen' : 'Erstatten'));
    await until(() => plain(app.text()).includes(text));
    expect(app.container.querySelector('dialog[open]')).not.toBeNull();
  });

  it.each(['offset', 'refund'] as const)('%s: the dialog stays with its text when the credit is gone after a 409', async (what) => {
    const server = new FakeServer();
    credit(server);
    const app = await openItem();
    await click(button(app.container, what === 'offset' ? 'Verrechnen' : 'Erstatten'));
    await until(() => dialog(app.container).querySelector('input') !== null);
    await toQuestion(app);
    // Meanwhile someone else refunded all of the credit.
    server.charges[0]!.payments.push({ id: 'p-2', charge_id: 'c-1', amount_cents: -12000, paid_on: '2026-11-20', method: 'REFUND', note: null, created_at: '' });
    const loads = server.callsTo('GET', /^\/api\/charge-history/).length;
    server.failNext('POST', new RegExp(`/api/${what}s$`), 409, 'insufficient');
    await click(button(dialog(app.container), what === 'offset' ? 'Verrechnen' : 'Erstatten'));
    await until(() => server.callsTo('GET', /^\/api\/charge-history/).length > loads);
    await until(() => plain(app.text()).includes('Saldo0,00 €'));
    expect(plain(dialog(app.container).textContent ?? '')).toContain(what === 'offset' ? 'So viel lässt sich nicht verrechnen' : 'So viel Guthaben gibt es nicht mehr.');
  });

  it('without an open item there is nothing to offset against', async () => {
    const server = new FakeServer();
    credit(server);
    server.charges = server.charges.filter((c) => c.period === '2027');
    const app = await openItem();
    await click(button(app.container, 'Verrechnen'));
    await until(() => app.text().includes('Dieses Mitglied hat keinen offenen Posten.'));
    expect((button(dialog(app.container), 'Weiter') as HTMLButtonElement).disabled).toBe(true);
  });
});

describe('rights on the item page', () => {
  it('with only beitraege.lesen the history shows, no booking', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ];
    corrected(server);
    server.charges.push(charge('c-9', 'm-anna', '2028', 12000));
    const app = await openItem();
    expect(app.text()).toContain('Posten, Fassung 2');
    for (const name of ['Zahlung erfassen', 'Fassung 2 stornieren', 'Fassung 2 korrigieren', 'Stornieren', 'Korrigieren', 'Verrechnen', 'Erstatten']) {
      expect(queryButton(app.container, name), name).toBeUndefined();
    }

    const credited = new FakeServer();
    credited.rights = [RIGHT_READ];
    credit(credited);
    const app2 = await openItem();
    expect(plain(app2.text())).toContain('Guthaben 120,00 €');
    for (const name of ['Verrechnen', 'Erstatten']) expect(controls(app2.container)).not.toContain(name);
  });

  it('without a right: Kein Zugriff', async () => {
    const server = new FakeServer();
    server.rights = [];
    corrected(server);
    const app = await renderApp({ path: ANNA_2027 });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(server.callsTo('GET', /^\/api\/charge-history/)).toHaveLength(0);
  });
});

describe('returns on items', () => {
  /** Anna's 2026 came back (AM04) after the debit; the bank fee of 3,50 € is a charge of its own. */
  function returned(server: FakeServer) {
    const c = charge('c-1', 'm-anna', '2026', 12000);
    c.payments.push(
      { id: 'p-1', charge_id: 'c-1', amount_cents: 12000, paid_on: '2026-11-26', method: 'DEBIT', note: null, created_at: '2026-11-26T08:00:00.000Z' },
      { id: 'p-2', charge_id: 'c-1', amount_cents: -12000, paid_on: '2026-12-03', method: 'RETURN', return_reason: 'AM04', note: null, created_at: '2026-12-03T08:00:00.000Z' },
    );
    server.charges = [c, charge('c-fee', 'm-anna', '2026', 350, { fee_type_id: 'rf:item-1', kind: 'return_fee', due_on: '2026-12-03' })];
  }

  it('a payment RETURN names code and short text', async () => {
    const server = new FakeServer();
    returned(server);
    const app = await openItem('/item?member=m-anna&fee_type=ft-erw&period=2026');
    const text = plain(app.text());
    expect(text).toContain('Lastschrift, 26.11.2026120,00 €');
    expect(text).toContain('Rücklastschrift, 03.12.2026 (AM04 – Konto nicht gedeckt)-120,00 €');
  });

  it('the bank fee of a return is called so on /item and in the Sollliste', async () => {
    const server = new FakeServer();
    returned(server);
    const app = await openItem('/item?member=m-anna&fee_type=rf%3Aitem-1&period=2026');
    expect(plain(app.text())).toContain('Bankgebühr Rücklastschrift · Hauptverein · 2026');
    expect(app.text()).not.toContain('unbekannte Beitragsart');

    const list = await renderApp({ path: '/?period=2026' });
    await until(() => list.text().includes('3,50'));
    expect(list.text()).toContain('Bankgebühr Rücklastschrift');
    expect(list.text()).not.toContain('unbekannte Beitragsart');
  });

  it('a mandate made invalid by a return shows its status', async () => {
    const server = new FakeServer();
    fillCollect(server);
    Object.assign(server.mandates[0]!, { status: 'INVALID', ended_on: '2026-12-03', expires_on: null });
    for (const path of ['/mandates?status=all', '/mandate?id=mandate-1']) {
      const app = await renderApp({ path });
      await until(() => app.text().includes('ungültig (nicht autorisiert/Konto erloschen)'));
    }
  });
});
