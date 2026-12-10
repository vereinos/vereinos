// 2g-ii-e: entries of another account are no longer emptied away silently.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { goTo } from './lib/navigate';
import { focusManager } from '@tanstack/react-query';
import { bindAccount, discardForeign, saveApiaries, saveBatch, saveBatches, saveHives, saveRound } from './lib/offline';
import { enqueue, getMeta, getSnapshot, listCommands, type QueueEntry, queueState, snapshotKeys } from './lib/queue';
import { batchCreateCommand, createInspectionCommand, type SaveCommand } from './lib/save';
import { accountBound, accountUnbound, boundAccount, startSync, syncNow } from './lib/sync';
import { apiary, FakeServer, hive, ME } from './test/fake-server';
import { bindTab, button, click, controls, flush, queryButton, renderApp } from './test/helpers';
import { setOnline } from './test/setup';
import type { Batch, Me } from './types';

const NOW = new Date('2026-11-02T09:00:00.000Z');

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

async function until(check: () => boolean | Promise<boolean>, rounds = 60) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

/** The next person on the device. */
const OTHER: Me = { name: 'Bernd Helfer', rights: ME.rights, coreUrl: 'https://verein.example/', account: 'Zq8wE4rT6yU2iO0pA1sDfG' };

/** Names of the previous person that must never show to the next one. */
const SECRET = { hiveName: 'Volk Geheim', apiaryName: 'Stand Geheim', batchName: 'Sammel Geheim' };

function at<T extends SaveCommand>(cmd: T, ms: number): T & { kind: QueueEntry['kind'] } {
  return { ...cmd, createdAt: new Date(NOW.getTime() + ms).toISOString() } as T & { kind: QueueEntry['kind'] };
}

/** Account A (ME) bound, two entries and snapshots of it on the device. */
async function previousPerson() {
  await bindTab(ME);
  await enqueue(
    at(createInspectionCommand({ hiveId: 'h9', date: NOW.toISOString(), status: 'COMPLETED', observations: {}, notes: 'Notiz Geheim' }), 1000),
    { hiveName: SECRET.hiveName, apiaryName: SECRET.apiaryName },
    'h9',
  );
  await enqueue(at(batchCreateCommand({ id: 'b9', name: SECRET.batchName, apiaryId: 'a9', hiveIds: ['h9'] }), 2000), SECRET, '', {
    group: 'batch:b9',
  });
  await saveApiaries({ apiaries: [apiary({ id: 'a9', name: SECRET.apiaryName })], pendingMemberships: 0 });
  await saveRound({ apiary: { id: 'a9', name: SECRET.apiaryName }, hives: [] });
}

/** The module with the session of the next person. */
function nextSession() {
  const server = new FakeServer().install();
  server.me = { ...OTHER };
  server.apiaries = [apiary({ id: 'a1', name: 'Neuer Stand' })];
  server.hives = [hive({ id: 'h1', name: 'Neues Volk' })];
  return server;
}

const writes = (server: FakeServer) => server.calls().filter((c) => !c.startsWith('GET'));
const gate = 'Einträge eines anderen Zugangs';

describe('bindAccount with another account', () => {
  it('with entries reports them and changes nothing', async () => {
    await previousPerson();
    const commands = await listCommands();
    const snapshots = (await snapshotKeys()).sort();
    const meta = await getMeta();
    expect(await bindAccount(OTHER)).toEqual({ state: 'foreign', count: 2 });
    expect(await listCommands()).toEqual(commands);
    expect((await snapshotKeys()).sort()).toEqual(snapshots);
    expect(await getMeta()).toEqual(meta);
  });

  it('with snapshots only empties the store and binds, as before', async () => {
    await bindTab(ME);
    await saveRound({ apiary: { id: 'a9', name: SECRET.apiaryName }, hives: [] });
    expect(await bindAccount(OTHER)).toEqual({ state: 'bound' });
    expect(await snapshotKeys()).toEqual([]);
    expect((await getMeta())?.account).toBe(OTHER.account);
    // clearAll leaves refreshing to bindAccount, after the lock.
    expect(queueState()).toMatchObject({ available: true, entries: [] });
  });

  it('the same account keeps its entries', async () => {
    await previousPerson();
    expect(await bindAccount(ME)).toEqual({ state: 'bound' });
    expect(await listCommands()).toHaveLength(2);
  });
});

