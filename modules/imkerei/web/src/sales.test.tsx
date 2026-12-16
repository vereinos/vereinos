import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { listCommands, queueState } from './lib/queue';
import { syncNow } from './lib/sync';
import { FakeServer, UUID_V4 } from './test/fake-server';
import { button, click, controls, field, flush, queryButton, renderApp, type Rendered, type, unmountAll, until } from './test/helpers';
import { customer, saleProduct, SalesFake } from './test/sales-server';
import { setOnline } from './test/setup';
import { RIGHT_READ, RIGHT_SALES, RIGHT_WRITE, type SaleLine } from './types';

declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 26 October 2026, 11:00 local. */
const NOW = new Date('2026-10-26T10:00:00.000Z');

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

const KEEPER = [RIGHT_READ, RIGHT_WRITE, RIGHT_SALES];

function seed(rights = KEEPER) {
  const server = new FakeServer().install();
  server.me = { ...server.me, rights };
  const sales = new SalesFake(server).install();
  return { server, sales };
}

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** The labels of the module menu, as <vos-nav> gets them. */
const menu = (app: Rendered) => [...(app.container.querySelector('vos-nav')?.children ?? [])].map((a) => a.textContent);

const honey = 'Frühtracht · DIB 500 g';

/** The tile of an item of the quick sale: its name comes first. */
function tile(root: ParentNode, name: string): HTMLButtonElement {
  const b = [...root.querySelectorAll<HTMLButtonElement>('ul button')].find((e) => e.textContent?.startsWith(name) && e.textContent.endsWith('eins dazu'));
  if (!b) throw new Error(`no tile "${name}"`);
  return b;
}

function line(over: Partial<SaleLine> = {}): SaleLine {
  return {
    id: 'l1',
    position: 1,
    itemId: 'p-honey',
    description: honey,
    unit: 'pcs',
    quantity: 1,
    unitPriceCents: 650,
    vatRateBp: 700,
    lotNumber: '2026-FT-01',
    grossCents: 650,
    ...over,
  };
}

describe('rights', () => {
  it('a person who may only sell starts at the quick sale, sees only "Verkauf" and reads nothing else', async () => {
    const { server, sales } = seed([RIGHT_SALES]);
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes(honey));
    expect(app.path()).toBe('/sales');
    expect(menu(app)).toEqual(['Verkauf']);
    // Nothing of apiaries, rounds or the stock: those would be 403.
    expect(server.calls().filter((c) => !/\/api\/(me|sales|customers)/.test(c))).toEqual([]);
    expect(sales.calls).toContain('GET /api/sales/products');
  });

  it('without the sales right there is no menu entry and no sales at the lot', async () => {
    const { server, sales } = seed([RIGHT_READ, RIGHT_WRITE]);
    server.honeyLots.push({
      id: 'lot1',
      lotNumber: '2026-FT-01',
      honeyType: 'Frühtracht',
      harvestDate: '2026-07-15T10:00:00.000Z',
      quantityKg: 12.5,
      container: null,
      waterContent: null,
      waterContentRating: null,
      notes: null,
      closed: false,
      withdrawalAck: null,
      fillings: [],
      harvestIds: [],
      createdAt: '2026-07-16T10:00:00.000Z',
      updatedAt: '2026-07-16T10:00:00.000Z',
    });
    const app = await renderApp({ path: '/honey/lots/lot1' });
    await until(() => app.text().includes('Rückverfolgung'));
    expect(menu(app)).not.toContain('Verkauf');
    expect(app.text()).not.toContain('Verkäufe');
    expect(sales.calls).toEqual([]);
    await app.go('/sales');
    expect(app.text()).toContain('Keine Berechtigung');
  });

  it('the sales of a lot: the reseller stands out, anonymous and reversals show', async () => {
    const { server, sales } = seed();
    server.honeyLots.push({
      id: 'lot1',
      lotNumber: '2026-FT-01',
      honeyType: 'Frühtracht',
      harvestDate: '2026-07-15T10:00:00.000Z',
      quantityKg: 12.5,
      container: null,
      waterContent: null,
      waterContentRating: null,
      notes: null,
      closed: false,
      withdrawalAck: null,
      fillings: [],
      harvestIds: [],
      createdAt: '2026-07-16T10:00:00.000Z',
      updatedAt: '2026-07-16T10:00:00.000Z',
    });
    const base = { itemId: 'p-honey', item: honey, unit: 'pcs', reversesReceiptNumber: null, reversedByReceiptNumber: null };
    sales.trace['2026-FT-01'] = [
      {
        ...base,
        saleId: 's1',
        receiptNumber: 'B2026-00001',
        date: '2026-10-20T10:00:00.000Z',
        channel: 'RESELLER',
        quantity: 12,
        anonymous: false,
        buyer: { name: 'Hofladen Müller', street: null, postalCode: '09111', city: 'Chemnitz', country: null },
      },
      { ...base, saleId: 's2', receiptNumber: 'B2026-00002', date: '2026-10-21T10:00:00.000Z', channel: 'MARKET', quantity: 2, anonymous: true, buyer: null, reversedByReceiptNumber: 'B2026-00003' },
      { ...base, saleId: 's3', receiptNumber: 'B2026-00003', date: '2026-10-22T10:00:00.000Z', channel: 'MARKET', quantity: -2, anonymous: true, buyer: null, reversesReceiptNumber: 'B2026-00002' },
    ];
    const app = await renderApp({ path: '/honey/lots/lot1' });
    await until(() => app.text().includes('B2026-00003'));
    const section = [...app.container.querySelectorAll('section')].find((s) => s.querySelector('h2')?.textContent === 'Verkäufe')!;
    const items = [...section.querySelectorAll('li')].map((li) => li.textContent);
    expect(items[0]).toContain('Wiederverkäufer');
    expect(section.querySelector('strong')?.textContent).toBe('Hofladen Müller, 09111 Chemnitz');
    expect(items[1]).toContain('anonym');
    expect(items[1]).toContain('storniert durch B2026-00003');
    expect(items[2]).toContain('Storno von B2026-00002');
    expect(sales.calls).toContain('GET /api/sales/trace?lot=2026-FT-01');
  });
});

