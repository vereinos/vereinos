import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { BUILTIN_PRODUCTS, FakeServer, stockItem, stockMovement, treatmentProduct } from './test/fake-server';
import { button, click, controls, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import { RIGHT_READ, type StockItem } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

const NOW = new Date('2026-11-02T09:00:00.000Z');
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

const MINE = treatmentProduct();
const ITEM = stockItem({ id: 'si-ml', name: 'Oxalsäure 3,5 %', unit: 'ml', treatmentProductId: MINE.id });
const POWDER = stockItem({ id: 'si-g', name: 'Varroxal', unit: 'g', treatmentProductId: BUILTIN_PRODUCTS[1]!.id, withdrawalPeriodDays: null });

/** The open <dialog>; a closed one is not there for a person. */
function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** The text a control points at with aria-describedby. */
function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? id.split(' ').map((x) => document.getElementById(x)?.textContent ?? '').join(' ') : undefined;
}

/** The card of an item, by its name. */
function card(root: ParentNode, name: string): HTMLElement {
  const h = [...root.querySelectorAll('h3')].find((e) => e.textContent === name);
  const li = h?.closest('li');
  if (!li) throw new Error(`no card "${name}"`);
  return li;
}

/** The select of the unit the minimum is typed in. */
function minUnit(root: ParentNode, name = 'Einheit des Mindestbestands'): HTMLSelectElement {
  return field<HTMLSelectElement>(root, name);
}

function groups(select: HTMLSelectElement) {
  return Object.fromEntries([...select.querySelectorAll('optgroup')].map((g) => [g.label, [...g.querySelectorAll('option')].map((o) => o.text)]));
}

function seed(server: FakeServer, items: StockItem[] = [{ ...ITEM }]) {
  server.treatmentProducts = [{ ...MINE }];
  server.stockItems = items;
}