describe('discardForeign', () => {
  it('empties entries and snapshots and binds the new account', async () => {
    await previousPerson();
    await until(() => queueState().entries.length === 2);
    expect(await discardForeign(OTHER)).toBe(2);
    expect(await listCommands()).toEqual([]);
    expect(await snapshotKeys()).toEqual([]);
    expect(await getMeta()).toMatchObject({ account: OTHER.account, rights: OTHER.rights });
    expect(queueState().entries).toEqual([]);
  });

  it('leaves the entries when another tab bound the new account meanwhile', async () => {
    await bindAccount(OTHER);
    await enqueue(at(createInspectionCommand({ hiveId: 'h1', date: NOW.toISOString() }), 1000), { hiveName: 'Neues Volk', apiaryName: 'Neuer Stand' }, 'h1');
    expect(await discardForeign(OTHER)).toBe(0);
    expect(await listCommands()).toHaveLength(1);
  });
});

describe('the page about entries of another account', () => {
  it('shows only their number and the two choices; nothing loads, nothing is sent', async () => {
    await previousPerson();
    const server = nextSession();
    const app = await renderApp({ path: '/apiaries' });
    await until(() => app.text().includes(gate));
    for (let i = 0; i < 10; i++) await flush();
    await syncNow({ force: true });

    expect(app.text()).toContain(
      'Auf diesem Gerät warten 2 nicht übertragene Einträge, die mit einem anderen Zugang erfasst wurden. Sie können nur mit diesem Zugang übertragen werden.',
    );
    expect(app.text()).toContain('Melde dich in VereinOS ab und mit dem vorigen Zugang wieder an.');
    expect(controls(app.container)).toEqual(['Zum Inhalt springen', 'Mit dem vorigen Zugang anmelden', 'Einträge verwerfen und fortfahren']);
    for (const name of [...Object.values(SECRET), 'Notiz Geheim', 'Neuer Stand', 'Neues Volk']) expect(app.text()).not.toContain(name);
    expect(app.container.querySelector('a[href="/queue"]')).toBeNull();
    expect(app.container.querySelector('vos-nav')).toBeNull();
    expect(app.container.querySelector('[role="alert"] h1')?.textContent).toBe(gate);
    expect(document.activeElement?.textContent).toBe('Mit dem vorigen Zugang anmelden');
    expect(document.title).toContain(gate);

    // Only /api/me: no stand list, no round, no inspection went out.
    expect(server.calls()).toEqual(['GET /api/me']);
    expect(await listCommands()).toHaveLength(2);
    expect((await getMeta())?.account).toBe(ME.account);
  });

  it('says it with one entry and in English', async () => {
    await bindAccount(ME);
    await enqueue(at(createInspectionCommand({ hiveId: 'h9', date: NOW.toISOString() }), 1000), SECRET, 'h9');
    nextSession();
    const app = await renderApp({ path: '/apiaries', language: 'en' });
    await until(() => app.text().includes('Entries of another account'));
    expect(app.text()).toContain('1 entry not yet sent waits on this device.');
    expect(controls(app.container)).toContain('Sign in with the previous account');
  });

  it('"Mit dem vorigen Zugang anmelden" ends the session of the module and goes to the core, deleting nothing', async () => {
    await previousPerson();
    const server = nextSession();
    const app = await renderApp({ path: '/apiaries' });
    await until(() => app.text().includes(gate));
    await click(button(app.container, 'Mit dem vorigen Zugang anmelden'));
    await until(() => vi.mocked(goTo).mock.calls.length === 1);
    expect(writes(server)).toEqual(['POST /logout']);
    expect(server.loggedOut).toBe(true);
    expect(goTo).toHaveBeenCalledWith(OTHER.coreUrl);
    expect(await listCommands()).toHaveLength(2);
    expect((await getMeta())?.account).toBe(ME.account);
  });

  it('stays when the module session could not end', async () => {
    await previousPerson();
    const server = nextSession();
    server.fail['POST /logout'] = 0;
    const app = await renderApp({ path: '/apiaries' });
    await until(() => app.text().includes(gate));
    await click(button(app.container, 'Mit dem vorigen Zugang anmelden'));
    await until(() => app.text().includes('Das Abmelden im Modul hat nicht geklappt.'));
    expect(goTo).not.toHaveBeenCalled();
    expect(await listCommands()).toHaveLength(2);
  });

  it('discarding asks first; cancel keeps everything, confirming shows the apiaries of the new account and sends its entries', async () => {
    await previousPerson();
    const server = nextSession();
    const stop = startSync();
    const app = await renderApp({ path: '/apiaries' });
    await until(() => app.text().includes(gate));

    await click(button(app.container, 'Einträge verwerfen und fortfahren'));
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    expect(dialog.textContent).toContain('2 Einträge endgültig verwerfen?');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog, 'Abbrechen'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(await listCommands()).toHaveLength(2);
    expect((await getMeta())?.account).toBe(ME.account);
    expect(app.text()).toContain(gate);

    await click(button(app.container, 'Einträge verwerfen und fortfahren'));
    await click(button(document.querySelector('dialog[open]')!, 'Verwerfen'));
    await until(() => app.text().includes('Neuer Stand'));
    expect(app.text()).not.toContain(gate);
    expect(queryButton(app.container, 'Einträge verwerfen und fortfahren')).toBeUndefined();
    expect(await listCommands()).toEqual([]);
    expect((await getMeta())?.account).toBe(OTHER.account);
    expect(writes(server)).toEqual([]);

    // Sending is on again, for the new account.
    await enqueue(at(createInspectionCommand({ hiveId: 'h1', date: NOW.toISOString() }), 3000), { hiveName: 'Neues Volk', apiaryName: 'Neuer Stand' }, 'h1');
    await syncNow();
    await until(async () => (await listCommands()).length === 0);
    expect(writes(server)).toEqual(['POST /api/inspections']);
    expect(server.accounts()).toEqual([OTHER.account]);
    stop();
  });
});

