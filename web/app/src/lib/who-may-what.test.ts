import { describe, expect, it } from 'vitest';
import type { AdminAccount } from './accounts';
import type { Department } from './departments';
import type { Group } from './groups';
import type { RightGroup, Role, RoleHolders } from './roles';
import { buildOverview, departmentAndAbove, modulePeople } from './who-may-what';

const account = (id: string, displayName: string, more: Partial<AdminAccount> = {}): AdminAccount => ({
  id,
  displayName,
  createdAt: '2026-10-01T08:00:00Z',
  memberId: `m-${id}`,
  status: 'active',
  disabledAt: null,
  disabledReason: null,
  lockedRoles: [],
  memberLeftOn: null,
  kind: 'regular',
  hostCount: null,
  ...more,
});
const role = (id: string, name: string, rights: string[] = [], builtin = false): Role => ({ id, name, builtin, rights });
const department = (id: string, name: string, parentId: string | null = null): Department => ({ id, key: id, name, parentId, feeTypes: [] });
const group = (id: string, name: string): Group => ({ id, key: id, name, kind: 'manual', rule: [], count: 1 });

const ADMIN = role('admin', 'Administration', [], true);
const KASSE = role('kassenwart', 'Kassenwart', ['finanzen.lesen', 'finanzen.buchen']);
const SCHRIFT = role('schrift', 'Schriftführung', ['core.members.read']);
const LEITUNG = role('leitung', 'Abteilungsleitung', ['core.members.read']);
const SPENDEN = role('spendenwart', 'Spendenwart', ['spenden.lesen']);
const ROLES = [ADMIN, KASSE, LEITUNG, SCHRIFT, SPENDEN];

const FB = department('d-fb', 'Fußball');
const JUGEND = department('d-jugend', 'Jugend', 'd-fb');
const TENNIS = department('d-tennis', 'Tennis');
const DEPARTMENTS = [FB, JUGEND, TENNIS];
const GROUPS = [group('g-sf', 'Schriftführer-Team')];

const ACCOUNTS = [
  account('a-zoe', 'Zoe Zander'),
  account('a-anna', 'Anna Abel'),
  account('a-bert', 'Bert Berg'),
  account('a-carl', 'Carl Clausen'),
  account('a-dora', 'Dora Dietz', { status: 'disabled', disabledAt: '2026-10-20T08:00:00Z', disabledReason: 'admin' }),
  account('a-eva', 'Eva Ernst'),
  account('a-gast', 'Gisela Gast', { kind: 'guest', memberId: null, hostCount: 1 }),
];

const HOLDERS: Pick<RoleHolders, 'holders' | 'scoped'> = {
  holders: [
    { principal: 'a-zoe', role: 'admin', direct: true, groupIds: [] },
    { principal: 'a-anna', role: 'kassenwart', direct: true, groupIds: [] },
    { principal: 'a-bert', role: 'schrift', direct: false, groupIds: ['g-sf'] },
    // Locked and guest accounts never get a row, even with a function.
    { principal: 'a-dora', role: 'kassenwart', direct: true, groupIds: [] },
    { principal: 'a-gast', role: 'schrift', direct: true, groupIds: [] },
    // A role the list lacks counts for nothing.
    { principal: 'a-eva', role: 'gone', direct: true, groupIds: [] },
  ],
  scoped: [
    { principal: 'a-carl', role: 'leitung', department: 'd-jugend' },
    { principal: 'a-anna', role: 'leitung', department: 'd-tennis' },
  ],
};

const input = { roles: ROLES, holders: HOLDERS, accounts: ACCOUNTS, departments: DEPARTMENTS, groups: GROUPS };

