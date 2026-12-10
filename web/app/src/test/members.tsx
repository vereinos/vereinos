import { act } from 'react';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter, useLocation, type Location } from 'react-router';
import type { InitOptions } from 'i18next';
import { vi } from 'vitest';
import { App } from '@/app';
import { createI18n, type Language } from '@/i18n';
import { SettingsProvider } from '@/lib/settings-context';
import { jsonResponse, ME_RIGHTS, render, RIGHTS_ADMIN, SIGNED_IN } from './render';
import { ExpandableTextMeasureProvider, type ExpandableTextMeasure } from '@vereinos/ui/components/expandable-text';

/** A member as the API sends it. */
export interface ApiMember {
  id: string;
  given_name: string;
  family_name: string;
  joined_on: string;
  left_on: string | null;
  status: 'active' | 'left';
  erase_after?: string;
  /** Optional fields (docs/mitglieder.md); only the turned-on ones are present. */
  member_number?: string | null;
  email?: string | null;
  phone?: string | null;
  street?: string | null;
  postal_code?: string | null;
  city?: string | null;
  country?: string | null;
  birth_date?: string | null;
  /** Only for an account that writes members only within a scope (GET of one member). */
  editable?: boolean;
  /** Today's departments; the stub sends them only with include=departments. */
  departments?: string[];
}

/** State of the optional fields in stubMembersApi; changed by PUT …/fields and …/fields/wizard. */
export interface FieldsStub {
  fields: string[];
  birthDateAllowed: boolean;
  wizard: string;
  nextNumber: string;
  /** Members a dry run reports as affected. */
  affected: number;
}

export const TODAY = '2026-10-22';
const RETENTION_YEARS = 10;

