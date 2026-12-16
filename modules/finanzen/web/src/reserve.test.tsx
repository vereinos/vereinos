import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import helpDe from '../../../../docs/hilfe/de/finanzen-ruecklagen.md?raw';
import helpEn from '../../../../docs/hilfe/en/finanzen-ruecklagen.md?raw';
import historyDe from '../../../../docs/hilfe/de/finanzen-ruecklagen-verlauf.md?raw';
import historyEn from '../../../../docs/hilfe/en/finanzen-ruecklagen-verlauf.md?raw';
import { activeItem } from './lib/nav';
import { reserveMovesCSVName } from './lib/reserves';
import { FakeServer } from './test/fake-server';
import { button, click, controls, plain, queryButton, renderApp, until } from './test/helpers';
import { type Printing, stubPrinting } from './test/print';
import { setWide } from './test/setup';
import { RIGHT_CLOSE, RIGHT_READ, RIGHT_SUB_CASH } from './types';

// The history of one reserve over every year (F6-iii).

let server: FakeServer;
let printing: Printing;
beforeEach(() => {
  server = new FakeServer();
  printing = stubPrinting(() => server);
});
afterEach(() => {
  vi.restoreAllMocks();
  setWide(false);
});

/**
 * "Neues Vereinsheim": 500,00 € in 2025 (one move recorded after the audit
 * note), nothing in between, in 2026 1.000,00 € allocated, a wrong
 * allocation reversed after the audit note and 200,00 € released.
 */
function sample() {
  const hall = server.addReserve({ name: 'Neues Vereinsheim', purpose: 'Bau des Vereinsheims', planned_year: 2028 });
  server.addReserveMove({ reserve_id: hall.id, year: 2025, amount_cents: 50000, decided_on: '2025-04-01', after_audit: true });
  const alloc = server.addReserveMove({ reserve_id: hall.id, amount_cents: 100000, decided_ref: 'Protokoll MV, TOP 5' });
  const wrong = server.addReserveMove({ reserve_id: hall.id, amount_cents: 999, decided_on: '2026-03-13' });
  const reversal = server.addReserveMove({ reserve_id: hall.id, amount_cents: 999, reverses_id: wrong.id, reason: 'Tippfehler', after_audit: true });
  server.addReserveMove({ reserve_id: hall.id, kind: 'RELEASE', amount_cents: 20000, decided_on: '2026-06-01', decided_body: 'MEMBERS_MEETING' });
  const idle = server.addReserve({ kind: 'FREE', name: 'Freie Rücklage', planned_year: null });
  return { hall, alloc, wrong, reversal, idle };
}

async function openReserve(path: string) {
  const app = await renderApp({ path });
  await until(() => !!app.container.querySelector('[data-reserve-head]') || app.text().includes(de.reserve.notFound) || app.text().includes('Kein Zugriff'));
  return app;
}

