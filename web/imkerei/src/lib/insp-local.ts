// Existing inspections on the device (2g-ii-c-ii-a): the snapshot
// insp:<apiaryId> keeps the latest completed inspections of each hive
// (lib/offline.ts saveInspections); an edit made without network waits in
// the offline queue as inspection.update and lies over it, as the module
// will have it afterwards. After lib/plan-local.ts. A new inspection that
// waits as inspection.create (2g-ii-c-ii-b-i) comes from its entry alone:
// the module does not know it yet. A planned inspection (2g-ii-c-ii-b-ii)
// comes from plan:<apiaryId> or its waiting plan.create, with its waiting
// plan.record over it; it may be recorded without network only while the
// form holds all of it. A delete without network (2g-ii-c-ii-b-iii) waits
// as inspection.delete and marks the inspection (deleting) until it goes.
import { type ActionInput, FLAGS, FRAME_COUNTS, type Inspection, type Observations, RATINGS } from '@/types';
import { toActionInput } from './actions';
import type { StoredPlan } from './offline';
import { isPlanStep, planOf, projectPlans, recordable as mayRecord } from './plan-local';
import { getSnapshot, isDeleteOf, listCommands, ownEntries, type QueueEntry, SNAPSHOT_MAX_AGE_MS, snapshotKeys, updateSnapshot } from './queue';
import { isEdit, type SaveCommand } from './save';

export const inspKey = (apiaryId: string) => `insp:${apiaryId}`;

/** An inspection as insp: keeps it: without its author and those of its actions. */
export type StoredInspection = Omit<Inspection, 'createdByUserName' | 'offlineAt' | 'deleting' | 'conflict'>;

/** An inspection from the device; pending while an edit of it waits, conflict when the module refused one. */
export interface LocalInspection extends Inspection {
  offlineAt: string;
  pending: boolean;
  conflict: boolean;
  /** An inspection.delete of it waits (2g-ii-c-ii-b-iii); conflict once the module refused it. */
  deleting?: boolean;
  /** A new inspection whose inspection.create waits: only this device has it. */
  unsent?: boolean;
  /** A planned inspection from plan: or its waiting plan.create, with its waiting plan.record over it. */
  planned?: boolean;
  /**
   * It may be recorded without network (plan.record): no conflict, and
   * either a plan of this tab's waiting plan.create or one of plan: with
   * updatedAt and without observations and actions (the form would drop
   * them). updatedAt is then the ifUpdatedAt to send, if any.
   */
  recordable?: boolean;
}

/** The waiting inspection.create of the new inspection id. */
export const isCreateOf = (e: Pick<QueueEntry, 'kind' | 'body'>, id: string) => e.kind === 'inspection.create' && e.body.id === id;

/** What the module takes for observations a body leaves out (the round sends only what it saw). */
const NO_OBSERVATIONS = Object.fromEntries(
  [...RATINGS, ...FRAME_COUNTS, ...FLAGS, 'queenCells', 'totalFrames', 'broodPattern'].map((k) => [k, null]),
) as unknown as Observations;

/**
 * The new inspection of a waiting inspection.create, as the module will
 * store it: without score (the module calculates it) and author; its
 * actions get the IDs <id>-<n>.
 */
export function createdInspection(entry: QueueEntry): LocalInspection {
  const b = entry.body;
  const id = String(b.id);
  const base: StoredInspection = {
    id,
    hiveId: String(b.hiveId),
    date: String(b.date),
    // As newInspection of the module: all day without isAllDay.
    isAllDay: true,
    notes: null,
    observations: NO_OBSERVATIONS,
    status: 'COMPLETED',
    actions: [],
    temperature: null,
    weatherConditions: null,
  };
  return {
    ...applyUpdate(base, b),
    createdByUserName: null,
    offlineAt: entry.createdAt,
    pending: entry.state !== 'conflict',
    conflict: entry.state === 'conflict',
    unsent: true,
  };
}

/** The inspection in the path of a PATCH or DELETE. */
export const inspectionOf = (path: string) => decodeURIComponent(path.split('?')[0]!.split('/').pop() ?? '');

