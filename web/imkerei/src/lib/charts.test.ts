import { describe, expect, it } from 'vitest';
import { EMPTY_OBSERVATIONS, inspection, NO_SCORE } from '@/test/fake-server';
import type { Inspection, Observations, Score } from '@/types';
import { buildCharts, inPeriod, niceTicks, segments, withValues } from './charts';

const NOW = new Date('2026-11-02T09:00:00.000Z');

function ins(id: string, date: string, obs: Partial<Observations> = {}, score: Partial<Score> = {}, over: Partial<Inspection> = {}): Inspection {
  return inspection({ id, date, observations: { ...EMPTY_OBSERVATIONS, ...obs }, score: { ...NO_SCORE, ...score }, ...over });
}

const LIST = [
  ins('c', '2026-10-20T10:00:00.000Z', { strength: 7 }),
  ins('a', '2026-01-15T10:00:00.000Z', { strength: 4 }),
  ins('p', '2026-10-30T10:00:00.000Z', { strength: 9 }, {}, { status: 'SCHEDULED' }),
  ins('b', '2026-07-01T10:00:00.000Z', { strength: 6 }),
  ins('o', '2025-06-01T10:00:00.000Z', { strength: 2 }),
];

describe('inPeriod', () => {
  it.each([
    ['6m', ['b', 'c']],
    ['12m', ['a', 'b', 'c']],
    ['all', ['o', 'a', 'b', 'c']],
  ] as const)('%s: only completed ones in the period, oldest first', (period, ids) => {
    expect(inPeriod(LIST, period, NOW).map((i) => i.id)).toEqual(ids);
  });
});

describe('niceTicks', () => {
  it.each([
    [10, [0, 5, 10]],
    [5, [0, 2, 4, 6]],
    [7, [0, 2, 4, 6, 8]],
    [12, [0, 5, 10, 15]],
    [23, [0, 10, 20, 30]],
    [0.4, [0, 0.1, 0.2, 0.3, 0.4]],
    [0, [0, 0.5, 1]],
  ])('%d gives %j', (max, ticks) => {
    expect(niceTicks(max)).toEqual(ticks);
  });

  it('never gives more than five ticks and always reaches max', () => {
    for (let max = 1; max <= 500; max += 0.7) {
      const ticks = niceTicks(max);
      expect(ticks.length).toBeLessThanOrEqual(5);
      expect(ticks[ticks.length - 1]).toBeGreaterThanOrEqual(max);
    }
  });
});

describe('buildCharts', () => {
  it('a single series: points by date, nulls left out, the axis from the floor', () => {
    const list = [...LIST, ins('n', '2026-09-01T10:00:00.000Z')];
    const charts = buildCharts(list, '12m', NOW);
    expect(charts.map((c) => c.id)).toEqual(['strength']);
    const [c] = charts;
    expect(c!.series).toHaveLength(1);
    expect(c!.series[0]!.key).toBe('strength');
    expect(c!.series[0]!.points.map((p) => [p.date.toISOString().slice(0, 10), p.value])).toEqual([
      ['2026-01-15', 4],
      ['2026-07-01', 6],
      ['2026-10-20', 7],
    ]);
    expect(c!.rows.map((r) => r.values)).toEqual([[4], [6], [7]]);
    expect(c!.max).toBe(10);
    expect(c!.ticks).toEqual([0, 5, 10]);
  });

  it('a series without a value goes, so does a chart without a series', () => {
    const list = [
      ins('a', '2026-09-01T10:00:00.000Z', { honeyFrames: 3, pollenFrames: null }),
      ins('b', '2026-10-01T10:00:00.000Z', { honeyFrames: null, nectarFrames: 2 }),
    ];
    const charts = buildCharts(list, 'all', NOW);
    expect(charts.map((c) => c.id)).toEqual(['stores']);
    expect(charts[0]!.series.map((s) => [s.key, s.points.length])).toEqual([
      ['honeyFrames', 1],
      ['nectarFrames', 1],
    ]);
    // Missing is null in the table, no invented value.
    expect(charts[0]!.rows.map((r) => r.values)).toEqual([
      [3, null],
      [null, 2],
    ]);
  });

  it('the score stays 0 to 10, other axes grow with the values', () => {
    const list = [
      ins('a', '2026-09-01T10:00:00.000Z', { cappedBroodFrames: 12 }, { overallScore: 3, queenScore: 8 }),
      ins('b', '2026-10-01T10:00:00.000Z', { cappedBroodFrames: 9 }, { overallScore: 6 }),
    ];
    const charts = buildCharts(list, 'all', NOW);
    expect(charts.map((c) => [c.id, c.series.map((s) => s.key), c.ticks])).toEqual([
      ['score', ['overallScore', 'queenScore'], [0, 5, 10]],
      ['brood', ['cappedBroodFrames'], [0, 5, 10, 15]],
    ]);
  });

  it('nothing for inspections without values', () => {
    expect(buildCharts([ins('a', '2026-10-01T10:00:00.000Z')], 'all', NOW)).toEqual([]);
  });
});

describe('withValues', () => {
  it.each([
    ['6m', 2],
    ['12m', 3],
    ['all', 4],
  ] as const)('%s counts the completed inspections with a value', (period, n) => {
    expect(withValues([...LIST, ins('e', '2026-10-01T10:00:00.000Z')], period, NOW)).toBe(n);
  });
});

describe('segments', () => {
  const at = (day: string) => ({ date: new Date(`${day}T10:00:00.000Z`), value: 1 });
  it.each([
    ['none', [], []],
    ['one', ['2026-05-01'], [['2026-05-01']]],
    ['60 days still join', ['2026-05-01', '2026-06-30'], [['2026-05-01', '2026-06-30']]],
    ['61 days split', ['2026-05-01', '2026-07-01'], [['2026-05-01'], ['2026-07-01']]],
    [
      'a winter splits the seasons',
      ['2025-08-01', '2025-09-01', '2026-04-01', '2026-04-20'],
      [
        ['2025-08-01', '2025-09-01'],
        ['2026-04-01', '2026-04-20'],
      ],
    ],
  ] as const)('%s', (_, days, runs) => {
    const got = segments(days.map(at)).map((run) => run.map((p) => p.date.toISOString().slice(0, 10)));
    expect(got).toEqual(runs);
  });
});