describe('the page of a reserve', () => {
  it('is reached by the name in the list of a year and leads back to that year (AK 7)', async () => {
    server.rights = [RIGHT_READ];
    const { hall } = sample();
    const app = await renderApp({ path: '/reserves?year=2025' });
    await until(() => !!app.container.querySelector('[data-reserves-total]'));
    const link = app.container.querySelector<HTMLAnchorElement>('[data-reserve="Neues Vereinsheim"] h3 a')!;
    expect(link.textContent).toBe('Neues Vereinsheim');
    expect(link.getAttribute('href')).toBe(`/reserves/${hall.id}?year=2025`);
    await click(link);
    await until(() => !!app.container.querySelector('[data-reserve-head]'));
    expect(app.path()).toBe(`/reserves/${hall.id}?year=2025`);
    expect(app.container.querySelector('h1')!.textContent).toBe(de.reserve.title);
    // The name is free text: never in the title of the tab.
    expect(document.title).not.toContain('Vereinsheim');
    expect(app.container.querySelector('vos-nav a[aria-current="page"]')?.textContent).toBe('Übersicht');
    const back = button(app.container, 'Rücklagen 2025');
    expect(back.getAttribute('href')).toBe('/reserves?year=2025');
  });

  it.each([false, true])('shows head, the figures of every year with the gap and every move by year (AK 7, wide %s)', async (wide) => {
    setWide(wide);
    server.rights = [RIGHT_READ, RIGHT_CLOSE];
    const { hall } = sample();
    const app = await openReserve(`/reserves/${hall.id}`);
    const head = plain(app.container.querySelector('[data-reserve-head]')!.textContent!);
    for (const s of ['Neues Vereinsheim', 'ArtZweckgebundene Rücklage (Nr. 1)', 'ZweckBau des Vereinsheims', 'Geplantes Jahr der Verwendung2028', 'Stand nach allen Bewegungen1.300,00 €']) {
      expect(head).toContain(s);
    }
    const years = [...app.container.querySelectorAll<HTMLElement>('[data-reserve-history] [data-year]')];
    expect(years.map((y) => y.getAttribute('data-year'))).toEqual(['2025', '2026']);
    expect(plain(years[0]!.textContent!)).toContain('500,00 €');
    expect(plain(years[1]!.textContent!)).toContain('1.300,00 €');
    expect(plain(years[1]!.textContent!)).toContain('200,00 €');
    expect(app.container.querySelector('[data-reserve-history] table') !== null).toBe(wide);
    // A card labels its large state on December 31st; the table has the column.
    if (!wide) expect(plain(years[1]!.querySelector('[data-closing]')!.textContent!)).toBe('Stand 31.12.1.300,00 €');
    // Every year leads to its list.
    expect([...app.container.querySelectorAll('[data-reserve-history] a')].map((a) => a.getAttribute('href'))).toEqual(['/reserves?year=2025', '/reserves?year=2026']);
    const groups = [...app.container.querySelectorAll<HTMLElement>('[data-moves-year]')];
    expect(groups.map((g) => g.getAttribute('data-moves-year'))).toEqual(['2025', '2026']);
    const y2026 = plain(groups[1]!.textContent!);
    for (const s of ['Bewegungen 2026', 'Vorstand', 'Mitgliederversammlung', 'Protokoll MV, TOP 5', 'Grund: Tippfehler', 'berichtigt die Zuführung vom 13.03.2026 über 9,99 €', '−200,00 €']) {
      expect(y2026).toContain(s);
    }
    expect(groups[1]!.querySelector('[data-reversed]')!.textContent).toBe(de.reserves.reversed);
    // Back to the last year with a move without ?year=.
    expect(button(app.container, 'Rücklagen 2026').getAttribute('href')).toBe('/reserves?year=2026');
    // Only reading, also with finanzen.abschliessen.
    for (const c of controls(app.container)) expect(c).not.toMatch(/anlegen|löschen|eintragen|Gegeneintrag/);
  });

  it('a reserve without a move says so and has no years', async () => {
    const { idle } = sample();
    const app = await openReserve(`/reserves/${idle.id}?year=2026`);
    expect(app.text()).toContain(de.reserve.noMoves);
    expect(app.container.querySelectorAll('[data-year]')).toHaveLength(0);
    expect(app.container.querySelector('[data-reserve-moves]')).toBeNull();
    expect(button(app.container, 'Rücklagen 2026').getAttribute('href')).toBe('/reserves?year=2026');
  });

  it('on 404 says "Rücklage nicht gefunden" with a way back (AK 7)', async () => {
    const app = await openReserve('/reserves/res-gone?year=2025');
    expect(app.text()).toContain(de.reserve.notFound);
    expect(button(app.container, de.reserves.title).getAttribute('href')).toBe('/reserves?year=2025');
  });

  it('prints with club and time; the controls are print:hidden', async () => {
    const { hall } = sample();
    const app = await openReserve(`/reserves/${hall.id}`);
    expect(app.container.querySelector('[data-print-reserves]')).not.toBeNull();
    expect(app.container.querySelector('[data-print-club]')!.textContent).toBe('TSV Musterstadt e. V.');
    expect(app.container.querySelector('[data-printed-at]')).not.toBeNull();
    for (const sel of ['[data-reserve-head]', '[data-reserve-history]', '[data-reserve-moves]', '[data-after-audit]']) {
      expect(app.container.querySelector(sel)!.closest('.print\\:hidden'), sel).toBeNull();
    }
    for (const b of app.container.querySelectorAll('main button')) expect(b.closest('.print\\:hidden'), b.textContent ?? '').not.toBeNull();
    const print = vi.fn();
    vi.stubGlobal('print', print);
    await click(button(app.container, 'Drucken'));
    expect(print).toHaveBeenCalledOnce();
  });
});

