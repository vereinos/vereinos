import { describe, expect, it } from 'vitest';
import type { AdminAccount, Invite } from './accounts';
import { buildTree, flatten, type Department } from './departments';
import type { Member } from './members';
import type { RoleHolders } from './roles';
import { accessFromParam, ACCESS_VALUES, buildPeople, departmentSet, filterPeople, fold, matchesSearch, type PeopleFilter } from './people';

const member = (id: string, givenName: string, familyName: string, more: Partial<Member> = {}): Member => ({
  id,
  givenName,
  familyName,
  joinedOn: '2020-01-01',
  leftOn: null,
  status: 'active',
  details: {},
  ...more,
});

const account = (id: string, memberId: string | null, more: Partial<AdminAccount> = {}): AdminAccount => ({
  id,
  displayName: id,
  createdAt: '2026-10-01T08:00:00Z',
  memberId,
  status: 'active',
  disabledAt: null,
  disabledReason: null,
  lockedRoles: [],
  memberLeftOn: null,
  kind: 'regular',
  hostCount: null,
  ...more,
});

const invite = (memberId: string): Invite => ({ id: `inv-${memberId}`, memberId, createdAt: '2026-10-21T08:00:00Z', expiresAt: '2026-10-28T08:00:00Z', roles: [] });

const role = (id: string) => ({ id, name: id, builtin: false, rights: [] }) as unknown as RoleHolders['roles'][number];

const ANNA = member('m-anna', 'Anna', 'Müller', { departments: ['d-fb'] });
const BERT = member('m-bert', 'Bert', 'Becker', { departments: ['d-jugend'] });
const CARLA = member('m-carla', 'Carla', 'Clausen', { status: 'left', leftOn: '2025-06-30' });
const DORA = member('m-dora', 'Dora', 'Dietz');
const MEMBERS = [ANNA, BERT, CARLA, DORA];
const ACCOUNTS = [
  account('acc-1', null),
  account('acc-anna', ANNA.id),
  account('acc-carla', CARLA.id, { status: 'disabled', disabledAt: '2026-10-20T08:00:00Z', disabledReason: 'member_left' }),
  // A guest is never the account of a member.
  account('acc-gast', DORA.id, { kind: 'guest' }),
];
const HOLDERS: RoleHolders = {
  roles: [role('admin'), role('kassenwart'), role('leitung')],
  holders: [
    { principal: 'acc-anna', role: 'kassenwart', direct: true, groupIds: [] },
    { principal: 'acc-anna', role: 'unbekannt', direct: true, groupIds: [] },
    { principal: 'acc-1', role: 'admin', direct: true, groupIds: [] },
  ],
  scoped: [
    { principal: 'acc-anna', role: 'leitung', department: 'd-jugend' },
    { principal: 'acc-anna', role: 'leitung', department: 'd-jugend' },
  ],
};

describe('buildPeople', () => {
  it('joins access and functions per member, in the order of the members', () => {
    const people = buildPeople({ members: MEMBERS, accounts: ACCOUNTS, invites: [invite(BERT.id), invite(ANNA.id)], holders: HOLDERS });
    expect(people.map((p) => [p.member.id, p.access, p.functions])).toEqual([
      // An open invitation does not count beside an account; unknown roles and doubles are dropped.
      [ANNA.id, 'yes', [{ role: 'kassenwart' }, { role: 'leitung', department: 'd-jugend' }]],
      [BERT.id, 'invited', []],
      [CARLA.id, 'locked', []],
      [DORA.id, 'none', []],
    ]);
  });

  it('knows neither access nor functions without accounts', () => {
    const people = buildPeople({ members: [ANNA], accounts: null, invites: null, holders: HOLDERS });
    expect(people[0]).toMatchObject({ access: null, functions: null });
  });

  it('knows the access but no functions without holders', () => {
    const people = buildPeople({ members: [ANNA, BERT], accounts: ACCOUNTS, invites: null, holders: null });
    expect(people.map((p) => [p.access, p.functions])).toEqual([
      ['yes', null],
      ['none', null],
    ]);
  });
});

describe('search', () => {
  it.each([
    ['muller', true],
    ['MÜLLER', true],
    ['anna m', true],
    ['  Anna   Müller ', true],
    ['', true],
    ['müller bert', false],
    ['annam', false],
  ])('"%s" → %s', (search, hit) => {
    expect(matchesSearch(ANNA, search)).toBe(hit);
  });

  it('folds accents and case', () => {
    expect(fold('ÉLODIE Ærø Straße')).toBe('elodie ærø straße');
  });
});

describe('the access in the URL', () => {
  it('reads the German values back and ignores others', () => {
    for (const [state, value] of Object.entries(ACCESS_VALUES)) expect(accessFromParam(value)).toBe(state);
    expect(accessFromParam('locked')).toBe('');
    expect(accessFromParam(null)).toBe('');
  });
});

describe('departmentSet', () => {
  const departments: Department[] = [
    { id: 'd-fb', key: 'fb', parentId: null, name: 'Fußball', feeTypes: [] },
    { id: 'd-jugend', key: 'jugend', parentId: 'd-fb', name: 'Jugend', feeTypes: [] },
    { id: 'd-u10', key: 'u10', parentId: 'd-jugend', name: 'U10', feeTypes: [] },
    { id: 'd-tennis', key: 'tennis', parentId: null, name: 'Tennis', feeTypes: [] },
  ];
  const nodes = flatten(buildTree(departments, 'de'));

  it.each([
    ['d-fb', true, ['d-fb', 'd-jugend', 'd-u10']],
    ['d-fb', false, ['d-fb']],
    ['d-jugend', true, ['d-jugend', 'd-u10']],
    ['d-unknown', true, ['d-unknown']],
  ] as const)('%s with subtree %s', (id, subtree, want) => {
    expect([...departmentSet(nodes, id, subtree)].sort()).toEqual([...want].sort());
  });
});

describe('filterPeople', () => {
  const people = buildPeople({ members: MEMBERS, accounts: ACCOUNTS, invites: [invite(BERT.id)], holders: HOLDERS });
  const none: PeopleFilter = { status: 'all', departments: null, group: null, role: '', access: '', search: '' };
  const ids = (f: Partial<PeopleFilter>) => filterPeople(people, { ...none, ...f }).map((p) => p.member.id);

  it.each<[string, Partial<PeopleFilter>, string[]]>([
    ['nothing', {}, [ANNA.id, BERT.id, CARLA.id, DORA.id]],
    ['status', { status: 'left' }, [CARLA.id]],
    ['department', { departments: new Set(['d-fb', 'd-jugend']) }, [ANNA.id, BERT.id]],
    ['group', { group: new Set([BERT.id, DORA.id]) }, [BERT.id, DORA.id]],
    ['function, also for a department', { role: 'leitung' }, [ANNA.id]],
    ['access', { access: 'invited' }, [BERT.id]],
    ['search', { search: 'dietz' }, [DORA.id]],
    ['all together', { status: 'active', departments: new Set(['d-fb', 'd-jugend']), access: 'none', search: 'b' }, []],
    ['department and group', { departments: new Set(['d-jugend']), group: new Set([BERT.id]) }, [BERT.id]],
  ])('keeps the people of %s', (_, f, want) => {
    expect(ids(f)).toEqual(want);
  });
});
