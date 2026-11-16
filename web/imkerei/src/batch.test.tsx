import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { move } from './pages/batch/batch-new';
import { apiary, FakeServer, hive, inspection, UUID_V4 } from './test/fake-server';
import { button, click, controls, eventually, field, queryButton, type Rendered, renderApp, submit, type, until } from './test/helpers';
import { setOnline } from './test/setup';
import { resetQueue } from './lib/queue';
import type { ApiaryRole, Batch, BatchHive, RoundHive } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 2 November 2026, 10:00 local. */
const NOW = new Date('2026-11-02T09:00:00.000Z');

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

function roundHive(over: Partial<RoundHive> & Pick<RoundHive, 'id' | 'name'>): RoundHive {
  return {
    status: 'ok',
    alerts: [],
    last: null,
    lastFeeding: null,
    lastTreatment: null,
    openInspectionId: null,
    doneInspectionId: null,
    ...over,
  };
}

function seed(server: FakeServer, hives: RoundHive[], role: ApiaryRole = 'OWNER') {
  server.apiaries = [apiary({ role })];
  server.hives = hives.map((h) => hive({ id: h.id, name: h.name }));
  server.rounds = {
    a1: { apiary: { id: 'a1', name: 'Garten am Bach' }, hives },
  };
}

function entry(hiveId: string, order: number, over: Partial<BatchHive> = {}): BatchHive {
  return {
    id: `e-${hiveId}`,
    hiveId,
    order,
    status: 'PENDING',
    inspectionId: null,
    completedAt: null,
    skippedCount: 0,
    hive: null,
    ...over,
  };
}

/** Batch b1 at a1, started ten minutes ago, with entries in that order. */
function started(server: FakeServer, entries: BatchHive[], over: Partial<Batch> = {}) {
  const b: Batch = {
    id: 'b1',
    name: 'Herbstdurchsicht',
    apiaryId: 'a1',
    status: 'IN_PROGRESS',
    startedAt: new Date(NOW.getTime() - 10 * 60_000).toISOString(),
    completedAt: null,
    createdAt: '2026-11-02T08:45:00.000Z',
    updatedAt: '2026-11-02T08:50:00.000Z',
    hives: entries,
    progress: {
      total: 0,
      completed: 0,
      pending: 0,
      cancelled: 0,
      elapsedMinutes: null,
      averageMinutesPerHive: null,
      estimatedRemainingMinutes: null,
    },
    ...over,
  };
  server.batches.push(b);
  return b;
}

const TWO = [roundHive({ id: 'h1', name: 'Volk 1' }), roundHive({ id: 'h2', name: 'Volk 2' })];
const INSPECT = '/api/batch-inspections/b1/inspect';

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

const heading = (root: ParentNode) => root.querySelector('h2#batch-hive')?.textContent;

/** The hive name with its form: the heading is there before the form has loaded. */
const atHive = (app: Rendered, name: string) => until(() => heading(app.container) === name && !!app.container.querySelector('form textarea'));

/** The apiary page with its hives and its batch inspections loaded (or failed). */
const apiaryLoaded = (app: Rendered) => until(() => app.text().includes('Volk 2') && !app.text().includes('werden geladen'));

const sent = (server: FakeServer) => server.sent.map((s) => `${s.method} ${s.path}`);

describe('move', () => {
  it('swaps with the neighbour and stays at the ends', () => {
    expect(move([1, 2, 3], 1, -1)).toEqual([2, 1, 3]);
    expect(move([1, 2, 3], 1, 1)).toEqual([1, 3, 2]);
    const list = [1, 2];
    expect(move(list, 0, -1)).toBe(list);
    expect(move(list, 1, 1)).toBe(list);
  });
});

