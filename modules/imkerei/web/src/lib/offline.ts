// What the app keeps to start without network (2g-i): the bound account and
// its rights (meta), and snapshots of the apiaries (ID, name, role) and of
// their rounds. Never coordinates or place, and notes only of the latest
// inspections of each hive, to edit them without network (insp:), and of
// the open plans, to record them without network (plan:; decisions of
// 2026-11-03); never authors. Only the server decides on rights, the
// stored ones only steer what the UI offers.
import {
  type ApiaryList,
  type Batch,
  type Hive,
  type Inspection,
  type Me,
  type OfflineApiary,
  type Round,
  type RoundHive,
  type SaleProduct,
  type TreatmentProduct,
  type UserFeedType,
  keeperProducts,
} from '@/types';
import { batchOnly, projectBatch, type StoredBatch } from './batch-local';
import { localDay } from './format';
import { frequencyOf } from './schedule';
import { inspKey, type StoredInspection, storedOnly } from './insp-local';
import {
  batchGroup,
  batchKey,
  clearAll,
  getMeta,
  getSnapshot,
  groupOf,
  listCommands,
  putMeta,
  putSnapshot,
  readGroup,
  refreshQueue,
  removeSnapshot,
  SNAPSHOT_MAX_AGE_MS,
  snapshotKeys,
  updateSnapshot,
  withSyncLock,
} from './queue';
import { canEditAt, mayEdit } from './rights';
import { accountUnbound, boundAccount } from './sync';

const APIARIES = 'apiaries';
const roundKey = (apiaryId: string) => `round:${apiaryId}`;
const hivesKey = (apiaryId: string) => `hives:${apiaryId}`;
export const plansKey = (apiaryId: string) => `plan:${apiaryId}`;
export { inspKey };
export const feedKey = (apiaryId: string) => `feed:${apiaryId}`;
export const treatKey = (apiaryId: string) => `treat:${apiaryId}`;
/** Of each hive the newest completed inspections, at most this many … */
export const INSPECTIONS_PER_HIVE = 3;
/** … from this many days back … */
export const INSPECTION_DAYS = 90;
/** … and at most this many of an apiary. */
export const MAX_INSPECTIONS = 300;
/** At most this many planned inspections of an apiary are kept, the oldest first. */
export const MAX_PLANS = 100;
/** At most this many open batch inspections are kept, the newest first. */
export const MAX_BATCHES = 50;
/** Rounds of at most this many apiaries go into the snapshot … */
export const MAX_ROUNDS = 20;
/** … and at most this often (besides each time a round is opened). */
export const ROUNDS_EVERY_MS = 15 * 60 * 1000;

type StoredApiary = Pick<OfflineApiary, 'id' | 'name' | 'role'>;

/** What bindAccount found: the store is this account's, holds entries of another one, or IndexedDB failed. */
export type Binding = { state: 'bound' } | { state: 'foreign'; count: number } | { state: 'failed' };

/**
 * A tab that is not bound yet (started without network) works for the
 * account in meta until /api/me answers; settling that still under the lock
 * keeps a write waiting for it off the entries of the previous person. A tab
 * already bound keeps its binding until its own caller decides.
 */
function unboundUnderLock(): void {
  if (boundAccount() === null) accountUnbound();
}

/**
 * After a successful /api/me. Another account than the stored one with
 * entries waiting (2g-ii-e): nothing changes, not even meta, and the result
 * is 'foreign' with their number; the person decides (discardForeign).
 * Another account with snapshots only empties the store, as they are only
 * copies of the server. Then the account and rights are kept. This waits
 * for a run of another tab (the lock of lib/sync.ts), so that run cannot
 * write an entry of the previous person back afterwards. 'failed' only when
 * IndexedDB failed; then nothing may be sent. On 'foreign' and 'failed' a
 * tab not bound yet counts as unbound before the lock is freed.
 */
export async function bindAccount(me: Me, now = new Date()): Promise<Binding> {
  let result: Binding = { state: 'bound' };
  try {
    await withSyncLock(async () => {
      try {
        const meta = await getMeta();
        const account = me.account ?? '';
        if (meta && meta.account !== account) {
          const count = (await listCommands()).length;
          if (count > 0) {
            result = { state: 'foreign', count };
            unboundUnderLock();
            return;
          }
          await clearAll();
        }
        await putMeta({ key: 'me', account, rights: [...me.rights], at: now.toISOString(), roundsAt: meta?.account === account ? meta.roundsAt : undefined });
      } catch (err) {
        unboundUnderLock();
        throw err;
      }
    });
    await refreshQueue();
    return result;
  } catch {
    return { state: 'failed' };
  }
}

