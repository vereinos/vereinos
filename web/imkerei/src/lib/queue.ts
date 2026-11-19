// The offline queue (2g-i): commands of the round and quick checks that
// could not go out wait in IndexedDB "imkerei-offline" of the module's
// subdomain and go later with the same ID (lib/sync.ts). Besides them the
// database keeps what the app needs to start without network: the bound
// account and rights (meta) and snapshots of apiaries and rounds
// (lib/offline.ts). Only this device holds it; nothing of it goes to the
// console. A small wrapper, no library: three stores and a few calls.
import { useSyncExternalStore } from 'react';
import { deleteInspectionCommand, isEdit, queryOf, type SaveCommand, type SaveKind } from './save';

export const DB_NAME = 'imkerei-offline';
const DB_VERSION = 1;
export const MAX_ENTRIES = 200;
const DAY = 24 * 60 * 60 * 1000;
/** A command is dropped 14 days after its input (createdAt). */
export const ENTRY_MAX_AGE_MS = 14 * DAY;
/** A snapshot is dropped 7 days after it was stored. */
export const SNAPSHOT_MAX_AGE_MS = 7 * DAY;
/** The longest wait after a failed try (lib/sync.ts backoff). */
export const MAX_WAIT_MS = 10 * 60_000;

export const QUEUE_KINDS = [
  'inspection.create',
  'inspection.update',
  'inspection.delete',
  'quickCheck.create',
  'varroaCount.create',
  'batch.create',
  'batch.start',
  'batch.skip',
  'batch.leaveOut',
  'batch.inspect',
  'plan.create',
  'plan.reschedule',
  'plan.cancel',
  'plan.record',
  'sale.create',
  'action.create',
  'harvest.create',
] as const;
export type QueueKind = (typeof QUEUE_KINDS)[number];
export const queueable = (kind: SaveKind): kind is QueueKind => (QUEUE_KINDS as readonly string[]).includes(kind);

export type EntryState = 'waiting' | 'sending' | 'conflict';

/** What a refusal of a new action or harvest names: an unknown product, feed type or hive, or a clientId taken with other content. */
export type RefusalReason = 'unknownProduct' | 'unknownFeedType' | 'unknownHive' | 'clientIdReused';

/** What the queue page shows of an entry: names, never IDs. */
export interface QueueLabel {
  hiveName: string;
  apiaryName: string;
  /** For the steps of a batch inspection its name. */
  batchName?: string;
  /** For a sale of the quick sale: how many lines and the sum shown, never a customer. */
  sale?: { lines: number; totalCents: number };
}

/** A command as lib/save.ts built it, plus where it stands. */
export interface QueueEntry extends SaveCommand {
  kind: QueueKind;
  state: EntryState;
  /** The last answer of the module that was not success. */
  status?: number;
  /** For a refusal of a new action or harvest: what the module named (reasonOf of lib/sync.ts), never its text. */
  reason?: RefusalReason;
  label: QueueLabel;
  /** The hive of the entry; '' for create and start of a batch inspection. */
  hiveId: string;
  /**
   * Entries of one group go in their order; a conflict holds back the later
   * ones. batch:<id> for the steps of a batch inspection; without it the
   * hive is the group (entries of 2g-i).
   */
  group?: string;
  attempts: number;
  /** Epoch ms; before it a run leaves the entry (and all after it) waiting. */
  nextTryAt: number;
}

export interface Meta {
  key: 'me';
  account: string;
  rights: string[];
  /** When /api/me was seen last (ISO). */
  at: string;
  /** When the rounds were fetched for the snapshot last (epoch ms). */
  roundsAt?: number;
}

export interface Snapshot<T = unknown> {
  key: string;
  /** ISO instant it was stored. */
  at: string;
  data: T;
}

type StoreName = 'meta' | 'commands' | 'snapshots';
const STORES: StoreName[] = ['meta', 'commands', 'snapshots'];

