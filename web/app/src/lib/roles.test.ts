import { describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import { ApiError } from './auth';
import {
  assignRole,
  bindGroup,
  createRole,
  deleteRole,
  dependents,
  effectiveGrants,
  fillGaps,
  getRole,
  hasRight,
  hasRightSomewhere,
  assignScoped,
  scopedOf,
  scopedOfRole,
  scopeOf,
  unassignScoped,
  listRightGroups,
  listRights,
  listHolders,
  listRoles,
  localText,
  mayManage,
  ownGrants,
  prerequisites,
  principalsOf,
  reachToConfirm,
  rightsToConfirm,
  renameRole,
  requirementsOf,
  rightLabelKey,
  rightShortKey,
  rightsGrantable,
  roleGroups,
  rolesOf,
  rolesWithOrigins,
  setRoleRights,
  suggestRoleId,
  unassignRole,
  unbindGroup,
  type Role,
} from './roles';

const role = (id: string, rights: string[] = [], builtin = false): Role => ({ id, name: id, builtin, rights });
const ADMIN = role('admin', [], true);
const KASSE = role('kassenwart', ['core.members.read', 'core.members.write']);
const LESER = role('leser', ['core.members.read']);
const ROLLEN = role('rollenwart', ['core.roles.read', 'core.roles.write', 'core.members.read']);
const MODUL = role('imker', ['imkerei.staende.lesen']);
const LEER = role('leer');

function stubFetch(handler: (url: string, init?: RequestInit) => Response) {
  const mock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => handler(String(input), init));
  vi.stubGlobal('fetch', mock);
  return mock;
}

const apiRole = (r: Role) => ({ ...r, created_at: '2026-10-22T09:30:00Z', updated_at: '2026-10-22T09:30:00Z' });

describe('effectiveGrants', () => {
  it.each([
    { name: 'no roles', roles: [], admin: false, rights: [] },
    { name: 'admin', roles: [ADMIN], admin: true, rights: [] },
    { name: 'union', roles: [KASSE, ROLLEN], admin: false, rights: ['core.members.read', 'core.members.write', 'core.roles.read', 'core.roles.write'] },
  ])('$name', ({ roles, admin, rights }) => {
    const g = effectiveGrants(roles);
    expect(g.admin).toBe(admin);
    expect([...g.rights].sort()).toEqual([...rights].sort());
  });
});

describe('ownGrants', () => {
  it('reads GET /api/v1/me/rights', async () => {
    const mock = stubFetch(() => jsonResponse({ admin: false, rights: ['core.members.read'] }));
    const g = await ownGrants();
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/me/rights');
    expect(g.admin).toBe(false);
    expect([...g.rights]).toEqual(['core.members.read']);
  });

  it.each([{}, { admin: 'yes', rights: [] }, { admin: true }, { admin: false, rights: [1] }])('refuses %j', async (body) => {
    stubFetch(() => jsonResponse(body));
    await expect(ownGrants()).rejects.toMatchObject({ code: 'invalid_response' });
  });

  it('passes a 401 on', async () => {
    stubFetch(() => jsonResponse({ error: 'unauthenticated' }, 401));
    await expect(ownGrants()).rejects.toBeInstanceOf(ApiError);
  });
});

describe('hasRight', () => {
  it.each([
    { name: 'admin, core right', grants: { admin: true, rights: [] }, right: 'core.members.read', want: true },
    { name: 'admin, module right', grants: { admin: true, rights: [] }, right: 'imkerei.lesen', want: true },
    // core.mcp.use comes only through a role that lists it, also for admin.
    { name: 'admin, explicit right', grants: { admin: true, rights: [] }, right: 'core.mcp.use', want: false },
    { name: 'admin with the explicit right', grants: { admin: true, rights: ['core.mcp.use'] }, right: 'core.mcp.use', want: true },
    { name: 'role with the explicit right', grants: { admin: false, rights: ['core.mcp.use'] }, right: 'core.mcp.use', want: true },
    { name: 'no right', grants: { admin: false, rights: ['core.mcp.use'] }, right: 'core.members.read', want: false },
  ])('$name', ({ grants, right, want }) => {
    expect(hasRight({ admin: grants.admin, rights: new Set(grants.rights) }, right)).toBe(want);
  });
});

