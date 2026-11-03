import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from './lib/api';
import { clearLocalDrafts } from './lib/drafts';
import { goTo } from './lib/navigate';
import { bindAccount, offlineApiaries, offlineRound, saveApiaries, saveRound } from './lib/offline';
import {
  enqueue,
  getMeta,
  getSnapshot,
  initQueue,
  listCommands,
  MAX_ENTRIES,
  putCommand,
  putSnapshot,
  QueueFullError,
  type QueueEntry,
  queueState,
  removeCommand,
  snapshotKeys,
} from './lib/queue';
import { createInspectionCommand, createQuickCheckCommand, type SaveCommand, submit, updateInspectionCommand } from './lib/save';
import { signIn } from './lib/session';
import { accountBound, accountUnbound, backoff, outcome, startSync, syncNow } from './lib/sync';
import { apiary, FakeServer, hive, ME } from './test/fake-server';
import { bindTab, button, click, controls, flush, renderApp } from './test/helpers';
import { setOnline } from './test/setup';
import type { Round, RoundHive } from './types';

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

/** Flushes until check holds; IndexedDB takes a few rounds. */
async function until(check: () => boolean | Promise<boolean>, rounds = 60) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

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

const ROUND: Round = {
  apiary: { id: 'a1', name: 'Garten am Bach' },
  hives: [roundHive({ id: 'h1', name: 'Volk 1' }), roundHive({ id: 'h2', name: 'Volk 2' })],
};

function seed(server: FakeServer) {
  server.apiaries = [apiary()];
  server.hives = [hive({ id: 'h1', name: 'Volk 1' }), hive({ id: 'h2', name: 'Volk 2' })];
  server.rounds = { a1: ROUND };
}

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

const chip = () => document.querySelector('[aria-live="polite"] a[href="/queue"]')?.textContent ?? '';
const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' };

/** A command of the round with its input at a given time. */
function at<T extends SaveCommand>(cmd: T, ms: number): T & { kind: QueueEntry['kind'] } {
  return { ...cmd, createdAt: new Date(NOW.getTime() + ms).toISOString() } as T & { kind: QueueEntry['kind'] };
}

const create = (hiveId: string, ms: number) =>
  at(createInspectionCommand({ hiveId, date: NOW.toISOString(), status: 'COMPLETED', observations: {} }), ms);

