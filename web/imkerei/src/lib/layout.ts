// The layout of the hives at an apiary, after Stockkarte (fork of Hive-Pal,
// MIT, see modules/imkerei/NOTICE): pages/apiaries/components/hives-layout
// and components/hive-minimap. Unlike there, hives on the same place all
// show (the API does not keep places unique) and an axis spanning more than
// MAX_SPAN values keeps only the values in use.
import type { HiveStatus } from '@/types';

/** What the layout needs of a hive: the full one or the one of the snapshot. */
export interface LayoutHive {
  id: string;
  name: string;
  status: HiveStatus;
  positionRow?: number | null;
  positionCol?: number | null;
}

/** A place of the grid; hives is empty for a free one. */
export interface LayoutCell<T extends LayoutHive> {
  /** The stored values, 0–1000. */
  row: number;
  col: number;
  /** The CSS grid lines, from 1. */
  gridRow: number;
  gridColumn: number;
  /** Sorted by name. */
  hives: T[];
}

export interface HiveLayout<T extends LayoutHive> {
  /** The stored values of the rows and columns shown, ascending. */
  rows: number[];
  cols: number[];
  /** Every place of the grid, row by row: the order of the round. */
  cells: LayoutCell<T>[];
  /** The hives without a place (or with only one of the two values), sorted by name. */
  unplaced: T[];
}

/** An axis spanning more values than this shows only those in use. */
export const MAX_SPAN = 20;

const byName = (a: LayoutHive, b: LayoutHive) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id);

const placed = (v: number | null | undefined): v is number => typeof v === 'number' && Number.isInteger(v);

/** The values of an axis: from the smallest to the largest in use, or only those in use beyond MAX_SPAN. */
function axis(used: number[]): number[] {
  const values = [...new Set(used)].sort((a, b) => a - b);
  if (values.length === 0) return [];
  const [min, max] = [values[0]!, values.at(-1)!];
  if (max - min + 1 > MAX_SPAN) return values;
  return Array.from({ length: max - min + 1 }, (_, i) => min + i);
}

/** The grid of the hives at an apiary; archived hives are left out, as in the list. */
export function hiveLayout<T extends LayoutHive>(hives: readonly T[]): HiveLayout<T> {
  const current = hives.filter((h) => h.status !== 'ARCHIVED');
  const withPlace = current.filter((h) => placed(h.positionRow) && placed(h.positionCol));
  const unplaced = current.filter((h) => !(placed(h.positionRow) && placed(h.positionCol))).sort(byName);
  const rows = axis(withPlace.map((h) => h.positionRow!));
  const cols = axis(withPlace.map((h) => h.positionCol!));
  const at = new Map<string, T[]>();
  for (const h of withPlace) {
    const key = `${h.positionRow}:${h.positionCol}`;
    at.set(key, [...(at.get(key) ?? []), h]);
  }
  const cells: LayoutCell<T>[] = rows.flatMap((row, r) =>
    cols.map((col, c) => ({
      row,
      col,
      gridRow: r + 1,
      gridColumn: c + 1,
      hives: (at.get(`${row}:${col}`) ?? []).sort(byName),
    })),
  );
  return { rows, cols, cells, unplaced };
}