describe('mayManage', () => {
  it.each([
    { by: [ADMIN], role: ADMIN, want: true },
    { by: [ADMIN], role: KASSE, want: true },
    { by: [ADMIN], role: MODUL, want: true },
    { by: [ROLLEN], role: ADMIN, want: false },
    { by: [ROLLEN], role: LESER, want: true },
    { by: [ROLLEN], role: ROLLEN, want: true },
    { by: [ROLLEN], role: LEER, want: true },
    { by: [ROLLEN], role: KASSE, want: false },
    { by: [ROLLEN], role: MODUL, want: false },
    { by: [ROLLEN, KASSE], role: KASSE, want: true },
    // Without core.roles.write nothing, not even a role without rights.
    { by: [KASSE], role: LESER, want: false },
    { by: [KASSE], role: LEER, want: false },
    { by: [], role: LEER, want: false },
    // A built-in role other than admin is never managed by a non-admin.
    { by: [ROLLEN], role: role('other', [], true), want: false },
  ])('$by.0.id … → $role.id: $want', ({ by, role: r, want }) => {
    expect(mayManage(effectiveGrants(by), r)).toBe(want);
  });
});

describe('rightLabelKey', () => {
  it.each([
    ['core.members.read', 'roles.right.core_members_read'],
    ['core.accounts.invite', 'roles.right.core_accounts_invite'],
    ['core.accounts.manage', 'roles.right.core_accounts_manage'],
    ['imkerei.staende.lesen', null],
    ['core.unknown', null],
  ])('%s → %s', (right, key) => {
    expect(rightLabelKey(right)).toBe(key);
  });
});

describe('rightShortKey', () => {
  it.each([
    ['core.members.write', 'roles.rightShort.core_members_write'],
    ['imkerei.staende.lesen', null],
    ['core.unknown', null],
  ])('%s → %s', (right, key) => {
    expect(rightShortKey(right)).toBe(key);
  });
});

describe('prerequisites', () => {
  // a.print needs a.write needs a.read; b.write needs b.read, which left the catalogue.
  const reqs = requirementsOf([
    {
      module: 'a',
      rights: [
        { id: 'a.read', requires: [] },
        { id: 'a.write', requires: ['a.read'] },
        { id: 'a.print', requires: ['a.write'] },
        { id: 'a.other', requires: [] },
        { id: 'b.write', requires: ['b.read'] },
      ],
    },
  ]);

  it.each([
    [['a.print'], ['a.read', 'a.write']],
    [['a.write'], ['a.read']],
    [['a.read', 'a.write'], []],
    [['a.other'], []],
    [['b.write'], []],
    [['x.unknown'], []],
  ])('of %j → %j', (rights, want) => {
    expect([...prerequisites(rights, reqs)].sort()).toEqual(want);
  });

  it.each([
    ['a.read', ['a.read', 'a.write', 'a.print', 'a.other'], ['a.write', 'a.print']],
    ['a.write', ['a.read', 'a.write', 'a.print'], ['a.print']],
    ['a.print', ['a.read', 'a.write', 'a.print'], []],
    ['a.read', ['a.read', 'a.other'], []],
  ])('taking %s from %j takes %j along', (right, chosen, want) => {
    expect(dependents(right, chosen, reqs)).toEqual(want);
  });

  it('fills the gaps of a stored role and names them', () => {
    expect(fillGaps(['a.print', 'a.other'], reqs)).toEqual({ rights: new Set(['a.print', 'a.other', 'a.write', 'a.read']), added: ['a.write', 'a.read'] });
    expect(fillGaps(['a.read', 'a.write'], reqs).added).toEqual([]);
    expect(fillGaps(['b.write'], reqs).added).toEqual([]);
  });
});