describe('saving in the round without network', () => {
  it('keeps the command in IndexedDB, goes on and says so; it goes out once the network is back', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    setOnline(false);
    await click(app.container);
    const save = button(app.container, 'Speichern und weiter') as HTMLButtonElement;
    expect(save.disabled).toBe(false);
    expect(save.getAttribute('aria-describedby')).toBeNull();
    await click(save);
    await until(() => app.text().includes('Ohne Netz gespeichert: Volk 1.'));
    expect(app.text()).toContain('Volk 2 von 2 · 1 erledigt');
    expect(server.sent).toEqual([]);
    const [entry] = await listCommands();
    expect(entry).toMatchObject({
      kind: 'inspection.create',
      method: 'POST',
      path: '/api/inspections',
      state: 'waiting',
      label: LABEL,
      hiveId: 'h1',
      attempts: 0,
      body: { hiveId: 'h1', status: 'COMPLETED' },
    });
    await until(() => chip() === '1 wartet auf Übertragung');

    // The quick check of hive 2 waits too.
    vi.setSystemTime(new Date(NOW.getTime() + 60_000));
    await click(button(app.container, 'Schnellkontrolle'));
    await click(button(dialog(), 'Ruhig'));
    await click([...dialog().querySelectorAll<HTMLButtonElement>('button[type="submit"]')][0]!);
    await until(() => chip() === '2 warten auf Übertragung');
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(app.text()).toContain('Ohne Netz gespeichert: Schnellkontrolle Volk 2.');

    setOnline(true);
    await until(() => queueState().entries.length === 0 && chip() === '');
    expect(server.sent.map((s) => `${s.method} ${s.path}`)).toEqual(['POST /api/inspections', 'POST /api/quick-checks']);
    expect(server.sent[0]!.body?.id).toBe(entry!.body.id);
    expect(server.inspections).toHaveLength(1);
    expect(server.quickChecks).toHaveLength(1);
  });

  it('a lost answer with network queues the same command; later exactly it goes again', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    server.fail['POST /api/inspections'] = 0;
    await click(button(app.container, 'Speichern und weiter'));
    await until(() => app.text().includes('Ohne Netz gespeichert: Volk 1.'));
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
    const [entry] = await listCommands();
    expect(entry!.body.id).toBe(server.sent[0]!.body?.id);

    delete server.fail['POST /api/inspections'];
    setOnline(true);
    await until(() => queueState().entries.length === 0);
    const ids = server.sent.map((s) => s.body?.id);
    expect(ids).toHaveLength(2);
    expect(ids[1]).toBe(ids[0]);
    expect(server.sent[1]!.body).toEqual(entry!.body);
    expect(server.inspections).toHaveLength(1);
  });

  it('saving a hive again after it was queued queues a PATCH of the same inspection after the POST', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    setOnline(false);
    await click(app.container);
    await click(button(app.container, 'Speichern und weiter'));
    await until(() => app.text().includes('Ohne Netz gespeichert: Volk 1.'));
    vi.setSystemTime(new Date(NOW.getTime() + 60_000));
    await click(button(app.container, 'Voriges Volk'));
    await click(button(app.container, 'Speichern und weiter'));
    await until(async () => (await listCommands()).length === 2);
    const [post, patch] = await listCommands();
    expect(post!.kind).toBe('inspection.create');
    expect(patch!.kind).toBe('inspection.update');
    expect(patch!.path).toBe(`/api/inspections/${String(post!.body.id)}`);

    setOnline(true);
    await until(() => queueState().entries.length === 0);
    expect(server.sent.map((s) => s.method)).toEqual(['POST', 'PATCH']);
    expect(server.inspections).toHaveLength(1);
  });

  it('says when the queue is full', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    for (let i = 0; i < MAX_ENTRIES; i++) await enqueue(create('h9', i), LABEL, 'h9');
    await expect(enqueue(create('h9', 999), LABEL, 'h9')).rejects.toBeInstanceOf(QueueFullError);
    setOnline(false);
    await click(button(app.container, 'Speichern und weiter'));
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe('Warteschlange voll – bitte erst übertragen.');
    expect(app.text()).toContain('Volk 1 von 2');
  });

  it('a 401 while sending keeps the queue and stops without leaving the page', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    setOnline(false);
    await click(app.container);
    await click(button(app.container, 'Speichern und weiter'));
    await until(() => queueState().entries.length === 1);
    server.fail['POST /api/inspections'] = 401;
    setOnline(true);
    await until(() => queueState().paused);
    expect(goTo).not.toHaveBeenCalled();
    expect(await listCommands()).toHaveLength(1);
    // A sign-in elsewhere clears drafts, never the queue.
    signIn();
    clearLocalDrafts();
    expect(await listCommands()).toHaveLength(1);
  });
});

