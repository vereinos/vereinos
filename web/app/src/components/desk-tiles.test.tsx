import { describe, expect, it } from 'vitest';
import { mergeTiles, parseDesk } from '@/lib/desk';
import { deskBody } from '@/test/desk';
import { flush, jsonResponse, renderApp, stubApi } from '@/test/render';
import { eventTime } from './desk-tiles';

const IMKEREI = { id: 'imkerei', name: { de: 'Imkerei', en: 'Beekeeping' }, url: 'https://imkerei.verein.example/' };

/** The entry of the source core.tiles for imkerei, as the core builds it (tiles.go). */
function entry(over: Record<string, unknown>) {
  return { source: 'core.tiles', id: 'imkerei', title: { byLang: { de: 'Offene Kontrollen', en: 'Open checks' } }, url: IMKEREI.url, ...over };
}

async function deskWith(tiles: unknown[], language: 'de' | 'en' = 'de') {
  stubApi({
    routes: {
      'GET /api/v1/desk': () =>
        jsonResponse(deskBody({ active: ['tiles'], sections: { today: [], new: [], wizards: [], tiles } })),
      'GET /api/v1/topbar': () =>
        jsonResponse({ account: { displayName: 'Erika' }, coreUrl: 'https://verein.example', modules: [IMKEREI], counters: {} }),
    },
  });
  const app = await renderApp({ settings: { scheme: 'system', language } });
  await flush();
  const tile = app.container.querySelector<HTMLElement>('section[aria-labelledby="desk-tiles-title"] li[data-tile="imkerei"]');
  if (!tile) throw new Error('no tile');
  return tile;
}

describe('desk tiles with data', () => {
  it('draws a count with the number in the accessible name', async () => {
    const tile = await deskWith([entry({ kind: 'count', count: 1234, url: 'https://imkerei.verein.example/kontrollen' })]);
    const links = tile.querySelectorAll('a');
    expect(links).toHaveLength(1);
    expect(links[0]!.getAttribute('href')).toBe('https://imkerei.verein.example/kontrollen');
    expect(links[0]!.getAttribute('aria-label')).toBe('Imkerei: 1.234 Offene Kontrollen');
    // The number is text, large, and the label stands next to it.
    expect(tile.querySelector('.text-display-small')?.textContent).toBe('1.234');
    expect(tile.textContent).toContain('Offene Kontrollen');
  });

  it('says the count sentence in English', async () => {
    const tile = await deskWith([entry({ kind: 'count', count: 3 })], 'en');
    expect(tile.querySelector('a')?.getAttribute('aria-label')).toBe('Beekeeping: 3 Open checks');
  });

  it('draws a list: the module name and each row as a link of its own', async () => {
    const tile = await deskWith([
      entry({
        kind: 'list',
        title: { byLang: { de: 'Stände mit Kontrolle' } },
        rows: [
          { title: { byLang: { de: 'Stand 1' } }, url: 'https://imkerei.verein.example/staende/1' },
          { title: { byLang: { de: 'Stand 2' } }, url: 'javascript:alert(1)' },
          { title: { byLang: { de: '<b>Stand 3</b>' } } },
        ],
      }),
    ]);
    const links = [...tile.querySelectorAll('a')];
    expect(links.map((a) => [a.textContent, a.getAttribute('href')])).toEqual([
      ['Imkerei', 'https://imkerei.verein.example/'],
      ['Stand 1', 'https://imkerei.verein.example/staende/1'],
    ]);
    expect(tile.querySelectorAll('a a')).toHaveLength(0);
    // 48 px targets: the module name and each row link, the row link as wide as its row.
    for (const a of links) expect(a.className).toContain('min-h-12');
    expect(links[1]!.className).toContain('w-full');
    for (const li of tile.querySelectorAll('ul li')) expect(li.className).toContain('min-h-12');
    const rows = [...tile.querySelectorAll('ul li')].map((li) => li.textContent);
    // An unsafe link is dropped, the row stays as text; HTML is text too.
    expect(rows).toEqual(['Stand 1', 'Stand 2', '<b>Stand 3</b>']);
    expect(tile.querySelector('b')).toBeNull();
    expect(tile.querySelector('ul')?.getAttribute('aria-label')).toBe('Einträge von Imkerei');
    expect(tile.textContent).toContain('Stände mit Kontrolle');
  });

  it('draws the next appointment with a time element', async () => {
    const at = new Date(Date.now() + 3 * 24 * 3600 * 1000);
    at.setSeconds(0, 0);
    const tile = await deskWith([entry({ kind: 'event', title: { byLang: { de: 'Imkertreffen' } }, at: at.toISOString() })]);
    const time = tile.querySelector('time');
    expect(time?.getAttribute('dateTime')).toBe(at.toISOString());
    const when = new Intl.DateTimeFormat('de', { weekday: 'long', hour: 'numeric', minute: '2-digit' }).format(at);
    expect(time?.textContent).toBe(when);
    expect(tile.textContent).toContain('Nächster Termin');
    expect(tile.querySelector('a')?.getAttribute('aria-label')).toBe(`Imkerei: nächster Termin „Imkertreffen“, ${when}`);
  });

  it('shows only the name without data, as before', async () => {
    const tile = await deskWith([]);
    const links = tile.querySelectorAll('a');
    expect(links).toHaveLength(1);
    expect(links[0]!.textContent).toBe('Imkerei');
    expect(links[0]!.getAttribute('aria-label')).toBeNull();
    expect(tile.querySelector('time, ul, .text-display-small')).toBeNull();
  });

  it('shows only the name when the data lacks what its kind needs', async () => {
    for (const bad of [entry({ kind: 'count' }), entry({ kind: 'list', rows: [] }), entry({ kind: 'event', at: 'gestern' }), entry({ kind: 'chart' })]) {
      const tile = await deskWith([bad]);
      expect(tile.textContent).toBe('Imkerei');
    }
  });
});

