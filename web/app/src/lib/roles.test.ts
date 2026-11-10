import { describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import { ApiError } from './auth';
import {
  assignRole,
  effectiveGrants,
  hasRight,
  listRights,
  listRoles,
  mayManage,
  ownGrants,
  principalsOf,
  rightLabelKey,
  rolesOf,
  unassignRole,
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