describe('sync', () => {
  const sent: string[] = [];
  let answers: Record<string, number> = {};
  let clock = NOW.getTime();
  let stop = () => {};

  beforeEach(async () => {
    sent.length = 0;
    answers = {};
    clock = NOW.getTime();
    await bindAccount(ME);
    stop = startSync({
      now: () => clock,
      send: async (e) => {
        sent.push(e.id);
        const status = answers[e.id] ?? 201;
        if (status >= 300 || status === 0) throw new ApiError(status);
      },
    });
    accountBound(ME.account!);
    await syncNow();
  });
  afterEach(() => stop());

  const runWith = (force = false) => syncNow({ force });

  it('maps answers', () => {
    const table: [number, string][] = [
      [200, 'done'],
      [201, 'done'],
      [0, 'retry'],
      [500, 'retry'],
      [503, 'retry'],
      [429, 'retry'],
      [401, 'pause'],
      [412, 'account'],
      [400, 'conflict'],
      [403, 'conflict'],
      [404, 'conflict'],
      [409, 'conflict'],
      [413, 'conflict'],
    ];
    for (const [status, want] of table) expect(outcome(status), String(status)).toBe(want);
    const waits: [number, number][] = [
      [1, 30_000],
      [2, 60_000],
      [3, 120_000],
      [5, 480_000],
      [6, 600_000],
      [12, 600_000],
    ];
    for (const [attempts, ms] of waits) expect(backoff(attempts), String(attempts)).toBe(ms);
  });

  const cases: { status: number; state: 'gone' | 'conflict' }[] = [
    { status: 200, state: 'gone' },
    { status: 201, state: 'gone' },
    { status: 400, state: 'conflict' },
    { status: 403, state: 'conflict' },
    { status: 404, state: 'conflict' },
    { status: 409, state: 'conflict' },
    { status: 413, state: 'conflict' },
  ];
  for (const { status, state } of cases) {
    it(`${status}: ${state === 'gone' ? 'deletes the entry' : 'marks a conflict and holds back the same hive only'}`, async () => {
      const first = await enqueue(create('h1', 3000), LABEL, 'h1');
      const later = await enqueue(at(updateInspectionCommand(String(first.body.id), { status: 'COMPLETED' }), 4000), LABEL, 'h1');
      const other = await enqueue(create('h2', 5000), { ...LABEL, hiveName: 'Volk 2' }, 'h2');
      // Given in reverse: the order is createdAt.
      const earlier = await enqueue(create('h3', 1000), LABEL, 'h3');
      answers[first.id] = status;
      await runWith();
      const left = await listCommands();
      if (state === 'gone') {
        expect(sent).toEqual([earlier.id, first.id, later.id, other.id]);
        expect(left).toEqual([]);
      } else {
        expect(sent).toEqual([earlier.id, first.id, other.id]);
        expect(left.map((e) => [e.id, e.state, e.status])).toEqual([
          [first.id, 'conflict', status],
          [later.id, 'waiting', undefined],
        ]);
        // A conflict keeps holding them back in the next run.
        sent.length = 0;
        await runWith();
        expect(sent).toEqual([]);
      }
    });
  }

  for (const status of [0, 429, 500, 503]) {
    it(`${status}: keeps the entry, waits 30 s and keeps the order`, async () => {
      const first = await enqueue(create('h1', 1000), LABEL, 'h1');
      const other = await enqueue(create('h2', 2000), LABEL, 'h2');
      answers[first.id] = status;
      await runWith();
      expect(sent).toEqual([first.id]);
      const [e] = await listCommands();
      expect(e).toMatchObject({ id: first.id, state: 'waiting', status, attempts: 1, nextTryAt: clock + 30_000 });
      // Before the wait is over nothing goes; then the same entry first.
      sent.length = 0;
      clock += 29_000;
      await runWith();
      expect(sent).toEqual([]);
      delete answers[first.id];
      clock += 1_000;
      await runWith();
      expect(sent).toEqual([first.id, other.id]);
    });
  }

  it('a forced run ignores the wait; a second failure doubles it', async () => {
    const e = await enqueue(create('h1', 1000), LABEL, 'h1');
    answers[e.id] = 503;
    await runWith();
    await runWith(true);
    expect(sent).toEqual([e.id, e.id]);
    expect((await listCommands())[0]).toMatchObject({ attempts: 2, nextTryAt: clock + 60_000 });
  });

  it('401 stops and keeps everything', async () => {
    const e = await enqueue(create('h1', 1000), LABEL, 'h1');
    await enqueue(create('h2', 2000), LABEL, 'h2');
    answers[e.id] = 401;
    await runWith();
    expect(sent).toEqual([e.id]);
    expect(queueState().paused).toBe(true);
    expect(await listCommands()).toHaveLength(2);
    sent.length = 0;
    await syncNow({ force: true });
    expect(sent).toEqual([]);
  });

});

describe('sync before /api/me', () => {
  it('sends nothing until the account is bound', async () => {
    await enqueue(create('h1', 1000), LABEL, 'h1');
    const sent: string[] = [];
    const stop = startSync({ send: async (e) => void sent.push(e.id) });
    await syncNow({ force: true });
    expect(sent).toEqual([]);
    stop();
  });
});