describe('a tab of the previous account', () => {
  it('gets 412 once another session came, keeps every entry, and /queue shows only their number', async () => {
    await previousPerson();
    // Tab A loaded with its own session …
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.fail['POST /api/inspections'] = 503;
    const app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes(SECRET.hiveName));
    // … then the session of the module became B's, and B's tab looked at the store.
    server.me = { ...OTHER };
    expect(await bindAccount(OTHER)).toEqual({ state: 'foreign', count: 2 });
    expect((await getMeta())?.account).toBe(ME.account);

    await syncNow({ force: true });
    await until(() => queueState().wrongAccount);
    expect(writes(server)).toEqual(['POST /api/inspections', 'POST /api/inspections']);
    expect(server.accounts()).toEqual([ME.account, ME.account]);
    expect((await listCommands()).map((e) => e.state)).toEqual(['waiting', 'waiting']);

    await until(() => app.text().includes('2 Einträge warten auf diesem Gerät.'));
    expect(app.text()).toContain('Diese Einträge gehören zu einem anderen Zugang.');
    for (const name of [...Object.values(SECRET), 'Notiz Geheim']) expect(app.text()).not.toContain(name);
    expect(controls(app.container)).not.toContain('Verwerfen');
    expect(controls(app.container)).not.toContain('Jetzt senden');
    expect(app.container.querySelector('dialog')?.textContent ?? '').not.toContain('Geheim');
  });
});

/** Every snapshot on the device, by key. */
async function snapshots() {
  const out: Record<string, unknown> = {};
  for (const key of (await snapshotKeys()).sort()) out[key] = await getSnapshot(key);
  return out;
}

