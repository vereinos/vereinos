import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { saveApiaries } from './lib/offline';
import { getSnapshot } from './lib/queue';
import { apiary, FakeServer, hive, ME, stockItem, treatmentProduct } from './test/fake-server';
import { bindTab, button, click, field, flush, menu, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole } from './types';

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

const KEEPERS = treatmentProduct({ id: '55555555-2222-4333-8444-555555555555', name: 'Thymovar vom Halter', userId: 'sub-keeper' });
const LOT = 'Charge des Mittels (optional)';
const ANNA = 'Anna Imkerin';

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? id.split(' ').map((x) => document.getElementById(x)?.textContent ?? '').join(' ') : undefined;
}

/** An apiary of someone else in role with a hive and the keeper's product KEEPERS, which has two open lots. */
function seed(server: FakeServer, role: ApiaryRole = 'EDITOR') {
  server.apiaries = [apiary({ role, isShared: role !== 'OWNER' })];
  server.hives = [hive()];
  server.keeperProducts = [{ ...KEEPERS }];
  // An own item for the same product must never be asked for at someone else's apiary.
  server.stockItems = [stockItem({ id: 'si-own', treatmentProductId: KEEPERS.id, unit: 'g' })];
  server.keeperLots = {
    [KEEPERS.id]: {
      unit: 'ml',
      lots: [
        { lotNumber: 'B2', expiryDate: '2026-12-02T00:00:00.000Z', quantity: 45 },
        { lotNumber: 'A1', expiryDate: null, quantity: 1500 },
      ],
    },
  };
}

const keeperCalls = (server: FakeServer) => server.calls().filter((c) => c.includes('/treatment-lots'));
const stockCalls = (server: FakeServer) => server.calls().filter((c) => c.includes('/api/inventory'));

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

describe('the lot of a treatment for a helper with EDITOR', () => {
  it('offers the open lots of the keeper without any stock; the chosen one is sent, the own stock is never asked', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { d } = await newTreatment();
    expect(keeperCalls(server)).toEqual([]);
    await choose(d, KEEPERS.id);
    expect(keeperCalls(server)).toEqual([`GET /api/apiaries/a1/treatment-lots?productId=${KEEPERS.id}`]);
    const lot = field<HTMLSelectElement>(d, LOT);
    expect(lot.tagName).toBe('SELECT');
    expect([...lot.options].map((o) => o.text)).toEqual([
      'Ohne Charge des Mittels',
      'B2 · noch 45 ml · bis 02.12.2026',
      'A1 · noch 1,5 l',
      'Andere Charge des Mittels eingeben …',
    ]);
    expect(reason(lot)).not.toContain('Im Lager');
    await type(lot, 'A1');
    expect(d.textContent).not.toContain('Im Lager');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/actions').details).toMatchObject({ productId: KEEPERS.id, lotNumber: 'A1' });
    expect(stockCalls(server)).toEqual([]);
  });

  it('"Andere Charge des Mittels eingeben" gives the text field; what is typed is sent', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { d } = await newTreatment();
    await choose(d, KEEPERS.id);
    await type(field<HTMLSelectElement>(d, LOT), '__OTHER_LOT__');
    await flush();
    const input = field(d, LOT);
    expect(input.tagName).toBe('INPUT');
    expect(document.activeElement).toBe(input);
    await type(input, 'X9');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/actions').details).toMatchObject({ lotNumber: 'X9' });
  });

  it('a product the keeper has no item for is free text and says nothing about the stock', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.keeperLots = {};
    const { d } = await newTreatment();
    await choose(d, KEEPERS.id);
    expect(keeperCalls(server)).toHaveLength(1);
    const lot = field(d, LOT);
    expect(lot.tagName).toBe('INPUT');
    expect(d.textContent).not.toContain('Keine offene Charge des Mittels');
    expect(d.textContent).not.toContain('Im Lager');
  });

  it('"Anderes Mittel" asks nothing', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { d } = await newTreatment();
    await choose(d, '__OTHER__');
    expect(field(d, LOT).tagName).toBe('INPUT');
    expect(keeperCalls(server)).toEqual([]);
  });

  it('a failed load shows no error, only the text field', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.fail['GET /api/apiaries/a1/treatment-lots'] = 500;
    const { d } = await newTreatment();
    await choose(d, KEEPERS.id);
    const lot = field(d, LOT);
    expect(lot.tagName).toBe('INPUT');
    expect(d.querySelector('[role="alert"]')).toBeNull();
    expect(d.textContent).not.toContain('server text');
  });

  it('without network asks nothing; the network going while the lots show turns the field into text', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { d } = await newTreatment();
    setOnline(false);
    await flush();
    await choose(d, KEEPERS.id);
    expect(field(d, LOT).tagName).toBe('INPUT');
    expect(keeperCalls(server)).toEqual([]);

    setOnline(true);
    await flush();
    await choose(d, '__OTHER__');
    await choose(d, KEEPERS.id);
    await type(field<HTMLSelectElement>(d, LOT), 'B2');
    setOnline(false);
    await flush();
    const lot = field(d, LOT);
    expect(lot.tagName).toBe('INPUT');
    expect(lot.value).toBe('B2');
  });

  it('a viewer gets no dialog and nothing is asked', async () => {
    const server = new FakeServer().install();
    seed(server, 'VIEWER');
    const app = await renderApp({ path: '/hives/h1' });
    await flush();
    expect(queryButton(app.container, 'Aktion erfassen')).toBeUndefined();
    expect(keeperCalls(server)).toEqual([]);
    expect(stockCalls(server)).toEqual([]);
  });
});

