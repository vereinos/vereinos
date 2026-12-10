import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { localInspection, localInspections, unsentInspection } from './lib/insp-local';
import { saveApiaries, saveFeedTypes, saveHives, saveInspections } from './lib/offline';
import {
  enqueue,
  getMeta,
  listCommands,
  putMeta,
  type QueueEntry,
  queueState,
  refreshQueue,
  replaceCreate,
  setQueueState,
  SYNC_LOCK,
} from './lib/queue';
import { dropCommand, patchCommand } from './test/queue-store';
import { accountUnbound, syncNow } from './lib/sync';
import { batchInspectCommand, createInspectionCommand, createQuickCheckCommand } from './lib/save';
import { apiary, FakeServer, feedType, hive, inspection, ME } from './test/fake-server';
import { bindTab, button, click, controls, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ActionInput, ApiaryRole, Me } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Tuesday 3 November 2026, 10:00 local. */
const NOW = new Date('2026-11-03T09:00:00.000Z');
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

const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' };
const OTHER: Me = { name: 'Bernd Helfer', rights: ME.rights, coreUrl: 'https://verein.example/', account: 'Zq8wE4rT6yU2iO0pA1sDfG' };
const SYRUP = feedType({ id: 'f0000000-0000-4000-8000-000000000002', label: 'Mein Sirup' });
const FEEDING: ActionInput = { type: 'FEEDING', details: { type: 'FEEDING', feedTypeId: SYRUP.id, amount: 2, unit: 'l' } };
const NOTE_ACTION: ActionInput = { type: 'NOTE', notes: 'Rähmchen geprüft', details: { type: 'NOTE' } };
/** An inspection of the snapshot insp:, older than the new one. */
const I1 = inspection({ id: 'i1', date: '2026-11-01T10:00:00.000Z', notes: 'Ruhig, viel Pollen', updatedAt: '2026-11-01T12:00:00.000Z' });

/** A new inspection made without network at 09:30 local, as the form puts it into the queue. */
function created(over: Record<string, unknown> = {}) {
  const cmd = createInspectionCommand({
    hiveId: 'h1',
    date: '2026-11-03T08:30:00.000Z',
    isAllDay: false,
    status: 'COMPLETED',
    notes: 'Notiz A',
    observations: { strength: 7, queenSeen: true },
    actions: [FEEDING, NOTE_ACTION],
    ...over,
  });
  return { ...cmd, kind: 'inspection.create' as const };
}

async function waiting(over: Record<string, unknown> = {}, state: Partial<QueueEntry> = {}): Promise<QueueEntry> {
  const e = await enqueue(created(over), LABEL, 'h1');
  if (Object.keys(state).length === 0) return e;
  const changed = { ...e, ...state };
  await patchCommand(changed);
  await refreshQueue();
  return changed;
}

/** The device as after loading the apiaries an hour ago. */
async function stored({ role = 'OWNER' }: { role?: ApiaryRole } = {}) {
  await bindTab(ME, BEFORE);
  await saveApiaries({ apiaries: [apiary({ role })], pendingMemberships: 0 }, BEFORE);
  await saveHives('a1', [hive()], BEFORE);
  await saveInspections('a1', [I1], BEFORE);
  await saveFeedTypes('a1', [SYRUP], BEFORE);
}

function seed(server: FakeServer) {
  server.apiaries = [apiary()];
  server.hives = [hive()];
  server.inspections = [structuredClone(I1)];
  server.feedTypes = [SYRUP];
  return server;
}

function offline(server = new FakeServer().install()) {
  seed(server);
  server.fail['*'] = 0;
  setOnline(false);
  return server;
}

function section(root: ParentNode, heading: string): HTMLElement | undefined {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  return h?.closest('section') ?? undefined;
}

const status = (root: ParentNode) => [...root.querySelectorAll('[role="status"]')].map((e) => e.textContent ?? '').join(' ');
const chip = () => document.querySelector('[aria-live="polite"] a[href="/queue"]')?.textContent ?? '';
const writes = (server: FakeServer) => server.calls().filter((c) => !c.startsWith('GET'));
/** A wait after a failure (at most MAX_WAIT_MS, else initQueue resets it): with network the entry stays in the queue. */
const LATER = { attempts: 1, nextTryAt: NOW.getTime() + 10 * 60_000 };