/** What the session of the next person would load: their apiary, round, hives and an open batch inspection. */
async function saveAllOfNext() {
  const batch: Batch = {
    id: 'b1',
    name: 'Neue Sammel',
    apiaryId: 'a1',
    status: 'IN_PROGRESS',
    startedAt: NOW.toISOString(),
    completedAt: null,
    createdAt: NOW.toISOString(),
    updatedAt: NOW.toISOString(),
    hives: [],
    progress: { total: 0, completed: 0, skipped: 0, pending: 0 },
  } as unknown as Batch;
  await saveApiaries({ apiaries: [apiary({ id: 'a1', name: 'Neuer Stand' })], pendingMemberships: 0 });
  await saveRound({ apiary: { id: 'a1', name: 'Neuer Stand' }, hives: [] });
  await saveHives('a1', [hive({ id: 'h1', name: 'Neues Volk' })]);
  await saveBatches('a1', [batch]);
  await saveBatch({ ...batch, id: 'b2' });
}

describe('snapshots while entries of another account wait', () => {
  it('a tab bound to no account writes none; those of the previous account stay as they were', async () => {
    await previousPerson();
    const before = await snapshots();
    expect(Object.keys(before)).toEqual(['apiaries', 'round:a9']);
    // Tab B: /api/me of the next person found the entries, useMe unbinds.
    expect(await bindAccount(OTHER)).toEqual({ state: 'foreign', count: 2 });
    accountUnbound();
    await saveAllOfNext();
    expect(await snapshots()).toEqual(before);
    expect(JSON.stringify(await snapshots())).not.toContain('Neu');
  });

  it('a tab bound to another account than the store writes none either', async () => {
    await previousPerson();
    const before = await snapshots();
    expect(await bindAccount(OTHER)).toEqual({ state: 'foreign', count: 2 });
    setOnline(false); // nothing is sent by accountBound here
    accountBound(OTHER.account!);
    await saveAllOfNext();
    expect(await snapshots()).toEqual(before);
    expect((await getMeta())?.account).toBe(ME.account);
  });

  it('a tab still bound to the previous account reads with it: the new session answers 412 and nothing of it lands in the store', async () => {
    await previousPerson();
    const server = new FakeServer().install();
    server.apiaries = [apiary({ id: 'a9', name: SECRET.apiaryName })];
    // Tab A loaded with its own session …
    const app = await renderApp({ path: '/apiaries' });
    await until(() => app.text().includes(SECRET.apiaryName));
    expect(boundAccount()).toBe(ME.account);
    const before = await snapshots();
    // … then the session became B's while A's tab stayed open; B's tab saw the entries.
    server.me = { ...OTHER };
    server.apiaries = [apiary({ id: 'a1', name: 'Neuer Stand' })];
    server.rounds = { a1: { apiary: { id: 'a1', name: 'Neuer Stand' }, hives: [] } };
    expect(await bindAccount(OTHER)).toEqual({ state: 'foreign', count: 2 });
    // A's tab comes to the front: its list loads again before /api/me answered.
    let answerMe = () => {};
    const meLater = new Promise<void>((resolve) => (answerMe = resolve));
    const answer = server.fetch.getMockImplementation()!;
    server.fetch.mockImplementation(async (input, init) => {
      if (String(input) === '/api/me') await meLater;
      return answer(input, init);
    });
    vi.setSystemTime(new Date(NOW.getTime() + 6 * 60_000));
    focusManager.setFocused(false);
    focusManager.setFocused(true);
    await until(() => server.calls().filter((c) => c === 'GET /api/apiaries').length === 2);
    for (let i = 0; i < 10; i++) await flush();
    const reads = server.fetch.mock.calls.filter(([input]) => String(input) === '/api/apiaries');
    expect(new Headers(reads[1]![1]?.headers).get('X-Imkerei-Account')).toBe(ME.account);
    expect(app.text()).not.toContain('Neuer Stand');
    expect(await snapshots()).toEqual(before);

    // /api/me answers: the tab shows the decision, the store is still A's.
    answerMe();
    await until(() => app.text().includes(gate));
    expect(boundAccount()).toBeNull();
    expect(await snapshots()).toEqual(before);
    expect((await getMeta())?.account).toBe(ME.account);
    focusManager.setFocused(undefined);
  });
});
