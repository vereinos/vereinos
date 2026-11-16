import { jsonResponse } from './render';
import { stubMembersApi, type ApiMember } from './members';

/** A department as the API sends it. */
export interface ApiDepartment {
  id: string;
  key: string;
  parent_id: string | null;
  name: string;
  fee_types: { id: string; key: string; name: string }[];
  current_members?: number;
}

export interface ApiMembership {
  id: string;
  department_id: string;
  fee_type_id: string | null;
  started_on: string;
  ended_on: string | null;
  status: 'current' | 'future' | 'past';
}

export function deptId(n: number): string {
  return `00000000-0000-4000-9000-${String(n).padStart(12, '0')}`;
}

export function dept(n: number, name: string, parent: number | null = null, fees: string[] = [], members?: number): ApiDepartment {
  return {
    id: deptId(n),
    key: name.toLowerCase(),
    parent_id: parent === null ? null : deptId(parent),
    name,
    fee_types: fees.map((f, i) => ({ id: deptId(n * 100 + i + 1), key: f.toLowerCase(), name: f })),
    ...(members === undefined ? {} : { current_members: members }),
  };
}

export type Answer = Response | undefined;

/**
 * The member API of stubMembersApi plus an in-memory department API:
 * departments, fee types, the wizard state and the memberships of members.
 * `fail` answers a request first when it returns a Response.
 */
export function stubDepartmentsApi({
  departments = [],
  memberships = {},
  members = [],
  wizard = 'open',
  rights,
  inDepartment = {},
  fail,
}: {
  departments?: ApiDepartment[];
  memberships?: Record<string, ApiMembership[]>;
  members?: ApiMember[];
  wizard?: string;
  rights?: unknown;
  /** Member ids per department id for GET /api/v1/members?department=. */
  inDepartment?: Record<string, string[]>;
  fail?: (method: string, path: string, body: Record<string, unknown>) => Answer;
} = {}) {
  // Copies, so a test that changes them leaves the next one alone.
  const db = { departments: structuredClone(departments), memberships: structuredClone(memberships), wizard };
  let next = 500;
  const body = (init?: RequestInit) => JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
  const stub = stubMembersApi({
    members,
    rights,
    override: (method, url, init) => {
      const u = new URL(url, 'http://localhost');
      const path = u.pathname;
      const b = body(init);
      const failed = fail?.(method, path, b);
      if (failed) return failed;
      if (path === '/api/v1/members' && method === 'GET' && u.searchParams.has('department')) {
        const ids = inDepartment[u.searchParams.get('department')!] ?? [];
        return jsonResponse({ members: members.filter((m) => ids.includes(m.id)), limit: 500, offset: 0 });
      }
      if (path === '/api/v1/departments' && method === 'GET') return jsonResponse({ departments: db.departments });
      if (path === '/api/v1/departments/wizard') {
        if (method === 'PUT') db.wizard = String(b.state);
        return jsonResponse({ state: db.wizard });
      }
      if (path === '/api/v1/departments' && method === 'POST') {
        const d: ApiDepartment = {
          id: deptId(next++),
          key: String(b.name).toLowerCase(),
          parent_id: (b.parent_id as string | null) ?? null,
          name: String(b.name),
          fee_types: [],
          current_members: 0,
        };
        db.departments.push(d);
        return jsonResponse(d, 201);
      }
      let m = /^\/api\/v1\/departments\/([^/]+)(\/fee-types)?$/.exec(path);
      if (m) {
        const d = db.departments.find((x) => x.id === m![1]);
        if (!d) return jsonResponse({ error: 'not_found' }, 404);
        if (m[2] && method === 'POST') {
          const f = { id: deptId(next++), key: String(b.name).toLowerCase(), name: String(b.name) };
          d.fee_types.push(f);
          return jsonResponse(f, 201);
        }
        if (method === 'PATCH') {
          if (b.name !== undefined) d.name = String(b.name);
          if ('parent_id' in b) d.parent_id = b.parent_id as string | null;
          return jsonResponse(d);
        }
        if (method === 'DELETE') {
          db.departments = db.departments.filter((x) => x !== d);
          return new Response(null, { status: 204 });
        }
      }
      m = /^\/api\/v1\/fee-types\/([^/]+)$/.exec(path);
      if (m) {
        for (const d of db.departments) {
          const f = d.fee_types.find((x) => x.id === m![1]);
          if (!f) continue;
          if (method === 'PATCH') {
            f.name = String(b.name);
            return jsonResponse(f);
          }
          d.fee_types = d.fee_types.filter((x) => x !== f);
          return new Response(null, { status: 204 });
        }
        return jsonResponse({ error: 'not_found' }, 404);
      }
      m = /^\/api\/v1\/members\/([^/]+)\/departments(?:\/([^/]+))?(\/fee-change)?$/.exec(path);
      if (m) {
        const list = (db.memberships[m[1]!] ??= []);
        if (!m[2] && method === 'GET') return jsonResponse({ memberships: list });
        if (!m[2] && method === 'POST') {
          const ms: ApiMembership = {
            id: deptId(next++),
            department_id: String(b.department_id),
            fee_type_id: (b.fee_type_id as string | null) ?? null,
            started_on: String(b.started_on),
            ended_on: null,
            status: 'current',
          };
          list.push(ms);
          return jsonResponse(ms, 201);
        }
        const ms = list.find((x) => x.id === m![2]);
        if (!ms) return jsonResponse({ error: 'not_found' }, 404);
        if (m[3]) {
          // The fake ends it on the day itself; the core takes the day before.
          ms.ended_on = String(b.on);
          ms.status = 'past';
          const succ: ApiMembership = { ...ms, id: deptId(next++), fee_type_id: String(b.fee_type_id), started_on: String(b.on), ended_on: null, status: 'current' };
          list.push(succ);
          return jsonResponse(succ, 201);
        }
        if (method === 'PATCH') {
          if ('fee_type_id' in b) ms.fee_type_id = b.fee_type_id as string | null;
          if ('started_on' in b) ms.started_on = String(b.started_on);
          if ('ended_on' in b) ms.ended_on = b.ended_on as string | null;
          return jsonResponse(ms);
        }
        if (method === 'DELETE') {
          db.memberships[m[1]!] = list.filter((x) => x !== ms);
          return new Response(null, { status: 204 });
        }
      }
      return undefined;
    },
  });
  return { ...stub, departmentsDb: db };
}

/** "METHOD path body" of the requests that change something. */
export function writes(mock: ReturnType<typeof stubDepartmentsApi>['mock']): string[] {
  return mock.mock.calls
    .filter(([, init]) => init?.method && init.method !== 'GET')
    .map(([input, init]) => `${init!.method} ${String(input)}${init!.body ? ` ${String(init!.body)}` : ''}`);
}
