import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from './lib/api';
import {
  enqueue,
  ForeignQueueError,
  getMeta,
  getSnapshot,
  listCommands,
  putMeta,
  putSnapshot,
  queueDelete,
  queueState,
  refreshQueue,
  replaceCreate,
  replaceOrAdd,
  setQueueState,
  snapshotKeys,
  undoDelete,
} from './lib/queue';
import { bindAccount } from './lib/offline';
import { batchCreateCommand, createInspectionCommand, deleteInspectionCommand, updateInspectionCommand } from './lib/save';
import { accountUnbound, discard, sendAgain, sendOver, startSync, syncNow } from './lib/sync';
import { apiary, FakeServer, hive, inspection, ME } from './test/fake-server';
import { bindTab, button, click, flush, renderApp } from './test/helpers';
import { patchCommand, seedCommand } from './test/queue-store';
import { setOnline } from './test/setup';
import type { Language } from './i18n';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Tuesday 3 November 2026, 10:00 local. */
const NOW = new Date('2026-11-03T09:00:00.000Z');
const BASE = '2026-11-01T12:00:00.000Z';
const OTHER = 'Zq8wE4rT6yU2iO0pA1sDfG';
const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' };

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
  delete (navigator as { locks?: unknown }).locks;
});

async function until(check: () => boolean | Promise<boolean>, rounds = 80) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

/** The ways the entries stop being this tab's (ownEntries). */
const FOREIGN: [string, () => Promise<void>][] = [
  ['a 412 said the session is of another account', async () => setQueueState({ paused: true, wrongAccount: true })],
  ['the bind failed (accountUnbound)', async () => accountUnbound()],
  ['another tab bound another account (meta)', async () => putMeta({ ...(await getMeta())!, account: OTHER })],
];

const edit = (notes: string) => ({ ...updateInspectionCommand('i1', { notes }, BASE), kind: 'inspection.update' as const });
const BATCH = 'b9b9b9b9-0000-4000-8000-000000000009';

/** Entries of every kind a foreign tab must not touch: an edit, a delete, a refused new one, a batch with its base. */
async function entries() {
  const changed = await seedCommand(edit('Meine Notiz'), LABEL, 'h1', { group: 'edit:i1' });
  const deleting = await seedCommand({ ...deleteInspectionCommand('i2', { revertFrames: false, ifUpdatedAt: BASE }), kind: 'inspection.delete' }, LABEL, 'h1', {
    group: 'edit:i2',
  });
  const created = await seedCommand({ ...createInspectionCommand({ hiveId: 'h1', date: NOW.toISOString(), notes: 'Neu' }), kind: 'inspection.create' }, LABEL, 'h1');
  await patchCommand({ ...created, state: 'conflict', status: 403 });
  const batch = await seedCommand({ ...batchCreateCommand({ id: BATCH, name: 'Herbst', apiaryId: 'a1', hiveIds: ['h1'] }), kind: 'batch.create' }, LABEL, '', {
    group: `batch:${BATCH}`,
    base: { key: `batch:${BATCH}`, at: NOW.toISOString(), data: { id: BATCH } },
  });
  return { changed, deleting, created, batch };
}

/** Everything of the queue on the device. */
const store = async () => ({ commands: await listCommands(), keys: await snapshotKeys(), base: await getSnapshot(`batch:${BATCH}`) });