/** The queue holds MAX_ENTRIES already. */
export class QueueFullError extends Error {
  constructor() {
    super('queue full');
  }
}

let opening: Promise<IDBDatabase | null> | null = null;

function open(): Promise<IDBDatabase | null> {
  return new Promise((resolve) => {
    let request: IDBOpenDBRequest;
    try {
      request = indexedDB.open(DB_NAME, DB_VERSION);
    } catch {
      // No IndexedDB (blocked, an old browser): the app works as before 2g.
      resolve(null);
      return;
    }
    request.onupgradeneeded = () => {
      const db = request.result;
      for (const name of STORES) if (!db.objectStoreNames.contains(name)) db.createObjectStore(name, { keyPath: name === 'commands' ? 'id' : 'key' });
    };
    request.onsuccess = () => {
      const db = request.result;
      db.onversionchange = () => {
        db.close();
        opening = null;
      };
      resolve(db);
    };
    request.onerror = () => resolve(null);
    request.onblocked = () => resolve(null);
  });
}

/** The database, opened once; null without IndexedDB. */
export function database(): Promise<IDBDatabase | null> {
  return (opening ??= open());
}

function result<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

function done(tx: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
    tx.onabort = () => reject(tx.error ?? new Error('aborted'));
  });
}

async function store(name: StoreName, mode: IDBTransactionMode): Promise<IDBObjectStore | null> {
  const db = await database();
  return db ? db.transaction(name, mode).objectStore(name) : null;
}

/** The group of an entry (QueueEntry.group). */
export const groupOf = (e: Pick<QueueEntry, 'group' | 'hiveId'>): string => e.group ?? e.hiveId;
export const batchGroup = (batchId: string) => `batch:${batchId}`;
/** The snapshot of the base; the same string as the group, which prune relies on. */
export const batchKey = (batchId: string) => `batch:${batchId}`;
/** The group of the harvest drafts of an apiary. */
export const harvestGroup = (apiaryId: string) => `harvest:${apiaryId}`;
/** The group of the sales of the quick sale: they go one after the other, by their input. */
export const SALE_GROUP = 'sale';

const byTime = (a: QueueEntry, b: QueueEntry) => a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id);

/** All entries, oldest input first. */
export async function listCommands(): Promise<QueueEntry[]> {
  const s = await store('commands', 'readonly');
  if (!s) return [];
  return ((await result(s.getAll())) as QueueEntry[]).sort(byTime);
}

/** The entries on the device are not this tab's (ownEntries): nothing was put in. */
export class ForeignQueueError extends Error {
  constructor() {
    super('foreign queue');
  }
}

/**
 * The only writer of the store commands but the cleanups (clearAll, prune,
 * initQueue). withOwnQueue hands it out under the lock and only while the
 * entries are this tab's, so no change of an entry skips the account check.
 */
export interface OwnQueue {
  /**
   * Puts cmd into the queue as it is; QueueFullError at MAX_ENTRIES. base is
   * the snapshot the steps of a batch inspection build on (lib/batch-local.ts),
   * kept in the same transaction unless one is there already: the stored one
   * is at least as new as what the page shows.
   */
  add(cmd: SaveCommand & { kind: QueueKind }, label: QueueLabel, hiveId: string, options?: { group?: string; base?: Snapshot }): Promise<QueueEntry>;
  /**
   * Writes the new state of an entry, only if it is still there (another
   * tab may have emptied the queue meanwhile); false if it is gone.
   */
  update(entry: QueueEntry): Promise<boolean>;
  remove(id: string): Promise<void>;
  /** Removes the entries ids in one transaction. */
  removeMany(ids: string[]): Promise<void>;
  /**
   * Removes entry id and, in the same transaction, changes the snapshot key
   * with change (a step that went through lands in its base, so the view
   * does not jump back). Without the snapshot only the entry goes.
   */
  removeInto<T>(id: string, key: string, change: (data: T) => T): Promise<void>;
  /** Removes every entry of group and the snapshots keys, in one transaction ("Verwerfen" of a create). */
  removeGroup(group: string, keys?: string[]): Promise<void>;
}

