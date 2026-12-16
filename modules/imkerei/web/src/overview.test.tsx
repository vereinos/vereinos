import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { saveApiaries, saveHives, savePlans, saveRound } from './lib/offline';
import { removeSnapshot } from './lib/queue';
import { action, apiary, FakeServer, hive, inspection, ME, stockItem, stockMovement } from './test/fake-server';
import { bindTab, flush, queryButton, renderApp } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };

// The local day decides, in the time zone of the device.
process.env.TZ = 'Europe/Berlin';

/** Saturday 31 October 2026, 10:00 local. */
const NOW = new Date('2026-10-31T09:00:00Z');
const DAY = 24 * 60 * 60_000;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

async function until(check: () => boolean | Promise<boolean>, rounds = 80) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

function section(root: ParentNode, heading: string): HTMLElement | undefined {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  return h?.closest('section') ?? undefined;
}

/** The part of an apiary (its h3) in the due inspections. */
function apiaryPart(root: ParentNode, name: string): HTMLElement | undefined {
  const h = [...root.querySelectorAll('h3')].find((e) => e.textContent?.trim() === name);
  return h?.parentElement ?? undefined;
}

/** The list under a group heading (h4), or undefined without that group. */
function group(root: ParentNode, heading: string): HTMLUListElement | undefined {
  const h = [...root.querySelectorAll('h4')].find((e) => e.textContent?.trim() === heading);
  return h ? (document.querySelector<HTMLUListElement>(`ul[aria-labelledby="${h.id}"]`) ?? undefined) : undefined;
}

const due = (root: ParentNode) => section(root, 'Fällige Durchsichten')!;
const hints = (root: ParentNode) => section(root, 'Hinweise')!;
const hintLines = (root: ParentNode) =>
  [...hints(root).querySelectorAll('li')].map((li) => ({ text: li.textContent ?? '', href: li.querySelector('a')?.getAttribute('href') }));

/** Garten (own) with Volk 1 overdue and tomorrow, Waldrand (role) with Volk 2 today, archived Volk 3 overdue. */
function seed(server: FakeServer, { role = 'OWNER' }: { role?: ApiaryRole } = {}) {
  server.apiaries = [apiary({ id: 'a1', name: 'Garten' }), apiary({ id: 'a2', name: 'Waldrand', role })];
  server.hives = [
    hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' }),
    hive({ id: 'h2', name: 'Volk 2', apiaryId: 'a2' }),
    hive({ id: 'h3', name: 'Volk 3', apiaryId: 'a1', status: 'ARCHIVED' }),
  ];
  server.inspections = [
    inspection({ id: 'i1', hiveId: 'h1', date: '2026-10-28T10:00:00.000Z', isAllDay: true, status: 'OVERDUE' }),
    inspection({ id: 'i2', hiveId: 'h2', date: '2026-10-31T14:00:00.000Z', status: 'SCHEDULED' }),
    inspection({ id: 'i3', hiveId: 'h1', date: '2026-11-01T10:00:00.000Z', isAllDay: true, status: 'SCHEDULED' }),
    inspection({ id: 'i4', hiveId: 'h3', date: '2026-10-27T10:00:00.000Z', isAllDay: true, status: 'OVERDUE' }),
  ];
}