describe('buildOverview', () => {
  it('gives each active account with a function a row, by name, with the origin in each cell', () => {
    const o = buildOverview(input);
    expect(o.rows.map((r) => r.name)).toEqual(['Anna Abel', 'Bert Berg', 'Carl Clausen', 'Zoe Zander']);
    const cells = Object.fromEntries(o.rows.map((r) => [r.account, r.cells]));
    expect(cells['a-anna']).toEqual({
      kassenwart: [{ kind: 'direct' }],
      leitung: [{ kind: 'scoped', id: 'd-tennis', name: 'Tennis' }],
    });
    expect(cells['a-bert']).toEqual({ schrift: [{ kind: 'group', id: 'g-sf', name: 'Schriftführer-Team' }] });
    expect(cells['a-carl']).toEqual({ leitung: [{ kind: 'scoped', id: 'd-jugend', name: 'Jugend' }] });
    expect(cells['a-zoe']).toEqual({ admin: [{ kind: 'direct' }] });
  });

  it('puts Administration first, then the functions someone holds by name', () => {
    expect(buildOverview(input).columns.map((r) => r.id)).toEqual(['admin', 'leitung', 'kassenwart', 'schrift']);
  });

  it('leaves out locked accounts and guests, but counts them', () => {
    const o = buildOverview(input);
    expect(o.rows.some((r) => r.account === 'a-dora' || r.account === 'a-gast')).toBe(false);
    // Dora (locked) and Eva (only a role that is gone).
    expect(o.others).toBe(2);
    expect(o.guests).toBe(1);
  });

  it('leaves the group unnamed without the groups', () => {
    const o = buildOverview({ ...input, groups: null });
    expect(o.rows.find((r) => r.account === 'a-bert')?.cells.schrift).toEqual([{ kind: 'group', id: 'g-sf', name: null }]);
  });

  it('lists every origin of one function: direct, then groups, then departments', () => {
    const o = buildOverview({
      ...input,
      holders: {
        holders: [{ principal: 'a-anna', role: 'schrift', direct: true, groupIds: ['g-sf'] }],
        scoped: [{ principal: 'a-anna', role: 'schrift', department: 'd-fb' }],
      },
    });
    expect(o.rows[0]?.cells.schrift?.map((c) => c.kind)).toEqual(['direct', 'group', 'scoped']);
  });

  it('with a department shows only the functions for it and the departments above it', () => {
    const o = buildOverview({ ...input, department: 'd-jugend' });
    expect(o.rows.map((r) => r.account)).toEqual(['a-carl']);
    expect(o.columns.map((r) => r.id)).toEqual(['leitung']);
    const above = buildOverview({
      ...input,
      department: 'd-jugend',
      holders: { holders: [], scoped: [{ principal: 'a-bert', role: 'leitung', department: 'd-fb' }] },
    });
    expect(above.rows.map((r) => r.account)).toEqual(['a-bert']);
    // Not those of a department below or beside it.
    expect(buildOverview({ ...input, department: 'd-fb' }).rows).toEqual([]);
  });
});

describe('departmentAndAbove', () => {
  it('walks up to the top and stops on a cycle or an unknown department', () => {
    expect([...departmentAndAbove(DEPARTMENTS, 'd-jugend')]).toEqual(['d-jugend', 'd-fb']);
    expect([...departmentAndAbove(DEPARTMENTS, 'd-x')]).toEqual(['d-x']);
    const cycle = [department('a', 'A', 'b'), department('b', 'B', 'a')];
    expect([...departmentAndAbove(cycle, 'a')]).toEqual(['a', 'b']);
  });
});

describe('modulePeople', () => {
  const CATALOG: RightGroup[] = [
    { module: 'core', rights: [{ id: 'core.members.read', requires: [] }] },
    {
      module: 'finanzen',
      rights: [
        { id: 'finanzen.lesen', requires: [] },
        { id: 'finanzen.buchen', requires: ['finanzen.lesen'] },
      ],
    },
    { module: 'spenden', rights: [{ id: 'spenden.lesen', requires: [] }] },
  ];
  const LESEN = role('kassenpruefung', 'Kassenprüfung', ['finanzen.lesen']);
  const roles = [...ROLES, LESEN];
  const holders = {
    holders: [...HOLDERS.holders, { principal: 'a-eva', role: 'kassenpruefung', direct: true, groupIds: [] }],
    scoped: HOLDERS.scoped,
  };

  it('shows a function with finanzen.lesen at Finanzen, but not at Spenden', () => {
    const fin = modulePeople('finanzen', CATALOG, roles, holders);
    expect(fin.map((f) => f.role.id)).toEqual(['admin', 'kassenpruefung', 'kassenwart']);
    expect(fin.find((f) => f.role.id === 'kassenwart')?.rights).toEqual(['finanzen.lesen', 'finanzen.buchen']);
    expect(modulePeople('spenden', CATALOG, roles, holders).map((f) => f.role.id)).toEqual(['admin', 'spendenwart']);
  });

  it('gives Administration its own line without rights', () => {
    const admin = modulePeople('finanzen', CATALOG, roles, holders)[0]!;
    expect(admin).toMatchObject({ admin: true, rights: [], holders: [{ principal: 'a-zoe', origins: [{ kind: 'direct' }] }] });
  });

  it('leaves out a function without a right of the module', () => {
    const ids = modulePeople('finanzen', CATALOG, roles, holders).map((f) => f.role.id);
    expect(ids).not.toContain('schrift');
    expect(ids).not.toContain('leitung');
    expect(modulePeople('imkerei', CATALOG, roles, holders).map((f) => f.role.id)).toEqual(['admin']);
  });

  it('names the holders with their origins', () => {
    const kasse = modulePeople('finanzen', CATALOG, roles, holders).find((f) => f.role.id === 'kassenwart')!;
    expect(kasse.holders).toEqual([
      { principal: 'a-anna', origins: [{ kind: 'direct' }] },
      { principal: 'a-dora', origins: [{ kind: 'direct' }] },
    ]);
  });
});
