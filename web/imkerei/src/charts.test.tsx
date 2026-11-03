import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { saveApiaries, saveHives } from './lib/offline';
import { snapshotKeys } from './lib/queue';
import { apiary, EMPTY_OBSERVATIONS, FakeServer, hive, inspection, ME, NO_SCORE } from './test/fake-server';
import { bindTab, click, flush, renderApp } from './test/helpers';
import { setOnline } from './test/setup';
import type { Inspection, Observations, Score } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

const NOW = new Date('2026-11-02T09:00:00.000Z');
const BEFORE = new Date(NOW.getTime() - 60 * 60_000);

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

let n = 0;
function ins(date: string, obs: Partial<Observations> = {}, score: Partial<Score> = {}, over: Partial<Inspection> = {}): Inspection {
  n += 1;
  return inspection({ id: `i${n}`, date, observations: { ...EMPTY_OBSERVATIONS, ...obs }, score: { ...NO_SCORE, ...score }, ...over });
}

const FULL = [
  ins('2026-08-10T10:00:00.000Z', { strength: 6, eggsFrames: 2, cappedBroodFrames: 4, honeyFrames: 3 }, { overallScore: 6, queenScore: 7 }),
  ins('2026-09-12T10:00:00.000Z', { strength: 7, eggsFrames: 3, cappedBroodFrames: 5, honeyFrames: 4 }, { overallScore: 7, queenScore: 8 }),
  ins('2026-10-20T10:00:00.000Z', { strength: 8, eggsFrames: 1, cappedBroodFrames: null, honeyFrames: 6 }, { overallScore: 7.5, queenScore: 8 }),
  ins('2026-11-10T10:00:00.000Z', { strength: 9 }, { overallScore: 9 }, { status: 'SCHEDULED' }),
];

function serve(list: Inspection[]) {
  const server = new FakeServer().install();
  server.apiaries = [apiary()];
  server.hives = [hive({ id: 'h1', name: 'Volk 1' })];
  server.inspections = list;
  return server;
}

const section = (root: ParentNode) => {
  const h2 = [...root.querySelectorAll('h2')].find((h) => h.textContent === 'Verlauf');
  return h2?.closest('section') ?? null;
};
const charts = (root: ParentNode) => [...root.querySelectorAll('svg[role="img"]')];
const titles = (root: ParentNode) => [...root.querySelectorAll('h3')].map((h) => h.textContent);
const label = (svg: Element) =>
  (svg.getAttribute('aria-labelledby') ?? '')
    .split(' ')
    .map((id) => document.getElementById(id)?.textContent)
    .join(' | ');

async function open(list: Inspection[]) {
  const server = serve(list);
  const app = await renderApp({ path: '/hives/h1' });
  await until(() => !!section(app.container) && !!section(app.container)!.querySelector('fieldset'));
  return { app, server, section: section(app.container)! };
}