/**
 * "Einträge verwerfen und fortfahren": the entries of the previous account
 * and every snapshot go, then the store is this account's. Counted anew
 * under the lock: when another tab bound this account meanwhile, the
 * entries there are this account's own and stay. Returns how many went.
 */
export async function discardForeign(me: Me, now = new Date()): Promise<number> {
  let count = 0;
  try {
    await withSyncLock(async () => {
      const meta = await getMeta();
      const account = me.account ?? '';
      if (meta?.account === account) return;
      count = (await listCommands()).length;
      await clearAll();
      await putMeta({ key: 'me', account, rights: [...me.rights], at: now.toISOString() });
    });
  } finally {
    // Also after a failed putMeta: the entries are gone already.
    await refreshQueue();
  }
  return count;
}

/** /api/me without network: rights from meta, no name, no core address (no top bar). */
export async function offlineMe(): Promise<Me | null> {
  const meta = await getMeta();
  if (!meta) return null;
  return { name: '', rights: [...meta.rights], coreUrl: '', account: meta.account, offlineAt: meta.at };
}

/**
 * Whether this tab may write snapshots: it bound an account and the store
 * is that account's. While another account's entries wait undecided
 * (bindAccount 'foreign'), meta still names the previous person; data
 * loaded with the session of the new one must not land there, and a tab
 * not bound (yet) writes nothing either.
 */
async function ownStore(): Promise<boolean> {
  const bound = boundAccount();
  return bound !== null && (await getMeta())?.account === bound;
}

/**
 * Keeps ID, name and role of each apiary; rounds, hives, plans, inspections,
 * feed types and batch bases (while their group is empty) of apiaries no
 * longer listed go.
 */
export async function saveApiaries(list: ApiaryList, now = new Date()): Promise<void> {
  if (!(await ownStore())) return;
  const apiaries: StoredApiary[] = list.apiaries.map(({ id, name, role }) => ({ id, name, role }));
  await putSnapshot({ key: APIARIES, at: now.toISOString(), data: apiaries });
  const listed = new Set(apiaries.flatMap((a) => [roundKey(a.id), hivesKey(a.id), plansKey(a.id), inspKey(a.id), feedKey(a.id)]));
  // The treatment products stay only where the person may still write.
  const rights = (await getMeta())?.rights ?? [];
  for (const a of apiaries) if (canEditAt(rights, a.role)) listed.add(treatKey(a.id));
  const ids = new Set(apiaries.map((a) => a.id));
  let busy: Set<string> | undefined;
  for (const key of await snapshotKeys()) {
    if (/^(round|hives|plan|insp|feed|treat):/.test(key) && !listed.has(key)) await removeSnapshot(key);
    if (!key.startsWith('batch:')) continue;
    const snap = await getSnapshot<StoredBatch>(key);
    if (!snap || ids.has(snap.data.apiaryId)) continue;
    // A base whose group waits stays until the next list after the run.
    busy ??= await busyGroups();
    if (!busy.has(key)) await removeSnapshot(key);
  }
}

/**
 * The apiary is out of reach (left, share removed, deleted): it leaves the
 * apiaries snapshot, and its rounds, hives, plans, inspections and feed
 * types go, with its batch bases unless their group waits (as in
 * saveApiaries). The queue stays as it is.
 */
