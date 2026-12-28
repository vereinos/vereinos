import { act } from 'react';
import { beforeAll, describe, expect, it } from 'vitest';
import { CLUB_WIZARD_PATH } from '@/lib/club';
import { flush, jsonResponse, renderApp, stubApi, warmUp } from '@/test/render';

const PATH = '/verwaltung/verein';
// The first test takes several times as long as the next ones (docs/tests-unter-last.md).
beforeAll(() => warmUp(PATH));

const row = (c: HTMLElement) => c.querySelector<HTMLElement>('main dl[data-core-version]');
const healthCalls = (mock: ReturnType<typeof stubApi>) => mock.mock.calls.filter(([input]) => String(input) === '/vos/health').length;
const CLUB = { 'GET /api/v1/club': () => jsonResponse({ name: 'Testverein', color: null, guests_enabled: false }) };

describe('the version of the core on the club page', () => {
  it('shows "Version: VereinOS <version>" below the tiles and above the guests switch', async () => {
    stubApi({ health: { status: 'ok', version: '2026.12.6' }, routes: CLUB });
    const app = await renderApp({ path: PATH });
    await flush();
    const dl = row(app.container)!;
    expect(dl.querySelector('dt')!.textContent).toBe('Version');
    expect(dl.querySelector('dd')!.textContent).toBe('VereinOS 2026.12.6');
    expect(dl.querySelector('dd .select-text')).not.toBeNull();
    // Below the tiles, above "Allow guests".
    const guests = app.container.querySelector('#gaeste');
    expect(guests).not.toBeNull();
    expect(dl.compareDocumentPosition(guests!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('shows a development version as it is', async () => {
    stubApi({ health: { status: 'ok', version: 'dev+abc1234.dirty' }, routes: CLUB });
    const app = await renderApp({ path: PATH });
    await flush();
    expect(row(app.container)!.querySelector('dd')!.textContent).toBe('VereinOS dev+abc1234.dirty');
  });

  it('says it is checking while the core has not answered, then the error', async () => {
    let answer!: (r: Response) => void;
    stubApi({ routes: { ...CLUB, 'GET /vos/health': () => new Promise<Response>((resolve) => (answer = resolve)) } });
    const app = await renderApp({ path: PATH });
    await flush();
    expect(row(app.container)!.querySelector('dd')!.textContent).toBe('Version wird abgefragt …');
    expect(row(app.container)!.querySelector('[role="status"]')).not.toBeNull();
    await act(async () => answer(jsonResponse({ error: 'down' }, 503)));
    await flush();
    expect(row(app.container)!.querySelector('dd')!.textContent).toBe('Die Version ließ sich gerade nicht abfragen.');
    expect(app.container.querySelector('nav [data-core-version]')).toBeNull();
  });

  it('asks /vos/health once for the rail and the page together', async () => {
    const mock = stubApi({ health: { status: 'ok', version: '2026.12.6' }, routes: CLUB });
    const app = await renderApp({ path: PATH });
    await flush();
    expect(app.container.querySelector('nav [data-core-version]')!.textContent).toBe('VereinOS 2026.12.6');
    expect(row(app.container)!.querySelector('dd')!.textContent).toBe('VereinOS 2026.12.6');
    expect(healthCalls(mock)).toBe(1);
  });
});

describe('the tile of the setup wizard', () => {
  it.each([
    ['de', 'done', 'Angaben zum Verein ändern', 'Von selbst wird nichts neu angelegt.'],
    ['en', 'done', 'Change club details', 'Nothing new is created by itself.'],
    ['de', 'open', 'Verein einrichten', 'Schritt für Schritt.'],
    ['de', 'later', 'Verein einrichten', 'Schritt für Schritt.'],
    ['de', 'dismissed', 'Verein einrichten', 'Schritt für Schritt.'],
    ['en', 'open', 'Set up the club', 'step by step.'],
  ] as const)('%s, wizard %s: "%s"', async (language, state, label, hint) => {
    stubApi({ routes: { ...CLUB, 'GET /api/v1/club/wizard': () => jsonResponse({ state, step: 0 }) } });
    const app = await renderApp({ path: PATH, settings: { scheme: 'system', language } });
    await flush();
    const tiles = app.container.querySelectorAll(`main a[href="${CLUB_WIZARD_PATH}"]`);
    expect(tiles).toHaveLength(1);
    expect(tiles[0]!.textContent).toContain(label);
    expect(tiles[0]!.textContent).toContain(hint);
  });
});
