import { describe, expect, it } from 'vitest';
import { action, box, hive } from '@/test/fake-server';
import type { HarvestListItem } from '@/types';
import { ApiError } from './api';
import {
  framesOf,
  harvestErrorKey,
  hiveYearKg,
  lastLockedDay,
  prefillHives,
  toKg,
  totalsByApiary,
  waterOf,
  waterRatingKey,
  weightOf,
  yearRange,
} from './harvests';

declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

function item(over: Partial<HarvestListItem>): HarvestListItem {
  return {
    id: 'hv',
    apiaryId: 'a1',
    date: '2026-07-15T10:00:00.000Z',
    status: 'COMPLETED',
    totalWeight: 1,
    totalWeightUnit: 'kg',
    honeyType: null,
    waterContent: null,
    waterContentRating: null,
    honeyLotId: null,
    honeyLotNumber: null,
    inLot: false,
    withdrawalConflicts: [],
    createdAt: '2026-07-15T10:00:00.000Z',
    hiveCount: 1,
    totalFrames: 1,
    ...over,
  };
}

describe('prefillHives', () => {
  it('picks only active hives with a honey box, with the frames of their honey boxes', () => {
    const picks = prefillHives([
      hive({ id: 'h2', name: 'Volk B', boxes: [box({ type: 'BROOD', frameCount: 10 })] }),
      hive({
        id: 'h1',
        name: 'Volk A',
        boxes: [box({ id: 'b1', type: 'BROOD', frameCount: 10 }), box({ id: 'b2', type: 'HONEY', frameCount: 7 }), box({ id: 'b3', type: 'HONEY', frameCount: 2 })],
      }),
      hive({ id: 'h3', name: 'Volk C', status: 'DEAD', boxes: [box({ type: 'HONEY', frameCount: 9 })] }),
      hive({ id: 'h4', name: 'Volk D', boxes: [box({ type: 'HONEY', frameCount: 0 })] }),
      hive({ id: 'h5', name: 'Volk E', boxes: [box({ type: 'HONEY', frameCount: 60 }), box({ id: 'b9', type: 'HONEY', frameCount: 60 })] }),
    ]);
    expect(picks).toEqual([
      { hiveId: 'h1', name: 'Volk A', picked: true, frames: '9' },
      { hiveId: 'h2', name: 'Volk B', picked: false, frames: '1' },
      { hiveId: 'h4', name: 'Volk D', picked: true, frames: '1' },
      { hiveId: 'h5', name: 'Volk E', picked: true, frames: '100' },
    ]);
  });
});

describe('numbers of the forms', () => {
  it.each([
    ['1', 1],
    [' 100 ', 100],
    ['0', null],
    ['101', null],
    ['2.5', null],
    ['', null],
    ['x', null],
  ])('framesOf(%j) = %j', (text, want) => expect(framesOf(text)).toBe(want));

  it.each([
    ['12,4', 12.4],
    ['12.4', 12.4],
    ['100000', 100000],
    ['0', null],
    ['0,0', null],
    ['100000,1', null],
    ['-3', null],
    ['', null],
    ['1e3', null],
  ])('weightOf(%j) = %j', (text, want) => expect(weightOf(text)).toBe(want));

  it.each([
    ['', null],
    ['  ', null],
    ['19,0', 19],
    ['17.8', 17.8],
    ['10', 10],
    ['30', 30],
    ['9,9', undefined],
    ['30,1', undefined],
    ['18,25', undefined],
    ['abc', undefined],
  ])('waterOf(%j) = %j', (text, want) => expect(waterOf(text)).toBe(want));
});