export async function forgetApiary(apiaryId: string): Promise<void> {
  if (!(await ownStore())) return;
  const list = await getSnapshot<StoredApiary[]>(APIARIES);
  if (list?.data.some((a) => a.id === apiaryId)) {
    await putSnapshot({ ...list, data: list.data.filter((a) => a.id !== apiaryId) });
  }
  for (const key of [roundKey, hivesKey, plansKey, inspKey, feedKey, treatKey].map((k) => k(apiaryId))) await removeSnapshot(key);
  let busy: Set<string> | undefined;
  for (const key of await snapshotKeys()) {
    if (!key.startsWith('batch:')) continue;
    const snap = await getSnapshot<StoredBatch>(key);
    if (snap?.data.apiaryId !== apiaryId) continue;
    busy ??= await busyGroups();
    if (!busy.has(key)) await removeSnapshot(key);
  }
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
  for (const a of snap.data) {
    apiaries.push({
      ...a,
      round: (await freshSnapshot(roundKey(a.id), now)) !== undefined,
      hives: (await freshSnapshot(hivesKey(a.id), now)) !== undefined,
    });
  }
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
    offline: { at: list.offline.at, round: a.round, hives: !!a.hives },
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
  if (!(await ownStore())) return;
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

/** What refreshRounds loads besides the round, each of an apiary. */
export interface RoundLoaders {
  hives?: (apiaryId: string) => Promise<Hive[]>;
  plans?: (apiaryId: string) => Promise<Inspection[]>;
  /** The completed inspections since the date given (INSPECTION_DAYS back). */
  inspections?: (apiaryId: string, since: Date) => Promise<Inspection[]>;
  feedTypes?: (apiaryId: string) => Promise<UserFeedType[]>;
  treatmentProducts?: (apiaryId: string) => Promise<TreatmentProduct[]>;
}

/** The day INSPECTION_DAYS before now: older inspections are not kept. */
export const inspectionsSince = (now: Date) => new Date(now.getTime() - INSPECTION_DAYS * 24 * 60 * 60 * 1000);

/**
 * After the apiaries loaded: the rounds, active hives, planned and latest
 * inspections and feed types of up to 20 apiaries the person may inspect,
 * at most every 15 minutes. Failures leave the old snapshots.
 */
export async function refreshRounds(
  list: ApiaryList,
  load: (apiaryId: string) => Promise<Round>,
  now = new Date(),
  loaders: RoundLoaders = {},
): Promise<void> {
  try {
    const meta = await getMeta();
    if (!meta || meta.account !== boundAccount() || !mayEdit(meta.rights)) return;
    if (meta.roundsAt !== undefined && now.getTime() - meta.roundsAt < ROUNDS_EVERY_MS) return;
    await putMeta({ ...meta, roundsAt: now.getTime() });
    for (const a of list.apiaries.filter((x) => canEditAt(meta.rights, x.role)).slice(0, MAX_ROUNDS)) {
      try {
        await saveRound(await load(a.id), now);
        if (loaders.hives) await saveHives(a.id, await loaders.hives(a.id), now);
        if (loaders.plans) await savePlans(a.id, await loaders.plans(a.id), now);
        if (loaders.inspections) await saveInspections(a.id, await loaders.inspections(a.id, inspectionsSince(now)), now);
        if (loaders.feedTypes) await saveFeedTypes(a.id, await loaders.feedTypes(a.id), now);
        if (loaders.treatmentProducts) await saveTreatmentProducts(a.id, a.role, await loaders.treatmentProducts(a.id), now);
      } catch {
        return;
      }
    }
  } catch {
    // without IndexedDB nothing is kept
  }
}

/**
 * A hive as hives:<apiaryId> keeps it: what the inspection form, the
 * layout and the suggestion of the next inspection need. The place is null
 * without one; snapshots from before the layout lack both keys, those from
 * before 2b-iii-c the frequency.
 */
export interface StoredHive extends Pick<Hive, 'id' | 'name' | 'status' | 'apiaryId' | 'inspectionType'> {
  positionRow?: number | null;
  positionCol?: number | null;
  frequencyDays?: number;
}

/** The active hives of an apiary (GET /api/hives?apiaryId=), only these fields. */
export async function saveHives(apiaryId: string, hives: Hive[], now = new Date()): Promise<void> {
  if (!(await ownStore())) return;
  const data: StoredHive[] = hives.map((h) => ({
    id: h.id,
    name: h.name,
    status: h.status,
    apiaryId: h.apiaryId,
    inspectionType: h.inspectionType,
    positionRow: h.positionRow ?? null,
    positionCol: h.positionCol ?? null,
    frequencyDays: frequencyOf(h),
  }));
  await putSnapshot({ key: hivesKey(apiaryId), at: now.toISOString(), data });
}

/**
 * A planned inspection as plan:<apiaryId> keeps it: when, which hive, its
 * notes (decision of 2026-11-03), when it changed last (ifUpdatedAt of
 * plan.record) and whether it has observations or actions (extra: the
 * form without network would replace them, so it is not offered). Plans
 * stored before 2g-ii-c-ii-b-ii lack the last three.
 */
export interface StoredPlan extends Pick<Inspection, 'id' | 'hiveId' | 'date' | 'isAllDay'> {
  notes?: string | null;
  updatedAt?: string;
  extra?: boolean;
}

/** A plan as the module sends it; observations and actions only count for extra. */
export type PlanSource = StoredPlan & Partial<Pick<Inspection, 'observations' | 'actions'>>;

const observed = (v: unknown) => v !== null && v !== undefined && !(Array.isArray(v) && v.length === 0);

/** Whether a plan has observations or actions. */
export const hasExtra = (p: Partial<Pick<Inspection, 'observations' | 'actions'>>) =>
  (p.actions?.length ?? 0) > 0 || Object.values(p.observations ?? {}).some(observed);

/** The planned inspections of an apiary (openOfApiary), only these fields, at most MAX_PLANS, the oldest first. */
export async function savePlans(apiaryId: string, list: PlanSource[], now = new Date()): Promise<void> {
  if (!(await ownStore())) return;
  const data: StoredPlan[] = [...list]
    .sort((a, b) => a.date.localeCompare(b.date))
    .slice(0, MAX_PLANS)
    .map((p) => ({
      id: p.id,
      hiveId: p.hiveId,
      date: p.date,
      isAllDay: p.isAllDay,
      notes: p.notes || null,
      ...(p.updatedAt === undefined ? {} : { updatedAt: p.updatedAt }),
      extra: p.extra === true || hasExtra(p),
    }));
  await putSnapshot({ key: plansKey(apiaryId), at: now.toISOString(), data });
}

/**
 * The latest completed inspections of an apiary for viewing and editing
 * them without network: of each hive the INSPECTIONS_PER_HIVE newest of the
 * last INSPECTION_DAYS days, at most MAX_INSPECTIONS, without authors.
 */
export async function saveInspections(apiaryId: string, list: Inspection[], now = new Date()): Promise<void> {
  if (!(await ownStore())) return;
  const since = inspectionsSince(now).getTime();
  const perHive = new Map<string, number>();
  const data: StoredInspection[] = [];
  for (const i of [...list].sort((a, b) => b.date.localeCompare(a.date) || b.id.localeCompare(a.id))) {
    if (i.status !== 'COMPLETED' || Date.parse(i.date) < since || data.length >= MAX_INSPECTIONS) continue;
    const n = perHive.get(i.hiveId) ?? 0;
    if (n >= INSPECTIONS_PER_HIVE) continue;
    perHive.set(i.hiveId, n + 1);
    data.push(storedOnly(i));
  }
  await putSnapshot({ key: inspKey(apiaryId), at: now.toISOString(), data });
}

/**
 * After the inspection was read anew ("Server-Stand übernehmen"): it
 * replaces the one in insp:, or goes when it is gone (null) or no longer
 * completed. Only where it is kept already.
 */
export async function refreshInspection(id: string, current: Inspection | null): Promise<void> {
  if (!(await ownStore())) return;
  for (const key of await snapshotKeys()) {
    if (!key.startsWith('insp:')) continue;
    const snap = await getSnapshot<StoredInspection[]>(key);
    if (!snap?.data.some((i) => i.id === id)) continue;
    const data = snap.data.flatMap((i) => (i.id !== id ? [i] : current?.status === 'COMPLETED' ? [storedOnly(current)] : []));
    await putSnapshot({ ...snap, data });
  }
}

/** The feed types usable at an apiary, archived ones too: an old feeding names them. */
export async function saveFeedTypes(apiaryId: string, list: UserFeedType[], now = new Date()): Promise<void> {
  if (!(await ownStore())) return;
  const data: UserFeedType[] = list.map((f) => ({
    id: f.id,
    label: f.label,
    form: f.form,
    density: f.density,
    sugarContent: f.sugarContent,
    archived: f.archived,
  }));
  await putSnapshot({ key: feedKey(apiaryId), at: now.toISOString(), data });
}

/** The feed types of an apiary from feed:<apiaryId>, null without a fresh snapshot. */
export async function offlineFeedTypes(apiaryId: string, now = new Date()): Promise<UserFeedType[] | null> {
  return (await freshSnapshot<UserFeedType[]>(feedKey(apiaryId), now))?.data ?? null;
}

/** A treatment product as treat:<apiaryId> keeps it: no stock, no lots. */
export interface StoredProduct {
  id: string;
  name: string;
  unit: string | null;
  withdrawalPeriodDays: number | null;
  /** Built in; else one of the keeper of the apiary. */
  builtIn: boolean;
}

/**
 * The products a treatment at the apiary may name (keeperProducts): the
 * built-in ones and the keeper's, with role the person's role there.
 */
export async function saveTreatmentProducts(apiaryId: string, role: string, list: TreatmentProduct[], now = new Date()): Promise<void> {
  if (!(await ownStore())) return;
  const { builtin, keeper } = keeperProducts(list, role !== 'OWNER');
  const data: StoredProduct[] = [...builtin, ...keeper].map((p) => ({
    id: p.id,
    name: p.name,
    unit: p.defaultUnit,
    withdrawalPeriodDays: p.withdrawalPeriodDays,
    builtIn: p.isBuiltIn,
  }));
  await putSnapshot({ key: treatKey(apiaryId), at: now.toISOString(), data });
}

/**
 * The products of treat:<apiaryId> as the dialog takes them, null without
 * a fresh snapshot. foreign as keeperProducts: the keeper's come back
 * without userId at someone else's apiary, with one at the own.
 */
export async function offlineTreatmentProducts(apiaryId: string, foreign: boolean, now = new Date()): Promise<TreatmentProduct[] | null> {
  const snap = await freshSnapshot<StoredProduct[]>(treatKey(apiaryId), now);
  if (!snap) return null;
  return snap.data.map((p) => ({
    id: p.id,
    userId: p.builtIn || foreign ? null : 'own',
    name: p.name,
    physicalForm: 'LIQUID',
    applicationMethod: null,
    defaultUnit: p.unit,
    density: null,
    withdrawalPeriodDays: p.withdrawalPeriodDays,
    isBuiltIn: p.builtIn,
    ingredients: [],
    createdAt: snap.at,
    updatedAt: snap.at,
  }));
}

/** The minimal hive of the snapshot: the stored fields, an empty score and when the snapshot was taken. */
function minimalHive(h: StoredHive, at: string): Hive {
  return {
    id: h.id,
    name: h.name,
    status: h.status,
    apiaryId: h.apiaryId,
    inspectionType: h.inspectionType,
    ...(typeof h.positionRow === 'number' ? { positionRow: h.positionRow } : {}),
    ...(typeof h.positionCol === 'number' ? { positionCol: h.positionCol } : {}),
    // calendarEnabled is not kept: without network the settings are only read, never sent back.
    ...(typeof h.frequencyDays === 'number' ? { settings: { inspection: { frequencyDays: h.frequencyDays, calendarEnabled: true } } } : {}),
    hiveScore: { overallScore: null, populationScore: null, storesScore: null, queenScore: null, warnings: [], confidence: 0 },
    lastInspectionWarnings: [],
    offlineAt: at,
  };
}

/** A minimal hive from hives:<apiaryId> for the form of a batch inspection, null if it is not there. */
export async function offlineHive(apiaryId: string, hiveId: string, now = new Date()): Promise<Hive | null> {
  const snap = await freshSnapshot<StoredHive[]>(hivesKey(apiaryId), now);
  const h = snap?.data.find((x) => x.id === hiveId);
  return snap && h ? minimalHive(h, snap.at) : null;
}

/** The hives of an apiary from hives:<apiaryId>, null without a fresh snapshot. */
export async function offlineHives(apiaryId: string, now = new Date()): Promise<{ at: string; hives: StoredHive[] } | null> {
  const snap = await freshSnapshot<StoredHive[]>(hivesKey(apiaryId), now);
  return snap ? { at: snap.at, hives: snap.data } : null;
}

/**
 * A hive of any fresh hives:* (one per listed apiary at most, see
 * saveApiaries), for its page and the form without network; null if no
 * snapshot has it.
 */
export async function offlineHiveById(hiveId: string, now = new Date()): Promise<Hive | null> {
  for (const key of await snapshotKeys()) {
    if (!key.startsWith('hives:')) continue;
    const snap = await freshSnapshot<StoredHive[]>(key, now);
    const h = snap?.data.find((x) => x.id === hiveId);
    if (snap && h) return minimalHive(h, snap.at);
  }
  return null;
}

const openStatus = (s: Batch['status']) => s === 'DRAFT' || s === 'IN_PROGRESS';

/** The groups with entries in the queue. */
async function busyGroups(): Promise<Set<string>> {
  return new Set((await listCommands()).map(groupOf));
}

/** Drops the oldest bases beyond MAX_BATCHES, never one whose group waits. */
async function capBatches(busy: Set<string>): Promise<void> {
  const stored: StoredBatch[] = [];
  for (const key of await snapshotKeys()) {
    if (!key.startsWith('batch:')) continue;
    const snap = await getSnapshot<StoredBatch>(key);
    if (snap) stored.push(snap.data);
  }
  stored.sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  for (const b of stored.slice(MAX_BATCHES)) if (!busy.has(batchGroup(b.id))) await removeSnapshot(batchKey(b.id));
}

/**
 * After GET /api/batch-inspections?apiaryId= went through: the open ones
 * become the base batch:<id> (only while their group is empty); bases of
 * the apiary no longer open or no longer listed go.
 */
export async function saveBatches(apiaryId: string, list: Batch[], now = new Date()): Promise<void> {
  if (!(await ownStore())) return;
  const busy = await busyGroups();
  const open = new Map(list.filter((b) => openStatus(b.status)).map((b) => [b.id, b]));
  for (const b of open.values()) {
    if (!busy.has(batchGroup(b.id))) await putSnapshot({ key: batchKey(b.id), at: now.toISOString(), data: batchOnly(b) });
  }
  for (const key of await snapshotKeys()) {
    if (!key.startsWith('batch:') || busy.has(key)) continue;
    const snap = await getSnapshot<StoredBatch>(key);
    if (snap && snap.data.apiaryId === apiaryId && !open.has(snap.data.id)) await removeSnapshot(key);
  }
  await capBatches(busy);
}

/** After GET /api/batch-inspections/{id}: as saveBatches for one. */
export async function saveBatch(b: Batch, now = new Date()): Promise<void> {
  if (!(await ownStore())) return;
  const busy = await busyGroups();
  if (busy.has(batchGroup(b.id))) return;
  if (!openStatus(b.status)) {
    await removeSnapshot(batchKey(b.id));
    return;
  }
  await putSnapshot({ key: batchKey(b.id), at: now.toISOString(), data: batchOnly(b) });
  await capBatches(busy);
}

/**
 * The batch on the device: its base with the waiting steps of its group.
 * pending says whether the group has entries; null without a base (or one
 * older than 7 days while nothing waits).
 */
export async function localBatch(id: string, now = new Date()): Promise<{ batch: Batch; pending: boolean } | null> {
  const { entries, snapshot } = await readGroup<StoredBatch>(batchGroup(id), batchKey(id));
  if (!snapshot) return null;
  if (entries.length === 0 && now.getTime() - Date.parse(snapshot.at) > SNAPSHOT_MAX_AGE_MS) return null;
  return { batch: projectBatch(snapshot.data, entries, now), pending: entries.length > 0 };
}

/** The batches of an apiary on the device, each with the waiting steps of its group, newest first. */
export async function localBatches(apiaryId: string, now = new Date()): Promise<{ batch: Batch; pending: boolean }[]> {
  const out = [];
  for (const key of await snapshotKeys()) {
    if (!key.startsWith('batch:')) continue;
    const local = await localBatch(key.slice('batch:'.length), now);
    if (local && local.batch.apiaryId === apiaryId) out.push(local);
  }
  return out.sort((a, b) => b.batch.createdAt.localeCompare(a.batch.createdAt));
}

/** The items of the quick sale (3e-ii): name, price, tax rate and stock, nothing about people. */
export const SALE_PRODUCTS = 'sales.products';

/** After GET /api/sales/products: only the fields the tiles show. */
export async function saveSaleProducts(list: SaleProduct[], now = new Date()): Promise<void> {
  if (!(await ownStore())) return;
  const data: SaleProduct[] = list.map((p) => ({
    itemId: p.itemId,
    name: p.name,
    category: p.category,
    unit: p.unit,
    quantity: p.quantity,
    salePriceCents: p.salePriceCents,
    vatRateBp: p.vatRateBp,
    vatRateDefault: p.vatRateDefault,
  }));
  await putSnapshot({ key: SALE_PRODUCTS, at: now.toISOString(), data });
}

/** The items of the quick sale from the device, null without a fresh snapshot. */
export async function offlineSaleProducts(now = new Date()): Promise<{ at: string; products: SaleProduct[] } | null> {
  const snap = await freshSnapshot<SaleProduct[]>(SALE_PRODUCTS, now);
  return snap ? { at: snap.at, products: snap.data } : null;
}

/** A sale went into the queue: the stock on the device goes down by it, so the tiles show what is left. */
export async function takeSaleProducts(counts: Readonly<Record<string, number>>): Promise<void> {
  if (!(await ownStore())) return;
  await updateSnapshot<SaleProduct[]>(SALE_PRODUCTS, (list) => list.map((p) => ({ ...p, quantity: p.quantity - (counts[p.itemId] ?? 0) })));
}