describe('quick sale', () => {
  it('2 × honey and 1 × candle, cashless: the receipt has the number and the total of the server, the stock goes down', async () => {
    const { sales } = seed();
    const app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes(honey));
    expect(app.text()).toContain('Bestand: 10 Stk.');
    await click(tile(app.container, honey));
    await click(tile(app.container, honey));
    await click(tile(app.container, 'Kerze'));
    expect(app.text()).toContain('Summe: 17,00 €');
    await click(app.container.querySelector('input[value="CARD"]'));
    await click(button(app.container, 'Verkaufen'));
    await until(() => app.text().includes('Beleg B2026-00001'));
    expect(app.text()).toContain('Verkauft');
    expect(app.text()).toContain('2 × Frühtracht');
    expect(app.text()).toContain('Hoftor · unbar');
    const sent = sales.sales[0]!;
    expect(sent).toMatchObject({ channel: 'FARM_GATE', payment: 'CARD', date: NOW.toISOString(), customerId: null });
    expect(sent.clientId).toMatch(UUID_V4);
    expect(sent.lines.map((l) => [l.itemId, l.quantity, l.unitPriceCents])).toEqual([
      ['p-honey', 2, 650],
      ['p-candle', 1, 400],
    ]);
    await click(button(app.container, 'Nächster Verkauf'));
    await until(() => app.text().includes('Bestand: 8 Stk.'));
    expect(app.text()).toContain('Bestand: 2 Stk.');
  });

  it('sold by mistake: the receipt reverses at once after asking; the stock comes back', async () => {
    const { sales } = seed();
    const app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes(honey));
    await click(tile(app.container, honey));
    await click(button(app.container, 'Verkaufen'));
    await until(() => app.text().includes('Beleg B2026-00001'));
    await click(button(app.container, 'Falsch verkauft? Stornieren'));
    expect(dialog().textContent).toContain('Es entsteht ein Gegenbeleg');
    await click(button(dialog(), 'Stornieren'));
    await until(() => app.text().includes('Storniert. Die Ware ist zurück im Lager.'));
    expect(sales.calls).toContain(`POST /api/sales/${sales.sales[0]!.id}/reverse`);
    expect(queryButton(app.container, 'Falsch verkauft? Stornieren')).toBeUndefined();
  });

  it('more than in stock warns and still sells', async () => {
    const { sales } = seed();
    const app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes('Kerze'));
    for (let i = 0; i < 4; i++) await click(tile(app.container, 'Kerze'));
    expect(app.text()).toContain('Mehr als im Bestand: Kerze.');
    expect((button(app.container, 'Verkaufen') as HTMLButtonElement).disabled).toBe(false);
    await click(button(app.container, 'Verkaufen'));
    await until(() => app.text().includes('Beleg B2026-00001'));
    expect(app.text()).toContain('Mehr verkauft als im Lager: Kerze (Bestand 3).');
    expect(sales.products[1]!.quantity).toBe(-1);
  });

  it('a gift goes without payment at 0 €; a reseller needs a customer; the device keeps the last channel', async () => {
    const { sales } = seed();
    sales.customers = [customer()];
    const app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes(honey));
    await type(field<HTMLSelectElement>(app.container, 'Verkaufsweg'), 'GIFT');
    await click(tile(app.container, honey));
    expect(app.text()).toContain('Summe: 0,00 €');
    expect(app.text()).toContain('ohne Bezahlung und ohne Erlös');
    await click(button(app.container, 'Verkaufen'));
    await until(() => sales.sales.length === 1);
    expect(sales.sales[0]).toMatchObject({ channel: 'GIFT', payment: 'NONE' });
    expect(sales.sales[0]!.lines[0]!.unitPriceCents).toBe(0);
    await click(button(app.container, 'Nächster Verkauf'));

    await type(field<HTMLSelectElement>(app.container, 'Verkaufsweg'), 'RESELLER');
    await click(tile(app.container, honey));
    expect(app.text()).toContain('Ein Verkauf an Wiederverkäufer braucht einen Kunden.');
    expect((button(app.container, 'Verkaufen') as HTMLButtonElement).disabled).toBe(true);
    await type(field<HTMLSelectElement>(app.container, 'Kunde (nötig bei Wiederverkäufern)'), 'c1');
    await click(button(app.container, 'Verkaufen'));
    await until(() => sales.sales.length === 2);
    expect(sales.sales[1]).toMatchObject({ channel: 'RESELLER', customerId: 'c1', buyer: { name: 'Hofladen Müller' } });
    expect(window.localStorage.getItem('imkerei.sales.channel')).toBe('RESELLER');
    // Only the channel and nothing about the customer stays on the device.
    expect(JSON.stringify({ ...window.localStorage })).not.toContain('Müller');

    unmountAll();
    const again = await renderApp({ path: '/sales' });
    await until(() => again.text().includes(honey));
    expect(field<HTMLSelectElement>(again.container, 'Kunde (nötig bei Wiederverkäufern)')).toBeTruthy();
  });

  it('without network two sales wait ("Nummer folgt"), go out with the network, and a repeat books nothing twice', async () => {
    const { server, sales } = seed();
    sales.customers = [customer()];
    const app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes(honey));
    await until(() => !(field<HTMLSelectElement>(app.container, 'Kunde (freiwillig)')).disabled);
    setOnline(false);
    server.fail['*'] = 0;
    await flush();
    // Customers need the network: the field says why.
    const pick = field<HTMLSelectElement>(app.container, 'Kunde (freiwillig)');
    expect(pick.disabled).toBe(true);
    expect(document.getElementById(pick.getAttribute('aria-describedby')!)?.textContent).toContain('Kunden gibt es nur mit Netz');

    await click(tile(app.container, honey));
    await click(button(app.container, 'Verkaufen'));
    await until(() => app.text().includes('Nummer folgt beim Abgleich'));
    expect(app.text()).toContain('Auf dem Gerät gespeichert');
    // A waiting sale has no receipt yet to reverse: the receipt says where it can be done later.
    expect(app.text()).toContain('sobald er übertragen ist');
    expect(queryButton(app.container, 'Falsch verkauft? Stornieren')).toBeUndefined();
    await click(button(app.container, 'Nächster Verkauf'));
    // The stock on the device went down by the sale.
    await until(() => app.text().includes('Bestand: 9 Stk.'));
    await click(tile(app.container, 'Kerze'));
    await click(tile(app.container, 'Kerze'));
    await click(button(app.container, 'Verkaufen'));
    await until(() => queueState().entries.length === 2);
    const entries = await listCommands();
    expect(entries.map((e) => [e.kind, e.group, e.label.sale])).toEqual([
      ['sale.create', 'sale', { lines: 1, totalCents: 650 }],
      ['sale.create', 'sale', { lines: 1, totalCents: 800 }],
    ]);
    for (const e of entries) {
      expect(e.body.clientId).toBe(e.id);
      expect(e.body.customerId).toBeUndefined();
      expect(e.body.date).toBe(NOW.toISOString());
    }

    // The queue names the sale by lines and sum, never a customer.
    await app.go('/queue');
    expect(app.text()).toContain('1 Position, 6,50 €');
    expect(app.text()).toContain('1 Position, 8,00 €');
    expect(app.text()).not.toContain('Müller');

    // The network is back; the first answer gets lost, the repeat finds the same sale.
    delete server.fail['*'];
    sales.losePost = 1;
    setOnline(true);
    await until(() => sales.sales.length >= 1);
    await syncNow({ force: true });
    await until(() => queueState().entries.length === 0);
    expect(sales.sales.map((s) => s.receiptNumber)).toEqual(['B2026-00001', 'B2026-00002']);
    expect(sales.calls.filter((c) => c === 'POST /api/sales')).toHaveLength(3);
    await app.go('/sales/list');
    await until(() => app.text().includes('B2026-00002'));
    expect(app.text()).toContain('B2026-00001');
  });

  it('started without network, the tiles come from the device; prices, reversal and the list say why they wait', async () => {
    const { server, sales } = seed();
    sales.sales = [];
    sales.sale({ lines: [line()] });
    const first = await renderApp({ path: '/sales' });
    await until(() => first.text().includes(honey));
    // The snapshot is written on the side.
    await flush();
    unmountAll();
    setOnline(false);
    server.fail['*'] = 0;
    const app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes(honey));
    expect(app.text()).toContain('Ohne Netz – Stand vom');
    await app.go('/sales/prices');
    await until(() => app.text().includes('Kerze'));
    const save = button(app.container, `Preis von Kerze speichern`) as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    expect(document.getElementById(save.getAttribute('aria-describedby')!)?.textContent).toContain('Ohne Netz geht das nicht');
  });

  it('the setup: "Später" until the next visit, "Jetzt nicht" until the next day; saved prices show on the tiles', async () => {
    const { sales } = seed();
    sales.products = sales.products.map((p) => ({ ...p, salePriceCents: null, vatRateDefault: true }));
    let app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes('Verkauf einrichten'));
    expect(app.text()).toContain('Schritt 1 von 2');
    expect(app.text()).toContain('bitte prüfen');
    await click(button(app.container, 'Später'));
    expect(app.text()).not.toContain('Verkauf einrichten');
    unmountAll();

    app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes('Verkauf einrichten'));
    await click(button(app.container, 'Jetzt nicht'));
    expect(Object.keys({ ...window.localStorage })).toEqual(['imkerei.sales.setupNotNow']);
    unmountAll();
    app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes('kein Preis'));
    expect(app.text()).not.toContain('Verkauf einrichten');
    unmountAll();

    vi.setSystemTime(new Date(NOW.getTime() + 24 * 60 * 60 * 1000));
    app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes('Verkauf einrichten'));
    // Step 1: the price of the honey with the default rate, which saving confirms.
    const row = [...app.container.querySelectorAll('li')].find((li) => li.querySelector('h4')?.textContent === honey)!;
    await type(row.querySelector('input')!, '6,50');
    await click(button(row, `Preis von ${honey} speichern`));
    await until(() => sales.products[0]!.salePriceCents === 650);
    expect(sales.products[0]).toMatchObject({ vatRateBp: 700, vatRateDefault: false });
    // The wizard stays open after the first price.
    await click(button(app.container, 'Weiter'));
    await until(() => app.text().includes('Ich verkaufe gewerblich'));
    await click(button(app.container, 'Fertig'));
    await until(() => app.text().includes('6,50 €'));
    expect(app.text()).toContain('7 % USt');
    expect(app.text()).toContain('kein Preis');
  });

  it('the setup: "Weiter" saves typed prices, stays on wrong input or without network, and "Fertig" needs a price', async () => {
    const { server, sales } = seed();
    sales.products = sales.products.map((p) => ({ ...p, salePriceCents: null, vatRateDefault: true }));
    const app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes('Verkauf einrichten'));
    const row = (name: string) => [...app.container.querySelectorAll('li')].find((li) => li.querySelector('h4')?.textContent === name)!;

    // Nothing typed: on to step 2, which says that nothing can be sold yet and offers no "Fertig".
    await click(button(app.container, 'Weiter'));
    await until(() => app.text().includes('Ich verkaufe gewerblich'));
    expect(app.text()).toContain('Ohne Preis kannst du nichts verkaufen.');
    expect(queryButton(app.container, 'Fertig')).toBeUndefined();
    expect(queryButton(app.container, 'Später')).toBeDefined();
    await click(button(app.container, 'Zurück'));
    await until(() => app.text().includes('Kerze'));

    // A wrong price: "Weiter" stays and the row says why; the right one is saved.
    await type(row(honey).querySelector('input')!, '6,50');
    await type(row('Kerze').querySelector('input')!, '4,555');
    await click(button(app.container, 'Weiter'));
    await until(() => app.text().includes('Nicht alle Preise ließen sich speichern.'));
    expect(row('Kerze').textContent).toContain('Bitte einen Preis wie 6,50 eingeben');
    expect(sales.products[0]!.salePriceCents).toBe(650);
    expect(app.text()).toContain('Schritt 1 von 2');

    // Without network the typed price stays and "Weiter" says so.
    setOnline(false);
    server.fail['*'] = 0;
    await flush();
    await type(row('Kerze').querySelector('input')!, '4,20');
    await click(button(app.container, 'Weiter'));
    expect(app.text()).toContain('Ohne Netz lassen sich die eingetragenen Preise nicht speichern.');
    expect(row('Kerze').querySelector('input')!.value).toBe('4,20');
    expect(sales.products[1]!.salePriceCents).toBeNull();

    // With network "Weiter" saves the candle and moves on; now "Fertig" is offered.
    delete server.fail['*'];
    setOnline(true);
    await flush();
    await click(button(app.container, 'Weiter'));
    await until(() => app.text().includes('Ich verkaufe gewerblich'));
    expect(sales.products[1]).toMatchObject({ salePriceCents: 420, vatRateDefault: false });
    expect(app.text()).not.toContain('Ohne Preis kannst du nichts verkaufen.');
    await click(button(app.container, 'Fertig'));
    await until(() => app.text().includes('4,20\u00a0€'));
  });
});