describe('new batch inspection', () => {
  it('sends the hives in the order chosen, then starts and opens the first hive', async () => {
    const server = new FakeServer().install();
    seed(server, [...TWO, roundHive({ id: 'h3', name: 'Volk 3' })]);
    const app = await renderApp({ path: '/apiaries/a1/batch/new' });
    // The page shows the form once the hives are there: the last one is the sign.
    await eventually(() => field(app.container, 'Volk 3'));
    expect(field(app.container, 'Name').value).toBe('Durchsicht 02.11.2026');
    expect((button(app.container, 'Volk 1 nach oben') as HTMLButtonElement).disabled).toBe(true);
    await click(button(app.container, 'Volk 2 nach oben'));
    await click(field(app.container, 'Volk 3').closest('label'));
    await type(field(app.container, 'Name'), '  Herbst  ');
    await submit(app.container, 'Starten');
    await until(() => app.path().endsWith('/inspect'));
    expect(sent(server)).toEqual(['POST /api/batch-inspections', `POST /api/batch-inspections/${server.batches[0]!.id}/start`]);
    expect(server.lastBody('POST', '/api/batch-inspections')).toEqual({
      id: server.batches[0]!.id,
      name: 'Herbst',
      apiaryId: 'a1',
      hiveIds: ['h2', 'h1'],
    });
    expect(server.batches[0]!.id).toMatch(UUID_V4);
    expect(app.path()).toBe(`/batch-inspections/${server.batches[0]!.id}/inspect`);
    await until(() => app.text().includes('Volk 1 von 2'));
    expect(heading(app.container)).toBe('Volk 2');
  });

  it('needs a name and a hive', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    const app = await renderApp({ path: '/apiaries/a1/batch/new' });
    await eventually(() => field(app.container, 'Volk 2'));
    await type(field(app.container, 'Name'), ' ');
    await click(field(app.container, 'Volk 1').closest('label'));
    await click(field(app.container, 'Volk 2').closest('label'));
    await submit(app.container, 'Starten');
    await until(() => app.text().includes('Bitte ausfüllen.'));
    expect(app.text()).toContain('Bitte mindestens ein Volk auswählen.');
    expect(server.sent).toEqual([]);
  });

  it('keeps a draft when the start fails', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    // The id of the batch comes from the client.
    const bi1 = 'b1b1b1b1-0000-4000-8000-000000000001';
    vi.spyOn(crypto, 'randomUUID').mockReturnValueOnce(bi1);
    server.fail[`POST /api/batch-inspections/${bi1}/start`] = 500;
    let app = await renderApp({ path: '/apiaries/a1/batch/new' });
    await eventually(() => field(app.container, 'Volk 2'));
    await submit(app.container, 'Starten');
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('als Entwurf gespeichert');
    expect(server.batches[0]!.status).toBe('DRAFT');
    expect(controls(app.container)).not.toContain('Starten');
    app = await renderApp({ path: '/apiaries/a1' });
    const start = await eventually(() => button(app.container, 'Starten: Durchsicht 02.11.2026'));
    expect(app.text()).toContain('Entwurf');
    delete server.fail[`POST /api/batch-inspections/${bi1}/start`];
    await click(start);
    await until(() => app.path().endsWith('/inspect'));
    expect(app.path()).toBe(`/batch-inspections/${bi1}/inspect`);
    await atHive(app, 'Volk 1');
    vi.restoreAllMocks();
  });

  it('sends the same id again after a failure and a new one for a changed input', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    const app = await renderApp({ path: '/apiaries/a1/batch/new' });
    await eventually(() => field(app.container, 'Volk 2'));
    const creates = () => server.sent.filter((x) => x.method === 'POST' && x.path === '/api/batch-inspections').length;
    server.fail['POST /api/batch-inspections'] = 500;
    await submit(app.container, 'Starten');
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('nicht geklappt');
    await submit(app.container, 'Starten');
    await until(() => creates() === 2);
    await type(field(app.container, 'Name'), 'Herbst');
    await submit(app.container, 'Starten');
    await until(() => creates() === 3);
    delete server.fail['POST /api/batch-inspections'];
    await submit(app.container, 'Starten');
    await until(() => app.path().endsWith('/inspect'));
    const ids = server.sent.filter((x) => x.method === 'POST' && x.path === '/api/batch-inspections').map((x) => x.body!.id);
    expect(ids).toHaveLength(4);
    expect(ids[0]).toMatch(UUID_V4);
    expect(ids[1]).toBe(ids[0]);
    expect(ids[2]).not.toBe(ids[0]);
    expect(ids[3]).toBe(ids[2]);
    expect(server.batches.map((b) => b.id)).toEqual([ids[2]]);
    expect(app.path()).toBe(`/batch-inspections/${ids[2]}/inspect`);
  });
});