describe('another person\'s entries', () => {
  it.each(FOREIGN)('%s: no function of the queue changes or sends them', async (_name, foreign) => {
    await bindTab(ME);
    const sent: string[] = [];
    const stop = startSync({ send: async (e) => void sent.push(e.id) });
    const { changed, deleting, created, batch } = await entries();
    await foreign();
    const before = await store();

    expect(await replaceOrAdd(edit('Andere Notiz'), LABEL, 'h1', { group: 'edit:i1' })).toBe('foreign');
    expect(await replaceOrAdd({ ...updateInspectionCommand('i3', { notes: 'x' }, BASE), kind: 'inspection.update' }, LABEL, 'h1')).toBe('foreign');
    expect(await replaceCreate(created.body.id as string, { notes: 'Anders' }, LABEL)).toBe('foreign');
    expect(await queueDelete('i1', { updatedAt: BASE, revertFrames: false, label: LABEL, hiveId: 'h1' })).toBe('foreign');
    expect(await undoDelete('i2')).toBe('foreign');
    await expect(enqueue({ ...createInspectionCommand({ hiveId: 'h1', date: NOW.toISOString() }), kind: 'inspection.create' }, LABEL, 'h1')).rejects.toBeInstanceOf(
      ForeignQueueError,
    );
    await sendAgain(created.id);
    await sendOver(changed.id, NOW.toISOString());
    await sendOver(deleting.id, NOW.toISOString());
    await discard(changed.id);
    await discard(batch.id);
    await syncNow({ force: true });

    expect(await store()).toEqual(before);
    expect(sent).toEqual([]);
    expect(queueState().own).toBe(false);
    stop();
  });

  it('the same functions work as before on this tab\'s entries', async () => {
    await bindTab(ME);
    const { changed, deleting, batch } = await entries();
    expect(queueState().own).toBe(true);
    expect(await replaceOrAdd(edit('Andere Notiz'), LABEL, 'h1', { group: 'edit:i1' })).toBe('replaced');
    expect(await undoDelete('i2')).toBe('undone');
    await discard(batch.id);
    const left = await listCommands();
    expect(left.map((e) => e.id)).not.toContain(deleting.id);
    expect(left.find((e) => e.id === changed.id)?.body.notes).toBe('Andere Notiz');
    expect(await getSnapshot(`batch:${BATCH}`)).toBeUndefined();
  });

  it('a tab started without network works for the account in meta, but sends nothing before it is bound', async () => {
    await bindAccount(ME);
    const sent: string[] = [];
    const stop = startSync({ send: async (e) => void sent.push(e.id) });
    const e = await enqueue({ ...createInspectionCommand({ hiveId: 'h1', date: NOW.toISOString() }), kind: 'inspection.create' }, LABEL, 'h1');
    expect(queueState().own).toBe(true);
    await syncNow({ force: true });
    expect(sent).toEqual([]);
    expect((await listCommands()).map((x) => x.id)).toEqual([e.id]);
    stop();
  });
});

describe('the pages with another person\'s waiting delete', () => {
  const I1 = inspection({ id: 'i1', date: '2026-11-01T10:00:00.000Z', notes: 'Ruhig, viel Pollen', updatedAt: BASE });

  async function page(foreign: boolean) {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    server.inspections = [structuredClone(I1)];
    const app = await renderApp({ path: '/hives/h1' });
    await seedCommand({ ...deleteInspectionCommand('i1', { revertFrames: false, ifUpdatedAt: BASE }), kind: 'inspection.delete' }, LABEL, 'h1', {
      group: 'edit:i1',
    });
    // Another tab bound another account; this one did not notice yet (no 412).
    if (foreign) await putMeta({ ...(await getMeta())!, account: OTHER });
    await refreshQueue();
    await app.go('/inspections/i1');
    await until(() => app.text().includes('Ruhig, viel Pollen'));
    return app;
  }

  it('mark nothing and lock no form', async () => {
    const app = await page(true);
    expect(app.text()).not.toContain('wird gelöscht');
    await app.go('/inspections/i1/edit');
    await until(() => !!app.container.querySelector('textarea'));
    expect(app.text()).not.toContain('Diese Durchsicht wird gelöscht, sobald Netz da ist.');
  });

  it('of this tab mark the inspection and lock the form as before', async () => {
    const app = await page(false);
    await until(() => app.text().includes('wird gelöscht'));
    await app.go('/inspections/i1/edit');
    await until(() => app.text().includes('Diese Durchsicht wird gelöscht, sobald Netz da ist.'));
    expect(app.container.querySelector('textarea')).toBeNull();
  });
});

