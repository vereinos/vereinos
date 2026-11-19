import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { FakeServer, feedType, stockItem, stockMovement } from './test/fake-server';
import { button, click, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { MATERIAL_CATEGORIES, STOCK_CATEGORIES, type StockItem } from './types';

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

const MEDICINE = stockItem({ id: 'si-med', name: 'Oxalsäure 3,5 %' });
const SYRUP = stockItem({
  id: 'si-feed',
  name: 'Sirup 3:2',
  category: 'FEED',
  unit: 'g',
  feedTypeId: 'SYRUP_3_2',
  treatmentProductId: null,
  withdrawalPeriodDays: null,
});
const JARS = stockItem({
  id: 'si-jars',
  name: 'Gläser 500 g',
  category: 'PACKAGING',
  unit: 'pcs',
  treatmentProductId: null,
  withdrawalPeriodDays: null,
  minQuantity: 100,
});

function seed(server: FakeServer, items: StockItem[] = [{ ...MEDICINE }, { ...SYRUP }, { ...JARS }]) {
  server.stockItems = items;
}

/** The open <dialog>. */
function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** The headings of the category sections, in order. */
function sections(root: ParentNode) {
  return [...root.querySelectorAll('section > h2')].filter((h) => !h.closest('dialog')).map((h) => h.textContent);
}

/** The card of an item, by its name. */
function card(root: ParentNode, name: string): HTMLElement {
  const li = [...root.querySelectorAll('h3')].find((e) => e.textContent === name)?.closest('li');
  if (!li) throw new Error(`no card "${name}"`);
  return li;
}

describe('the stock page with working material', () => {
  it('groups the items by category; a chip shows one category, an empty one with its own hint', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/inventory' });
    expect(app.container.querySelector('h1')?.textContent).toBe('Lager');
    expect(sections(app.container)).toEqual(['Futter', 'Arzneimittel', 'Verpackung']);
    expect(button(app.container, 'Alle').getAttribute('aria-pressed')).toBe('true');

    await click(button(app.container, 'Verpackung'));
    expect(button(app.container, 'Verpackung').getAttribute('aria-pressed')).toBe('true');
    expect(button(app.container, 'Alle').getAttribute('aria-pressed')).toBe('false');
    expect(sections(app.container)).toEqual(['Verpackung']);
    expect(() => card(app.container, 'Sirup 3:2')).toThrow();
    card(app.container, 'Gläser 500 g');

    await click(button(app.container, 'Material'));
    expect(app.text()).toContain('Noch kein Material im Lager, etwa Rähmchen oder Mittelwände.');
    // The button of the empty category starts a new item of that category.
    const create = [...app.container.querySelectorAll('main section button')].find((b) => b.textContent === 'Posten anlegen');
    await click(create as HTMLButtonElement);
    expect(field<HTMLSelectElement>(dialog(), 'Kategorie').value).toBe('SUPPLIES');
  });

  it('shows the minimum note and the feed type on material cards, the withdrawal period only for medicines', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.stockMovements = [stockMovement({ itemId: JARS.id, type: 'PURCHASE', quantity: 60 })];
    const app = await renderApp({ path: '/inventory' });
    const jars = card(app.container, 'Gläser 500 g');
    expect(jars.textContent).toContain('Mindestbestand unterschritten');
    expect(jars.textContent).toContain('Bestand: 60 Stk.');
    expect(jars.textContent).not.toContain('Wartezeit');
    expect(card(app.container, 'Sirup 3:2').textContent).toContain('Futtersorte: Sirup 3:2');
    expect(card(app.container, 'Oxalsäure 3,5 %').textContent).toContain('Wartezeit 0 Tage');
  });

  it('offers feed types only for feed: built-in and own ones, and sends feedTypeId', async () => {
    const server = new FakeServer().install();
    seed(server, []);
    server.feedTypes = [feedType(), feedType({ id: '22222222-2222-4333-8444-555555555555', label: 'Alt', archived: true })];
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Posten anlegen'));
    const d = dialog();
    for (const category of ['SUPPLIES', 'PACKAGING', 'OTHER', 'TREATMENT']) {
      await type(field<HTMLSelectElement>(d, 'Kategorie'), category);
      expect(() => field(d, 'Futtersorte (optional)'), category).toThrow();
    }
    await type(field<HTMLSelectElement>(d, 'Kategorie'), 'FEED');
    await flush();
    const select = field<HTMLSelectElement>(d, 'Futtersorte (optional)');
    const groups = Object.fromEntries(
      [...select.querySelectorAll('optgroup')].map((g) => [g.label, [...g.querySelectorAll('option')].map((o) => o.text)]),
    );
    expect(groups.Eigene).toEqual(['Mein Sirup']);
    expect(groups.Eingebaute).toContain('Sirup 3:2');
    expect(d.querySelector('a[href="/feed-types"]')?.textContent).toBe('Eigene Futtersorten verwalten');
    await type(select, 'SYRUP_3_2');
    expect(field(d, 'Name').value).toBe('Sirup 3:2');
    await type(field<HTMLSelectElement>(d, 'Einheit'), 'g');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/inventory/items')).toEqual({ name: 'Sirup 3:2', category: 'FEED', unit: 'g', feedTypeId: 'SYRUP_3_2' });
  });

  it('books a consumption of material as a positive amount; a medicine has no consumption', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Buchen für Oxalsäure 3,5 %'));
    expect(() => field(dialog(), 'Verbrauch')).toThrow();
    await click(button(dialog(), 'Abbrechen'));

    await click(button(app.container, 'Buchen für Gläser 500 g'));
    const d = dialog();
    expect(field(d, 'Verbrauch')).toBeDefined();
    await click(field(d, 'Verbrauch'));
    await type(field(d, 'Menge'), '50');
    await submit(d, 'Buchen');
    expect(server.lastBody('POST', `/api/inventory/items/${JARS.id}/movements`)).toEqual({
      type: 'CONSUMPTION',
      quantity: 50,
      date: '2026-11-02T11:00:00.000Z',
    });
    expect(card(app.container, 'Gläser 500 g').textContent).toContain('Bestand: -50 Stk.');
  });

  it('buys material without supplier and lot', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Buchen für Gläser 500 g'));
    const d = dialog();
    expect(d.textContent).not.toContain('Art. 108');
    await type(field(d, 'Menge'), '200');
    await submit(d, 'Buchen');
    expect(server.lastBody('POST', `/api/inventory/items/${JARS.id}/movements`)).toEqual({
      type: 'PURCHASE',
      quantity: 200,
      date: '2026-11-02T11:00:00.000Z',
    });
  });

  it('has no lot for material or feed, in any kind of booking; a medicine keeps it', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/inventory' });
    for (const name of ['Gläser 500 g', 'Sirup 3:2']) {
      await click(button(app.container, `Buchen für ${name}`));
      const d = dialog();
      for (const kind of ['Erwerb', 'Verbrauch', 'Korrektur']) {
        await click(field(d, kind));
        expect(() => field(d, 'Charge des Mittels'), `${name} ${kind}`).toThrow();
        expect(() => field(d, 'Charge des Mittels (optional)'), `${name} ${kind}`).toThrow();
      }
      await click(field(d, 'Korrektur'));
      await click(field(d, 'Zugang'));
      await type(field(d, 'Menge'), '3');
      await submit(d, 'Buchen');
      const id = name === 'Sirup 3:2' ? SYRUP.id : JARS.id;
      expect(server.lastBody('POST', `/api/inventory/items/${id}/movements`)).not.toHaveProperty('lotNumber');
    }
    await click(button(app.container, 'Buchen für Oxalsäure 3,5 %'));
    expect(field(dialog(), 'Charge des Mittels')).toBeDefined();
  });

  it('takes the name from the feed type until it is changed by hand', async () => {
    const server = new FakeServer().install();
    seed(server, []);
    server.feedTypes = [feedType()];
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Posten anlegen'));
    const d = dialog();
    await type(field<HTMLSelectElement>(d, 'Kategorie'), 'FEED');
    await flush();
    const select = field<HTMLSelectElement>(d, 'Futtersorte (optional)');
    await type(select, 'SYRUP_3_2');
    expect(field(d, 'Name').value).toBe('Sirup 3:2');
    await type(select, feedType().id);
    expect(field(d, 'Name').value).toBe('Mein Sirup');
    await type(select, '');
    expect(field(d, 'Name').value).toBe('Mein Sirup');
    await type(select, 'SYRUP_3_2');
    expect(field(d, 'Name').value).toBe('Sirup 3:2');
    await type(field(d, 'Name'), 'Sirup vom Großhandel');
    await type(select, feedType().id);
    expect(field(d, 'Name').value).toBe('Sirup vom Großhandel');
    await type(select, 'SYRUP_3_2');
    expect(field(d, 'Name').value).toBe('Sirup vom Großhandel');
  });

  it('says "aus Fütterung" at a consumption of feed from a feeding', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.stockMovements = [
      stockMovement({ id: 'm1', itemId: SYRUP.id, type: 'CONSUMPTION', quantity: -2620, actionId: 'a1', hiveId: 'h1', hiveName: 'Volk 1' }),
      stockMovement({ id: 'm2', itemId: SYRUP.id, type: 'PURCHASE', quantity: 10000, date: '2026-10-01T10:00:00.000Z' }),
    ];
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Verlauf von Sirup 3:2'));
    const d = dialog();
    expect(d.textContent).toContain('Verbrauch aus Fütterung');
    expect(d.textContent).toContain('Volk 1');
    // Without lots, feed shows no lot section.
    expect(d.textContent).not.toContain('Offene Chargen');
    expect(d.textContent).not.toContain('Lose von');
  });

  it('changes the category of material only among material; a medicine keeps its category', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Oxalsäure 3,5 % bearbeiten'));
    expect(() => field(dialog(), 'Kategorie')).toThrow();
    await click(button(dialog(), 'Abbrechen'));

    await click(button(app.container, 'Sirup 3:2 bearbeiten'));
    const d = dialog();
    const category = field<HTMLSelectElement>(d, 'Kategorie');
    expect([...category.options].map((o) => o.value)).toEqual([...MATERIAL_CATEGORIES]);
    await type(category, 'OTHER');
    expect(() => field(d, 'Futtersorte (optional)')).toThrow();
    await submit(d, 'Speichern');
    expect(server.lastBody('PATCH', `/api/inventory/items/${SYRUP.id}`)).toEqual({ name: 'Sirup 3:2', notes: null, category: 'OTHER' });
    expect(sections(app.container)).toEqual(['Arzneimittel', 'Verpackung', 'Sonstiges']);
  });

  it('restores feed with a feed type chosen', async () => {
    const server = new FakeServer().install();
    seed(server, [{ ...SYRUP, archived: true, feedTypeId: null }]);
    const app = await renderApp({ path: '/inventory' });
    await click(field(app.container, 'Archivierte zeigen'));
    await click(button(app.container, 'Sirup 3:2 zurückholen'));
    const d = dialog();
    expect(d.textContent).toContain('Wähle eine Futtersorte, wenn Fütterungen wieder abbuchen sollen.');
    await type(field<HTMLSelectElement>(d, 'Futtersorte (optional)'), 'SYRUP_3_2');
    await click(button(d, 'Zurückholen'));
    expect(server.lastBody('PATCH', `/api/inventory/items/${SYRUP.id}`)).toEqual({ archived: false, feedTypeId: 'SYRUP_3_2' });
  });

  it('without the right to write there is no "Posten anlegen" in an empty category', async () => {
    const server = new FakeServer().install();
    seed(server, [{ ...JARS }]);
    server.me = { ...server.me, rights: ['imkerei.staende.lesen'] };
    const app = await renderApp({ path: '/inventory' });
    await click(button(app.container, 'Futter'));
    expect(app.text()).toContain('Noch kein Futter im Lager.');
    expect(queryButton(app.container, 'Posten anlegen')).toBeUndefined();
  });
});

describe('the texts of the stock', () => {
  const lookup = (locale: object, key: string) =>
    key.split('.').reduce<unknown>((o, p) => (o as Record<string, unknown> | undefined)?.[p], locale);
  const keys = [
    ...STOCK_CATEGORIES.flatMap((c) => [`inventory.category.${c}`, `inventory.filter.${c}`, `inventory.emptyCategory.${c}`]),
    'inventory.filter.ALL',
    'inventory.movement.CONSUMPTION',
    'inventory.detail.fromFeeding',
  ];
  for (const [name, locale] of Object.entries({ de, en })) {
    it(`${name} names every category, filter and empty hint`, () => {
      expect(keys.filter((k) => typeof lookup(locale, k) !== 'string')).toEqual([]);
    });
  }
});
