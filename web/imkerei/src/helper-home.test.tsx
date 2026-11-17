import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import en from './locales/en.json';
import de from './locales/de.json';
import { saveApiaries, saveHives, savePlans, saveRound } from './lib/offline';
import { enqueue } from './lib/queue';
import { createQuickCheckCommand } from './lib/save';
import { apiary, FakeServer, hive, inspection, ME } from './test/fake-server';
import { bindTab, button, controls, flush, queryButton, renderApp, type Rendered, until } from './test/helpers';
import { setOnline } from './test/setup';
import { type Me, RIGHT_HELP, RIGHT_READ, RIGHT_WRITE } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 16 November 2026, 10:00 local. */
const NOW = new Date('2026-11-16T09:00:00.000Z');
const BEFORE = new Date(NOW.getTime() - 60 * 60_000);
const T = de.today;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

/** A guest with the help right alone, as the core hands it out. */
const TOM: Me = { ...ME, name: 'Tom Gartenfreund', rights: [RIGHT_HELP], account: 'sub-tom' };

function helper() {
  const server = new FakeServer().install();
  server.me = { ...TOM };
  return server;
}

/** Garten (EDITOR) with Volk 1 overdue and today, Volk 2 tomorrow; Waldrand (VIEWER) with Volk 3 today. */
function seed(server: FakeServer) {
  server.apiaries = [
    apiary({ id: 'a1', name: 'Garten', role: 'EDITOR', isShared: true, ownerName: 'Anna Imkerin' }),
    apiary({ id: 'a2', name: 'Waldrand', role: 'VIEWER', isShared: true, ownerName: 'Anna Imkerin' }),
  ];
  server.hives = [
    hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' }),
    hive({ id: 'h2', name: 'Volk 2', apiaryId: 'a1' }),
    hive({ id: 'h3', name: 'Volk 3', apiaryId: 'a2' }),
  ];
  server.inspections = [
    inspection({ id: 'i1', hiveId: 'h1', date: '2026-11-12T10:00:00.000Z', isAllDay: true, status: 'OVERDUE' }),
    inspection({ id: 'i2', hiveId: 'h1', date: '2026-11-16T14:00:00.000Z', status: 'SCHEDULED' }),
    inspection({ id: 'i3', hiveId: 'h2', date: '2026-11-17T10:00:00.000Z', isAllDay: true, status: 'SCHEDULED' }),
    inspection({ id: 'i4', hiveId: 'h3', date: '2026-11-16T10:00:00.000Z', isAllDay: true, status: 'SCHEDULED' }),
  ];
}

/** The card of an apiary by the name in its h2. */
function card(root: ParentNode, name: string): HTMLElement {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === name);
  const c = h?.closest('section');
  if (!c) throw new Error(`no card "${name}"`);
  return c as HTMLElement;
}

const cardNames = (app: Rendered) => [...app.container.querySelectorAll('main h2, section > div > h2')].map((h) => h.textContent?.trim());
const menu = (app: Rendered) => [...(app.container.querySelector('vos-nav')?.children ?? [])].map((a) => a.textContent);
const href = (root: ParentNode, name: string) => button(root, name).getAttribute('href');

async function home(): Promise<Rendered> {
  const app = await renderApp({ path: '/' });
  await until(() => app.container.querySelector('h1')?.textContent === T.title && !app.container.querySelector('[data-slot="skeleton"]'));
  return app;
}

describe('the start with the help right alone', () => {
  it('is "Heute", not the apiaries; the menu holds exactly "Heute" and "Stände"', async () => {
    seed(helper());
    const app = await home();
    expect(app.path()).toBe('/');
    expect(document.title).toBe('Heute – Imkerei');
    expect(menu(app)).toEqual(['Heute', 'Stände']);
    expect(app.container.querySelector('vos-nav a[aria-current="page"]')?.textContent).toBe('Heute');
  });

  it('speaks English', async () => {
    seed(helper());
    const app = await renderApp({ path: '/', language: 'en' });
    await until(() => app.text().includes(en.today.round));
    expect(app.container.querySelector('h1')?.textContent).toBe('Today');
    expect(menu(app)).toEqual(['Today', 'Apiaries']);
    expect(card(app.container, 'Garten').textContent).toContain('by Anna Imkerin');
  });

  it.each([
    ['read', [RIGHT_READ]],
    ['read and help', [RIGHT_READ, RIGHT_HELP]],
    ['read and write', [RIGHT_READ, RIGHT_WRITE]],
  ])('with the right to read (%s) the overview stays', async (_, rights) => {
    const server = new FakeServer().install();
    seed(server);
    server.me = { ...ME, rights };
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Fällige Durchsichten'));
    expect(app.container.querySelector('h1')?.textContent).toBe('Übersicht');
    expect(menu(app)[0]).toBe('Übersicht');
    expect(app.text()).not.toContain(T.round);
  });
});

