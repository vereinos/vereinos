import { describe, expect, it } from 'vitest';
import { applyStep, batchOnly, currentOf, draftBatch, projectBatch, type Step, type StoredBatch, type StoredBatchHive } from './batch-local';
import { batchInspectCommand, batchLeaveOutCommand, batchSkipCommand, batchStartCommand, updateInspectionCommand } from './save';

const T0 = Date.parse('2026-11-02T09:00:00.000Z');
const at = (min: number) => new Date(T0 + min * 60_000).toISOString();

function entry(hiveId: string, order: number, over: Partial<StoredBatchHive> = {}): StoredBatchHive {
  return {
    id: `e-${hiveId}`,
    hiveId,
    order,
    status: 'PENDING',
    inspectionId: null,
    completedAt: null,
    skippedCount: 0,
    hive: { id: hiveId, name: `Volk ${hiveId}`, status: 'ACTIVE', apiaryId: 'a1' },
    ...over,
  };
}

function base(hives: StoredBatchHive[], over: Partial<StoredBatch> = {}): StoredBatch {
  return { id: 'b1', name: 'Herbst', apiaryId: 'a1', status: 'IN_PROGRESS', startedAt: at(0), createdAt: at(-5), hives, ...over };
}

/** The steps at minute 1, 2, …, in that order. */
function timed(...steps: Step[]): Step[] {
  return steps.map((s, i) => ({ ...s, createdAt: at(i + 1) }));
}

const skip = (hiveId: string) => batchSkipCommand('b1', hiveId);
const inspect = (hiveId: string, id = `i-${hiveId}`) => batchInspectCommand('b1', { id, hiveId, date: at(0) });
const leaveOut = (hiveId: string) => batchLeaveOutCommand('b1', hiveId);

const order = (b: { hives: StoredBatchHive[] }) => b.hives.map((h) => `${h.hiveId}:${h.order}:${h.status}:${h.skippedCount}`);

