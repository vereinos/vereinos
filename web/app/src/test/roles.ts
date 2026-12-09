import { CORE_RIGHTS, type RightGroup } from '@/lib/roles';
import { jsonResponse } from './render';

/** A role as the API sends it. */
export interface ApiRole {
  id: string;
  name: string;
  builtin: boolean;
  rights: string[];
  scopable?: boolean;
}

export const apiRole = (id: string, name: string, rights: string[] = [], builtin = false): ApiRole => ({
  id,
  name,
  builtin,
  rights,
});

export const ADMIN = apiRole('admin', 'Administration', [], true);
export const KASSE = apiRole('kassenwart', 'Kassenwart', ['core.members.read', 'core.members.write']);
export const ROLLEN = apiRole('rollenwart', 'Rollenwart', ['core.roles.read', 'core.roles.write', 'core.members.read']);
export const LESER = apiRole('leser', 'Leser', ['core.roles.read']);
export const IMKER = apiRole('imker', 'Imker', ['core.members.read', 'imkerei.staende.lesen']);
/** Can be given for one department only. */
export const LEITUNG: ApiRole = { ...apiRole('leitung', 'Abteilungsleitung', ['core.members.read']), scopable: true };

/** A ready-made role as GET /api/v1/role-templates sends it. */
export interface ApiTemplate {
  id: string;
  scoped: boolean;
  rights: string[];
  state: 'create' | 'extend' | 'present';
  missing: string[];
  role_name: string;
  role_rights: string[];
  holders: number;
  allowed: boolean;
  reason: '' | 'escalation' | 'builtin' | 'empty';
}

export const apiTemplate = (id: string, rights: string[], over: Partial<ApiTemplate> = {}): ApiTemplate => ({
  id,
  scoped: false,
  rights,
  state: 'create',
  missing: rights,
  role_name: '',
  role_rights: [],
  holders: 0,
  allowed: rights.length > 0,
  reason: rights.length > 0 ? '' : 'empty',
  ...over,
});

/** May answer POST /api/v1/role-templates/{id} first; otherwise it creates or completes the role and answers 204. */
type TemplateWrite = (id: string, body: Record<string, unknown>) => Response | undefined;

/** A role given for one department, as GET /api/v1/roles/{id}/scoped sends it. */
export interface ApiScoped {
  principal: string;
  department: string;
}
/** May answer PUT or DELETE /api/v1/roles/{id}/scoped/{principal}/{department} first. */
type ScopedWrite = (method: 'PUT' | 'DELETE', role: string, principal: string, department: string) => Response | undefined;

type Write = (method: 'PUT' | 'DELETE', role: string, principal: string) => Response | undefined;
/** May answer a write to a role itself first: POST, PATCH, PUT …/rights, DELETE. */
type Change = (method: string, path: string, body: Record<string, unknown>) => Response | undefined;
/** A group a role is bound to, as GET /api/v1/roles/{id}/groups sends it. */
export interface ApiBinding {
  group_id: string;
  kind: 'manual' | 'rule';
  reach: number;
}
/** May answer PUT or DELETE /api/v1/roles/{id}/groups/{group} first (errors, 409 confirmation_required). */
type Bind = (method: 'PUT' | 'DELETE', role: string, group: string, body: Record<string, unknown>) => Response | undefined;

/** The prerequisites of the core rights, as access.Requires has them. */
const CORE_REQUIRES: Record<string, string[]> = {
  'core.members.write': ['core.members.read'],
  'core.roles.write': ['core.roles.read'],
  'core.accounts.invite': ['core.accounts.read'],
  'core.accounts.manage': ['core.accounts.read'],
  'core.groups.read': ['core.members.read'],
  'core.groups.write': ['core.groups.read'],
  'core.members.birthdate': ['core.members.read'],
};

/** The catalogue of the tests: the core rights, then the beekeeping module; one right has no name. */
export const GROUPS: RightGroup[] = [
  { module: 'core', rights: CORE_RIGHTS.map((id) => ({ id, requires: CORE_REQUIRES[id] ?? [] })) },
  {
    module: 'imkerei',
    name: { de: 'Imkerei', en: 'Beekeeping' },
    rights: [
      { id: 'imkerei.staende.lesen', name: { de: 'Stände und Völker ansehen', en: 'View apiaries and hives' }, requires: [] },
      { id: 'imkerei.staende.schreiben', name: { de: 'Stände pflegen', en: 'Manage apiaries' }, requires: ['imkerei.staende.lesen'] },
      { id: 'imkerei.nachweise.drucken', requires: ['imkerei.staende.lesen'] },
    ],
  },
];