describe('the offline store', () => {
  it('another account empties the snapshots before any page loads when no entry waits', async () => {
    await bindTab({ ...ME, account: 'someone-else' });
    await saveRound({ ...ROUND, apiary: { id: 'a9', name: 'Fremd' } });
    const server = new FakeServer().install();
    seed(server);
    const seen: number[] = [];
    const answer = server.fetch.getMockImplementation()!;
    server.fetch.mockImplementation(async (input, init) => {
      if (String(input) === '/api/apiaries') seen.push((await listCommands()).length + (await snapshotKeys()).length);
      return answer(input, init);
    });
    const app = await renderApp({ path: '/apiaries' });
    expect(app.text()).toContain('Garten am Bach');
    expect(seen[0]).toBe(0);
    expect(await snapshotKeys()).not.toContain('round:a9');
    expect((await getMeta())?.account).toBe(ME.account);
  });

  it('the same account keeps them', async () => {
    await bindAccount(ME);
    await enqueue(create('h1', 1000), LABEL, 'h1');
    const server = new FakeServer().install();
    seed(server);
    server.fail['POST /api/inspections'] = 503;
    await renderApp({ path: '/apiaries' });
    expect(await listCommands()).toHaveLength(1);
  });

  it('drops entries after 14 days and snapshots after 7, at the start and before each run', async () => {
    await bindAccount(ME);
    const old = await enqueue(create('h1', -14 * DAY - 1000), LABEL, 'h1');
    const young = await enqueue(create('h1', -14 * DAY + 60_000), LABEL, 'h1');
    await putSnapshot({ key: 'round:old', at: new Date(NOW.getTime() - 7 * DAY - 1000).toISOString(), data: ROUND });
    await putSnapshot({ key: 'round:young', at: new Date(NOW.getTime() - 7 * DAY + 60_000).toISOString(), data: ROUND });
    await initQueue(NOW.getTime());
    expect((await listCommands()).map((e) => e.id)).toEqual([young.id]);
    expect((await snapshotKeys()).sort()).toEqual(['round:young']);

    // Two minutes later the run drops the young one before sending.
    const sent: string[] = [];
    startSync({ now: () => NOW.getTime() + 2 * 60_000, send: async (e) => void sent.push(e.id) });
    accountBound(ME.account!);
    await syncNow();
    expect(sent).toEqual([]);
    expect(old.id).not.toBe(young.id);
    expect(await listCommands()).toEqual([]);
    expect(await snapshotKeys()).toEqual([]);
  });

  it('at the start broken tries and waits from a clock set back are reset; valid ones stay', async () => {
    await bindAccount(ME);
    const broken = await enqueue(create('h1', 1000), LABEL, 'h1');
    const valid = await enqueue(create('h2', 2000), LABEL, 'h2');
    await putCommand({ ...broken, attempts: NaN, nextTryAt: NOW.getTime() + DAY });
    await putCommand({ ...valid, attempts: 2, nextTryAt: NOW.getTime() + 60_000 });
    await initQueue(NOW.getTime());
    const after = await listCommands();
    expect(after.find((e) => e.id === broken.id)).toMatchObject({ attempts: 0, nextTryAt: 0, state: 'waiting' });
    expect(after.find((e) => e.id === valid.id)).toMatchObject({ attempts: 2, nextTryAt: NOW.getTime() + 60_000 });
    await putCommand({ ...valid, attempts: -1, nextTryAt: Infinity });
    await initQueue(NOW.getTime());
    expect((await listCommands()).find((e) => e.id === valid.id)).toMatchObject({ attempts: 0, nextTryAt: 0 });
  });

  it('a batch base of an apiary no longer listed goes once its group is empty', async () => {
    await bindTab(ME);
    const base = (id: string, apiaryId: string) => ({
      key: `batch:${id}`,
      at: NOW.toISOString(),
      data: { id, name: id, apiaryId, status: 'DRAFT' as const, startedAt: null, createdAt: NOW.toISOString(), hives: [] },
    });
    await putSnapshot(base('bx', 'aX'));
    await putSnapshot(base('by', 'aX'));
    await putSnapshot(base('b1', 'a1'));
    await enqueue(create('h1', 1000), LABEL, '', { group: 'batch:by' });
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, NOW);
    expect((await snapshotKeys()).filter((k) => k.startsWith('batch:')).sort()).toEqual(['batch:b1', 'batch:by']);

    // After the run the group is empty: the next list lets it go.
    for (const e of await listCommands()) await removeCommand(e.id);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, NOW);
    expect((await snapshotKeys()).filter((k) => k.startsWith('batch:'))).toEqual(['batch:b1']);
  });

  it('snapshots older than 7 days do not show, even before they were dropped', async () => {
    await bindTab(ME);
    const old = new Date(NOW.getTime() - 7 * DAY - 1000);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, old);
    await saveRound(ROUND, old);
    expect(await offlineApiaries(NOW)).toBeNull();
    expect(await offlineRound('a1', NOW)).toBeNull();
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, NOW);
    expect((await offlineApiaries(NOW))?.offline?.apiaries).toEqual([{ id: 'a1', name: 'Garten am Bach', role: 'OWNER', round: false, hives: false }]);
  });

  it('snapshots hold no coordinates, place or notes', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.apiaries = [apiary({ location: 'Obstwiese Chemnitz', latitude: 50.8333, longitude: 12.9167 }), apiary({ id: 'a2', name: 'Fremd', role: 'VIEWER' })];
    // Fields the round does not show must not land there either.
    const leaky = { ...ROUND.hives[0]!, notes: 'Nachbar Herr Müller', last: { ...LAST_SEEN, notes: 'geheim' } } as RoundHive;
    server.rounds = { a1: { ...ROUND, hives: [leaky] } };
    await renderApp({ path: '/apiaries' });
    await until(async () => (await getSnapshot('round:a1')) !== undefined);
    const stored = JSON.stringify([await getSnapshot('apiaries'), await getSnapshot('round:a1'), await getMeta()]);
    for (const word of ['Chemnitz', 'location', 'latitude', 'longitude', '50.83', '12.91', 'notes', 'Müller', 'geheim', ME.name]) {
      expect(stored, word).not.toContain(word);
    }
    expect(stored).toContain('Garten am Bach');
    expect(stored).toContain('defensive');
    // Only rounds the person may inspect.
    expect(await snapshotKeys()).not.toContain('round:a2');
  });

  it('a round of another day of the device counts nothing as done today', async () => {
    await bindTab(ME);
    const done = { ...ROUND, hives: [roundHive({ id: 'h1', name: 'Volk 1', doneInspectionId: 'i1', openInspectionId: 'i2' })] };
    await saveRound(done, new Date('2026-11-01T22:30:00.000Z')); // 23:30 local, Sunday
    expect((await offlineRound('a1', new Date('2026-11-01T22:50:00.000Z')))!.hives[0]!.doneInspectionId).toBe('i1');
    const monday = (await offlineRound('a1', NOW))!;
    expect(monday.hives[0]!.doneInspectionId).toBeNull();
    expect(monday.hives[0]!.openInspectionId).toBe('i2');
    expect(monday.offlineAt).toBe('2026-11-01T22:30:00.000Z');
  });
});