describe('tile data', () => {
  it('reads kind and at most five rows', () => {
    const rows = Array.from({ length: 7 }, (_, i) => ({ title: { byLang: { de: `Zeile ${i}` } }, url: '/x' }));
    const d = parseDesk(deskBody({ sections: { tiles: [entry({ kind: 'list', rows: [...rows, { url: '/ohne-titel' }] })] } }));
    const item = d.sections.tiles[0]!;
    expect(item.kind).toBe('list');
    expect(item.rows).toHaveLength(5);
    const [tile] = mergeTiles([IMKEREI], [], d.sections.tiles, 'de');
    expect(tile!.data?.kind).toBe('list');
    expect(tile!.count).toBeUndefined();
  });

  it('says today and tomorrow, else the weekday or the date', () => {
    const t = (key: string, o?: Record<string, string>) => `${key}|${o?.time ?? ''}`;
    const now = new Date(2026, 9, 25, 8, 0);
    const time = (d: Date) => new Intl.DateTimeFormat('de', { timeStyle: 'short' }).format(d);
    const today = new Date(2026, 9, 25, 18, 30);
    const tomorrow = new Date(2026, 9, 26, 9, 0);
    expect(eventTime(today, now, 'de', t)).toBe(`desk.tiles.eventToday|${time(today)}`);
    expect(eventTime(tomorrow, now, 'de', t)).toBe(`desk.tiles.eventTomorrow|${time(tomorrow)}`);
    const later = new Date(2026, 9, 29, 19, 0);
    expect(eventTime(later, now, 'de', t)).toBe(new Intl.DateTimeFormat('de', { weekday: 'long', hour: 'numeric', minute: '2-digit' }).format(later));
    const far = new Date(2026, 11, 1, 19, 0);
    expect(eventTime(far, now, 'de', t)).toBe(new Intl.DateTimeFormat('de', { dateStyle: 'medium', timeStyle: 'short' }).format(far));
  });
});