describe('batch inspection', () => {
  it('saves with an id of the client and goes on with next; a retry after a failure sends the same id', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    expect(app.text()).toContain('Herbstdurchsicht');
    expect(app.text()).toContain('Volk 1 von 2');
    expect(app.text()).toContain('0 von 2 durchgesehen · seit 10 Min.');
    expect(heading(app.container)).toBe('Volk 1');
    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'ruhig');

    server.fail[`POST ${INSPECT}`] = 500;
    await submit(app.container, 'Speichern und weiter');
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe('Speichern hat nicht geklappt. Bitte versuche es noch einmal.');
    delete server.fail[`POST ${INSPECT}`];
    await submit(app.container, 'Speichern und weiter');
    await atHive(app, 'Volk 2');
    const bodies = server.sent.filter((s) => s.path === INSPECT).map((s) => s.body!);
    expect(bodies).toHaveLength(2);
    expect(bodies[0]!.id).toMatch(UUID_V4);
    expect(bodies[1]!.id).toBe(bodies[0]!.id);
    expect(bodies[1]).toMatchObject({
      hiveId: 'h1',
      notes: 'ruhig',
      status: 'COMPLETED',
      isAllDay: false,
    });
    expect(server.inspections).toHaveLength(1);

    expect(heading(app.container)).toBe('Volk 2');
    expect(document.activeElement?.textContent).toBe('Volk 2');
    expect(app.text()).toContain('Volk 1 gespeichert.');
    expect(app.text()).toContain('Volk 2 von 2');
    expect(app.text()).toContain('1 von 2 durchgesehen · seit 10 Min., noch etwa 10 Min.');
    // A new hive is a new record with a new id.
    await submit(app.container, 'Speichern und weiter');
    await until(() => server.sent.filter((s) => s.path === INSPECT).length === 3);
    expect(server.lastBody('POST', INSPECT).id).not.toBe(bodies[0]!.id);
  });

  it('"Jetzt nicht" skips at once without changes and asks first with them', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    await click(button(app.container, 'Jetzt nicht'));
    await atHive(app, 'Volk 2');
    expect(sent(server)).toEqual(['POST /api/batch-inspections/b1/skip']);
    expect(app.text()).toContain('Volk 1 kommt ans Ende.');

    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'Weisel?');
    await click(button(app.container, 'Jetzt nicht'));
    expect(dialog().textContent).toContain('Eingaben verwerfen?');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog(), 'Abbrechen'));
    expect(server.sent).toHaveLength(1);
    expect(field<HTMLTextAreaElement>(app.container, 'Notizen').value).toBe('Weisel?');
    await click(button(app.container, 'Jetzt nicht'));
    await click(button(dialog(), 'Jetzt nicht'));
    await atHive(app, 'Volk 1');
    expect(server.sent).toHaveLength(2);
    expect(field<HTMLTextAreaElement>(app.container, 'Notizen').value).toBe('');
    const [first, second] = server.sent.map((x) => x.body!);
    expect(first).toEqual({ hiveId: 'h1', actionId: expect.stringMatching(UUID_V4) });
    expect(second).toEqual({ hiveId: 'h2', actionId: expect.stringMatching(UUID_V4) });
    expect(second!.actionId).not.toBe(first!.actionId);
  });

  it('"Jetzt nicht" sends the same action id again after a failure and skips once', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    const SKIP = '/api/batch-inspections/b1/skip';
    await atHive(app, 'Volk 1');
    server.fail[`POST ${SKIP}`] = 503;
    await click(button(app.container, 'Jetzt nicht'));
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(heading(app.container)).toBe('Volk 1');
    delete server.fail[`POST ${SKIP}`];
    await click(button(app.container, 'Jetzt nicht'));
    await atHive(app, 'Volk 2');
    // The answer of the first try got lost after all: its repeat changes nothing.
    const first = server.sent[0]!.body!;
    const again = await fetch(SKIP, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(first) });
    expect(again.status).toBe(200);
    const bodies = server.sent.map((x) => x.body!);
    expect(bodies).toHaveLength(3);
    expect(bodies[1]).toEqual(first);
    expect(server.batches[0]!.hives.find((e) => e.hiveId === 'h1')!.skippedCount).toBe(1);
    // The next hive gets a new action id.
    await click(button(app.container, 'Jetzt nicht'));
    await until(() => server.sent.length === 4);
    expect(server.lastBody('POST', SKIP)).toEqual({ hiveId: 'h2', actionId: expect.stringMatching(UUID_V4) });
    expect(server.lastBody('POST', SKIP).actionId).not.toBe(first.actionId);
  });

  it('"Später" goes back to the apiary, asking only with changes', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    let app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    await click(button(app.container, 'Später'));
    expect(app.path()).toBe('/apiaries/a1');
    expect(server.sent).toEqual([]);

    app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await type(await eventually(() => field<HTMLTextAreaElement>(app.container, 'Notizen')), 'x');
    await click(button(app.container, 'Später'));
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog(), 'Verlassen'));
    expect(app.path()).toBe('/apiaries/a1');
    expect(server.batches[0]!.status).toBe('IN_PROGRESS');
  });

  it('shows "Fällig" only for warn and completes a planned inspection of today when ticked', async () => {
    const server = new FakeServer().install();
    seed(server, [
      roundHive({ id: 'h1', name: 'Volk 1', status: 'warn' }),
      roundHive({ id: 'h2', name: 'Volk 2', openInspectionId: 'i9' }),
    ]);
    server.inspections = [
      inspection({
        id: 'i9',
        hiveId: 'h2',
        status: 'SCHEDULED',
        date: '2026-11-02T16:00:00.000Z',
      }),
    ];
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    expect(app.text()).toContain('Fällig');
    expect(app.text()).not.toContain('Geplante Durchsicht');
    await submit(app.container, 'Speichern und weiter');
    await atHive(app, 'Volk 2');
    expect(server.calls()).not.toContainEqual(expect.stringMatching(/^PATCH/));

    expect(app.text()).not.toContain('Fällig');
    const tick = await eventually(() => field(app.container, 'Geplante Durchsicht vom 02.11.2026 damit erledigen'));
    expect(tick.checked).toBe(true);
    await submit(app.container, 'Speichern und weiter');
    await until(() => app.text().includes('Sammel-Durchsicht fertig') && sent(server).includes('PATCH /api/inspections/i9'));
    expect(sent(server).slice(-2)).toEqual([`POST ${INSPECT}`, 'PATCH /api/inspections/i9']);
    expect(server.lastBody('PATCH', '/api/inspections/i9')).toEqual({
      status: 'CANCELLED',
      ifOpen: true,
    });
    expect(app.text()).toContain('Sammel-Durchsicht fertig');
  });

  it('leaves the planned inspection alone when not ticked', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1', openInspectionId: 'i9' })]);
    server.inspections = [
      inspection({
        id: 'i9',
        hiveId: 'h1',
        status: 'SCHEDULED',
        date: '2026-11-02T16:00:00.000Z',
      }),
    ];
    started(server, [entry('h1', 0)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await click(await eventually(() => field(app.container, 'Geplante Durchsicht vom 02.11.2026 damit erledigen')));
    await submit(app.container, 'Speichern und weiter');
    await until(() => app.text().includes('Sammel-Durchsicht fertig'));
    expect(sent(server)).toEqual([`POST ${INSPECT}`]);
    expect(server.inspections.find((i) => i.id === 'i9')!.status).toBe('SCHEDULED');
  });

  it('shows that a hive was inspected today, with a link, and keeps the form', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1', doneInspectionId: 'i7' })]);
    started(server, [entry('h1', 0)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    expect(app.text()).toContain('Heute schon durchgesehen.');
    expect(button(app.container, 'Durchsicht ansehen').getAttribute('href')).toBe('/inspections/i7');
    expect((button(app.container, 'Speichern und weiter') as HTMLButtonElement).disabled).toBe(false);
  });

  it('a hive that moved away (hive null) cannot be saved, only left out', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    server.apiaries.push(apiary({ id: 'a2', name: 'Obstwiese' }));
    server.hives[0]!.apiaryId = 'a2';
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await until(() => heading(app.container) === 'Umgezogenes Volk');
    expect(app.text()).toContain('An anderen Stand umgezogen.');
    expect(app.container.querySelector('form')).toBeNull();
    expect((button(app.container, 'Speichern und weiter') as HTMLButtonElement).disabled).toBe(true);
    await click(button(app.container, 'Volk auslassen'));
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog(), 'Auslassen'));
    // Leaving out loads the current hive anew: more rounds than one flush.
    await atHive(app, 'Volk 2');
    expect(sent(server)).toEqual(['DELETE /api/batch-inspections/b1/hives/h1']);
    expect(app.text()).toContain('Umgezogenes Volk ausgelassen.');
  });

  it('the end names the numbers', async () => {
    const server = new FakeServer().install();
    seed(server, [...TWO, roundHive({ id: 'h3', name: 'Volk 3' })]);
    started(server, [
      entry('h3', 0, {
        status: 'COMPLETED',
        inspectionId: 'i1',
        completedAt: NOW.toISOString(),
      }),
      entry('h2', 1, { status: 'CANCELLED' }),
      entry('h1', 2),
    ]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    expect(app.text()).toContain('Volk 3 von 3');
    await submit(app.container, 'Speichern und weiter');
    await until(() => app.text().includes('Sammel-Durchsicht fertig'));
    expect(app.text()).toContain('2 durchgesehen, 1 ausgelassen, in 10 Minuten.');
    expect(document.activeElement?.textContent).toBe('Sammel-Durchsicht fertig');
    await click(button(app.container, 'Zurück zum Stand'));
    expect(app.path()).toBe('/apiaries/a1');
    // The apiary page itself is there, only without open batch inspections.
    await apiaryLoaded(app);
    expect(app.text()).toContain('Die Runde ist der schnelle Gang');
    expect(app.text()).not.toContain('Sammel-Durchsichten');
  });

  it('names 409 and offers "Stand neu laden" after 400', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    const alert = () => app.container.querySelector('[role="alert"]')?.textContent ?? '';
    server.fail[`POST ${INSPECT}`] = 409;
    await submit(app.container, 'Speichern und weiter');
    await until(() => alert() !== '');
    expect(alert()).toBe('Diese Kennung ist schon vergeben – bitte neu erfassen.');
    const first = server.lastBody('POST', INSPECT).id;
    server.fail[`POST ${INSPECT}`] = 400;
    await submit(app.container, 'Speichern und weiter');
    await until(() => alert().includes('nicht mehr an der Reihe'));
    // After 409 the next try is a new command.
    expect(server.lastBody('POST', INSPECT).id).not.toBe(first);
    delete server.fail[`POST ${INSPECT}`];
    // Someone else went on meanwhile.
    server.batches[0]!.hives[0]!.order = 5;
    const before = server.calls().filter((c) => c.endsWith('/current')).length;
    await click(button(app.container, 'Stand neu laden'));
    await atHive(app, 'Volk 2');
    expect(server.calls().filter((c) => c.endsWith('/current')).length).toBe(before + 1);
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('keeps the buttons on without network and says it sends later', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    setOnline(false);
    await click(app.container);
    for (const name of ['Speichern und weiter', 'Jetzt nicht', 'Volk auslassen']) {
      const b = button(app.container, name) as HTMLButtonElement;
      expect(b.disabled).toBe(false);
      expect(b.getAttribute('aria-describedby')).toBeNull();
    }
    expect(app.text()).toContain('Ohne Netz – wird später übertragen.');
    expect(app.text()).not.toContain('Ohne Netz geht Speichern und Löschen nicht.');
  });

  it('turns the buttons off without network and without IndexedDB', async () => {
    vi.stubGlobal('indexedDB', undefined);
    const server = new FakeServer().install();
    seed(server, TWO);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    setOnline(false);
    await click(app.container);
    for (const name of ['Speichern und weiter', 'Jetzt nicht', 'Volk auslassen']) {
      const b = button(app.container, name) as HTMLButtonElement;
      expect(b.disabled).toBe(true);
      expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toBe('Ohne Netz geht Speichern und Löschen nicht.');
    }
    expect((button(app.container, 'Später') as HTMLButtonElement).disabled).toBe(false);
  });

  it('is a forbidden page for viewers', async () => {
    const server = new FakeServer().install();
    seed(server, TWO, 'VIEWER');
    started(server, [entry('h1', 0)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await until(() => app.text().includes('Keine Berechtigung'));
    expect(controls(app.container)).not.toContain('Speichern und weiter');
  });
});

describe('batch inspections at the apiary', () => {
  it('button and section need EDITOR and an active hive', async () => {
    const server = new FakeServer().install();
    seed(server, TWO, 'EDITOR');
    started(server, [entry('h1', 0, { status: 'COMPLETED' }), entry('h2', 1)]);
    let app = await renderApp({ path: '/apiaries/a1' });
    await apiaryLoaded(app);
    expect(app.text()).toContain('Die Runde ist der schnelle Gang');
    expect(app.text()).toContain('Sammel-Durchsichten');
    expect(app.text()).toContain('1 von 2 Völkern durchgesehen');
    await click(button(app.container, 'Sammel-Durchsicht'));
    expect(app.path()).toBe('/apiaries/a1/batch/new');

    server.apiaries = [apiary({ role: 'VIEWER' })];
    app = await renderApp({ path: '/apiaries/a1' });
    await apiaryLoaded(app);
    expect(controls(app.container)).not.toContain('Sammel-Durchsicht');
    expect(app.text()).not.toContain('Sammel-Durchsichten');

    server.apiaries = [apiary({ role: 'EDITOR' })];
    server.hives = server.hives.map((h) => ({ ...h, status: 'DEAD' as const }));
    app = await renderApp({ path: '/apiaries/a1' });
    await apiaryLoaded(app);
    expect(controls(app.container)).not.toContain('Sammel-Durchsicht');
    expect(app.text()).not.toContain('Sammel-Durchsichten');
  });

  it('lists only open ones: continue, start a draft, delete after asking', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    started(server, [entry('h1', 0)]);
    started(server, [entry('h2', 0)], {
      id: 'b2',
      name: 'Entwurf Frühjahr',
      status: 'DRAFT',
      startedAt: null,
    });
    started(server, [entry('h2', 0, { status: 'COMPLETED' })], {
      id: 'b3',
      name: 'Fertig',
      status: 'COMPLETED',
    });
    const app = await renderApp({ path: '/apiaries/a1' });
    await apiaryLoaded(app);
    expect(app.text()).not.toContain('Fertig');
    expect(button(app.container, 'Fortsetzen: Herbstdurchsicht').getAttribute('href')).toBe('/batch-inspections/b1/inspect');
    expect(queryButton(app.container, 'Starten: Herbstdurchsicht')).toBeUndefined();
    await click(button(app.container, 'Löschen: Entwurf Frühjahr'));
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog(), 'Löschen'));
    await until(() => !app.text().includes('Entwurf Frühjahr'));
    expect(sent(server)).toEqual(['DELETE /api/batch-inspections/b2']);
    await click(button(app.container, 'Löschen: Herbstdurchsicht'));
    await click(button(dialog(), 'Löschen'));
    await until(() => !app.text().includes('Sammel-Durchsichten'));
    expect(sent(server)).toEqual(['DELETE /api/batch-inspections/b2', 'DELETE /api/batch-inspections/b1']);
  });

  it('a failed load says so with a retry instead of looking like none is open', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    started(server, [entry('h1', 0)]);
    server.fail['GET /api/batch-inspections'] = 500;
    let app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Die Sammel-Durchsichten dieses Stands konnten nicht geladen werden'));
    expect(app.text()).not.toContain('server text');
    expect(queryButton(app.container, 'Fortsetzen: Herbstdurchsicht')).toBeUndefined();
    delete server.fail['GET /api/batch-inspections'];
    await click(button(app.container, 'Noch einmal versuchen'));
    await eventually(() => button(app.container, 'Fortsetzen: Herbstdurchsicht'));
    expect(app.text()).not.toContain('konnten nicht geladen werden');

    // Without an answer: the open ones kept on the device.
    server.fail['GET /api/batch-inspections'] = 0;
    app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!queryButton(app.container, 'Fortsetzen: Herbstdurchsicht'));

    // Without IndexedDB nothing is kept: it says so.
    vi.stubGlobal('indexedDB', undefined);
    await resetQueue();
    app = await renderApp({ path: '/apiaries/a1', language: 'en' });
    await until(() => app.text().includes('Without a connection the batch inspections of this apiary cannot be loaded'));
    expect(controls(app.container)).toContain('Try again');
  });

  it('shows a loading line while the list is on its way', async () => {
    const server = new FakeServer().install();
    seed(server, TWO);
    started(server, [entry('h1', 0)]);
    let release!: () => void;
    const held = new Promise<void>((resolve) => (release = resolve));
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      if (new URL(String(input), 'https://imkerei.example').pathname === '/api/batch-inspections') await held;
      return server.fetch(input, init);
    });
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Sammel-Durchsichten werden geladen'));
    release();
    await eventually(() => button(app.container, 'Fortsetzen: Herbstdurchsicht'));
    expect(app.text()).not.toContain('werden geladen');
  });
});

