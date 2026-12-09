import { describe, expect, it } from 'vitest';
import { hasAnyRight, mayAdminister } from '@/lib/admin';
import { grantsHave, type GrantsState } from '@/lib/grants-context';
import { hasRight, hasRightSomewhere, RIGHT_MEMBERS_READ } from '@/lib/roles';
import { expectForbidden, flush, jsonResponse } from '@/test/render';
import { apiMember, renderMembersApp, requests, rowNames, stubMembersApi } from '@/test/members';
import { dept, deptId } from '@/test/departments';

// A department leader: core.members.read for Fußball only (part 4-ii, AC 7, 8).

const FB = deptId(1);
const JUGEND = deptId(2);
const SCOPED = { admin: false, rights: [], scoped: { 'core.members.read': [FB, JUGEND] } };
const FRITZ = apiMember('Fritz', 'Fuß', { email: 'fritz@example.org', departments: [FB] });
const JULE = apiMember('Jule', 'Jung', { departments: [JUGEND] });

/** What a request needs club-wide; the core would answer 403 to the scope. */
function clubWideOnly(method: string, url: string): boolean {
  const u = new URL(url, 'http://localhost');
  const status = u.searchParams.get('status');
  return (
    method !== 'GET' ||
    status === 'all' ||
    status === 'left' ||
    u.searchParams.has('group') ||
    /^\/api\/v1\/(groups|accounts|roles|data-export|erasures|inbox|clubexport|export|club\/)/.test(u.pathname) ||
    u.pathname.endsWith('/erase-preview') ||
    u.pathname.startsWith('/api/v1/members/fields/wizard')
  );
}

const TOP = ['Fußball', 'Handball', 'Tennis', 'Turnen', 'Volleyball'];

/** Opens path as a department leader; tops gives the scope that many top departments of TOP instead of Fußball. */
async function open(path: string, tops?: number) {
  const refused: string[] = [];
  const many = tops === undefined ? undefined : TOP.slice(0, tops).map((name, i) => dept(i + 10, name));
  const { mock } = stubMembersApi({
    members: [FRITZ, JULE],
    rights: many ? { ...SCOPED, scoped: { 'core.members.read': many.map((d) => d.id) } } : SCOPED,
    override: (method, url) => {
      if (url.startsWith('/api/v1/') && clubWideOnly(method, url)) {
        refused.push(`${method} ${url}`);
        return jsonResponse({ error: 'forbidden', rights: ['core.members.read'] }, 403);
      }
      const u = new URL(url, 'http://localhost');
      if (u.pathname === '/api/v1/departments') {
        return jsonResponse({ departments: many ?? [dept(1, 'Fußball', null, [], 1), dept(2, 'Jugend', 1)] });
      }
      if (u.pathname === `/api/v1/members/${FRITZ.id}/departments`) {
        return jsonResponse({
          memberships: [{ id: 'ms-1', department_id: FB, fee_type_id: null, started_on: '2024-01-01', ended_on: null, status: 'current' }],
        });
      }
      return undefined;
    },
  });
  const app = await renderMembersApp({ path });
  await flush();
  return { app, mock, refused };
}

const main = (c: HTMLElement) => c.querySelector('main')!;
const navLabels = (c: HTMLElement) => [...c.querySelectorAll('nav > ul > li')].map((li) => li.textContent);

