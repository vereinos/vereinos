// The planned inspections of an apiary on the device (2g-ii-d): the
// snapshot plan:<apiaryId> plus the plan.* entries that wait in the offline
// queue, as the module would have them after those. A cancel or recording
// the module refused stays visible with its conflict, so it does not
// vanish unseen. A plan recorded offline (plan.record, 2g-ii-c-ii-b-ii)
// leaves the list once it is no longer planned.
import { type QueueEntry, getSnapshot, listCommands, SNAPSHOT_MAX_AGE_MS, snapshotKeys, updateSnapshot } from './queue';
import { plansKey, type StoredPlan } from './offline';
import type { SaveCommand } from './save';

/** A planned inspection on the device; pending while an entry of it waits, conflict when the module refused one. */
export interface LocalPlan extends StoredPlan {
  pending: boolean;
  conflict: boolean;
  /** It comes from a waiting plan.create: the module does not know it yet. */
  created?: boolean;
}

/**
 * Whether the form may record the plan without network: no conflict, and
 * either a waiting plan.create or updatedAt without observations and
 * actions (plans stored before 2g-ii-c-ii-b-ii lack updatedAt).
 */
export const recordable = (p: Pick<LocalPlan, 'conflict' | 'created' | 'updatedAt' | 'extra'>) =>
  !p.conflict && (p.created === true || (p.updatedAt !== undefined && !p.extra));

/** An entry of the queue as projectPlans needs it. */
export type PlanStep = Pick<QueueEntry, 'kind' | 'path' | 'body' | 'createdAt' | 'state' | 'hiveId'> & { id?: string };

const PLAN_KINDS = new Set(['plan.create', 'plan.reschedule', 'plan.cancel', 'plan.record']);
export const isPlanStep = (e: { kind: string }) => PLAN_KINDS.has(e.kind);

/** The inspection in the path of a PATCH. */
const target = (path: string) => decodeURIComponent(path.split('/').pop() ?? '');

/** The plan a step creates or changes. */
export const planOf = (step: Pick<SaveCommand, 'kind' | 'path' | 'body'>) =>
  step.kind === 'plan.create' ? (typeof step.body.id === 'string' ? step.body.id : '') : target(step.path);

const OPEN = new Set(['SCHEDULED', 'OVERDUE']);

/** Whether a body leaves the inspection planned: without a status it stays as it is. */
export const staysPlanned = (body: Record<string, unknown>) => body.status === undefined || OPEN.has(String(body.status));

/** p with what a body of a plan sets: day, all day, notes. */
function withBody<T extends StoredPlan>(p: T, body: Record<string, unknown>): T {
  return {
    ...p,
    ...(typeof body.date === 'string' ? { date: body.date } : {}),
    ...(typeof body.isAllDay === 'boolean' ? { isAllDay: body.isAllDay } : {}),
    ...('notes' in body ? { notes: typeof body.notes === 'string' && body.notes !== '' ? body.notes : null } : {}),
  };
}

const byTime = (a: PlanStep, b: PlanStep) => a.createdAt.localeCompare(b.createdAt) || (a.id ?? '').localeCompare(b.id ?? '');
const byDate = (a: LocalPlan, b: LocalPlan) => a.date.localeCompare(b.date) || a.id.localeCompare(b.id);

/**
 * base after steps by createdAt: create adds, reschedule sets the day,
 * cancel removes (unless refused), a recording sets day and notes while
 * the plan stays planned and removes it otherwise (unless refused).
 */
export function projectPlans(base: StoredPlan[], steps: PlanStep[]): LocalPlan[] {
  const plans = new Map<string, LocalPlan>(base.map((p) => [p.id, { ...p, pending: false, conflict: false }]));
  for (const step of [...steps].filter(isPlanStep).sort(byTime)) {
    const conflict = step.state === 'conflict';
    const mark = (p: LocalPlan): LocalPlan => ({ ...p, pending: p.pending || !conflict, conflict: p.conflict || conflict });
    const { body } = step;
    const id = planOf(step);
    if (step.kind === 'plan.create') {
      const before = plans.get(id);
      if (before) {
        plans.set(id, mark(before));
        continue;
      }
      if (!id || typeof body.hiveId !== 'string' || typeof body.date !== 'string') continue;
      const notes = typeof body.notes === 'string' && body.notes !== '' ? { notes: body.notes } : {};
      const created = conflict ? {} : { created: true };
      plans.set(id, mark({ id, hiveId: body.hiveId, date: body.date, isAllDay: body.isAllDay !== false, ...notes, ...created, pending: false, conflict: false }));
      continue;
    }
    const p = plans.get(id);
    if (!p) continue;
    if (step.kind === 'plan.reschedule' || (step.kind === 'plan.record' && (conflict || staysPlanned(body)))) {
      plans.set(id, mark(conflict && step.kind === 'plan.record' ? p : withBody(p, body)));
    } else if (conflict) {
      plans.set(id, mark(p));
    } else {
      plans.delete(id);
    }
  }
  return [...plans.values()].sort(byDate);
}