describe('scoped rights', () => {
  it('reads scoped from GET /api/v1/me/rights, never for a right held club-wide', async () => {
    stubFetch(() =>
      jsonResponse({
        admin: false,
        rights: ['core.members.read'],
        scoped: { 'core.members.read': ['d0'], 'core.members.write': ['d1', 'd2'], 'core.x': [] },
      }),
    );
    const g = await ownGrants();
    expect([...(g.scoped ?? new Map())]).toEqual([['core.members.write', ['d1', 'd2']]]);
    expect(hasRight(g, 'core.members.write')).toBe(false);
    expect(hasRightSomewhere(g, 'core.members.write')).toBe(true);
    expect(hasRightSomewhere(g, 'core.members.read')).toBe(true);
    expect(hasRightSomewhere(g, 'core.x')).toBe(false);
    expect(scopeOf(g, 'core.members.write')).toEqual(['d1', 'd2']);
    expect(scopeOf(g, 'core.members.read')).toEqual([]);
  });

  it.each([{ scoped: [] }, { scoped: { 'core.members.read': 'd1' } }, { scoped: { 'core.members.read': [1] } }])(
    'refuses %j',
    async (extra) => {
      stubFetch(() => jsonResponse({ admin: false, rights: [], ...extra }));
      await expect(ownGrants()).rejects.toMatchObject({ code: 'invalid_response' });
    },
  );

  it('holds nothing somewhere without a scope', () => {
    expect(hasRightSomewhere({ admin: false, rights: new Set() }, 'core.members.read')).toBe(false);
    expect(hasRightSomewhere({ admin: true, rights: new Set() }, 'core.members.read')).toBe(true);
  });

  it('assigns and unassigns for a department and reads the assignments', async () => {
    const mock = stubFetch((url) => {
      if (url.endsWith('/scoped')) return jsonResponse({ scoped: [{ principal: 'acc-1', department: 'd1' }] });
      if (url.includes('?principal=')) return jsonResponse({ roles: [], scoped: [{ role: 'leitung', department: 'd1' }] });
      return new Response(null, { status: 204 });
    });
    await assignScoped('leitung', 'acc/1', 'd 1');
    await unassignScoped('leitung', 'acc/1', 'd 1');
    expect(await scopedOfRole('leitung')).toEqual([{ role: 'leitung', principal: 'acc-1', department: 'd1' }]);
    expect(await scopedOf('acc-1')).toEqual([{ role: 'leitung', principal: 'acc-1', department: 'd1' }]);
    expect(mock.mock.calls.map(([u, init]) => `${init?.method} ${String(u)}`)).toEqual([
      'PUT /api/v1/roles/leitung/scoped/acc%2F1/d%201',
      'DELETE /api/v1/roles/leitung/scoped/acc%2F1/d%201',
      'GET /api/v1/roles/leitung/scoped',
      'GET /api/v1/roles?principal=acc-1',
    ]);

    stubFetch(() => jsonResponse({ roles: [] }));
    expect(await scopedOf('acc-1')).toEqual([]);
    stubFetch(() => jsonResponse({ scoped: [{ principal: 1 }] }));
    await expect(scopedOfRole('leitung')).rejects.toMatchObject({ code: 'invalid_response' });
    stubFetch(() => jsonResponse({}));
    await expect(scopedOfRole('leitung')).rejects.toMatchObject({ code: 'invalid_response' });
  });

  it('reads all holders with the roles in one request (?holders=1)', async () => {
    const mock = stubFetch(() =>
      jsonResponse({
        roles: [apiRole(LEER)],
        holders: [
          { principal: 'acc-1', role: 'leer', origins: ['direct', 'group:g1'] },
          { principal: 'acc-2', role: 'leer', origins: ['group:g2'] },
        ],
        scoped: [{ principal: 'acc-2', role: 'leitung', department: 'd1' }],
      }),
    );
    const got = await listHolders();
    expect(mock.mock.calls.map(([u]) => String(u))).toEqual(['/api/v1/roles?holders=1']);
    expect(got.roles.map((r) => r.id)).toEqual(['leer']);
    expect(got.holders).toEqual([
      { principal: 'acc-1', role: 'leer', direct: true, groupIds: ['g1'] },
      { principal: 'acc-2', role: 'leer', direct: false, groupIds: ['g2'] },
    ]);
    expect(got.scoped).toEqual([{ role: 'leitung', principal: 'acc-2', department: 'd1' }]);

    stubFetch(() => jsonResponse({ roles: [] }));
    await expect(listHolders()).rejects.toMatchObject({ code: 'invalid_response' });
    stubFetch(() => jsonResponse({ roles: [], holders: [{ principal: 1, role: 'x' }] }));
    await expect(listHolders()).rejects.toMatchObject({ code: 'invalid_response' });
  });

  it('reads scopable of a role', async () => {
    stubFetch(() => jsonResponse({ roles: [{ ...apiRole(KASSE), scopable: true }] }));
    expect((await listRoles())[0]!.scopable).toBe(true);
    stubFetch(() => jsonResponse({ roles: [{ ...apiRole(KASSE), scopable: 'yes' }] }));
    await expect(listRoles()).rejects.toMatchObject({ code: 'invalid_response' });
  });
});

