// The progress of a batch inspection on the device (2g-ii-b): a base (the
// last state of the module, or the draft a create made offline) plus the
// steps that wait in the offline queue, applied by the rules of the store
// (modules/imkerei/internal/store/batches.go). Pure functions; a step that
// does not fit here has no effect, the module then reports the conflict.
import type { Batch, BatchCurrent, BatchHive } from '@/types';
import type { SaveCommand } from './save';

/** What a snapshot batch:<id> keeps of an entry: no names but that of the hive. */
export type StoredBatchHive = Pick<BatchHive, 'id' | 'hiveId' | 'order' | 'status' | 'inspectionId' | 'completedAt' | 'skippedCount' | 'hive'>;

/** What a snapshot batch:<id> keeps of a batch inspection. */
export interface StoredBatch {
  id: string;
  name: string;
  apiaryId: string;
  status: Batch['status'];
  startedAt: string | null;
  createdAt: string;
  hives: StoredBatchHive[];
}

/** A step of the queue as projectBatch needs it. */
export type Step = Pick<SaveCommand, 'kind' | 'path' | 'body' | 'createdAt'> & { id?: string };

const byOrder = (a: StoredBatchHive, b: StoredBatchHive) => a.order - b.order || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0);

/** Only the fields of StoredBatch, so nothing else of the module lands in the browser. */
export function batchOnly(b: Batch | StoredBatch): StoredBatch {
  return {
    id: b.id,
    name: b.name,
    apiaryId: b.apiaryId,
    status: b.status,
    startedAt: b.startedAt,
    createdAt: b.createdAt,
    hives: b.hives.map((h) => ({
      id: h.id,
      hiveId: h.hiveId,
      order: h.order,
      status: h.status,
      inspectionId: h.inspectionId,
      completedAt: h.completedAt,
      skippedCount: h.skippedCount,
      hive: h.hive && { id: h.hive.id, name: h.hive.name, status: h.hive.status, apiaryId: h.hive.apiaryId },
    })),
  };
}

/** The draft a create made without network: entries in the order chosen, the hive ID as their ID. */
export function draftBatch(
  input: { id: string; name: string; apiaryId: string; createdAt: string },
  hives: { id: string; name: string; status: NonNullable<BatchHive['hive']>['status'] }[],
): StoredBatch {
  return {
    id: input.id,
    name: input.name,
    apiaryId: input.apiaryId,
    status: 'DRAFT',
    startedAt: null,
    createdAt: input.createdAt,
    hives: hives.map((h, order) => ({
      id: h.id,
      hiveId: h.id,
      order,
      status: 'PENDING',
      inspectionId: null,
      completedAt: null,
      skippedCount: 0,
      hive: { id: h.id, name: h.name, status: h.status, apiaryId: input.apiaryId },
    })),
  };
}

/** The first PENDING entry by order, then ID, as current() of the store. */
function currentIndex(hives: StoredBatchHive[]): number {
  return hives.findIndex((h) => h.status === 'PENDING');
}

/** The hive in the path …/hives/{hiveId} of a leave-out. */
const leftOut = (path: string) => decodeURIComponent(path.split('/').pop() ?? '');

/** completeIfDone: without a PENDING entry the batch is COMPLETED. */
function completeIfDone(b: StoredBatch): StoredBatch {
  if (b.status === 'COMPLETED' || b.hives.some((h) => h.status === 'PENDING')) return b;
  return { ...b, status: 'COMPLETED' };
}

/** b after step, by the rules of the store; b itself when the step does not fit. */
export function applyStep(b: StoredBatch, step: Step): StoredBatch {
  const hives = [...b.hives].sort(byOrder);
  switch (step.kind) {
    case 'batch.start':
      return b.status === 'DRAFT' ? { ...b, status: 'IN_PROGRESS', startedAt: step.createdAt } : b;
    case 'batch.skip': {
      const i = currentIndex(hives);
      if (b.status !== 'IN_PROGRESS' || i < 0 || hives[i]!.hiveId !== step.body.hiveId) return b;
      const last = Math.max(0, ...hives.map((h) => h.order));
      hives[i] = { ...hives[i]!, order: last + 1, skippedCount: hives[i]!.skippedCount + 1 };
      return { ...b, hives: hives.sort(byOrder) };
    }
    case 'batch.inspect': {
      const i = currentIndex(hives);
      if (b.status !== 'IN_PROGRESS' || i < 0 || hives[i]!.hiveId !== step.body.hiveId) return b;
      const id = typeof step.body.id === 'string' ? step.body.id : null;
      hives[i] = { ...hives[i]!, status: 'COMPLETED', inspectionId: id, completedAt: step.createdAt };
      return completeIfDone({ ...b, hives });
    }
    case 'batch.leaveOut': {
      const hiveId = leftOut(step.path);
      const i = hives.findIndex((h) => h.hiveId === hiveId);
      if (i < 0 || hives[i]!.status === 'CANCELLED' || b.status === 'COMPLETED') return b;
      if (hives[i]!.status === 'PENDING') hives[i] = { ...hives[i]!, status: 'CANCELLED' };
      return completeIfDone({ ...b, hives });
    }
    default:
      // create (its draft is the base) and the update of a planned inspection
      return b;
  }
}

const byTime = (a: Step, b: Step) => a.createdAt.localeCompare(b.createdAt) || (a.id ?? '').localeCompare(b.id ?? '');

/**
 * The batch as the module would answer it after steps: base plus the
 * waiting, sending and conflicting entries of its group by createdAt.
 * progress counts the entries, elapsedMinutes runs from startedAt; the two
 * estimates stay null.
 */
export function projectBatch(base: StoredBatch, steps: Step[], now: Date | number = Date.now()): Batch {
  let b = batchOnly(base);
  let completedAt: string | null = null;
  for (const step of [...steps].sort(byTime)) {
    const next = applyStep(b, step);
    if (next.status === 'COMPLETED' && b.status !== 'COMPLETED') completedAt = step.createdAt;
    b = next;
  }
  const hives = [...b.hives].sort(byOrder);
  const count = (status: BatchHive['status']) => hives.filter((h) => h.status === status).length;
  const at = typeof now === 'number' ? now : now.getTime();
  return {
    ...b,
    hives,
    completedAt,
    updatedAt: b.createdAt,
    progress: {
      total: hives.length,
      completed: count('COMPLETED'),
      pending: count('PENDING'),
      cancelled: count('CANCELLED'),
      elapsedMinutes: b.startedAt === null ? null : Math.max(0, Math.floor((at - Date.parse(b.startedAt)) / 60_000)),
      averageMinutesPerHive: null,
      estimatedRemainingMinutes: null,
    },
  };
}

/** The current hive of b as GET …/current answers it, null without a PENDING entry. */
export function currentOf(b: Batch): BatchCurrent | null {
  const hives = [...b.hives].sort(byOrder);
  const i = currentIndex(hives);
  if (i < 0) return null;
  return { batchInspectionHive: hives[i]!, position: i + 1, hasNext: i + 1 < hives.length, hasPrevious: i > 0 };
}
