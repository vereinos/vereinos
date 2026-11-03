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
  'batch.create',
  'batch.start',
  'batch.skip',
  'batch.leaveOut',
  'batch.inspect',
  'plan.create',
  'plan.reschedule',
  'plan.cancel',
  'plan.record',
] as const;
export type QueueKind = (typeof QUEUE_KINDS)[number];
export const queueable = (kind: SaveKind): kind is QueueKind => (QUEUE_KINDS as readonly string[]).includes(kind);

export type EntryState = 'waiting' | 'sending' | 'conflict';

/** What the queue page shows of an entry: names, never IDs. */
export interface QueueLabel {
  hiveName: string;
  apiaryName: string;
  /** For the steps of a batch inspection its name. */
  batchName?: string;
}

/** A command as lib/save.ts built it, plus where it stands. */
export interface QueueEntry extends SaveCommand {
  kind: QueueKind;
  state: EntryState;
  /** The last answer of the module that was not success. */
  status?: number;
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

const byTime = (a: QueueEntry, b: QueueEntry) => a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id);

/** All entries, oldest input first. */
export async function listCommands(): Promise<QueueEntry[]> {
  const s = await store('commands', 'readonly');
  if (!s) return [];
  return ((await result(s.getAll())) as QueueEntry[]).sort(byTime);
}

/**
 * Puts cmd into the queue as it is; QueueFullError at MAX_ENTRIES. base is
 * the snapshot the steps of a batch inspection build on (lib/batch-local.ts),
 * kept in the same transaction unless one is there already: the stored one
 * is at least as new as what the page shows.
 */