describe('role API', () => {
  it('lists roles and checks the answer', async () => {
    const mock = stubFetch(() => jsonResponse({ roles: [apiRole(ADMIN), apiRole(KASSE)] }));
    expect(await listRoles()).toEqual([ADMIN, KASSE]);
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/roles');

    stubFetch(() => jsonResponse({ roles: [{ ...apiRole(KASSE), rights: [1] }] }));
    await expect(listRoles()).rejects.toMatchObject({ code: 'invalid_response' });
    stubFetch(() => jsonResponse({ roles: [{ ...apiRole(KASSE), builtin: 'no' }] }));
    await expect(listRoles()).rejects.toMatchObject({ code: 'invalid_response' });
    stubFetch(() => jsonResponse({}));
    await expect(listRoles()).rejects.toBeInstanceOf(ApiError);
  });

  it('reads the roles of an account and the holders of a role', async () => {
    const mock = stubFetch((url) =>
      url.includes('/principals') ? jsonResponse({ principals: ['a', 'b'] }) : jsonResponse({ roles: [apiRole(LESER)] }),
    );
    expect(await rolesOf('acc/1 x')).toEqual([LESER]);
    expect(await principalsOf('kasse wart')).toEqual(['a', 'b']);
    expect(mock.mock.calls.map(([u]) => u)).toEqual([
      '/api/v1/roles?principal=acc%2F1%20x',
      '/api/v1/roles/kasse%20wart/principals',
    ]);

    stubFetch(() => jsonResponse({ principals: [null] }));
    await expect(principalsOf('x')).rejects.toMatchObject({ code: 'invalid_response' });
  });

  it('reads the catalogue of rights', async () => {
    stubFetch(() => jsonResponse({ rights: ['core.members.read'] }));
    expect(await listRights()).toEqual(['core.members.read']);
    stubFetch(() => jsonResponse({ rights: 'core.members.read' }));
    await expect(listRights()).rejects.toMatchObject({ code: 'invalid_response' });
  });

  it('assigns with PUT and unassigns with DELETE, path parts encoded', async () => {
    const mock = stubFetch(() => new Response(null, { status: 204 }));
    await assignRole('kassen wart', 'acc/1');
    await unassignRole('admin', 'a?b');
    expect(mock.mock.calls.map(([u, init]) => `${init?.method} ${String(u)}`)).toEqual([
      'PUT /api/v1/roles/kassen%20wart/principals/acc%2F1',
      'DELETE /api/v1/roles/admin/principals/a%3Fb',
    ]);
  });

  it('passes the error of the core on', async () => {
    stubFetch(() => jsonResponse({ error: 'last_admin' }, 409));
    await expect(unassignRole('admin', 'a')).rejects.toMatchObject({ status: 409, code: 'last_admin' });
  });
});

describe('suggestRoleId', () => {
  it.each([
    ['Kassenwart', 'kassenwart'],
    ['Übungsleitung Jugend', 'uebungsleitung-jugend'],
    ['  Größe & Maß  ', 'groesse-mass'],
    ['Öffentlichkeitsarbeit', 'oeffentlichkeitsarbeit'],
    ['Trésorière', 'tresoriere'],
    ['2. Vorsitz', 'vorsitz-2'],
    ['1. / 2. Vorsitz', 'vorsitz-1-2'],
    ['Rights', 'rights-role'],
    ['RIGHTS!', 'rights-role'],
    ['123', ''],
    ['!!!', ''],
    ['', ''],
  ])('%j → %j', (name, id) => {
    expect(suggestRoleId(name)).toBe(id);
  });

  it('starts with a letter, keeps to 32 characters and never ends in a dash', () => {
    const id = suggestRoleId('Beauftragte für Datenschutz und Informationssicherheit im Verein');
    expect(id).toBe('beauftragte-fuer-datenschutz-und');
    expect(id.length).toBeLessThanOrEqual(32);
    expect(suggestRoleId('Beauftragte für Datenschutz-und-Infos')).toMatch(/^[a-z][a-z0-9-]{1,31}$/);
    expect(suggestRoleId('abcdefghijklmnopqrstuvwxyzabcde fgh')).toBe('abcdefghijklmnopqrstuvwxyzabcde');
    expect(suggestRoleId('2. Vorsitz')).toMatch(/^[a-z]/);
  });
});

