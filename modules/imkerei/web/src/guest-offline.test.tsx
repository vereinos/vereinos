// The offline queue and snapshots with guest rights (only imkerei.helfen):
// what the device keeps for Tom at a shared apiary, and that nothing of it
// reaches Gina, who signs in on the same device afterwards.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import de from './locales/de.json';
import { getSnapshot, listCommands, queueState, snapshotKeys } from './lib/queue';
import { apiary, FakeServer, hive, inspection, ME } from './test/fake-server';
import { button, click, flush, renderApp, type Rendered, unmountAll, until } from './test/helpers';
import { setOnline } from './test/setup';
import { type Me, RIGHT_HELP, type Round, type RoundHive, type UserFeedType } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 16 November 2026, 10:00 local. */
const NOW = new Date('2026-11-16T09:00:00.000Z');
const DAY = 24 * 60 * 60_000;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

const TOM: Me = { ...ME, name: 'Tom Gartenfreund', rights: [RIGHT_HELP], account: 'sub-tom' };
const GINA: Me = { ...ME, name: 'Gina Gast', rights: [RIGHT_HELP], account: 'sub-gina' };

/** The feed type of Anna, the keeper of Garten. */
const ANNAS_FEED: UserFeedType = { id: 'ft-anna', label: 'Annas Zuckerteig', form: 'FONDANT', density: null, sugarContent: 70, archived: false };

function roundHive(over: Partial<RoundHive> & Pick<RoundHive, 'id' | 'name'>): RoundHive {
  return { status: 'ok', alerts: [], last: null, lastFeeding: null, lastTreatment: null, openInspectionId: null, doneInspectionId: null, ...over };
}

const ROUND: Round = { apiary: { id: 'a1', name: 'Garten' }, hives: [roundHive({ id: 'h1', name: 'Volk 1' })] };