describe('recorded after the audit note (AK 8)', () => {
  it.each([false, true])('marks exactly the late moves in the list and on the page, as a chip with text and help (wide %s)', async (wide) => {
    setWide(wide);
    const { hall, alloc, wrong, reversal } = sample();
    const marked = (root: ParentNode) =>
      [...root.querySelectorAll('[data-move]')].filter((m) => m.querySelector('[data-after-audit]')).map((m) => m.getAttribute('data-move'));
    let app = await renderApp({ path: '/reserves?year=2026' });
    await until(() => !!app.container.querySelector('[data-reserves-total]'));
    expect(marked(app.container)).toEqual([reversal.id]);
    const chip = app.container.querySelector('[data-after-audit]')!;
    expect(chip.textContent).toBe('nach Prüfung eingetragen');
    expect(chip.parentElement!.querySelector('a[href$="/hilfe/finanzen-ruecklagen-verlauf#nach-pruefung"]')).not.toBeNull();
    for (const id of [alloc.id, wrong.id]) expect(marked(app.container)).not.toContain(id);

    app = await openReserve(`/reserves/${hall.id}`);
    const late = marked(app.container);
    expect(late).toHaveLength(2);
    expect(late).toContain(reversal.id);
    expect(late).not.toContain(alloc.id);
  });

  it('says it in English too', async () => {
    const { hall } = sample();
    const app = await renderApp({ path: `/reserves/${hall.id}`, language: 'en' });
    await until(() => !!app.container.querySelector('[data-after-audit]'));
    expect(app.container.querySelector('[data-after-audit]')!.textContent).toBe('recorded after audit');
    expect(app.container.querySelector('h1')!.textContent).toBe(en.reserve.title);
  });
});

describe('Rücklagen als CSV (AK 8)', () => {
  const saved = () => {
    const clicked: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      if (this.download) clicked.push(this.download);
    });
    return clicked;
  };

  it('in the list of a year saves ruecklagen-<year>.csv and is missing without a reserve with a move', async () => {
    server.rights = [RIGHT_READ];
    sample();
    const clicked = saved();
    const app = await renderApp({ path: '/reserves?year=2026' });
    await until(() => !!app.container.querySelector('[data-reserves-total]'));
    await click(button(app.container, de.reserves.csv));
    await until(() => clicked.length === 1);
    expect(clicked).toEqual(['ruecklagen-2026.csv']);
    expect(server.callsTo('GET', '/api/years/2026/reserves.csv')).toHaveLength(1);
    expect(await printing.blobs[0]!.text()).toContain('PURPOSE;130000');
    await until(() => app.text().includes('Heruntergeladen als ruecklagen-2026.csv.'));

    server.reserveMoves = [];
    const empty = await renderApp({ path: '/reserves?year=2026' });
    await until(() => !!empty.container.querySelector('[data-reserves-total]'));
    expect(queryButton(empty.container, de.reserves.csv)).toBeUndefined();
  });

  it('on the overview saves ruecklagen-<year>.csv and is missing without a reserve with a move', async () => {
    server.rights = [RIGHT_READ];
    const empty = await renderApp({ path: '/overview?year=2026' });
    await until(() => empty.text().includes(de.overview.csv) && server.callsTo('GET', '/api/years/2026/reserves').length > 0);
    expect(queryButton(empty.container, de.overview.reservesCsv)).toBeUndefined();

    sample();
    const clicked = saved();
    const app = await renderApp({ path: '/overview?year=2026' });
    await until(() => !!queryButton(app.container, de.overview.reservesCsv));
    expect(app.text()).toContain(de.overview.reservesCsvHint);
    await click(button(app.container, de.overview.reservesCsv));
    await until(() => clicked.length === 1);
    expect(clicked).toEqual(['ruecklagen-2026.csv']);
    expect(server.callsTo('GET', '/api/years/2026/reserves.csv')).toHaveLength(1);
  });
});