describe('sums', () => {
  it('toKg counts g as a thousandth and nothing for an unknown unit', () => {
    expect(toKg(500, 'g')).toBe(0.5);
    expect(toKg(2, 'kg')).toBe(2);
    expect(toKg(3, 'lb')).toBeNull();
    expect(toKg(3, undefined)).toBeNull();
  });

  it('yearRange has the local bounds of the year, both inclusive', () => {
    expect(yearRange(2026)).toEqual({ startDate: '2025-12-31T23:00:00.000Z', endDate: '2026-12-31T22:59:59.999Z' });
  });

  it('totalsByApiary counts only completed harvests of the year, in kg', () => {
    const totals = totalsByApiary(
      [
        item({ id: '1', totalWeight: 10 }),
        item({ id: '2', totalWeight: 500, totalWeightUnit: 'g' }),
        item({ id: '3', status: 'IN_PROGRESS', totalWeight: 3 }),
        item({ id: '4', status: 'DRAFT', totalWeight: undefined }),
        item({ id: '5', apiaryId: 'a2', totalWeight: 2 }),
        // Local 2027 already (Berlin), though 2026 in UTC.
        item({ id: '6', apiaryId: 'a2', totalWeight: 7, date: '2026-12-31T23:30:00.000Z' }),
      ],
      2026,
    );
    expect(totals).toEqual([
      { apiaryId: 'a1', kg: 10.5, count: 2 },
      { apiaryId: 'a2', kg: 2, count: 1 },
    ]);
  });

  it('hiveYearKg sums the HARVEST actions of the year, kg and g mixed', () => {
    const actions = [
      action({ id: '1', type: 'HARVEST', date: '2026-07-15T10:00:00.000Z', details: { type: 'HARVEST', amount: 9.9, unit: 'kg' } }),
      action({ id: '2', type: 'HARVEST', date: '2026-08-15T10:00:00.000Z', details: { type: 'HARVEST', amount: 500, unit: 'g' } }),
      action({ id: '3', type: 'HARVEST', date: '2025-07-15T10:00:00.000Z', details: { type: 'HARVEST', amount: 4, unit: 'kg' } }),
      action({ id: '4', type: 'FEEDING', date: '2026-07-15T10:00:00.000Z', details: { type: 'FEEDING', amount: 3, unit: 'kg' } }),
      action({ id: '5', type: 'HARVEST', date: '2026-07-15T10:00:00.000Z', details: { type: 'HARVEST' } }),
    ];
    expect(hiveYearKg(actions, 2026)).toBeCloseTo(10.4);
    expect(hiveYearKg(actions, 2025)).toBe(4);
  });
});

describe('words', () => {
  it.each([
    ['ok', 'harvest.water.ok'],
    ['aboveQualityMark', 'harvest.water.aboveQualityMark'],
    ['aboveLimit', 'harvest.water.aboveLimit'],
    [null, null],
  ] as const)('waterRatingKey(%j)', (rating, want) => expect(waterRatingKey(rating)).toBe(want));

  it('lastLockedDay is the day before the first free one', () => {
    // until: 13 August 00:00 in Berlin.
    expect(new Date(lastLockedDay('2026-08-12T22:00:00.000Z')).getDate()).toBe(12);
  });

  it.each([
    [new ApiError(400, { message: 'harvestHives: unknown hive' }), 'harvest.error.unknownHive'],
    [new ApiError(400, { message: 'Cannot edit completed harvest. Reopen it first.' }), 'harvest.error.completed'],
    [new ApiError(400, { message: 'Cannot finalize harvest without total weight' }), 'harvest.error.noWeight'],
    [new ApiError(400, { message: 'something else' }), 'harvest.error.invalid'],
    [new ApiError(400), 'harvest.error.invalid'],
    [new ApiError(403), 'harvest.error.forbidden'],
    [new ApiError(404), 'harvest.error.notFound'],
    [new ApiError(409), 'harvest.error.conflict'],
    [new ApiError(0), 'harvest.error.offline'],
    [new ApiError(500), 'harvest.error.save'],
    [new Error('x'), 'harvest.error.save'],
  ])('harvestErrorKey %#', (error, want) => expect(harvestErrorKey(error)).toBe(want));
});