const LAST_SEEN = {
  date: '2026-10-20T10:00:00.000Z',
  queenSeen: true,
  eggs: true,
  queenCells: false,
  temperament: 'defensive' as const,
  broodFrames: 6,
  storesFrames: 3,
};

describe('starting without network', () => {
  async function stored() {
    await bindTab(ME, new Date(NOW.getTime() - 60 * 60_000));
    await saveApiaries(
      { apiaries: [apiary(), apiary({ id: 'a2', name: 'Waldrand', role: 'VIEWER' }), apiary({ id: 'a3', name: 'Wiese', role: 'EDITOR' })], pendingMemberships: 0 },
      new Date(NOW.getTime() - 60 * 60_000),
    );
    await saveRound(ROUND, new Date(NOW.getTime() - 60 * 60_000));
  }

  function offline() {
    const server = new FakeServer().install();
    server.fail['*'] = 0;
    setOnline(false);
    return server;
  }

  it('shows the apiaries of the snapshot and opens the round, without top bar and menu', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/apiaries' });
    expect(app.text()).toContain('Ohne Netz – Stand vom 02.11.2026, 09:00');
    expect(app.text()).toContain('Garten am Bach');
    expect(app.text()).toContain('Waldrand');
    expect(app.text()).not.toContain('Chemnitz');
    // The round only where it may and is stored: a1; a3 says it is not on the device.
    expect(controls(app.container).filter((c) => c === 'Runde starten')).toHaveLength(1);
    expect(app.text()).toContain('Die Runde dieses Standes ist auf diesem Gerät nicht gespeichert.');
    expect(document.querySelector('script[data-vos-topbar], script[data-vos-nav], vos-nav')).toBeNull();
    expect(app.container.querySelector('nav[aria-label="Brotkrumen"]')).toBeNull();

    await click(button(app.container, 'Runde starten'));
    expect(app.path()).toBe('/apiaries/a1/round');
    await until(() => app.text().includes('Runde: Garten am Bach'));
    expect(app.text()).toContain('Volk 1 von 2 · 0 erledigt');
    expect(app.text()).toContain('Ohne Netz – Stand vom');
    expect(app.container.querySelector('nav[aria-label="Brotkrumen"]')).not.toBeNull();
    await click(button(app.container, 'Speichern und weiter'));
    await until(() => app.text().includes('Ohne Netz gespeichert: Volk 1.'));
    expect(await listCommands()).toHaveLength(1);
    expect(server.sent).toEqual([]);
  });

  it('shows name and round on the apiary page', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/apiaries/a1' });
    expect(app.text()).toContain('Garten am Bach');
    expect(app.text()).toContain('Ohne Netz – Stand vom');
    expect(controls(app.container)).toContain('Runde starten');
    expect(controls(app.container)).not.toContain('Sammel-Durchsicht');
  });

  it('without a stored account it says there is no connection, as before', async () => {
    offline();
    const app = await renderApp({ path: '/apiaries' });
    expect(app.text()).toContain('Keine Verbindung');
  });

  it('loads top bar and menu once /api/me answers again', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/apiaries' });
    expect(document.querySelector('script[data-vos-topbar]')).toBeNull();
    delete server.fail['*'];
    setOnline(true);
    await until(() => !!document.querySelector('script[data-vos-topbar]') && !!document.querySelector('script[data-vos-nav]'));
    expect(app.text()).not.toContain('Ohne Netz – Stand vom');
  });

  it('without IndexedDB the round cannot save offline and says why', async () => {
    vi.stubGlobal('indexedDB', undefined);
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1' });
    setOnline(false);
    await click(app.container);
    const start = button(app.container, 'Runde starten') as HTMLButtonElement;
    expect(start.disabled).toBe(true);
    expect(document.getElementById(start.getAttribute('aria-describedby')!)?.textContent).toBe('Ohne Netz geht Speichern und Löschen nicht.');
  });
});

