import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { moveTargets } from './components/move-dialog';
import { reportYears, yearLabel } from './pages/year-report';
import { action, apiary, FakeServer, harvest, hive } from './test/fake-server';
import { button, click, eventually, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import { task } from './test/tasks-server';
import { type HiveMove, RIGHT_HELP, RIGHT_READ, RIGHT_WRITE, type YearReport } from './types';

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

/** The open <dialog>; a closed one is not there for a person. */
function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function section(root: ParentNode, heading: string): HTMLElement {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  if (!h) throw new Error(`no section "${heading}"`);
  return h.closest('section')!;
}

/** Two own apiaries, one shared by another keeper; two hives in the garden. */
function seed() {
  const server = new FakeServer().install();
  server.apiaries = [
    apiary({ id: 'a1', name: 'Garten am Bach' }),
    apiary({ id: 'a2', name: 'Waldrand' }),
    apiary({ id: 'a3', name: 'Geteilt', role: 'EDITOR', isShared: true, ownerName: 'Dieter Drohne' }),
  ];
  server.hives = [hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' }), hive({ id: 'h2', name: 'Volk 2', apiaryId: 'a1' })];
  return server;
}

function move(over: Partial<HiveMove> = {}): HiveMove {
  return {
    id: 'm1',
    hiveId: 'h1',
    groupId: 'g1',
    date: '2026-10-19T22:00:00.000Z',
    fromApiaryId: 'a2',
    fromApiaryName: 'Waldrand',
    toApiaryId: 'a1',
    toApiaryName: 'Garten am Bach',
    notes: null,
    latest: false,
    createdAt: '2026-10-20T08:00:00.000Z',
    ...over,
  };
}

describe('moveTargets', () => {
  const list = [
    apiary({ id: 'a1', name: 'Garten', role: 'OWNER' }),
    apiary({ id: 'a2', name: 'Wald', role: 'OWNER' }),
    apiary({ id: 'a3', name: 'Bei Dieter', role: 'EDITOR', isShared: true, ownerName: 'Dieter' }),
    apiary({ id: 'a4', name: 'Auch Dieter', role: 'EDITOR', isShared: true, ownerName: 'Dieter' }),
    apiary({ id: 'a5', name: 'Nur sehen', role: 'VIEWER', isShared: true, ownerName: 'Dieter' }),
    apiary({ id: 'a6', name: 'Bei Erika', role: 'EDITOR', isShared: true, ownerName: 'Erika' }),
  ];
  it.each([
    ['the keeper: its own others', list[0]!, ['a2']],
    ['a helper: the same keeper, as editor', list[2]!, ['a4']],
    ['a helper without the keeper name: none', { ...list[2]!, ownerName: null }, []],
  ])('%s', (_, from, want) => {
    expect(moveTargets(from, list).map((a) => a.id)).toEqual(want);
  });
});

describe('move dialog at the hive', () => {
  it('moves with the day of today preset, and the history shows it', async () => {
    const server = seed();
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Umsetzen'));
    const d = dialog();
    expect(d.textContent).toContain('Volk 1 umsetzen');
    expect(d.textContent).toContain('Bisher am Stand Garten am Bach');
    const to = field<HTMLSelectElement>(d, 'Neuer Stand');
    expect([...to.options].map((o) => o.textContent)).toEqual(['Stand wählen', 'Waldrand']);
    expect(field(d, 'Datum des Umzugs').value).toBe('2026-11-02');
    expect(field(d, 'Datum des Umzugs').max).toBe('2026-11-02');
    expect(queryButton(d, 'Abbrechen')).toBeDefined();
    await type(to, 'a2');
    await type(field<HTMLTextAreaElement>(d, 'Notiz (freiwillig)'), ' Raps ');
    await submit(d, 'Umsetzen');
    expect(server.sent.filter((s) => s.path === '/api/hives/moves')).toEqual([
      { method: 'POST', path: '/api/hives/moves', body: { hiveIds: ['h1'], toApiaryId: 'a2', date: '2026-11-02', notes: 'Raps' } },
    ]);
    expect(document.querySelector('dialog[open]')).toBeNull();
    const history = section(app.container, 'Aktionen');
    await eventually(() => {
      if (!history.textContent?.includes('Garten am Bach → Waldrand')) throw new Error('no move yet');
    });
    expect(history.textContent).toContain('Umgesetzt');
    expect(history.textContent).toContain('Raps');
  });

  it('takes the open task and the queen of the hive along', async () => {
    const server = seed();
    server.tasks = [task({ hiveId: 'h1', apiaryId: 'a1' })];
    const queen = server.addQueen('h1');
    server.syncQueens();
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Umsetzen'));
    const d = dialog();
    await type(field<HTMLSelectElement>(d, 'Neuer Stand'), 'a2');
    await submit(d, 'Umsetzen');
    await eventually(() => {
      if (!section(app.container, 'Aktionen').textContent?.includes('Garten am Bach → Waldrand')) throw new Error('no move yet');
    });
    expect(server.tasks.map((t) => [t.id, t.apiaryId, t.status])).toEqual([['t1', 'a2', 'OPEN']]);
    expect(server.queens.map((q) => [q.id, q.hiveId, q.status])).toEqual([[queen.id, 'h1', 'ACTIVE']]);
    const queenSection = section(app.container, 'Königin');
    expect(queenSection.textContent).not.toContain('Für dieses Volk ist keine Königin eingetragen.');
  });

  it('refuses a day in the future and a missing apiary on the device', async () => {
    const server = seed();
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Umsetzen'));
    const d = dialog();
    await type(field(d, 'Datum des Umzugs'), '2026-11-03');
    await submit(d, 'Umsetzen');
    expect(d.textContent).toContain('Das Datum darf nicht in der Zukunft liegen.');
    expect(d.textContent).toContain('Bitte ausfüllen.');
    expect(server.sent.some((s) => s.path === '/api/hives/moves')).toBe(false);
    await click(button(d, 'Abbrechen'));
    expect(document.querySelector('dialog[open]')).toBeNull();
  });

  it('points at an unfinished harvest that holds the hive, links it and keeps the hive', async () => {
    const server = seed();
    server.harvests = [harvest({ id: 'hv1', apiaryId: 'a1', status: 'IN_PROGRESS' })];
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Umsetzen'));
    const d = dialog();
    await eventually(() => {
      if (!d.textContent?.includes('Das Volk steht noch in einer Ernte')) throw new Error('no hint');
    });
    expect(d.querySelector('a[href="/harvests/hv1"]')?.textContent).toBe('Zur Ernte');
    const go = button(d, 'Umsetzen') as HTMLButtonElement;
    expect(go.disabled).toBe(true);
    expect(go.getAttribute('aria-describedby')).toBeTruthy();
    expect(d.textContent).toContain(document.getElementById(go.getAttribute('aria-describedby')!)!.textContent!);
  });

  it('says nothing about an unfinished harvest without the hive', async () => {
    const server = seed();
    server.harvests = [
      harvest({
        id: 'hv1',
        apiaryId: 'a1',
        status: 'IN_PROGRESS',
        harvestHives: [{ id: 'hh1', hiveId: 'h2', hiveName: 'Volk 2', framesTaken: 4, honeyAmountUnit: 'kg' }],
      }),
    ];
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Umsetzen'));
    const d = dialog();
    await eventually(() => {
      if (!server.fetch.mock.calls.some(([u]) => String(u) === '/api/harvests/hv1')) throw new Error('harvest not read yet');
    });
    expect(d.textContent).not.toContain('Ernte');
    expect((button(d, 'Umsetzen') as HTMLButtonElement).disabled).toBe(false);
  });

  it('says why the module refused and links the harvest', async () => {
    const server = seed();
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Umsetzen'));
    const d = dialog();
    // The harvest starts after the dialog read the harvests.
    server.harvests = [harvest({ id: 'hv1', apiaryId: 'a1', status: 'IN_PROGRESS' })];
    await type(field<HTMLSelectElement>(d, 'Neuer Stand'), 'a2');
    await submit(d, 'Umsetzen');
    expect(dialog().textContent).toContain('Schließe die Ernte ab und setze es dann um.');
    expect(dialog().querySelector('a[href="/harvests/hv1"]')?.textContent).toBe('Zur Ernte');
    expect(server.hives.find((h) => h.id === 'h1')!.apiaryId).toBe('a1');
  });

  it('is off without network', async () => {
    seed();
    const app = await renderApp({ path: '/hives/h1' });
    setOnline(false);
    await eventually(() => {
      if (!(button(app.container, 'Umsetzen') as HTMLButtonElement).disabled) throw new Error('still on');
    });
  });

  it('takes the place of the apiary in the form of the hive', async () => {
    seed();
    const app = await renderApp({ path: '/hives/h1/edit' });
    await eventually(() => field(app.container, 'Name'));
    expect(() => field(app.container, 'Stand')).toThrow();
    expect(app.text()).toContain('Den Stand änderst du mit „Umsetzen“ auf der Seite des Volks.');
  });

  it('"Umsetzen" in the form of the hive opens the dialog on its page', async () => {
    seed();
    const app = await renderApp({ path: '/hives/h1/edit' });
    const link = await eventually(() => {
      const a = [...app.container.querySelectorAll('a')].find((x) => x.textContent === 'Umsetzen');
      if (!a) throw new Error('no link yet');
      return a;
    });
    expect(link.getAttribute('href')).toBe('/hives/h1');
    await click(link);
    expect(app.path()).toBe('/hives/h1');
    await eventually(() => {
      if (!dialog().textContent?.includes('Volk 1 umsetzen')) throw new Error('no dialog yet');
    });
    // Said once: the router state is gone, back or a reload shows no dialog.
    expect(app.state()).toBeNull();
  });

  it('opens no dialog for whoever may only view', async () => {
    const server = seed();
    server.apiaries[0] = apiary({ id: 'a1', name: 'Garten am Bach', role: 'VIEWER', isShared: true });
    const app = await renderApp({ path: '/hives/h1', state: { move: true } });
    await eventually(() => {
      if (!app.text().includes('Volk 1')) throw new Error('no hive yet');
    });
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
  });
});

describe('history of the hive', () => {
  it('shows the moves among the actions, another apiary without its name, and undoes only the latest at once', async () => {
    const server = seed();
    server.moves = [
      move({ id: 'm1', date: '2026-09-01T22:00:00.000Z', fromApiaryId: null, fromApiaryName: null, toApiaryId: 'a2', toApiaryName: 'Waldrand' }),
      move({ id: 'm2', date: '2026-10-19T22:00:00.000Z', fromApiaryId: 'a2', fromApiaryName: 'Waldrand', toApiaryId: 'a1', toApiaryName: 'Garten am Bach' }),
    ];
    server.actions = [
      action({ id: 'x1', type: 'NOTE', notes: 'Ruhig', date: '2026-10-25T12:00:00.000Z' }),
      action({
        id: 'x2',
        type: 'HARVEST',
        harvestId: 'hv1',
        harvestApiary: { id: null, name: null },
        date: '2026-07-15T10:00:00.000Z',
        details: { type: 'HARVEST', amount: 8, unit: 'kg' },
      }),
    ];
    const app = await renderApp({ path: '/hives/h1' });
    const history = section(app.container, 'Aktionen');
    await eventually(() => {
      if (!history.textContent?.includes('Waldrand → Garten am Bach')) throw new Error('no moves yet');
    });
    const items = [...history.querySelectorAll('li')].map((li) => li.querySelector('p')?.textContent);
    expect(items).toEqual(['Notiz', 'Umgesetzt', 'Umgesetzt', 'Ernte']);
    expect(history.textContent).toContain('anderer Stand → Waldrand');
    expect(history.textContent).toContain('Stand der Ernte: anderer Stand');
    const undo = [...history.querySelectorAll('li button')].filter((b) => b.textContent?.trim() === 'Rückgängig');
    expect(undo).toHaveLength(1);
    expect(undo[0]!.getAttribute('aria-label')).toBe('Umzug Waldrand → Garten am Bach rückgängig machen');
    await click(undo[0]);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(server.sent.filter((s) => s.method === 'DELETE')).toEqual([{ method: 'DELETE', path: '/api/hives/h1/moves/m2', body: undefined }]);
    await eventually(() => {
      if (history.textContent?.includes('Waldrand → Garten am Bach')) throw new Error('still there');
    });
    expect(server.hives.find((h) => h.id === 'h1')!.apiaryId).toBe('a2');
    expect(history.querySelector('[role="status"]')?.textContent).toBe('Umzug rückgängig gemacht. Volk 1 steht wieder auf Waldrand.');
    // The button went with the move; the focus stays in the history.
    expect(document.activeElement?.textContent).toBe('Aktionen');
  });

  it('is busy while the undo runs and keeps the focus on it', async () => {
    const server = seed();
    server.moves = [move({ id: 'm2', latest: true })];
    let release = () => {};
    const gate = new Promise<void>((r) => (release = r));
    let deletes = 0;
    const fetch = server.fetch.getMockImplementation()!;
    server.fetch.mockImplementation(async (input, init) => {
      if (init?.method === 'DELETE') {
        deletes++;
        await gate;
      }
      return fetch(input, init);
    });
    const app = await renderApp({ path: '/hives/h1' });
    const history = section(app.container, 'Aktionen');
    const undo = await eventually(() => button(history, 'Rückgängig'));
    undo.focus();
    await click(undo);
    expect(undo.getAttribute('aria-busy')).toBe('true');
    expect(undo.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(undo);
    // A second click while it runs sends nothing more.
    await click(undo);
    expect(deletes).toBe(1);
    release();
    await eventually(() => {
      if (!history.querySelector('[role="status"]')?.textContent) throw new Error('not done');
    });
  });

  it.each([
    ['the earlier apiary is gone', null, [], 'Der frühere Stand ist gelöscht', null],
    ['the hive is in an open harvest', 'a2', [harvest({ id: 'hv9', apiaryId: 'a1', status: 'IN_PROGRESS' })], 'Schließe zuerst die Ernte ab', '/harvests/hv9'],
  ])('says what to do when the undo is refused: %s', async (_, fromApiaryId, harvests, text, link) => {
    const server = seed();
    server.moves = [move({ id: 'm2', latest: true, fromApiaryId, fromApiaryName: 'Waldrand' })];
    server.harvests = harvests;
    const app = await renderApp({ path: '/hives/h1' });
    const history = section(app.container, 'Aktionen');
    await eventually(() => {
      if (!queryButton(history, 'Rückgängig')) throw new Error('no undo yet');
    });
    await click(button(history, 'Rückgängig'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    const alert = await eventually(() => {
      const a = history.querySelector('li [role="alert"]');
      if (!a?.textContent?.includes(text)) throw new Error('no reason yet');
      return a;
    });
    expect(alert.closest('li')?.textContent).toContain('Umgesetzt');
    expect(alert.querySelector('a')?.getAttribute('href') ?? null).toBe(link);
    expect(server.hives.find((h) => h.id === 'h1')!.apiaryId).toBe('a1');
    expect(history.querySelector('[role="status"]')?.textContent).toBe('');
  });

  it('says so when a newer move came meanwhile (notLatest)', async () => {
    const server = seed();
    server.moves = [move({ id: 'm2', latest: true })];
    const app = await renderApp({ path: '/hives/h1' });
    const history = section(app.container, 'Aktionen');
    const undo = await eventually(() => button(history, 'Rückgängig'));
    server.moves.push(move({ id: 'm3', date: '2026-11-01T22:00:00.000Z', fromApiaryId: 'a1', fromApiaryName: 'Garten am Bach', toApiaryId: 'a2', toApiaryName: 'Waldrand' }));
    await click(undo);
    await eventually(() => {
      const a = history.querySelector('li [role="alert"]');
      if (!a?.textContent?.includes('Nur der jüngste Umzug lässt sich rückgängig machen.')) throw new Error('no reason yet');
    });
  });

  it('offers no undo to a viewer', async () => {
    const server = seed();
    server.apiaries[0] = apiary({ id: 'a1', name: 'Garten am Bach', role: 'VIEWER', isShared: true });
    server.moves = [move({ id: 'm2' })];
    const app = await renderApp({ path: '/hives/h1' });
    const history = section(app.container, 'Aktionen');
    await eventually(() => {
      if (!history.textContent?.includes('Waldrand → Garten am Bach')) throw new Error('no moves yet');
    });
    expect(queryButton(history, 'Rückgängig')).toBeUndefined();
    expect(queryButton(app.container, 'Umsetzen')).toBeUndefined();
  });
});

describe('moving several hives at the apiary', () => {
  it('asks for the hives and moves them together', async () => {
    const server = seed();
    const app = await renderApp({ path: '/apiaries/a1' });
    await click(await eventually(() => button(app.container, 'Völker umsetzen')));
    const d = dialog();
    expect(d.textContent).toContain('Welche Völker?');
    await type(field<HTMLSelectElement>(d, 'Neuer Stand'), 'a2');
    await submit(d, 'Umsetzen');
    expect(d.textContent).toContain('Wähle mindestens ein Volk.');
    await click(field(d, 'Volk 1'));
    await click(field(d, 'Volk 2'));
    await submit(d, 'Umsetzen');
    expect(server.sent.filter((s) => s.path === '/api/hives/moves').map((s) => s.body)).toEqual([
      { hiveIds: ['h1', 'h2'], toApiaryId: 'a2', date: '2026-11-02' },
    ]);
    expect(new Set(server.moves.map((m) => m.groupId)).size).toBe(1);
    expect(server.hives.map((h) => h.apiaryId)).toEqual(['a2', 'a2']);
  });
});

const REPORT: Partial<YearReport> = {
  total: { honeyKg: 12.5, feedKg: 5.12, feedUnweighed: 1, treatments: 2, inspections: 7, wintered: 2, overwintered: 1, losses: 1, active: 2 },
  honeyByApiary: [{ apiaryId: 'a1', name: 'Garten am Bach', kg: 12.5 }],
  activeByApiary: [
    { apiaryId: 'a1', name: 'Garten am Bach', count: 1 },
    { apiaryId: 'a2', name: 'Waldrand', count: 1 },
  ],
  hives: [
    { hiveId: 'h1', name: 'Volk 1', apiaryName: 'Waldrand', honeyKg: 12.5, feedKg: 5.12, feedUnweighed: 1, treatments: 2, inspections: 7, wintered: 1, overwintered: 1, losses: 0, active: 1 },
  ],
};

describe('year report', () => {
  it.each([
    ['the current year and ten before', '2026-06-01T12:00:00Z', 11, 2026],
    ['never before 2000', '2003-03-01T00:00:00Z', 4, 2003],
  ])('reportYears: %s', (_, now, length, first) => {
    const years = reportYears(new Date(now));
    expect(years).toHaveLength(length);
    expect(years[0]).toBe(first);
    expect(years.at(-1)).toBe(Math.max(2000, first - 10));
  });

  it('names the bee year with both years', () => {
    expect(yearLabel('calendar', 2026)).toBe('2026');
    expect(yearLabel('beeyear', 2026)).toBe('2026/27');
    expect(yearLabel('beeyear', 2099)).toBe('2099/00');
  });

  it('shows the totals, the apiaries and the hives, with print and CSV for the choice', async () => {
    const server = seed();
    server.yearReport = REPORT as YearReport;
    const app = await renderApp({ path: '/year-report' });
    await eventually(() => section(app.container, 'Insgesamt'));
    expect(app.text()).toContain('Das Bienenjahr beginnt am 1. August.');
    const total = section(app.container, 'Insgesamt');
    const rows = [...total.querySelectorAll('tr')].map((r) => [...r.children].map((c) => c.textContent));
    expect(rows).toEqual([
      ['Honig (kg)', '12,5'],
      ['Futter (kg)', '5,12'],
      ['Fütterungen ohne Gewicht', '1'],
      ['Behandlungen', '2'],
      ['Durchsichten', '7'],
      ['Eingewintert', '2'],
      ['Ausgewintert', '1'],
      ['Winterverluste', '1'],
      ['Aktive Völker am 01.01.2026', '2'],
    ]);
    expect(section(app.container, 'Honig je Stand der Ernte').textContent).toContain('Garten am Bach12,5');
    expect(section(app.container, 'Völker am 01.01.2026 je Stand').textContent).toContain('Waldrand1');
    expect(section(app.container, 'Je Volk').textContent).toContain('Volk 1Waldrand12,5');
    const print = button(app.container, 'Druckansicht öffnen') as HTMLAnchorElement;
    const csv = button(app.container, 'CSV herunterladen') as HTMLAnchorElement;
    expect(print.getAttribute('href')).toBe('/api/reports/year/print?basis=calendar&year=2026');
    expect(print.target).toBe('_blank');
    expect(csv.getAttribute('href')).toBe('/api/reports/year/csv?basis=calendar&year=2026');

    await type(field<HTMLSelectElement>(app.container, 'Zeitraum'), 'beeyear');
    await type(field<HTMLSelectElement>(app.container, 'Jahr'), '2025');
    expect([...field<HTMLSelectElement>(app.container, 'Jahr').options][0]!.textContent).toBe('2026/27');
    await type(field(app.container, 'Stichtag der Völkerzahl'), '2025-12-15');
    expect(csv.getAttribute('href')).toBe('/api/reports/year/csv?basis=beeyear&year=2025&cutoff=2025-12-15');
    await eventually(() => {
      if (!app.text().includes('Zeitraum 01.08.2025 bis 31.07.2026.')) throw new Error('old period');
    });
    expect(server.fetch.mock.calls.map(([u]) => String(u)).filter((u) => u.startsWith('/api/reports'))).toContain(
      '/api/reports/year?basis=beeyear&year=2025&cutoff=2025-12-15',
    );
    // Another year starts over at its 1 January.
    await type(field<HTMLSelectElement>(app.container, 'Jahr'), '2024');
    expect(field(app.container, 'Stichtag der Völkerzahl').value).toBe('2024-01-01');
    expect(csv.getAttribute('href')).toBe('/api/reports/year/csv?basis=beeyear&year=2024');
  });

  it('shows each hive as a card below md and as a table row from md, by CSS alone', async () => {
    const server = seed();
    server.yearReport = REPORT as YearReport;
    const app = await renderApp({ path: '/year-report' });
    const hives = await eventually(() => section(app.container, 'Je Volk'));
    await eventually(() => {
      if (!hives.querySelector('dl')) throw new Error('no cards yet');
    });
    const cards = hives.querySelector('ul')!;
    expect(cards.className.split(' ')).toContain('md:hidden');
    expect(hives.querySelector('[role="region"]')!.className.split(' ')).toEqual(expect.arrayContaining(['hidden', 'md:block']));
    const card = cards.querySelector('li')!;
    expect(card.querySelector('h3')?.textContent).toBe('Volk 1');
    const pairs = [...card.querySelectorAll('dt')].map((dt) => [dt.textContent, dt.nextElementSibling?.textContent]);
    expect(pairs).toEqual([
      ['Stand', 'Waldrand'],
      ['Honig kg', '12,5'],
      ['Futter kg', '5,12'],
      ['ohne Gewicht', '1'],
      ['Behandlungen', '2'],
      ['Durchsichten', '7'],
      ['Eingewintert', '1'],
      ['Ausgewintert', '1'],
      ['Verluste', '0'],
      ['Am Stichtag', '1'],
    ]);
    // The same terms as the heads of the table.
    const heads = [...hives.querySelectorAll('thead th')].map((th) => th.textContent);
    expect(heads.slice(1)).toEqual(pairs.map(([term]) => term));
    expect(hives.querySelectorAll('tbody tr')).toHaveLength(1);
  });

  it('is in the menu for the keeper, not for a helper, who gets no report', async () => {
    const server = seed();
    server.me = { ...server.me, rights: [RIGHT_HELP] };
    const app = await renderApp({ path: '/year-report' });
    expect(app.text()).toContain('Keine Berechtigung');
    expect(server.fetch.mock.calls.some(([u]) => String(u).startsWith('/api/reports'))).toBe(false);
    expect([...app.container.querySelectorAll('vos-nav a')].map((a) => a.textContent)).not.toContain('Jahresbilanz');
  });

  it('says why it needs the network', async () => {
    const server = seed();
    server.me = { ...server.me, rights: [RIGHT_READ, RIGHT_WRITE] };
    setOnline(false);
    const app = await renderApp({ path: '/year-report' });
    const print = button(app.container, 'Druckansicht öffnen') as HTMLButtonElement;
    expect(print.getAttribute('aria-disabled')).toBe('true');
    expect(print.hasAttribute('href')).toBe(false);
    // Still focusable, so the reason reaches keyboard users.
    expect(print.disabled).toBe(false);
    expect(document.getElementById(print.getAttribute('aria-describedby')!)?.textContent).toBe('Die Jahresbilanz braucht eine Verbindung zum Server.');
    expect(app.text()).toContain('Die Jahresbilanz braucht eine Verbindung zum Server.');
  });
});
