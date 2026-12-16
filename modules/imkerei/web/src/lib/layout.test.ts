import { describe, expect, it } from 'vitest';
import type { HiveStatus } from '@/types';
import { hiveLayout, type LayoutHive, MAX_CELLS } from './layout';

const h = (id: string, name: string, row?: number | null, col?: number | null, status: HiveStatus = 'ACTIVE'): LayoutHive => ({
  id,
  name,
  status,
  ...(row === undefined ? {} : { positionRow: row }),
  ...(col === undefined ? {} : { positionCol: col }),
});

/** The grid as text: per row the names of each place joined by "+", "." for a free place. */
function grid(hives: LayoutHive[]): string[] {
  const l = hiveLayout(hives);
  return l.rows.map((_, r) =>
    l.cells
      .filter((c) => c.gridRow === r + 1)
      .map((c) => (c.hives.length === 0 ? '.' : c.hives.map((x) => x.name).join('+')))
      .join(' '),
  );
}

describe('hiveLayout', () => {
  const cases: {
    name: string;
    hives: LayoutHive[];
    rows: number[];
    cols: number[];
    grid: string[];
    unplaced: string[];
  }[] = [
    {
      name: 'no hives',
      hives: [],
      rows: [],
      cols: [],
      grid: [],
      unplaced: [],
    },
    {
      name: '(0,0), (0,2), (1,1): 2×3 with three free places',
      hives: [h('a', 'A', 0, 0), h('b', 'B', 0, 2), h('c', 'C', 1, 1)],
      rows: [0, 1],
      cols: [0, 1, 2],
      grid: ['A . B', '. C .'],
      unplaced: [],
    },
    {
      name: 'two on one place share the cell, by name',
      hives: [h('z', 'Zeder', 0, 0), h('a', 'Ahorn', 0, 0)],
      rows: [0],
      cols: [0],
      grid: ['Ahorn+Zeder'],
      unplaced: [],
    },
    {
      name: 'only one of the two values counts as no place',
      hives: [h('a', 'A', 3), h('b', 'B', undefined, 2), h('c', 'C', null, 1), h('d', 'D', 1, 1)],
      rows: [1],
      cols: [1],
      grid: ['D'],
      unplaced: ['A', 'B', 'C'],
    },
    {
      name: 'archived hives are left out, other states stay',
      hives: [h('a', 'A', 0, 0, 'ARCHIVED'), h('b', 'B', 0, 1, 'DEAD'), h('c', 'C', undefined, undefined, 'ARCHIVED')],
      rows: [0],
      cols: [1],
      grid: ['B'],
      unplaced: [],
    },
    {
      name: 'columns 0 and 800: two columns with their values',
      hives: [h('a', 'A', 0, 0), h('b', 'B', 0, 800)],
      rows: [0],
      cols: [0, 800],
      grid: ['A B'],
      unplaced: [],
    },
    {
      name: 'a span of exactly 20 keeps the free places between',
      hives: [h('a', 'A', 5, 0), h('b', 'B', 5, 19)],
      rows: [5],
      cols: Array.from({ length: 20 }, (_, i) => i),
      grid: [['A', ...Array<string>(18).fill('.'), 'B'].join(' ')],
      unplaced: [],
    },
    {
      name: 'a span of 21 keeps only the values in use',
      hives: [h('a', 'A', 0, 0), h('b', 'B', 20, 0), h('c', 'C', 3, 0)],
      rows: [0, 3, 20],
      cols: [0],
      grid: ['A', 'C', 'B'],
      unplaced: [],
    },
    {
      name: 'without a place: sorted by name',
      hives: [h('c', 'Cora'), h('a', 'Anton'), h('b', 'Berta')],
      rows: [],
      cols: [],
      grid: [],
      unplaced: ['Anton', 'Berta', 'Cora'],
    },
  ];

  for (const c of cases) {
    it(c.name, () => {
      const l = hiveLayout(c.hives);
      expect(l.rows).toEqual(c.rows);
      expect(l.cols).toEqual(c.cols);
      expect(grid(c.hives)).toEqual(c.grid);
      expect(l.unplaced.map((x) => x.name)).toEqual(c.unplaced);
    });
  }

  it('lists the places row by row (the order of the round) with their grid lines', () => {
    const l = hiveLayout([h('c', 'C', 1, 1), h('b', 'B', 0, 2), h('a', 'A', 0, 0)]);
    expect(l.cells.map((c) => [c.row, c.col, c.gridRow, c.gridColumn])).toEqual([
      [0, 0, 1, 1],
      [0, 1, 1, 2],
      [0, 2, 1, 3],
      [1, 0, 2, 1],
      [1, 1, 2, 2],
      [1, 2, 2, 3],
    ]);
    expect(l.cells.filter((c) => c.hives.length === 0)).toHaveLength(3);
    expect(l.cells.flatMap((c) => c.hives.map((x) => x.id))).toEqual(['a', 'b', 'c']);
  });
});

