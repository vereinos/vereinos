import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { toActionInput } from './lib/actions';
import { listCommands, queueState } from './lib/queue';
import { action, apiary, BUILTIN_PRODUCTS, FakeServer, hive, inspection, stockItem, stockMovement, treatmentProduct } from './test/fake-server';
import { button, click, field, flush, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { Action, ApiaryRole } from './types';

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

const VARROMED = BUILTIN_PRODUCTS[0]!.id;
const MINE = treatmentProduct();
const KEEPERS = treatmentProduct({ id: '55555555-2222-4333-8444-555555555555', name: 'Thymovar vom Halter', userId: 'sub-keeper' });
const ITEM = stockItem({ id: 'si-1', treatmentProductId: MINE.id, unit: 'ml' });
const LOT = 'Charge des Mittels (optional)';

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? id.split(' ').map((x) => document.getElementById(x)?.textContent ?? '').join(' ') : undefined;
}

async function until(check: () => boolean | Promise<boolean>, rounds = 80) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

/** An own apiary (or one of role) with a hive, the product MINE and its item with two open lots, the one to expire first first. */
function seed(server: FakeServer, actions: Action[] = [], role: ApiaryRole = 'OWNER') {
  server.apiaries = [apiary({ role, isShared: role !== 'OWNER' })];
  server.hives = [hive()];
  server.actions = actions;
  server.treatmentProducts = [{ ...MINE }];
  server.keeperProducts = [{ ...KEEPERS }];
  server.stockItems = [{ ...ITEM }];
  server.stockMovements = [stockMovement({ itemId: ITEM.id, type: 'PURCHASE', quantity: 1545, supplier: 'Apotheke', lotNumber: 'A1' })];
  server.stockLots = {
    [ITEM.id]: [
      { lotNumber: 'B2', expiryDate: '2026-12-02T00:00:00.000Z', quantity: 45 },
      { lotNumber: 'A1', expiryDate: null, quantity: 1500 },
    ],
  };
}

const stockCalls = (server: FakeServer) => server.calls().filter((c) => c.includes('/api/inventory'));
const lotCalls = (server: FakeServer) => server.calls().filter((c) => c.endsWith('/lots'));

async function newTreatment() {
  const app = await renderApp({ path: '/hives/h1' });
  await click(button(app.container, 'Aktion erfassen'));
  const d = dialog();
  await type(field<HTMLSelectElement>(d, 'Art'), 'TREATMENT');
  await type(field(d, 'Datum'), '2026-10-28');
  await flush();
  return { app, d };
}

async function choose(d: HTMLElement, product: string) {
  await type(field<HTMLSelectElement>(d, 'Mittel'), product);
  await flush();
}

describe('the lot of a treatment at an own apiary', () => {
  it('offers the open lots of the item in the order of the server, with rest and expiry; the second one is sent', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { d } = await newTreatment();
    expect(stockCalls(server)).toEqual([]);
    await choose(d, MINE.id);
    expect(stockCalls(server)).toEqual(['GET /api/inventory/items', `GET /api/inventory/items/${ITEM.id}/lots`]);
    const lot = field<HTMLSelectElement>(d, LOT);
    expect(lot.tagName).toBe('SELECT');
    expect([...lot.options].map((o) => o.text)).toEqual([
      'Ohne Charge des Mittels',
      'B2 · noch 45 ml · bis 02.12.2026',
      'A1 · noch 1,5 l',
      'Andere Charge des Mittels eingeben …',
    ]);
    expect(reason(lot)).toBe('Im Lager: 1,545 l. Ohne Charge des Mittels fehlt sie im Bestandsbuch.');
    await type(lot, 'A1');
    expect(reason(field(d, LOT))).toBe('Im Lager: 1,545 l.');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/actions').details).toMatchObject({ productId: MINE.id, lotNumber: 'A1' });
    // The treatment booked on the stock: items and lots load anew after it.
    const calls = server.calls();
    const posted = calls.indexOf('POST /api/actions');
    expect(calls.slice(posted)).toEqual(expect.arrayContaining(['GET /api/inventory/items', `GET /api/inventory/items/${ITEM.id}/lots`]));
  });

  it('"Andere Charge des Mittels eingeben" gives an empty text field with the focus; what is typed is sent', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { d } = await newTreatment();
    await choose(d, MINE.id);
    await type(field<HTMLSelectElement>(d, LOT), 'B2');
    await type(field<HTMLSelectElement>(d, LOT), '__OTHER_LOT__');
    await flush();
    const input = field(d, LOT);
    expect(input.tagName).toBe('INPUT');
    expect(input.value).toBe('');
    expect(document.activeElement).toBe(input);
    await type(input, 'X9');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/actions').details).toMatchObject({ lotNumber: 'X9' });
  });

  it('a stored lot that is not open stays as text and goes back unchanged; an open one is chosen', async () => {
    const server = new FakeServer().install();
    const stored = action({
      id: 'x1',
      type: 'TREATMENT',
      details: { type: 'TREATMENT', product: MINE.name, productId: MINE.id, quantity: 5, unit: 'ml', lotNumber: 'ALT', withdrawalPeriodDays: 0 },
    });
    const open = action({
      id: 'x2',
      type: 'TREATMENT',
      date: '2026-10-20T10:00:00.000Z',
      details: { type: 'TREATMENT', product: MINE.name, productId: MINE.id, quantity: 5, unit: 'ml', lotNumber: 'B2', withdrawalPeriodDays: 0 },
    });
    seed(server, [stored, open]);
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Behandlung 5 ml Oxalsäure 3,5 % Ch.-B. ALT bearbeiten'));
    await flush();
    let d = dialog();
    const lot = field(d, LOT);
    expect(lot.tagName).toBe('INPUT');
    expect(lot.value).toBe('ALT');
    await type(field<HTMLTextAreaElement>(d, 'Notizen (optional)'), 'nur die Notiz');
    await submit(d, 'Speichern');
    expect(server.lastBody('PUT', '/api/actions/x1').details).toEqual({ ...toActionInput(stored).details });

    await click(button(app.container, 'Behandlung 5 ml Oxalsäure 3,5 % Ch.-B. B2 bearbeiten'));
    await flush();
    d = dialog();
    const chosen = field<HTMLSelectElement>(d, LOT);
    expect(chosen.tagName).toBe('SELECT');
    expect(chosen.value).toBe('B2');
  });

  it('a product without item or "Anderes Mittel" is free text without lots; an item without open lots says so', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { d } = await newTreatment();
    await choose(d, '__OTHER__');
    expect(field(d, LOT).tagName).toBe('INPUT');
    expect(stockCalls(server)).toEqual([]);
    await choose(d, VARROMED);
    expect(field(d, LOT).tagName).toBe('INPUT');
    expect(lotCalls(server)).toEqual([]);
    expect(d.textContent).not.toContain('Im Lager');

    server.stockLots[ITEM.id] = [];
    await choose(d, MINE.id);
    const lot = field(d, LOT);
    expect(lot.tagName).toBe('INPUT');
    expect(reason(lot)).toBe('Keine offene Charge des Mittels im Lager. Ohne Charge des Mittels fehlt sie im Bestandsbuch.');
  });

  it('a failed load shows no error, only the text field', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.fail[`GET /api/inventory/items/${ITEM.id}/lots`] = 500;
    const { d } = await newTreatment();
    await choose(d, MINE.id);
    const lot = field(d, LOT);
    expect(lot.tagName).toBe('INPUT');
    expect(reason(lot)).toBe('Ohne Charge des Mittels fehlt sie im Bestandsbuch.');
    expect(d.querySelector('[role="alert"]')).toBeNull();
  });
});

