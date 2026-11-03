import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { localBatch, saveBatches, saveHives, bindAccount } from './lib/offline';
import {
  batchGroup,
  enqueue,
  getSnapshot,
  listCommands,
  prune,
  putSnapshot,
  queueState,
  snapshotKeys,
} from './lib/queue';
import { patchCommand } from './test/queue-store';
import {
  batchCreateCommand,
  batchInspectCommand,
  batchSkipCommand,
  batchStartCommand,
  createInspectionCommand,
  planCancelCommand,
  type SaveCommand,
} from './lib/save';
import { syncNow } from './lib/sync';
import type { StoredBatch } from './lib/batch-local';
import { apiary, FakeServer, hive, inspection, ME, UUID_V4 } from './test/fake-server';
import { bindTab, button, click, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole, Batch, BatchHive, RoundHive } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 2 November 2026, 10:00 local. */
const NOW = new Date('2026-11-02T09:00:00.000Z');
const DAY = 24 * 60 * 60 * 1000;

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

function roundHive(over: Partial<RoundHive> & Pick<RoundHive, 'id' | 'name'>): RoundHive {
  return { status: 'ok', alerts: [], last: null, lastFeeding: null, lastTreatment: null, openInspectionId: null, doneInspectionId: null, ...over };
}

const THREE = [roundHive({ id: 'h1', name: 'Volk 1' }), roundHive({ id: 'h2', name: 'Volk 2' }), roundHive({ id: 'h3', name: 'Volk 3' })];

function seed(server: FakeServer, hives: RoundHive[] = THREE, role: ApiaryRole = 'OWNER') {
  server.apiaries = [apiary({ role })];
  server.hives = hives.map((h) => hive({ id: h.id, name: h.name }));
  server.rounds = { a1: { apiary: { id: 'a1', name: 'Garten am Bach' }, hives } };
}

function entry(hiveId: string, order: number, over: Partial<BatchHive> = {}): BatchHive {
  return { id: `e-${hiveId}`, hiveId, order, status: 'PENDING', inspectionId: null, completedAt: null, skippedCount: 0, hive: null, ...over };
}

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
    progress: { total: 0, completed: 0, pending: 0, cancelled: 0, elapsedMinutes: null, averageMinutesPerHive: null, estimatedRemainingMinutes: null },
    ...over,
  };
  server.batches.push(b);
  return b;
}

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

const heading = (root: ParentNode) => root.querySelector('h2#batch-hive')?.textContent;

/**
 * The heading shows before the hive for the form is read (network, then the
 * device): wait for the step's buttons too, which come with the form or with
 * the note that it is not there.
 */
async function atHive(app: { container: HTMLElement }, name: string) {
  await until(() => {
    const step = app.container.querySelector('section[aria-labelledby="batch-hive"]');
    return heading(app.container) === name && !!step && !!queryButton(step, 'Jetzt nicht');
  });
}
/**
 * "Jetzt senden" until the queue is empty. While a run is going (one an
 * enqueue started), syncNow joins it without force; only the next call forces.
 */
async function sendAll() {
  await until(async () => {
    await syncNow({ force: true });
    return queueState().entries.length === 0;
  });
}
const SKIP_B1 = '/api/batch-inspections/b1/skip';
const sent = (server: FakeServer) => server.sent.map((s) => `${s.method} ${s.path}`);
const chip = () => document.querySelector('[aria-live="polite"] a[href="/queue"]')?.textContent ?? '';
const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach', batchName: 'Herbstdurchsicht' };
const at = <T extends SaveCommand>(cmd: T, ms: number) => ({ ...cmd, createdAt: new Date(NOW.getTime() + ms).toISOString() }) as T & { kind: never };

/** Network off: the browser says so and the module answers nothing. */
function offline(server: FakeServer) {
  server.fail['*'] = 0;
  setOnline(false);
}

function online(server: FakeServer) {
  delete server.fail['*'];
  setOnline(true);
}