/** The module as Tom reaches it: Garten as EDITOR, Waldrand as VIEWER, both Anna's. */
function asTom(): FakeServer {
  const server = new FakeServer().install();
  server.me = { ...TOM };
  server.apiaries = [
    apiary({ id: 'a1', name: 'Garten', role: 'EDITOR', isShared: true, ownerName: 'Anna Imkerin' }),
    apiary({ id: 'a2', name: 'Waldrand', role: 'VIEWER', isShared: true, ownerName: 'Anna Imkerin' }),
  ];
  server.hives = [hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' }), hive({ id: 'h2', name: 'Volk 2', apiaryId: 'a2' })];
  server.inspections = [
    inspection({ id: 'i1', hiveId: 'h1', date: '2026-11-16T10:00:00.000Z', isAllDay: true, status: 'SCHEDULED' }),
    inspection({ id: 'i2', hiveId: 'h2', date: '2026-11-16T10:00:00.000Z', isAllDay: true, status: 'SCHEDULED' }),
  ];
  server.rounds = { a1: ROUND };
  server.feedTypes = [{ ...ANNAS_FEED }];
  return server;
}

/** The module as Gina reaches it: nothing is shared with her. */
function asGina(): FakeServer {
  const server = new FakeServer().install();
  server.me = { ...GINA };
  return server;
}

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** Keys of the snapshots of an apiary (round:, hives:, plan:, insp:, feed:, treat:). */
const keysOf = async (apiaryId: string) => (await snapshotKeys()).filter((k) => k.endsWith(`:${apiaryId}`)).sort();
const feedTypeCalls = (server: FakeServer) => server.calls().filter((c) => c.includes('/api/users/feed-types'));

/** Tom at the start, with network until the snapshots of Garten are there. */
async function tomStarts(): Promise<{ server: FakeServer; app: Rendered }> {
  const server = asTom();
  const app = await renderApp({ path: '/' });
  await until(async () => (await keysOf('a1')).length === 6);
  return { server, app };
}

/** Tom starts the round of Garten from "Heute" and saves a quick check of Volk 1 without network. */
async function quickCheckOffline(app: Rendered) {
  await click(button(app.container, de.today.round));
  await until(() => app.text().includes('Runde: Garten'));
  setOnline(false);
  await click(button(app.container, 'Schnellkontrolle'));
  await click(button(dialog(), 'Ruhig'));
  await click([...dialog().querySelectorAll<HTMLButtonElement>('button[type="submit"]')][0]!);
  await until(() => app.text().includes('Ohne Netz gespeichert: Schnellkontrolle Volk 1.'));
  expect((await listCommands()).map((e) => e.kind)).toEqual(['quickCheck.create']);
}

describe('refreshRounds with guest rights', () => {
  it('keeps round, hives, plans, inspections and the keeper\'s feed types and treatment products of EDITOR apiaries, nothing of VIEWER ones', async () => {
    const { server } = await tomStarts();
    expect(await keysOf('a1')).toEqual(['feed:a1', 'hives:a1', 'insp:a1', 'plan:a1', 'round:a1', 'treat:a1']);
    expect(await keysOf('a2')).toEqual([]);
    expect((await getSnapshot<UserFeedType[]>('feed:a1'))?.data.map((f) => f.label)).toEqual(['Annas Zuckerteig']);
    expect((await getSnapshot<{ id: string }[]>('plan:a1'))?.data.map((p) => p.id)).toEqual(['i1']);
    // Only ever for one apiary: without apiaryId the module answers 403 to the help right alone.
    expect(feedTypeCalls(server)).toEqual(['GET /api/users/feed-types?apiaryId=a1']);
  });
});

describe('two guests on one phone', () => {
  it('Gina sees neither Tom\'s entry nor his snapshots, and nothing goes with her session', async () => {
    const { app } = await tomStarts();
    await quickCheckOffline(app);
    await click(button(app.container, 'Später'));
    unmountAll();

    // Tom signed out without network; Gina signs in on the same phone.
    setOnline(true);
    const gina = asGina();
    const second = await renderApp({ path: '/' });
    await until(() => second.text().includes(de.foreignEntries.title));
    expect(second.text()).toContain('Auf diesem Gerät wartet 1 nicht übertragener Eintrag');
    for (const word of ['Garten', 'Volk 1', 'Schnellkontrolle', 'Anna Imkerin', 'Tom']) expect(second.text()).not.toContain(word);
    expect(second.container.querySelector('vos-nav')).toBeNull();
    await second.go('/apiaries');
    expect(second.text()).toContain(de.foreignEntries.title);
    expect(second.text()).not.toContain('Garten');
    for (let i = 0; i < 5; i++) await flush();
    expect(gina.sent).toEqual([]);
    expect(gina.calls().filter((c) => !c.startsWith('GET /api/me'))).toEqual([]);
    expect(queueState().own).toBe(false);
    // Kept for Tom, untouched.
    expect(await listCommands()).toHaveLength(1);
    expect(await keysOf('a1')).toContain('round:a1');
    unmountAll();

    // Tom signs in again on day 13: the entry goes, with his account.
    vi.setSystemTime(new Date(NOW.getTime() + 13 * DAY));
    const tom = asTom();
    await renderApp({ path: '/' });
    await until(async () => (await listCommands()).length === 0);
    expect(tom.sent.map((s) => `${s.method} ${s.path}`)).toEqual(['POST /api/quick-checks']);
    expect(tom.accounts()).toEqual(['sub-tom']);
    expect(tom.quickChecks).toHaveLength(1);
  });

  it('once Tom\'s entry went out, Gina finds his snapshots gone and sees only her own empty start', async () => {
    const { app, server } = await tomStarts();
    await quickCheckOffline(app);
    await click(button(app.container, 'Später'));
    setOnline(true);
    await until(async () => (await listCommands()).length === 0);
    expect(server.quickChecks).toHaveLength(1);
    unmountAll();

    const gina = asGina();
    const second = await renderApp({ path: '/' });
    await until(() => second.text().includes(de.today.empty));
    expect(await keysOf('a1')).toEqual([]);
    expect(second.text()).not.toContain('Garten');
    expect(gina.sent).toEqual([]);
  });

  it('after 14 days the entry is dropped and never sent', async () => {
    const { app } = await tomStarts();
    await quickCheckOffline(app);
    unmountAll();
    setOnline(true);

    vi.setSystemTime(new Date(NOW.getTime() + 14 * DAY + 60_000));
    const tom = asTom();
    const again = await renderApp({ path: '/' });
    await until(() => again.text().includes(de.today.round));
    for (let i = 0; i < 5; i++) await flush();
    expect(await listCommands()).toEqual([]);
    expect(tom.sent).toEqual([]);
    expect(again.text()).not.toContain('noch nicht gesendet');
  });
});
