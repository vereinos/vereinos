// What the app keeps to start without network (2g-i): the bound account and
// its rights (meta), and snapshots of the apiaries (ID, name, role) and of
// their rounds. Never coordinates, place or notes; only the server decides
// on rights, the stored ones only steer what the UI offers.
import { type ApiaryList, type ApiaryRole, type Me, type OfflineApiary, RIGHT_WRITE, type Round, type RoundHive } from '@/types';
import { localDay } from './format';
import { clearAll, getMeta, getSnapshot, putMeta, putSnapshot, refreshQueue, removeSnapshot, SNAPSHOT_MAX_AGE_MS, snapshotKeys, withSyncLock } from './queue';

const APIARIES = 'apiaries';
const roundKey = (apiaryId: string) => `round:${apiaryId}`;
/** Rounds of at most this many apiaries go into the snapshot … */
export const MAX_ROUNDS = 20;
/** … and at most this often (besides each time a round is opened). */
export const ROUNDS_EVERY_MS = 15 * 60 * 1000;

type StoredApiary = Pick<OfflineApiary, 'id' | 'name' | 'role'>;

/**
 * After a successful /api/me: another account than the stored one empties
 * the whole database first, then the account and rights are kept. This
 * waits for a run of another tab (the lock of lib/sync.ts), so that run
 * cannot write an entry of the previous person back afterwards. Returns
 * false only when IndexedDB failed; then nothing may be sent.
 */
export async function bindAccount(me: Me, now = new Date()): Promise<boolean> {
  try {
    await withSyncLock(async () => {
      const meta = await getMeta();
      const account = me.account ?? '';
      if (meta && meta.account !== account) await clearAll();
      await putMeta({ key: 'me', account, rights: [...me.rights], at: now.toISOString(), roundsAt: meta?.account === account ? meta.roundsAt : undefined });
    });
    await refreshQueue();
    return true;
  } catch {
    return false;
  }
}

/** /api/me without network: rights from meta, no name, no core address (no top bar). */
export async function offlineMe(): Promise<Me | null> {
  const meta = await getMeta();
  if (!meta) return null;
  return { name: '', rights: [...meta.rights], coreUrl: '', account: meta.account, offlineAt: meta.at };
}

const editable = (role: ApiaryRole) => role === 'OWNER' || role === 'EDITOR';

/** Keeps ID, name and role of each apiary; rounds of apiaries no longer listed go. */
export async function saveApiaries(list: ApiaryList, now = new Date()): Promise<void> {
  const apiaries: StoredApiary[] = list.apiaries.map(({ id, name, role }) => ({ id, name, role }));
  await putSnapshot({ key: APIARIES, at: now.toISOString(), data: apiaries });
  const listed = new Set(apiaries.map((a) => roundKey(a.id)));
  for (const key of await snapshotKeys()) if (key.startsWith('round:') && !listed.has(key)) await removeSnapshot(key);
}

/**
 * A snapshot younger than 7 days. Older ones go at the start and before a
 * run; this keeps them from showing when neither happened yet.
 */
async function freshSnapshot<T>(key: string, now: Date) {
  const snap = await getSnapshot<T>(key);
  if (!snap) return undefined;
  const age = now.getTime() - Date.parse(snap.at);
  return age <= SNAPSHOT_MAX_AGE_MS ? snap : undefined;
}

export async function offlineApiaries(now = new Date()): Promise<ApiaryList | null> {
  const snap = await freshSnapshot<StoredApiary[]>(APIARIES, now);
  if (!snap) return null;
  const apiaries = [];
  for (const a of snap.data) apiaries.push({ ...a, round: (await freshSnapshot(roundKey(a.id), now)) !== undefined });
  return { apiaries: [], pendingMemberships: 0, offline: { at: snap.at, apiaries } };
}

/** An apiary from the snapshot: name and role, the rest empty (the page shows only those). */
export async function offlineApiary(id: string, now = new Date()) {
  const list = await offlineApiaries(now);
  const a = list?.offline?.apiaries.find((x) => x.id === id);
  if (!list?.offline || !a) return null;
  return {
    id: a.id,
    name: a.name,
    role: a.role,
    location: null,
    latitude: null,
    longitude: null,
    settings: { inspectionType: 'data_driven' as const },
    hiveCount: 0,
    isShared: false,
    offline: { at: list.offline.at, round: a.round },
  };
}

/** Only the fields the round shows, so nothing else of the module ever lands here. */
function roundOnly(round: Round): Round {
  return {
    apiary: { id: round.apiary.id, name: round.apiary.name },
    hives: round.hives.map(
      (h): RoundHive => ({
        id: h.id,
        name: h.name,
        status: h.status,
        alerts: [...h.alerts],
        last: h.last && {
          date: h.last.date,
          queenSeen: h.last.queenSeen,
          eggs: h.last.eggs,
          queenCells: h.last.queenCells,
          temperament: h.last.temperament,
          broodFrames: h.last.broodFrames,
          storesFrames: h.last.storesFrames,
        },
        lastFeeding: h.lastFeeding,
        lastTreatment: h.lastTreatment,
        openInspectionId: h.openInspectionId,
        doneInspectionId: h.doneInspectionId,
      }),
    ),
  };
}

export async function saveRound(round: Round, now = new Date()): Promise<void> {
  await putSnapshot({ key: roundKey(round.apiary.id), at: now.toISOString(), data: roundOnly(round) });
}

/** The round from the snapshot; from another day of the device nothing counts as done today. */
export async function offlineRound(apiaryId: string, now = new Date()): Promise<Round | null> {
  const snap = await freshSnapshot<Round>(roundKey(apiaryId), now);
  if (!snap) return null;
  const today = localDay(snap.at) === localDay(now.toISOString());
  return {
    ...snap.data,
    hives: snap.data.hives.map((h) => (today ? h : { ...h, doneInspectionId: null })),
    offlineAt: snap.at,
  };
}

/**
 * After the apiaries loaded: the rounds of up to 20 apiaries the person may
 * inspect, at most every 15 minutes. Failures leave the old snapshots.
 */
export async function refreshRounds(list: ApiaryList, load: (apiaryId: string) => Promise<Round>, now = new Date()): Promise<void> {
  try {
    const meta = await getMeta();
    if (!meta || !meta.rights.includes(RIGHT_WRITE)) return;
    if (meta.roundsAt !== undefined && now.getTime() - meta.roundsAt < ROUNDS_EVERY_MS) return;
    await putMeta({ ...meta, roundsAt: now.getTime() });
    for (const a of list.apiaries.filter((x) => editable(x.role)).slice(0, MAX_ROUNDS)) {
      try {
        await saveRound(await load(a.id), now);
      } catch {
        return;
      }
    }
  } catch {
    // without IndexedDB nothing is kept
  }
}