describe('the name of the keeper', () => {
  it('shows "Stand von …" in the list and "Halterin/Halter: …" at the apiary of someone else, as plain text', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ role: 'EDITOR', isShared: true, ownerName: ANNA }), apiary({ id: 'a2', name: 'Eigener Stand' })];
    const app = await renderApp({ path: '/apiaries' });
    const cards = [...app.container.querySelectorAll('ul[aria-label="Stände"] > li')].map((li) => li.textContent ?? '');
    expect(cards[0]).toContain(`Stand von ${ANNA}`);
    expect(cards[1]).not.toContain('Stand von');
    await click(button(app.container, 'Garten am Bach'));
    expect(app.text()).toContain(`Halterin/Halter: ${ANNA}`);
    // Text only, no link.
    expect([...app.container.querySelectorAll('a')].some((a) => a.textContent?.includes(ANNA))).toBe(false);
  });

  it('without a name says nothing', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ role: 'VIEWER', isShared: true, ownerName: null })];
    const app = await renderApp({ path: '/apiaries' });
    expect(app.text()).not.toContain('Stand von');
    await click(button(app.container, 'Garten am Bach'));
    expect(app.text()).not.toContain('Halterin/Halter');
    expect(app.text()).not.toContain('Unbekannt');
  });

  it('never goes into the snapshot; without network there is no name', async () => {
    await bindTab(ME);
    await saveApiaries({ apiaries: [apiary({ role: 'EDITOR', isShared: true, ownerName: ANNA })], pendingMemberships: 0 }, NOW);
    const stored = JSON.stringify(await getSnapshot('apiaries'));
    expect(stored).not.toContain('ownerName');
    expect(stored).not.toContain(ANNA);

    const server = new FakeServer().install();
    server.apiaries = [apiary({ role: 'EDITOR', isShared: true, ownerName: ANNA })];
    server.fail['*'] = 0;
    setOnline(false);
    const app = await renderApp({ path: '/apiaries' });
    await flush();
    expect(app.text()).toContain('Garten am Bach');
    expect(app.text()).not.toContain(ANNA);
  });
});

describe('the head of /apiaries', () => {
  it('has no link to the feed types; the menu leads there', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    const app = await renderApp({ path: '/apiaries' });
    expect(app.container.querySelector('main a[href="/feed-types"], header a[href="/feed-types"]')).toBeNull();
    expect([...app.container.querySelectorAll('a[href="/feed-types"]')].filter((a) => !a.closest('vos-nav'))).toEqual([]);
    expect(queryButton(app.container, 'Futtersorten')).toBeUndefined();
    await menu(app.container, 'Futtersorten');
    expect(app.path()).toBe('/feed-types');
  });
});
