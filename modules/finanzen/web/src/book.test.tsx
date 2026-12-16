import { describe, expect, it } from 'vitest';
import { book, chip, errorOf, fillSimple, kindRadio, openBook } from './test/book';
import { FakeServer } from './test/fake-server';
import { button, click, field, flush, plain, queryButton, type, until } from './test/helpers';

const posts = (s: FakeServer) => s.callsTo('POST', '/api/entries');

describe('area chip', () => {
  it('takes the area of the category, without one that of the account, and sends it', async () => {
    const server = new FakeServer();
    const app = await openBook();
    // The bank account suggests the non-profit area before any category.
    expect(chip(app.container).value).toBe('IDEELL');
    await fillSimple(app.container, { category: 'cat-bar' });
    expect(chip(app.container).value).toBe('WGB');
    await book(app.container);
    await until(() => posts(server).length === 1);
    expect(posts(server)[0]!.body).toEqual({
      kind: 'IN',
      account_id: 'acc-bank',
      booked_on: '2026-11-25',
      text: 'Beleg 17',
      lines: [{ area: 'WGB', category_id: 'cat-bar', cost_center_id: null, amount_cents: 1250 }],
    });
  });

  it('without category and account area it stays empty, nothing is sent and the error stands at the chip', async () => {
    const server = new FakeServer();
    const app = await openBook('/book?account=acc-cash');
    expect(chip(app.container).value).toBe('');
    await fillSimple(app.container, { category: '' });
    await book(app.container);
    expect(posts(server)).toEqual([]);
    expect(chip(app.container).getAttribute('aria-invalid')).toBe('true');
    expect(errorOf(chip(app.container))).toBe('Bitte einen Bereich wählen.');
    // The category fills it, and the error goes.
    await type(field<HTMLSelectElement>(app.container, 'Kategorie'), 'cat-fee');
    expect(chip(app.container).value).toBe('IDEELL');
    expect(chip(app.container).getAttribute('aria-invalid')).toBeNull();
  });

  it('keeps a choice by hand after a change of category', async () => {
    const server = new FakeServer();
    const app = await openBook();
    await fillSimple(app.container, { category: 'cat-fee' });
    await type(chip(app.container), 'ZB');
    await type(field<HTMLSelectElement>(app.container, 'Kategorie'), 'cat-bar');
    expect(chip(app.container).value).toBe('ZB');
    await book(app.container);
    await until(() => posts(server).length === 1);
    expect(posts(server)[0]!.body.lines[0].area).toBe('ZB');
  });

  it('every line of a split sends its own area, a transfer no lines', async () => {
    const server = new FakeServer();
    const app = await openBook();
    await click(kindRadio(app.container, 'Ausgabe'));
    await fillSimple(app.container, { amount: '20', text: 'Halle und Fest', category: 'cat-rent' });
    await click(button(app.container, 'Aufteilen'));
    await type(field(app.container, 'Betrag in Euro, Position 2'), '5,25');
    await type(field<HTMLSelectElement>(app.container, 'Kategorie, Position 2'), 'cat-misc');
    await type(chip(app.container, ', Position 2'), 'IDEELL');
    await type(field<HTMLSelectElement>(app.container, 'Kostenstelle (optional), Position 2'), 'cc-fest');
    expect(plain(app.text())).toContain('Summe: 25,25 €');
    await book(app.container);
    await until(() => posts(server).length === 1);
    expect(posts(server)[0]!.body.lines).toEqual([
      { area: 'ZB', category_id: 'cat-rent', cost_center_id: null, amount_cents: 2000 },
      { area: 'IDEELL', category_id: 'cat-misc', cost_center_id: 'cc-fest', amount_cents: 525 },
    ]);

    await click(button(app.container, 'Nächste Buchung'));
    await click(kindRadio(app.container, 'Umbuchung'));
    expect(app.container.querySelector('select[id] option[value="IDEELL"]')).toBeNull();
    await type(field<HTMLSelectElement>(app.container, 'Auf Konto'), 'acc-cash');
    await type(field(app.container, 'Betrag in Euro'), '50');
    await type(field(app.container, 'Text'), 'Wechselgeld');
    await book(app.container);
    await until(() => posts(server).length === 2);
    expect(posts(server)[1]!.body).toEqual({
      kind: 'TRANSFER',
      account_id: 'acc-bank',
      booked_on: '2026-11-25',
      text: 'Wechselgeld',
      to_account_id: 'acc-cash',
      amount_cents: 5000,
    });
  });

  it('offers only the categories of the direction', async () => {
    new FakeServer();
    const app = await openBook();
    const names = () => [...field<HTMLSelectElement>(app.container, 'Kategorie').options].map((o) => o.value).filter(Boolean);
    expect(names()).toEqual(['cat-fee', 'cat-bar', 'cat-misc']);
    await click(kindRadio(app.container, 'Ausgabe'));
    expect(names()).toEqual(['cat-rent', 'cat-misc']);
  });
});