describe('prices', () => {
  it('a free rate and a price with a dot; wrong input is refused before it goes', async () => {
    const { sales } = seed();
    const app = await renderApp({ path: '/sales/prices' });
    await until(() => app.text().includes('Kerze'));
    const row = [...app.container.querySelectorAll('li')].find((li) => li.querySelector('h2')?.textContent === 'Kerze')!;
    const [price] = row.querySelectorAll('input');
    await type(price!, '4,555');
    await click(button(row, 'Preis von Kerze speichern'));
    expect(row.textContent).toContain('Bitte einen Preis wie 6,50 eingeben');
    await type(price!, '4.20');
    await type(row.querySelector('select')!, 'free');
    const free = row.querySelectorAll('input')[1]!;
    await type(free, '30');
    await click(button(row, 'Preis von Kerze speichern'));
    expect(row.textContent).toContain('Bitte einen Satz von 0 bis 27 % eingeben.');
    await type(free, '5,5');
    await click(button(row, 'Preis von Kerze speichern'));
    await until(() => sales.products[1]!.salePriceCents === 420);
    expect(sales.products[1]!.vatRateBp).toBe(550);
  });
});

describe('list and reversal', () => {
  function seedSales(sales: SalesFake) {
    sales.sale({ date: '2026-10-05T10:00:00.000Z', payment: 'CASH', lines: [line()] });
    sales.sale({ date: '2026-10-20T10:00:00.000Z', payment: 'CARD', channel: 'MARKET', lines: [line({ quantity: 2, grossCents: 1300 })] });
    sales.sale({ date: '2026-09-28T10:00:00.000Z', payment: 'CASH', lines: [line()] });
  }

  it('this month by default, filtered by payment; reversing asks first, then both show the link and no button', async () => {
    const { sales } = seed();
    seedSales(sales);
    const app = await renderApp({ path: '/sales/list' });
    await until(() => app.text().includes('B2026-00002'));
    expect(app.text()).toContain('B2026-00001');
    expect(app.text()).not.toContain('B2026-00003');
    expect(app.text()).toContain('anonym');
    const csv = app.container.querySelector<HTMLAnchorElement>('a[href^="/api/sales/csv"]')!;
    expect(new URL(csv.href).searchParams.get('from')).toBe('2026-09-30T22:00:00.000Z');
    await type(field<HTMLSelectElement>(app.container, 'Bezahlung'), 'CARD');
    expect(app.text()).not.toContain('B2026-00001');
    expect(app.text()).toContain('B2026-00002');
    await type(field<HTMLSelectElement>(app.container, 'Bezahlung'), '');
    await type(field<HTMLInputElement>(app.container, 'Von'), '2026-09-01');
    await until(() => app.text().includes('B2026-00003'));

    await click(app.container.querySelector('a[href="/sales/s1"]'));
    await until(() => app.text().includes('Beleg B2026-00001'));
    expect(app.text()).toContain('Los 2026-FT-01');
    await click(button(app.container, 'Stornieren'));
    expect(dialog().textContent).toContain('Es entsteht ein Gegenbeleg, die Ware geht zurück ins Lager. Das lässt sich nicht rückgängig machen.');
    expect(sales.calls.some((c) => c.endsWith('/reverse'))).toBe(false);
    await click(button(dialog(), 'Stornieren'));
    await until(() => app.text().includes('Storniert durch'));
    expect(queryButton(app.container, 'Stornieren')).toBeUndefined();
    await click(app.container.querySelector('a[href="/sales/s4"]'));
    await until(() => app.text().includes('Storno B2026-00004'));
    expect(app.text()).toContain('Storno von');
    expect(queryButton(app.container, 'Stornieren')).toBeUndefined();
  });

  it('a 409 on reversing is said in words; a cut list says so', async () => {
    const { server, sales } = seed();
    seedSales(sales);
    sales.truncated = true;
    const app = await renderApp({ path: '/sales/list' });
    await until(() => app.text().includes('gezeigt werden die neuesten 1000'));
    await app.go('/sales/s1');
    await until(() => app.text().includes('Beleg B2026-00001'));
    server.fail['POST /api/sales/s1/reverse'] = 409;
    await click(button(app.container, 'Stornieren'));
    await click(button(dialog(), 'Stornieren'));
    await until(() => app.text().includes('Dieser Verkauf ist schon storniert.'));
    expect(app.text()).not.toContain('server text');
  });
});

