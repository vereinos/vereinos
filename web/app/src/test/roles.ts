import { jsonResponse } from './render';

/** A role as the API sends it. */
export interface ApiRole {
  id: string;
  name: string;
  builtin: boolean;
  rights: string[];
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

type Write = (method: 'PUT' | 'DELETE', role: string, principal: string) => Response | undefined;

/**
 * An in-memory role API for the override of stubMembersApi. `held` maps a
 * role id to its holders; `write` may answer a PUT or DELETE first (errors).
 */
export function rolesApi({
  roles = [ADMIN, KASSE, ROLLEN, LESER, IMKER],
  held = {},
  list,
  write,
}: {
  roles?: ApiRole[];
  held?: Record<string, string[]>;
  /** Status for GET /api/v1/roles instead of the list, e.g. 403. */
  list?: number;
  write?: Write;
} = {}) {
  const holders = new Map(roles.map((r) => [r.id, new Set(held[r.id] ?? [])]));
  const stamp = { created_at: '2026-10-22T09:30:00Z', updated_at: '2026-10-22T09:30:00Z' };
  const out = (rs: ApiRole[]) => jsonResponse({ roles: rs.map((r) => ({ ...r, ...stamp })) });

  return {
    holders,
    handle(method: string, url: string): Response | undefined {
      const u = new URL(url, 'http://localhost');
      if (!u.pathname.startsWith('/api/v1/roles')) return undefined;
      if (list !== undefined) return jsonResponse({ error: 'forbidden' }, list);
      if (u.pathname === '/api/v1/roles' && method === 'GET') {
        const p = u.searchParams.get('principal');
        return out(p === null ? roles : roles.filter((r) => holders.get(r.id)!.has(p)));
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
