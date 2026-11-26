import { beforeEach, describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import type { MyData } from './lib/mine';
import { FakeServer } from './test/fake-server';
import { click, eventually, plain, renderApp, until } from './test/helpers';
import { type Printing, stubPrinting } from './test/print';
import { RIGHT_CONFIRM, RIGHT_READ } from './types';

let server: FakeServer;
let printing: Printing;

const DATA: MyData = {
  donations: [
    { id: 'd-3', received_on: '2026-07-01', kind: 'MONEY', amount_cents: 3000, earmark: null, covered: { kind: 'receipt', number: '2026-0003' } },
    { id: 'd-2', received_on: '2026-05-01', kind: 'MONEY', amount_cents: 2500, earmark: 'Jugendarbeit', covered: null },
    { id: 'd-1', received_on: '2026-03-01', kind: 'MONEY', amount_cents: 1000, earmark: null, covered: { kind: 'proof' } },
  ],
  receipts: [
    { id: 'r-3', number: '2026-0003', kind: 'SINGLE_MONEY', issued_on: '2026-12-10', total_cents: 3000, state: 'ISSUED', replaced_by_number: null },
    { id: 'r-2', number: '2026-0002', kind: 'SINGLE_MONEY', issued_on: '2026-12-01', total_cents: 3000, state: 'REVOKED', replaced_by_number: '2026-0003' },
  ],
};

function setUp(rights: string[], mine: MyData | null) {
  server = new FakeServer();
  server.rights = rights;
  server.mine = mine === null ? null : structuredClone(mine);
  printing = stubPrinting(() => server);
}

beforeEach(() => setUp([], DATA));

const navLabels = (root: ParentNode) => [...root.querySelectorAll('vos-nav a')].map((a) => a.textContent);
const copyButtons = (root: ParentNode) =>
  [...root.querySelectorAll<HTMLElement>('button')].map((b) => plain(b.getAttribute('aria-label') ?? '')).filter((l) => l.startsWith('Abschrift'));

describe('Meine Spenden', () => {
  it('without spenden.lesen but with self there is only /mine, also from /', async () => {
    for (const path of ['/', '/receipts', '/settings', '/mine']) {
      const app = await renderApp({ path });
      await until(() => app.text().includes('2026-0003'));
      expect(app.path(), path).toBe('/mine');
      expect(app.container.querySelector('h1')?.textContent).toBe('Meine Spenden');
      expect(app.container.querySelector('vos-nav'), path).toBeNull();
      expect(app.text()).not.toContain('Kein Zugriff');
    }
    expect([...new Set(server.calls.map((c) => c.path))].sort()).toEqual(['/api/me', '/api/my']);
  });

  it('shows the hint, both lists newest first and a copy only for valid receipts', async () => {
    const app = await renderApp({ path: '/mine' });
    await until(() => app.text().includes('2026-0003'));
    const text = app.text();
    expect(text).toContain('Die Abschrift ist keine Zuwendungsbestätigung. Das unterschriebene Original bekommst du vom Verein.');
    expect(text).toContain('widerrufen, ersetzt durch Nr. 2026-0003');
    expect(text).toContain('Bestätigt mit Nr. 2026-0003');
    expect(text).toContain('Noch ohne Bestätigung');
    expect(text).toContain('Vereinfachter Nachweis');
    expect(text).toContain('Zweck: Jugendarbeit');
    expect(text.indexOf('01.07.2026')).toBeLessThan(text.indexOf('01.05.2026'));
    expect(copyButtons(app.container)).toEqual(['Abschrift ansehen: Nr. 2026-0003']);
  });

  it('opens the copy in a window and writes nothing else', async () => {
    const app = await renderApp({ path: '/mine' });
    const b = await eventually(() => [...app.container.querySelectorAll('button')].find((x) => x.getAttribute('aria-label') === 'Abschrift ansehen: Nr. 2026-0003')!);
    await click(b);
    await until(() => printing.blobs.length === 1);
    expect(await printing.blobs[0]!.text()).toContain('Abschrift 2026-0003');
    expect(server.calls.filter((c) => c.method !== 'GET').map((c) => [c.method, c.path, c.body])).toEqual([
      ['POST', '/api/my/receipts/r-3/copy', {}],
    ]);
  });

  it('says why a copy failed', async () => {
    server.failNext('POST', /\/copy$/, 404, 'not_found');
    const app = await renderApp({ path: '/mine' });
    await click(await eventually(() => app.container.querySelector<HTMLElement>('button[aria-label="Abschrift ansehen: Nr. 2026-0003"]')!));
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('Bestätigung nicht gefunden.');
  });

  it('with nothing recorded says so', async () => {
    setUp([], { donations: [], receipts: [] });
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Für dich sind keine Spenden erfasst.'));
    expect(copyButtons(app.container)).toEqual([]);
  });

  it('with spenden.lesen and self the menu has the extra entry', async () => {
    setUp([RIGHT_READ, RIGHT_CONFIRM], DATA);
    const app = await renderApp({ path: '/mine' });
    await until(() => app.text().includes('2026-0003'));
    expect(navLabels(app.container)).toEqual(['Zuwendungen', 'Spender', 'Bestätigungen', 'Einstellungen', 'Meine Spenden']);
    expect(app.container.querySelector('vos-nav a[aria-current="page"]')?.textContent).toBe('Meine Spenden');
  });

  it('with spenden.lesen without self there is no entry and no page', async () => {
    setUp([RIGHT_READ], null);
    const app = await renderApp({ path: '/mine' });
    await until(() => app.text().includes('Seite nicht gefunden') || app.text().includes('nicht gefunden'));
    expect(navLabels(app.container)).not.toContain('Meine Spenden');
    expect(server.callsTo('GET', '/api/my')).toEqual([]);
  });

  it('without spenden.lesen and without self there is "Kein Zugriff"', async () => {
    setUp([], null);
    for (const path of ['/', '/mine']) {
      const app = await renderApp({ path });
      await until(() => app.text().includes('Kein Zugriff'));
      expect(app.container.querySelector('vos-nav')).toBeNull();
    }
    expect(server.callsTo('GET', '/api/my')).toEqual([]);
  });

  it('speaks English from mine.*', async () => {
    const app = await renderApp({ path: '/mine', language: 'en' });
    await until(() => app.text().includes('2026-0003'));
    expect(app.container.querySelector('h1')?.textContent).toBe(en.mine.title);
    expect(app.text()).toContain(en.mine.copyNote);
    expect(Object.keys(en.mine).sort()).toEqual(Object.keys(de.mine).sort());
  });
});