/** Only what the pages of an inspection show, never the author. */
export function storedOnly(i: Inspection): StoredInspection {
  return {
    id: i.id,
    hiveId: i.hiveId,
    date: i.date,
    isAllDay: i.isAllDay,
    notes: i.notes,
    observations: i.observations,
    status: i.status,
    ...(i.score === undefined ? {} : { score: i.score }),
    actions: i.actions.map((a) => ({
      id: a.id,
      date: a.date,
      type: a.type,
      ...(a.notes === undefined ? {} : { notes: a.notes }),
      ...(a.details === undefined ? {} : { details: a.details }),
    })),
    temperature: i.temperature ?? null,
    weatherConditions: i.weatherConditions ?? null,
    ...(i.updatedAt === undefined ? {} : { updatedAt: i.updatedAt }),
  };
}

/**
 * stored after the body of a PATCH. New observations drop the score: the
 * module calculates it anew. Actions given replace the old ones.
 */
export function applyUpdate(stored: StoredInspection, body: Record<string, unknown>): StoredInspection {
  const out: StoredInspection = { ...stored };
  if (typeof body.date === 'string') out.date = body.date;
  if (typeof body.isAllDay === 'boolean') out.isAllDay = body.isAllDay;
  if (typeof body.status === 'string') out.status = body.status as Inspection['status'];
  if ('notes' in body) out.notes = typeof body.notes === 'string' && body.notes !== '' ? body.notes : null;
  if ('temperature' in body) out.temperature = typeof body.temperature === 'number' ? body.temperature : null;
  if ('weatherConditions' in body) out.weatherConditions = typeof body.weatherConditions === 'string' ? body.weatherConditions : null;
  if (typeof body.observations === 'object' && body.observations !== null) {
    out.observations = { ...stored.observations, ...(body.observations as Partial<Observations>) };
    delete out.score;
  }
  if (Array.isArray(body.actions)) {
    out.actions = (body.actions as ActionInput[]).map((a, i) => ({
      id: `${stored.id}-${i}`,
      date: out.date,
      type: a.type,
      ...(a.notes === undefined ? {} : { notes: a.notes }),
      details: a.details,
    }));
  }
  return out;
}

const editsOf = (entries: QueueEntry[], id: string) => entries.filter((e) => isEdit(e) && inspectionOf(e.path) === id);

/**
 * The marks of a waiting inspection.delete of inspection id: deleting
 * while it waits, conflict once the module refused it.
 */
export function deleteMarks(entries: QueueEntry[], id: string): { deleting?: true; conflict?: true } {
  const e = entries.find((x) => isDeleteOf(x, id));
  if (!e) return {};
  return e.state === 'conflict' ? { conflict: true } : { deleting: true };
}

/** stored with the newest edit of it in entries, marked while its delete waits. */
function project(stored: StoredInspection, at: string, entries: QueueEntry[]): LocalInspection {
  const last = editsOf(entries, stored.id).pop();
  const marks = deleteMarks(entries, stored.id);
  return {
    ...(last ? applyUpdate(stored, last.body) : stored),
    createdByUserName: null,
    offlineAt: at,
    pending: !!last && last.state !== 'conflict',
    conflict: last?.state === 'conflict' || marks.conflict === true,
    ...(marks.deleting ? { deleting: true } : {}),
  };
}

/** The fresh snapshots insp:*: younger than 7 days. */
async function freshSnapshots(now: Date): Promise<{ at: string; data: StoredInspection[] }[]> {
  const out = [];
  for (const key of await snapshotKeys()) {
    if (!key.startsWith('insp:')) continue;
    const snap = await getSnapshot<StoredInspection[]>(key);
    if (snap && now.getTime() - Date.parse(snap.at) <= SNAPSHOT_MAX_AGE_MS) out.push(snap);
  }
  return out;
}

/** The waiting inspection.create entries, only while they are this tab's (ownEntries), else none. */
async function ownCreates(): Promise<QueueEntry[]> {
  if (!(await ownEntries())) return [];
  return (await listCommands()).filter((e) => e.kind === 'inspection.create');
}

/** The new inspection id while its inspection.create waits and is this tab's, else null. */
export async function unsentInspection(id: string): Promise<LocalInspection | null> {
  const entry = (await ownCreates()).find((e) => isCreateOf(e, id));
  return entry ? createdInspection(entry) : null;
}

