// Sends the offline queue (lib/queue.ts) once the network is back: at the
// start (after /api/me bound the account), on "online", when the page
// becomes visible and every 30 s while entries wait. Strictly one after the
// other by createdAt, so a PATCH of an inspection made offline goes after
// its POST; only in one tab at a time (Web Locks; without them repeats are
// harmless, as the module takes the same ID only once). Each command names
// the account the tab bound; the module answers 412 when the session is of
// another one, and the run stops without dropping anything. A conflict
// holds back the later entries of its group (a hive, or all steps of one
// batch inspection); other groups go on. A plan that went through lands in
// plan:<apiaryId> at once; after the run the plans of its apiary are read
// anew (keepPlans), for those who may edit its hives only. A delete that
// went through takes the inspection out of insp: at once; after the run
// the pages let go of it (onDeleted). A batch inspection's cancel of a
// plan closed elsewhere already counts as done (closedAlready); a move
// that went through hands its updatedAt to the later records of the same
// plan (followReschedule).
import { applyStep, type StoredBatch } from './batch-local';
import { ApiError } from './api';
import {
  batchKey,
  boundAccount,
  getMeta,
  getSnapshot,
  groupOf,
  listCommands,
  MAX_WAIT_MS,
  type OwnQueue,
  ownEntries,
  prune,
  queueState,
  type QueueEntry,
  type RefusalReason,
  refreshQueue,
  setBoundAccount,
  setQueueState,
  withOwnQueue,
} from './queue';
import { batchOf, submit, withIfUpdatedAt } from './save';
import { followDelete, followUpdate, inspectionOf } from './insp-local';
import { followPlan } from './plan-local';
import { canEditAt } from './rights';

export const SYNC_EVERY_MS = 30_000;
const FIRST_WAIT_MS = 30_000;

export type Outcome = 'done' | 'retry' | 'pause' | 'account' | 'conflict';

/** What an answer means for an entry. */
export function outcome(status: number): Outcome {
  if (status >= 200 && status < 300) return 'done';
  if (status === 0 || status === 429 || status >= 500) return 'retry';
  if (status === 401) return 'pause';
  if (status === 412) return 'account';
  return 'conflict';
}

/** The messages of the module that name why a new action or harvest was refused. */
const REASONS: Record<string, RefusalReason> = {
  client_id_reused: 'clientIdReused',
  'Unknown treatment product': 'unknownProduct',
  'Unknown feed type': 'unknownFeedType',
  'harvestHives: unknown hive': 'unknownHive',
};

/** What a refusal of action.create or harvest.create names, undefined for the rest; the text of the module is never kept. */
export function reasonOf(kind: string, body: unknown): RefusalReason | undefined {
  if (kind !== 'action.create' && kind !== 'harvest.create') return undefined;
  const message = (body as { message?: unknown } | undefined)?.message;
  return typeof message === 'string' ? REASONS[message] : undefined;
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
  /** Reads the plans of an apiary anew into plan:<apiaryId> (api/hooks.ts keepPlans). */
  keepPlans?: (apiaryId: string) => Promise<void>;
  /** After an inspection.delete went through, before the queue reads anew (api/hooks.ts forgetInspection). */
  onDeleted?: (inspectionId: string) => unknown;
}

/**
 * Whether the plans of an apiary may be read anew into the device: with
 * network, the store is the bound account's (as ownStore of
 * lib/offline.ts), and its stored rights and role let it edit hives
 * there (as useKeepable of api/hooks.ts).
 */
export async function plansKeepable(apiaryId: string): Promise<boolean> {
  const bound = boundAccount();
  const meta = await getMeta();
  if (!navigator.onLine || bound === null || meta?.account !== bound) return false;
  const role = (await getSnapshot<{ id: string; role: string }[]>('apiaries'))?.data.find((a) => a.id === apiaryId)?.role;
  return canEditAt(meta.rights, role);
}

/**
 * A batch inspection cancels the plan of a hive it inspected (ifOpen): a
 * 409 says it was completed or cancelled elsewhere already, which is what
 * the step wanted, so it counts as done, takes the plan off the device and
 * holds back nothing.
 */
const closedAlready = (e: QueueEntry, status: number) => status === 409 && e.kind === 'plan.cancel' && e.group?.startsWith('batch:') === true;