describe('the queue page', () => {
  async function filled(first = 'hive-one', second = 'hive-two') {
    await bindAccount(ME);
    const waiting = await enqueue(create(first, 1000), LABEL, first);
    const quick = await enqueue(
      at(createQuickCheckCommand({ hiveId: second, apiaryId: 'a1', date: NOW.toISOString(), tags: ['calm'], note: 'Flugloch' }), 2000),
      { hiveName: 'Volk 2', apiaryName: 'Garten am Bach' },
      second,
    );
    return { waiting, quick };
  }

  it('lists kind, hive, apiary, time and state; discarding asks; no ID shows', async () => {
    const { waiting, quick } = await filled();
    const { putCommand } = await import('./lib/queue');
    await putCommand({ ...quick, state: 'conflict', status: 403 });
    const server = new FakeServer().install();
    server.fail['*'] = 0;
    setOnline(false);
    const app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Volk 2'));
    expect(app.text()).toContain('Warteschlange');
    expect(app.text()).toContain('Durchsicht');
    expect(app.text()).toContain('Schnellkontrolle');
    expect(app.text()).toContain('Garten am Bach');
    expect(app.text()).toContain('02.11.2026, 10:00');
    expect(app.text()).toContain('Wartet');
    expect(app.text()).toContain('Keine Berechtigung mehr für diesen Stand');
    expect(controls(app.container)).toContain('Neu erfassen');
    // The page itself needs no chip that leads to it.
    expect(chip()).toBe('');
    const html = document.body.innerHTML;
    for (const id of [waiting.id, quick.id, String(waiting.body.id), String(quick.body.id), 'hive-one', 'hive-two']) expect(html).not.toContain(id);

    const discard = app.container.querySelectorAll<HTMLButtonElement>('li button');
    await click([...discard].find((b) => b.textContent === 'Verwerfen'));
    expect(dialog().textContent).toContain('Durchsicht für Volk 1 wird nicht übertragen');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog(), 'Verwerfen'));
    await until(async () => (await listCommands()).length === 1);
    expect((await listCommands())[0]!.id).toBe(quick.id);
    await until(() => !app.text().includes('Volk 1'));
  });

  it('"Jetzt senden" sends a conflict again', async () => {
    const { quick } = await filled('h1', 'h2');
    const { putCommand } = await import('./lib/queue');
    await putCommand({ ...quick, state: 'conflict', status: 403 });
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/queue' });
    // At the start the waiting one went, the conflict stays.
    await until(async () => (await listCommands()).length === 1 && app.text().includes('Keine Berechtigung mehr'));
    expect(server.inspections).toHaveLength(1);
    expect(server.quickChecks).toHaveLength(0);
    await click(button(app.container, 'Jetzt senden'));
    await until(async () => (await listCommands()).length === 0);
    expect(server.quickChecks).toHaveLength(1);
    await until(() => app.text().includes('Nichts wartet auf Übertragung.'));
  });
});

