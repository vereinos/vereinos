import { describe, expect, it } from 'vitest';
import { GROUPS } from '@/test/roles';
import { hasLeft, notAllowed, NOT_MAX, personRights, type PersonRightsInput } from './person-rights';
import { CORE_RIGHTS, EXPLICIT_RIGHTS, type HeldRole, type Role } from './roles';

const held = (id: string, name: string, rights: string[], origin: { direct?: boolean; groups?: string[] } = { direct: true }, builtin = false): HeldRole => ({
  id,
  name,
  builtin,
  rights,
  direct: origin.direct ?? false,
  groupIds: origin.groups ?? [],
});
const role = (id: string, name: string, rights: string[]): Role => ({ id, name, builtin: false, rights });

const input = (over: Partial<PersonRightsInput>): PersonRightsInput => ({
  roles: [],
  scoped: [],
  catalog: GROUPS,
  groupName: (id) => (id === 'g1' ? 'Vorstandsrunde' : null),
  ...over,
});

describe('personRights', () => {
  it('gives admin every right of the catalogue but the explicit ones', () => {
    const got = personRights(input({ roles: [held('admin', 'Administration', [], { direct: true }, true)] }));
    const catalog = GROUPS.flatMap((g) => g.rights.map((r) => r.id));
    expect([...got.keys()].sort()).toEqual(catalog.filter((r) => !EXPLICIT_RIGHTS.includes(r)).sort());
    expect(got.get('core.roles.write')).toEqual([{ kind: 'role', role: 'Administration' }]);
    expect(got.has('core.mcp.use')).toBe(false);
  });

  it('adds the rights of a group with the group as reason, hidden names as null', () => {
    const got = personRights(
      input({
        roles: [
          held('kassenwart', 'Kassenwart', ['core.members.read', 'core.members.write'], { direct: true, groups: ['g1'] }),
          held('leser', 'Leser', ['core.members.read', 'core.roles.read'], { groups: ['g2'] }),
        ],
      }),
    );
    expect(got.get('core.members.write')).toEqual([
      { kind: 'role', role: 'Kassenwart' },
      { kind: 'group', id: 'g1', group: 'Vorstandsrunde' },
    ]);
    expect(got.get('core.members.read')).toEqual([
      { kind: 'role', role: 'Kassenwart' },
      { kind: 'group', id: 'g1', group: 'Vorstandsrunde' },
      { kind: 'group', id: 'g2', group: null },
    ]);
    expect(got.get('core.roles.read')).toEqual([{ kind: 'group', id: 'g2', group: null }]);
  });

  it('names a role given for one department as its own reason', () => {
    const got = personRights(input({ scoped: [{ role: role('leitung', 'Abteilungsleitung', ['core.members.read']), department: 'Fußball' }] }));
    expect(got.get('core.members.read')).toEqual([{ kind: 'scoped', role: 'Abteilungsleitung', department: 'Fußball' }]);
    expect(got.size).toBe(1);
  });

  it('counts only rights of the catalogue, as the core does', () => {
    const got = personRights(input({ roles: [held('alt', 'Alt', ['alt.lesen', 'core.members.read'])] }));
    expect([...got.keys()]).toEqual(['core.members.read']);
  });
});

describe('notAllowed', () => {
  it('names the missing important core rights in order, at most five, and modules without any right', () => {
    const got = notAllowed(new Map([['core.members.read', []]]), GROUPS);
    expect(got.rights).toEqual(['core.members.write', 'core.roles.write', 'core.accounts.manage', 'core.club.write', 'core.modules.manage']);
    expect(got.rights).toHaveLength(NOT_MAX);
    expect(got.modules).toEqual(['imkerei']);
  });

  it('leaves out what the person holds, also a module with one right', () => {
    const rights = new Map([
      ['core.members.write', []],
      ['core.accounts.manage', []],
      ['imkerei.staende.lesen', []],
    ]);
    expect(notAllowed(rights, GROUPS)).toEqual({
      rights: ['core.roles.write', 'core.club.write', 'core.modules.manage', 'core.system.read'],
      modules: [],
    });
  });

  it('is empty for admin', () => {
    const all = personRights(input({ roles: [held('admin', 'Administration', [], { direct: true }, true)] }));
    expect(notAllowed(all, GROUPS)).toEqual({ rights: [], modules: [] });
    expect(CORE_RIGHTS.length).toBeGreaterThan(NOT_MAX);
  });
});

describe('hasLeft', () => {
  it.each([
    [null, false],
    [undefined, false],
    ['2026-12-08', true],
    ['2026-12-09', true],
    ['2026-12-10', false],
  ])('leaving on %s, today 2026-12-09: %s', (leftOn, want) => {
    expect(hasLeft(leftOn, '2026-12-09')).toBe(want);
  });
});
