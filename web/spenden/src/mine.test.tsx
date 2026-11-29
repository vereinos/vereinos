import { act } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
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
    { id: 'd-4', received_on: '2026-09-01', kind: 'IN_KIND', amount_cents: 15000, earmark: null, description: 'Rasenmäher', covered: { kind: 'receipt', number: '2026-0004' } },
    { id: 'd-3', received_on: '2026-07-01', kind: 'MONEY', amount_cents: 3000, earmark: null, description: null, covered: { kind: 'receipt', number: '2026-0003' } },
    { id: 'd-2', received_on: '2026-05-01', kind: 'MONEY', amount_cents: 2500, earmark: 'Jugendarbeit', description: null, covered: null },
    { id: 'd-1', received_on: '2026-03-01', kind: 'MONEY', amount_cents: 1000, earmark: null, description: null, covered: { kind: 'proof' } },
  ],
  receipts: [
    { id: 'r-4', number: '2026-0004', kind: 'SINGLE_IN_KIND', issued_on: '2026-12-11', total_cents: 15000, state: 'ISSUED', replaced_by_number: null },
    { id: 'r-1', number: '2026-0001', kind: 'SINGLE_MONEY', issued_on: '2026-11-01', total_cents: 500, state: 'REVOKED', replaced_by_number: null },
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
    expect(text).toContain(de.mine.copyNote);
    expect(de.mine.copyNote).toContain('Kasse');
    expect(text).toContain(de.mine.privacy);
    expect(text).toContain('ungültig, ersetzt durch Nr. 2026-0003 – bitte die neue verwenden');
    expect(text).toContain('ungültig (zurückgezogen) – frag bei der Kasse nach');
    expect(text).not.toContain('widerrufen');
    expect(text).toContain('Zuwendungsbestätigung Nr. 2026-0003');
    expect(text).toContain('Noch ohne Zuwendungsbestätigung');
    expect(text).toContain('Vereinfachter Nachweis: Bei bis zu 300 €');
    expect(text).toContain('Zweck: Jugendarbeit');
    expect(text).toContain('Sache: Rasenmäher');
    expect(text).toContain('Bestätigung über eine Sachspende');
    expect(text.indexOf('01.07.2026')).toBeLessThan(text.indexOf('01.05.2026'));
    expect(copyButtons(app.container)).toEqual(['Abschrift ansehen: Nr. 2026-0004', 'Abschrift ansehen: Nr. 2026-0003']);
  });

  it('says without "Kern" when the register is unavailable and loads again on retry', async () => {
    server.failNext('GET', /^\/api\/my$/, 503, 'core_unavailable');
    const app = await renderApp({ path: '/mine' });
    await until(() => app.text().includes(de.mine.unavailable));
    expect(app.text()).not.toContain('Kern');
    expect(de.mine.unavailable).not.toContain('Kern');
    expect(en.mine.unavailable).not.toContain('core');
    const retry = [...app.container.querySelectorAll<HTMLElement>('button')].find((b) => b.textContent === de.action.retry)!;
    await click(retry);
    await until(() => app.text().includes('2026-0003'));
  });

  it('opens the copy of a receipt for a gift in kind like one of money', async () => {
    const app = await renderApp({ path: '/mine' });
    await click(await eventually(() => app.container.querySelector<HTMLElement>('button[aria-label="Abschrift ansehen: Nr. 2026-0004"]')!));
    await until(() => printing.blobs.length === 1);
    expect(await printing.blobs[0]!.text()).toContain('Abschrift 2026-0004');
    expect(server.calls.filter((c) => c.method !== 'GET').map((c) => c.path)).toEqual(['/api/my/receipts/r-4/copy']);
  });

  it('shows a gift in kind without description as "Sache" when the key does not open it', async () => {
    const data = structuredClone(DATA);
    data.donations[0]!.description = null;
    setUp([], data);
    const app = await renderApp({ path: '/mine' });
    await until(() => app.text().includes('2026-0004'));
    expect(app.text()).not.toContain('Sache:');
    expect(app.text()).toContain('Sache');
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

  it('offline says why the copy is off', async () => {
    const app = await renderApp({ path: '/mine' });
    await until(() => app.text().includes('2026-0003'));
    expect(app.text()).not.toContain(de.mine.offline);
    const onLine = vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(false);
    try {
      await act(async () => window.dispatchEvent(new Event('offline')));
      expect(app.text()).toContain(de.mine.offline);
      const b = app.container.querySelector<HTMLButtonElement>('button[aria-label="Abschrift ansehen: Nr. 2026-0003"]')!;
      expect(b.disabled).toBe(true);
    } finally {
      onLine.mockRestore();
    }
  });

  it('with nothing recorded says so', async () => {
    setUp([], { donations: [], receipts: [] });
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Für dich sind noch keine Spenden erfasst.'));
    expect(app.text()).toContain('Das ist normal, wenn du dem Verein noch nichts gespendet hast. Fehlt etwas, frag bei der Kasse deines Vereins nach.');
    expect(copyButtons(app.container)).toEqual([]);
  });

  it('with nothing recorded says so in English, too', async () => {
    setUp([], { donations: [], receipts: [] });
    const app = await renderApp({ path: '/mine', language: 'en' });
    await until(() => app.text().includes('No donations are recorded for you yet.'));
    expect(app.text()).toContain("That is normal if you have not donated to the club yet. If something is missing, ask your club's treasurer.");
  });

  it('with spenden.lesen and self the menu has the extra entry', async () => {
    setUp([RIGHT_READ, RIGHT_CONFIRM], DATA);
    const app = await renderApp({ path: '/mine' });
    await until(() => app.text().includes('2026-0003'));
    expect(navLabels(app.container)).toEqual(['Zuwendungen', 'Spender', 'Bestätigungen', 'Einstellungen', 'Meine Spenden']);
    expect(app.container.querySelector('vos-nav a[aria-current="page"]')?.textContent).toBe('Meine Spenden');
  });

  it('with spenden.lesen without self /mine shows the empty state, the menu has no entry', async () => {
    setUp([RIGHT_READ], null);
    const app = await renderApp({ path: '/mine' });
    await until(() => app.text().includes(de.mine.empty));
    expect(app.container.querySelector('h1')?.textContent).toBe(de.mine.title);
    expect(app.text()).toContain(de.mine.emptyNext);
    expect(app.text()).not.toContain('nicht gefunden');
    expect(navLabels(app.container)).toEqual(['Zuwendungen', 'Spender', 'Bestätigungen', 'Einstellungen']);
    expect(app.container.querySelector('vos-nav a[aria-current="page"]')).toBeNull();
  });

  it('without spenden.lesen and without self /mine shows the empty state, "/" stays "Kein Zugriff"', async () => {
    setUp([], null);
    const mine = await renderApp({ path: '/mine' });
    await until(() => mine.text().includes(de.mine.empty));
    expect(mine.path()).toBe('/mine');
    expect(mine.container.querySelector('h1')?.textContent).toBe(de.mine.title);
    expect(mine.text()).toContain(de.mine.emptyNext);
    expect(mine.text()).not.toContain('Kein Zugriff');
    expect(mine.container.querySelector('vos-nav')).toBeNull();
    expect(copyButtons(mine.container)).toEqual([]);
    for (const path of ['/', '/receipts']) {
      const app = await renderApp({ path });
      await until(() => app.text().includes('Kein Zugriff'));
      expect(app.path(), path).toBe(path);
      expect(app.container.querySelector('vos-nav')).toBeNull();
    }
  });

  it('speaks English from mine.*', async () => {
    const app = await renderApp({ path: '/mine', language: 'en' });
    await until(() => app.text().includes('2026-0003'));
    expect(app.container.querySelector('h1')?.textContent).toBe(en.mine.title);
    expect(app.text()).toContain(en.mine.copyNote);
    expect(Object.keys(en.mine).sort()).toEqual(Object.keys(de.mine).sort());
  });
});