describe('customers', () => {
  it('create, change, export and delete; the sale keeps name and address', async () => {
    const { sales } = seed();
    const app = await renderApp({ path: '/sales/customers' });
    await until(() => app.text().includes('Noch keine Kunden'));
    await click(button(app.container, 'Kunde anlegen'));
    expect(dialog().textContent).toContain('Bitte keine sensiblen Angaben');
    await type(field(dialog(), 'Name'), 'Hofladen Müller');
    await type(field(dialog(), 'Ort'), 'Chemnitz');
    await click(button(dialog(), 'Speichern'));
    await until(() => app.text().includes('Hofladen Müller'));
    const c = sales.customers[0]!;
    expect(c).toMatchObject({ name: 'Hofladen Müller', city: 'Chemnitz', street: null });

    sales.sale({ customerId: c.id, buyer: { name: c.name, street: null, postalCode: null, city: 'Chemnitz', country: null }, lines: [line()] });
    await click(app.container.querySelector(`a[href="/sales/customers/${c.id}"]`));
    await until(() => app.text().includes('automatisch gelöscht'));
    await click(button(app.container, 'Bearbeiten'));
    await type(field(dialog(), 'Telefon'), '0371 123');
    await click(button(dialog(), 'Speichern'));
    await until(() => sales.customers[0]!.phone === '0371 123');
    const exp = app.container.querySelector<HTMLAnchorElement>(`a[href="/api/customers/${c.id}/export"]`)!;
    expect(exp.hasAttribute('download')).toBe(true);
    const file = (await (await fetch(exp.getAttribute('href')!)).json()) as { customer: { name: string }; sales: { buyer: { name: string } }[] };
    expect(file.customer.name).toBe('Hofladen Müller');
    expect(file.sales[0]!.buyer.name).toBe('Hofladen Müller');

    await click(button(app.container, 'Löschen'));
    expect(dialog().textContent).toContain('Kontaktdaten und Notizen werden gelöscht.');
    await click(button(dialog(), 'Löschen'));
    await until(() => app.path() === '/sales/customers');
    await until(() => app.text().includes('in 1 Verkauf bis 31.12.2029 erhalten'));
    await app.go('/sales/s1');
    await until(() => app.text().includes('Beleg B2026-00001'));
    expect(app.text()).toContain('Hofladen Müller, Chemnitz');
  });
});

