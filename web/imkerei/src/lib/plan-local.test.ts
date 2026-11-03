import { describe, expect, it } from 'vitest';
import { action, apiary, hive, inspection, ME } from '@/test/fake-server';
import { bindTab } from '@/test/helpers';
import { saveApiaries, saveHives, savePlans, type StoredPlan } from './offline';
import { localPlans, type PlanStep, projectPlans } from './plan-local';
import { enqueue, getSnapshot, type QueueEntry } from './queue';
import { patchCommand } from '../test/queue-store';
import { planCancelCommand, planCreateCommand, planRecordCommand, planRescheduleCommand, type SaveCommand } from './save';

const NOW = new Date('2026-11-02T09:00:00.000Z');
const DAY = 24 * 60 * 60 * 1000;
const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' };

const BASE: StoredPlan[] = [
  { id: 'p1', hiveId: 'h1', date: '2026-11-02T11:00:00.000Z', isAllDay: true },
  { id: 'p2', hiveId: 'h2', date: '2026-11-03T11:00:00.000Z', isAllDay: true },
];

/** A command as an entry of the queue at NOW + ms. */
function step(cmd: SaveCommand, ms: number, hiveId: string, state: QueueEntry['state'] = 'waiting'): PlanStep {
  return { ...cmd, createdAt: new Date(NOW.getTime() + ms).toISOString(), state, hiveId };
}

describe('projectPlans', () => {
  const plain = (p: StoredPlan) => ({ ...p, pending: false, conflict: false });

  it('is the snapshot without steps, oldest first', () => {
    expect(projectPlans([...BASE].reverse(), [])).toEqual(BASE.map(plain));
  });

  it('applies create, reschedule and cancel by createdAt, not by the order given', () => {
    const create = planCreateCommand({ hiveId: 'h2', date: '2026-11-02T11:00:00.000Z', isAllDay: true, id: 'p3' });
    const steps = [
      step(planCancelCommand('p2'), 2000, 'h2'),
      step(planRescheduleCommand('p3', { date: '2026-11-05T11:00:00.000Z' }), 3000, 'h2'),
      step(planRescheduleCommand('p1', { date: '2026-11-04T11:00:00.000Z' }), 1000, 'h1'),
      step(create, 2500, 'h2'),
    ];
    expect(projectPlans(BASE, steps)).toEqual([
      { id: 'p1', hiveId: 'h1', date: '2026-11-04T11:00:00.000Z', isAllDay: true, pending: true, conflict: false },
      { id: 'p3', hiveId: 'h2', date: '2026-11-05T11:00:00.000Z', isAllDay: true, created: true, pending: true, conflict: false },
    ]);
  });

  it('a cancel before the create of the same plan finds nothing; after it, the plan goes', () => {
    const create = planCreateCommand({ hiveId: 'h1', date: '2026-11-02T11:00:00.000Z', isAllDay: true, id: 'p9' });
    expect(projectPlans([], [step(planCancelCommand('p9'), 1000, 'h1'), step(create, 2000, 'h1')]).map((p) => p.id)).toEqual(['p9']);
    expect(projectPlans([], [step(create, 1000, 'h1'), step(planCancelCommand('p9'), 2000, 'h1')])).toEqual([]);
  });

  it('a refused cancel keeps the plan with its conflict; a refused move marks it', () => {
    const steps = [step(planCancelCommand('p1'), 1000, 'h1', 'conflict'), step(planRescheduleCommand('p2', { date: '2026-11-06T11:00:00.000Z' }), 2000, 'h2', 'conflict')];
    expect(projectPlans(BASE, steps)).toEqual([
      { ...BASE[0], pending: false, conflict: true },
      { ...BASE[1], date: '2026-11-06T11:00:00.000Z', pending: false, conflict: true },
    ]);
  });

  it('leaves other kinds out', () => {
    const other = { kind: 'inspection.update', path: '/api/inspections/p1', body: { status: 'CANCELLED' }, createdAt: NOW.toISOString(), state: 'waiting', hiveId: 'h1' } as PlanStep;
    expect(projectPlans(BASE, [other])).toEqual(BASE.map(plain));
  });
});

