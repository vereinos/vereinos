// /api/tasks of the fake module, as internal/api/tasks.go answers.
import type { FakeServer } from './fake-server';
import { json } from './fake-server';
import type { ApiaryRole, Task } from '@/types';

type Body = Record<string, unknown>;

export function task(over: Partial<Task> = {}): Task {
  return {
    id: 't1',
    hiveId: 'h1',
    hiveName: 'Volk 1',
    apiaryId: 'a1',
    kind: 'FEED',
    source: 'inspection',
    sourceId: 'i1',
    dueDate: '2026-10-31',
    status: 'OPEN',
    closedAt: null,
    overdue: false,
    role: 'OWNER',
    ...over,
  };
}

const writes = (role: ApiaryRole | undefined) => role === 'OWNER' || role === 'EDITOR';

/** GET/PATCH/POST /api/tasks and /api/tasks/settings; role is the role of the person at an apiary. */
export function taskRoute(s: FakeServer, method: string, url: URL, body: Body | undefined, role: (apiaryId: string) => ApiaryRole | undefined): Response {
  const p = url.pathname.split('/').filter(Boolean);
  const notFound = json({ statusCode: 404, message: 'Not Found' }, 404);
  if (p[2] === 'settings') {
    if (method === 'GET') return json({ notify: s.taskNotify });
    if (method === 'PUT') {
      s.taskNotify = body!.notify === true;
      return json({ notify: s.taskNotify });
    }
    return notFound;
  }
  if (!p[2] && method === 'GET') {
    const open = s.tasks.filter((t) => t.status === 'OPEN' && role(t.apiaryId));
    return json(open.map((t) => ({ ...t, role: role(t.apiaryId) })).sort((a, b) => a.dueDate.localeCompare(b.dueDate)));
  }
  if (!p[2] && method === 'POST') {
    const hive = s.hives.find((h) => h.id === body!.hiveId);
    if (!hive || !role(hive.apiaryId)) return notFound;
    if (!writes(role(hive.apiaryId))) return json({ statusCode: 403 }, 403);
    const open = s.tasks.find((t) => t.hiveId === hive.id && t.kind === body!.kind && t.status === 'OPEN');
    if (open) return json(open);
    const t = task({
      id: `t-${s.tasks.length + 1}`,
      hiveId: hive.id,
      hiveName: hive.name,
      apiaryId: hive.apiaryId,
      kind: String(body!.kind),
      source: 'harvest',
      sourceId: String(body!.sourceId),
      dueDate: String(body!.dueDate),
      role: role(hive.apiaryId),
    });
    s.tasks.push(t);
    return json(t, 201);
  }
  const t = s.tasks.find((x) => x.id === p[2]);
  if (!t || !role(t.apiaryId)) return notFound;
  if (method !== 'PATCH') return notFound;
  if (!writes(role(t.apiaryId))) return json({ statusCode: 403 }, 403);
  if (typeof body!.status === 'string') {
    t.status = body!.status as Task['status'];
    t.closedAt = t.status === 'OPEN' ? null : '2026-10-31T09:00:00.000Z';
  }
  if (typeof body!.dueDate === 'string') t.dueDate = body!.dueDate;
  return json(t);
}