describe('replaceCreate', () => {
  it('replaces the body of a waiting create and keeps id, hive, createdAt, group and the number of entries', async () => {
    await bindTab(ME);
    const other = await enqueue({ ...createQuickCheckCommand({ hiveId: 'h1', apiaryId: 'a1', date: NOW.toISOString(), tags: [] }), kind: 'quickCheck.create' }, LABEL, 'h1');
    const e = await waiting();
    const id = e.body.id as string;
    expect(await replaceCreate(id, { notes: 'Notiz B', date: NOW.toISOString(), id: 'other', hiveId: 'h9' }, { ...LABEL, hiveName: 'Volk 1a' })).toBe(
      'replaced',
    );
    const list = await listCommands();
    expect(list).toHaveLength(2);
    const after = list.find((x) => x.id === e.id)!;
    expect(after).toMatchObject({ id: e.id, createdAt: e.createdAt, hiveId: 'h1', state: 'waiting', label: { hiveName: 'Volk 1a' } });
    expect(after.group).toBe(e.group);
    expect(after.body).toEqual({ notes: 'Notiz B', date: NOW.toISOString(), id, hiveId: 'h1' });
    expect(list.find((x) => x.id === other.id)).toEqual(other);
  });

  it('changes nothing of a refused one and says gone when it is not there', async () => {
    await bindTab(ME);
    const e = await waiting({}, { state: 'conflict', status: 403 });
    expect(await replaceCreate(e.body.id as string, { notes: 'Notiz B' }, LABEL)).toBe('conflict');
    expect(await listCommands()).toEqual([e]);
    expect(await replaceCreate('not-there', { notes: 'Notiz B' }, LABEL)).toBe('gone');
    await dropCommand(e.id);
    expect(await replaceCreate(e.body.id as string, { notes: 'Notiz B' }, LABEL)).toBe('gone');
    // A step of a batch inspection is no inspection.create.
    const step = batchInspectCommand('b1', { hiveId: 'h1', date: NOW.toISOString() });
    await enqueue({ ...step, kind: 'batch.inspect' }, LABEL, 'h1', { group: 'batch:b1' });
    expect(await replaceCreate(step.body.id as string, { notes: 'x' }, LABEL)).toBe('gone');
  });

  it('runs under the lock of the sync', async () => {
    await bindTab(ME);
    const e = await waiting();
    let release = () => {};
    const held = new Promise<void>((r) => (release = r));
    const names: string[] = [];
    let first = true;
    Object.defineProperty(navigator, 'locks', {
      configurable: true,
      value: {
        async request(name: string, _opts: LockOptions, fn: (lock: Lock | null) => Promise<unknown>) {
          names.push(name);
          // Another tab sends: the first request waits until it is done.
          if (first) {
            first = false;
            await held;
          }
          return fn({ name, mode: 'exclusive' } as Lock);
        },
      },
    });
    try {
      let outcome: string | undefined;
      const replacing = replaceCreate(e.body.id as string, { notes: 'Notiz B' }, LABEL).then((r) => (outcome = r));
      for (let i = 0; i < 5; i++) await flush();
      expect(names).toEqual([SYNC_LOCK]);
      expect(outcome).toBeUndefined();
      expect((await listCommands())[0]!.body.notes).toBe('Notiz A');
      release();
      await replacing;
      expect(outcome).toBe('replaced');
    } finally {
      delete (navigator as { locks?: unknown }).locks;
    }
  });
});