const ownWriter: OwnQueue = {
  async add(cmd, label, hiveId, { group, base } = {}) {
    const db = await database();
    if (!db) throw new Error('no queue');
    const entry: QueueEntry = { ...cmd, state: 'waiting', label, hiveId, ...(group === undefined ? {} : { group }), attempts: 0, nextTryAt: 0 };
    const tx = db.transaction(['commands', 'snapshots'], 'readwrite');
    const s = tx.objectStore('commands');
    let full = false;
    const count = s.count();
    count.onsuccess = () => {
      if (count.result >= MAX_ENTRIES) {
        full = true;
        tx.abort();
        return;
      }
      s.put(entry);
      if (!base) return;
      const snapshots = tx.objectStore('snapshots');
      const there = snapshots.getKey(base.key);
      there.onsuccess = () => {
        if (there.result === undefined) snapshots.put(base);
      };
    };
    try {
      await done(tx);
    } catch (e) {
      if (full) throw new QueueFullError();
      throw e;
    }
    return entry;
  },

  async update(entry) {
    const db = await database();
    if (!db) return false;
    const tx = db.transaction('commands', 'readwrite');
    const s = tx.objectStore('commands');
    let found = false;
    const key = s.getKey(entry.id);
    key.onsuccess = () => {
      if (key.result === undefined) return;
      found = true;
      s.put(entry);
    };
    await done(tx);
    return found;
  },

  remove(id) {
    return ownWriter.removeMany([id]);
  },

  async removeMany(ids) {
    if (ids.length === 0) return;
    const db = await database();
    if (!db) return;
    const tx = db.transaction('commands', 'readwrite');
    for (const id of ids) tx.objectStore('commands').delete(id);
    await done(tx);
  },

  async removeInto<T>(id: string, key: string, change: (data: T) => T) {
    const db = await database();
    if (!db) return;
    const tx = db.transaction(['commands', 'snapshots'], 'readwrite');
    tx.objectStore('commands').delete(id);
    const snapshots = tx.objectStore('snapshots');
    const snap = snapshots.get(key);
    snap.onsuccess = () => {
      const s = snap.result as Snapshot<T> | undefined;
      if (s) snapshots.put({ ...s, data: change(s.data) });
    };
    await done(tx);
  },

  async removeGroup(group, keys = []) {
    const db = await database();
    if (!db) return;
    const tx = db.transaction(['commands', 'snapshots'], 'readwrite');
    const commands = tx.objectStore('commands');
    const all = commands.getAll();
    all.onsuccess = () => {
      for (const e of all.result as QueueEntry[]) if (groupOf(e) === group) commands.delete(e.id);
    };
    for (const key of keys) tx.objectStore('snapshots').delete(key);
    await done(tx);
  },
};

/**
 * The one way to change entries: fn gets the writer under the lock
 * SYNC_LOCK, and only while the entries are this tab's (ownEntries);
 * otherwise nothing changes and the answer is 'foreign'. With ifAvailable
 * fn is left out (undefined) while another tab holds the lock. Web Locks
 * are not reentrant: nothing in fn takes the lock again, so refreshQueue
 * and syncNow come after it.
 */
export function withOwnQueue<T>(fn: (q: OwnQueue) => Promise<T>): Promise<T | 'foreign'>;
export function withOwnQueue(fn: (q: OwnQueue) => Promise<void>, options: { ifAvailable: boolean }): Promise<void | 'foreign'>;
export async function withOwnQueue<T>(fn: (q: OwnQueue) => Promise<T>, { ifAvailable = false } = {}): Promise<T | 'foreign' | undefined> {
  return withSyncLock<T | 'foreign'>(async () => ((await ownEntries()) ? fn(ownWriter) : 'foreign'), { ifAvailable });
}

