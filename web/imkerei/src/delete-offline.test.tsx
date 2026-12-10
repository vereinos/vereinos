import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { inspKey, type StoredInspection } from './lib/insp-local';
import { saveApiaries, saveFeedTypes, saveHives, saveInspections } from './lib/offline';
import {
  enqueue,
  getMeta,
  getSnapshot,
  listCommands,
  putMeta,
  type QueueEntry,
  queueDelete,
  refreshQueue,
  setQueueState,
  SYNC_LOCK,
  undoDelete,
} from './lib/queue';
import { patchCommand } from './test/queue-store';
import { createInspectionCommand, deleteInspectionCommand, queryOf, updateInspectionCommand } from './lib/save';
import { action, apiary, FakeServer, hive, inspection, ME } from './test/fake-server';
import { bindTab, button, click, flush, queryButton, renderApp } from './test/helpers';
import { accountUnbound } from './lib/sync';
import { setOnline } from './test/setup';
import type { ApiaryRole, Inspection, Me } from './types';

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

const OTHER: Me = { name: 'Bernd Helfer', rights: ME.rights, coreUrl: 'https://verein.example/', account: 'Zq8wE4rT6yU2iO0pA1sDfG' };

/** The ways the waiting entries stop being this tab's (ownEntries). */
const FOREIGN: [string, () => Promise<void>][] = [
  ['a 412 said the session is of another account', async () => setQueueState({ paused: true, wrongAccount: true })],
  ['the bind failed (accountUnbound)', async () => accountUnbound()],
  ['the store holds another account than the tab bound', async () => putMeta({ ...(await getMeta())!, account: OTHER.account! })],
];

const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' };
const BASE = '2026-11-01T12:00:00.000Z';
const NEWER = '2026-11-02T08:00:00.000Z';
const I1 = inspection({ id: 'i1', date: '2026-11-01T10:00:00.000Z', notes: 'Ruhig, viel Pollen', updatedAt: BASE });
const TREATMENT = action({
  id: 'x9',
  type: 'TREATMENT',
  inspectionId: 'i2',
  date: '2026-10-31T10:00:00.000Z',
  details: { type: 'TREATMENT', product: 'Oxalsäure', quantity: 50, unit: 'ml' },
});
const I2 = inspection({ id: 'i2', date: '2026-10-31T10:00:00.000Z', notes: 'Behandelt', actions: [TREATMENT], updatedAt: BASE });

/** The device as after loading the apiaries an hour ago. */
async function stored({ role = 'OWNER', list = [I1] }: { role?: ApiaryRole; list?: Inspection[] } = {}) {
  await bindTab(ME, BEFORE);
  await saveApiaries({ apiaries: [apiary({ role })], pendingMemberships: 0 }, BEFORE);
  await saveHives('a1', [hive()], BEFORE);
  await saveInspections('a1', list, BEFORE);
  await saveFeedTypes('a1', [], BEFORE);
}

function seed(server: FakeServer, over: Partial<Inspection> = {}) {
  server.apiaries = [apiary()];
  server.hives = [hive()];
  server.inspections = [{ ...structuredClone(I1), ...over }, structuredClone(I2)];
  return server;
}

function offline(server = new FakeServer().install()) {
  seed(server);
  server.fail['*'] = 0;
  setOnline(false);
  return server;
}

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function section(root: ParentNode, heading: string): HTMLElement | undefined {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  return h?.closest('section') ?? undefined;
}

function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? document.getElementById(id)?.textContent : undefined;
}

const status = (root: ParentNode) => [...root.querySelectorAll('[role="status"]')].map((e) => e.textContent ?? '').join(' ');
const chip = () => document.querySelector('[aria-live="polite"] a[href="/queue"]')?.textContent ?? '';
const writes = (server: FakeServer) => server.calls().filter((c) => !c.startsWith('GET'));
const headerButton = (root: ParentNode, name: string) => [...root.querySelectorAll('header button')].find((b) => b.textContent === name)!;

const edit = (notes: string, base = BASE) => ({ ...updateInspectionCommand('i1', { notes }, base), kind: 'inspection.update' as const });
const kept = async () => (await getSnapshot<StoredInspection[]>(inspKey('a1')))?.data.map((i) => i.id);