describe('entries of another account', () => {
  /** The ways the waiting entries stop being this tab's. */
  const cases: [string, () => Promise<void>][] = [
    ['a 412 said the session is of another account', async () => setQueueState({ paused: true, wrongAccount: true })],
    ['the bind failed (accountUnbound)', async () => accountUnbound()],
    ['the store holds another account than the tab bound', async () => putMeta({ ...(await getMeta())!, account: OTHER.account! })],
  ];

  it.each(cases)('%s: the waiting new inspection is not shown', async (_name, foreign) => {
    await stored();
    const e = await waiting();
    const id = e.body.id as string;
    expect(await unsentInspection(id)).not.toBeNull();
    await foreign();
    expect(await unsentInspection(id)).toBeNull();
    expect(await localInspection(id)).toBeNull();
    expect((await localInspections('h1')).map((i) => i.id)).not.toContain(id);
  });

  it.each(cases)('%s: replaceCreate changes nothing and says foreign', async (_name, foreign) => {
    await bindTab(ME);
    const e = await waiting();
    await foreign();
    expect(await replaceCreate(e.body.id as string, { notes: 'Notiz B' }, LABEL)).toBe('foreign');
    expect(await listCommands()).toEqual([e]);
  });

  it('after a 412 the detail page asks the module and shows nothing of the waiting one', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    const e = await waiting({}, LATER);
    const id = e.body.id as string;
    const app = await renderApp({ path: `/inspections/${id}` });
    await until(() => app.text().includes('Notiz A'));
    expect(server.calls()).not.toContain(`GET /api/inspections/${id}`);
    // The session of the module became another person's; the next run gets 412.
    server.me = { ...OTHER };
    await syncNow({ force: true });
    await until(() => queueState().wrongAccount);
    await until(() => !app.text().includes('Notiz A'));
    expect(server.calls()).toContain(`GET /api/inspections/${id}`);
    expect(app.text()).not.toContain('Noch nicht übertragen');
    expect(app.text()).not.toContain('Rähmchen geprüft');
    expect((await listCommands()).map((x) => [x.id, x.body.notes])).toEqual([[e.id, 'Notiz A']]);
  });

  it('the edit page says so when the entries became another account\'s before saving', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    const e = await waiting({}, LATER);
    const id = e.body.id as string;
    const app = await renderApp({ path: `/inspections/${id}/edit` });
    await until(() => field<HTMLTextAreaElement>(app.container, 'Notizen')?.value === 'Notiz A');
    // Another tab bound another account to the store meanwhile.
    await putMeta({ ...(await getMeta())!, account: OTHER.account! });
    await type(field(app.container, 'Notizen'), 'Notiz B');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes('Die Einträge auf diesem Gerät gehören zu einem anderen Zugang. Deine Änderung wurde nicht gespeichert.'));
    expect(app.container.querySelector('textarea')).toBeNull();
    expect(button(app.container, 'Zur Warteschlange').getAttribute('href')).toBe('/queue');
    // The new one is another account's now: back to its hive, not to it.
    expect(button(app.container, 'Zurück zum Volk').getAttribute('href')).toBe('/hives/h1');
    expect((await listCommands()).map((x) => x.body.notes)).toEqual(['Notiz A']);
    expect(writes(server)).toEqual([]);
  });
});

describe('a new inspection on the device', () => {
  it('comes from its waiting entry, without insp:, score and author', async () => {
    await bindTab(ME);
    const e = await waiting({ observations: { strength: 7 } });
    const id = e.body.id as string;
    const ins = (await localInspection(id))!;
    expect(ins).toMatchObject({
      id,
      hiveId: 'h1',
      date: '2026-11-03T08:30:00.000Z',
      isAllDay: false,
      status: 'COMPLETED',
      notes: 'Notiz A',
      createdByUserName: null,
      offlineAt: e.createdAt,
      pending: true,
      conflict: false,
      unsent: true,
    });
    expect(ins.score).toBeUndefined();
    // What the round leaves out counts as not observed.
    expect(ins.observations.strength).toBe(7);
    expect(ins.observations.queenSeen).toBeNull();
    expect(ins.observations.broodPattern).toBeNull();
    expect(ins.actions.map((a) => [a.id, a.type, a.notes])).toEqual([
      [`${id}-0`, 'FEEDING', undefined],
      [`${id}-1`, 'NOTE', 'Rähmchen geprüft'],
    ]);
    await patchCommand({ ...e, state: 'conflict', status: 403 });
    expect(await localInspection(id)).toMatchObject({ pending: false, conflict: true, unsent: true });
  });

  it('is listed with the inspections of insp:, newest first; a step of a batch inspection is not', async () => {
    await stored();
    const e = await waiting();
    const step = batchInspectCommand('b1', { hiveId: 'h1', date: NOW.toISOString(), notes: 'Sammel' });
    await enqueue({ ...step, kind: 'batch.inspect' }, LABEL, 'h1', { group: 'batch:b1' });
    await enqueue(created({ hiveId: 'h2' }), { ...LABEL, hiveName: 'Volk 2' }, 'h2');
    const list = await localInspections('h1');
    expect(list.map((i) => [i.id, !!i.unsent])).toEqual([
      [e.body.id, true],
      ['i1', false],
    ]);
    expect(await localInspection(step.body.id as string)).toBeNull();
  });
});