/**
 * Puts cmd into the queue as it is (OwnQueue.add); QueueFullError at
 * MAX_ENTRIES, ForeignQueueError when the entries are not this tab's.
 */
export async function enqueue(
  cmd: SaveCommand & { kind: QueueKind },
  label: QueueLabel,
  hiveId: string,
  options: { group?: string; base?: Snapshot } = {},
): Promise<QueueEntry> {
  const entry = await withOwnQueue((q) => q.add(cmd, label, hiveId, options));
  if (entry === 'foreign') throw new ForeignQueueError();
  await refreshQueue();
  return entry;
}

/** A waiting entry the next input of the same inspection replaces: an edit, or a planned inspection recorded offline. */
const replaces = (e: Pick<QueueEntry, 'kind' | 'body' | 'path'>, cmd: Pick<SaveCommand, 'kind' | 'body' | 'path'>) =>
  e.path === cmd.path && (cmd.kind === 'plan.record' ? e.kind === 'plan.record' : isEdit(e));

const PRECONDITIONS = ['ifOpen', 'ifUpdatedAt'];

/** The preconditions of a body (keep true) or the rest of it (keep false). */
const split = (body: Record<string, unknown>, keep: boolean) =>
  Object.fromEntries(Object.entries(body).filter(([k, v]) => v !== undefined && PRECONDITIONS.includes(k) === keep));

/**
 * An edit of an inspection (2g-ii-c-ii-a), or a planned inspection
 * recorded offline (plan.record): while one of the same inspection waits,
 * the new one replaces its body and keeps its preconditions (ifUpdatedAt,
 * ifOpen), as a second PATCH on the same base would fail on the first;
 * fields the new input leaves out stay as the first one set them. Else it
 * goes in like enqueue. 'conflict' when the module refused the waiting
 * one, 'foreign' when the entries are not this tab's: then nothing
 * changes. Under the lock, so no run sends the entry meanwhile.
 */
export async function replaceOrAdd(
  cmd: SaveCommand & { kind: QueueKind },
  label: QueueLabel,
  hiveId: string,
  options: { group?: string } = {},
): Promise<'added' | 'replaced' | 'conflict' | 'foreign'> {
  const outcome = await withOwnQueue(async (q): Promise<'added' | 'replaced' | 'conflict'> => {
    const before = (await listCommands()).filter((e) => replaces(e, cmd)).pop();
    if (before?.state === 'conflict') return 'conflict';
    // The waiting entry keeps its preconditions: the new input starts from the same base.
    const body = { ...split(before?.body ?? {}, false), ...split(cmd.body, false), ...split(before?.body ?? {}, true) };
    if (before && (await q.update({ ...before, body, label }))) return 'replaced';
    await q.add(cmd, label, hiveId, options);
    return 'added';
  });
  if (outcome === 'added' || outcome === 'replaced') await refreshQueue();
  return outcome;
}

/**
 * An edit of a new inspection that was not sent yet (2g-ii-c-ii-b-i): its
 * waiting inspection.create takes the new body, keeping its own id and
 * hive, so exactly one POST goes with the last input and a repeat stays
 * the same record. ID, createdAt, group and place in the order stay.
 * 'conflict' when the module refused it (nothing changes), 'gone' when it
 * went through or was discarded meanwhile, 'foreign' when the entries are
 * not this tab's (ownEntries; nothing changes). Under the lock, so no run
 * sends the entry while it changes.
 */
export type ReplaceOutcome = 'replaced' | 'conflict' | 'gone' | 'foreign';