describe('the cards', () => {
  it('EDITOR: name, keeper, role, round, batch inspection and "Durchsicht starten" for each hive due', async () => {
    const server = helper();
    seed(server);
    const app = await home();
    const garten = card(app.container, 'Garten');
    expect(garten.querySelector('h2 a')?.getAttribute('href')).toBe('/apiaries/a1');
    expect(garten.textContent).toContain('von Anna Imkerin');
    expect(garten.textContent).toContain('Geteilt · Bearbeiten');
    expect(href(garten, T.round)).toBe('/apiaries/a1/round');
    expect(href(garten, T.batch)).toBe('/apiaries/a1/batch/new');
    // Volk 1 once, with its earliest plan (overdue); Volk 2 is due tomorrow only.
    const starts = [...garten.querySelectorAll('a')].filter((a) => a.textContent === T.inspect);
    expect(starts.map((a) => [a.getAttribute('aria-label'), a.getAttribute('href')])).toEqual([
      ['Durchsicht starten: Volk 1', '/inspections/i1/record'],
    ]);
    expect(garten.textContent).toContain('Überfällig');
    expect(garten.textContent).not.toContain('Volk 2');
    // The round is the first action of the card.
    expect(controls(garten).slice(0, 3)).toEqual(['Garten', T.round, T.batch]);
    expect(garten.textContent).not.toContain(T.viewOnly);
    // Only routes on the allowlist of helpers: the keeper's feed types for one apiary, no own stock.
    expect(server.calls().filter((c) => c.includes('/api/inventory') || c.includes('/api/treatments'))).toEqual([]);
    expect(server.calls().filter((c) => c.includes('/api/users/feed-types') && !c.includes('apiaryId='))).toEqual([]);
  });

  it('VIEWER: only "Ansehen" and the hint, no button to record', async () => {
    seed(helper());
    const app = await home();
    const waldrand = card(app.container, 'Waldrand');
    expect(waldrand.textContent).toContain('von Anna Imkerin');
    expect(waldrand.textContent).toContain('Geteilt · Ansehen');
    expect(waldrand.textContent).toContain(T.viewOnly);
    expect(controls(waldrand)).toEqual(['Waldrand', T.view]);
    expect(href(waldrand, T.view)).toBe('/apiaries/a2');
    expect(waldrand.textContent).not.toContain('Volk 3');
  });

  it('a hive due today with nothing overdue has "Durchsicht starten" for the plan of today', async () => {
    const server = helper();
    seed(server);
    server.inspections = server.inspections.filter((i) => i.id !== 'i1');
    const app = await home();
    expect(href(card(app.container, 'Garten'), 'Durchsicht starten: Volk 1')).toBe('/inspections/i2/record');
    expect(card(app.container, 'Garten').textContent).not.toContain('Überfällig');
  });

  it('those with something due come first, then by name', async () => {
    const server = helper();
    server.apiaries = [
      apiary({ id: 'a1', name: 'Anger', role: 'EDITOR', isShared: true }),
      apiary({ id: 'a2', name: 'Zaun', role: 'EDITOR', isShared: true }),
      apiary({ id: 'a3', name: 'Bach', role: 'VIEWER', isShared: true }),
    ];
    server.hives = [hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a2' })];
    server.inspections = [inspection({ id: 'i1', hiveId: 'h1', date: '2026-11-16T10:00:00.000Z', isAllDay: true, status: 'SCHEDULED' })];
    const app = await home();
    expect(cardNames(app)).toEqual(['Zaun', 'Anger', 'Bach']);
    expect(card(app.container, 'Anger').textContent).toContain('Heute ist nichts fällig.');
  });

  it('without shares says so', async () => {
    helper();
    const app = await home();
    expect(app.text()).toContain(T.empty);
    expect(queryButton(app.container, T.all)).toBeUndefined();
  });

  it('with 21 apiaries shows 20 and "Alle Stände"', async () => {
    const server = helper();
    server.apiaries = Array.from({ length: 21 }, (_, i) =>
      apiary({ id: `a${i}`, name: `Stand ${String(i).padStart(2, '0')}`, role: 'EDITOR', isShared: true }),
    );
    const app = await home();
    expect(cardNames(app)).toHaveLength(20);
    expect(cardNames(app).at(-1)).toBe('Stand 19');
    expect(href(app.container, T.all)).toBe('/apiaries');
  });

  it('with 20 apiaries has no "Alle Stände"', async () => {
    const server = helper();
    server.apiaries = Array.from({ length: 20 }, (_, i) => apiary({ id: `a${i}`, name: `Stand ${i}`, role: 'VIEWER', isShared: true }));
    const app = await home();
    expect(cardNames(app)).toHaveLength(20);
    expect(queryButton(app.container, T.all)).toBeUndefined();
  });
});

describe('the start without network', () => {
  async function stored() {
    await bindTab(TOM, BEFORE);
    await saveApiaries(
      {
        apiaries: [
          apiary({ id: 'a1', name: 'Garten', role: 'EDITOR', isShared: true, ownerName: 'Anna Imkerin' }),
          apiary({ id: 'a2', name: 'Waldrand', role: 'VIEWER', isShared: true, ownerName: 'Anna Imkerin' }),
          apiary({ id: 'a3', name: 'Wiese', role: 'EDITOR', isShared: true, ownerName: 'Anna Imkerin' }),
        ],
        pendingMemberships: 0,
      },
      BEFORE,
    );
    await saveRound({ apiary: { id: 'a1', name: 'Garten' }, hives: [] }, BEFORE);
    await saveHives('a1', [hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' }), hive({ id: 'h2', name: 'Volk 2', apiaryId: 'a1' })], BEFORE);
    await savePlans(
      'a1',
      [
        { id: 'p1', hiveId: 'h1', date: '2026-11-13T10:00:00.000Z', isAllDay: true, updatedAt: '2026-11-10T10:00:00.000Z' },
        { id: 'p2', hiveId: 'h2', date: '2026-11-18T10:00:00.000Z', isAllDay: true, updatedAt: '2026-11-10T10:00:00.000Z' },
      ],
      BEFORE,
    );
  }

  function offline() {
    const server = helper();
    seed(server);
    server.fail['*'] = 0;
    setOnline(false);
    return server;
  }

  it('shows the apiaries of the device with the snapshot hint, without the keeper, the plans from the device', async () => {
    await stored();
    offline();
    const app = await home();
    expect(app.text()).toContain('Ohne Netz – Stand vom 16.11.2026, 09:00');
    expect(app.text()).not.toContain('Anna Imkerin');
    const garten = card(app.container, 'Garten');
    expect(href(garten, T.round)).toBe('/apiaries/a1/round');
    expect(href(garten, T.batch)).toBe('/apiaries/a1/batch/new');
    expect(href(garten, 'Durchsicht starten: Volk 1')).toBe('/inspections/p1/record');
    expect(garten.textContent).not.toContain('Volk 2');
    // Wiese: no round on the device.
    const wiese = card(app.container, 'Wiese');
    expect(controls(wiese)).toEqual(['Wiese']);
    expect(wiese.textContent).toContain('Die Runde dieses Standes ist auf diesem Gerät nicht gespeichert.');
    expect(controls(card(app.container, 'Waldrand'))).toEqual(['Waldrand', T.view]);
    expect(cardNames(app)).toEqual(['Garten', 'Waldrand', 'Wiese']);
  });

  it('without a snapshot says the page needs the network once', async () => {
    await bindTab(TOM, BEFORE);
    offline();
    const app = await home();
    expect(app.text()).toContain(T.unavailable);
  });
});

describe('entries not sent yet', () => {
  const command = (hiveId: string) => ({ ...createQuickCheckCommand({ hiveId, apiaryId: 'a1', date: NOW.toISOString(), tags: ['calm'] }), kind: 'quickCheck.create' as const });

  it('two waiting entries of the own account: the hint with "2" and the way to /queue, also without network', async () => {
    await bindTab(TOM, BEFORE);
    await enqueue(command('h1'), { hiveName: 'Volk 1', apiaryName: 'Garten' }, 'h1');
    await enqueue(command('h2'), { hiveName: 'Volk 2', apiaryName: 'Garten' }, 'h2');
    const server = helper();
    seed(server);
    server.fail['*'] = 0;
    setOnline(false);
    const app = await home();
    await until(() => app.text().includes('2 Einträge sind noch nicht gesendet.'));
    const hint = [...app.container.querySelectorAll('[data-slot="alert"]')].find((a) => a.textContent?.includes('2 Einträge'))!;
    expect(hint.textContent).toContain('Geh vor dem Abmelden online, sonst sendet sie erst deine nächste Anmeldung auf diesem Handy (höchstens 14 Tage).');
    expect(href(hint, T.queue)).toBe('/queue');
    expect(controls(hint)).toEqual([T.queue]);
  });

  it('one entry is named in the singular', async () => {
    await bindTab(TOM, BEFORE);
    await enqueue(command('h1'), { hiveName: 'Volk 1', apiaryName: 'Garten' }, 'h1');
    const server = helper();
    seed(server);
    server.fail['*'] = 0;
    setOnline(false);
    const app = await home();
    await until(() => app.text().includes('1 Eintrag ist noch nicht gesendet.'));
  });

  it('without waiting entries there is no hint', async () => {
    seed(helper());
    const app = await home();
    await flush();
    expect(app.text()).not.toContain('noch nicht gesendet');
    expect(queryButton(app.container, T.queue)).toBeUndefined();
  });
});