describe('a new inspection without network', () => {
  it('opens from the hive, shows "Noch nicht übertragen" with "Löschen" (2g-ii-c-ii-b-iii) and saves an edit into its entry', async () => {
    await stored();
    const server = offline();
    const e = await waiting();
    const id = e.body.id as string;
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!section(app.container, 'Letzte Durchsichten')?.textContent?.includes('03.11.2026, 09:30'));
    const recent = section(app.container, 'Letzte Durchsichten')!;
    expect(recent.textContent).toContain('wartet');
    expect(recent.textContent).toContain('01.11.2026, 11:00');
    await click(button(recent, '03.11.2026, 09:30'));
    expect(app.path()).toBe(`/inspections/${id}`);
    await until(() => app.text().includes('Notiz A'));
    expect(app.text()).toContain('Noch nicht übertragen – nur auf diesem Gerät gespeichert.');
    expect(app.text()).not.toContain('Ohne Netz – Stand vom');
    expect(app.text()).toContain('wartet');
    expect(section(app.container, 'Aktionen')?.textContent).toContain('Rähmchen geprüft');
    expect(button(app.container, 'Löschen')).toHaveProperty('disabled', false);
    expect(app.text()).not.toContain('Anna Imkerin');

    await click(button(app.container, 'Bearbeiten'));
    await until(() => field<HTMLTextAreaElement>(app.container, 'Notizen').value === 'Notiz A');
    expect(controls(app.container)).not.toContain('Löschen');
    await type(field(app.container, 'Notizen'), 'Notiz B');
    await submit(app.container, 'Speichern');
    await until(() => app.path() === `/inspections/${id}` && app.text().includes('Notiz B'));
    expect(status(app.container)).toContain('Änderung ohne Netz gespeichert – wird später übertragen.');
    const list = await listCommands();
    expect(list).toHaveLength(1);
    expect(list[0]).toMatchObject({ id: e.id, kind: 'inspection.create', createdAt: e.createdAt, hiveId: 'h1' });
    expect(list[0]!.body).toMatchObject({ id, hiveId: 'h1', notes: 'Notiz B', isAllDay: false, status: 'COMPLETED' });
    // The actions stay as they were, though the form did not change them.
    expect(list[0]!.body.actions).toEqual([FEEDING, NOTE_ACTION]);
    expect(writes(server)).toEqual([]);
    await until(() => chip().includes('1 wartet'));

    // With network exactly one POST goes, with the last input.
    server.fail = {};
    setOnline(true);
    await until(async () => (await listCommands()).length === 0);
    expect(writes(server)).toEqual(['POST /api/inspections']);
    expect(server.inspections.filter((i) => i.id === id).map((i) => i.notes)).toEqual(['Notiz B']);
  });

  it('without the right to edit hives there is no "Bearbeiten"', async () => {
    await stored({ role: 'VIEWER' });
    offline();
    const e = await waiting();
    const app = await renderApp({ path: `/inspections/${e.body.id as string}` });
    await until(() => app.text().includes('Notiz A'));
    expect(app.text()).toContain('Noch nicht übertragen');
    expect(queryButton(app.container, 'Bearbeiten')).toBeUndefined();
  });

  it('a refused one shows "Konflikt" and locks the form', async () => {
    await stored();
    offline();
    const e = await waiting({}, { state: 'conflict', status: 403 });
    const app = await renderApp({ path: `/inspections/${e.body.id as string}` });
    await until(() => app.text().includes('Konflikt'));
    await click(button(app.container, 'Bearbeiten'));
    await until(() => app.text().includes('Diese Durchsicht wurde beim Übertragen nicht angenommen.'));
    expect(app.container.querySelector('textarea')).toBeNull();
    expect(button(app.container, 'Zur Warteschlange').getAttribute('href')).toBe('/queue');
    // The refused one is still on the device: the link leads back to it.
    await click(button(app.container, 'Zurück zur Durchsicht'));
    await until(() => app.path() === `/inspections/${e.body.id as string}` && !!queryButton(app.container, 'Bearbeiten'));
  });
});