/**
 * The planned inspections of an apiary on the device: the snapshot with the
 * plan.* entries of its hives (those of hives:<apiaryId> and of the
 * snapshot). null without a snapshot and without entries, or with a
 * snapshot older than 7 days and no entries.
 */
export async function localPlans(apiaryId: string, now = new Date()): Promise<LocalPlan[] | null> {
  const snap = await getSnapshot<StoredPlan[]>(plansKey(apiaryId));
  const hives = await getSnapshot<{ id: string }[]>(`hives:${apiaryId}`);
  const ours = new Set([...(snap?.data ?? []).map((p) => p.hiveId), ...(hives?.data ?? []).map((h) => h.id)]);
  const steps = (await listCommands()).filter((e) => isPlanStep(e) && ours.has(e.hiveId));
  if (steps.length === 0 && (!snap || now.getTime() - Date.parse(snap.at) > SNAPSHOT_MAX_AGE_MS)) return null;
  return projectPlans(snap?.data ?? [], steps);
}

/** The apiaries whose snapshots plan: or hives: hold the hive or the plan. */
export async function apiariesOf(hiveId: string, planId = ''): Promise<string[]> {
  const out = new Set<string>();
  for (const key of await snapshotKeys()) {
    const m = /^(plan|hives):(.+)$/.exec(key);
    if (!m) continue;
    const data = (await getSnapshot<{ id: string; hiveId?: string }[]>(key))?.data ?? [];
    const hit = m[1] === 'hives' ? data.some((h) => h.id === hiveId) : data.some((p) => p.hiveId === hiveId || p.id === planId);
    if (hit) out.add(m[2]!);
  }
  return [...out];
}

/**
 * After a plan.* or plan.record went through (with network or by the
 * sync): plan:<apiaryId> follows at once, with the updatedAt of the answer,
 * so the list does not jump back before keepPlans read it anew. Returns the
 * apiaries it concerns.
 */
export async function followPlan(cmd: Pick<SaveCommand, 'kind' | 'path' | 'body'>, answer: unknown): Promise<string[]> {
  if (!isPlanStep(cmd)) return [];
  const id = planOf(cmd);
  const known = (await snapshotKeys()).filter((k) => k.startsWith('plan:'));
  const holding = [];
  for (const key of known) if ((await getSnapshot<StoredPlan[]>(key))?.data.some((p) => p.id === id)) holding.push(key);
  const a = (answer ?? {}) as { status?: unknown; updatedAt?: unknown };
  const updatedAt = typeof a.updatedAt === 'string' ? { updatedAt: a.updatedAt } : {};
  const hiveId = typeof cmd.body.hiveId === 'string' ? cmd.body.hiveId : '';
  const apiaries = await apiariesOf(hiveId, id);
  if (cmd.kind === 'plan.create' && holding.length === 0 && typeof cmd.body.date === 'string') {
    const plan: StoredPlan = { id, hiveId, date: cmd.body.date, isAllDay: cmd.body.isAllDay !== false, notes: null, extra: false };
    for (const apiaryId of apiaries) {
      await updateSnapshot<StoredPlan[]>(plansKey(apiaryId), (list) => [...list, withBody(plan, cmd.body)].sort((x, y) => x.date.localeCompare(y.date)));
    }
    return apiaries;
  }
  const open = cmd.kind === 'plan.cancel' ? false : typeof a.status === 'string' ? OPEN.has(a.status) : staysPlanned(cmd.body);
  for (const key of holding) {
    await updateSnapshot<StoredPlan[]>(key, (list) =>
      list.flatMap((p) => (p.id !== id ? [p] : open ? [{ ...withBody(p, cmd.body), ...updatedAt }] : [])),
    );
  }
  return [...new Set([...apiaries, ...holding.map((k) => k.slice('plan:'.length))])];
}
