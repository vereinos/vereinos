import { describe, expect, it } from 'vitest';
import type { HiveStatus } from '@/types';
import { hiveLayout, type LayoutHive } from './layout';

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