/** A module whose two rights have no name (allowed for modules of the community store). */
export const CHAT: RightGroup = {
  module: 'chat',
  name: { de: 'Chat', en: 'Chat' },
  rights: [
    { id: 'chat.lesen', requires: [] },
    { id: 'chat.schreiben', requires: ['chat.lesen'] },
  ],
};

/**
 * An in-memory role API for the override of stubMembersApi. `held` maps a
 * role id to its holders; `write` may answer a PUT or DELETE first (errors).
 * `bindings` are the groups of each role (binding adds one with reach 0),
 * `viaGroups` the roles an account holds through groups (principal → role
 * → group ids); GET ?principal= names both in `origins`.
 */
export function rolesApi({
  roles = [ADMIN, KASSE, ROLLEN, LESER, IMKER],
  held = {},
  list,
  write,
  groups = GROUPS,
  change,
  bindings = {},
  bind,
  viaGroups = {},
  scoped = {},
  scopedWrite,
  templates = [],
  templateWrite,
}: {
  roles?: ApiRole[];
  held?: Record<string, string[]>;
  /** Status for GET /api/v1/roles instead of the list, e.g. 403. */
  list?: number;
  write?: Write;
  groups?: RightGroup[];
  change?: Change;
  bindings?: Record<string, ApiBinding[]>;
  bind?: Bind;
  viaGroups?: Record<string, Record<string, string[]>>;
  /** Assignments for one department per role id. */
  scoped?: Record<string, ApiScoped[]>;
  scopedWrite?: ScopedWrite;
  /** The answer of GET /api/v1/role-templates; [] by default. */
  templates?: ApiTemplate[];
  templateWrite?: TemplateWrite;
} = {}) {
  const given = new Map(Object.entries(structuredClone(scoped)));
  const bound = new Map(Object.entries(structuredClone(bindings)));
  const all = roles.map((r) => ({ ...r }));
  const holders = new Map(all.map((r) => [r.id, new Set(held[r.id] ?? [])]));
  const stamp = { created_at: '2026-10-22T09:30:00Z', updated_at: '2026-10-22T09:30:00Z' };
  const one = (r: ApiRole, status = 200) => jsonResponse({ ...r, ...stamp }, status);
  const out = (rs: ApiRole[]) => jsonResponse({ roles: rs.map((r) => ({ ...r, ...stamp })) });

  function roleWrite(method: string, path: string, init?: RequestInit): Response | undefined {
    const body = JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
    if (path === '/api/v1/roles' && method !== 'POST') return undefined;
    const answer = change?.(method, path, body);
    if (answer) return answer;
    if (method === 'POST') {
      const id = String(body.id);
      if (holders.has(id)) return jsonResponse({ error: 'exists' }, 409);
      const r = apiRole(id, String(body.name), [...(body.rights as string[])].sort());
      all.push(r);
      holders.set(id, new Set());
      return one(r, 201);
    }
    const m = /^\/api\/v1\/roles\/([^/]+)(\/rights)?$/.exec(path);
    const r = m && all.find((x) => x.id === decodeURIComponent(m[1]!));
    if (!m || !r) return undefined;
    if (r.builtin) return jsonResponse({ error: 'builtin' }, 409);
    if (method === 'PATCH' && !m[2]) {
      r.name = String(body.name);
      return one(r);
    }
    if (method === 'PUT' && m[2]) {
      r.rights = [...new Set(body.rights as string[])].sort();
      return one(r);
    }
    if (method === 'DELETE' && !m[2]) {
      all.splice(all.indexOf(r), 1);
      holders.delete(r.id);
      return new Response(null, { status: 204 });
    }
    return undefined;
  }

  return {
    holders,
    given,
    roles: all,
    bound,
    handle(method: string, url: string, init?: RequestInit): Response | undefined {
      const u = new URL(url, 'http://localhost');
      if (u.pathname === '/api/v1/role-templates' && method === 'GET') return jsonResponse({ templates });
      const tm = /^\/api\/v1\/role-templates\/([^/]+)$/.exec(u.pathname);
      if (tm && method === 'POST') {
        const id = decodeURIComponent(tm[1]!);
        const body = JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
        const answer = templateWrite?.(id, body);
        if (answer) return answer;
        const rights = body.rights as string[];
        const r = all.find((x) => x.id === id);
        if (r) r.rights = [...new Set([...r.rights, ...rights])].sort();
        else {
          all.push(apiRole(id, String(body.name), [...rights].sort()));
          all.sort((a, b) => a.id.localeCompare(b.id));
          holders.set(id, new Set());
        }
        return new Response(null, { status: 204 });
      }
      if (!u.pathname.startsWith('/api/v1/roles')) return undefined;
      if (list !== undefined) return jsonResponse({ error: 'forbidden' }, list);
      if (u.pathname === '/api/v1/roles/rights' && method === 'GET') {
        return jsonResponse({ rights: groups.flatMap((g) => g.rights.map((r) => r.id)), groups });
      }
      if (u.pathname === '/api/v1/roles' && method === 'GET') {
        const p = u.searchParams.get('principal');
        if (p === null) return out(all);
        const stamp2 = (r: ApiRole) => {
          const origins = [...(holders.get(r.id)!.has(p) ? ['direct'] : []), ...(viaGroups[p]?.[r.id] ?? []).map((g) => `group:${g}`)];
          return { ...r, ...stamp, origins };
        };
        const mine = [...given].flatMap(([role, list]) =>
          list.filter((a) => a.principal === p).map((a) => ({ role, department: a.department })),
        );
        return jsonResponse({ roles: all.map(stamp2).filter((r) => r.origins.length > 0), scoped: mine });
      }
      const sc = /^\/api\/v1\/roles\/([^/]+)\/scoped(?:\/([^/]+)\/([^/]+))?$/.exec(u.pathname);
      if (sc) {
        const id = decodeURIComponent(sc[1]!);
        if (!all.some((r) => r.id === id)) return jsonResponse({ error: 'not_found' }, 404);
        const list = given.get(id) ?? [];
        if (method === 'GET' && !sc[2]) return jsonResponse({ scoped: list });
        const principal = decodeURIComponent(sc[2] ?? '');
        const department = decodeURIComponent(sc[3] ?? '');
        if (method === 'PUT' || method === 'DELETE') {
          const answer = scopedWrite?.(method, id, principal, department);
          if (answer) return answer;
          const others = list.filter((a) => a.principal !== principal || a.department !== department);
          given.set(id, method === 'PUT' ? [...others, { principal, department }] : others);
          return new Response(null, { status: 204 });
        }
        return jsonResponse({ error: 'not_found' }, 404);
      }
      const g = /^\/api\/v1\/roles\/([^/]+)\/groups(?:\/([^/]+))?$/.exec(u.pathname);
      if (g) {
        const id = decodeURIComponent(g[1]!);
        if (!all.some((r) => r.id === id)) return jsonResponse({ error: 'not_found' }, 404);
        const list = bound.get(id) ?? [];
        if (method === 'GET' && !g[2]) return jsonResponse({ groups: list });
        const group = decodeURIComponent(g[2] ?? '');
        if (method === 'PUT' || method === 'DELETE') {
          const answer = bind?.(method, id, group, JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>);
          if (answer) return answer;
          if (method === 'PUT' && !list.some((b) => b.group_id === group)) bound.set(id, [...list, { group_id: group, kind: 'manual', reach: 0 }]);
          if (method === 'DELETE') bound.set(id, list.filter((b) => b.group_id !== group));
          return new Response(null, { status: 204 });
        }
        return jsonResponse({ error: 'not_found' }, 404);
      }
      const single = /^\/api\/v1\/roles\/([^/]+)$/.exec(u.pathname);
      if (single && method === 'GET') {
        const r = all.find((x) => x.id === decodeURIComponent(single[1]!));
        return r ? one(r) : jsonResponse({ error: 'not_found' }, 404);
      }
      if (method !== 'GET' && !u.pathname.includes('/principals')) {
        return roleWrite(method, u.pathname, init) ?? jsonResponse({ error: 'not_found' }, 404);
      }
      const m = /^\/api\/v1\/roles\/([^/]+)\/principals(?:\/([^/]+))?$/.exec(u.pathname);
      const id = m && decodeURIComponent(m[1]!);
      const set = id ? holders.get(id) : undefined;
      if (!m || !set) return jsonResponse({ error: 'not_found' }, 404);
      if (method === 'GET' && !m[2]) return jsonResponse({ principals: [...set].sort() });
      const principal = decodeURIComponent(m[2] ?? '');
      if (method === 'PUT' || method === 'DELETE') {
        const answer = write?.(method, id!, principal);
        if (answer) return answer;
        if (method === 'PUT') set.add(principal);
        else set.delete(principal);
        return new Response(null, { status: 204 });
      }
      return jsonResponse({ error: 'not_found' }, 404);
    },
  };
}