/** A new inspection made without network, as the form puts it into the queue. */
async function waitingCreate(state: Partial<QueueEntry> = {}): Promise<QueueEntry> {
  const cmd = createInspectionCommand({ hiveId: 'h1', date: '2026-11-03T08:30:00.000Z', isAllDay: false, status: 'COMPLETED', notes: 'Neu' });
  const e = await enqueue({ ...cmd, kind: 'inspection.create' }, LABEL, 'h1');
  if (Object.keys(state).length === 0) return e;
  await patchCommand({ ...e, ...state });
  return { ...e, ...state };
}

describe('queueDelete', () => {
  const del = (over: { updatedAt?: string; revertFrames?: boolean; id?: string } = {}) =>
    queueDelete(over.id ?? 'i1', { updatedAt: over.updatedAt ?? BASE, revertFrames: over.revertFrames ?? false, label: LABEL, hiveId: 'h1' });

  it("'discarded': a new one that waits goes with the updates of the round on it, nothing is sent", async () => {
    await bindTab(ME);
    const server = new FakeServer().install();
    const create = await waitingCreate();
    const id = create.body.id as string;
    // The round completes it later: an update without ifUpdatedAt.
    await enqueue({ ...updateInspectionCommand(id, { notes: 'Runde' }), kind: 'inspection.update' }, LABEL, 'h1');
    const other = await enqueue(edit('anders'), LABEL, 'h1', { group: 'edit:i1' });
    expect(await queueDelete(id, { revertFrames: false, label: LABEL, hiveId: 'h1' })).toBe('discarded');
    expect((await listCommands()).map((e) => e.id)).toEqual([other.id]);
    expect(server.calls()).toEqual([]);
  });

  it("'queued': a waiting edit goes, the delete takes its base as ifUpdatedAt, in the group edit:<id>", async () => {
    await bindTab(ME);
    await enqueue(edit('eins'), LABEL, 'h1', { group: 'edit:i1' });
    expect(await del({ updatedAt: NEWER, revertFrames: true })).toBe('queued');
    const list = await listCommands();
    expect(list).toHaveLength(1);
    const [e] = list;
    expect(e).toMatchObject({ kind: 'inspection.delete', method: 'DELETE', group: 'edit:i1', hiveId: 'h1', label: LABEL, state: 'waiting' });
    expect(e!.path.startsWith('/api/inspections/i1?')).toBe(true);
    const q = queryOf(e!.path);
    expect(q.get('ifUpdatedAt')).toBe(BASE);
    expect(q.get('revertFrames')).toBe('true');
    expect(q.get('commandId')).toBe(e!.id);
    expect(e!.body).toEqual({});
  });

  it("'queued' without an edit takes updatedAt; a second one adds nothing", async () => {
    await bindTab(ME);
    expect(await del({ updatedAt: NEWER })).toBe('queued');
    expect(await del({ updatedAt: BASE })).toBe('queued');
    const list = await listCommands();
    expect(list).toHaveLength(1);
    expect(queryOf(list[0]!.path).get('ifUpdatedAt')).toBe(NEWER);
    expect(queryOf(list[0]!.path).get('revertFrames')).toBe('false');
  });

  const blocked: [string, () => Promise<unknown>, () => Promise<string | undefined>][] = [
    ['a refused new one', () => waitingCreate({ state: 'conflict', status: 400 }), async () => undefined],
    ['a new one being sent', () => waitingCreate({ state: 'sending' }), async () => undefined],
    // Sent before, the answer was lost: it may exist on the module, dropping it would not delete it.
    ['a new one sent before without an answer', () => waitingCreate({ attempts: 1, status: 0, nextTryAt: NOW.getTime() + 60_000 }), async () => undefined],
    [
      'a refused edit',
      async () => patchCommand({ ...(await enqueue(edit('x'), LABEL, 'h1', { group: 'edit:i1' })), state: 'conflict', status: 409 }),
      async () => 'i1',
    ],
    ['an edit being sent', async () => patchCommand({ ...(await enqueue(edit('x'), LABEL, 'h1', { group: 'edit:i1' })), state: 'sending' }), async () => 'i1'],
    [
      'a refused delete',
      async () =>
        patchCommand({
          ...(await enqueue({ ...deleteInspectionCommand('i1', { revertFrames: false, ifUpdatedAt: BASE }), kind: 'inspection.delete' }, LABEL, 'h1', { group: 'edit:i1' })),
          state: 'conflict',
          status: 409,
        }),
      async () => 'i1',
    ],
  ];

  it.each(blocked)("'blocked' with %s: nothing changes", async (_name, setup) => {
    await bindTab(ME);
    await setup();
    const before = await listCommands();
    const id = before[0]!.kind === 'inspection.create' ? (before[0]!.body.id as string) : 'i1';
    expect(await queueDelete(id, { updatedAt: BASE, revertFrames: false, label: LABEL, hiveId: 'h1' })).toBe('blocked');
    expect(await listCommands()).toEqual(before);
  });

  it.each(FOREIGN)("%s: 'foreign', another person's edit, delete and new one stay as they are", async (_name, foreign) => {
    await bindTab(ME);
    const create = await waitingCreate();
    await enqueue(edit('von Anna'), LABEL, 'h1', { group: 'edit:i1' });
    await enqueue(
      { ...deleteInspectionCommand('i3', { revertFrames: false, ifUpdatedAt: BASE }), kind: 'inspection.delete' },
      LABEL,
      'h1',
      { group: 'edit:i3' },
    );
    await foreign();
    const before = await listCommands();
    expect(await del()).toBe('foreign');
    expect(await del({ id: create.body.id as string })).toBe('foreign');
    expect(await del({ id: 'i3' })).toBe('foreign');
    expect(await undoDelete('i3')).toBe('foreign');
    expect(await listCommands()).toEqual(before);
  });

  it("undoDelete: 'undone' takes the waiting delete back, 'gone' when none waits", async () => {
    await bindTab(ME);
    expect(await del()).toBe('queued');
    expect(await undoDelete('i1')).toBe('undone');
    expect(await listCommands()).toEqual([]);
    expect(await undoDelete('i1')).toBe('gone');
  });

  it("'blocked' without a base", async () => {
    await bindTab(ME);
    expect(await queueDelete('i1', { revertFrames: false, label: LABEL, hiveId: 'h1' })).toBe('blocked');
    expect(await listCommands()).toEqual([]);
  });

  it('runs under the lock of the sync', async () => {
    await bindTab(ME);
    await enqueue(edit('eins'), LABEL, 'h1', { group: 'edit:i1' });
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
      const deleting = del().then((r) => (outcome = r));
      for (let i = 0; i < 5; i++) await flush();
      expect(names).toEqual([SYNC_LOCK]);
      expect(outcome).toBeUndefined();
      expect((await listCommands()).map((e) => e.kind)).toEqual(['inspection.update']);
      release();
      await deleting;
      expect(outcome).toBe('queued');
      expect((await listCommands()).map((e) => e.kind)).toEqual(['inspection.delete']);
    } finally {
      delete (navigator as { locks?: unknown }).locks;
    }
  });
});