describe('a new inspection with network', () => {
  it('while its entry waits, the page reads no GET and saving sends no PATCH', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    const e = await waiting({}, LATER);
    const id = e.body.id as string;
    const app = await renderApp({ path: `/inspections/${id}` });
    await until(() => app.text().includes('Notiz A'));
    expect(app.text()).toContain('Noch nicht übertragen');
    await click(button(app.container, 'Bearbeiten'));
    await until(() => !!app.container.querySelector('textarea'));
    await type(field(app.container, 'Notizen'), 'Notiz B');
    await submit(app.container, 'Speichern');
    await until(() => app.path() === `/inspections/${id}` && app.text().includes('Notiz B'));
    expect(server.calls().filter((c) => c.includes(`/api/inspections/${id}`))).toEqual([]);
    expect(writes(server)).toEqual([]);
    expect((await listCommands()).map((x) => [x.id, x.body.notes])).toEqual([[e.id, 'Notiz B']]);
  });

  it('gone meanwhile: says so and loads it from the module, without the input', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    const e = await waiting({}, LATER);
    const id = e.body.id as string;
    const app = await renderApp({ path: `/inspections/${id}/edit` });
    await until(() => field<HTMLTextAreaElement>(app.container, 'Notizen')?.value === 'Notiz A');
    // Another tab sent it meanwhile.
    server.inspections.unshift(inspection({ id, hiveId: 'h1', date: e.body.date as string, notes: 'Notiz A vom Server' }));
    await dropCommand(e.id);
    await type(field(app.container, 'Notizen'), 'Notiz B');
    await submit(app.container, 'Speichern');
    await until(() => status(app.container).includes('Die Durchsicht wurde inzwischen übertragen.'));
    await until(() => field<HTMLTextAreaElement>(app.container, 'Notizen')?.value === 'Notiz A vom Server');
    expect(server.calls()).toContain(`GET /api/inspections/${id}`);
    expect(writes(server)).toEqual([]);
    expect(app.path()).toBe(`/inspections/${id}/edit`);
  });
});