describe('the quick checks of a hive without network', () => {
  it('say they are not available', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    server.fail['GET /api/quick-checks'] = 0;
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).toContain('Ohne Netz nicht verfügbar.');
  });
});

describe('two accounts on one device', () => {
  /** Exclusive locks of one origin, as navigator.locks gives them across tabs. */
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

  afterEach(() => {
    delete (navigator as { locks?: unknown }).locks;
  });

  it('nothing goes when emptying the store for another account failed', async () => {
    await bindTab({ ...ME, account: 'someone-else' });
    await saveRound(ROUND);
    const transaction = IDBDatabase.prototype.transaction;
    const spy = vi.spyOn(IDBDatabase.prototype, 'transaction').mockImplementation(function (this: IDBDatabase, names, mode, options) {
      // Only clearAll opens all three stores at once.
      if (Array.isArray(names) && names.length === 3) throw new DOMException('broken', 'UnknownError');
      return transaction.call(this, names, mode, options);
    });
    try {
      expect(await bindAccount(ME)).toEqual({ state: 'failed' });
      expect((await getMeta())?.account).toBe('someone-else');
      const server = new FakeServer().install();
      seed(server);
      const app = await renderApp({ path: '/apiaries' });
      await until(() => app.text().includes('Garten am Bach'));
      // An entry of the other account (another tab) comes after the failed bind.
      await enqueue(create('h1', 1000), LABEL, 'h1');
      for (let i = 0; i < 10; i++) await flush();
      expect(server.calls().filter((c) => c.startsWith('POST'))).toEqual([]);
      expect(await listCommands()).toHaveLength(1);
      // Neither the hook (bindAccount failed) nor a run (meta of another account) sends.
      await syncNow({ force: true });
      expect(server.calls().filter((c) => c.startsWith('POST'))).toEqual([]);
    } finally {
      spy.mockRestore();
    }
  });

  it('another account waits for a run of another tab before it looks at the store', async () => {
    Object.defineProperty(navigator, 'locks', { configurable: true, value: fakeLocks() });
    await bindAccount(ME);
    await enqueue(create('h1', 1000), LABEL, 'h1');
    const sent: string[] = [];
    let answer = (_status: number) => {};
    const stop = startSync({
      send: (e) => {
        sent.push(e.id);
        return new Promise((_, reject) => (answer = (status) => reject(new ApiError(status))));
      },
    });
    accountBound(ME.account!);
    await until(() => sent.length === 1);
    let bound = false;
    const other = bindAccount({ ...ME, account: 'someone-else' }).then((r) => {
      bound = true;
      return r;
    });
    for (let i = 0; i < 10; i++) await flush();
    expect(bound).toBe(false);
    answer(503);
    // The entry the run left waiting is the previous person's: it stays.
    expect(await other).toEqual({ state: 'foreign', count: 1 });
    expect((await listCommands()).map((e) => e.state)).toEqual(['waiting']);
    expect((await getMeta())?.account).toBe(ME.account);
    stop();
  });

  it('a tab sends nothing once another tab bound another account', async () => {
    await bindAccount(ME);
    const sent: string[] = [];
    const stop = startSync({ send: async (e) => void sent.push(e.id) });
    accountBound(ME.account!);
    await syncNow();
    // The other tab:
    await bindAccount({ ...ME, account: 'someone-else' });
    await enqueue(create('h1', 1000), LABEL, 'h1');
    await syncNow({ force: true });
    expect(sent).toEqual([]);
    expect((await listCommands()).map((e) => e.state)).toEqual(['waiting']);
    stop();
  });

  it('an entry emptied away while it was sent is not written back', async () => {
    await bindAccount(ME);
    const e = await enqueue(create('h1', 1000), LABEL, 'h1');
    const stop = startSync({
      send: async (x) => {
        await removeCommand(x.id);
        throw new ApiError(503);
      },
    });
    accountBound(ME.account!);
    await syncNow();
    expect(e.id).toBeTruthy();
    expect(await listCommands()).toEqual([]);
    stop();
  });
});