describe('deleting without network', () => {
  it('puts one inspection.delete into the queue, marks the inspection and "Nicht löschen" takes it back', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => app.text().includes('Ruhig, viel Pollen'));
    await click(headerButton(app.container, 'Löschen'));
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    expect(dialog().textContent).not.toContain('verworfen');
    await click(button(dialog(), 'Löschen'));
    await until(async () => (await listCommands()).length === 1);
    const [e] = await listCommands();
    expect(e).toMatchObject({ kind: 'inspection.delete', group: 'edit:i1', label: LABEL });
    expect(queryOf(e!.path).get('ifUpdatedAt')).toBe(BASE);
    await until(() => status(app.container).includes('Wird gelöscht, sobald Netz da ist.'));
    expect(app.path()).toBe('/inspections/i1');
    expect(app.text()).toContain('wird gelöscht');
    expect(headerButton(app.container, 'Löschen')).toHaveProperty('disabled', true);
    expect(headerButton(app.container, 'Bearbeiten')).toHaveProperty('disabled', true);
    await until(() => chip().includes('1 wartet'));

    await app.go('/hives/h1');
    await until(() => !!section(app.container, 'Letzte Durchsichten'));
    expect(section(app.container, 'Letzte Durchsichten')!.textContent).toContain('wird gelöscht');

    await app.go('/inspections/i1');
    await until(() => !!queryButton(app.container, 'Nicht löschen'));
    await click(button(app.container, 'Nicht löschen'));
    await until(async () => (await listCommands()).length === 0);
    await until(() => status(app.container).includes('Die Durchsicht wird nicht gelöscht.'));
    await until(() => headerButton(app.container, 'Löschen')?.hasAttribute('disabled') === false);
    expect(app.text()).not.toContain('wird gelöscht');
    expect(writes(server)).toEqual([]);
  });

  it('the edit form is locked while the delete waits', async () => {
    await stored();
    offline();
    await enqueue({ ...deleteInspectionCommand('i1', { revertFrames: false, ifUpdatedAt: BASE }), kind: 'inspection.delete' }, LABEL, 'h1', { group: 'edit:i1' });
    await refreshQueue();
    const app = await renderApp({ path: '/inspections/i1/edit' });
    await until(() => app.text().includes('Diese Durchsicht wird gelöscht, sobald Netz da ist.'));
    expect(app.container.querySelector('textarea')).toBeNull();
  });

  it('the dialog names a waiting edit, which goes with the delete', async () => {
    await stored();
    offline();
    await enqueue(edit('Meine Notiz'), LABEL, 'h1', { group: 'edit:i1' });
    await refreshQueue();
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => app.text().includes('Meine Notiz'));
    await click(headerButton(app.container, 'Löschen'));
    expect(dialog().textContent).toContain('Deine noch nicht übertragene Änderung an dieser Durchsicht wird dabei verworfen.');
    await click(button(dialog(), 'Löschen'));
    await until(async () => (await listCommands())[0]?.kind === 'inspection.delete');
    expect(await listCommands()).toHaveLength(1);
  });

  it('one with a treatment cannot be deleted and says why', async () => {
    await stored({ list: [I1, I2] });
    offline();
    const app = await renderApp({ path: '/inspections/i2' });
    await until(() => app.text().includes('Behandelt'));
    const del = headerButton(app.container, 'Löschen');
    expect(del).toHaveProperty('disabled', true);
    expect(reason(del)).toContain('Durchsichten mit Behandlung lassen sich nur mit Netz löschen');
  });

  it('a new one that waits is discarded without a request', async () => {
    await stored();
    const server = offline();
    const e = await waitingCreate();
    await refreshQueue();
    const app = await renderApp({ path: `/inspections/${e.body.id as string}` });
    await until(() => app.text().includes('Noch nicht übertragen'));
    await click(headerButton(app.container, 'Löschen'));
    await click(button(dialog(), 'Löschen'));
    await until(() => app.path() === '/hives/h1');
    await until(() => status(app.container).includes('Durchsicht verworfen – sie war noch nicht übertragen.'));
    expect(await listCommands()).toEqual([]);
    expect(writes(server)).toEqual([]);
  });

  it('with network the delete goes: the inspection is gone on the server and the device, the chip is empty', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => app.text().includes('Ruhig, viel Pollen'));
    await click(headerButton(app.container, 'Löschen'));
    await click(button(dialog(), 'Löschen'));
    await until(async () => (await listCommands()).length === 1);
    expect(writes(server)).toEqual([]);

    server.fail = {};
    setOnline(true);
    await until(async () => (await listCommands()).length === 0);
    expect(server.inspections.map((i) => i.id)).toEqual(['i2']);
    expect(writes(server)).toHaveLength(1);
    expect(await kept()).toEqual([]);
    // The page lets go of the deleted inspection.
    await until(() => app.path() === '/hives/h1');
    await until(() => chip() === '');
  });
});

