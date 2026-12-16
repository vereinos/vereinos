import { describe, expect, it } from 'vitest';
import { eventText } from './components/queen';
import { createI18n } from './i18n';
import { queenDraftKey } from './lib/drafts';
import { queenColor } from './lib/queens';
import { apiary, box, FakeServer, hive } from './test/fake-server';
import { button, click, field, queryButton, renderApp, type Rendered, submit, type, unmountAll } from './test/helpers';
import type { ApiaryRole, QueenEvent, RoundHive } from './types';

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function section(app: Rendered): HTMLElement {
  const h = [...app.container.querySelectorAll('h2')].find((e) => e.textContent?.trim() === 'Königin');
  if (!h) throw new Error('no section "Königin"');
  return h.closest('section')!;
}

function seed(server: FakeServer, role: ApiaryRole = 'OWNER') {
  server.apiaries = [apiary({ id: 'a1', name: 'Garten am Bach', role })];
  server.hives = [hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' })];
  server.syncQueens();
}

/** Fills the assistant with year and marks, goes to step 2 and saves. */
async function fill(app: Rendered, { year = '2025', marked = true }: { year?: string; marked?: boolean } = {}) {
  await type(field(app.container, 'Jahrgang'), year);
  if (marked) await click(field(app.container, 'Gezeichnet'));
  await submit(app.container, 'Weiter');
}

describe('queen colour', () => {
  it.each([
    [2021, 'WHITE'],
    [2022, 'YELLOW'],
    [2023, 'RED'],
    [2024, 'GREEN'],
    [2025, 'BLUE'],
    [2026, 'WHITE'],
    [null, null],
  ] as const)('%s is %s', (year, color) => {
    expect(queenColor(year)).toBe(color);
  });
});

describe('queen history texts', () => {
  const t = createI18n('de').t;
  const server = new FakeServer();
  const queen = server.addQueen('h1');
  const ev = (over: Partial<QueenEvent>): QueenEvent => ({
    id: 'e',
    queenId: queen.id,
    fromHiveId: null,
    fromHiveName: null,
    toHiveId: null,
    toHiveName: null,
    movedAt: '2025-05-01T12:00:00.000Z',
    kind: 'TRANSFER',
    notes: null,
    ...over,
  });
  it.each([
    [ev({ fromHiveId: 'h1', toHiveId: 'h2', toHiveName: 'Linde' }), queen, 'In das Volk „Linde“ gesetzt'],
    [ev({ fromHiveId: 'h1' }), queen, 'In ein anderes Volk gesetzt'],
    [ev({ fromHiveId: 'h2', fromHiveName: 'Linde', toHiveId: 'h1' }), queen, 'Aus dem Volk „Linde“ hierher gesetzt'],
    [ev({ toHiveId: 'h1' }), queen, 'Aus einem anderen Volk hierher gesetzt'],
    [ev({ kind: 'REMOVED', fromHiveId: 'h1' }), { ...queen, hiveId: null, status: 'DEAD' as const }, 'Aus dem Volk genommen – tot'],
    [ev({ kind: 'REMOVED', fromHiveId: 'h1' }), { ...queen, hiveId: 'h2' }, 'Aus dem Volk genommen'],
    [ev({ kind: 'SPLIT_UNDO', toHiveId: 'h1' }), queen, 'Zurück ins Volk (Ableger rückgängig)'],
  ])('%#: %s', (event, q, text) => {
    expect(eventText(t, event, q, 'h1')).toBe(text);
  });
});

describe('queen of a hive', () => {
  it('enters a queen with the assistant, then requeens and removes her', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1' });
    expect(section(app).textContent).toContain('Für dieses Volk ist keine Königin eingetragen.');
    await click(button(section(app), 'Königin eintragen'));
    expect(app.path()).toBe('/hives/h1/queen');
    expect(app.container.querySelector('[aria-current="step"]')?.textContent).toBe('Königin');
    expect(field(app.container, 'Jahrgang').value).toBe(String(new Date().getFullYear()));

    await type(field(app.container, 'Jahrgang'), '1800');
    await submit(app.container, 'Weiter');
    expect(app.text()).toContain('Bitte einen Jahrgang zwischen 1900 und 2200 oder nichts.');
    await type(field(app.container, 'Jahrgang'), '2025');
    expect(app.container.querySelector('[data-testid="queen-live-color"]')?.textContent).toBe('Farbe des Jahrgangs: Blau');
    await click(field(app.container, 'Gezeichnet'));
    expect(app.container.querySelector('[data-testid="queen-live-color"]')?.textContent).toBe('Zeichenfarbe: Blau');
    await type(field<HTMLSelectElement>(app.container, 'Herkunft'), 'PURCHASED');
    await submit(app.container, 'Weiter');
    expect(app.container.querySelector('[aria-current="step"]')?.textContent).toBe('Einweiselung');
    expect(document.activeElement?.textContent).toBe('Einweiselung');
    await type(field(app.container, 'Datum der Einweiselung'), '2999-05-01');
    await submit(app.container, 'Speichern');
    expect(app.text()).toContain('Das Datum liegt in der Zukunft. Bitte heute oder früher.');
    expect(server.sent.some((s) => s.method === 'POST' && s.path === '/api/queens')).toBe(false);
    await type(field(app.container, 'Datum der Einweiselung'), '2025-05-01');
    await type(field(app.container, 'Linie (optional)'), 'Carnica');
    expect(app.container.querySelector('[data-testid="queen-summary"]')?.textContent).toContain('Gekauft');
    await submit(app.container, 'Speichern');

    expect(app.path()).toBe('/hives/h1');
    const post = server.sent.find((s) => s.method === 'POST' && s.path === '/api/queens')!;
    expect(post.body).toEqual({
      hiveId: 'h1',
      year: 2025,
      marked: true,
      clipped: false,
      source: 'PURCHASED',
      line: 'Carnica',
      notes: null,
      installedAt: new Date('2025-05-01T12:00:00').toISOString(),
    });
    let current = section(app).querySelector('[data-testid="queen-current"]')!;
    expect(current.textContent).toContain('Blau');
    expect(current.textContent).toContain('2025');
    expect(current.textContent).toContain('Gekauft');
    expect(current.textContent).toContain('Carnica');
    expect(section(app).querySelector('[data-testid="queen-history"]')?.textContent).toContain('Eingeweiselt');

    // Requeening: the new one replaces her.
    await click(button(section(app), 'Umweiseln'));
    expect(app.text()).toContain('Die bisherige Königin (Gezeichnet, blau (2025)) gilt danach als ersetzt.');
    await fill(app, { year: '2026' });
    await submit(app.container, 'Speichern');
    current = section(app).querySelector('[data-testid="queen-current"]')!;
    expect(current.textContent).toContain('Weiß');
    const history = section(app).querySelector('[data-testid="queen-history"]')!.textContent;
    expect(history).toContain('Umgeweiselt');
    expect(history).toContain('Eingeweiselt');

    // Removing asks what happened.
    await click(button(section(app), 'Entfernen'));
    await click(field(dialog(), 'Verbleib unbekannt'));
    await click(button(dialog(), 'Entfernen'));
    expect(server.sent.at(-1)).toMatchObject({ method: 'POST', body: { toHiveId: null, status: 'UNKNOWN' } });
    expect(section(app).textContent).toContain('Für dieses Volk ist keine Königin eingetragen.');
    expect(section(app).querySelector('[data-testid="queen-history"]')!.textContent).toContain('Aus dem Volk genommen – Verbleib unbekannt');
  });

  it('edits the current queen', async () => {
    const server = new FakeServer().install();
    seed(server);
    const q = server.addQueen('h1', { year: 2024, line: 'Buckfast' });
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(section(app), 'Bearbeiten'));
    expect(app.text()).toContain('Königin bearbeiten');
    expect(field(app.container, 'Jahrgang').value).toBe('2024');
    await type(field(app.container, 'Jahrgang'), '2023');
    await submit(app.container, 'Weiter');
    expect(field(app.container, 'Linie (optional)').value).toBe('Buckfast');
    await submit(app.container, 'Speichern');
    expect(server.sent.at(-1)).toMatchObject({ method: 'PATCH', path: `/api/queens/${q.id}`, body: { year: 2023 } });
    expect(server.sent.at(-1)!.body).not.toHaveProperty('hiveId');
    expect(section(app).querySelector('[data-testid="queen-current"]')!.textContent).toContain('Rot');
  });

  it('keeps a draft without line and notes with "Später" and drops it with "Jetzt nicht"', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1/queen' });
    await fill(app, { year: '2022' });
    await type(field(app.container, 'Linie (optional)'), 'Geheim');
    await type(field<HTMLTextAreaElement>(app.container, 'Notiz (optional)'), 'von Frau Muster');
    await click(button(app.container, 'Später'));
    expect(app.path()).toBe('/hives/h1');
    const raw = window.localStorage.getItem(queenDraftKey('h1'))!;
    expect(JSON.parse(raw)).toMatchObject({ step: 2, year: '2022', marked: true, queenId: '' });
    expect(raw).not.toContain('Geheim');
    expect(raw).not.toContain('Muster');
    expect(app.text()).toContain('Angefangene Königin vom');

    await click(button(section(app), 'Fortsetzen'));
    expect(app.container.querySelector('[aria-current="step"]')?.textContent).toBe('Einweiselung');
    await submit(app.container, 'Speichern');
    expect(server.sent.at(-1)).toMatchObject({ method: 'POST', body: { year: 2022, marked: true, line: null, notes: null } });
    expect(window.localStorage.getItem(queenDraftKey('h1'))).toBeNull();

    await click(button(section(app), 'Umweiseln'));
    await type(field(app.container, 'Jahrgang'), '2021');
    const sent = server.sent.length;
    await click(button(app.container, 'Jetzt nicht'));
    expect(app.path()).toBe('/hives/h1');
    expect(server.sent.length).toBe(sent);
    expect(window.localStorage.getItem(queenDraftKey('h1'))).toBeNull();
    expect(app.text()).not.toContain('Angefangene Königin');
  });

  it('shows no buttons to a viewer, and none on an archived hive', async () => {
    const server = new FakeServer().install();
    seed(server, 'VIEWER');
    server.addQueen('h1');
    const app = await renderApp({ path: '/hives/h1' });
    expect(section(app).querySelector('[data-testid="queen-current"]')!.textContent).toContain('Blau');
    for (const name of ['Königin eintragen', 'Umweiseln', 'Bearbeiten', 'Entfernen']) expect(queryButton(section(app), name)).toBeUndefined();
    unmountAll();

    const owner = new FakeServer().install();
    seed(owner);
    owner.hives[0]!.status = 'ARCHIVED';
    const archived = await renderApp({ path: '/hives/h1' });
    expect(queryButton(section(archived), 'Königin eintragen')).toBeUndefined();
  });
});