describe('the lot of a treatment elsewhere', () => {
  it.each<ApiaryRole>(['EDITOR', 'VIEWER'])('at an apiary of someone else (%s) asks nothing of the stock', async (role) => {
    const server = new FakeServer().install();
    seed(server, [], role);
    const app = await renderApp({ path: '/hives/h1' });
    if (role === 'EDITOR') {
      await click(button(app.container, 'Aktion erfassen'));
      const d = dialog();
      await type(field<HTMLSelectElement>(d, 'Art'), 'TREATMENT');
      await flush();
      for (const p of [KEEPERS.id, MINE.id]) {
        await choose(d, p);
        expect(field(d, LOT).tagName).toBe('INPUT');
      }
    }
    expect(stockCalls(server)).toEqual([]);
  });

  it('while the apiary is not loaded asks nothing of the stock', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.fail['GET /api/apiaries/a1'] = 500;
    await renderApp({ path: '/hives/h1' });
    await flush();
    expect(stockCalls(server)).toEqual([]);
  });

  it('without network asks nothing and says nothing; saving goes into the queue as before, the stored lot untouched', async () => {
    const server = new FakeServer().install();
    seed(server);
    const treatment = action({
      id: 'x3',
      inspectionId: 'i1',
      type: 'TREATMENT',
      details: { type: 'TREATMENT', product: MINE.name, productId: MINE.id, quantity: 5, unit: 'ml', lotNumber: 'B2', withdrawalPeriodDays: 0 },
    });
    server.inspections = [inspection({ actions: [treatment] })];
    const app = await renderApp({ path: '/inspections/i1/edit' });
    setOnline(false);
    await flush();
    await click(button(app.container, 'Behandlung 5 ml Oxalsäure 3,5 % Ch.-B. B2 bearbeiten'));
    await flush();
    const d = dialog();
    const lot = field(d, LOT);
    expect(lot.tagName).toBe('INPUT');
    expect(lot.value).toBe('B2');
    expect(reason(lot)).toBeUndefined();
    expect(d.textContent).not.toContain('Im Lager');
    expect(stockCalls(server)).toEqual([]);
    await submit(d, 'Übernehmen');
    await submit(app.container, 'Speichern');
    await until(() => queueState().entries.length === 1);
    const [cmd] = await listCommands();
    // Unchanged actions are not sent again: the module keeps the treatment with its lot.
    expect(cmd?.body.actions).toBeUndefined();
    expect(stockCalls(server)).toEqual([]);
  });

  it('the network going while the lots show turns the field into text with the lot chosen', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { d } = await newTreatment();
    await choose(d, MINE.id);
    await type(field<HTMLSelectElement>(d, LOT), 'B2');
    setOnline(false);
    await flush();
    const lot = field(d, LOT);
    expect(lot.tagName).toBe('INPUT');
    expect(lot.value).toBe('B2');
    expect(d.textContent).not.toContain('Im Lager');
  });
});