describe('deleting with network', () => {
  it('sends ifUpdatedAt and the id of the command; a lost answer waits and its repeat is 200', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    server.lose['DELETE /api/inspections/i1'] = 1;
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => !!queryButton(app.container, 'Löschen'));
    await click(headerButton(app.container, 'Löschen'));
    await click(button(dialog(), 'Löschen'));
    await until(() => writes(server).length >= 2);
    await until(async () => (await listCommands()).length === 0);
    const [first, again] = writes(server);
    expect(again).toBe(first);
    expect(first).toContain(`ifUpdatedAt=${encodeURIComponent(BASE)}`);
    expect(server.inspections.map((i) => i.id)).toEqual(['i2']);
    await until(() => app.path() === '/hives/h1');
  });

  it('while an edit waits it goes through the queue, after the edit is dropped', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    // An edit that waits for its next try.
    const e = await enqueue(edit('wartet'), LABEL, 'h1', { group: 'edit:i1' });
    await patchCommand({ ...e, attempts: 1, nextTryAt: NOW.getTime() + 10 * 60_000 });
    await refreshQueue();
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => !!queryButton(app.container, 'Löschen'));
    await click(headerButton(app.container, 'Löschen'));
    await click(button(dialog(), 'Löschen'));
    await until(async () => (await listCommands()).length === 0);
    expect(writes(server).filter((c) => c.startsWith('PATCH'))).toEqual([]);
    expect(writes(server)[0]).toContain(`ifUpdatedAt=${encodeURIComponent(BASE)}`);
    expect(server.inspections.map((i) => i.id)).toEqual(['i2']);
  });
});