describe('the stock page', () => {
  it('adds an item from the catalog with withdrawal period 0; the list shows it with stock 0', async () => {
    const server = new FakeServer().install();
    seed(server, []);
    const app = await renderApp({ path: '/inventory' });
    expect(server.calls()).toContain('GET /api/inventory/items');
    expect(app.text()).toContain('Lager');
    expect(app.text()).toContain('Noch nichts im Lager.');
    expect(controls(app.container).filter((n) => n === 'Posten anlegen')).toHaveLength(1);
    await click(button(app.container, 'Posten anlegen'));
    const d = dialog();
    // The category comes first; without it nothing goes.
    expect(() => field(d, 'Aus dem Katalog')).toThrow();
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Bitte ausfüllen.');
    await type(field<HTMLSelectElement>(d, 'Kategorie'), 'TREATMENT');
    expect(field(d, 'Aus dem Katalog').checked).toBe(true);
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Bitte ausfüllen.');
    expect(server.sent).toEqual([]);

    await type(field<HTMLSelectElement>(d, 'Zugelassenes Mittel'), 'formivar-60');
    expect(field(d, 'Name').value).toBe('Formivar 60 % ad us. vet.');
    expect(d.textContent).toContain('Einheit aus dem Katalog: ml');
    expect(d.textContent).toContain('Die Wartezeit steht in der Packungsbeilage.');
    expect(d.textContent).toContain(
      'Quelle: Zugelassene Varroazide für Bienen in Deutschland, Universität Leipzig, Veterinärmedizinische Fakultät / VETIDATA, Stand 05.10.2023',
    );
    await type(field(d, 'Wartezeit in Tagen (optional)'), '366');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Bitte eine ganze Zahl von 0 bis 365 angeben');
    await type(field(d, 'Wartezeit in Tagen (optional)'), '0');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/inventory/items')).toEqual({
      name: 'Formivar 60 % ad us. vet.',
      category: 'TREATMENT',
      unit: 'ml',
      catalogId: 'formivar-60',
      withdrawalPeriodDays: 0,
    });
    expect(document.querySelector('dialog[open]')).toBeNull();
    const c = card(app.container, 'Formivar 60 % ad us. vet.');
    expect(c.textContent).toContain('Bestand: 0 ml');
    expect(c.textContent).toContain('Wartezeit 0 Tage · Noch keine Bewegung');
    expect(c.textContent).not.toContain('Mindestbestand unterschritten');
  });

  it('adds an item from an own product with treatmentProductId only; a taken one says so', async () => {
    const server = new FakeServer().install();
    seed(server, [stockItem({ id: 'si-other', name: 'Thymol', treatmentProductId: MINE.id })]);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Posten anlegen'));
    const d = dialog();
    await type(field<HTMLSelectElement>(d, 'Kategorie'), 'TREATMENT');
    await click(field(d, 'Vorhandenes Mittel'));
    const select = field<HTMLSelectElement>(d, 'Mittel');
    expect(groups(select)).toEqual({ Eigene: ['Oxalsäure 3,5 %'], Eingebaute: BUILTIN_PRODUCTS.map((p) => p.name) });
    await type(select, MINE.id);
    expect(field(d, 'Name').value).toBe('Oxalsäure 3,5 %');
    expect(field<HTMLSelectElement>(d, 'Einheit').value).toBe('ml');
    expect(minUnit(d).value).toBe('ml');
    expect([...minUnit(d).options].map((o) => o.text)).toEqual(['l', 'ml']);
    await type(field(d, 'Mindestbestand (optional)'), '0,35');
    await type(field(d, 'Notiz (optional)'), ' Kühl lagern ');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/inventory/items')).toEqual({
      name: 'Oxalsäure 3,5 %',
      category: 'TREATMENT',
      unit: 'ml',
      treatmentProductId: MINE.id,
      minQuantity: 0.35,
      notes: 'Kühl lagern',
    });
    // The product is in stock already (as Thymol): 409.
    expect(field(d, 'Name').getAttribute('aria-invalid')).toBe('true');
    expect(d.textContent).toContain('Name, Mittel oder Futtersorte schon im Lager');
    expect(d.querySelector('[role="alert"]')).toBeNull();

    await type(select, BUILTIN_PRODUCTS[2]!.id);
    expect(field(d, 'Name').value).toBe('Apivar');
    expect(field<HTMLSelectElement>(d, 'Einheit').value).toBe('pcs');
    expect([...minUnit(d).options].map((o) => o.text)).toEqual(['Stk.']);
    await type(field(d, 'Mindestbestand (optional)'), '');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/inventory/items')).toMatchObject({ unit: 'pcs', treatmentProductId: BUILTIN_PRODUCTS[2]!.id });
    expect(server.lastBody('POST', '/api/inventory/items')).not.toHaveProperty('catalogId');
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(card(app.container, 'Apivar').textContent).toContain('Bestand: 0 Stk.');
  });

  it('a purchase of "1,1 l" sends 1100 exactly; without supplier or lot nothing goes', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Buchen für Oxalsäure 3,5 %'));
    const d = dialog();
    expect(d.textContent).toContain('Bewegung buchen: Oxalsäure 3,5 %');
    expect(field(d, 'Erwerb').checked).toBe(true);
    expect(field(d, 'Datum').value).toBe('2026-11-02');
    expect([...field<HTMLSelectElement>(d, 'Einheit').options].map((o) => o.text)).toEqual(['l', 'ml']);
    await type(field(d, 'Menge'), '1,1');
    await type(field<HTMLSelectElement>(d, 'Einheit'), 'l');
    await submit(d, 'Buchen');
    expect(field(d, 'Lieferant').getAttribute('aria-invalid')).toBe('true');
    expect(field(d, 'Charge des Mittels').getAttribute('aria-invalid')).toBe('true');
    expect(server.sent).toEqual([]);

    await type(field(d, 'Lieferant'), ' Apotheke am Markt ');
    await type(field(d, 'Charge des Mittels'), 'AB12');
    await type(field(d, 'Ablaufdatum (optional)'), '2027-05-31');
    await type(field(d, 'Gesamtpreis (optional)'), '12,50');
    await submit(d, 'Buchen');
    expect(server.lastBody('POST', `/api/inventory/items/${ITEM.id}/movements`)).toEqual({
      type: 'PURCHASE',
      quantity: 1100,
      date: '2026-11-02T11:00:00.000Z',
      supplier: 'Apotheke am Markt',
      lotNumber: 'AB12',
      expiryDate: '2027-05-31T00:00:00.000Z',
      totalPrice: 12.5,
    });
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(card(app.container, 'Oxalsäure 3,5 %').textContent).toContain('Bestand: 1,1 l');
    expect(card(app.container, 'Oxalsäure 3,5 %').textContent).toContain('Letzte Bewegung: 02.11.2026');
    // Booked once, so it can no longer be deleted.
    expect(queryButton(app.container, 'Oxalsäure 3,5 % löschen')).toBeUndefined();
  });

  it('checks the amount like the server', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Buchen für Oxalsäure 3,5 %'));
    const d = dialog();
    await type(field(d, 'Lieferant'), 'Apotheke');
    await type(field(d, 'Charge des Mittels'), 'AB12');
    for (const bad of ['0', '1,', 'abc', '-1']) {
      await type(field(d, 'Menge'), bad);
      await submit(d, 'Buchen');
      expect(d.textContent).toContain('Bitte eine Menge größer als 0 angeben');
    }
    await type(field(d, 'Menge'), '1,12345678901234567');
    await type(field<HTMLSelectElement>(d, 'Einheit'), 'l');
    await submit(d, 'Buchen');
    expect(d.textContent).toContain('Zu viele Nachkommastellen');
    await type(field(d, 'Menge'), '1000001');
    await type(field<HTMLSelectElement>(d, 'Einheit'), 'l');
    await submit(d, 'Buchen');
    expect(d.textContent).toContain('Diese Menge ist zu groß.');
    expect(server.sent).toEqual([]);
  });

  it('a correction "Abgang 2,5 g" sends ADJUSTMENT with -2.5', async () => {
    const server = new FakeServer().install();
    seed(server, [{ ...POWDER }]);
    const app = await renderApp({ path: '/inventory' });
    expect(card(app.container, 'Varroxal').textContent).toContain('Wartezeit nicht angegeben');
    await click(button(app.container, 'Buchen für Varroxal'));
    const d = dialog();
    await click(field(d, 'Korrektur'));
    expect(() => field(d, 'Lieferant')).toThrow();
    expect([...field<HTMLSelectElement>(d, 'Einheit').options].map((o) => o.text)).toEqual(['kg', 'g']);
    await type(field(d, 'Menge'), '2,5');
    await type(field<HTMLSelectElement>(d, 'Einheit'), 'g');
    await submit(d, 'Buchen');
    expect(d.textContent).toContain('Bitte Zugang oder Abgang wählen.');
    expect(server.sent).toEqual([]);
    await click(field(d, 'Abgang'));
    await type(field(d, 'Notiz (optional)'), 'verschüttet');
    await submit(d, 'Buchen');
    expect(server.lastBody('POST', `/api/inventory/items/${POWDER.id}/movements`)).toEqual({
      type: 'ADJUSTMENT',
      quantity: -2.5,
      date: '2026-11-02T11:00:00.000Z',
      note: 'verschüttet',
    });
    expect(card(app.container, 'Varroxal').textContent).toContain('Bestand: -2,5 g');

    await click(button(app.container, 'Buchen für Varroxal'));
    await click(field(dialog(), 'Korrektur'));
    await click(field(dialog(), 'Zugang'));
    await type(field(dialog(), 'Menge'), '0,5');
    await type(field<HTMLSelectElement>(dialog(), 'Einheit'), 'kg');
    await type(field(dialog(), 'Charge des Mittels (optional)'), 'X9');
    await submit(dialog(), 'Buchen');
    expect(server.lastBody('POST', `/api/inventory/items/${POWDER.id}/movements`)).toEqual({
      type: 'ADJUSTMENT',
      quantity: 500,
      date: '2026-11-02T11:00:00.000Z',
      lotNumber: 'X9',
    });
  });

  it('a minimum of "2" l from the catalog sends 2000; before a medicine there is no unit', async () => {
    const server = new FakeServer().install();
    seed(server, []);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Posten anlegen'));
    const d = dialog();
    await type(field<HTMLSelectElement>(d, 'Kategorie'), 'TREATMENT');
    // The catalog loads once a medicine is chosen as category.
    await flush();
    expect(minUnit(d).disabled).toBe(true);
    await type(field<HTMLSelectElement>(d, 'Zugelassenes Mittel'), 'formivar-60');
    expect(minUnit(d).disabled).toBe(false);
    expect(minUnit(d).value).toBe('ml');
    await type(field(d, 'Mindestbestand (optional)'), '1,12345678901234567');
    await type(minUnit(d), 'l');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Zu viele Nachkommastellen');
    expect(server.sent).toEqual([]);
    await type(field(d, 'Mindestbestand (optional)'), '2');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/inventory/items')).toMatchObject({ unit: 'ml', catalogId: 'formivar-60', minQuantity: 2000 });
    expect(card(app.container, 'Formivar 60 % ad us. vet.').textContent).toContain('Mindestbestand: 2 l');
  });

  it('the minimum starts in the unit of the card; unchanged it is not sent, a new unit is', async () => {
    const server = new FakeServer().install();
    seed(server, [{ ...ITEM, minQuantity: 2000 }]);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Oxalsäure 3,5 % bearbeiten'));
    let d = dialog();
    expect(field(d, 'Mindestbestand (optional)').value).toBe('2');
    expect(minUnit(d).value).toBe('l');
    await submit(d, 'Speichern');
    expect(server.lastBody('PATCH', `/api/inventory/items/${ITEM.id}`)).toEqual({ name: 'Oxalsäure 3,5 %', notes: null });

    await click(button(app.container, 'Oxalsäure 3,5 % bearbeiten'));
    d = dialog();
    await type(minUnit(d), 'ml');
    await submit(d, 'Speichern');
    expect(server.lastBody('PATCH', `/api/inventory/items/${ITEM.id}`)).toEqual({ name: 'Oxalsäure 3,5 %', notes: null, minQuantity: 2 });

    await click(button(app.container, 'Oxalsäure 3,5 % bearbeiten'));
    d = dialog();
    expect(field(d, 'Mindestbestand (optional)').value).toBe('2');
    expect(minUnit(d).value).toBe('ml');
    await type(field(d, 'Mindestbestand (optional)'), '0,0000001');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Zu viele Nachkommastellen');
    await type(field(d, 'Mindestbestand (optional)'), '1,5');
    await type(minUnit(d), 'l');
    await submit(d, 'Speichern');
    expect(server.lastBody('PATCH', `/api/inventory/items/${ITEM.id}`)).toEqual({ name: 'Oxalsäure 3,5 %', notes: null, minQuantity: 1500 });
  });

  it('a stored minimum finer than 6 places stays as it is when not changed', async () => {
    const server = new FakeServer().install();
    seed(server, [{ ...POWDER, minQuantity: 1e-7 }]);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Varroxal bearbeiten'));
    const d = dialog();
    expect(field(d, 'Mindestbestand (optional)').value).toBe('0,0000001');
    expect(minUnit(d).value).toBe('g');
    await type(field(d, 'Name'), 'Varroxal neu');
    await submit(d, 'Speichern');
    expect(server.lastBody('PATCH', `/api/inventory/items/${POWDER.id}`)).toEqual({ name: 'Varroxal neu', notes: null });
  });

  it('changing only the note sends no minQuantity; the minimum shows unrounded', async () => {
    const server = new FakeServer().install();
    seed(server, [{ ...ITEM, minQuantity: 0.35, notes: 'alt' }]);
    const app = await renderApp({ path: '/inventory' });
    const c = card(app.container, 'Oxalsäure 3,5 %');
    expect(c.textContent).toContain('Mindestbestand unterschritten');
    expect(c.textContent).toContain('Mindestbestand: 0,35 ml');
    await click(button(app.container, 'Oxalsäure 3,5 % bearbeiten'));
    let d = dialog();
    expect(field(d, 'Mindestbestand (optional)').value).toBe('0,35');
    expect(field<HTMLTextAreaElement>(d, 'Notiz (optional)').value).toBe('alt');
    await type(field<HTMLTextAreaElement>(d, 'Notiz (optional)'), 'neu');
    await submit(d, 'Speichern');
    expect(server.lastBody('PATCH', `/api/inventory/items/${ITEM.id}`)).toEqual({ name: 'Oxalsäure 3,5 %', notes: 'neu' });

    await click(button(app.container, 'Oxalsäure 3,5 % bearbeiten'));
    d = dialog();
    await type(field(d, 'Mindestbestand (optional)'), '');
    await type(field<HTMLTextAreaElement>(d, 'Notiz (optional)'), '');
    await submit(d, 'Speichern');
    expect(server.lastBody('PATCH', `/api/inventory/items/${ITEM.id}`)).toEqual({ name: 'Oxalsäure 3,5 %', notes: null, minQuantity: null });
    expect(card(app.container, 'Oxalsäure 3,5 %').textContent).not.toContain('Mindestbestand');

    await click(button(app.container, 'Oxalsäure 3,5 % bearbeiten'));
    d = dialog();
    await type(field(d, 'Mindestbestand (optional)'), '1500,5');
    await submit(d, 'Speichern');
    expect(server.lastBody('PATCH', `/api/inventory/items/${ITEM.id}`)).toEqual({ name: 'Oxalsäure 3,5 %', notes: null, minQuantity: 1500.5 });
    expect(card(app.container, 'Oxalsäure 3,5 %').textContent).toContain('Mindestbestand: 1,501 l');
  });

  it('the history shows lots in the order of the server, expired and soon, and a consumption with its hive', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.stockMovements = [
      stockMovement({ id: 'm1', itemId: ITEM.id, type: 'PURCHASE', quantity: 1000, date: '2026-09-01T10:00:00.000Z', supplier: 'Apotheke am Markt', lotNumber: 'A1', expiryDate: '2026-10-31T00:00:00.000Z' }),
      stockMovement({ id: 'm2', itemId: ITEM.id, type: 'CONSUMPTION', quantity: -5, date: '2026-10-25T10:00:00.000Z', lotNumber: 'B2', hiveId: 'h1', hiveName: 'Volk 1' }),
      stockMovement({ id: 'm3', itemId: ITEM.id, type: 'ADJUSTMENT', quantity: -2.5, date: '2026-10-28T10:00:00.000Z' }),
    ];
    server.stockLots[ITEM.id] = [
      { lotNumber: 'A1', expiryDate: '2026-10-31T00:00:00.000Z', quantity: 1000 },
      { lotNumber: 'B2', expiryDate: '2026-12-02T00:00:00.000Z', quantity: 45 },
      { lotNumber: 'C3', expiryDate: '2026-12-03T00:00:00.000Z', quantity: 10 },
      { lotNumber: 'D4', expiryDate: null, quantity: 1 },
    ];
    const app = await renderApp({ path: '/inventory' });
    expect(server.calls().filter((c) => c.includes('/movements') || c.includes('/lots'))).toEqual([]);
    expect(queryButton(app.container, 'Oxalsäure 3,5 % löschen')).toBeUndefined();
    await click(button(app.container, 'Verlauf von Oxalsäure 3,5 %'));
    const d = dialog();
    expect(d.textContent).toContain('Verlauf: Oxalsäure 3,5 %');
    const lots = [...d.querySelectorAll('section')[0]!.querySelectorAll('li')].map((l) => l.textContent);
    expect(lots).toEqual([
      'Ch.-B. A1Rest 1 l · Ablauf 31.10.2026abgelaufen',
      'Ch.-B. B2Rest 45 ml · Ablauf 02.12.2026läuft bald ab',
      'Ch.-B. C3Rest 10 ml · Ablauf 03.12.2026',
      'Ch.-B. D4Rest 1 ml · ohne Ablaufdatum',
    ]);
    const moves = [...d.querySelectorAll('section')[1]!.querySelectorAll('li')].map((l) => l.textContent);
    // Each movement ends with its receipts (Belege), closed.
    expect(moves).toEqual([
      'Korrektur · 28.10.2026-2,5 mlBelege',
      'Verbrauch · 25.10.2026-5 mlVolk 1Ch.-B. B2Belege',
      'Erwerb · 01.09.2026+1 lCh.-B. A1 · Lieferant: Apotheke am Markt · Ablauf 31.10.2026Belege',
    ]);
    expect(button(d, 'Volk 1').getAttribute('href')).toBe('/hives/h1');
    expect(controls(d).filter((n) => /löschen|bearbeiten/i.test(n))).toEqual([]);
    await click(button(d, 'Schließen'));
    expect(document.querySelector('dialog[open]')).toBeNull();
  });

  it('after booking the history loads movements and lots again', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Verlauf von Oxalsäure 3,5 %'));
    expect(dialog().textContent).toContain('Keine Charge des Mittels mit Rest.');
    expect(dialog().textContent).toContain('Noch keine Bewegungen.');
    await click(button(dialog(), 'Schließen'));
    await click(button(app.container, 'Buchen für Oxalsäure 3,5 %'));
    await type(field(dialog(), 'Menge'), '250');
    await type(field(dialog(), 'Lieferant'), 'Apotheke');
    await type(field(dialog(), 'Charge des Mittels'), 'Z7');
    await submit(dialog(), 'Buchen');
    await click(button(app.container, 'Verlauf von Oxalsäure 3,5 %'));
    expect(dialog().textContent).toContain('Ch.-B. Z7Rest 250 ml · ohne Ablaufdatum');
    expect(dialog().textContent).toContain('Erwerb · 02.11.2026+250 ml');
  });

  it('archives after asking; archived items show only with the switch, only to restore and look back', async () => {
    const server = new FakeServer().install();
    seed(server, [{ ...ITEM }, { ...POWDER }]);
    server.stockMovements = [stockMovement({ itemId: ITEM.id, type: 'PURCHASE', quantity: 10, supplier: 'A', lotNumber: 'L' })];
    const app = await renderApp({ path: '/inventory' });
    expect(controls(card(app.container, 'Oxalsäure 3,5 %'))).toEqual([
      'Buchen',
      'Verlauf',
      'Oxalsäure 3,5 % bearbeiten',
      'Oxalsäure 3,5 % archivieren',
    ]);
    expect(controls(card(app.container, 'Varroxal'))).toContain('Varroxal löschen');

    await click(button(app.container, 'Oxalsäure 3,5 % archivieren'));
    let d = dialog();
    expect(d.textContent).toContain('„Oxalsäure 3,5 %“ archivieren?');
    expect(d.textContent).toContain('Der Posten verbraucht danach nichts mehr; das Mittel wird gelöst.');
    await click(button(d, 'Archivieren'));
    expect(server.lastBody('PATCH', `/api/inventory/items/${ITEM.id}`)).toEqual({ archived: true });
    expect(app.text()).not.toContain('Oxalsäure 3,5 %');

    await click(field(app.container, 'Archivierte zeigen'));
    expect(server.calls()).toContain('GET /api/inventory/items?includeArchived=true');
    const archived = card(app.container, 'Oxalsäure 3,5 %');
    expect(archived.closest('section')?.textContent).toContain('Archiviert');
    expect(archived.textContent).toContain('Bestand: 10 ml');
    expect(controls(archived)).toEqual(['Zurückholen', 'Verlauf']);

    // Deleting goes only without movements; a 409 says to archive instead.
    server.fail[`DELETE /api/inventory/items/${POWDER.id}`] = 409;
    await click(button(app.container, 'Varroxal löschen'));
    d = dialog();
    expect(d.textContent).toContain('„Varroxal“ löschen?');
    await click(button(d, 'Löschen'));
    expect(app.text()).toContain('Hat Bewegungen – bitte archivieren');
    delete server.fail[`DELETE /api/inventory/items/${POWDER.id}`];
    await click(button(app.container, 'Varroxal löschen'));
    await click(button(dialog(), 'Löschen'));
    expect(server.calls()).toContain(`DELETE /api/inventory/items/${POWDER.id}`);
    expect(() => card(app.container, 'Varroxal')).toThrow();
    expect(app.text()).not.toContain('Hat Bewegungen');
  });

  it('restores a catalog item after asking: PATCH {archived:false}, then it books again', async () => {
    const server = new FakeServer().install();
    const product = treatmentProduct({ id: '66666666-2222-4333-8444-555555555555', name: 'Formivar 60 % ad us. vet.' });
    seed(server, [stockItem({ id: 'si-cat', name: 'Formivar 60 % ad us. vet.', catalogId: 'formivar-60', treatmentProductId: null, archived: true })]);
    server.treatmentProducts = [product];
    const app = await renderApp({ path: '/inventory' });
    await click(field(app.container, 'Archivierte zeigen'));
    await click(button(app.container, 'Formivar 60 % ad us. vet. zurückholen'));
    const d = dialog();
    expect(d.textContent).toContain('„Formivar 60 % ad us. vet.“ zurückholen?');
    expect(d.textContent).toContain('Der Posten steht wieder in der Liste und verbraucht wieder bei Behandlungen mit seinem Mittel.');
    expect(d.querySelector('select')).toBeNull();
    // The focus starts on "Abbrechen".
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(d, 'Zurückholen'));
    expect(server.lastBody('PATCH', '/api/inventory/items/si-cat')).toEqual({ archived: false });
    expect(document.querySelector('dialog[open]')).toBeNull();
    const back = card(app.container, 'Formivar 60 % ad us. vet.');
    expect(back.closest('section')?.querySelector('h2')?.textContent).toBe('Arzneimittel');
    expect(controls(back)).toContain('Buchen');
    expect(server.stockItems[0]?.treatmentProductId).toBe(product.id);
  });

  it('restores another item with the product chosen; one held by another item says so', async () => {
    const server = new FakeServer().install();
    const other = treatmentProduct({ id: '77777777-2222-4333-8444-555555555555', name: 'Oxalsäure neu' });
    seed(server, [{ ...ITEM, archived: true, treatmentProductId: null }, { ...POWDER, name: 'Neu', treatmentProductId: MINE.id }]);
    server.treatmentProducts = [{ ...MINE }, other];
    const app = await renderApp({ path: '/inventory' });
    await click(field(app.container, 'Archivierte zeigen'));
    await click(button(app.container, 'Oxalsäure 3,5 % zurückholen'));
    const d = dialog();
    expect(d.textContent).toContain('Wähle das Mittel, bei dessen Behandlungen er verbraucht.');
    const select = field<HTMLSelectElement>(d, 'Mittel');
    // The product of the same name is chosen already.
    expect(select.value).toBe(MINE.id);
    expect(groups(select).Eigene).toEqual(['Oxalsäure 3,5 %', 'Oxalsäure neu']);
    await click(button(d, 'Zurückholen'));
    expect(server.lastBody('PATCH', `/api/inventory/items/${ITEM.id}`)).toEqual({ archived: false, treatmentProductId: MINE.id });
    expect(d.textContent).toContain('Das Mittel gehört schon zu einem anderen Posten – den zuerst archivieren.');
    expect(dialog()).toBe(d);
    // The lists and products load again.
    expect(server.calls().filter((c) => c === 'GET /api/inventory/items?includeArchived=true').length).toBeGreaterThan(1);

    await type(select, other.id);
    await click(button(d, 'Zurückholen'));
    expect(server.lastBody('PATCH', `/api/inventory/items/${ITEM.id}`)).toEqual({ archived: false, treatmentProductId: other.id });
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(controls(card(app.container, 'Oxalsäure 3,5 %'))).toContain('Buchen');
  });

  it('without a product chosen "Zurückholen" is off and the field says why', async () => {
    const server = new FakeServer().install();
    const other = treatmentProduct({ id: '77777777-2222-4333-8444-555555555555', name: 'Oxalsäure neu' });
    seed(server, [{ ...ITEM, archived: true, treatmentProductId: null }]);
    server.treatmentProducts = [other];
    const app = await renderApp({ path: '/inventory' });
    await click(field(app.container, 'Archivierte zeigen'));
    await click(button(app.container, 'Oxalsäure 3,5 % zurückholen'));
    const d = dialog();
    const select = field<HTMLSelectElement>(d, 'Mittel');
    expect(select.value).toBe('');
    expect(button(d, 'Zurückholen')).toHaveProperty('disabled', true);
    expect(d.textContent).toContain('Zum Zurückholen ein Mittel wählen.');
    expect(reason(select)).toBe('Zum Zurückholen ein Mittel wählen.');

    await type(select, other.id);
    expect(button(d, 'Zurückholen')).toHaveProperty('disabled', false);
    expect(d.textContent).not.toContain('Zum Zurückholen ein Mittel wählen.');
  });

  it('without network "Zurückholen" is off and says "Lager nur mit Netz"', async () => {
    const server = new FakeServer().install();
    seed(server, [{ ...ITEM, archived: true, treatmentProductId: null }]);
    const app = await renderApp({ path: '/inventory' });
    await click(field(app.container, 'Archivierte zeigen'));
    setOnline(false);
    await flush();
    const b = button(app.container, 'Oxalsäure 3,5 % zurückholen');
    expect(b).toHaveProperty('disabled', true);
    expect(reason(b)).toBe('Lager nur mit Netz');
  });

  it('without network every button to write is off and says "Lager nur mit Netz"', async () => {
    const server = new FakeServer().install();
    seed(server, [{ ...POWDER }]);
    const app = await renderApp({ path: '/inventory' });
    setOnline(false);
    await flush();
    for (const name of ['Posten anlegen', 'Buchen für Varroxal', 'Varroxal bearbeiten', 'Varroxal archivieren', 'Varroxal löschen']) {
      const b = button(app.container, name);
      expect(b, name).toHaveProperty('disabled', true);
      expect(reason(b), name).toBe('Lager nur mit Netz');
    }
    expect(button(app.container, 'Verlauf von Varroxal')).toHaveProperty('disabled', false);
    // Nothing of the stock is kept on the device.
    expect(window.localStorage.length).toBe(0);
  });

  it('a dialog open when the network goes keeps saving off and says why', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Buchen für Oxalsäure 3,5 %'));
    setOnline(false);
    await flush();
    const save = [...dialog().querySelectorAll<HTMLButtonElement>('button[type="submit"]')][0]!;
    expect(save.disabled).toBe(true);
    expect(reason(save)).toBe('Lager nur mit Netz');
  });

  it('without the right to write there are no buttons to write', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.me = { ...server.me, rights: [RIGHT_READ] };
    const app = await renderApp({ path: '/inventory' });
    expect(controls(app.container)).toEqual([
      'Zum Inhalt springen',
      'Eigene Mittel verwalten',
      'Alle',
      'Futter',
      'Arzneimittel',
      'Material',
      'Verpackung',
      'Sonstiges',
      'Fertigware',
      'Verlauf',
    ]);
    server.stockItems = [];
    const empty = await renderApp({ path: '/inventory' });
    expect(queryButton(empty.container, 'Posten anlegen')).toBeUndefined();
  });

  it('links to the own products and back', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Eigene Mittel verwalten'));
    expect(app.path()).toBe('/treatment-products');
    await click(button(app.container, 'Lager'));
    expect(app.path()).toBe('/inventory');
  });

  it('speaks English', async () => {
    const server = new FakeServer().install();
    seed(server, [{ ...ITEM, minQuantity: 2000 }]);
    server.stockMovements = [stockMovement({ itemId: ITEM.id, type: 'PURCHASE', quantity: 1500, supplier: 'A', lotNumber: 'L' })];
    const app = await renderApp({ path: '/inventory', language: 'en' });
    const c = card(app.container, 'Oxalsäure 3,5 %');
    expect(c.textContent).toContain('Stock: 1.5 l');
    expect(c.textContent).toContain('Below minimum stock');
    expect(button(app.container, 'Record for Oxalsäure 3,5 %').textContent).toBe('Record');
  });
});