describe('the overview', () => {
  it('lists overdue and today of every apiary by the local day, from three list queries', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/' });
    await until(() => !!section(app.container, 'Fällige Durchsichten'));
    expect(app.container.querySelector('h1')?.textContent).toBe('Übersicht');
    expect(document.title).toBe('Übersicht – Imkerei');

    const garten = apiaryPart(due(app.container), 'Garten')!;
    expect(group(garten, 'Überfällig')?.textContent).toContain('Volk 1');
    expect(group(garten, 'Überfällig')?.textContent).toContain('28.10.2026');
    expect(group(garten, 'Heute')).toBeUndefined();
    const wald = apiaryPart(due(app.container), 'Waldrand')!;
    expect(group(wald, 'Heute')?.textContent).toContain('Volk 2');
    expect(group(wald, 'Überfällig')).toBeUndefined();
    // Apiaries by name, each a link; tomorrow and the archived hive stay out.
    expect([...due(app.container).querySelectorAll('h3 a')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([
      ['Garten', '/apiaries/a1'],
      ['Waldrand', '/apiaries/a2'],
    ]);
    expect(due(app.container).textContent).not.toContain('01.11.2026');
    expect(due(app.container).textContent).not.toContain('Volk 3');
    expect(due(app.container).querySelectorAll('li')).toHaveLength(2);
    expect(due(app.container).querySelector('a[href="/hives/h1"]')).not.toBeNull();
    expect(queryButton(garten, 'Durchsicht erfassen')?.getAttribute('href')).toBe('/inspections/i1/record');

    // The list queries of the page; useApiaries refreshes the snapshots of each apiary on the side, as on /apiaries.
    const lists = server.calls().filter((c) => /apiaryId=all|includeInactive|endDate/.test(c) && !c.includes('/api/actions'));
    expect(lists.sort()).toEqual(
      [
        'GET /api/hives?includeInactive=true',
        'GET /api/inspections/status/overdue?apiaryId=all',
        `GET /api/inspections?apiaryId=all&status=SCHEDULED&endDate=${encodeURIComponent('2026-10-31T22:59:59.999Z')}`,
        // The tasks of every apiary (W3), one query.
        'GET /api/tasks?apiaryId=all&status=open',
      ].sort(),
    );
    expect(server.calls().filter((c) => c === 'GET /api/apiaries')).toHaveLength(1);
  });

  it('a viewer sees the row without "Durchsicht erfassen"', async () => {
    const server = new FakeServer().install();
    seed(server, { role: 'VIEWER' });
    const app = await renderApp({ path: '/' });
    await until(() => !!section(app.container, 'Fällige Durchsichten'));
    const wald = apiaryPart(due(app.container), 'Waldrand')!;
    expect(group(wald, 'Heute')?.textContent).toContain('Volk 2');
    expect(queryButton(wald, 'Durchsicht erfassen')).toBeUndefined();
    expect(queryButton(wald, 'Verschieben')).toBeUndefined();
    expect(queryButton(apiaryPart(due(app.container), 'Garten')!, 'Durchsicht erfassen')).toBeDefined();
  });

  it('says when nothing is due, with the way to the apiaries, and that there are no notes', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    const app = await renderApp({ path: '/' });
    await until(() => !!hints(app.container)?.textContent?.includes('Keine Hinweise.'));
    expect(due(app.container).textContent).toContain('Heute ist nichts fällig.');
    expect(due(app.container).querySelector('a[href="/apiaries"]')?.textContent).toBe('Stände');
    expect(hints(app.container).querySelectorAll('li')).toHaveLength(0);
  });

  it('notes expired and soon expiring lots, low stock and running withdrawal periods, the most urgent first', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.stockItems = [
      stockItem({ id: 's1', name: 'Oxalsäure', minQuantity: 100 }),
      stockItem({ id: 's2', name: 'Ameisensäure', minQuantity: 2000 }),
      stockItem({ id: 's3', name: 'Leer', minQuantity: null }),
    ];
    server.stockMovements = [
      stockMovement({ id: 'm1', itemId: 's1', type: 'PURCHASE', quantity: 500 }),
      stockMovement({ id: 'm2', itemId: 's2', type: 'PURCHASE', quantity: 1000 }),
    ];
    server.stockLots = {
      s1: [
        { lotNumber: 'ALT', expiryDate: '2026-10-20T00:00:00.000Z', quantity: 200 },
        { lotNumber: 'BALD', expiryDate: '2026-11-10T00:00:00.000Z', quantity: 200 },
        { lotNumber: 'LANG', expiryDate: '2027-06-01T00:00:00.000Z', quantity: 100 },
      ],
      s2: [{ lotNumber: 'OHNE', expiryDate: null, quantity: 1000 }],
    };
    const treatment = (id: string, hiveId: string, daysAgo: number, until?: number) =>
      action({
        id,
        hiveId,
        type: 'TREATMENT',
        date: new Date(NOW.getTime() - daysAgo * DAY).toISOString(),
        details: {
          type: 'TREATMENT',
          product: 'AS',
          unit: 'ml',
          quantity: 20,
          ...(until === undefined ? {} : { withdrawalUntil: new Date(NOW.getTime() + until * DAY).toISOString() }),
        },
      });
    server.actions = [
      // 30 days 5 days ago: until 25 days on; 30 days 40 days ago: over; none at Volk 2; archived Volk 3.
      treatment('t1', 'h1', 5, 25),
      treatment('t2', 'h1', 40, -10),
      treatment('t3', 'h2', 2),
      treatment('t4', 'h3', 1, 20),
    ];
    const app = await renderApp({ path: '/' });
    await until(() => (hints(app.container)?.querySelectorAll('li').length ?? 0) > 0);
    expect(hintLines(app.container)).toEqual([
      { text: 'AbgelaufenOxalsäure: Charge des Mittels ALT ist am 20.10.2026 abgelaufen', href: '/inventory' },
      { text: 'Läuft bald abOxalsäure: Charge des Mittels BALD läuft am 10.11.2026 ab', href: '/inventory' },
      { text: 'MindestbestandAmeisensäure: Bestand 1 l, Mindestbestand 2 l', href: '/inventory' },
      { text: 'WartezeitVolk 1 (Garten): Wartezeit bis 25.11.2026 – keine Honigentnahme', href: '/hives/h1' },
    ]);
    // One query for the items, one per item with stock, one for the treatments of the last 365 days.
    const calls = server.calls();
    expect(calls.filter((c) => c.startsWith('GET /api/inventory/items/'))).toEqual([
      'GET /api/inventory/items/s1/lots',
      'GET /api/inventory/items/s2/lots',
    ]);
    expect(calls).toContain(
      `GET /api/actions?apiaryId=all&type=TREATMENT&startDate=${encodeURIComponent(new Date(NOW.getTime() - 365 * DAY).toISOString())}`,
    );
  });

  it('keeps the page when the stock fails, with a short note in its place', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.actions = [
      action({ id: 't1', hiveId: 'h2', type: 'TREATMENT', details: { type: 'TREATMENT', product: 'AS', unit: 'ml', quantity: 1, withdrawalUntil: '2026-11-05T10:00:00.000Z' } }),
    ];
    server.fail['GET /api/inventory/items'] = 500;
    const app = await renderApp({ path: '/' });
    await until(() => !!hints(app.container)?.textContent?.includes('Lager'));
    expect(hints(app.container).textContent).toContain('Hinweise zum Lager konnten nicht geladen werden.');
    expect(hintLines(app.container)).toEqual([
      { text: 'WartezeitVolk 2 (Waldrand): Wartezeit bis 05.11.2026 – keine Honigentnahme', href: '/hives/h2' },
    ]);
    expect(hints(app.container).textContent).not.toContain('Keine Hinweise.');
    expect(group(apiaryPart(due(app.container), 'Waldrand')!, 'Heute')).toBeDefined();
  });

  it('is the active menu entry at /, the apiaries at /apiaries', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/' });
    const active = () => [...app.container.querySelectorAll('vos-nav a[aria-current="page"]')].map((a) => a.textContent);
    expect(active()).toEqual(['Übersicht']);
    await app.go('/apiaries');
    expect(active()).toEqual(['Stände']);
  });
});