/**
 * A move of a plan went through: the plan.record entries of the same plan
 * put in after it without ifUpdatedAt take its new updatedAt, so they do not
 * fail on the own move, but still on a change elsewhere after it. Changes
 * entries too, as the run goes on with them.
 */
async function followReschedule(q: OwnQueue, entries: QueueEntry[], index: number, answer: unknown): Promise<void> {
  const updatedAt = (answer as { updatedAt?: unknown } | undefined)?.updatedAt;
  if (typeof updatedAt !== 'string') return;
  const moved = entries[index]!;
  for (let j = index + 1; j < entries.length; j++) {
    const r = entries[j]!;
    if (r.kind !== 'plan.record' || r.path !== moved.path || r.state !== 'waiting' || r.body.ifUpdatedAt !== undefined) continue;
    const next = { ...r, body: { ...r.body, ifUpdatedAt: updatedAt } };
    if (await q.update(next)) entries[j] = next;
  }
}

let options: SyncOptions = {};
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

/** What a run leaves to do once the lock is free again. */
interface RunResult {
  /** Apiaries whose plans read anew (keepPlans). */
  plans: Set<string>;
  /** Inspections whose delete went through (onDeleted). */
  deleted: string[];
  /** At least one entry went through (onSaved). */
  saved: boolean;
}

/** Sends what waits, under the lock and only while the entries are this tab's (withOwnQueue). */
async function run(q: OwnQueue, force: boolean, out: RunResult): Promise<void> {
  await prune(now());
  const entries = await listCommands();
  const held = new Set<string>();
  try {
    for (const [i, e] of entries.entries()) {
      if (e.state === 'conflict') {
        held.add(groupOf(e));
        continue;
      }
      if (held.has(groupOf(e))) continue;
      // Waiting for its next try keeps the order: nothing after it goes first.
      if (!force && e.nextTryAt > now()) break;
      // Another tab bound another account, or this one lost its binding: the queue is no longer this tab's.
      const bound = boundAccount();
      if (bound === null || !(await ownEntries())) break;
      setQueueState({ sending: true });
      if (!(await q.update({ ...e, state: 'sending' }))) continue;
      let status = 200;
      let answer: unknown;
      let failure: unknown;
      try {
        answer = await send(e, bound);
      } catch (err) {
        status = err instanceof ApiError ? err.status : 0;
        failure = err instanceof ApiError ? err.body : undefined;
      }
      const result = outcome(status);
      if (result === 'done') {
        // A step of a batch inspection lands in its base at once, so the view does not jump back.
        const batch = e.group === undefined ? null : batchOf(e);
        // An edit lands in its inspection on the device first, so the view does not jump back either.
        await followUpdate(e, answer).catch(() => undefined);
        // A delete takes the inspection off the device.
        await followDelete(e).catch(() => undefined);
        if (e.kind === 'inspection.delete') out.deleted.push(inspectionOf(e.path));
        for (const apiaryId of await followPlan(e, answer).catch(() => [])) out.plans.add(apiaryId);
        if (e.kind === 'plan.reschedule') await followReschedule(q, entries, i, answer);
        if (batch === null) await q.remove(e.id);
        else await q.removeInto<StoredBatch>(e.id, batchKey(batch), (b) => applyStep(b, e));
        out.saved = true;
        continue;
      }
      if (result === 'conflict' && closedAlready(e, status)) {
        // A cancel needs no answer: the plan leaves plan: as after a success.
        for (const apiaryId of await followPlan(e, undefined).catch(() => [])) out.plans.add(apiaryId);
        await q.remove(e.id);
        out.saved = true;
        continue;
      }
      if (result === 'conflict') {
        const reason = reasonOf(e.kind, failure);
        await q.update({ ...e, state: 'conflict', status, ...(reason === undefined ? {} : { reason }) });
        held.add(groupOf(e));
        continue;
      }
      if (result === 'pause' || result === 'account') {
        await q.update({ ...e, state: 'waiting' });
        setQueueState(result === 'account' ? { paused: true, wrongAccount: true } : { paused: true });
        break;
      }
      const attempts = e.attempts + 1;
      await q.update({ ...e, state: 'waiting', status, attempts, nextTryAt: now() + backoff(attempts) });
      break;
    }
  } finally {
    setQueueState({ sending: false });
  }
}