describe('a batch inspection without network', () => {
  it('is created, started and worked through on the device; the steps go in their order once the network is back', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1/batch/new' });
    // Opening the page online keeps round and hives on the device.
    await until(async () => !!(await getSnapshot('hives:a1')) && !!(await getSnapshot('round:a1')));
    offline(server);
    await click(app.container);
    expect(app.text()).toContain('Ohne Netz – wird später übertragen.');
    await submit(app.container, 'Starten');
    await until(() => app.path().endsWith('/inspect'));
    await atHive(app, 'Volk 1');
    expect(app.text()).toContain('Volk 1 von 3');
    expect(app.text()).toContain('0 von 3 durchgesehen · seit 0 Min.');

    // Hive 1 with the form, from the hives on the device.
    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'ohne Netz');
    await submit(app.container, 'Speichern und weiter');
    await atHive(app, 'Volk 2');
    expect(app.text()).toContain('Volk 1 ohne Netz gespeichert.');
    expect(app.text()).toContain('Volk 2 von 3');
    expect(app.text()).toContain('1 von 3 durchgesehen');
    // Hive 2: not now; hive 3: left out; hive 2 again.
    await click(button(app.container, 'Jetzt nicht'));
    await atHive(app, 'Volk 3');
    expect(app.text()).toContain('Volk 2 kommt ans Ende.');
    await click(button(app.container, 'Volk auslassen'));
    await click(button(dialog(), 'Auslassen'));
    await atHive(app, 'Volk 2');
    expect(app.text()).toContain('Volk 3 von 3');
    await submit(app.container, 'Speichern und weiter');
    await until(() => app.text().includes('Sammel-Durchsicht fertig'));
    expect(app.text()).toContain('2 durchgesehen, 1 ausgelassen');
    await until(() => chip() === '6 warten auf Übertragung');

    const entries = await listCommands();
    const id = String(entries[0]!.body.id);
    expect(id).toMatch(UUID_V4);
    expect(entries.map((e) => e.kind)).toEqual(['batch.create', 'batch.start', 'batch.inspect', 'batch.skip', 'batch.leaveOut', 'batch.inspect']);
    expect(entries.every((e) => e.group === batchGroup(id) && e.state === 'waiting')).toBe(true);
    const times = entries.map((e) => Date.parse(e.createdAt));
    for (let i = 1; i < times.length; i++) expect(times[i]).toBeGreaterThan(times[i - 1]!);
    expect(entries[0]!.label).toEqual({ hiveName: '', apiaryName: 'Garten am Bach', batchName: 'Durchsicht 02.11.2026' });
    expect(server.sent).toEqual([]);

    online(server);
    await until(() => queueState().entries.length === 0 && chip() === '');
    const path = `/api/batch-inspections/${id}`;
    expect(sent(server)).toEqual([
      'POST /api/batch-inspections',
      `POST ${path}/start`,
      `POST ${path}/inspect`,
      `POST ${path}/skip`,
      `DELETE ${path}/hives/h3`,
      `POST ${path}/inspect`,
    ]);
    const b = server.batches[0]!;
    expect(b.status).toBe('COMPLETED');
    expect(b.hives.map((e) => [e.hiveId, e.status, e.skippedCount])).toEqual([
      ['h1', 'COMPLETED', 0],
      ['h2', 'COMPLETED', 1],
      ['h3', 'CANCELLED', 0],
    ]);
    expect(server.inspections.map((i) => i.hiveId).sort()).toEqual(['h1', 'h2']);
    expect(server.inspections.find((i) => i.hiveId === 'h1')?.notes).toBe('ohne Netz');
    // The page stays at the end, the apiary has no open batch any more.
    expect(app.text()).toContain('Sammel-Durchsicht fertig');
    const page = await renderApp({ path: '/apiaries/a1' });
    await until(() => page.text().includes('Volk anlegen'));
    expect(page.text()).not.toContain('Sammel-Durchsichten');
    await until(async () => (await getSnapshot(`batch:${id}`)) === undefined);
  });

  it('shows the open batches of the device at the apiary and offers a new one where round and hives are kept', async () => {
    const server = new FakeServer().install();
    seed(server);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    started(server, [entry('h3', 0)], { id: 'b2', name: 'Entwurf', status: 'DRAFT', startedAt: null, createdAt: '2026-11-02T08:50:00.000Z' });
    // The apiary list keeps apiaries, rounds and hives; the apiary page the open batches.
    let app = await renderApp({ path: '/apiaries' });
    await until(async () => !!(await getSnapshot('hives:a1')) && !!(await getSnapshot('round:a1')));
    app = await renderApp({ path: '/apiaries/a1' });
    await until(async () => (await snapshotKeys()).filter((k) => k.startsWith('batch:')).length === 2);

    offline(server);
    app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Sammel-Durchsichten'));
    expect(app.text()).toContain('Ohne Netz – Stand vom');
    expect(button(app.container, 'Fortsetzen: Herbstdurchsicht').getAttribute('href')).toBe('/batch-inspections/b1/inspect');
    const remove = button(app.container, 'Löschen: Herbstdurchsicht') as HTMLButtonElement;
    expect(remove.disabled).toBe(true);
    expect(document.getElementById(remove.getAttribute('aria-describedby')!)?.textContent).toBe('Ohne Netz geht Löschen nicht.');
    // A draft starts on the device.
    await click(button(app.container, 'Starten: Entwurf'));
    await until(() => app.path() === '/batch-inspections/b2/inspect' && heading(app.container) === 'Volk 3');
    expect((await listCommands()).map((e) => [e.kind, e.group])).toEqual([['batch.start', 'batch:b2']]);

    // "Sammel-Durchsicht" leads to a new one.
    app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!queryButton(app.container, 'Sammel-Durchsicht'));
    await click(button(app.container, 'Sammel-Durchsicht'));
    expect(app.path()).toBe('/apiaries/a1/batch/new');
  });

  it('offers no new one where the hives are not kept', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.fail['GET /api/hives'] = 500;
    await renderApp({ path: '/apiaries' });
    await until(async () => !!(await getSnapshot('round:a1')));
    offline(server);
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!queryButton(app.container, 'Runde starten'));
    expect(queryButton(app.container, 'Sammel-Durchsicht')).toBeUndefined();
  });

  it('without the hive on the device the form is not there; "Jetzt nicht" and "Volk auslassen" are', async () => {
    const server = new FakeServer().install();
    seed(server);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    server.fail['GET /api/hives/h1'] = 0;
    server.fail['GET /api/hives'] = 500;
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await until(() => app.text().includes('Formular ohne Netz nicht verfügbar'));
    expect(queryButton(app.container, 'Speichern und weiter')).toBeUndefined();
    expect(queryButton(app.container, 'Jetzt nicht')).toBeDefined();
    expect(queryButton(app.container, 'Volk auslassen')).toBeDefined();
  });

  it('a planned inspection is completed without network after the inspect, in the same group, without its date', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1', openInspectionId: 'p1' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    server.inspections = [inspection({ id: 'p1', hiveId: 'h1', status: 'SCHEDULED' })];
    started(server, [entry('h1', 0), entry('h2', 1)]);
    server.fail['GET /api/inspections/p1'] = 0;
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await until(() => app.text().includes('Geplante Durchsicht damit erledigen'));
    offline(server);
    await submit(app.container, 'Speichern und weiter');
    await until(async () => (await listCommands()).length === 2);
    const [inspect, update] = await listCommands();
    expect(inspect).toMatchObject({ kind: 'batch.inspect', group: 'batch:b1', body: { hiveId: 'h1' } });
    expect(update).toMatchObject({ kind: 'plan.cancel', group: 'batch:b1', path: '/api/inspections/p1', body: { status: 'CANCELLED', ifOpen: true } });
    expect(Date.parse(update!.createdAt)).toBeGreaterThan(Date.parse(inspect!.createdAt));
  });
});