export async function enqueue(
  cmd: SaveCommand & { kind: QueueKind },
  label: QueueLabel,
  hiveId: string,
  { group, base }: { group?: string; base?: Snapshot } = {},
): Promise<QueueEntry> {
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
 * one: then nothing changes. Under the lock, so no run sends the entry
 * meanwhile.
 */
export async function replaceOrAdd(
  cmd: SaveCommand & { kind: QueueKind },
  label: QueueLabel,
  hiveId: string,
  options: { group?: string } = {},
): Promise<'added' | 'replaced' | 'conflict'> {
  let outcome = 'added' as 'added' | 'replaced' | 'conflict';
  await withSyncLock(async () => {
    const before = (await listCommands()).filter((e) => replaces(e, cmd)).pop();
    if (before?.state === 'conflict') {
      outcome = 'conflict';
      return;
    }
    // The waiting entry keeps its preconditions: the new input starts from the same base.
    const body = { ...split(before?.body ?? {}, false), ...split(cmd.body, false), ...split(before?.body ?? {}, true) };
    if (before && (await updateCommand({ ...before, body, label }))) {
      outcome = 'replaced';
      return;
    }
    await enqueue(cmd, label, hiveId, options);
  });
  if (outcome === 'replaced') await refreshQueue();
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
  let outcome = 'gone' as ReplaceOutcome;
  await withSyncLock(async () => {
    if (!(await ownEntries())) {
      outcome = 'foreign';
      return;
    }
    const before = (await listCommands()).find((e) => e.kind === 'inspection.create' && e.body.id === id);
    if (!before) return;
    // No run sends while the lock is held: 'sending' is only left by a closed tab and waits again.
    if (before.state === 'conflict') {
      outcome = 'conflict';
      return;
    }
    if (await updateCommand({ ...before, body: { ...body, id, hiveId: before.body.hiveId }, label })) outcome = 'replaced';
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
  let outcome = 'blocked' as DeleteOutcome;
  await withSyncLock(async () => {
    if (!(await ownEntries())) {
      outcome = 'foreign';
      return;
    }
    const entries = await listCommands();
    const open = (list: QueueEntry[]) => list.every((e) => e.state === 'waiting');
    const create = entries.find((e) => e.kind === 'inspection.create' && e.body.id === inspectionId);
    if (create) {
      const updates = entries.filter((e) => e.kind === 'inspection.update' && pathTarget(e.path) === inspectionId);
      // Sent before without an answer: it may exist on the module, so dropping it would not delete it.
      if (!open([create, ...updates]) || create.attempts > 0) return;
      await removeCommands([create, ...updates].map((e) => e.id));
      outcome = 'discarded';
      return;
    }
    const waiting = entries.find((e) => isDeleteOf(e, inspectionId));
    if (waiting) {
      if (waiting.state === 'waiting') outcome = 'queued';
      return;
    }
    const edits = entries.filter((e) => isEdit(e) && pathTarget(e.path) === inspectionId);
    if (!open(edits)) return;
    const base = (edits[0]?.body.ifUpdatedAt as string | undefined) ?? updatedAt;
    if (base === undefined) return;
    await removeCommands(edits.map((e) => e.id));
    const cmd = deleteInspectionCommand(inspectionId, { revertFrames, ifUpdatedAt: base }, commandId);
    await enqueue({ ...cmd, kind: 'inspection.delete' }, label, hiveId, { group: editGroup(inspectionId) });
    outcome = 'queued';
  });
  await refreshQueue();
  return outcome;
}

/** What undoDelete did: 'undone', 'gone' when no delete waits any more, 'foreign' when the entries are not this tab's (nothing changed). */
export type UndoOutcome = 'undone' | 'gone' | 'foreign';

/** "Nicht löschen": the waiting inspection.delete of inspection id goes, under the lock, only while the entries are this tab's. */
export async function undoDelete(inspectionId: string): Promise<UndoOutcome> {
  let outcome = 'gone' as UndoOutcome;
  await withSyncLock(async () => {
    if (!(await ownEntries())) {
      outcome = 'foreign';
      return;
    }
    const e = (await listCommands()).find((x) => isDeleteOf(x, inspectionId));
    if (e?.state !== 'waiting') return;
    await removeCommand(e.id);
    outcome = 'undone';
  });
  await refreshQueue();
  return outcome;
}

/** Removes the entries ids in one transaction. */
async function removeCommands(ids: string[]): Promise<void> {
  if (ids.length === 0) return;
  const db = await database();
  if (!db) return;
  const tx = db.transaction('commands', 'readwrite');
  for (const id of ids) tx.objectStore('commands').delete(id);
  await done(tx);
}

export async function putCommand(entry: QueueEntry): Promise<void> {
  const s = await store('commands', 'readwrite');
  if (s) await result(s.put(entry));
}

/**
 * Writes the new state of an entry in one transaction, only if the entry is
 * still there (another tab may have emptied the queue meanwhile); false if
 * it is gone.
 */
export async function updateCommand(entry: QueueEntry): Promise<boolean> {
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
}

export async function removeCommand(id: string): Promise<void> {
  const s = await store('commands', 'readwrite');
  if (s) await result(s.delete(id));
}

/**
 * Removes entry id and, in the same transaction, changes the snapshot key
 * with change (a step that went through lands in its base, so the view does
 * not jump back). Without the snapshot only the entry goes.
 */
export async function removeCommandInto<T>(id: string, key: string, change: (data: T) => T): Promise<void> {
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

/** Removes every entry of group and the snapshots keys, in one transaction ("Verwerfen" of a create). */
export async function removeGroup(group: string, keys: string[] = []): Promise<void> {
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

/** The account this tab bound with /api/me; null before (nothing goes, nothing shows). */
let bound: string | null = null;

/** For lib/sync.ts (accountBound, accountUnbound). */
export function setBoundAccount(account: string | null): void {
  bound = account;
  // The pages that show entries of the device read again.
  setQueueState({});
}

/** The account this tab bound, null while none is (then no snapshot is written either). */
export function boundAccount(): string | null {
  return bound;
}

/**
 * The stored entries are this tab's: it bound an account, the store holds
 * that one, and no 412 said the session is of another. Otherwise they may
 * be another person's, so the tab neither shows nor changes their content.
 */
export async function ownEntries(): Promise<boolean> {
  const account = bound;
  return account !== null && !state.wrongAccount && (await getMeta())?.account === account;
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
 * leaves fn out when another tab holds it. Without Web Locks fn just runs.
 */
export async function withSyncLock(fn: () => Promise<void>, { ifAvailable = false } = {}): Promise<void> {
  const locks = (navigator as Navigator & { locks?: LockManager }).locks;
  if (!locks?.request) return fn();
  await locks.request(SYNC_LOCK, { ifAvailable }, async (lock) => {
    if (lock) await fn();
  });
}

/** Empties every store: another account opened the module on this device. */
export async function clearAll(): Promise<void> {
  const db = await database();
  if (!db) return;
  const tx = db.transaction(STORES, 'readwrite');
  for (const name of STORES) tx.objectStore(name).clear();
  await done(tx);
  await refreshQueue();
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
}

const INITIAL: QueueState = { available: undefined, entries: [], sending: false, paused: false, wrongAccount: false };
let state: QueueState = INITIAL;
const listeners = new Set<() => void>();

export function queueState(): QueueState {
  return state;
}

export function setQueueState(change: Partial<QueueState>): void {
  state = { ...state, ...change };
  for (const notify of listeners) notify();
}

function subscribe(notify: () => void) {
  listeners.add(notify);
  return () => listeners.delete(notify);
}

/** Reads the entries anew into the state of the UI. */
export async function refreshQueue(): Promise<void> {
  const db = await database();
  if (!db) {
    setQueueState({ available: false, entries: [] });
    return;
  }
  try {
    setQueueState({ available: true, entries: await listCommands() });
  } catch {
    setQueueState({ available: false, entries: [] });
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
    for (const e of await listCommands()) {
      const n = normalized(e, now);
      if (n.state !== e.state || n.attempts !== e.attempts || n.nextTryAt !== e.nextTryAt) await updateCommand(n);
    }
  } catch {
    // read below as it is
  }
  await refreshQueue();
}

export function useQueue(): QueueState {
  return useSyncExternalStore(subscribe, queueState);
}

/** For the tests: closes and deletes the database, forgets the state. */
export async function resetQueue(): Promise<void> {
  const db = await opening;
  db?.close();
  opening = null;
  state = INITIAL;
  if (typeof indexedDB === 'undefined') return;
  await new Promise<void>((resolve) => {
    const r = indexedDB.deleteDatabase(DB_NAME);
    r.onsuccess = r.onerror = r.onblocked = () => resolve();
  });
}
