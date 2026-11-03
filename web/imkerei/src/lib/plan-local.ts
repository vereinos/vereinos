// The planned inspections of an apiary on the device (2g-ii-d): the
// snapshot plan:<apiaryId> plus the plan.* entries that wait in the offline
// queue, as the module would have them after those. A cancel the module
// refused stays visible with its conflict, so it does not vanish unseen.
import { type QueueEntry, getSnapshot, listCommands, SNAPSHOT_MAX_AGE_MS } from './queue';
import { plansKey, type StoredPlan } from './offline';

/** A planned inspection on the device; pending while an entry of it waits, conflict when the module refused one. */
export interface LocalPlan extends StoredPlan {
  pending: boolean;
  conflict: boolean;
}

/** An entry of the queue as projectPlans needs it. */
export type PlanStep = Pick<QueueEntry, 'kind' | 'path' | 'body' | 'createdAt' | 'state' | 'hiveId'> & { id?: string };

const PLAN_KINDS = new Set(['plan.create', 'plan.reschedule', 'plan.cancel']);
export const isPlanStep = (e: Pick<QueueEntry, 'kind'>) => PLAN_KINDS.has(e.kind);

/** The inspection in the path of a PATCH. */
const target = (path: string) => decodeURIComponent(path.split('/').pop() ?? '');

const byTime = (a: PlanStep, b: PlanStep) => a.createdAt.localeCompare(b.createdAt) || (a.id ?? '').localeCompare(b.id ?? '');
const byDate = (a: LocalPlan, b: LocalPlan) => a.date.localeCompare(b.date) || a.id.localeCompare(b.id);

/** base after steps by createdAt: create adds, reschedule sets the day, cancel removes (unless refused). */
export function projectPlans(base: StoredPlan[], steps: PlanStep[]): LocalPlan[] {
  const plans = new Map<string, LocalPlan>(
    base.map((p) => [p.id, { id: p.id, hiveId: p.hiveId, date: p.date, isAllDay: p.isAllDay, pending: false, conflict: false }]),
  );
  for (const step of [...steps].filter(isPlanStep).sort(byTime)) {
    const conflict = step.state === 'conflict';
    const mark = (p: LocalPlan): LocalPlan => ({ ...p, pending: p.pending || !conflict, conflict: p.conflict || conflict });
    const { body } = step;
    if (step.kind === 'plan.create') {
      const id = typeof body.id === 'string' ? body.id : '';
      const before = plans.get(id);
      if (before) {
        plans.set(id, mark(before));
        continue;
      }
      if (!id || typeof body.hiveId !== 'string' || typeof body.date !== 'string') continue;
      plans.set(id, mark({ id, hiveId: body.hiveId, date: body.date, isAllDay: body.isAllDay !== false, pending: false, conflict: false }));
      continue;
    }
    const id = target(step.path);
    const p = plans.get(id);
    if (!p) continue;
    if (step.kind === 'plan.reschedule') {
      plans.set(
        id,
        mark({
          ...p,
          date: typeof body.date === 'string' ? body.date : p.date,
          isAllDay: typeof body.isAllDay === 'boolean' ? body.isAllDay : p.isAllDay,
        }),
      );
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