describe('the snapshots of an apiary for its batch inspection', () => {
  const kept = async () => (await snapshotKeys()).filter((k) => /^(hives|insp|plan|feed):/.test(k));

  it('a viewer opening a direct link gets no hives, notes, plans or feed types on the device', async () => {
    const server = new FakeServer().install();
    seed(server, THREE, 'VIEWER');
    started(server, [entry('h1', 0)]);
    for (const path of ['/apiaries/a1/batch/new', '/batch-inspections/b1/inspect']) {
      const app = await renderApp({ path });
      await until(() => app.text().includes('Keine Berechtigung'));
      for (let i = 0; i < 20; i++) await flush();
      expect(await kept()).toEqual([]);
    }
  });

  it('an editor gets them as before', async () => {
    const server = new FakeServer().install();
    seed(server, THREE, 'EDITOR');
    const app = await renderApp({ path: '/apiaries/a1/batch/new' });
    await until(async () => (await kept()).length === 3);
    expect((await kept()).sort()).toEqual(['feed:a1', 'hives:a1', 'insp:a1']);
    expect(app.text()).not.toContain('Keine Berechtigung');
  });
});

describe('a batch inspection with steps waiting', () => {
  const SKIP = '/api/batch-inspections/b1/skip';

  it('queues a new step with network too and sends it after the waiting one', async () => {
    const server = new FakeServer().install();
    seed(server);
    started(server, [entry('h1', 0), entry('h2', 1), entry('h3', 2)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    // No answer: the skip waits.
    server.fail[`POST ${SKIP}`] = 0;
    await click(button(app.container, 'Jetzt nicht'));
    await atHive(app, 'Volk 2');
    // The group waits: leaving out does not go to the module first.
    await click(button(app.container, 'Volk auslassen'));
    await click(button(dialog(), 'Auslassen'));
    await until(() => heading(app.container) === 'Volk 3');
    expect(sent(server).filter((x) => x.startsWith('DELETE'))).toEqual([]);
    expect((await listCommands()).map((e) => e.kind)).toEqual(['batch.skip', 'batch.leaveOut']);
    const before = server.sent.length;
    delete server.fail[`POST ${SKIP}`];
    await sendAll();
    expect(sent(server).slice(before)).toEqual([`POST ${SKIP}`, 'DELETE /api/batch-inspections/b1/hives/h2']);
    expect(server.batches[0]!.hives.map((e) => [e.hiveId, e.status, e.skippedCount])).toEqual([
      ['h1', 'PENDING', 1],
      ['h2', 'CANCELLED', 0],
      ['h3', 'PENDING', 0],
    ]);
    // The view does not jump back once the module's state replaces the device's.
    await flush();
    expect(heading(app.container)).toBe('Volk 3');
  });

  it('a lost answer repeats the same action id; the module counts the skip once', async () => {
    const server = new FakeServer().install();
    seed(server);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    server.lose[`POST ${SKIP}`] = 1;
    await click(button(app.container, 'Jetzt nicht'));
    await until(() => heading(app.container) === 'Volk 2');
    expect(server.batches[0]!.hives[0]!.skippedCount).toBe(1);
    await sendAll();
    const bodies = server.sent.filter((x) => x.path === SKIP).map((x) => x.body);
    expect(bodies).toHaveLength(2);
    expect(bodies[1]).toEqual(bodies[0]);
    expect(server.batches[0]!.hives[0]!.skippedCount).toBe(1);
  });

  it('a lost answer of the create repeats its id; the start waits behind it and the module keeps one batch', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1/batch/new' });
    server.lose['POST /api/batch-inspections'] = 1;
    await submit(app.container, 'Starten');
    await until(() => app.path().endsWith('/inspect') && queueState().entries.length === 0);
    await until(() => heading(app.container) === 'Volk 1');
    const creates = server.sent.filter((x) => x.path === '/api/batch-inspections').map((x) => x.body!.id);
    expect(creates).toHaveLength(2);
    expect(creates[1]).toBe(creates[0]);
    expect(server.batches).toHaveLength(1);
    expect(server.batches[0]!.status).toBe('IN_PROGRESS');
    expect(server.sent.filter((x) => x.path.endsWith('/start'))).toHaveLength(1);
  });

  it('a conflict says so with a link to the queue and holds deleting', async () => {
    const server = new FakeServer().install();
    seed(server);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    await bindAccount(ME);
    const e = await enqueue(at(batchSkipCommand('b1', 'h1'), -1000), LABEL, 'h1', { group: 'batch:b1' });
    await patchCommand({ ...e, state: 'conflict', status: 400 });
    await putSnapshot({ key: 'batch:b1', at: NOW.toISOString(), data: storedOf(server.batches[0]!) });
    let app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await until(() => app.text().includes('wurde nicht angenommen'));
    expect(button(app.container, 'Zur Warteschlange').getAttribute('href')).toBe('/queue');
    // The device shows the batch with the refused step, as the person made it.
    expect(heading(app.container)).toBe('Volk 2');

    app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!queryButton(app.container, 'Löschen: Herbstdurchsicht'));
    const remove = button(app.container, 'Löschen: Herbstdurchsicht') as HTMLButtonElement;
    expect(remove.disabled).toBe(true);
    expect(document.getElementById(remove.getAttribute('aria-describedby')!)?.textContent).toBe(
      'Löschen geht erst, wenn alle Schritte der Sammel-Durchsicht übertragen sind.',
    );
  });
});