describe('entries of another account', () => {
  it('without network the delete changes nothing of them and says why', async () => {
    await stored();
    const server = offline();
    await enqueue(edit('von Anna'), LABEL, 'h1', { group: 'edit:i1' });
    await putMeta({ ...(await getMeta())!, account: OTHER.account! });
    await refreshQueue();
    const before = await listCommands();
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => !!queryButton(app.container, 'Löschen'));
    await click(headerButton(app.container, 'Löschen'));
    await click(button(dialog(), 'Löschen'));
    await until(() => status(app.container).includes('Die Durchsicht wurde nicht gelöscht.'));
    expect(status(app.container)).toContain('gehören zu einem anderen Zugang');
    expect(await listCommands()).toEqual(before);
    expect(writes(server)).toEqual([]);
    expect(app.path()).toBe('/inspections/i1');
  });

  it("with network another person's waiting edit neither holds back nor goes: the delete is sent directly", async () => {
    await stored();
    const server = seed(new FakeServer().install());
    const e = await enqueue(edit('von Anna'), LABEL, 'h1', { group: 'edit:i1' });
    await patchCommand({ ...e, attempts: 1, nextTryAt: NOW.getTime() + 10 * 60_000 });
    await refreshQueue();
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => !!queryButton(app.container, 'Löschen'));
    // With network /api/me shows the screen for entries of another account
    // first; a 412 of a run makes them another person's while the page is open.
    setQueueState({ paused: true, wrongAccount: true });
    const before = await listCommands();
    await click(headerButton(app.container, 'Löschen'));
    await click(button(dialog(), 'Löschen'));
    await until(() => app.path() === '/hives/h1');
    expect(server.inspections.map((i) => i.id)).toEqual(['i2']);
    expect(writes(server)).toHaveLength(1);
    expect(writes(server)[0]).toMatch(/^DELETE \/api\/inspections\/i1\?/);
    expect(await listCommands()).toEqual(before);
  });

  it('"Nicht löschen" leaves another person\'s waiting delete and says so', async () => {
    await stored();
    const server = offline();
    await enqueue({ ...deleteInspectionCommand('i1', { revertFrames: false, ifUpdatedAt: BASE }), kind: 'inspection.delete' }, LABEL, 'h1', {
      group: 'edit:i1',
    });
    await putMeta({ ...(await getMeta())!, account: OTHER.account! });
    await refreshQueue();
    const before = await listCommands();
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => !!queryButton(app.container, 'Nicht löschen'));
    await click(button(app.container, 'Nicht löschen'));
    await until(() => status(app.container).includes('Die Warteschlange bleibt, wie sie ist.'));
    expect(await listCommands()).toEqual(before);
    expect(writes(server)).toEqual([]);
  });
});

describe('a new one sent before without an answer', () => {
  it('cannot be deleted and points to the queue', async () => {
    await stored();
    const server = offline();
    const e = await waitingCreate({ attempts: 1, status: 0, nextTryAt: NOW.getTime() + 60_000 });
    await refreshQueue();
    const app = await renderApp({ path: `/inspections/${e.body.id as string}` });
    await until(() => app.text().includes('Noch nicht übertragen'));
    const del = headerButton(app.container, 'Löschen');
    expect(del).toHaveProperty('disabled', true);
    expect(reason(del)).toContain('Diese Durchsicht wurde schon gesendet, die Antwort steht noch aus.');
    expect(app.container.querySelector(`#${CSS.escape(del.getAttribute('aria-describedby')!)} a[href="/queue"]`)).not.toBeNull();
    expect(await listCommands()).toHaveLength(1);
    expect(writes(server)).toEqual([]);
  });
});