/** After a run, with the lock free again (the callbacks may read and write the device). */
async function afterRun({ plans, deleted, saved }: RunResult): Promise<void> {
  // Before the queue reads anew: the page of a deleted inspection would show it from the cache again.
  for (const id of deleted) await options.onDeleted?.(id);
  await refreshQueue();
  for (const apiaryId of plans) {
    if (options.keepPlans && (await plansKeepable(apiaryId).catch(() => false))) await options.keepPlans(apiaryId).catch(() => undefined);
  }
  if (saved) await options.onSaved?.();
}

/**
 * One run over the queue. force ignores the waits after failures ("Jetzt
 * senden", the network came back); added says an entry was just put in, so
 * a run that is on already is followed by one more. Nothing goes before
 * /api/me bound the account, after a 401 or without network.
 */
export function syncNow({ force = false, added = false }: { force?: boolean; added?: boolean } = {}): Promise<void> {
  if (boundAccount() === null || queueState().paused || !navigator.onLine) return Promise.resolve();
  if (running) {
    if (added || force) again = true;
    if (force) againForce = true;
    return running;
  }
  // Another tab sends already (or binds another account): this one leaves it.
  const out: RunResult = { plans: new Set(), deleted: [], saved: false };
  running = withOwnQueue((q) => run(q, force, out), { ifAvailable: true })
    .catch(() => {
      // IndexedDB failed: the next trigger tries again
    })
    .then(() => afterRun(out))
    .catch(() => undefined)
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

/**
 * Entry id waits again without its wait (a conflict too), changed by
 * change; false when it is gone. Only while the entries are this tab's.
 */
function waitAgain(id: string, change: (e: QueueEntry) => QueueEntry): Promise<boolean | 'foreign'> {
  return withOwnQueue(async (q) => {
    const e = (await listCommands()).find((x) => x.id === id);
    if (!e) return false;
    await q.update({ ...change(e), state: 'waiting', status: undefined, reason: undefined, nextTryAt: 0 });
    return true;
  });
}

/**
 * "Jetzt senden": the entry waits again without its wait (a conflict too)
 * and a run starts, once the lock is free (the run takes it itself).
 * Another person's entries neither change nor go.
 */
export async function sendAgain(id: string): Promise<void> {
  const changed = await waitAgain(id, (e) => e);
  await refreshQueue();
  if (changed !== 'foreign') await syncNow({ force: true });
}

/**
 * "Meine Änderung anwenden": the edit goes again on top of the inspection
 * as the module has it now (updatedAt), after the person saw what it
 * overwrites; so does a delete on "Trotzdem löschen".
 */
export async function sendOver(id: string, updatedAt: string): Promise<void> {
  // A delete carries it in its path ("Trotzdem löschen").
  const changed = await waitAgain(id, (e) =>
    e.kind === 'inspection.delete' ? { ...e, path: withIfUpdatedAt(e.path, updatedAt) } : { ...e, body: { ...e.body, ifUpdatedAt: updatedAt } },
  );
  if (changed === false) return;
  await refreshQueue();
  if (changed === true) await syncNow({ force: true });
}

/**
 * "Verwerfen": the entry is gone for good. Discarding the create of a batch
 * inspection drops every step of its group and its base: without the
 * create none of them can go. Only while the entries are this tab's.
 */
export async function discard(id: string): Promise<void> {
  await withOwnQueue(async (q) => {
    const e = (await listCommands()).find((x) => x.id === id);
    const batch = e && e.kind === 'batch.create' ? batchOf(e) : null;
    if (e && batch !== null) await q.removeGroup(groupOf(e), [batchKey(batch)]);
    else await q.remove(id);
  });
  await refreshQueue();
}

/**
 * /api/me went through and bindAccount kept its account: sending may start
 * (again), for entries of this account only.
 */
export function accountBound(bound: string): void {
  setBoundAccount(bound);
  setQueueState({ paused: false, wrongAccount: false });
  void syncNow();
}

/**
 * /api/me answered but bindAccount failed: the stored entries may be of
 * the previous person, so this tab sends nothing until a bind succeeds.
 */
export function accountUnbound(): void {
  setBoundAccount(null);
}

export { boundAccount };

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
  setBoundAccount(null);
  running = null;
  again = false;
  againForce = false;
}
