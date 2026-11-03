import { describe, expect, it, vi } from 'vitest';
import { json, UUID_V4 } from '@/test/fake-server';
import { ApiError } from './api';
import {
  batchCreateCommand,
  batchInspectCommand,
  batchLeaveOutCommand,
  batchOf,
  batchSkipCommand,
  batchStartCommand,
  Commands,
  createInspectionCommand,
  createQuickCheckCommand,
  newId,
  type SaveCommand,
  submit,
  updateInspectionCommand,
} from './save';

const inspectionInput = { hiveId: 'h1', date: '2026-11-02T09:00:00.000Z', isAllDay: false, status: 'COMPLETED' as const, observations: { queenSeen: true } };
const quickCheckInput = { hiveId: 'h1', apiaryId: 'a1', date: '2026-11-02T09:00:00.000Z', tags: ['calm' as const], note: 'ruhig' };

describe('commands', () => {
  it.each<[string, () => SaveCommand]>([
    ['inspection.create', () => createInspectionCommand(inspectionInput)],
    ['inspection.update', () => updateInspectionCommand('i1', { status: 'CANCELLED', notes: undefined })],
    ['quickCheck.create', () => createQuickCheckCommand(quickCheckInput)],
    ['batch.inspect', () => batchInspectCommand('b1', { ...inspectionInput, actions: [{ type: 'NOTE', details: { type: 'NOTE', content: 'x' } }] })],
    ['batch.create', () => batchCreateCommand({ id: 'b1', name: 'Herbst', apiaryId: 'a1', hiveIds: ['h2', 'h1'] })],
    ['batch.start', () => batchStartCommand('b1')],
    ['batch.skip', () => batchSkipCommand('b1', 'h1')],
    ['batch.leaveOut', () => batchLeaveOutCommand('b1', 'h1')],
  ])('%s is plain JSON', (kind, build) => {
    const cmd = build();
    expect(cmd.kind).toBe(kind);
    expect(JSON.parse(JSON.stringify(cmd))).toEqual(cmd);
    expect(cmd.id).toMatch(UUID_V4);
    expect(Date.parse(cmd.createdAt)).not.toBeNaN();
  });

  it('give a new record a UUID v4 and keep one given', () => {
    const cmd = createInspectionCommand(inspectionInput);
    expect(cmd).toMatchObject({ method: 'POST', path: '/api/inspections', body: { ...inspectionInput, id: expect.stringMatching(UUID_V4) } });
    expect(cmd.body.id).not.toBe(cmd.id);
    expect(createInspectionCommand({ ...inspectionInput, id: 'c0ffee00-0000-4000-8000-000000000001' }).body.id).toBe(
      'c0ffee00-0000-4000-8000-000000000001',
    );
    expect(createQuickCheckCommand(quickCheckInput)).toMatchObject({
      method: 'POST',
      path: '/api/quick-checks',
      body: { ...quickCheckInput, id: expect.stringMatching(UUID_V4) },
    });
    expect(updateInspectionCommand('i/1', { status: 'CANCELLED' })).toMatchObject({
      method: 'PATCH',
      path: '/api/inspections/i%2F1',
      body: { status: 'CANCELLED' },
    });
  });

  it('batch.inspect posts to the batch with a UUID v4 and keeps one given', () => {
    const cmd = batchInspectCommand('b/1', { ...inspectionInput, notes: undefined });
    expect(cmd).toMatchObject({
      kind: 'batch.inspect',
      method: 'POST',
      path: '/api/batch-inspections/b%2F1/inspect',
      body: { ...inspectionInput, id: expect.stringMatching(UUID_V4) },
    });
    expect('notes' in cmd.body).toBe(false);
    expect(cmd.body.id).not.toBe(cmd.id);
    expect(batchInspectCommand('b1', { ...inspectionInput, id: 'c0ffee00-0000-4000-8000-000000000001' }).body.id).toBe(
      'c0ffee00-0000-4000-8000-000000000001',
    );
  });

  it('the steps of a batch inspection go to its paths', () => {
    expect(batchCreateCommand({ id: 'b1', name: 'Herbst', apiaryId: 'a1', hiveIds: ['h2', 'h1'] })).toMatchObject({
      method: 'POST',
      path: '/api/batch-inspections',
      body: { id: 'b1', name: 'Herbst', apiaryId: 'a1', hiveIds: ['h2', 'h1'] },
    });
    expect(batchStartCommand('b 1')).toMatchObject({ method: 'POST', path: '/api/batch-inspections/b%201/start', body: {} });
    const skip = batchSkipCommand('b1', 'h1');
    expect(skip).toMatchObject({ method: 'POST', path: '/api/batch-inspections/b1/skip', body: { hiveId: 'h1', actionId: expect.stringMatching(UUID_V4) } });
    expect(batchSkipCommand('b1', 'h1').body.actionId).not.toBe(skip.body.actionId);
    expect(batchLeaveOutCommand('b1', 'h1')).toMatchObject({ method: 'DELETE', path: '/api/batch-inspections/b1/hives/h1' });
    for (const cmd of [batchCreateCommand({ id: 'b 1', name: 'x', apiaryId: 'a1', hiveIds: [] }), batchStartCommand('b 1'), batchSkipCommand('b 1', 'h1'), batchLeaveOutCommand('b 1', 'h1'), batchInspectCommand('b 1', inspectionInput)]) {
      expect(batchOf(cmd)).toBe('b 1');
    }
    expect(batchOf(createInspectionCommand(inspectionInput))).toBeNull();
  });

  it('createdAt rises strictly, also within the same millisecond', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2030-01-01T00:00:00.000Z'));
    try {
      const times = [batchCreateCommand({ id: 'b1', name: 'x', apiaryId: 'a1', hiveIds: ['h1'] }), batchStartCommand('b1'), batchSkipCommand('b1', 'h1')].map(
        (c) => Date.parse(c.createdAt),
      );
      expect(times[1]).toBe(times[0]! + 1);
      expect(times[2]).toBe(times[1]! + 1);
    } finally {
      vi.useRealTimers();
    }
  });

  it('newId works without randomUUID (no secure context)', () => {
    const real = globalThis.crypto;
    vi.stubGlobal('crypto', { getRandomValues: real.getRandomValues.bind(real) });
    const ids = new Set(Array.from({ length: 200 }, () => newId()));
    expect(ids.size).toBe(200);
    for (const id of ids) expect(id).toMatch(UUID_V4);
  });
});