describe('the cancel of a plan by a batch inspection', () => {
  it('a 409 (closed elsewhere already) counts as done: the next step of the batch goes in the same run', async () => {
    const server = new FakeServer().install();
    seed(server);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    server.inspections = [inspection({ id: 'p1', hiveId: 'h1', status: 'COMPLETED', notes: 'von Anna' })];
    await bindTab(ME);
    const plan = { id: 'p1', hiveId: 'h1', date: NOW.toISOString(), isAllDay: true };
    await putSnapshot({ key: 'plan:a1', at: NOW.toISOString(), data: [plan, { ...plan, id: 'p2' }] });
    await enqueue(at(planCancelCommand('p1'), 1000), LABEL, 'h1', { group: 'batch:b1' });
    await enqueue(at(batchSkipCommand('b1', 'h1'), 2000), LABEL, 'h1', { group: 'batch:b1' });
    await syncNow({ force: true });
    expect(sent(server)).toEqual(['PATCH /api/inspections/p1', `POST ${SKIP_B1}`]);
    expect(await listCommands()).toEqual([]);
    expect(server.inspections[0]).toMatchObject({ status: 'COMPLETED', notes: 'von Anna' });
    // The plan leaves the device as after a cancel that went through.
    expect((await getSnapshot<{ id: string }[]>('plan:a1'))!.data.map((p) => p.id)).toEqual(['p2']);
  });

  it('outside a batch inspection a 409 stays a conflict', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.inspections = [inspection({ id: 'p1', hiveId: 'h1', status: 'COMPLETED' })];
    await bindTab(ME);
    await enqueue(at(planCancelCommand('p1'), 1000), LABEL, 'h1');
    await syncNow({ force: true });
    expect(await listCommands()).toMatchObject([{ kind: 'plan.cancel', state: 'conflict', status: 409 }]);
  });

  it('with network a 409 on the cancel shows no error', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1', openInspectionId: 'p1' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    server.inspections = [inspection({ id: 'p1', hiveId: 'h1', status: 'SCHEDULED' })];
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await until(() => app.text().includes('Geplante Durchsicht'));
    // Completed elsewhere while the form was open.
    Object.assign(server.inspections[0]!, { status: 'COMPLETED', notes: 'von Anna' });
    await submit(app.container, 'Speichern und weiter');
    await atHive(app, 'Volk 2');
    await until(() => server.sent.some((x) => x.method === 'PATCH' && x.path === '/api/inspections/p1'));
    for (let i = 0; i < 10; i++) await flush();
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
    expect(server.inspections.find((x) => x.id === 'p1')).toMatchObject({ status: 'COMPLETED', notes: 'von Anna' });
    expect(server.sent.find((x) => x.method === 'PATCH')?.body).toEqual({ status: 'CANCELLED', ifOpen: true });
  });
});