describe('removing and the colour dots', () => {
  it('sets "Entfernen" off in the error colour as the last button and still asks', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.addQueen('h1');
    const app = await renderApp({ path: '/hives/h1' });
    const remove = button(section(app), 'Entfernen');
    expect(remove.className.split(' ')).toEqual(expect.arrayContaining(['text-error', 'hover:bg-error/8']));
    expect(remove.className).not.toMatch(/\btext-primary\b|\bbg-destructive\b|\bborder\b/);
    expect(remove.parentElement!.lastElementChild).toBe(remove);
    await click(remove);
    expect(dialog().textContent).toContain('Verbleib unbekannt');
    expect(server.sent.some((s) => s.method === 'POST' && s.path.startsWith('/api/queens/'))).toBe(false);
  });

  // White and yellow lack contrast to the surface (tokens in web/ui stay): outline and name carry them.
  it.each([
    [2021, 'Weiß'],
    [2022, 'Gelb'],
    [2023, 'Rot'],
    [2024, 'Grün'],
    [2025, 'Blau'],
  ])('the dot of %s is hidden, outlined and named "%s" beside it', async (year, name) => {
    const server = new FakeServer().install();
    seed(server);
    server.addQueen('h1', { year });
    const app = await renderApp({ path: '/hives/h1' });
    const dots = [...section(app).querySelectorAll('span.rounded-full')];
    expect(dots.length).toBeGreaterThan(0);
    for (const dot of dots) {
      expect(dot.getAttribute('aria-hidden')).toBe('true');
      expect(dot.className.split(' ')).toEqual(expect.arrayContaining(['border', 'border-outline']));
      expect(dot.textContent).toBe('');
      expect(dot.parentElement!.textContent).toContain(name);
    }
  });
});