export async function replaceCreate(id: string, body: Record<string, unknown>, label: QueueLabel): Promise<ReplaceOutcome> {
  const outcome = await withOwnQueue(async (q): Promise<ReplaceOutcome> => {
    const before = (await listCommands()).find((e) => e.kind === 'inspection.create' && e.body.id === id);
    if (!before) return 'gone';
    // No run sends while the lock is held: 'sending' is only left by a closed tab and waits again.
    if (before.state === 'conflict') return 'conflict';
    return (await q.update({ ...before, body: { ...body, id, hiveId: before.body.hiveId }, label })) ? 'replaced' : 'gone';
  });
  if (outcome === 'replaced') await refreshQueue();
  return outcome;
}

/** The record in the path of a PATCH or DELETE, without the query. */
const pathTarget = (path: string) => decodeURIComponent(path.split('?')[0]!.split('/').pop() ?? '');

/** The group of the edits and the delete of an existing inspection. */
export const editGroup = (inspectionId: string) => `edit:${inspectionId}`;

/** The waiting inspection.delete of inspection id. */
export const isDeleteOf = (e: Pick<QueueEntry, 'kind' | 'path'>, id: string) => e.kind === 'inspection.delete' && pathTarget(e.path) === id;

/** The ifUpdatedAt of a delete, from its path. */
export const deleteBase = (e: Pick<QueueEntry, 'path'>) => queryOf(e.path).get('ifUpdatedAt') ?? undefined;

/**
 * What queueDelete did: 'discarded' a new inspection that was not sent
 * (its inspection.create and the updates of the round on it went, no
 * request), 'queued' an inspection.delete waits (a waiting edit of it
 * went), 'blocked' an entry of it is being sent or was refused, a new one
 * went out before without an answer (it may exist on the module), or no
 * base is known: nothing changed. 'foreign' when the entries are not this
 * tab's (ownEntries): nothing changed either.
 */
export type DeleteOutcome = 'discarded' | 'queued' | 'blocked' | 'foreign';

/**
 * Deleting an inspection without network (2g-ii-c-ii-b-iii), under the
 * lock, so no run sends meanwhile. Only while the entries are this tab's:
 * another person's edit is neither dropped nor followed by a delete in
 * their name. A new one whose inspection.create waits and was never sent
 * goes with its updates; an existing one gets an
 * inspection.delete in its group edit:<id>, after a waiting edit is
 * dropped, with the base of that edit (else updatedAt) as ifUpdatedAt.
 * commandId keeps the id of a command that went out without an answer.
 */
export async function queueDelete(
  inspectionId: string,
  { updatedAt, revertFrames, label, hiveId, commandId }: { updatedAt?: string; revertFrames: boolean; label: QueueLabel; hiveId: string; commandId?: string },
): Promise<DeleteOutcome> {
  const outcome = await withOwnQueue(async (q): Promise<DeleteOutcome> => {
    const entries = await listCommands();
    const open = (list: QueueEntry[]) => list.every((e) => e.state === 'waiting');
    const create = entries.find((e) => e.kind === 'inspection.create' && e.body.id === inspectionId);
    if (create) {
      const updates = entries.filter((e) => e.kind === 'inspection.update' && pathTarget(e.path) === inspectionId);
      // Sent before without an answer: it may exist on the module, so dropping it would not delete it.
      if (!open([create, ...updates]) || create.attempts > 0) return 'blocked';
      await q.removeMany([create, ...updates].map((e) => e.id));
      return 'discarded';
    }
    const waiting = entries.find((e) => isDeleteOf(e, inspectionId));
    if (waiting) return waiting.state === 'waiting' ? 'queued' : 'blocked';
    const edits = entries.filter((e) => isEdit(e) && pathTarget(e.path) === inspectionId);
    if (!open(edits)) return 'blocked';
    const base = (edits[0]?.body.ifUpdatedAt as string | undefined) ?? updatedAt;
    if (base === undefined) return 'blocked';
    await q.removeMany(edits.map((e) => e.id));
    const cmd = deleteInspectionCommand(inspectionId, { revertFrames, ifUpdatedAt: base }, commandId);
    await q.add({ ...cmd, kind: 'inspection.delete' }, label, hiveId, { group: editGroup(inspectionId) });
    return 'queued';
  });
  await refreshQueue();
  return outcome;
}