describe('the history on the hive page', () => {
  it('draws a chart per kind with title and description from the completed inspections only', async () => {
    const { section: s } = await open(FULL);
    expect(titles(s)).toEqual(['Bewertung', 'Volksstärke', 'Brutnest', 'Vorräte']);
    const svgs = charts(s);
    expect(svgs).toHaveLength(4);
    for (const svg of svgs) {
      const [title, desc] = (svg.getAttribute('aria-labelledby') ?? '').split(' ');
      expect(svg.querySelector('title')?.id).toBe(title);
      expect(svg.querySelector('desc')?.id).toBe(desc);
    }
    expect(label(svgs[1]!)).toBe('Volksstärke | 3 Durchsichten, letzte 12 Monate. Zuletzt: Stärke 8 am 20.10.2026.');
    expect(label(svgs[0]!)).toBe(
      'Bewertung | 3 Durchsichten, letzte 12 Monate. Zuletzt: Gesamt 7,5 am 20.10.2026; Königin 8 am 20.10.2026.',
    );
    // The last capped brood is of September: each series says its own latest value.
    expect(label(svgs[2]!)).toContain('Verdeckelte Brut 5 am 12.09.2026');
    // The legend names the series.
    expect([...s.querySelectorAll('ul li')].map((li) => li.textContent)).toContain('Königin');
    // Colours only from the tokens.
    expect(svgs[0]!.innerHTML).not.toMatch(/style=|#[0-9a-f]{3}/i);
  });

  it('"Als Tabelle zeigen" opens a table with a row per inspection and the series as column heads', async () => {
    const { section: s } = await open(FULL);
    const details = s.querySelectorAll('details')[0]!;
    expect(details.querySelector('summary')?.textContent).toBe('Als Tabelle zeigen');
    expect(details.open).toBe(false);
    await click(details.querySelector('summary'));
    expect(details.open).toBe(true);
    const table = details.querySelector('table')!;
    expect([...table.querySelectorAll('thead th')].map((th) => [th.textContent, th.getAttribute('scope')])).toEqual([
      ['Datum', 'col'],
      ['Gesamt', 'col'],
      ['Königin', 'col'],
    ]);
    expect([...table.querySelectorAll('tbody tr')].map((tr) => [...tr.children].map((c) => c.textContent))).toEqual([
      ['10.08.2026', '6', '7'],
      ['12.09.2026', '7', '8'],
      ['20.10.2026', '7,5', '8'],
    ]);
    expect(table.querySelector('tbody th')?.getAttribute('scope')).toBe('row');
    // A value missing in a row is a dash.
    const brood = s.querySelectorAll('details')[2]!.querySelector('table')!;
    expect([...brood.querySelectorAll('tbody tr')][2]!.textContent).toContain('–');
  });

  it('has no brood and stores chart without frame counts, no score chart without a score', async () => {
    const { section: s } = await open([ins('2026-09-01T10:00:00.000Z', { strength: 5 }), ins('2026-10-01T10:00:00.000Z', { strength: 6 })]);
    expect(titles(s)).toEqual(['Volksstärke']);
    expect(charts(s)).toHaveLength(1);
  });

  it('says why there is no history with fewer than two inspections with values', async () => {
    const { section: s } = await open([
      ins('2026-09-01T10:00:00.000Z', { strength: 5 }),
      ins('2026-10-01T10:00:00.000Z'),
      ins('2026-10-20T10:00:00.000Z', { strength: 7 }, {}, { status: 'SCHEDULED' }),
    ]);
    expect(s.textContent).toContain('Für einen Verlauf braucht es mindestens zwei abgeschlossene Durchsichten.');
    expect(charts(s)).toHaveLength(0);
  });

  it('the period changes the points: an inspection of 9 months ago only with 12 months and all', async () => {
    const list = [
      ins('2026-02-01T10:00:00.000Z', { strength: 3 }),
      ins('2026-09-01T10:00:00.000Z', { strength: 5 }),
      ins('2026-10-01T10:00:00.000Z', { strength: 6 }),
    ];
    const { section: s } = await open(list);
    const radio = (name: string) => [...s.querySelectorAll('label')].find((l) => l.textContent === name)!.querySelector('input')!;
    const points = () => charts(s)[0]!.querySelectorAll('circle').length;
    expect(radio('12 Monate').checked).toBe(true);
    expect(points()).toBe(3);
    // Seven months without a value are no line: February stands alone.
    expect(charts(s)[0]!.querySelectorAll('polyline')).toHaveLength(1);
    expect(charts(s)[0]!.querySelector('polyline')!.getAttribute('points')!.split(' ')).toHaveLength(2);
    await click(radio('6 Monate'));
    expect(points()).toBe(2);
    expect(label(charts(s)[0]!)).toContain('2 Durchsichten, letzte 6 Monate');
    await click(radio('Alle'));
    expect(points()).toBe(3);
    expect(label(charts(s)[0]!)).toContain('gesamter Zeitraum');
  });

  it('in English with English dates', async () => {
    serve(FULL);
    const app = await renderApp({ path: '/hives/h1', language: 'en' });
    await until(() => [...app.container.querySelectorAll('h2')].some((h) => h.textContent === 'History'));
    expect(label(charts(app.container)[1]!)).toBe('Colony strength | 3 inspections, last 12 months. Latest: Strength 8 on 10/20/2026.');
  });
});

describe('the history without network', () => {
  it('from the snapshot says it needs the network and stores nothing new', async () => {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', [hive({ id: 'h1', name: 'Volk 1' })], BEFORE);
    const keys = await snapshotKeys();
    const stored = Object.keys(localStorage).sort();
    const server = serve(FULL);
    server.fail['*'] = 0;
    setOnline(false);
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes('Verläufe gibt es nur mit Netz.'));
    expect(section(app.container)).not.toBeNull();
    expect(charts(app.container)).toHaveLength(0);
    expect(server.sent).toEqual([]);
    expect(await snapshotKeys()).toEqual(keys);
    expect(Object.keys(localStorage).sort()).toEqual(stored);
  });

  it('says so when the list of inspections got no answer', async () => {
    const server = serve(FULL);
    server.fail['GET /api/inspections'] = 0;
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes('Verläufe gibt es nur mit Netz.'));
    expect(charts(app.container)).toHaveLength(0);
  });

  it('keeps the charts of a list loaded before the network went', async () => {
    const server = serve(FULL);
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => charts(app.container).length === 4);
    await app.go('/apiaries/a1');
    server.fail['*'] = 0;
    setOnline(false);
    await app.go('/hives/h1');
    await flush();
    expect(charts(app.container)).toHaveLength(4);
    expect(app.text()).not.toContain('Verläufe gibt es nur mit Netz.');
  });
});