describe('submit', () => {
  it('takes 200 and 201 as success and fails as ApiError, 0 without network', async () => {
    const fetch = vi
      .fn()
      .mockResolvedValueOnce(json({ id: 'x' }, 201))
      .mockResolvedValueOnce(json({ id: 'x' }, 200))
      .mockResolvedValueOnce(json({}, 409))
      .mockRejectedValueOnce(new TypeError('Failed to fetch'));
    vi.stubGlobal('fetch', fetch);
    const cmd = createInspectionCommand(inspectionInput);
    await expect(submit(cmd)).resolves.toEqual({ id: 'x' });
    await expect(submit(cmd)).resolves.toEqual({ id: 'x' });
    await expect(submit(cmd)).rejects.toEqual(new ApiError(409, {}));
    await expect(submit(cmd)).rejects.toMatchObject({ status: 0 });
    expect(fetch.mock.calls[0]).toEqual(['/api/inspections', expect.objectContaining({ method: 'POST', body: JSON.stringify(cmd.body) })]);
  });

  it('sends the same id again after ApiError(0), a new one after 409 or a new input', async () => {
    const fetch = vi
      .fn()
      .mockRejectedValueOnce(new TypeError('Failed to fetch'))
      .mockResolvedValueOnce(json({ id: 'x' }, 201))
      .mockResolvedValueOnce(json({}, 409))
      .mockResolvedValue(json({ id: 'y' }, 201));
    vi.stubGlobal('fetch', fetch);
    const commands = new Commands();
    const send = async (input: typeof quickCheckInput) => {
      const cmd = commands.for('hive', { tags: input.tags, note: input.note }, () => createQuickCheckCommand(input));
      try {
        await submit(cmd);
        commands.settle('hive');
      } catch (e) {
        commands.settle('hive', e);
      }
      return cmd;
    };
    const sentId = (call: number) => (JSON.parse(String(fetch.mock.calls[call]![1].body)) as { id: string }).id;

    const first = await send(quickCheckInput);
    const again = await send({ ...quickCheckInput, date: '2026-11-02T09:01:00.000Z' });
    expect(again).toBe(first);
    expect(sentId(1)).toBe(sentId(0));
    // After a success the same input is a new record.
    await send(quickCheckInput);
    expect(sentId(2)).not.toBe(sentId(1));
    // 409: the next try is a new command.
    await send(quickCheckInput);
    expect(sentId(3)).not.toBe(sentId(2));
    // Another scope keeps its own command.
    const other = commands.for('other', 1, () => createQuickCheckCommand(quickCheckInput));
    expect(commands.for('other', 1, () => createQuickCheckCommand(quickCheckInput))).toBe(other);
    expect(commands.for('other', 2, () => createQuickCheckCommand(quickCheckInput))).not.toBe(other);
  });
});