/** What undoDelete did: 'undone', 'gone' when no delete waits any more, 'foreign' when the entries are not this tab's (nothing changed). */
export type UndoOutcome = 'undone' | 'gone' | 'foreign';

/** "Nicht löschen": the waiting inspection.delete of inspection id goes, under the lock, only while the entries are this tab's. */
export async function undoDelete(inspectionId: string): Promise<UndoOutcome> {
  const outcome = await withOwnQueue(async (q): Promise<UndoOutcome> => {
    const e = (await listCommands()).find((x) => isDeleteOf(x, inspectionId));
    if (e?.state !== 'waiting') return 'gone';
    await q.remove(e.id);
    return 'undone';
  });
  await refreshQueue();
  return outcome;
}

/** Changes the snapshot key with change, if it is there. */
export async function updateSnapshot<T>(key: string, change: (data: T) => T): Promise<void> {
  const db = await database();
  if (!db) return;
  const tx = db.transaction('snapshots', 'readwrite');
  const snapshots = tx.objectStore('snapshots');
  const snap = snapshots.get(key);
  snap.onsuccess = () => {
    const s = snap.result as Snapshot<T> | undefined;
    if (s) snapshots.put({ ...s, data: change(s.data) });
  };
  await done(tx);
}

/** Whether group has an entry (in any state). */
export async function groupWaits(group: string): Promise<boolean> {
  return (await listCommands()).some((e) => groupOf(e) === group);
}

/**
 * The entries of group and the snapshot key, read in one transaction, so a
 * run that removes an entry and changes the snapshot is seen whole or not.
 */
export async function readGroup<T>(group: string, key: string): Promise<{ entries: QueueEntry[]; snapshot: Snapshot<T> | undefined }> {
  const db = await database();
  if (!db) return { entries: [], snapshot: undefined };
  const tx = db.transaction(['commands', 'snapshots'], 'readonly');
  const all = tx.objectStore('commands').getAll();
  const snap = tx.objectStore('snapshots').get(key);
  await done(tx);
  return {
    entries: (all.result as QueueEntry[]).filter((e) => groupOf(e) === group).sort(byTime),
    snapshot: snap.result as Snapshot<T> | undefined,
  };
}

/** The account this tab bound with /api/me; null before (nothing goes) and after a failed bind. */
let bound: string | null = null;
/** /api/me answered in this tab (accountBound or accountUnbound). */
let answered = false;

/** For lib/sync.ts (accountBound, accountUnbound). */
export function setBoundAccount(account: string | null): void {
  const changed = account !== bound || !answered;
  bound = account;
  answered = true;
  // Until refreshQueue knows better, the entries of another binding are not this tab's.
  if (changed) setQueueState({ own: false });
  // The pages that show entries of the device read again.
  void refreshQueue();
}

/** The account this tab bound, null while none is (then no snapshot is written either). */
export function boundAccount(): string | null {
  return bound;
}

/**
 * The stored entries are this tab's: it bound an account, the store holds
 * that one, and no 412 said the session is of another. Otherwise they may
 * be another person's, so the tab neither shows nor changes their content.
 * Exception to "not bound means foreign": until /api/me answers in this
 * tab (the app started without network) it is neither bound nor unbound and
 * works for the account in meta, as offlineMe of lib/offline.ts does; it
 * sends nothing and writes no snapshot before it is bound. The first answer
 * settles it (accountBound/accountUnbound); bindAccount unbinds still under
 * the lock when it finds another person's entries or fails.
 */
export async function ownEntries(): Promise<boolean> {
  if (state.wrongAccount) return false;
  const settled = answered;
  const account = bound;
  const meta = await getMeta();
  return meta !== undefined && (!settled || (account !== null && meta.account === account));
}