describe('the account of the session', () => {
  const posts = (server: FakeServer) => server.calls().filter((c) => !c.startsWith('GET'));

  it('the sync names the bound account with every command; other saving does not', async () => {
    await bindAccount(ME);
    await enqueue(create('h1', 1000), LABEL, 'h1');
    await enqueue(at(createQuickCheckCommand({ apiaryId: 'a1', hiveId: 'h1', date: NOW.toISOString(), tags: ['calm'] }), 2000), LABEL, 'h1');
    const server = new FakeServer().install();
    seed(server);
    const stop = startSync();
    accountBound(ME.account!);
    await until(async () => (await listCommands()).length === 0);
    expect(posts(server)).toEqual(['POST /api/inspections', 'POST /api/quick-checks']);
    expect(server.accounts()).toEqual([ME.account, ME.account]);
    await submit(createInspectionCommand({ hiveId: 'h2', date: NOW.toISOString(), status: 'COMPLETED', observations: {} }));
    expect(server.accounts()).toEqual([ME.account, ME.account, undefined]);
    stop();
  });

  it('412 stops and keeps everything, /queue says so; bound to the same account again it goes on', async () => {
    await bindAccount(ME);
    const first = await enqueue(create('h1', 1000), LABEL, 'h1');
    const second = await enqueue(create('h2', 2000), { ...LABEL, hiveName: 'Volk 2' }, 'h2');
    const server = new FakeServer().install();
    seed(server);
    server.fail['POST /api/inspections'] = 412;
    const app = await renderApp({ path: '/queue' });
    await until(() => queueState().wrongAccount);
    expect(queueState().paused).toBe(true);
    expect(posts(server)).toEqual(['POST /api/inspections']);
    expect(server.lastBody('POST', '/api/inspections').id).toBe(first.body.id);
    expect((await listCommands()).map((e) => [e.id, e.state, e.attempts, e.nextTryAt])).toEqual([
      [first.id, 'waiting', 0, 0],
      [second.id, 'waiting', 0, 0],
    ]);
    await until(() => app.text().includes('Diese Einträge gehören zu einem anderen Konto.'));
    expect(app.text()).not.toContain('Die Anmeldung ist abgelaufen.');
    await syncNow({ force: true });
    expect(posts(server)).toHaveLength(1);

    delete server.fail['POST /api/inspections'];
    accountBound(ME.account!);
    await until(async () => (await listCommands()).length === 0);
    expect(queueState()).toMatchObject({ paused: false, wrongAccount: false });
    expect(posts(server)).toEqual(['POST /api/inspections', 'POST /api/inspections', 'POST /api/inspections']);
    await until(() => !app.text().includes('Diese Einträge gehören zu einem anderen Konto.'));
  });

  it('a tab that bound one account sends nothing once binding the next one failed', async () => {
    await bindAccount(ME);
    accountBound(ME.account!);
    await syncNow();
    const server = new FakeServer().install();
    seed(server);
    server.me = { ...ME, account: 'someone-else' };
    const transaction = IDBDatabase.prototype.transaction;
    const spy = vi.spyOn(IDBDatabase.prototype, 'transaction').mockImplementation(function (this: IDBDatabase, names, mode, options) {
      // Only clearAll opens all three stores at once.
      if (Array.isArray(names) && names.length === 3) throw new DOMException('broken', 'UnknownError');
      return transaction.call(this, names, mode, options);
    });
    try {
      const app = await renderApp({ path: '/apiaries' });
      await until(() => app.text().includes('Garten am Bach'));
      for (let i = 0; i < 10; i++) await flush();
      // The store still holds the first account, as does this tab without accountUnbound.
      expect((await getMeta())?.account).toBe(ME.account);
      // An entry of the first account (its other tab) waits only now.
      await enqueue(create('h1', 1000), LABEL, 'h1');
      await syncNow();
      await syncNow({ force: true });
      expect(posts(server)).toEqual([]);
      expect(await listCommands()).toHaveLength(1);
    } finally {
      spy.mockRestore();
    }
  });

  it('accountUnbound alone stops sending until the next bind', async () => {
    await bindAccount(ME);
    const sent: string[] = [];
    const stop = startSync({ send: async (e) => void sent.push(e.id) });
    accountBound(ME.account!);
    await syncNow();
    accountUnbound();
    const e = await enqueue(create('h1', 1000), LABEL, 'h1');
    await syncNow({ force: true });
    expect(sent).toEqual([]);
    accountBound(ME.account!);
    await until(() => sent.length === 1);
    expect(sent).toEqual([e.id]);
    stop();
  });
});