describe('the members of a department leader', () => {
  it('counts the scope only where asked for', () => {
    const grants = { admin: false, rights: new Set<string>(), scoped: new Map([[RIGHT_MEMBERS_READ, [FB]]]) };
    const state: GrantsState = { state: 'ready', grants };
    expect(hasRightSomewhere(grants, RIGHT_MEMBERS_READ)).toBe(true);
    expect(hasRight(grants, RIGHT_MEMBERS_READ)).toBe(false);
    // Delivery to the inbox, the departments page and the export ask grantsHave/hasAnyRight: no right.
    expect(grantsHave(state, RIGHT_MEMBERS_READ)).toBe(false);
    expect(hasAnyRight(grants, [RIGHT_MEMBERS_READ])).toBe(false);
    expect(mayAdminister(grants)).toBe(true);
    expect(mayAdminister({ admin: false, rights: new Set() })).toBe(false);
  });

  it('shows the destination "Personen" and opens the administration', async () => {
    const { app, refused } = await open('/verwaltung');
    expect(navLabels(app.container)).toEqual(['Übersicht', 'Personen']);
    expect(main(app.container).textContent).toContain('Personen');
    expect(main(app.container).querySelector('[data-forbidden]')).toBeNull();
    expect(refused).toEqual([]);
  });

  it('lists the members of the scope with a hint, without status and group filter or buttons to edit', async () => {
    const { app, mock, refused } = await open('/verwaltung/personen');
    const page = main(app.container);
    expect(page.querySelector('[data-members-scope]')?.textContent).toContain('Du siehst die Mitglieder von: Fußball');
    expect(rowNames(app.container)).toEqual(['Fuß, Fritz', 'Jung, Jule']);
    expect(page.querySelector('[role="radiogroup"]')).toBeNull();
    expect(page.querySelector('select[name="group"]')).toBeNull();
    expect(page.querySelector('a[href="/verwaltung/personen/neu"]')).toBeNull();
    const options = [...page.querySelectorAll<HTMLOptionElement>('select[name="department"] option')].map((o) => o.textContent);
    expect(options).toEqual(['Alle Abteilungen', 'Fußball', 'Fußball / Jugend']);
    expect(requests(mock)).toContain('GET /api/v1/members?status=active&include=departments&limit=500&offset=0');
    // Neither access nor functions: a department leader may read neither.
    expect(page.querySelector('[data-person-access], [data-person-function], [data-people-tabs]')).toBeNull();
    expect(page.querySelector('[data-person-departments]')?.textContent).toContain('Fußball');
    expect(refused).toEqual([]);
  });

  it.each([
    { tops: 4, hint: 'Fußball, Handball, Tennis und Turnen –' },
    { tops: 5, hint: 'Fußball, Handball, Tennis und 2 weitere –' },
  ])('shortens the hint for $tops departments', async ({ tops, hint }) => {
    const { app, refused } = await open('/verwaltung/personen', tops);
    expect(main(app.container).querySelector('[data-members-scope]')?.textContent).toContain(`Du siehst die Mitglieder von: ${hint}`);
    expect(refused).toEqual([]);
  });

  it('filters by a department of the scope without asking for former members', async () => {
    const { app, mock, refused } = await open(`/verwaltung/personen?abteilung=${JUGEND}`);
    expect(rowNames(app.container)).toEqual(['Jung, Jule']);
    // In the browser, over the departments of the list: no request of its own.
    expect(requests(mock).filter((r) => r.includes('/api/v1/members?'))).toEqual(['GET /api/v1/members?status=active&include=departments&limit=500&offset=0']);
    expect(refused).toEqual([]);
  });

  it('ignores a status filter in the address', async () => {
    const { app, refused } = await open('/verwaltung/personen?status=left');
    expect(rowNames(app.container)).toEqual(['Fuß, Fritz', 'Jung, Jule']);
    expect(refused).toEqual([]);
  });

  it('shows a member read only and loads no section that needs rights club-wide', async () => {
    const { app, refused } = await open(`/verwaltung/personen/${FRITZ.id}`);
    const page = main(app.container);
    const details = page.querySelector('[data-member-read-only]')!;
    expect(details.textContent).toContain('Fritz');
    expect(details.textContent).toContain('Fuß');
    expect(page.querySelector('form')).toBeNull();
    expect(page.querySelector('input')).toBeNull();
    expect(page.querySelector('[data-departments-section]')?.textContent).toContain('Fußball');
    expect([...page.querySelectorAll('button')].map((b) => b.textContent)).toEqual([]);
    expect(page.textContent).not.toContain('Austritt eintragen');
    expect(refused).toEqual([]);
  });

  it.each(['/verwaltung/abteilungen', '/verwaltung/export', '/verwaltung/personen/neu'])('keeps %s closed', async (path) => {
    const { app } = await open(path);
    expectForbidden(app.container);
  });
});