export async function getMeta(): Promise<Meta | undefined> {
  const s = await store('meta', 'readonly');
  return s ? ((await result(s.get('me'))) as Meta | undefined) : undefined;
}

export async function putMeta(meta: Meta): Promise<void> {
  const s = await store('meta', 'readwrite');
  if (s) await result(s.put(meta));
}

export async function getSnapshot<T>(key: string): Promise<Snapshot<T> | undefined> {
  const s = await store('snapshots', 'readonly');
  return s ? ((await result(s.get(key))) as Snapshot<T> | undefined) : undefined;
}

export async function putSnapshot<T>(snapshot: Snapshot<T>): Promise<void> {
  const s = await store('snapshots', 'readwrite');
  if (s) await result(s.put(snapshot));
}

export async function snapshotKeys(): Promise<string[]> {
  const s = await store('snapshots', 'readonly');
  return s ? ((await result(s.getAllKeys())) as string[]) : [];
}

export async function removeSnapshot(key: string): Promise<void> {
  const s = await store('snapshots', 'readwrite');
  if (s) await result(s.delete(key));
}

/** Held while the queue is sent and while another account empties it. */
export const SYNC_LOCK = 'imkerei-sync';

/**
 * Runs fn under the lock SYNC_LOCK of all tabs of the module; ifAvailable
 * leaves fn out (undefined) when another tab holds it. Without Web Locks fn
 * just runs. Not reentrant: fn never takes the lock again. Changes of
 * entries go through withOwnQueue.
 */
export async function withSyncLock<T>(fn: () => Promise<T>, { ifAvailable = false } = {}): Promise<T | undefined> {
  const locks = (navigator as Navigator & { locks?: LockManager }).locks;
  if (!locks?.request) return fn();
  return locks.request(SYNC_LOCK, { ifAvailable }, async (lock) => (lock ? fn() : undefined));
}

/**
 * Empties every store: another account opened the module on this device.
 * The callers hold SYNC_LOCK; whoever needs the new state calls
 * refreshQueue after the lock.
 */
export async function clearAll(): Promise<void> {
  const db = await database();
  if (!db) return;
  const tx = db.transaction(STORES, 'readwrite');
  for (const name of STORES) tx.objectStore(name).clear();
  await done(tx);
}

const tooOld = (iso: string, now: number, max: number) => {
  const t = Date.parse(iso);
  return Number.isNaN(t) || now - t > max;
};

/**
 * Drops entries older than 14 days and snapshots older than 7 days. The base
 * batch:<id> of a group with entries stays: without it the progress on the
 * device could not show, and the entries end after 14 days anyway.
 */
export async function prune(now = Date.now()): Promise<void> {
  const db = await database();
  if (!db) return;
  const tx = db.transaction(['commands', 'snapshots'], 'readwrite');
  const commands = tx.objectStore('commands');
  const snapshots = tx.objectStore('snapshots');
  const c = commands.getAll();
  c.onsuccess = () => {
    const kept = new Set<string>();
    for (const e of c.result as QueueEntry[]) {
      if (tooOld(e.createdAt, now, ENTRY_MAX_AGE_MS)) commands.delete(e.id);
      else kept.add(groupOf(e));
    }
    const s = snapshots.getAll();
    s.onsuccess = () => {
      for (const snap of s.result as Snapshot[]) {
        if (kept.has(snap.key)) continue;
        if (tooOld(snap.at, now, SNAPSHOT_MAX_AGE_MS)) snapshots.delete(snap.key);
      }
    };
  };
  await done(tx);
}

// What the UI shows of the queue (chip, page, whether saving offline works).

export interface QueueState {
  /** undefined while the database opens, false without IndexedDB. */
  available: boolean | undefined;
  entries: QueueEntry[];
  sending: boolean;
  /** A 401 or 412 stopped sending until the next successful /api/me. */
  paused: boolean;
  /** The 412: the session belongs to another account than the entries. */
  wrongAccount: boolean;
  /** The entries are this tab's (ownEntries), as of the last refreshQueue. */
  own: boolean;
}

