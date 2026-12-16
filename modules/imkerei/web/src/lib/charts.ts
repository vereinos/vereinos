// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page/charts (score, strength,
// brood, stores and the choice of period), as plain data for own SVG charts.
import { differenceInCalendarDays, parseISO, subMonths } from 'date-fns';
import type { Inspection } from '@/types';

export const PERIODS = ['6m', '12m', 'all'] as const;
export type Period = (typeof PERIODS)[number];

export const CHART_IDS = ['score', 'strength', 'brood', 'stores'] as const;
export type ChartId = (typeof CHART_IDS)[number];

export interface Point {
  date: Date;
  value: number;
}

export interface Series {
  /** The field it shows; its name is score.<key> or observation.<key>. */
  key: string;
  points: Point[];
}

export interface Chart {
  id: ChartId;
  series: Series[];
  /** The inspections with a value in at least one series, oldest first, the values in the order of series: its table. */
  rows: { date: Date; values: (number | null)[] }[];
  /** Top of the y axis; the axis starts at 0. */
  max: number;
  ticks: number[];
}

interface Definition {
  id: ChartId;
  keys: readonly string[];
  value: (ins: Inspection, key: string) => number | null | undefined;
  /** The lowest top of the axis, so a few small values do not fill it. */
  floor: number;
  /** The axis ends at floor whatever the values (the score: 0 to 10). */
  fixed?: boolean;
}

const observation = (ins: Inspection, key: string) => (ins.observations as unknown as Record<string, number | null>)[key];
const score = (ins: Inspection, key: string) => (ins.score as unknown as Record<string, number | null> | undefined)?.[key];

const DEFINITIONS: readonly Definition[] = [
  { id: 'score', keys: ['overallScore', 'populationScore', 'storesScore', 'queenScore'], value: score, floor: 10, fixed: true },
  { id: 'strength', keys: ['strength'], value: observation, floor: 10 },
  { id: 'brood', keys: ['eggsFrames', 'uncappedBroodFrames', 'cappedBroodFrames', 'droneBroodFrames'], value: observation, floor: 5 },
  { id: 'stores', keys: ['honeyFrames', 'nectarFrames', 'pollenFrames'], value: observation, floor: 5 },
];

/** The translation key of the name of a series: the existing names of the score and the observations. */
export const nameKey = (chart: ChartId, key: string) => (chart === 'score' ? `score.${key}` : `observation.${key}`);

/** The name keys of all series of all charts. */
export const CHART_NAME_KEYS = DEFINITIONS.flatMap((d) => d.keys.map((k) => nameKey(d.id, k)));

/** The completed inspections in the period before now, oldest first. */
export function inPeriod(list: readonly Inspection[], period: Period, now: Date): Inspection[] {
  const from = period === 'all' ? undefined : subMonths(now, period === '6m' ? 6 : 12);
  return list
    .filter((i) => i.status === 'COMPLETED')
    .map((i) => ({ ins: i, at: parseISO(i.date) }))
    .filter(({ at }) => from === undefined || at >= from)
    .sort((a, b) => a.at.getTime() - b.at.getTime())
    .map(({ ins }) => ins);
}

/**
 * Ticks from 0 with a step of 1, 2 or 5 times a power of ten, at most five,
 * the last one at or above max.
 */
export function niceTicks(max: number): number[] {
  const top = max > 0 ? max : 1;
  for (let power = 10 ** Math.floor(Math.log10(top) - 1); ; power *= 10) {
    for (const f of [1, 2, 5]) {
      const step = f * power;
      const n = Math.ceil(top / step - 1e-9);
      if (n <= 4) return Array.from({ length: n + 1 }, (_, i) => Math.round(i * step * 1e6) / 1e6);
    }
  }
}

/**
 * The charts of the inspections in the period: a series without a value is
 * left out, a chart without a series too. Missing values are no points.
 */
export function buildCharts(list: readonly Inspection[], period: Period, now: Date): Chart[] {
  const shown = inPeriod(list, period, now);
  const charts: Chart[] = [];
  for (const def of DEFINITIONS) {
    const series = def.keys
      .map((key) => ({
        key,
        points: shown.flatMap((ins) => {
          const value = def.value(ins, key);
          return value == null ? [] : [{ date: parseISO(ins.date), value }];
        }),
      }))
      .filter((s) => s.points.length > 0);
    if (series.length === 0) continue;
    const rows = shown
      .map((ins) => ({ date: parseISO(ins.date), values: series.map((s) => def.value(ins, s.key) ?? null) }))
      .filter((r) => r.values.some((v) => v !== null));
    const highest = Math.max(...series.flatMap((s) => s.points.map((p) => p.value)));
    const ticks = niceTicks(def.fixed ? def.floor : Math.max(highest, def.floor));
    charts.push({ id: def.id, series, rows, max: ticks[ticks.length - 1]!, ticks });
  }
  return charts;
}

/** How many inspections of the period have a value in any chart: a course needs two. */
export function withValues(list: readonly Inspection[], period: Period, now: Date): number {
  return inPeriod(list, period, now).filter((ins) => DEFINITIONS.some((d) => d.keys.some((k) => d.value(ins, k) != null))).length;
}

/** Longer than this without a value, a line would suggest a course nobody saw (a winter, a gap). */
export const MAX_GAP_DAYS = 60;

/** The points, oldest first, split where more than MAX_GAP_DAYS lie between two: one line each. */
export function segments(points: readonly Point[]): Point[][] {
  const runs: Point[][] = [];
  for (const p of points) {
    const run = runs[runs.length - 1];
    const prev = run?.[run.length - 1];
    if (run && prev && differenceInCalendarDays(p.date, prev.date) <= MAX_GAP_DAYS) run.push(p);
    else runs.push([p]);
  }
  return runs;
}