describe('rightsGrantable', () => {
  it.each([
    { name: 'admin, any right', admin: true, rights: [], right: 'core.members.write', want: true },
    // The core lets admin grant the explicit rights too (docs/rollen.md).
    { name: 'admin, explicit right', admin: true, rights: [], right: 'core.mcp.use', want: true },
    { name: 'own right', admin: false, rights: ['imkerei.staende.lesen'], right: 'imkerei.staende.lesen', want: true },
    { name: 'foreign right', admin: false, rights: ['core.roles.write'], right: 'core.members.read', want: false },
  ])('$name', ({ admin, rights, right, want }) => {
    expect(rightsGrantable({ admin, rights: new Set(rights) }, right)).toBe(want);
  });
});

describe('localText', () => {
  it.each([
    [{ de: 'Imkerei', en: 'Beekeeping' }, 'de', 'Imkerei'],
    [{ de: 'Imkerei', en: 'Beekeeping' }, 'fr', 'Beekeeping'],
    [{ fr: 'Apiculture' }, 'de', undefined],
    [undefined, 'de', undefined],
  ])('%j in %s → %s', (texts, lang, want) => {
    expect(localText(texts, lang)).toBe(want);
  });
});

describe('role editor API', () => {
  const groups = [
    { module: 'core', rights: [{ id: 'core.members.read', requires: [] }] },
    {
      module: 'imkerei',
      name: { de: 'Imkerei', en: 'Beekeeping' },
      rights: [
        { id: 'imkerei.staende.lesen', name: { de: 'Stände', en: 'Apiaries' }, requires: [] },
        { id: 'imkerei.x', requires: ['imkerei.staende.lesen'] },
      ],
    },
  ];

  it('reads the groups of the catalogue', async () => {
    const mock = stubFetch(() => jsonResponse({ rights: ['core.members.read', 'imkerei.staende.lesen', 'imkerei.x'], groups }));
    expect(await listRightGroups()).toEqual(groups);
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/roles/rights');
  });

  it('reads a catalogue without prerequisites as one without any', async () => {
    stubFetch(() => jsonResponse({ rights: ['core.members.read'], groups: [{ module: 'core', rights: [{ id: 'core.members.read' }] }] }));
    expect(await listRightGroups()).toEqual([{ module: 'core', rights: [{ id: 'core.members.read', requires: [] }] }]);
  });

  it('reads one role', async () => {
    const mock = stubFetch(() => jsonResponse(apiRole(KASSE)));
    expect(await getRole('kassen wart')).toEqual(KASSE);
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/roles/kassen%20wart');
  });

  it.each([
    { rights: [] },
    { groups: [{ rights: [] }] },
    { groups: [{ module: 'x', rights: [{}] }] },
    { groups: [{ module: 'x', name: 'X', rights: [] }] },
    { groups: [{ module: 'x', rights: [{ id: 'x.a', name: { de: 1 } }] }] },
    { groups: [{ module: 'x', rights: [{ id: 'x.a', requires: 'x.b' }] }] },
    { groups: [{ module: 'x', rights: [{ id: 'x.a', requires: [1] }] }] },
  ])('refuses %j', async (body) => {
    stubFetch(() => jsonResponse(body));
    await expect(listRightGroups()).rejects.toMatchObject({ code: 'invalid_response' });
  });

  it('creates, renames, sets rights and deletes', async () => {
    const answer = apiRole(role('neu-1', ['core.members.read']));
    const mock = stubFetch((_, init) => (init?.method === 'DELETE' ? new Response(null, { status: 204 }) : jsonResponse(answer)));
    expect(await createRole('neu-1', 'Neu', ['core.members.read'])).toEqual(role('neu-1', ['core.members.read']));
    await renameRole('neu 1', 'Neu');
    await setRoleRights('neu-1', []);
    await deleteRole('a/b');
    expect(mock.mock.calls.map(([u, init]) => `${init?.method} ${String(u)} ${String(init?.body ?? '')}`)).toEqual([
      'POST /api/v1/roles {"id":"neu-1","name":"Neu","rights":["core.members.read"]}',
      'PATCH /api/v1/roles/neu%201 {"name":"Neu"}',
      'PUT /api/v1/roles/neu-1/rights {"rights":[]}',
      'DELETE /api/v1/roles/a%2Fb ',
    ]);
  });

  it('passes errors of the core on', async () => {
    stubFetch(() => jsonResponse({ error: 'exists' }, 409));
    await expect(createRole('a', 'A', [])).rejects.toMatchObject({ status: 409, code: 'exists' });
  });
});