describe('booking', () => {
  it.each([
    ['', 'Bitte einen Betrag eingeben.'],
    ['0', 'Der Betrag muss größer als 0 sein.'],
    ['0,005', 'Bitte einen Betrag in Euro mit höchstens zwei Nachkommastellen eingeben, z. B. 12,50.'],
  ])('amount %j stops at the field', async (amount, text) => {
    const server = new FakeServer();
    const app = await openBook();
    await fillSimple(app.container, { amount });
    await book(app.container);
    const input = field(app.container, 'Betrag in Euro');
    expect(posts(server)).toEqual([]);
    expect(input.getAttribute('aria-invalid')).toBe('true');
    expect(errorOf(input)).toBe(text);
    await until(() => document.activeElement === input);
  });

  it('a day after today stops at the field', async () => {
    const server = new FakeServer();
    const app = await openBook();
    await fillSimple(app.container);
    const day = field(app.container, 'Tag');
    expect(day.value).toBe('2026-11-25');
    expect(day.max).toBe('2026-11-25');
    await type(day, '2026-11-26');
    await book(app.container);
    expect(posts(server)).toEqual([]);
    expect(errorOf(day)).toBe('Der Tag darf nicht in der Zukunft liegen.');
  });

  it('a split books the sum and takes at most 20 lines', async () => {
    const server = new FakeServer();
    const app = await openBook();
    await fillSimple(app.container, { amount: '1' });
    await click(button(app.container, 'Aufteilen'));
    for (let i = 3; i <= 20; i++) await click(button(app.container, 'Position hinzufügen'));
    expect(app.container.querySelectorAll('ol > li')).toHaveLength(20);
    expect(button(app.container, 'Position hinzufügen').hasAttribute('disabled')).toBe(true);
    expect(app.text()).toContain('Höchstens 20 Positionen je Buchung.');
    for (let i = 2; i <= 20; i++) {
      await type(field(app.container, `Betrag in Euro, Position ${i}`), '1');
      await type(field<HTMLSelectElement>(app.container, `Kategorie, Position ${i}`), 'cat-fee');
    }
    expect(plain(app.text())).toContain('Summe: 20,00 €');
    await book(app.container);
    await until(() => posts(server).length === 1);
    expect(posts(server)[0]!.body.lines).toHaveLength(20);
    expect(posts(server)[0]!.body.lines.reduce((s: number, l: { amount_cents: number }) => s + l.amount_cents, 0)).toBe(2000);
  });

  it('after 201 the number stands large, for a transfer both', async () => {
    new FakeServer();
    const app = await openBook();
    await fillSimple(app.container);
    await book(app.container);
    await until(() => app.text().includes('Gebucht'));
    expect(app.container.querySelector('.text-display-small')?.textContent).toBe('K1-2026-0001');
    expect(button(app.container, 'Zum Kassenbuch').getAttribute('href')).toBe('/?account=acc-bank&year=2026');
    await click(button(app.container, 'Nächste Buchung'));
    await click(kindRadio(app.container, 'Umbuchung'));
    await type(field<HTMLSelectElement>(app.container, 'Auf Konto'), 'acc-cash');
    await type(field(app.container, 'Betrag in Euro'), '20');
    await type(field(app.container, 'Text'), 'In die Kasse');
    await book(app.container);
    await until(() => app.text().includes('Gebucht'));
    expect([...app.container.querySelectorAll('.text-display-small')].map((e) => e.textContent)).toEqual(['K1-2026-0002', 'B1-2026-0001']);
    expect(app.text()).toContain('Umbuchung hinaus');
    expect(app.text()).toContain('Umbuchung herein');
  });

  it.each([
    ['cash_negative', { day: '2026-11-20' }, 'Die Barkasse wäre am 20.11.2026 im Minus.'],
    ['year_not_open', {}, 'Für dieses Jahr ist noch kein Geschäftsjahr eröffnet.'],
    ['year_closed', {}, 'Das Geschäftsjahr ist abgeschlossen.'],
    ['account_inactive', {}, 'Das Konto ist stillgelegt.'],
    ['category_inactive', {}, 'Die Kategorie ist stillgelegt.'],
    ['restore_unconfirmed', {}, 'Nach einer Wiederherstellung ist das Buchen gesperrt'],
  ])('%s shows its text', async (code, extra, text) => {
    const server = new FakeServer();
    server.failNext('POST', /^\/api\/entries$/, 409, code, extra);
    const app = await openBook();
    await fillSimple(app.container);
    await book(app.container);
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')!.textContent).toContain(text);
    expect(app.text()).not.toContain('Gebucht');
  });

  it('sends exactly once and locks the buttons while it runs', async () => {
    const server = new FakeServer();
    const app = await openBook();
    await fillSimple(app.container);
    let release!: () => void;
    server.hold = new Promise((r) => (release = r));
    const submit = button(app.container, 'Buchen');
    await click(submit);
    await click(submit);
    expect(submit.hasAttribute('disabled')).toBe(true);
    expect(button(app.container, 'Als Entwurf speichern').hasAttribute('disabled')).toBe(true);
    server.hold = null;
    release();
    await until(() => app.text().includes('Gebucht'));
    expect(posts(server)).toHaveLength(1);
  });

  it('the text keeps the hint about members', async () => {
    new FakeServer();
    const app = await openBook();
    expect(errorOf(field(app.container, 'Text'))).toBe('');
    expect(app.text()).toContain('Für Mitglieder genügt die Belegnummer; Einzelheiten stehen in Beiträge, Spenden, Ehrenamt.');
    expect(field(app.container, 'Betrag in Euro').getAttribute('inputmode')).toBe('decimal');
    expect(queryButton(app.container, 'Hilfe')?.getAttribute('href')).toBe('https://verein.example/hilfe/finanzen#buchen');
    await flush();
  });
});