/** The plan id from a fresh snapshot plan:*, with when that was stored. */
async function storedPlan(id: string, now: Date): Promise<{ at: string; plan: StoredPlan } | null> {
  for (const key of await snapshotKeys()) {
    if (!key.startsWith('plan:')) continue;
    const snap = await getSnapshot<StoredPlan[]>(key);
    if (!snap || now.getTime() - Date.parse(snap.at) > SNAPSHOT_MAX_AGE_MS) continue;
    const plan = snap.data.find((p) => p.id === id);
    if (plan) return { at: snap.at, plan };
  }
  return null;
}

/**
 * Planned inspection id as the device has it: from plan: or this tab's
 * waiting plan.create, after its waiting plan.* entries, with the newest
 * plan.record over it; null without either or once a cancel waits.
 */
async function plannedInspection(id: string, entries: QueueEntry[], now: Date, own: boolean): Promise<LocalInspection | null> {
  const steps = entries.filter((e) => isPlanStep(e) && planOf(e) === id);
  const kept = await storedPlan(id, now);
  const create = own ? steps.find((e) => e.kind === 'plan.create') : undefined;
  if (!kept && !create) return null;
  const [plan] = projectPlans(kept ? [kept.plan] : [], steps.filter((e) => e.kind !== 'plan.record' && (own || e.kind !== 'plan.create')));
  if (!plan) return null;
  const conflict = steps.some((e) => e.state === 'conflict');
  // A waiting move or create of the plan changes its updatedAt: ifUpdatedAt would fail on it.
  const moved = steps.some((e) => (e.kind === 'plan.create' || e.kind === 'plan.reschedule') && e.state !== 'conflict');
  const base = kept?.plan.updatedAt;
  const recordable = own && mayRecord({ conflict, created: create !== undefined, updatedAt: base, extra: kept?.plan.extra });
  const stored: StoredInspection = {
    id,
    hiveId: plan.hiveId,
    date: plan.date,
    isAllDay: plan.isAllDay,
    notes: plan.notes ?? null,
    observations: NO_OBSERVATIONS,
    status: 'SCHEDULED',
    actions: [],
    temperature: null,
    weatherConditions: null,
    ...(base === undefined || moved ? {} : { updatedAt: base }),
  };
  const record = steps.filter((e) => e.kind === 'plan.record').pop();
  return {
    ...(record ? applyUpdate(stored, record.body) : stored),
    createdByUserName: null,
    offlineAt: kept?.at ?? create?.createdAt ?? now.toISOString(),
    pending: steps.some((e) => e.state !== 'conflict'),
    conflict,
    planned: true,
    ...(recordable ? { recordable } : {}),
  };
}

/**
 * Inspection id as the device has it: a new one from its waiting
 * inspection.create, else from a fresh snapshot with its waiting edit,
 * else a planned one (plannedInspection); null without any.
 */
export async function localInspection(id: string, now = new Date()): Promise<LocalInspection | null> {
  const unsent = await unsentInspection(id);
  if (unsent) return unsent;
  const entries = await listCommands();
  for (const snap of await freshSnapshots(now)) {
    const stored = snap.data.find((i) => i.id === id);
    if (stored) return project(stored, snap.at, entries);
  }
  return plannedInspection(id, entries, now, await ownEntries());
}

/**
 * The inspections of a hive on the device, the new ones that wait among
 * them and the planned ones recorded offline (plan.record COMPLETED), each
 * with its waiting edit, newest first.
 */
export async function localInspections(hiveId: string, now = new Date()): Promise<LocalInspection[]> {
  const entries = await listCommands();
  const own = await ownEntries();
  const unsent = (own ? entries.filter((e) => e.kind === 'inspection.create') : []).filter((e) => e.body.hiveId === hiveId).map(createdInspection);
  const ids = new Set(unsent.map((i) => i.id));
  const stored = (await freshSnapshots(now)).flatMap((snap) =>
    snap.data.filter((i) => i.hiveId === hiveId && !ids.has(i.id)).map((i) => project(i, snap.at, entries)),
  );
  for (const i of stored) ids.add(i.id);
  const recorded: LocalInspection[] = [];
  for (const id of new Set(entries.filter((e) => e.kind === 'plan.record' && e.hiveId === hiveId).map(planOf))) {
    if (ids.has(id)) continue;
    const i = await plannedInspection(id, entries, now, own);
    if (i?.status === 'COMPLETED') recorded.push(i);
  }
  return [...unsent, ...stored, ...recorded].sort((a, b) => b.date.localeCompare(a.date) || b.id.localeCompare(a.id));
}