describe('the overview without network', () => {
  const BEFORE = new Date(NOW.getTime() - 60 * 60_000);

  async function stored({ plans = true }: { plans?: boolean } = {}) {
    await bindTab(ME, BEFORE);
    await saveApiaries(
      { apiaries: [apiary({ id: 'a1', name: 'Garten' }), apiary({ id: 'a2', name: 'Waldrand', role: 'VIEWER' })], pendingMemberships: 0 },
      BEFORE,
    );
    await saveHives('a1', [hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' }), hive({ id: 'h4', name: 'Volk 4', apiaryId: 'a1' })], BEFORE);
    if (plans) {
      await savePlans(
        'a1',
        [
          { id: 'p1', hiveId: 'h1', date: '2026-10-29T10:00:00.000Z', isAllDay: true },
          { id: 'p4', hiveId: 'h4', date: '2026-10-31T15:00:00.000Z', isAllDay: false },
          { id: 'p5', hiveId: 'h4', date: '2026-11-02T10:00:00.000Z', isAllDay: true },
        ],
        BEFORE,
      );
    }
  }

  function offline() {
    const server = new FakeServer().install();
    seed(server);
    server.fail['*'] = 0;
    setOnline(false);
    return server;
  }

  it('shows the plans on the device with the time of the snapshot, and no notes', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/' });
    await until(() => !!section(app.container, 'Fällige Durchsichten'));
    expect(app.container.querySelector('h1')?.textContent).toBe('Übersicht');
    expect(app.text()).toContain('Ohne Netz – Stand vom 31.10.2026, 09:00');
    const garten = apiaryPart(due(app.container), 'Garten')!;
    expect(group(garten, 'Überfällig')?.textContent).toContain('Volk 1');
    expect(group(garten, 'Heute')?.textContent).toContain('Volk 4');
    expect(due(app.container).textContent).not.toContain('02.11.2026');
    // Only apiaries where the person may edit hives keep their plans on the device.
    expect(apiaryPart(due(app.container), 'Waldrand')).toBeUndefined();
    expect(hints(app.container).textContent).toContain('Hinweise gibt es nur mit Netz.');
    expect(app.text()).not.toContain('Keine Verbindung zum Server');
  });

  it('says plainly that there is no overview without snapshots', async () => {
    // Signed in before (rights on the device), but no apiary was loaded.
    await bindTab(ME, BEFORE);
    offline();
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Ohne Netz ist die Übersicht nicht verfügbar.'));
    expect(app.text()).toContain('Öffne die Stände einmal mit Netz, dann geht es auch unterwegs.');
    expect(app.container.querySelector('h1')?.textContent).toBe('Übersicht');
    expect(section(app.container, 'Fällige Durchsichten')).toBeUndefined();
  });

  it('says that nothing is due when the device holds later plans only', async () => {
    await stored({ plans: false });
    await savePlans('a1', [{ id: 'p5', hiveId: 'h4', date: '2026-11-02T10:00:00.000Z', isAllDay: true }], BEFORE);
    offline();
    const app = await renderApp({ path: '/' });
    await until(() => !!section(app.container, 'Fällige Durchsichten'));
    expect(due(app.container).textContent).toContain('Heute ist nichts fällig.');
    expect(due(app.container).querySelectorAll('h3')).toHaveLength(0);
  });

  it('says the same with apiaries but without plans on the device', async () => {
    await stored({ plans: false });
    offline();
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Ohne Netz ist die Übersicht nicht verfügbar.'));
  });
});

describe('"Sammel-Durchsicht starten" on the overview', () => {
  const START = 'Sammel-Durchsicht starten';

  it('links each group of an apiary to its batch inspection, only where the person may edit hives', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/' });
    await until(() => !!section(app.container, 'Fällige Durchsichten'));
    const garten = apiaryPart(due(app.container), 'Garten')!;
    const link = queryButton(garten, 'Sammel-Durchsicht starten mit den Völkern unter „Überfällig“');
    expect(link?.getAttribute('href')).toBe('/apiaries/a1/batch/new?hives=h1');
    expect(link?.textContent?.trim()).toBe(START);
    const wald = apiaryPart(due(app.container), 'Waldrand')!;
    expect(queryButton(wald, 'Sammel-Durchsicht starten mit den Völkern unter „Heute“')?.getAttribute('href')).toBe(
      '/apiaries/a2/batch/new?hives=h2',
    );
  });

  it('a viewer gets none at that apiary', async () => {
    const server = new FakeServer().install();
    seed(server, { role: 'VIEWER' });
    const app = await renderApp({ path: '/' });
    await until(() => !!section(app.container, 'Fällige Durchsichten'));
    expect(queryButton(apiaryPart(due(app.container), 'Waldrand')!, START)).toBeUndefined();
    expect(queryButton(apiaryPart(due(app.container), 'Garten')!, START)).toBeDefined();
  });

  describe('without network', () => {
    const BEFORE = new Date(NOW.getTime() - 60 * 60_000);

    async function stored({ round }: { round: boolean }) {
      await bindTab(ME, BEFORE);
      await saveApiaries({ apiaries: [apiary({ id: 'a1', name: 'Garten' })], pendingMemberships: 0 }, BEFORE);
      const hives = [hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' })];
      await saveHives('a1', hives, BEFORE);
      await savePlans('a1', [{ id: 'p1', hiveId: 'h1', date: '2026-10-31T10:00:00.000Z', isAllDay: true }], BEFORE);
      if (round) await saveRound({ apiary: { id: 'a1', name: 'Garten' }, hives: [] }, BEFORE);
    }

    function offline() {
      const server = new FakeServer().install();
      seed(server);
      server.fail['*'] = 0;
      setOnline(false);
    }

    it('shows the link only with the round and the hives on the device', async () => {
      await stored({ round: true });
      offline();
      let app = await renderApp({ path: '/' });
      await until(() => !!queryButton(app.container, START));
      expect(queryButton(app.container, START)?.getAttribute('href')).toBe('/apiaries/a1/batch/new?hives=h1');

      await stored({ round: false });
      await removeSnapshot('round:a1');
      app = await renderApp({ path: '/' });
      await until(() => !!section(app.container, 'Fällige Durchsichten') && !!group(app.container, 'Heute'));
      for (let i = 0; i < 5; i++) await flush();
      expect(queryButton(app.container, START)).toBeUndefined();
    });

    it('with network but a silent module (status 0) the snapshots decide as without network', async () => {
      await stored({ round: false });
      const server = new FakeServer().install();
      seed(server);
      server.fail['GET /api/apiaries'] = 0;
      let app = await renderApp({ path: '/' });
      await until(() => !!group(app.container, 'Heute'));
      for (let i = 0; i < 5; i++) await flush();
      expect(group(app.container, 'Heute')?.textContent).toContain('Volk 1');
      expect(queryButton(app.container, START)).toBeUndefined();

      app.container.remove();
      await saveRound({ apiary: { id: 'a1', name: 'Garten' }, hives: [] }, BEFORE);
      app = await renderApp({ path: '/' });
      await until(() => !!queryButton(app.container, START));
      expect(queryButton(app.container, START)?.getAttribute('href')).toBe('/apiaries/a1/batch/new?hives=h1');
    });
  });
});
