// The offline queue (2g-i): commands of the round and quick checks that
// could not go out wait in IndexedDB "imkerei-offline" of the module's
// subdomain and go later with the same ID (lib/sync.ts). Besides them the
// database keeps what the app needs to start without network: the bound
// account and rights (meta) and snapshots of apiaries and rounds
// (lib/offline.ts). Only this device holds it; nothing of it goes to the
// console. A small wrapper, no library: three stores and a few calls.
import { useSyncExternalStore } from 'react';
import type { SaveCommand, SaveKind } from './save';

export const DB_NAME = 'imkerei-offline';
const DB_VERSION = 1;
export const MAX_ENTRIES = 200;
const DAY = 24 * 60 * 60 * 1000;
/** A command is dropped 14 days after its input (createdAt). */
export const ENTRY_MAX_AGE_MS = 14 * DAY;
/** A snapshot is dropped 7 days after it was stored. */
export const SNAPSHOT_MAX_AGE_MS = 7 * DAY;

export const QUEUE_KINDS = ['inspection.create', 'inspection.update', 'quickCheck.create'] as const;
export type QueueKind = (typeof QUEUE_KINDS)[number];
export const queueable = (kind: SaveKind): kind is QueueKind => (QUEUE_KINDS as readonly string[]).includes(kind);

export type EntryState = 'waiting' | 'sending' | 'conflict';

/** What the queue page shows of an entry: names, never IDs. */
export interface QueueLabel {
  hiveName: string;
  apiaryName: string;
}

/** A command as lib/save.ts built it, plus where it stands. */
export interface QueueEntry extends SaveCommand {
  kind: QueueKind;
  state: EntryState;
  /** The last answer of the module that was not success. */
  status?: number;
  label: QueueLabel;
  /** Entries of one hive go in their order; a conflict holds back the later ones. */
  hiveId: string;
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

const byTime = (a: QueueEntry, b: QueueEntry) => a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id);

/** All entries, oldest input first. */
export async function listCommands(): Promise<QueueEntry[]> {
  const s = await store('commands', 'readonly');
  if (!s) return [];
  return ((await result(s.getAll())) as QueueEntry[]).sort(byTime);
}

/** Puts cmd into the queue as it is; QueueFullError at MAX_ENTRIES. */
export async function enqueue(cmd: SaveCommand & { kind: QueueKind }, label: QueueLabel, hiveId: string): Promise<QueueEntry> {
  const db = await database();
  if (!db) throw new Error('no queue');
  const entry: QueueEntry = { ...cmd, state: 'waiting', label, hiveId, attempts: 0, nextTryAt: 0 };
  const tx = db.transaction('commands', 'readwrite');
  const s = tx.objectStore('commands');
  let full = false;
  const count = s.count();
  count.onsuccess = () => {
    if (count.result >= MAX_ENTRIES) {
      full = true;
      tx.abort();
    } else s.put(entry);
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

/** Drops entries older than 14 days and snapshots older than 7 days. */
export async function prune(now = Date.now()): Promise<void> {
  const db = await database();
  if (!db) return;
  const tx = db.transaction(['commands', 'snapshots'], 'readwrite');
  const commands = tx.objectStore('commands');
  const snapshots = tx.objectStore('snapshots');
  const c = commands.getAll();
  c.onsuccess = () => {
    for (const e of c.result as QueueEntry[]) if (tooOld(e.createdAt, now, ENTRY_MAX_AGE_MS)) commands.delete(e.id);
  };
  const s = snapshots.getAll();
  s.onsuccess = () => {
    for (const snap of s.result as Snapshot[]) if (tooOld(snap.at, now, SNAPSHOT_MAX_AGE_MS)) snapshots.delete(snap.key);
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
 * At the start of the app: old entries and snapshots go, an entry left
 * "sending" by a closed tab waits again.
 */
export async function initQueue(now = Date.now()): Promise<void> {
  try {
    await prune(now);
    for (const e of await listCommands()) if (e.state === 'sending') await updateCommand({ ...e, state: 'waiting' });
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