/**
 * After an inspection.update went through (with network or by the sync):
 * the inspection in insp: takes its body and the updatedAt of the answer,
 * so the next edit without network starts from there.
 */
export async function followUpdate(cmd: Pick<SaveCommand, 'kind' | 'path' | 'body'>, answer: unknown): Promise<void> {
  if (cmd.kind !== 'inspection.update') return;
  const id = inspectionOf(cmd.path);
  const updatedAt = (answer as { updatedAt?: unknown } | undefined)?.updatedAt;
  for (const key of await snapshotKeys()) {
    if (!key.startsWith('insp:') || !(await getSnapshot<StoredInspection[]>(key))?.data.some((i) => i.id === id)) continue;
    await updateSnapshot<StoredInspection[]>(key, (list) =>
      list.map((i) => (i.id === id ? { ...applyUpdate(i, cmd.body), ...(typeof updatedAt === 'string' ? { updatedAt } : {}) } : i)),
    );
  }
}

/**
 * After an inspection.delete went through (with network or by the sync):
 * the inspection leaves insp:, so the device does not show it again.
 */
export async function followDelete(cmd: Pick<SaveCommand, 'kind' | 'path'>): Promise<void> {
  if (cmd.kind !== 'inspection.delete') return;
  const id = inspectionOf(cmd.path);
  for (const key of await snapshotKeys()) {
    if (!key.startsWith('insp:') || !(await getSnapshot<StoredInspection[]>(key))?.data.some((i) => i.id === id)) continue;
    await updateSnapshot<StoredInspection[]>(key, (list) => list.filter((i) => i.id !== id));
  }
}

/** The parts of an inspection "Meine Änderung anwenden" names. */
export const EDIT_FIELDS = ['date', 'status', 'notes', 'observations', 'weather', 'actions'] as const;
export type EditField = (typeof EDIT_FIELDS)[number];

const isEmpty = (v: unknown) => v === null || v === undefined || v === '' || (Array.isArray(v) && v.length === 0);

/** JSON with sorted keys and without empty values, so that equal content compares equal. */
function canonical(v: unknown): string {
  if (Array.isArray(v)) return `[${v.map(canonical).join(',')}]`;
  if (typeof v === 'object' && v !== null) {
    const entries = Object.entries(v as Record<string, unknown>)
      .filter(([, x]) => !isEmpty(x))
      .sort(([a], [b]) => a.localeCompare(b));
    return `{${entries.map(([k, x]) => `${JSON.stringify(k)}:${canonical(x)}`).join(',')}}`;
  }
  return JSON.stringify(v);
}

/** Lists of observations count as sets. */
function observationsOf(v: unknown): unknown {
  if (typeof v !== 'object' || v === null) return {};
  return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, Array.isArray(x) ? [...(x as string[])].sort() : x]));
}

/**
 * Where an edit (the body of its PATCH) differs from the inspection as the
 * module has it now: only the parts the body sets. Names parts, never values.
 */
export function changedFields(body: Record<string, unknown>, current: Inspection): EditField[] {
  const out = new Set<EditField>();
  if (
    (typeof body.date === 'string' && Date.parse(body.date) !== Date.parse(current.date)) ||
    (typeof body.isAllDay === 'boolean' && body.isAllDay !== current.isAllDay)
  ) {
    out.add('date');
  }
  if (typeof body.status === 'string' && body.status !== current.status) out.add('status');
  if ('notes' in body && (body.notes || '') !== (current.notes || '')) out.add('notes');
  if ('observations' in body && canonical(observationsOf(body.observations)) !== canonical(observationsOf(current.observations))) {
    out.add('observations');
  }
  if (
    ('temperature' in body && (body.temperature ?? null) !== (current.temperature ?? null)) ||
    ('weatherConditions' in body && (body.weatherConditions || '') !== (current.weatherConditions || ''))
  ) {
    out.add('weather');
  }
  if (Array.isArray(body.actions) && canonical(body.actions) !== canonical(current.actions.map(toActionInput))) out.add('actions');
  return EDIT_FIELDS.filter((f) => out.has(f));
}
