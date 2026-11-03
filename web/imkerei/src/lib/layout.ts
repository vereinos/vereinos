// The layout of the hives at an apiary, after Stockkarte (fork of Hive-Pal,
// MIT, see modules/imkerei/NOTICE): pages/apiaries/components/hives-layout
// and components/hive-minimap. Unlike there, hives on the same place all
// show (the API does not keep places unique), an axis spanning more than
// MAX_SPAN values keeps only the values in use, and a grid beyond MAX_CELLS
// places shrinks (see hiveLayout).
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
  /** Every place of the grid, row by row: the order of the round. Beyond MAX_CELLS only the places in use. */
  cells: LayoutCell<T>[];
  /** The hives without a place (or with only one of the two values), sorted by name. */
  unplaced: T[];
}

/** An axis spanning more values than this shows only those in use. */
export const MAX_SPAN = 20;

/**
 * A grid with more places than this keeps only the values in use on both
 * axes, and if it is still larger, only the places in use: positions run up
 * to 1000 on each axis, which must not make a page of a million cells.
 */
export const MAX_CELLS = 400;

const byName = (a: LayoutHive, b: LayoutHive) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id);

const placed = (v: number | null | undefined): v is number => typeof v === 'number' && Number.isInteger(v);

/** The values of an axis: from the smallest to the largest in use, or only those in use beyond MAX_SPAN or when compact. */
function axis(used: number[], compact: boolean): number[] {
  const values = [...new Set(used)].sort((a, b) => a - b);
  if (values.length === 0 || compact) return values;
  const [min, max] = [values[0]!, values.at(-1)!];
  if (max - min + 1 > MAX_SPAN) return values;
  return Array.from({ length: max - min + 1 }, (_, i) => min + i);
}

/** The grid of the hives at an apiary; archived hives are left out, as in the list. */
export function hiveLayout<T extends LayoutHive>(hives: readonly T[]): HiveLayout<T> {
  const current = hives.filter((h) => h.status !== 'ARCHIVED');
  const withPlace = current.filter((h) => placed(h.positionRow) && placed(h.positionCol));
  const unplaced = current.filter((h) => !(placed(h.positionRow) && placed(h.positionCol))).sort(byName);
  const usedRows = withPlace.map((h) => h.positionRow!);
  const usedCols = withPlace.map((h) => h.positionCol!);
  let rows = axis(usedRows, false);
  let cols = axis(usedCols, false);
  if (rows.length * cols.length > MAX_CELLS) {
    rows = axis(usedRows, true);
    cols = axis(usedCols, true);
  }
  const at = new Map<string, T[]>();
  for (const h of withPlace) {
    const key = `${h.positionRow}:${h.positionCol}`;
    at.set(key, [...(at.get(key) ?? []), h]);
  }
  const cell = (row: number, col: number, r: number, c: number, here: T[]): LayoutCell<T> => ({
    row,
    col,
    gridRow: r + 1,
    gridColumn: c + 1,
    hives: here.sort(byName),
  });
  let cells: LayoutCell<T>[];
  if (rows.length * cols.length <= MAX_CELLS) {
    cells = rows.flatMap((row, r) => cols.map((col, c) => cell(row, col, r, c, at.get(`${row}:${col}`) ?? [])));
  } else {
    // Only the places in use, built from them rather than from every place of the axes.
    const rowAt = new Map(rows.map((v, i) => [v, i]));
    const colAt = new Map(cols.map((v, i) => [v, i]));
    cells = [...at.values()]
      .map((here) => {
        const { positionRow: row, positionCol: col } = here[0]!;
        return cell(row!, col!, rowAt.get(row!)!, colAt.get(col!)!, here);
      })
      .sort((a, b) => a.gridRow - b.gridRow || a.gridColumn - b.gridColumn);
  }
  return { rows, cols, cells, unplaced };
}
