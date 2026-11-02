// Sends the offline queue (lib/queue.ts) once the network is back: at the
// start (after /api/me bound the account), on "online", when the page
// becomes visible and every 30 s while entries wait. Strictly one after the
// other by createdAt, so a PATCH of an inspection made offline goes after
// its POST; only in one tab at a time (Web Locks; without them repeats are
// harmless, as the module takes the same ID only once).
import { ApiError } from './api';
import {
  getMeta,
  listCommands,
  prune,
  queueState,
  type QueueEntry,
  refreshQueue,
  removeCommand,
  setQueueState,
  updateCommand,
  withSyncLock,
} from './queue';
import { submit } from './save';

export const SYNC_EVERY_MS = 30_000;
const FIRST_WAIT_MS = 30_000;
const MAX_WAIT_MS = 10 * 60_000;

export type Outcome = 'done' | 'retry' | 'pause' | 'conflict';

/** What an answer means for an entry. */
export function outcome(status: number): Outcome {
  if (status >= 200 && status < 300) return 'done';
  if (status === 0 || status === 429 || status >= 500) return 'retry';
  if (status === 401) return 'pause';
  return 'conflict';
}

/** The wait after the n-th failed try: 30 s, doubling, at most 10 min. */
export function backoff(attempts: number): number {
  return Math.min(FIRST_WAIT_MS * 2 ** Math.max(0, attempts - 1), MAX_WAIT_MS);
}

export interface SyncOptions {
  /** Sends one command; the default goes through lib/save.ts without a sign-in redirect. */
  send?: (entry: QueueEntry) => Promise<unknown>;
  now?: () => number;
  /** After at least one entry went through (the queries of saved data load anew). */
  onSaved?: () => unknown;
}

let options: SyncOptions = {};
/** The account this tab bound with /api/me; null before (nothing goes). */
let account: string | null = null;
let running: Promise<void> | null = null;

const send = (e: QueueEntry) => (options.send ?? ((x: QueueEntry) => submit(x, { signIn: false })))(e);
const now = () => (options.now ?? Date.now)();

async function run(force: boolean): Promise<void> {
  await prune(now());
  const entries = await listCommands();
  const held = new Set<string>();
  let saved = false;
  try {
    for (const e of entries) {
      if (e.state === 'conflict') {
        held.add(e.hiveId);
        continue;
      }
      if (held.has(e.hiveId)) continue;
      // Waiting for its next try keeps the order: nothing after it goes first.
      if (!force && e.nextTryAt > now()) break;
      // Another tab bound another account: the queue is no longer this tab's.
      if ((await getMeta())?.account !== account) break;
      setQueueState({ sending: true });
      if (!(await updateCommand({ ...e, state: 'sending' }))) continue;
      let status = 200;
      try {
        await send(e);
      } catch (err) {
        status = err instanceof ApiError ? err.status : 0;
      }
      const result = outcome(status);
      if (result === 'done') {
        await removeCommand(e.id);
        saved = true;
        continue;
      }
      if (result === 'conflict') {
        await updateCommand({ ...e, state: 'conflict', status });
        held.add(e.hiveId);
        continue;
      }
      if (result === 'pause') {
        await updateCommand({ ...e, state: 'waiting' });
        setQueueState({ paused: true });
        break;
      }
      const attempts = e.attempts + 1;
      await updateCommand({ ...e, state: 'waiting', status, attempts, nextTryAt: now() + backoff(attempts) });
      break;
    }
  } finally {
    setQueueState({ sending: false });
    await refreshQueue();
    if (saved) await options.onSaved?.();
  }
}

/**
 * One run over the queue. force ignores the waits after failures ("Jetzt
 * senden", the network came back). Nothing goes before /api/me bound the
 * account, after a 401 or without network.
 */
export function syncNow({ force = false }: { force?: boolean } = {}): Promise<void> {
  if (account === null || queueState().paused || !navigator.onLine) return Promise.resolve();
  if (running) return running;
  // Another tab sends already (or binds another account): this one leaves it.
  running = withSyncLock(() => run(force), { ifAvailable: true })
    .catch(() => {
      // IndexedDB failed: the next trigger tries again
    })
    .finally(() => {
      running = null;
    });
  return running;
}

/** "Jetzt senden": the entry waits again without its wait (a conflict too) and a run starts. */
export async function sendAgain(id: string): Promise<void> {
  const e = (await listCommands()).find((x) => x.id === id);
  if (e) await updateCommand({ ...e, state: 'waiting', status: undefined, nextTryAt: 0 });
  await refreshQueue();
  await syncNow({ force: true });
}

/** "Verwerfen": the entry is gone for good. */
export async function discard(id: string): Promise<void> {
  await removeCommand(id);
  await refreshQueue();
}

/**
 * /api/me went through and bindAccount kept its account: sending may start
 * (again), for entries of this account only.
 */
export function accountBound(bound: string): void {
  account = bound;
  setQueueState({ paused: false });
  void syncNow();
}

/** Starts the triggers; returns the function that stops them. */
export function startSync(opts: SyncOptions = {}): () => void {
  options = opts;
  const online = () => void syncNow({ force: true });
  const visible = () => {
    if (document.visibilityState === 'visible') void syncNow();
  };
  window.addEventListener('online', online);
  document.addEventListener('visibilitychange', visible);
  const timer = setInterval(() => {
    if (queueState().entries.some((e) => e.state !== 'conflict')) void syncNow();
  }, SYNC_EVERY_MS);
  return () => {
    window.removeEventListener('online', online);
    document.removeEventListener('visibilitychange', visible);
    clearInterval(timer);
  };
}

/** For the tests. */
export function resetSync(): void {
  options = {};
  account = null;
  running = null;
}