export function memberId(n: number): string {
  return `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
}

let next = 1;
export function apiMember(given: string, family: string, more: Partial<ApiMember> = {}): ApiMember {
  return withStatus({
    id: memberId(next++),
    given_name: given,
    family_name: family,
    joined_on: '2020-03-01',
    left_on: null,
    status: 'active',
    ...more,
  });
}

function withStatus(m: ApiMember): ApiMember {
  const out: ApiMember = { ...m, status: m.left_on && m.left_on <= TODAY ? 'left' : 'active' };
  delete out.erase_after;
  if (m.left_on) out.erase_after = `${Number(m.left_on.slice(0, 4)) + RETENTION_YEARS}-12-31`;
  return out;
}

type Override = (method: string, url: string, init?: RequestInit) => Response | Promise<Response> | undefined;

/**
 * A small in-memory member API behind a fetch stub, plus GET /api/v1/auth/status
 * and /vos/health. `override` answers a request first when it returns a Response.
 */
export function stubMembersApi({
  members = [],
  status = SIGNED_IN,
  rights = RIGHTS_ADMIN,
  override,
  fields: fieldsInit = {},
}: { members?: ApiMember[]; status?: unknown; rights?: unknown; override?: Override; fields?: Partial<FieldsStub> } = {}) {
  const db = new Map(members.map((m) => [m.id, { ...m }]));
  const fieldState: FieldsStub = { fields: [], birthDateAllowed: true, wizard: 'done', nextNumber: '1', affected: 0, ...fieldsInit };
  const created = { n: 900 };
  const body = (init?: RequestInit) => JSON.parse(String(init?.body ?? '{}')) as Record<string, string>;

  const mock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    const method = init?.method ?? 'GET';
    const answer = override?.(method, url, init);
    if (answer) return answer;
    if (url === '/api/v1/auth/status') return jsonResponse(status);
    if (url === '/vos/health') return jsonResponse({ status: 'ok', version: 'v' });
    if (url === ME_RIGHTS && method === 'GET') return jsonResponse(rights);

    const u = new URL(url, 'http://localhost');
    if (u.pathname === '/api/v1/members/fields' && method === 'GET') {
      return jsonResponse({ fields: fieldState.fields, birth_date_allowed: fieldState.birthDateAllowed });
    }
    if (u.pathname === '/api/v1/members/fields' && method === 'PUT') {
      const b = JSON.parse(String(init?.body ?? '{}')) as { fields: string[]; dry_run: boolean };
      const disabled = fieldState.fields.filter((f) => !b.fields.includes(f));
      const enabled = b.fields.filter((f) => !fieldState.fields.includes(f));
      const answer = { fields: b.fields, enabled, disabled, affected: disabled.length ? fieldState.affected : 0, dry_run: b.dry_run };
      if (!b.dry_run) {
        fieldState.fields = b.fields;
        if (fieldState.wizard !== 'dismissed') fieldState.wizard = 'done';
      }
      return jsonResponse(answer);
    }
    if (u.pathname === '/api/v1/members/fields/wizard') {
      if (method === 'PUT') fieldState.wizard = (JSON.parse(String(init?.body ?? '{}')) as { state: string }).state;
      return jsonResponse({ state: fieldState.wizard });
    }
    if (u.pathname === '/api/v1/members/next-number' && method === 'GET') {
      return jsonResponse({ number: fieldState.nextNumber });
    }
    if (u.pathname === '/api/v1/members' && method === 'GET') {
      const filter = u.searchParams.get('status') ?? 'active';
      const limit = Number(u.searchParams.get('limit') ?? 100);
      const offset = Number(u.searchParams.get('offset') ?? 0);
      const all = [...db.values()].filter((m) => filter === 'all' || m.status === filter);
      const include = u.searchParams.get('include') === 'departments';
      const page = all.slice(offset, offset + limit).map(({ departments, ...m }) => (include ? { ...m, departments: departments ?? [] } : m));
      return jsonResponse({ members: page, limit, offset });
    }
    if (u.pathname === '/api/v1/members' && method === 'POST') {
      const b = body(init);
      const fields: Record<string, string> = {};
      for (const f of ['given_name', 'family_name', 'joined_on']) if (!b[f]?.trim()) fields[f] = 'required';
      if (Object.keys(fields).length) return jsonResponse({ error: 'invalid', fields }, 400);
      const m = withStatus({
        id: memberId(created.n++),
        given_name: b.given_name!.trim(),
        family_name: b.family_name!.trim(),
        joined_on: b.joined_on!,
        left_on: null,
        status: 'active',
      });
      for (const f of fieldState.fields) (m as unknown as Record<string, string | null>)[f] = b[f] ?? null;
      db.set(m.id, m);
      return jsonResponse(m, 201);
    }
    const match = /^\/api\/v1\/members\/([^/]+)(\/leave)?$/.exec(u.pathname);
    const m = match && db.get(match[1]!);
    if (!m) return jsonResponse({ error: 'not_found' }, 404);
    if (method === 'GET' && !match[2]) {
      const { departments: _, ...one } = m;
      return jsonResponse(one);
    }
    if (method === 'PATCH' && !match[2]) {
      const b = body(init);
      const updated = withStatus({ ...m, ...b });
      db.set(m.id, updated);
      return jsonResponse(updated);
    }
    if (method === 'DELETE' && match[2]) {
      if (m.status === 'left') return jsonResponse({ error: 'member_left' }, 409);
      const updated = withStatus({ ...m, left_on: null });
      db.set(m.id, updated);
      return jsonResponse(updated);
    }
    if (method === 'POST' && match[2]) {
      const leftOn = body(init).left_on ?? '';
      if (leftOn < m.joined_on) return jsonResponse({ error: 'invalid', fields: { left_on: 'before_joined' } }, 400);
      const updated = withStatus({ ...m, left_on: leftOn });
      db.set(m.id, updated);
      return jsonResponse(updated);
    }
    return jsonResponse({ error: 'not_found' }, 404);
  });
  vi.stubGlobal('fetch', mock);
  return { mock, db, fields: fieldState };
}

/** "METHOD url" of every fetch call. */
export function requests(mock: ReturnType<typeof stubMembersApi>['mock']): string[] {
  return mock.mock.calls.map(([input, init]) => `${init?.method ?? 'GET'} ${String(input)}`);
}

/** Requests for members, without those of the optional fields' setup (…/fields, …/next-number). */
export function memberRequests(mock: ReturnType<typeof stubMembersApi>['mock']): string[] {
  return requests(mock).filter(
    (r) => r.includes('/api/v1/members') && !r.includes('/api/v1/members/fields') && !r.includes('/api/v1/members/next-number'),
  );
}

/** Renders the app like renderApp and records every location it visits. */
export async function renderMembersApp({
  path,
  language = 'de',
  i18nOptions,
  measure,
}: {
  path: string;
  language?: Language;
  i18nOptions?: InitOptions;
  /** What every ExpandableText measures; jsdom has no layout, so without it everything fits. */
  measure?: ExpandableTextMeasure;
}) {
  const locations: Location[] = [];
  function Spy() {
    const location = useLocation();
    if (locations[locations.length - 1] !== location) locations.push(location);
    return null;
  }
  const app = (
    <I18nextProvider i18n={createI18n(language, i18nOptions)}>
      <MemoryRouter initialEntries={[path]}>
        <SettingsProvider initial={{ scheme: 'system', language }}>
          <App />
          <Spy />
        </SettingsProvider>
      </MemoryRouter>
    </I18nextProvider>
  );
  const rendered = await render(measure ? <ExpandableTextMeasureProvider value={measure}>{app}</ExpandableTextMeasureProvider> : app);
  return { ...rendered, locations, current: () => locations[locations.length - 1]! };
}

export async function type(input: Element | null, value: string) {
  if (!(input instanceof HTMLInputElement)) throw new Error('input not found');
  await act(async () => {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
    setter.call(input, value);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

export function byText<T extends Element = HTMLElement>(root: Element, selector: string, text: string): T {
  const el = [...root.querySelectorAll<T>(selector)].find((e) => e.textContent?.includes(text));
  if (!el) throw new Error(`no ${selector} with "${text}"`);
  return el;
}

/** Visible names of the list rows, in order. */
export function rowNames(root: Element): string[] {
  return [...root.querySelectorAll('main ul > li[data-person] [data-person-name]')].map((e) => e.textContent ?? '');
}