describe('localPlans', () => {
  async function stored(at = NOW) {
    await bindTab(ME, at);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, at);
    await saveHives('a1', [hive({ id: 'h1' }), hive({ id: 'h2', name: 'Volk 2' })], at);
  }

  it('keeps id, hive, date, all day, notes, updatedAt and whether it has observations or actions; nothing else', async () => {
    await stored();
    const plain = inspection({ id: 'p1', hiveId: 'h1', date: BASE[0]!.date, notes: 'Mit Bernd', status: 'SCHEDULED', isAllDay: true, updatedAt: '2026-11-01T08:00:00.000Z' });
    const observed = inspection({ id: 'p2', hiveId: 'h2', date: BASE[1]!.date, status: 'SCHEDULED', notes: '', observations: { ...plain.observations, strength: 7 } });
    const acted = inspection({ id: 'p3', hiveId: 'h2', date: BASE[1]!.date, status: 'SCHEDULED', actions: [action({ id: 'x1', inspectionId: 'p3', type: 'NOTE' })] });
    await savePlans('a1', [plain, observed, acted], NOW);
    const snap = await getSnapshot<StoredPlan[]>('plan:a1');
    expect(snap?.data[0]).toEqual({ id: 'p1', hiveId: 'h1', date: BASE[0]!.date, isAllDay: true, notes: 'Mit Bernd', updatedAt: '2026-11-01T08:00:00.000Z', extra: false });
    expect(snap?.data.find((p) => p.id === 'p2')).toMatchObject({ notes: null, extra: true });
    expect(snap?.data.find((p) => p.id === 'p3')?.extra).toBe(true);
    expect(JSON.stringify(snap)).not.toContain('createdByUserName');
    expect(JSON.stringify(snap)).not.toContain('observations');
  });

  it('a plan of a waiting plan.create carries its notes; plan.record completed removes the plan, refused it stays', async () => {
    await stored();
    await savePlans('a1', [inspection({ id: 'p1', hiveId: 'h1', date: BASE[0]!.date, status: 'SCHEDULED', updatedAt: '2026-11-01T08:00:00.000Z' })], NOW);
    const create = await enqueue(
      { ...planCreateCommand({ hiveId: 'h2', date: BASE[1]!.date, isAllDay: true, notes: 'Weiselzelle prüfen' }), kind: 'plan.create' },
      { ...LABEL, hiveName: 'Volk 2' },
      'h2',
    );
    let plans = await localPlans('a1', NOW);
    expect(plans?.find((p) => p.id === create.body.id)).toMatchObject({ notes: 'Weiselzelle prüfen', created: true, pending: true });

    // Recorded, but still planned: day and notes follow.
    await enqueue(
      { ...planRecordCommand('p1', { date: '2026-11-04T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED', notes: 'Später' }), kind: 'plan.record' },
      LABEL,
      'h1',
    );
    expect((await localPlans('a1', NOW))?.find((p) => p.id === 'p1')).toMatchObject({ date: '2026-11-04T11:00:00.000Z', notes: 'Später', pending: true });

    const done = await enqueue({ ...planRecordCommand('p1', { status: 'COMPLETED', notes: 'Erledigt' }), kind: 'plan.record' }, LABEL, 'h1');
    plans = await localPlans('a1', NOW);
    expect(plans?.map((p) => p.id)).toEqual([String(create.body.id)]);
    await patchCommand({ ...done, state: 'conflict', status: 409 });
    plans = await localPlans('a1', NOW);
    // Refused: the plan stays as it was before the recording, with its conflict.
    expect(plans?.find((p) => p.id === 'p1')).toMatchObject({ conflict: true, date: '2026-11-04T11:00:00.000Z', notes: 'Später' });
  });

  it('keeps at most 100 plans, the oldest first', async () => {
    await stored();
    const many = Array.from({ length: 120 }, (_, i) => ({ id: `p${i}`, hiveId: 'h1', date: new Date(NOW.getTime() + (120 - i) * DAY).toISOString(), isAllDay: true }));
    await savePlans('a1', many, NOW);
    const data = (await getSnapshot<StoredPlan[]>('plan:a1'))!.data;
    expect(data).toHaveLength(100);
    expect(data[0]!.id).toBe('p119');
    expect(data[99]!.id).toBe('p20');
  });

  it('is the snapshot with the waiting entries of its hives', async () => {
    await stored();
    await savePlans('a1', BASE, NOW);
    await enqueue({ ...planCancelCommand('p2'), kind: 'plan.cancel' }, { ...LABEL, hiveName: 'Volk 2' }, 'h2');
    const create = await enqueue(
      { ...planCreateCommand({ hiveId: 'h2', date: BASE[0]!.date, isAllDay: true }), kind: 'plan.create' },
      { ...LABEL, hiveName: 'Volk 2' },
      'h2',
    );
    // Another apiary's hive stays out.
    await enqueue({ ...planCreateCommand({ hiveId: 'hx', date: BASE[0]!.date, isAllDay: true }), kind: 'plan.create' }, LABEL, 'hx');
    const plans = await localPlans('a1', NOW);
    expect(Object.fromEntries((plans ?? []).map((p) => [p.id, p.pending]))).toEqual({ p1: false, [String(create.body.id)]: true });
    await patchCommand({ ...create, state: 'conflict', status: 404 });
    expect((await localPlans('a1', NOW))?.find((p) => p.id === create.body.id)?.conflict).toBe(true);
  });

  it('is null without a snapshot and entries, and with one older than 7 days and no entries', async () => {
    await stored();
    expect(await localPlans('a1', NOW)).toBeNull();
    await savePlans('a1', BASE, NOW);
    expect(await localPlans('a1', new Date(NOW.getTime() + 7 * DAY))).not.toBeNull();
    expect(await localPlans('a1', new Date(NOW.getTime() + 7 * DAY + 1))).toBeNull();
    // An entry keeps it.
    await enqueue({ ...planCancelCommand('p1'), kind: 'plan.cancel' }, LABEL, 'h1');
    expect((await localPlans('a1', new Date(NOW.getTime() + 8 * DAY)))?.map((p) => p.id)).toEqual(['p2']);
  });

  it('is an empty list with an empty snapshot', async () => {
    await stored();
    await savePlans('a1', [], NOW);
    expect(await localPlans('a1', NOW)).toEqual([]);
  });

  it('savePlans writes nothing while the tab binds no account', async () => {
    await savePlans('a1', BASE, NOW);
    expect(await getSnapshot('plan:a1')).toBeUndefined();
  });

  it('saveApiaries drops plan: of apiaries no longer listed', async () => {
    await stored();
    await saveApiaries({ apiaries: [apiary(), apiary({ id: 'a2', name: 'Waldrand' })], pendingMemberships: 0 }, NOW);
    await savePlans('a1', BASE, NOW);
    await savePlans('a2', BASE, NOW);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, NOW);
    expect(await getSnapshot('plan:a1')).toBeDefined();
    expect(await getSnapshot('plan:a2')).toBeUndefined();
  });
});