/** A batch of the fake server as the module answers it, kept as base. */
function storedOf(b: Batch): StoredBatch {
  return {
    id: b.id,
    name: b.name,
    apiaryId: b.apiaryId,
    status: b.status,
    startedAt: b.startedAt,
    createdAt: b.createdAt,
    hives: b.hives.map((e) => ({ ...e, hive: { id: e.hiveId, name: `Volk ${e.hiveId.slice(1)}`, status: 'ACTIVE', apiaryId: b.apiaryId } })),
  };
}

describe('online', () => {
  it('after the last hive the current hive is not loaded again (the module answers 400 then)', async () => {
    const server = new FakeServer().install();
    seed(server);
    started(server, [entry('h1', 0)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    await submit(app.container, 'Speichern und weiter');
    await until(() => app.text().includes('Sammel-Durchsicht fertig'));
    await flush();
    expect(server.calls().filter((c) => c.endsWith('/current'))).toHaveLength(1);
  });

  it('404 when leaving out offers "Stand neu laden", which loads the current hive anew', async () => {
    const server = new FakeServer().install();
    seed(server);
    started(server, [entry('h1', 0), entry('h2', 1)]);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await atHive(app, 'Volk 1');
    server.fail['DELETE /api/batch-inspections/b1/hives/h1'] = 404;
    await click(button(app.container, 'Volk auslassen'));
    await click(button(dialog(), 'Auslassen'));
    await until(() => !!queryButton(app.container, 'Stand neu laden'));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('nicht mehr an der Reihe');
    expect(await listCommands()).toEqual([]);
    server.batches[0]!.hives[0]!.status = 'CANCELLED';
    const before = server.calls().filter((c) => c.endsWith('/current')).length;
    await click(button(app.container, 'Stand neu laden'));
    await until(() => heading(app.container) === 'Volk 2');
    expect(server.calls().filter((c) => c.endsWith('/current')).length).toBe(before + 1);
  });
});

describe('the store of a batch inspection', () => {
  it('a step that went through lands in the base: the device shows the same before and after', async () => {
    const server = new FakeServer().install();
    seed(server);
    const b = started(server, [entry('h1', 0), entry('h2', 1)]);
    await bindAccount(ME);
    await putSnapshot({ key: 'batch:b1', at: NOW.toISOString(), data: storedOf(b) });
    await enqueue(at(batchSkipCommand('b1', 'h1'), 1000), LABEL, 'h1', { group: 'batch:b1' });
    const inspect = await enqueue(at(batchInspectCommand('b1', { hiveId: 'h2', date: NOW.toISOString() }), 2000), LABEL, 'h2', {
      group: 'batch:b1',
    });
    const before = (await localBatch('b1'))!.batch;
    server.fail['POST /api/batch-inspections/b1/inspect'] = 409;
    await renderApp({ path: '/queue' });
    await until(() => queueState().entries.length === 1 && queueState().entries[0]!.state === 'conflict');
    expect(queueState().entries[0]!.id).toBe(inspect.id);
    const after = (await localBatch('b1'))!.batch;
    expect(after.hives).toEqual(before.hives);
    expect(after.status).toBe(before.status);
    expect((await getSnapshot<StoredBatch>('batch:b1'))!.data.hives.map((h) => [h.hiveId, h.order, h.skippedCount])).toEqual([
      ['h2', 1, 0],
      ['h1', 2, 1],
    ]);
  });

  it('keeps only the named fields of batches and hives', async () => {
    const server = new FakeServer().install();
    seed(server);
    started(server, [entry('h1', 0)]);
    started(server, [entry('h2', 0, { status: 'COMPLETED' })], { id: 'b3', status: 'COMPLETED' });
    await bindTab(ME);
    await saveBatches('a1', server.batches.map((b) => server.batchOut(b)));
    await saveHives('a1', server.hives);
    expect((await snapshotKeys()).sort()).toEqual(['batch:b1', 'hives:a1']);
    const batch = (await getSnapshot<StoredBatch>('batch:b1'))!.data;
    expect(Object.keys(batch).sort()).toEqual(['apiaryId', 'createdAt', 'hives', 'id', 'name', 'startedAt', 'status']);
    expect(Object.keys(batch.hives[0]!).sort()).toEqual(['completedAt', 'hive', 'hiveId', 'id', 'inspectionId', 'order', 'skippedCount', 'status']);
    expect(Object.keys(batch.hives[0]!.hive!).sort()).toEqual(['apiaryId', 'id', 'name', 'status']);
    const hives = (await getSnapshot<object[]>('hives:a1'))!.data;
    for (const h of hives) expect(Object.keys(h).sort()).toEqual(['apiaryId', 'frequencyDays', 'id', 'inspectionType', 'name', 'positionCol', 'positionRow', 'status']);
    // No longer open: its base goes.
    server.batches[0]!.status = 'COMPLETED';
    await saveBatches('a1', server.batches.map((b) => server.batchOut(b)));
    expect(await getSnapshot('batch:b1')).toBeUndefined();
  });

  it('prune keeps the base of a group that waits, also after 7 days', async () => {
    await bindAccount(ME);
    const old = new Date(NOW.getTime() - 8 * DAY).toISOString();
    const base = (id: string): StoredBatch => ({ id, name: id, apiaryId: 'a1', status: 'IN_PROGRESS', startedAt: old, createdAt: old, hives: [] });
    await putSnapshot({ key: 'batch:b1', at: old, data: base('b1') });
    await putSnapshot({ key: 'batch:b2', at: old, data: base('b2') });
    await enqueue(at(batchStartCommand('b1'), -2 * DAY), LABEL, '', { group: 'batch:b1' });
    await prune(NOW.getTime());
    expect((await snapshotKeys()).sort()).toEqual(['batch:b1']);
    // The entry ends after 14 days, then the base goes too.
    await prune(NOW.getTime() + 13 * DAY);
    expect(await snapshotKeys()).toEqual([]);
  });
});

describe('the queue page with a batch inspection', () => {
  async function filled() {
    await bindAccount(ME);
    const id = 'b9b9b9b9-0000-4000-8000-000000000009';
    const label = { hiveName: '', apiaryName: 'Garten am Bach', batchName: 'Herbst' };
    const create = await enqueue(at(batchCreateCommand({ id, name: 'Herbst', apiaryId: 'a1', hiveIds: ['h1'] }), 1000), label, '', {
      group: batchGroup(id),
      base: { key: `batch:${id}`, at: NOW.toISOString(), data: { id, name: 'Herbst', apiaryId: 'a1', status: 'DRAFT', startedAt: null, createdAt: NOW.toISOString(), hives: [] } },
    });
    await enqueue(at(batchStartCommand(id), 2000), label, '', { group: batchGroup(id) });
    await enqueue(at(batchSkipCommand(id, 'h1'), 3000), { ...label, hiveName: 'Volk 1' }, 'h1', { group: batchGroup(id) });
    const other = await enqueue(at(createInspectionCommand({ hiveId: 'h5', date: NOW.toISOString() }), 4000), { hiveName: 'Volk 5', apiaryName: 'Garten am Bach' }, 'h5');
    return { id, create, other };
  }

  const item = (kind: string) =>
    [...document.querySelectorAll('li')].find((li) => li.querySelector('span')?.textContent === kind) as HTMLElement;

  it('names the steps and the batch; discarding the create drops its group and base, another step only itself', async () => {
    const { id, create, other } = await filled();
    const server = new FakeServer().install();
    offline(server);
    const app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Sammel-Durchsicht anlegen'));
    expect(app.text()).toContain('Sammel-Durchsicht starten');
    expect(app.text()).toContain('Jetzt nicht');
    expect(item('Sammel-Durchsicht anlegen').textContent).toContain('Herbst');
    expect(item('Sammel-Durchsicht anlegen').textContent).not.toContain('Volk');
    expect(item('Jetzt nicht').textContent).toContain('Volk 1');
    expect(app.text()).not.toContain(id);

    await click(button(item('Jetzt nicht'), 'Verwerfen'));
    expect(dialog().textContent).not.toContain('weiteren');
    await click(button(dialog(), 'Verwerfen'));
    await until(async () => (await listCommands()).length === 3);

    await click(button(item('Sammel-Durchsicht anlegen'), 'Verwerfen'));
    expect(dialog().textContent).toContain('gelöscht. Auch 1 weiterer Schritt dieser Sammel-Durchsicht wird gelöscht.');
    await click(button(dialog(), 'Verwerfen'));
    await until(async () => (await listCommands()).length === 1);
    expect((await listCommands()).map((e) => e.id)).toEqual([other.id]);
    expect(await getSnapshot(`batch:${id}`)).toBeUndefined();
    expect(create.id).not.toBe(other.id);
  });

  it('"Neu erfassen" leads to the batch inspection', async () => {
    await bindAccount(ME);
    const e = await enqueue(at(batchSkipCommand('b1', 'h1'), 1000), LABEL, 'h1', { group: 'batch:b1' });
    await patchCommand({ ...e, state: 'conflict', status: 409 });
    const server = new FakeServer().install();
    seed(server);
    started(server, [entry('h1', 0)]);
    const app = await renderApp({ path: '/queue' });
    await until(() => !!queryButton(app.container, 'Neu erfassen'));
    await click(button(app.container, 'Neu erfassen'));
    expect(app.path()).toBe('/batch-inspections/b1/inspect');
  });
});

describe('the sync of groups', () => {
  for (const status of [400, 404, 409]) {
    it(`${status} holds back the later steps of the same batch only; other batches, hives and old entries go on`, async () => {
      await bindAccount(ME);
      const start = await enqueue(at(batchStartCommand('b1'), 1000), LABEL, '', { group: 'batch:b1' });
      const skip = await enqueue(at(batchSkipCommand('b1', 'h1'), 2000), LABEL, 'h1', { group: 'batch:b1' });
      const other = await enqueue(at(batchStartCommand('b2'), 3000), LABEL, '', { group: 'batch:b2' });
      // An entry of 2g-i without group, of the same hive as the held skip: its group is the hive.
      const old = await enqueue(at(createInspectionCommand({ hiveId: 'h1', date: NOW.toISOString() }), 4000), LABEL, 'h1');
      const server = new FakeServer().install();
      seed(server);
      started(server, [entry('h1', 0)], { status: 'DRAFT', startedAt: null });
      started(server, [entry('h2', 0)], { id: 'b2', status: 'DRAFT', startedAt: null });
      server.fail['POST /api/batch-inspections/b1/start'] = status;
      await renderApp({ path: '/queue' });
      await until(() => queueState().entries.length === 2 && !queueState().sending);
      expect(sent(server)).toEqual(['POST /api/batch-inspections/b1/start', 'POST /api/batch-inspections/b2/start', 'POST /api/inspections']);
      expect((await listCommands()).map((e) => [e.id, e.state, e.status])).toEqual([
        [start.id, 'conflict', status],
        [skip.id, 'waiting', undefined],
      ]);
      expect(other.id).not.toBe(old.id);
    });
  }
});