// The cases of store/batches_test.go (TestBatchProgress, TestMigration0011,
// TestBatchReplay) and the rules of store/batches.go.
describe('projectBatch', () => {
  const cases: {
    name: string;
    base: StoredBatch;
    steps: Step[];
    order: string[];
    current: string | null;
    status: StoredBatch['status'];
    progress?: { completed: number; pending: number; cancelled: number };
  }[] = [
    {
      name: 'start: DRAFT becomes IN_PROGRESS',
      base: base([entry('h1', 0), entry('h2', 1)], { status: 'DRAFT', startedAt: null }),
      steps: timed(batchStartCommand('b1')),
      order: ['h1:0:PENDING:0', 'h2:1:PENDING:0'],
      current: 'h1',
      status: 'IN_PROGRESS',
    },
    {
      name: 'skip of a DRAFT has no effect',
      base: base([entry('h1', 0), entry('h2', 1)], { status: 'DRAFT', startedAt: null }),
      steps: timed(skip('h1')),
      order: ['h1:0:PENDING:0', 'h2:1:PENDING:0'],
      current: 'h1',
      status: 'DRAFT',
    },
    {
      name: 'skip moves the current hive to the end and counts it',
      base: base([entry('h1', 0), entry('h2', 1), entry('h3', 2)]),
      steps: timed(skip('h1')),
      order: ['h2:1:PENDING:0', 'h3:2:PENDING:0', 'h1:3:PENDING:1'],
      current: 'h2',
      status: 'IN_PROGRESS',
    },
    {
      name: 'skip twice counts twice, max(order)+1 each time',
      base: base([entry('h1', 0), entry('h2', 1)]),
      steps: timed(skip('h1'), skip('h2'), skip('h1')),
      order: ['h2:3:PENDING:1', 'h1:4:PENDING:2'],
      current: 'h2',
      status: 'IN_PROGRESS',
    },
    {
      name: 'skip of a hive that is not current has no effect',
      base: base([entry('h1', 0), entry('h2', 1)]),
      steps: timed(skip('h2')),
      order: ['h1:0:PENDING:0', 'h2:1:PENDING:0'],
      current: 'h1',
      status: 'IN_PROGRESS',
    },
    {
      name: 'inspect completes the current hive with its inspection',
      base: base([entry('h1', 0), entry('h2', 1)]),
      steps: timed(inspect('h1')),
      order: ['h1:0:COMPLETED:0', 'h2:1:PENDING:0'],
      current: 'h2',
      status: 'IN_PROGRESS',
      progress: { completed: 1, pending: 1, cancelled: 0 },
    },
    {
      name: 'inspect of a hive that is not current has no effect',
      base: base([entry('h1', 0), entry('h2', 1)]),
      steps: timed(inspect('h2')),
      order: ['h1:0:PENDING:0', 'h2:1:PENDING:0'],
      current: 'h1',
      status: 'IN_PROGRESS',
    },
    {
      name: 'leaving out a pending hive cancels it',
      base: base([entry('h1', 0), entry('h2', 1), entry('h3', 2)]),
      steps: timed(leaveOut('h2')),
      order: ['h1:0:PENDING:0', 'h2:1:CANCELLED:0', 'h3:2:PENDING:0'],
      current: 'h1',
      status: 'IN_PROGRESS',
      progress: { completed: 0, pending: 2, cancelled: 1 },
    },
    {
      name: 'leaving out a completed hive keeps it completed',
      base: base([entry('h1', 0, { status: 'COMPLETED', inspectionId: 'i1', completedAt: at(-1) }), entry('h2', 1)]),
      steps: timed(leaveOut('h1')),
      order: ['h1:0:COMPLETED:0', 'h2:1:PENDING:0'],
      current: 'h2',
      status: 'IN_PROGRESS',
    },
    {
      name: 'leaving out the last pending hive of a DRAFT completes it',
      base: base([entry('h1', 0)], { status: 'DRAFT', startedAt: null }),
      steps: timed(leaveOut('h1')),
      order: ['h1:0:CANCELLED:0'],
      current: null,
      status: 'COMPLETED',
    },
    {
      name: 'leaving out a hive not in the batch has no effect',
      base: base([entry('h1', 0)]),
      steps: timed(leaveOut('h9')),
      order: ['h1:0:PENDING:0'],
      current: 'h1',
      status: 'IN_PROGRESS',
    },
    {
      name: 'the last hive completes the batch',
      base: base([entry('h1', 0), entry('h2', 1), entry('h3', 2)]),
      steps: timed(batchStartCommand('b1'), inspect('h1'), skip('h2'), leaveOut('h3'), inspect('h2')),
      order: ['h1:0:COMPLETED:0', 'h3:2:CANCELLED:0', 'h2:3:COMPLETED:1'],
      current: null,
      status: 'COMPLETED',
      progress: { completed: 2, pending: 0, cancelled: 1 },
    },
    {
      name: 'nothing after the end: a skip of a completed batch has no effect',
      base: base([entry('h1', 0, { status: 'COMPLETED', inspectionId: 'i1' })], { status: 'COMPLETED' }),
      steps: timed(skip('h1'), inspect('h1', 'i2')),
      order: ['h1:0:COMPLETED:0'],
      current: null,
      status: 'COMPLETED',
    },
    {
      name: 'the update of a planned inspection in the group changes nothing',
      base: base([entry('h1', 0)]),
      steps: timed(updateInspectionCommand('p1', { status: 'CANCELLED' })),
      order: ['h1:0:PENDING:0'],
      current: 'h1',
      status: 'IN_PROGRESS',
    },
  ];

  for (const c of cases) {
    it(c.name, () => {
      const b = projectBatch(c.base, c.steps, T0 + 12.5 * 60_000);
      expect(order(b)).toEqual(c.order);
      expect(currentOf(b)?.batchInspectionHive.hiveId ?? null).toBe(c.current);
      expect(b.status).toBe(c.status);
      if (c.progress) expect(b.progress).toMatchObject(c.progress);
      expect(b.progress.total).toBe(c.base.hives.length);
      expect(b.progress.averageMinutesPerHive).toBeNull();
      expect(b.progress.estimatedRemainingMinutes).toBeNull();
    });
  }

  it('applies the steps by createdAt, whatever order they come in', () => {
    const b = base([entry('h1', 0), entry('h2', 1)]);
    const [first, second] = timed(skip('h1'), skip('h2'));
    expect(order(projectBatch(b, [second!, first!]))).toEqual(order(projectBatch(b, [first!, second!])));
  });

  it('takes start time, inspection and completion from the steps', () => {
    const [start, done] = timed(batchStartCommand('b1'), inspect('h1', 'insp-1'));
    const b = projectBatch(base([entry('h1', 0)], { status: 'DRAFT', startedAt: null }), [start!, done!], T0 + 30 * 60_000);
    expect(b.startedAt).toBe(at(1));
    expect(b.hives[0]).toMatchObject({ status: 'COMPLETED', inspectionId: 'insp-1', completedAt: at(2) });
    expect(b.completedAt).toBe(at(2));
    expect(b.progress.elapsedMinutes).toBe(29);
  });

  it('counts no minutes before the start', () => {
    expect(projectBatch(base([entry('h1', 0)], { status: 'DRAFT', startedAt: null }), []).progress.elapsedMinutes).toBeNull();
  });

  it('gives position and neighbours like GET …/current', () => {
    const b = projectBatch(base([entry('h1', 0, { status: 'COMPLETED' }), entry('h2', 1), entry('h3', 2)]), []);
    expect(currentOf(b)).toMatchObject({ position: 2, hasNext: true, hasPrevious: true, batchInspectionHive: { hiveId: 'h2' } });
  });

  it('applyStep leaves the base alone when a step does not fit', () => {
    const b = base([entry('h1', 0)]);
    expect(applyStep(b, { ...skip('h2') })).toBe(b);
  });
});

describe('the stored batch', () => {
  it('keeps only its fields', () => {
    const stored = batchOnly({
      ...base([{ ...entry('h1', 0), extra: 'x' } as StoredBatchHive]),
      completedAt: null,
      updatedAt: at(0),
      progress: { total: 1, completed: 0, pending: 1, cancelled: 0, elapsedMinutes: 1, averageMinutesPerHive: null, estimatedRemainingMinutes: null },
    });
    expect(Object.keys(stored).sort()).toEqual(['apiaryId', 'createdAt', 'hives', 'id', 'name', 'startedAt', 'status']);
    expect(Object.keys(stored.hives[0]!).sort()).toEqual(['completedAt', 'hive', 'hiveId', 'id', 'inspectionId', 'order', 'skippedCount', 'status']);
    expect(Object.keys(stored.hives[0]!.hive!).sort()).toEqual(['apiaryId', 'id', 'name', 'status']);
  });

  it('a draft made offline has the hive as entry ID and the order of the list', () => {
    const d = draftBatch({ id: 'b9', name: 'Neu', apiaryId: 'a1', createdAt: at(0) }, [
      { id: 'h2', name: 'Volk 2', status: 'ACTIVE' },
      { id: 'h1', name: 'Volk 1', status: 'ACTIVE' },
    ]);
    expect(d).toMatchObject({ id: 'b9', status: 'DRAFT', startedAt: null });
    expect(d.hives.map((h) => [h.id, h.hiveId, h.order, h.hive?.name])).toEqual([
      ['h2', 'h2', 0, 'Volk 2'],
      ['h1', 'h1', 1, 'Volk 1'],
    ]);
  });
});
