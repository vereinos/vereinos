import { jsonResponse } from './render';
import { stubDepartmentsApi, type ApiDepartment, type Answer } from './departments';
import type { ApiMember } from './members';

/** A group as the API sends it, without its count (the fake counts). */
export interface ApiGroup {
  id: string;
  key: string;
  name: string;
  kind: 'manual' | 'rule';
  rule?: { department_id: string; subtree: boolean; fee_type_id: string | null }[];
}

export function groupId(n: number): string {
  return `00000000-0000-4000-a000-${String(n).padStart(12, '0')}`;
}

export function manualGroup(n: number, name: string): ApiGroup {
  return { id: groupId(n), key: name.toLowerCase(), name, kind: 'manual' };
}

export function ruleGroup(n: number, name: string, rule: ApiGroup['rule']): ApiGroup {
  return { id: groupId(n), key: name.toLowerCase(), name, kind: 'rule', rule };
}

/**
 * The department API of stubDepartmentsApi plus an in-memory group API:
 * groups, the entries of manual groups, the groups of a member, the
 * preview and GET /api/v1/members?group=. The members of a rule group are
 * fixed per group (ruleMembers); the preview counts with `preview`.
 * GET /api/v1/groups/{id} names the roles bound to it (roleIds).
 * `fail` answers a request first when it returns a Response.
 */
export function stubGroupsApi({
  groups = [],
  entries = {},
  ruleMembers = {},
  preview = () => 0,
  departments = [],
  members = [],
  rights,
  roleIds = {},
  fail,
}: {
  groups?: ApiGroup[];
  entries?: Record<string, string[]>;
  ruleMembers?: Record<string, string[]>;
  preview?: (rule: unknown[]) => number;
  departments?: ApiDepartment[];
  members?: ApiMember[];
  rights?: unknown;
  /** Group id → ids of the roles bound to it. */
  roleIds?: Record<string, string[]>;
  fail?: (method: string, path: string, body: Record<string, unknown>) => Answer;
} = {}) {
  const db = {
    groups: structuredClone(groups),
    entries: structuredClone(entries),
    ruleMembers: structuredClone(ruleMembers),
    roleIds: structuredClone(roleIds),
  };
  let next = 700;
  const idsOf = (g: ApiGroup) => (g.kind === 'manual' ? (db.entries[g.id] ?? []) : (db.ruleMembers[g.id] ?? []));
  const out = (g: ApiGroup) => ({ ...g, ...(g.kind === 'rule' ? { rule: g.rule ?? [] } : {}), count: idsOf(g).length });
  const sorted = () => [...db.groups].sort((a, b) => a.name.localeCompare(b.name, 'de'));

  const stub = stubDepartmentsApi({
    departments,
    members,
    rights,
    fail: (method, path, b) => {
      const failed = fail?.(method, path, b);
      if (failed) return failed;
      if (path === '/api/v1/groups' && method === 'GET') return jsonResponse({ groups: sorted().map(out) });
      if (path === '/api/v1/groups/preview' && method === 'POST') return jsonResponse({ count: preview(b.rule as unknown[]) });
      if (path === '/api/v1/groups' && method === 'POST') {
        const name = String(b.name);
        if (db.groups.some((g) => g.name.toLowerCase() === name.toLowerCase())) return jsonResponse({ error: 'exists', fields: { name: 'exists' } }, 409);
        const g: ApiGroup = { id: groupId(next++), key: String(b.key ?? name.toLowerCase()), name, kind: b.kind as ApiGroup['kind'] };
        if (g.kind === 'rule') g.rule = b.rule as ApiGroup['rule'];
        db.groups.push(g);
        return jsonResponse(out(g), 201);
      }
      const m = /^\/api\/v1\/groups\/([^/]+)(\/members)?(?:\/([^/]+))?$/.exec(path);
      if (m) {
        const g = db.groups.find((x) => x.id === m[1]);
        if (!g) return jsonResponse({ error: 'not_found' }, 404);
        if (!m[2]) {
          if (method === 'GET') return jsonResponse({ ...out(g), role_ids: db.roleIds[g.id] ?? [] });
          if (method === 'PATCH') {
            if (b.name !== undefined) g.name = String(b.name);
            if (b.key !== undefined) g.key = String(b.key);
            if (b.rule !== undefined) g.rule = b.rule as ApiGroup['rule'];
            return jsonResponse(out(g));
          }
          if (method === 'DELETE') {
            db.groups = db.groups.filter((x) => x !== g);
            return new Response(null, { status: 204 });
          }
        }
        if (method === 'GET') {
          const ids = idsOf(g);
          return jsonResponse({
            on: '2026-10-22',
            members: members.filter((x) => ids.includes(x.id)).map((x) => ({ id: x.id, given_name: x.given_name, family_name: x.family_name, source: g.kind })),
          });
        }
        if (g.kind === 'rule') return jsonResponse({ error: 'rule_group' }, 409);
        const list = (db.entries[g.id] ??= []);
        if (method === 'POST') {
          const id = String(b.member_id);
          if (!list.includes(id)) list.push(id);
          return new Response(null, { status: 204 });
        }
        if (method === 'DELETE') {
          if (!list.includes(m[3]!)) return jsonResponse({ error: 'not_found' }, 404);
          db.entries[g.id] = list.filter((x) => x !== m[3]);
          return new Response(null, { status: 204 });
        }
      }
      const mg = /^\/api\/v1\/members\/([^/]+)\/groups$/.exec(path);
      if (mg && method === 'GET') {
        return jsonResponse({
          on: '2026-10-22',
          groups: sorted()
            .filter((g) => idsOf(g).includes(mg[1]!))
            .map(({ id, key, name, kind }) => ({ id, key, name, kind })),
        });
      }
      return undefined;
    },
  });
  // GET /api/v1/members?group= goes through the override of the member API, ahead of fail.
  const inner = stub.mock.getMockImplementation()!;
  stub.mock.mockImplementation(async (input: RequestInfo | URL, init?: RequestInit) => {
    const u = new URL(String(input), 'http://localhost');
    if (u.pathname === '/api/v1/members' && (init?.method ?? 'GET') === 'GET' && u.searchParams.has('group')) {
      const g = db.groups.find((x) => x.id === u.searchParams.get('group'));
      if (!g) return jsonResponse({ error: 'invalid', fields: { group: 'unknown' } }, 400);
      const ids = idsOf(g);
      return jsonResponse({ members: members.filter((x) => ids.includes(x.id)), limit: 500, offset: 0 });
    }
    return inner(input, init);
  });
  return { ...stub, groupsDb: db };
}