describe('settings and report', () => {
  it.each([
    ['de', ['3 Jahre', '10 Jahre', 'bereits geschriebene behalten ihre Frist', 'Steuerberatung']],
    ['en', ['3 years', '10 years', 'sales already written keep their period', 'tax adviser']],
  ] as const)('%s: the switch explains the periods and saves', async (language, texts) => {
    const { sales } = seed();
    const app = await renderApp({ path: '/sales/settings', language });
    await until(() => app.text().includes(texts[0]));
    for (const x of texts) expect(app.text()).toContain(x);
    const sw = app.container.querySelector<HTMLInputElement>('input[role="switch"]')!;
    expect(sw.checked).toBe(false);
    await click(sw);
    await until(() => sales.commercial);
    expect(sales.calls).toContain('PUT /api/sales/settings');
  });

  it('three tables with the sums of the module', async () => {
    const { sales } = seed();
    const zero = { count: 0, grossCents: 0, vatCents: 0 };
    sales.summary = {
      year: 2026,
      reversals: 1,
      months: Array.from({ length: 12 }, (_, i) => ({ month: i + 1, ...(i === 9 ? { count: 1, grossCents: 1050, vatCents: 107 } : zero) })),
      channels: [
        { channel: 'MARKET', count: 0, grossCents: 0, vatCents: 0 },
        { channel: 'RESELLER', count: 1, grossCents: 1050, vatCents: 107 },
      ],
      payments: [{ payment: 'TRANSFER', count: 1, grossCents: 1050, vatCents: 107 }],
    };
    const app = await renderApp({ path: '/sales/report' });
    await until(() => app.text().includes('Je Monat'));
    const tables = [...app.container.querySelectorAll('table')];
    expect(tables).toHaveLength(3);
    const row = (table: HTMLTableElement, label: string) =>
      [...table.querySelectorAll('tbody tr')].find((r) => r.querySelector('th')?.textContent === label)?.textContent;
    expect(row(tables[0]!, 'Oktober')).toBe('Oktober110,50 €1,07 €');
    expect(row(tables[1]!, 'Wiederverkäufer')).toBe('Wiederverkäufer110,50 €1,07 €');
    expect(row(tables[2]!, 'Überweisung')).toBe('Überweisung110,50 €1,07 €');
    expect(app.text()).toContain('1 Storno');
    expect(app.text()).toContain('Ein stornierter Verkauf zählt in den Summen nicht mehr mit');
    // A table that may scroll sideways is a named region the keyboard reaches.
    const region = tables[0]!.parentElement!;
    expect(region.getAttribute('role')).toBe('region');
    expect(region.tabIndex).toBe(0);
    expect(document.getElementById(region.getAttribute('aria-labelledby')!)?.textContent).toBe('Je Monat');
    expect(sales.calls).toContain('GET /api/sales/summary?year=2026');
    expect(controls(app.container)).toContain('Auswertung');
  });
});

describe('products', () => {
  it('tiles show price, rate and stock; an item without price cannot be tapped', async () => {
    const { sales } = seed();
    sales.products = [saleProduct(), saleProduct({ itemId: 'p2', name: 'Wachs', category: 'OTHER', salePriceCents: null, vatRateBp: 1900, vatRateDefault: true })];
    const app = await renderApp({ path: '/sales' });
    await until(() => app.text().includes('Wachs'));
    expect(tile(app.container, 'Wachs').disabled).toBe(true);
    expect(app.text()).toContain('19 % USt · bitte prüfen');
    expect(app.text()).toContain('Ware ohne Preis lässt sich nicht verkaufen.');
    // Once above the tiles: the preset rate and the way to the prices.
    expect(app.text()).toContain('Bei Ware mit „bitte prüfen“ ist der Steuersatz nur vorgegeben.');
    expect(button(app.container, 'Zu den Preisen').getAttribute('href')).toBe('/sales/prices');
  });
});