const INITIAL: QueueState = { available: undefined, entries: [], sending: false, paused: false, wrongAccount: false, own: false };
let state: QueueState = INITIAL;
const listeners = new Set<() => void>();

export function queueState(): QueueState {
  return state;
}

export function setQueueState(change: Partial<QueueState>): void {
  state = { ...state, ...change, ...(change.wrongAccount === true ? { own: false } : {}) };
  for (const notify of listeners) notify();
  // Whose the entries are changes with it.
  if (change.wrongAccount !== undefined) void refreshQueue();
}

function subscribe(notify: () => void) {
  listeners.add(notify);
  return () => listeners.delete(notify);
}

let refreshing: Promise<void> = Promise.resolve();
/** Counts resetQueue: a read asked for before it is left out. */
let generation = 0;

/**
 * Reads the entries and whose they are anew into the state of the UI. One
 * after the other, so an older read never lands after a newer one.
 */
export function refreshQueue(): Promise<void> {
  const asked = generation;
  refreshing = refreshing.then(() => (asked === generation ? readQueue() : undefined)).catch(() => undefined);
  return refreshing;
}

async function readQueue(): Promise<void> {
  const db = await database();
  if (!db) {
    setQueueState({ available: false, entries: [], own: false });
    return;
  }
  try {
    const entries = await listCommands();
    setQueueState({ available: true, entries, own: await ownEntries() });
  } catch {
    setQueueState({ available: false, entries: [], own: false });
  }
}

/**
 * The tries of an entry as a run can rely on them: attempts not a count
 * starts at 0; a nextTryAt further ahead than the longest wait (the clock
 * was set back) or not a time is no wait.
 */
function normalized(e: QueueEntry, now: number): QueueEntry {
  const attempts = Number.isFinite(e.attempts) && e.attempts >= 0 ? e.attempts : 0;
  const nextTryAt = Number.isFinite(e.nextTryAt) && e.nextTryAt <= now + MAX_WAIT_MS ? e.nextTryAt : 0;
  return { ...e, state: e.state === 'sending' ? 'waiting' : e.state, attempts, nextTryAt };
}

/**
 * At the start of the app: old entries and snapshots go, an entry left
 * "sending" by a closed tab waits again, and broken tries are reset
 * (normalized).
 */
export async function initQueue(now = Date.now()): Promise<void> {
  try {
    await prune(now);
    // Of every account: a broken try of another person's entry would hold back theirs as well.
    const db = await database();
    if (db) {
      const tx = db.transaction('commands', 'readwrite');
      const commands = tx.objectStore('commands');
      const all = commands.getAll();
      all.onsuccess = () => {
        for (const e of all.result as QueueEntry[]) {
          const n = normalized(e, now);
          if (n.state !== e.state || n.attempts !== e.attempts || n.nextTryAt !== e.nextTryAt) commands.put(n);
        }
      };
      await done(tx);
    }
  } catch {
    // read below as it is
  }
  await refreshQueue();
}

export function useQueue(): QueueState {
  return useSyncExternalStore(subscribe, queueState);
}

const NONE: QueueEntry[] = [];

/** The entries while they are this tab's (QueueState.own), else none: another person's mark or lock nothing. */
export function useOwnEntries(): QueueEntry[] {
  const { entries, own } = useQueue();
  return own ? entries : NONE;
}

/** For the tests: closes and deletes the database, forgets the state. */
export async function resetQueue(): Promise<void> {
  generation++;
  const db = await opening;
  db?.close();
  opening = null;
  state = INITIAL;
  refreshing = Promise.resolve();
  bound = null;
  answered = false;
  if (typeof indexedDB === 'undefined') return;
  await new Promise<void>((resolve) => {
    const r = indexedDB.deleteDatabase(DB_NAME);
    r.onsuccess = r.onerror = r.onblocked = () => resolve();
  });
}