describe('hiveLayout beyond MAX_CELLS', () => {
  const range = (n: number, at = 0) => Array.from({ length: n }, (_, i) => at + i);
  // Rows 0..19 each in use, 25 columns spread over 0..960 (beyond MAX_SPAN).
  const scattered = range(25).map((i) => h(`s${i}`, `S${i}`, i % 20, i * 40));
  // 30 hives each on a row and a column of its own: 30×30 values in use.
  const diagonal = range(30).map((i) => h(`d${i}`, `D${i}`, i * 30, (29 - i) * 30));
  const cases: { name: string; hives: LayoutHive[]; rows: number[]; cols: number[]; cells: number; sparse: boolean }[] = [
    {
      name: '2×3 dense: unchanged',
      hives: [h('a', 'A', 0, 0), h('b', 'B', 0, 2), h('c', 'C', 1, 1)],
      rows: [0, 1],
      cols: [0, 1, 2],
      cells: 6,
      sparse: false,
    },
    {
      name: 'rows 0..19 dense and 25 scattered columns: only the values in use',
      hives: scattered,
      rows: range(20),
      cols: range(25).map((i) => i * 40),
      cells: 25,
      sparse: true,
    },
    {
      name: '30 hives on rows and columns of their own: only the places in use',
      hives: diagonal,
      rows: range(30).map((i) => i * 30),
      cols: range(30).map((i) => i * 30),
      cells: 30,
      sparse: true,
    },
    {
      name: 'a dense 20×20 grid is exactly MAX_CELLS',
      hives: [h('a', 'A', 0, 0), h('b', 'B', 19, 19)],
      rows: range(20),
      cols: range(20),
      cells: MAX_CELLS,
      sparse: false,
    },
    {
      name: 'rows 0 and 19 (span 20) with 25 scattered columns: rows shrink to the values in use, free places stay',
      hives: range(25).map((i) => h(`t${i}`, `T${i}`, i % 2 === 0 ? 0 : 19, i * 40)),
      rows: [0, 19],
      cols: range(25).map((i) => i * 40),
      cells: 50,
      sparse: false,
    },
  ];

  for (const c of cases) {
    it(c.name, () => {
      const l = hiveLayout(c.hives);
      expect(l.rows).toEqual(c.rows);
      expect(l.cols).toEqual(c.cols);
      expect(l.cells).toHaveLength(c.cells);
      expect(l.cells.length).toBeLessThanOrEqual(MAX_CELLS);
      expect(l.cells.some((x) => x.hives.length === 0)).toBe(!c.sparse && c.cells > c.hives.length);
      // Every hive in exactly one place, each place on its own grid lines, at the index of its values.
      expect(l.cells.flatMap((x) => x.hives.map((y) => y.id)).sort()).toEqual(c.hives.map((y) => y.id).sort());
      expect(new Set(l.cells.map((x) => `${x.gridRow}:${x.gridColumn}`)).size).toBe(l.cells.length);
      for (const x of l.cells) {
        expect(l.rows[x.gridRow - 1]).toBe(x.row);
        expect(l.cols[x.gridColumn - 1]).toBe(x.col);
      }
      // Row by row, as the round goes.
      const order = l.cells.map((x) => [x.gridRow, x.gridColumn] as const);
      expect(order).toEqual([...order].sort((a, b) => a[0] - b[0] || a[1] - b[1]));
    });
  }

  it('keeps hives on the same place in one cell when sparse', () => {
    const l = hiveLayout([...diagonal, h('z', 'Zeder', 0, 870), h('a', 'Ahorn', 0, 870)]);
    expect(l.cells).toHaveLength(30);
    expect(l.cells.find((x) => x.row === 0 && x.col === 870)?.hives.map((x) => x.name)).toEqual(['Ahorn', 'D0', 'Zeder']);
  });
});