describe('queen hint', () => {
  it('stands beside "Königin gesehen" in the inspection form, not without a queen', async () => {
    const server = new FakeServer().install();
    seed(server);
    let app = await renderApp({ path: '/hives/h1/inspections/create' });
    expect(app.container.querySelector('[data-testid="queen-hint"]')).toBeNull();
    unmountAll();
    server.addQueen('h1', { year: 2025, marked: true });
    app = await renderApp({ path: '/hives/h1/inspections/create' });
    const hint = app.container.querySelector('[data-testid="queen-hint"]')!;
    expect(hint.textContent).toContain('Gezeichnet, blau (2025)');
    expect(hint.querySelector('.bg-queen-blue')).not.toBeNull();
  });

  it('stands in the round, not without a queen', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ id: 'a1' })];
    server.hives = [hive({ id: 'h1', name: 'Volk 1' }), hive({ id: 'h2', name: 'Volk 2' })];
    const roundHive = (id: string, name: string, over: Partial<RoundHive> = {}): RoundHive => ({
      id,
      name,
      status: 'ok',
      alerts: [],
      last: null,
      lastFeeding: null,
      lastTreatment: null,
      openInspectionId: null,
      doneInspectionId: null,
      ...over,
    });
    server.rounds = {
      a1: {
        apiary: { id: 'a1', name: 'Garten am Bach' },
        hives: [
          roundHive('h1', 'Volk 1', {
            activeQueen: { id: 'q1', hiveId: 'h1', year: 2023, color: 'RED', marked: false, clipped: false, status: 'ACTIVE', source: null, installedAt: null },
          }),
          roundHive('h2', 'Volk 2'),
        ],
      },
    };
    const app = await renderApp({ path: '/apiaries/a1/round' });
    expect(app.container.querySelector('[data-testid="queen-hint"]')?.textContent).toContain('Nicht gezeichnet (2023)');
    await click(button(app.container, 'Jetzt nicht'));
    expect(app.text()).toContain('Volk 2');
    expect(app.container.querySelector('[data-testid="queen-hint"]')).toBeNull();
  });
});

describe('split', () => {
  it('names the current queen of the mother in the options', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.hives[0]!.boxes = [box({ id: 'b1', position: 0, frameCount: 6, maxFrameCount: 10 })];
    server.addQueen('h1', { year: 2025 });
    const app = await renderApp({ path: '/hives/h1/split' });
    await type(field(app.container, 'Brutzarge 1'), '2');
    await submit(app.container, 'Weiter');
    await submit(app.container, 'Weiter');
    expect(app.text()).toContain('Königin kommt in den Ableger – Gezeichnet, blau (2025)');
    expect(app.text()).toContain('Ableger ist weisellos');
    await click(field(app.container, 'Königin kommt in den Ableger – Gezeichnet, blau (2025)'));
    await submit(app.container, 'Weiter');
    await submit(app.container, 'Ableger bilden');
    const post = server.sent.find((s) => s.path === '/api/hives/h1/split')!;
    expect(post.body).not.toHaveProperty('queenId');
    expect(server.queens[0]!.hiveId).not.toBe('h1');
  });
});
