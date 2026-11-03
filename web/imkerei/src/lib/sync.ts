// Sends the offline queue (lib/queue.ts) once the network is back: at the
// start (after /api/me bound the account), on "online", when the page
// becomes visible and every 30 s while entries wait. Strictly one after the
// other by createdAt, so a PATCH of an inspection made offline goes after
// its POST; only in one tab at a time (Web Locks; without them repeats are
// harmless, as the module takes the same ID only once). Each command names
// the account the tab bound; the module answers 412 when the session is of
// another one, and the run stops without dropping anything. A conflict
// holds back the later entries of its group (a hive, or all steps of one
// batch inspection); other groups go on.
import { applyStep, type StoredBatch } from './batch-local';
import { ApiError } from './api';
import {
  batchKey,
  getMeta,
  groupOf,
  listCommands,
  prune,
  queueState,
  type QueueEntry,
  refreshQueue,
  removeCommand,
  removeCommandInto,
  removeGroup,
  setQueueState,
  updateCommand,
  withSyncLock,
} from './queue';
import { batchOf, submit } from './save';
import { followUpdate } from './insp-local';

export const SYNC_EVERY_MS = 30_000;
const FIRST_WAIT_MS = 30_000;
const MAX_WAIT_MS = 10 * 60_000;

export type Outcome = 'done' | 'retry' | 'pause' | 'account' | 'conflict';

/** What an answer means for an entry. */
export function outcome(status: number): Outcome {
  if (status >= 200 && status < 300) return 'done';
  if (status === 0 || status === 429 || status >= 500) return 'retry';
  if (status === 401) return 'pause';
  if (status === 412) return 'account';
  return 'conflict';
}

/** The wait after the n-th failed try: 30 s, doubling, at most 10 min. */
export function backoff(attempts: number): number {
  return Math.min(FIRST_WAIT_MS * 2 ** Math.max(0, attempts - 1), MAX_WAIT_MS);
}

export interface SyncOptions {
  /**
   * Sends one command; the default goes through lib/save.ts without a
   * sign-in redirect and with the account the tab bound.
   */
  send?: (entry: QueueEntry, account: string) => Promise<unknown>;
  now?: () => number;
  /** After at least one entry went through (the queries of saved data load anew). */
  onSaved?: () => unknown;
}

let options: SyncOptions = {};
/** The account this tab bound with /api/me; null before (nothing goes). */
let account: string | null = null;
let running: Promise<void> | null = null;
/**
 * An entry came while a run was on (syncNow with added), or a run with
 * force was asked for: one more run follows, as that run may not have seen
 * it or waited on its wait; againForce keeps the force for it.
 */
let again = false;
let againForce = false;

const send = (e: QueueEntry, bound: string) =>
  (options.send ?? ((x: QueueEntry, a: string) => submit(x, { signIn: false, account: a })))(e, bound);
const now = () => (options.now ?? Date.now)();

async function run(force: boolean): Promise<void> {
  await prune(now());
  const entries = await listCommands();
  const held = new Set<string>();
  let saved = false;
  try {
    for (const e of entries) {
      if (e.state === 'conflict') {
        held.add(groupOf(e));
        continue;
      }
      if (held.has(groupOf(e))) continue;
      // Waiting for its next try keeps the order: nothing after it goes first.
      if (!force && e.nextTryAt > now()) break;
      // Another tab bound another account: the queue is no longer this tab's.
      const bound = account;
      if (bound === null || (await getMeta())?.account !== bound) break;
      setQueueState({ sending: true });
      if (!(await updateCommand({ ...e, state: 'sending' }))) continue;
      let status = 200;
      let answer: unknown;
      try {
        answer = await send(e, bound);
      } catch (err) {
        status = err instanceof ApiError ? err.status : 0;
      }
      const result = outcome(status);
      if (result === 'done') {
        // A step of a batch inspection lands in its base at once, so the view does not jump back.
        const batch = e.group === undefined ? null : batchOf(e);
        // An edit lands in its inspection on the device first, so the view does not jump back either.
        await followUpdate(e, answer).catch(() => undefined);
        if (batch === null) await removeCommand(e.id);
        else await removeCommandInto<StoredBatch>(e.id, batchKey(batch), (b) => applyStep(b, e));
        saved = true;
        continue;
      }
      if (result === 'conflict') {
        await updateCommand({ ...e, state: 'conflict', status });
        held.add(groupOf(e));
        continue;
      }
      if (result === 'pause' || result === 'account') {
        await updateCommand({ ...e, state: 'waiting' });
        setQueueState(result === 'account' ? { paused: true, wrongAccount: true } : { paused: true });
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
 * senden", the network came back); added says an entry was just put in, so
 * a run that is on already is followed by one more. Nothing goes before
 * /api/me bound the account, after a 401 or without network.
 */
export function syncNow({ force = false, added = false }: { force?: boolean; added?: boolean } = {}): Promise<void> {
  if (account === null || queueState().paused || !navigator.onLine) return Promise.resolve();
  if (running) {
    if (added || force) again = true;
    if (force) againForce = true;
    return running;
  }
  // Another tab sends already (or binds another account): this one leaves it.
  running = withSyncLock(() => run(force), { ifAvailable: true })
    .catch(() => {
      // IndexedDB failed: the next trigger tries again
    })
    .finally(() => {
      running = null;
      if (again) {
        const forced = againForce;
        again = false;
        againForce = false;
        void syncNow({ force: forced });
      }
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

/**
 * "Meine Änderung anwenden": the edit goes again on top of the inspection
 * as the module has it now (updatedAt), after the person saw what it
 * overwrites.
 */
export async function sendOver(id: string, updatedAt: string): Promise<void> {
  const e = (await listCommands()).find((x) => x.id === id);
  if (!e) return;
  await updateCommand({ ...e, body: { ...e.body, ifUpdatedAt: updatedAt } });
  await sendAgain(id);
}

/**
 * "Verwerfen": the entry is gone for good. Discarding the create of a batch
 * inspection drops every step of its group and its base: without the
 * create none of them can go.
 */
export async function discard(id: string): Promise<void> {
  const e = (await listCommands()).find((x) => x.id === id);
  const batch = e && e.kind === 'batch.create' ? batchOf(e) : null;
  if (e && batch !== null) await removeGroup(groupOf(e), [batchKey(batch)]);
  else await removeCommand(id);
  await refreshQueue();
}

/**
 * /api/me went through and bindAccount kept its account: sending may start
 * (again), for entries of this account only.
 */
export function accountBound(bound: string): void {
  account = bound;
  setQueueState({ paused: false, wrongAccount: false });
  void syncNow();
}

/**
 * /api/me answered but bindAccount failed: the stored entries may be of
 * the previous person, so this tab sends nothing until a bind succeeds.
 */
export function accountUnbound(): void {
  account = null;
}

/** The account this tab bound, null while none is (then no snapshot is written either). */
export function boundAccount(): string | null {
  return account;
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
  again = false;
  againForce = false;
}