describe('roles over groups', () => {
  it('reads the roles of an account with their origins', async () => {
    const mock = stubFetch(() =>
      jsonResponse({
        roles: [
          { ...apiRole(KASSE), origins: ['direct', 'group:g1'] },
          { ...apiRole(LESER), origins: ['group:g2'] },
          apiRole(MODUL),
        ],
      }),
    );
    expect(await rolesWithOrigins('acc 1')).toEqual([
      { ...KASSE, direct: true, groupIds: ['g1'] },
      { ...LESER, direct: false, groupIds: ['g2'] },
      // A core before groups sends no origins: direct.
      { ...MODUL, direct: true, groupIds: [] },
    ]);
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/roles?principal=acc%201');
    stubFetch(() => jsonResponse({ roles: [{ ...apiRole(KASSE), origins: 'direct' }] }));
    await expect(rolesWithOrigins('a')).rejects.toMatchObject({ code: 'invalid_response' });
  });

  it('reads the groups of a role and refuses a broken answer', async () => {
    const mock = stubFetch(() => jsonResponse({ groups: [{ group_id: 'g1', kind: 'rule', reach: 7 }] }));
    expect(await roleGroups('kassen wart')).toEqual([{ groupId: 'g1', kind: 'rule', reach: 7 }]);
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/roles/kassen%20wart/groups');
    for (const g of [{ group_id: 'g1', kind: 'auto', reach: 1 }, { group_id: 'g1', kind: 'rule' }, { kind: 'rule', reach: 1 }]) {
      stubFetch(() => jsonResponse({ groups: [g] }));
      await expect(roleGroups('x')).rejects.toMatchObject({ code: 'invalid_response' });
    }
  });

  it('binds without a body, with the confirmed reach, and unbinds', async () => {
    const mock = stubFetch((url) => (url.endsWith('/rights') ? jsonResponse(apiRole(KASSE)) : new Response(null, { status: 204 })));
    await bindGroup('kasse', 'g/1');
    await bindGroup('kasse', 'g1', 7);
    await unbindGroup('kasse', 'g1');
    await setRoleRights('kasse', ['core.roles.write'], 3);
    expect(mock.mock.calls.map(([u, init]) => `${init?.method} ${String(u)} ${String(init?.body ?? '')}`)).toEqual([
      'PUT /api/v1/roles/kasse/groups/g%2F1 ',
      'PUT /api/v1/roles/kasse/groups/g1 {"confirm_reach":7}',
      'DELETE /api/v1/roles/kasse/groups/g1 ',
      'PUT /api/v1/roles/kasse/rights {"rights":["core.roles.write"],"confirm_reach":3}',
    ]);
  });

  it.each([
    [new ApiError(409, 'confirmation_required', {}, undefined, { error: 'confirmation_required', reach: 7 }), 7],
    [new ApiError(409, 'confirmation_required', {}, undefined, { error: 'confirmation_required', reach: 0 }), 0],
    [new ApiError(409, 'confirmation_required', {}, undefined, { error: 'confirmation_required' }), null],
    [new ApiError(409, 'confirmation_required', {}, undefined, { error: 'confirmation_required', reach: '7' }), null],
    [new ApiError(409, 'exists', {}, undefined, { error: 'exists', reach: 7 }), null],
    [new Error('x'), null],
  ])('reads the reach to confirm from %o', (err, want) => {
    expect(reachToConfirm(err)).toBe(want);
  });

  it.each([
    [{ error: 'confirmation_required', reach: 7, rights: ['core.accounts.read', 'core.roles.write'] }, ['core.accounts.read', 'core.roles.write']],
    [{ error: 'confirmation_required', reach: 7, rights: ['core.roles.write', 3] }, ['core.roles.write']],
    [{ error: 'confirmation_required', reach: 7 }, []],
    [{ error: 'confirmation_required', reach: 7, rights: 'core.roles.write' }, []],
    [{ error: 'confirmation_required', rights: ['core.roles.write'] }, []],
  ])('reads the rights to confirm from %o', (body, want) => {
    expect(rightsToConfirm(new ApiError(409, 'confirmation_required', {}, undefined, body))).toEqual(want);
  });

  it('reads no rights from other errors', () => {
    expect(rightsToConfirm(new ApiError(409, 'exists', {}, undefined, { error: 'exists', reach: 1, rights: ['core.roles.write'] }))).toEqual([]);
    expect(rightsToConfirm(new Error('x'))).toEqual([]);
  });
});
