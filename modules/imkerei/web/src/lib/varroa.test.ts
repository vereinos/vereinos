import { describe, expect, it } from 'vitest';
import type { QueueEntry } from './queue';
import { addDays, daysBetween, mergeCounts, parseThreshold, thresholdFor, varroaValue } from './varroa';
import type { VarroaCount, VarroaThresholds } from '@/types/varroa';
import { defaultVarroaThresholds } from '@/test/fake-server';

describe('varroaValue', () => {
  // The cases of TestVarroaValue in modules/imkerei/internal/store/varroa_test.go.
  it.each([
    ['21 mites in 3 days', 'NATURAL_FALL', 21, 3, 0, 7],
    ['6 mites in 50 g', 'SUGAR_ROLL', 6, 0, 50, 1.2],
    ['wash 15 mites in 50 g', 'ALCOHOL_WASH', 15, 0, 50, 3],
    ['no mites in 7 days', 'NATURAL_FALL', 0, 7, 0, 0],
    ['fall without days', 'NATURAL_FALL', 5, 0, 0, null],
    ['sample without grams', 'SUGAR_ROLL', 5, 0, 0, null],
  ] as const)('%s', (_, method, mites, days, grams, want) => {
    expect(varroaValue(method, mites, days, grams)).toBe(want);
  });

  it('counts whole days, also over the change to summer time', () => {
    expect(daysBetween('2026-07-07', '2026-07-10')).toBe(3);
    expect(daysBetween('2026-03-27', '2026-03-30')).toBe(3);
    expect(addDays('2026-03-01', -3)).toBe('2026-02-26');
  });
});

describe('thresholds', () => {
  const th: VarroaThresholds = defaultVarroaThresholds();
  it('take the month of the day and the method', () => {
    expect(thresholdFor(th, 'NATURAL_FALL', '2026-07-18')).toBe(10);
    expect(thresholdFor(th, 'SUGAR_ROLL', '2026-07-18')).toBe(3);
    expect(thresholdFor(th, 'NATURAL_FALL', '2026-04-18')).toBeNull();
    expect(thresholdFor(undefined, 'NATURAL_FALL', '2026-07-18')).toBeUndefined();
  });

  it.each([
    ['', null],
    ['8', 8],
    ['2,5', 2.5],
    ['0.5', 0.5],
    ['1000', 1000],
    ['1001', undefined],
    ['-1', undefined],
    ['acht', undefined],
  ])('parse %j', (v, want) => {
    expect(parseThreshold(v)).toBe(want);
  });
});

describe('mergeCounts', () => {
  const stored = (id: string, date: string): VarroaCount => ({
    id,
    hiveId: 'h1',
    apiaryId: 'a1',
    method: 'NATURAL_FALL',
    date,
    boardInsertedAt: addDays(date, -3),
    days: 3,
    mites: 9,
    beeGrams: null,
    value: 3,
    note: null,
    createdAt: `${date}T10:00:00.000Z`,
    updatedAt: `${date}T10:00:00.000Z`,
    createdByUserName: 'Anna',
    canDelete: true,
  });
  const entry = (id: string, hiveId: string): QueueEntry =>
    ({
      id: `cmd-${id}`,
      kind: 'varroaCount.create',
      method: 'POST',
      path: '/api/varroa-counts',
      body: { id, hiveId, method: 'SUGAR_ROLL', date: '2026-07-20', mites: 6, beeGrams: 50 },
      createdAt: '2026-07-20T10:00:00.000Z',
      state: 'waiting',
      label: { hiveName: 'Volk 1', apiaryName: 'Garten' },
      hiveId,
      attempts: 0,
      nextTryAt: 0,
    }) as QueueEntry;

  it('shows a waiting count once, as unsent, until the module has it', () => {
    const list = mergeCounts([stored('s1', '2026-07-10')], [entry('n1', 'h1'), entry('n2', 'h2')], 'h1');
    expect(list.map((c) => [c.id, c.unsent ?? false, c.value])).toEqual([
      ['n1', true, 1.2],
      ['s1', false, 3],
    ]);
    const sent = mergeCounts([stored('s1', '2026-07-10'), { ...stored('n1', '2026-07-20') }], [entry('n1', 'h1')], 'h1');
    expect(sent.map((c) => [c.id, c.unsent ?? false])).toEqual([
      ['n1', false],
      ['s1', false],
    ]);
  });
});
