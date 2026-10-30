import { vi } from 'vitest';
import {
  type Apiary,
  type ApiaryRole,
  type Hive,
  type Inspection,
  type Me,
  type Observations,
  RIGHT_READ,
  RIGHT_WRITE,
  type Score,
} from '@/types';

export const ME: Me = { name: 'Anna Imkerin', rights: [RIGHT_READ, RIGHT_WRITE], coreUrl: 'https://verein.example' };

export function json(body: unknown, status = 200): Response {
  return new Response(status === 204 ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

export const EMPTY_OBSERVATIONS: Observations = {
  strength: null,
  uncappedBrood: null,
  cappedBrood: null,
  honeyStores: null,
  pollenStores: null,
  queenCells: null,
  swarmCells: null,
  supersedureCells: null,
  queenSeen: null,
  totalFrames: null,
  eggsFrames: null,
  uncappedBroodFrames: null,
  cappedBroodFrames: null,
  droneBroodFrames: null,
  pollenFrames: null,
  nectarFrames: null,
  honeyFrames: null,
  emptyFrames: null,
  broodPattern: null,
};

export const NO_SCORE: Score = {
  overallScore: null,
  populationScore: null,
  storesScore: null,
  queenScore: null,
  warnings: [],
  confidence: 0,
};

export function apiary(over: Partial<Apiary> = {}): Apiary {
  return {
    id: 'a1',
    name: 'Garten am Bach',
    location: 'Chemnitz',
    latitude: 50.8333,
    longitude: 12.9167,
    settings: { inspectionType: 'data_driven' },
    hiveCount: 0,
    role: 'OWNER',
    isShared: false,
    ...over,
  };
}

export function hive(over: Partial<Hive> = {}): Hive {
  return {
    id: 'h1',
    name: 'Volk 1',
    apiaryId: 'a1',
    status: 'ACTIVE',
    inspectionType: 'data_driven',
    boxes: [],
    hiveScore: NO_SCORE,
    lastInspectionWarnings: [],
    ...over,
  };
}

export function inspection(over: Partial<Inspection> = {}): Inspection {
  return {
    id: 'i1',
    hiveId: 'h1',
    date: '2026-10-25T12:00:00.000Z',
    isAllDay: false,
    notes: null,
    observations: EMPTY_OBSERVATIONS,
    status: 'COMPLETED',
    score: NO_SCORE,
    actions: [],
    createdByUserName: 'Anna Imkerin',
    ...over,
  };
}

/** The score the fake server calculates: strength out of 20 frames, as a stand-in. */
function scoreOf(o: Observations): Score {
  if (o.strength === null) return NO_SCORE;
  const v = Math.min(10, o.strength / 2);
  return { overallScore: v, populationScore: v, storesScore: null, queenScore: null, warnings: o.supersedureCells ? ['supersedure'] : [], confidence: 0.5 };
}

type Body = Record<string, unknown>;

/**
 * An in-memory module behind a fetch mock, with the paths and JSON shapes
 * of the Go server. `fail` answers a "METHOD path" with a status instead.
 */
export class FakeServer {
  me: Me = { ...ME };
  apiaries: Apiary[] = [];
  hives: Hive[] = [];
  inspections: Inspection[] = [];
  fail: Record<string, number> = {};
  /** Bodies of the writing calls, as sent. */
  sent: { method: string; path: string; body: Body | undefined }[] = [];
  private next = 1;

  readonly fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), 'https://imkerei.example');
    const method = init?.method ?? 'GET';
    const body = init?.body ? (JSON.parse(String(init.body)) as Body) : undefined;
    if (method !== 'GET') this.sent.push({ method, path: url.pathname, body });
    const failure = this.fail[`${method} ${url.pathname}`] ?? this.fail[`* ${url.pathname}`] ?? this.fail['*'];
    if (failure !== undefined) {
      if (failure === 0) throw new TypeError('Failed to fetch');
      return json({ statusCode: failure, message: 'server text that must not show', error: 'x' }, failure);
    }
    return this.route(method, url, body);
  });

  install(): this {
    vi.stubGlobal('fetch', this.fetch);
    return this;
  }

  /** Calls as "METHOD path?query". */
  calls(): string[] {
    return this.fetch.mock.calls.map(([input, init]) => `${init?.method ?? 'GET'} ${String(input)}`);
  }

  lastBody(method: string, path: string): Body {
    const hit = this.sent.filter((s) => s.method === method && s.path === path).at(-1);
    if (!hit?.body) throw new Error(`no ${method} ${path}`);
    return hit.body;
  }

  private id(prefix: string) {
    return `${prefix}${this.next++}`;
  }

  private role(apiaryId: string): ApiaryRole | undefined {
    return this.apiaries.find((a) => a.id === apiaryId)?.role;
  }

  private route(method: string, url: URL, body: Body | undefined): Response {
    const p = url.pathname.split('/').filter(Boolean);
    const notFound = json({ statusCode: 404, message: 'Not Found' }, 404);
    if (p[0] !== 'api') return notFound;
    const [, kind, id] = p;
    if (kind === 'me' && method === 'GET') return json(this.me);

    if (kind === 'apiaries') {
      if (!id && method === 'GET') {
        const list = this.apiaries.map((a) => ({
          ...a,
          hiveCount: this.hives.filter((h) => h.apiaryId === a.id && h.status !== 'ARCHIVED').length,
        }));
        return json({ apiaries: list, pendingMemberships: 0 });
      }
      if (!id && method === 'POST') {
        const a = apiary({ ...(body as Partial<Apiary>), id: this.id('a'), role: 'OWNER', hiveCount: 0 });
        this.apiaries.push(a);
        return json(a, 201);
      }
      const a = this.apiaries.find((x) => x.id === id);
      if (!a) return notFound;
      if (method === 'GET') return json(a);
      if (method === 'PATCH') {
        Object.assign(a, body);
        return json(a);
      }
      if (method === 'DELETE') {
        this.apiaries = this.apiaries.filter((x) => x !== a);
        const gone = new Set(this.hives.filter((h) => h.apiaryId === a.id).map((h) => h.id));
        this.hives = this.hives.filter((h) => !gone.has(h.id));
        this.inspections = this.inspections.filter((i) => !gone.has(i.hiveId));
        return json(a);
      }
    }

    if (kind === 'hives') {
      if (!id && method === 'GET') {
        const apiaryId = url.searchParams.get('apiaryId');
        return json(this.hives.filter((h) => h.apiaryId === apiaryId && h.status === 'ACTIVE'));
      }
      if (!id && method === 'POST') {
        const h = hive({ ...(body as Partial<Hive>), id: this.id('h') });
        h.inspectionType = this.apiaries.find((a) => a.id === h.apiaryId)?.settings.inspectionType ?? 'data_driven';
        this.hives.push(h);
        return json({ id: h.id, status: h.status }, 201);
      }
      const h = this.hives.find((x) => x.id === id);
      if (!h || !this.role(h.apiaryId)) return notFound;
      if (method === 'GET') return json(h);
      if (method === 'PATCH') {
        Object.assign(h, body);
        return json(h);
      }
      if (method === 'DELETE') {
        h.status = 'ARCHIVED';
        return json(h);
      }
    }

    if (kind === 'inspections') {
      if (!id && method === 'GET') {
        const hiveId = url.searchParams.get('hiveId');
        return json(this.inspections.filter((i) => i.hiveId === hiveId));
      }
      if (!id && method === 'POST') {
        const b = body as unknown as Inspection;
        const ins = inspection({ ...b, id: this.id('i'), notes: b.notes || null, score: scoreOf(b.observations) });
        this.inspections.unshift(ins);
        return json({ id: ins.id, hiveId: ins.hiveId, status: ins.status, date: ins.date }, 201);
      }
      const ins = this.inspections.find((x) => x.id === id);
      if (!ins) return notFound;
      if (method === 'GET') return json(ins);
      if (method === 'PATCH') {
        const b = body as unknown as Partial<Inspection>;
        Object.assign(ins, b, { notes: b.notes === undefined ? ins.notes : b.notes || null });
        if (b.observations) ins.score = scoreOf(b.observations);
        return json({ id: ins.id, hiveId: ins.hiveId, status: ins.status, date: ins.date, isAllDay: ins.isAllDay });
      }
      if (method === 'DELETE') {
        this.inspections = this.inspections.filter((x) => x !== ins);
        return new Response(`Inspection #${ins.id} has been successfully removed`, {
          status: 200,
          headers: { 'Content-Type': 'text/plain; charset=utf-8' },
        });
      }
    }
    return notFound;
  }
}