describe('"Neu erfassen" in /queue', () => {
  it('opens the form filled in with a refused new inspection; saving sends a POST with a new ID and drops the old entry', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    const e = await waiting({ temperature: 12, weatherConditions: 'sonnig' }, { state: 'conflict', status: 409 });
    const app = await renderApp({ path: '/queue' });
    await until(() => !!queryButton(app.container, 'Neu erfassen'));
    await click(button(app.container, 'Neu erfassen'));
    await until(() => app.path() === '/hives/h1/inspections/create');
    await until(() => field<HTMLTextAreaElement>(app.container, 'Notizen')?.value === 'Notiz A');
    expect(app.text()).toContain('Vorbelegt mit der Durchsicht, die nicht angenommen wurde.');
    expect(field<HTMLInputElement>(app.container, 'Datum').value).toBe('2026-11-03');
    expect(field<HTMLInputElement>(app.container, 'Uhrzeit').value).toBe('09:30');
    expect(section(app.container, 'Aktionen')?.textContent).toContain('Rähmchen geprüft');
    await submit(app.container, 'Speichern');
    await until(async () => (await listCommands()).length === 0);
    expect(writes(server)).toEqual(['POST /api/inspections']);
    const body = server.lastBody('POST', '/api/inspections');
    expect(body.id).not.toBe(e.body.id);
    expect(body).toMatchObject({ hiveId: 'h1', notes: 'Notiz A', date: '2026-11-03T08:30:00.000Z', temperature: 12, weatherConditions: 'sonnig' });
    expect(body.observations).toMatchObject({ strength: 7, queenSeen: true });
    expect(body.actions).toEqual([FEEDING, NOTE_ACTION]);
    await until(() => app.path() === `/inspections/${body.id as string}`);
  });

  it('after a 412 the way back to the form shows no prefill and saving discards nothing', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    const refused = await waiting({}, { state: 'conflict', status: 409 });
    const app = await renderApp({ path: '/queue' });
    const entry = () => [...app.container.querySelectorAll('li')].find((li) => li.textContent?.includes('Neu erfassen'));
    await until(() => !!entry());
    await click(button(entry()!, 'Neu erfassen'));
    await until(() => field<HTMLTextAreaElement>(app.container, 'Notizen')?.value === 'Notiz A');
    await app.go(-1);
    // A run got 412: the session of the module is another person's (as run() sets it).
    server.me = { ...OTHER };
    setQueueState({ paused: true, wrongAccount: true });
    // Forward again in the same tab: location.state.from is still there.
    await app.go(1);
    await until(() => app.path() === '/hives/h1/inspections/create' && !!app.container.querySelector('textarea'));
    expect(field<HTMLTextAreaElement>(app.container, 'Notizen').value).toBe('');
    expect(app.text()).not.toContain('Vorbelegt');
    expect(app.text()).not.toContain('Rähmchen geprüft');
    await type(field(app.container, 'Notizen'), 'Notiz B');
    await submit(app.container, 'Speichern');
    await until(() => app.path() !== '/hives/h1/inspections/create');
    expect((await listCommands()).map((x) => x.id)).toContain(refused.id);
  });

  it('keeps the refused entry when the store became another account\'s while the form was filled in', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    const e = await waiting({}, { state: 'conflict', status: 409 });
    const app = await renderApp({ path: '/queue' });
    await until(() => !!queryButton(app.container, 'Neu erfassen'));
    await click(button(app.container, 'Neu erfassen'));
    await until(() => field<HTMLTextAreaElement>(app.container, 'Notizen')?.value === 'Notiz A');
    // Another tab bound another account to the store meanwhile.
    await putMeta({ ...(await getMeta())!, account: OTHER.account! });
    await submit(app.container, 'Speichern');
    await until(() => app.path() !== '/hives/h1/inspections/create');
    expect(writes(server)).toEqual(['POST /api/inspections']);
    expect((await listCommands()).map((x) => x.id)).toContain(e.id);
  });

  it('an empty form when the entry is gone; other kinds go to the hive as before', async () => {
    await stored();
    seed(new FakeServer().install());
    const quick = await enqueue({ ...createQuickCheckCommand({ hiveId: 'h1', apiaryId: 'a1', date: NOW.toISOString(), tags: [] }), kind: 'quickCheck.create' }, LABEL, 'h1');
    await patchCommand({ ...quick, state: 'conflict', status: 403 });
    const app = await renderApp({ path: '/queue' });
    await until(() => !!queryButton(app.container, 'Neu erfassen'));
    await click(button(app.container, 'Neu erfassen'));
    await until(() => app.path() === '/hives/h1');

    const e = await waiting({}, { state: 'conflict', status: 409 });
    await app.go('/queue');
    const entries = () => [...app.container.querySelectorAll('main ul > li, ul[aria-label] > li')].filter((li) => li.textContent?.includes('Neu erfassen'));
    await until(() => entries().length === 2);
    await dropCommand(e.id);
    const again = entries().find((li) => !li.textContent?.includes('Schnellkontrolle'));
    await click(button(again!, 'Neu erfassen'));
    await until(() => app.path() === '/hives/h1/inspections/create');
    await until(() => !!app.container.querySelector('textarea'));
    expect(field<HTMLTextAreaElement>(app.container, 'Notizen').value).toBe('');
    expect(app.text()).not.toContain('Vorbelegt');
  });
});