describe('saving in the round while the entries are another person\'s', () => {
  const ROUND = {
    apiary: { id: 'a1', name: 'Garten am Bach' },
    hives: [{ id: 'h1', name: 'Volk 1', status: 'ok', alerts: [], last: null, lastFeeding: null, lastTreatment: null, openInspectionId: null, doneInspectionId: null }],
  };

  it.each<[Language, string]>([
    ['de', 'Die Einträge auf diesem Gerät gehören zu einem anderen Zugang. Deine Änderung wurde nicht gespeichert. Mehr dazu in der Warteschlange.'],
    ['en', 'The entries on this device belong to another account. Your change was not saved. More in the queue.'],
  ])('says so (%s) and changes nothing', async (language, text) => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    server.rounds = { a1: ROUND } as never;
    const app = await renderApp({ path: '/apiaries/a1/round', language });
    const other = await seedCommand({ ...createInspectionCommand({ hiveId: 'h9', date: NOW.toISOString() }), kind: 'inspection.create' }, LABEL, 'h9');
    await putMeta({ ...(await getMeta())!, account: OTHER });
    const before = await store();
    setOnline(false);
    await click(button(app.container, language === 'de' ? 'Speichern und weiter' : 'Save and continue'));
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe(text);
    expect(await store()).toEqual(before);
    expect(before.commands.map((e) => e.id)).toEqual([other.id]);
  });

  it('a tab started without network saves into the queue of the account in meta', async () => {
    await bindAccount(ME);
    await putSnapshot({ key: 'apiaries', at: NOW.toISOString(), data: [{ id: 'a1', name: 'Garten am Bach', role: 'OWNER' }] });
    await putSnapshot({ key: 'round:a1', at: NOW.toISOString(), data: ROUND });
    const server = new FakeServer().install();
    server.fail['*'] = 0;
    setOnline(false);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    await until(() => app.text().includes('Volk 1 von 1'));
    await click(button(app.container, 'Speichern und weiter'));
    await until(() => app.text().includes('1 wartet auf Übertragung'));
    expect(app.text()).toContain('Runde fertig');
    expect((await listCommands()).map((e) => e.kind)).toEqual(['inspection.create']);
    expect(server.sent).toEqual([]);
  });
});

describe('the lock', () => {
  /** Exclusive locks of one origin as navigator.locks gives them: not reentrant. */
  function fakeLocks() {
    let tail = Promise.resolve();
    let held = false;
    return {
      async request(name: string, opts: LockOptions, fn: (lock: Lock | null) => Promise<unknown>) {
        if (opts.ifAvailable && held) return fn(null);
        const before = tail;
        let release = () => {};
        tail = new Promise<void>((r) => (release = r));
        await before;
        held = true;
        try {
          return await fn({ name, mode: 'exclusive' } as Lock);
        } finally {
          held = false;
          release();
        }
      },
    };
  }

  it('a write waiting while a reconnecting tab finds another person\'s entries changes none of them', async () => {
    Object.defineProperty(navigator, 'locks', { configurable: true, value: fakeLocks() });
    // Started without network: /api/me never answered, the tab works for the account in meta.
    await bindAccount(ME);
    const theirs = await enqueue({ ...createInspectionCommand({ hiveId: 'h1', date: NOW.toISOString() }), kind: 'inspection.create' }, LABEL, 'h1');
    const before = await store();
    // The network is back and another person signed in: both wait for the bind's lock.
    const binding = bindAccount({ ...ME, account: OTHER });
    const dropped = discard(theirs.id);
    const added = enqueue({ ...createInspectionCommand({ hiveId: 'h2', date: NOW.toISOString() }), kind: 'inspection.create' }, LABEL, 'h2').catch((err: unknown) => err);
    expect(await binding).toEqual({ state: 'foreign', count: 1 });
    await dropped;
    expect(await added).toBeInstanceOf(ForeignQueueError);
    expect(await store()).toEqual(before);
    expect(queueState().own).toBe(false);
  });

  it('"Jetzt senden" frees it before the run takes it: the entry goes', async () => {
    Object.defineProperty(navigator, 'locks', { configurable: true, value: fakeLocks() });
    await bindTab(ME);
    const sent: string[] = [];
    const answers: Record<string, number> = {};
    const stop = startSync({
      send: async (e) => {
        sent.push(e.id);
        if (answers[e.id]) throw new ApiError(answers[e.id]!);
      },
    });
    const e = await enqueue({ ...createInspectionCommand({ hiveId: 'h1', date: NOW.toISOString() }), kind: 'inspection.create' }, LABEL, 'h1');
    answers[e.id] = 403;
    await syncNow({ force: true });
    expect((await listCommands())[0]?.state).toBe('conflict');
    delete answers[e.id];
    let done = false;
    const again = sendAgain(e.id).then(() => (done = true));
    await until(() => done);
    await again;
    expect(sent).toEqual([e.id, e.id]);
    expect(await listCommands()).toEqual([]);
    stop();
  });
});