describe('Bewegungen als CSV (F6-iv AK 4)', () => {
  const saved = () => {
    const clicked: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      if (this.download) clicked.push(this.download);
    });
    return clicked;
  };

  it('with a move saves ruecklage-<first 8 characters of the id>.csv and says so', async () => {
    server.rights = [RIGHT_READ];
    const { hall } = sample();
    const clicked = saved();
    const app = await openReserve(`/reserves/${hall.id}`);
    const csv = button(app.container, de.reserve.csv);
    // Next to "Drucken", outline, stacked on a phone, not printed.
    expect(csv.parentElement).toBe(button(app.container, 'Drucken').parentElement);
    expect(csv.closest('.print\\:hidden')).not.toBeNull();
    await click(csv);
    await until(() => clicked.length === 1);
    const name = `ruecklage-${hall.id.slice(0, 8).replace(/[^0-9a-f-]/g, 'x')}.csv`;
    expect(clicked).toEqual([name]);
    expect(server.callsTo('GET', `/api/reserves/${hall.id}/moves.csv`)).toHaveLength(1);
    const text = await printing.blobs[0]!.text();
    expect(text).toContain(';Stand;130000');
    expect(text).not.toContain('Vereinsheim');
    await until(() => app.text().includes(`Heruntergeladen als ${name}.`));
    // Nothing of the answer stays in the browser.
    expect(Object.keys(localStorage).filter((k) => /reserve|csv/i.test(k))).toEqual([]);
  });

  it('is missing without a move', async () => {
    const { idle } = sample();
    const app = await openReserve(`/reserves/${idle.id}`);
    expect(queryButton(app.container, de.reserve.csv)).toBeUndefined();
    expect(button(app.container, 'Drucken')).toBeDefined();
  });

  it('says it in English too', async () => {
    const { hall } = sample();
    const app = await renderApp({ path: `/reserves/${hall.id}`, language: 'en' });
    await until(() => !!app.container.querySelector('[data-reserve-head]'));
    expect(button(app.container, en.reserve.csv)).toBeDefined();
    expect(en.reserve.csv).toBe('Moves as CSV');
    expect(de.reserve.csv).toBe('Bewegungen als CSV');
  });

  it('the file name never takes more than [0-9a-f-] from the id', () => {
    for (const [id, want] of [
      ['0b5e8f2a-1c3d-4e5f-8a9b-0c1d2e3f4a5b', 'ruecklage-0b5e8f2a.csv'],
      ['a b"c/dé', 'ruecklage-axbxcxdx.csv'],
      ['Ä0ß1 2345678', 'ruecklage-x0x1x234.csv'],
    ] as const) {
      expect(reserveMovesCSVName(id)).toBe(want);
    }
  });
});

describe('rights (AK 9)', () => {
  it('a sub cash box alone does not reach /reserves/:id, asks nothing of the reserves and sees no CSV', async () => {
    server.rights = [RIGHT_SUB_CASH];
    server.subCash = ['acc-cash'];
    const { hall } = sample();
    const app = await openReserve(`/reserves/${hall.id}`);
    expect(app.text()).toContain('Kein Zugriff');
    expect(app.text()).not.toContain('Vereinsheim');
    expect(server.calls.filter((c) => /reserve/.test(c.path))).toEqual([]);
    expect(queryButton(app.container, de.reserves.csv)).toBeUndefined();
    expect(queryButton(app.container, de.overview.reservesCsv)).toBeUndefined();
    expect(queryButton(app.container, de.reserve.csv)).toBeUndefined();
  });

  it('the overview entry of the menu is active below /reserves too', () => {
    expect(activeItem('/reserves/res-1')).toBe('/overview');
    expect(activeItem('/reserves')).toBe('/overview');
    expect(activeItem('/reservesx')).toBeNull();
  });
});

describe('help (AK 10)', () => {
  const anchors = (md: string) => [...md.matchAll(/\{#([a-z0-9-]+)\}/g)].map((m) => m[1]);
  const pages: Record<string, [string, string]> = { 'finanzen-ruecklagen': [helpDe, helpEn], 'finanzen-ruecklagen-verlauf': [historyDe, historyEn] };

  it('the page of the history has the sections verlauf and nach-pruefung in both languages, every page at most 60 lines', () => {
    for (const md of [historyDe, historyEn]) expect(anchors(md)).toEqual(expect.arrayContaining(['verlauf', 'nach-pruefung']));
    for (const md of [helpDe, helpEn, historyDe, historyEn]) expect(md.trimEnd().split('\n').length).toBeLessThanOrEqual(60);
  });

  it('every help link of the page points at a section that exists', async () => {
    const { hall } = sample();
    const app = await openReserve(`/reserves/${hall.id}`);
    const links = [...new Set([...app.container.querySelectorAll('a[href*="/hilfe/finanzen-ruecklagen"]')].map((a) => a.getAttribute('href')!.replace(/^.*\/hilfe\//, '')))];
    expect(links.sort()).toEqual(['finanzen-ruecklagen#drucken', 'finanzen-ruecklagen-verlauf#nach-pruefung', 'finanzen-ruecklagen-verlauf#verlauf']);
    for (const l of links) {
      const [page, section] = l.split('#') as [string, string];
      for (const md of pages[page]!) expect(anchors(md)).toContain(section);
    }
  });
});
