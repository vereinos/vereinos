import { describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import { buildTree, deleteBlocker, flatten, height, listDepartments, moveTargets, type Department } from './departments';

function d(id: string, name: string, parentId: string | null = null, more: Partial<Department> = {}): Department {
  return { id, key: id, parentId, name, feeTypes: [], ...more };
}

// a > b > c > d, a > e, f; Ö sorts with O.
const LIST = [d('f', 'Zither'), d('c', 'C', 'b'), d('a', 'Öko'), d('b', 'B', 'a'), d('d', 'D', 'c'), d('e', 'A', 'a')];

describe('tree', () => {
  it('nests by parent, sorts siblings in the UI language and keeps paths', () => {
    const flat = flatten(buildTree(LIST, 'de'));
    expect(flat.map((n) => `${n.depth}:${n.path.join(' / ')}`)).toEqual([
      '1:Öko',
      '2:Öko / A',
      '2:Öko / B',
      '3:Öko / B / C',
      '4:Öko / B / C / D',
      '1:Zither',
    ]);
    expect(height(flat[0]!)).toBe(4);
  });

  it('puts a department whose parent is missing at the top', () => {
    expect(flatten(buildTree([d('x', 'X', 'gone')], 'de')).map((n) => n.depth)).toEqual([1]);
  });

  it('offers the places a branch fits without a cycle or a sixth level', () => {
    const flat = flatten(buildTree(LIST, 'de'));
    const b = flat.find((n) => n.department.id === 'b')!;
    const targets = moveTargets(b, flat).map(({ target, blocked }) => `${target?.department.id ?? 'top'}:${blocked ?? ''}`);
    // b has three levels: below e (level 2) it would reach level 5, below Zither level 4.
    expect(targets).toEqual(['top:', 'a:current', 'e:', 'b:self', 'c:self', 'd:self', 'f:']);
    const e = flat.find((n) => n.department.id === 'e')!;
    expect(moveTargets(e, flat).find((t) => t.target?.department.id === 'd')?.blocked).toBe(null);
    const deep = flatten(buildTree([...LIST, d('g', 'G', null), d('h', 'H', 'g')], 'de')).find((n) => n.department.id === 'g')!;
    expect(moveTargets(deep, flatten(buildTree([...LIST, d('g', 'G', null), d('h', 'H', 'g')], 'de'))).find((t) => t.target?.department.id === 'd')?.blocked).toBe(
      'too_deep',
    );
  });

  it('names why a department cannot be deleted', () => {
    const flat = flatten(
      buildTree(
        [d('a', 'A'), d('b', 'B', 'a'), d('c', 'C', null, { feeTypes: [{ id: 'f', key: 'f', name: 'F' }] }), d('m', 'M', null, { currentMembers: 2 }), d('z', 'Z', null, { currentMembers: 0 })],
        'de',
      ),
    );
    expect(flat.map((n) => deleteBlocker(n))).toEqual(['sub_departments', null, 'fee_types', 'memberships', null]);
  });
});

describe('listDepartments', () => {
  it('reads the answer and refuses a broken one', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        jsonResponse({
          departments: [{ id: 'a', key: 'a', parent_id: null, name: 'A', fee_types: [{ id: 'f', key: 'f', name: 'F' }], current_members: 3 }],
        }),
      ),
    );
    expect(await listDepartments()).toEqual([{ id: 'a', key: 'a', parentId: null, name: 'A', feeTypes: [{ id: 'f', key: 'f', name: 'F' }], currentMembers: 3 }]);
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({ departments: [{ id: 'a', name: 'A' }] })));
    await expect(listDepartments()).rejects.toMatchObject({ code: 'invalid_response' });
  });
});