describe('a refused delete in /queue', () => {
  /** A delete on the base BASE, while the module has the inspection changed (NEWER). */
  async function refused(server: FakeServer, over: Partial<Inspection> = {}) {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveInspections('a1', [I1], BEFORE);
    seed(server, { notes: 'Vom Tablet', updatedAt: NEWER, ...over });
    return enqueue({ ...deleteInspectionCommand('i1', { revertFrames: false, ifUpdatedAt: BASE }), kind: 'inspection.delete' }, LABEL, 'h1', {
      group: 'edit:i1',
    });
  }

  it('409 holds back a later entry of edit:<id> and offers both ways; "Server-Stand übernehmen" keeps the inspection', async () => {
    const server = new FakeServer().install();
    await refused(server);
    const later = await enqueue(edit('danach', NEWER), LABEL, 'h1', { group: 'edit:i1' });
    const app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Die Durchsicht wurde inzwischen anderswo geändert'));
    expect(app.text()).toContain('Durchsicht löschen');
    expect(queryButton(app.container, 'Trotzdem löschen')).toBeDefined();
    expect(queryButton(app.container, 'Neu erfassen')).toBeUndefined();
    const list = await listCommands();
    expect(list.map((e) => e.state)).toEqual(['conflict', 'waiting']);
    expect(list[1]!.id).toBe(later.id);
    expect(writes(server).filter((c) => c.startsWith('PATCH'))).toEqual([]);

    await click(button(app.container, 'Server-Stand übernehmen'));
    await until(async () => !(await listCommands()).some((e) => e.kind === 'inspection.delete'));
    await until(async () => (await getSnapshot<StoredInspection[]>(inspKey('a1')))?.data[0]?.notes === 'Vom Tablet');
    expect(server.inspections.map((i) => i.id)).toContain('i1');
  });

  it('"Trotzdem löschen" asks first and sends with the current updatedAt', async () => {
    const server = new FakeServer().install();
    await refused(server);
    const app = await renderApp({ path: '/queue' });
    await until(() => !!queryButton(app.container, 'Trotzdem löschen'));
    await click(button(app.container, 'Trotzdem löschen'));
    await until(() => !!document.querySelector('dialog[open]'));
    expect(dialog().textContent).toContain('Durchsicht trotzdem löschen?');
    expect(dialog().textContent).not.toContain('Vom Tablet');
    await click(button(dialog(), 'Löschen'));
    await until(async () => (await listCommands()).length === 0);
    const last = writes(server).at(-1)!;
    expect(last).toContain(`ifUpdatedAt=${encodeURIComponent(NEWER)}`);
    expect(server.inspections.map((i) => i.id)).toEqual(['i2']);
    expect(await kept()).toEqual([]);
  });

  it('"Trotzdem löschen" of one with a treatment points to its page', async () => {
    const server = new FakeServer().install();
    await refused(server, { actions: [{ ...TREATMENT, inspectionId: 'i1' }] });
    const app = await renderApp({ path: '/queue' });
    await until(() => !!queryButton(app.container, 'Trotzdem löschen'));
    await click(button(app.container, 'Trotzdem löschen'));
    await until(() => app.text().includes('Löschen geht nur über die Durchsicht-Seite.'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(button(app.container, 'Zur Durchsicht').getAttribute('href')).toBe('/inspections/i1');
    expect(await listCommands()).toHaveLength(1);
  });

  it('404 says it is gone and offers "Verwerfen"', async () => {
    const server = new FakeServer().install();
    await refused(server);
    server.inspections = server.inspections.filter((i) => i.id !== 'i1');
    const app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Die Durchsicht gibt es nicht mehr (inzwischen anderswo gelöscht)'));
    expect(queryButton(app.container, 'Trotzdem löschen')).toBeUndefined();
    expect(queryButton(app.container, 'Neu erfassen')).toBeUndefined();
    await click(button(app.container, 'Verwerfen'));
    await click(button(dialog(), 'Verwerfen'));
    await until(async () => (await listCommands()).length === 0);
  });

  it('with network the server list marks a waiting or refused delete', async () => {
    const server = new FakeServer().install();
    const e = await refused(server);
    await patchCommand({ ...e, state: 'conflict', status: 409 });
    await refreshQueue();
    const app = await renderApp({ path: '/hives/h1' });
    const list = () => section(app.container, 'Durchsichten');
    await until(() => !!list()?.querySelector('a[href="/queue"]'));
    expect(list()!.textContent).toContain('Konflikt');
  });
});