describe('texts of the batch inspection', () => {
  for (const language of ['de', 'en'] as const) {
    it(`have no missing keys in ${language}`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const server = new FakeServer().install();
      seed(server, [
        roundHive({
          id: 'h1',
          name: 'Volk 1',
          status: 'warn',
          doneInspectionId: 'i7',
          openInspectionId: 'i9',
        }),
        ...TWO.slice(1),
      ]);
      server.inspections = [inspection({ id: 'i9', hiveId: 'h1', status: 'SCHEDULED' })];
      started(server, [entry('h1', 0), entry('h2', 1)]);
      started(server, [entry('h2', 0)], {
        id: 'b2',
        status: 'DRAFT',
        startedAt: null,
      });
      const shows = (re: RegExp) => until(() => re.test(app.text()));
      let app = await renderApp({
        path: '/apiaries/a1',
        language,
        i18nOptions,
      });
      const deletes = () => app.container.querySelectorAll<HTMLButtonElement>('section[aria-labelledby="batches-title"] li button');
      await until(() => deletes().length > 0);
      await click(deletes()[deletes().length - 1]!);
      app = await renderApp({
        path: '/apiaries/a1/batch/new',
        language,
        i18nOptions,
      });
      const checkboxes = () => app.container.querySelectorAll<HTMLInputElement>('input[type="checkbox"]');
      await until(() => checkboxes().length === 2);
      await type(app.container.querySelector('input')!, '');
      for (const c of checkboxes()) await click(c);
      await click(app.container.querySelector('button[type="submit"]'));
      await shows(/Bitte mindestens ein Volk auswählen|Please pick at least one hive/);
      app = await renderApp({
        path: '/batch-inspections/b1/inspect',
        language,
        i18nOptions,
      });
      await atHive(app, 'Volk 1');
      await type(app.container.querySelector('textarea')!, 'x');
      const buttons = () => [...app.container.querySelectorAll<HTMLButtonElement>('form button[type="button"]')];
      await click(buttons().at(-2));
      await click(dialog().querySelector('button'));
      await click(buttons().at(-1));
      await click(dialog().querySelector('button'));
      await click(app.container.querySelector('header button'));
      await click(dialog().querySelector('button'));
      server.fail[`POST ${INSPECT}`] = 400;
      await click(app.container.querySelector('form button[type="submit"]'));
      await shows(/nicht mehr an der Reihe|no longer up/);
      delete server.fail[`POST ${INSPECT}`];
      server.hives[0]!.apiaryId = 'elsewhere';
      app = await renderApp({
        path: '/batch-inspections/b1/inspect',
        language,
        i18nOptions,
      });
      await shows(/An anderen Stand umgezogen|Moved to another apiary/);
      server.hives[0]!.apiaryId = 'a1';
      app = await renderApp({
        path: '/batch-inspections/b2/inspect',
        language,
        i18nOptions,
      });
      const start = () => [...app.container.querySelectorAll('button')].find((b) => /^(Starten|Start)$/.test(b.textContent ?? ''));
      await until(() => !!start());
      await click(start());
      await until(() => server.batches.find((b) => b.id === 'b2')!.status === 'IN_PROGRESS');
      server.batches[0]!.status = 'COMPLETED';
      app = await renderApp({
        path: '/batch-inspections/b1/inspect',
        language,
        i18nOptions,
      });
      await shows(/Sammel-Durchsicht fertig|Batch inspection finished/);
      expect(missing).toEqual([]);
    });
  }
});
