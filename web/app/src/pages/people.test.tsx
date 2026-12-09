import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { click, expectForbidden, flush, jsonResponse, rightsOnly, SIGNED_IN, SIGNED_OUT } from '@/test/render';
import { apiMember, byText, type, memberRequests, renderMembersApp, requests, rowNames, stubMembersApi, type ApiMember } from '@/test/members';
import { dept, deptId } from '@/test/departments';
import { ADMIN, KASSE, LEITUNG, LESER } from '@/test/roles';

// The list of people (spec personen-liste): members with department,
// functions and access, one request per kind of data.

function radio(root: Element, value: string) {
  return root.querySelector<HTMLInputElement>(`[role="radiogroup"] input[value="${value}"]`);
}

function countText(root: Element) {
  return root.querySelector('main [data-people-count]')?.textContent;
}

const FB = deptId(1);
const JUGEND = deptId(2);
const TENNIS = deptId(3);
const DEPARTMENTS = [dept(1, 'Fußball'), dept(2, 'Jugend', 1), dept(3, 'Tennis')];
const GROUP = '00000000-0000-4000-8000-0000000000b1';
const GROUPS = [{ id: GROUP, key: 'trainer', name: 'Trainer', kind: 'manual', rule: null, count: 1 }];

const account = (id: string, memberId: string | null, more: Record<string, unknown> = {}) => ({
  id,
  display_name: id,
  created_at: '2026-10-01T08:00:00Z',
  member_id: memberId,
  status: 'active',
  disabled_at: null,
  disabled_reason: null,
  locked_roles: [],
  ...more,
});

// Anna: account, Kassenwart directly, Leser through the group, Abteilungsleitung for Jugend.
// Bert: invited. Carla: locked. Dora: no access.
const ANNA = apiMember('Anna', 'Müller', { departments: [FB, JUGEND] });
const BERT = apiMember('Bert', 'Becker', { departments: [TENNIS] });
const CARLA = apiMember('Carla', 'Clausen', { departments: [JUGEND] });
const DORA = apiMember('Dora', 'Dietz');
const ACCOUNTS = [
  account('acc-1', null),
  account('acc-anna', ANNA.id),
  account('acc-carla', CARLA.id, { status: 'disabled', disabled_at: '2026-10-20T08:00:00Z', disabled_reason: 'admin' }),
  account('acc-gast', null, { kind: 'guest', host_count: 1 }),
];
const INVITES = [{ id: 'inv-1', member_id: BERT.id, created_at: '2026-10-21T08:00:00Z', expires_at: '2026-10-28T08:00:00Z' }];
const HOLDERS = {
  roles: [ADMIN, KASSE, LESER, LEITUNG],
  holders: [
    { principal: 'acc-1', role: 'admin', origins: ['direct'] },
    { principal: 'acc-anna', role: 'kassenwart', origins: ['direct'] },
    { principal: 'acc-anna', role: 'leser', origins: [`group:${GROUP}`] },
  ],
  scoped: [{ principal: 'acc-anna', role: 'leitung', department: JUGEND }],
};

function stubPeople({
  members = [ANNA, BERT, CARLA, DORA],
  rights,
  groupMembers = [ANNA.id],
  override,
}: {
  members?: ApiMember[];
  rights?: unknown;
  groupMembers?: string[];
  override?: (method: string, url: string) => Response | Promise<Response> | undefined;
} = {}) {
  return stubMembersApi({
    members,
    rights,
    override: (method, url) => {
      const special = override?.(method, url);
      if (special) return special;
      if (method !== 'GET') return undefined;
      const u = new URL(url, 'http://localhost');
      if (u.pathname === '/api/v1/members' && u.searchParams.get('group') === GROUP) {
        return jsonResponse({ members: members.filter((m) => groupMembers.includes(m.id)).map(({ departments: _, ...m }) => m) });
      }
      if (url === '/api/v1/accounts') return jsonResponse({ accounts: ACCOUNTS });
      if (url === '/api/v1/accounts/invites') return jsonResponse({ invites: INVITES });
      if (url === '/api/v1/roles?holders=1') return jsonResponse(HOLDERS);
      if (url === '/api/v1/departments') return jsonResponse({ departments: DEPARTMENTS });
      if (url === '/api/v1/groups') return jsonResponse({ groups: GROUPS });
      return undefined;
    },
  });
}

const row = (root: Element, name: string) => byText<HTMLElement>(root, 'main li[data-person]', name);
const functions = (el: Element) => [...el.querySelectorAll('[data-person-function]')].map((e) => e.textContent);
const accessChip = (el: Element) => el.querySelector('[data-person-access]')?.textContent;

/** The requests the list makes to load, without those of the shell and the optional fields. */
function loadRequests(mock: ReturnType<typeof stubMembersApi>['mock']): string[] {
  return requests(mock).filter(
    (r) =>
      /\/api\/v1\/(members|departments|groups|accounts|roles)/.test(r) &&
      !r.includes('/api/v1/members/fields') &&
      !r.includes('/api/v1/members/next-number'),
  );
}

describe('the list of people', () => {
  it('shows name, department, functions and access per person (AC 3)', async () => {
    stubPeople();
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(rowNames(app.container)).toEqual(['Becker, Bert', 'Clausen, Carla', 'Dietz, Dora', 'Müller, Anna']);
    const anna = row(app.container, 'Müller, Anna');
    expect(anna.querySelector('[data-person-departments]')?.textContent).toContain('Fußball, Jugend');
    expect(functions(anna)).toEqual(['Kassenwart', 'Leser', 'Abteilungsleitung · Jugend']);
    expect(accessChip(anna)).toBe('Zugang: Ja');
    expect(accessChip(row(app.container, 'Becker, Bert'))).toBe('Zugang: Eingeladen');
    expect(accessChip(row(app.container, 'Clausen, Carla'))).toBe('Zugang: Gesperrt');
    expect(row(app.container, 'Clausen, Carla').querySelector('[data-person-access]')?.className).toContain('bg-error-container');
    expect(accessChip(row(app.container, 'Dietz, Dora'))).toBe('Kein Zugang');
    expect(functions(row(app.container, 'Dietz, Dora'))).toEqual([]);
    // Accounts without a person are on "Other accounts", not here.
    expect(app.text()).not.toContain('acc-gast');
    expect(countText(app.container)).toBe('4 Personen');
  });

  it('names the administration "Administration"', async () => {
    const admin = apiMember('Erika', 'Ernst');
    stubPeople({
      members: [admin],
      override: (_, url) =>
        url === '/api/v1/accounts' ? jsonResponse({ accounts: [account('acc-1', admin.id)] }) : undefined,
    });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(functions(row(app.container, 'Ernst, Erika'))).toEqual(['Administration']);
  });

  it('loads with at most seven requests, however many people there are (AC 4)', async () => {
    const many = Array.from({ length: 120 }, (_, i) => apiMember('Vorname', `Name ${i + 1}`));
    const { mock } = stubPeople({ members: many });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(countText(app.container)).toBe('50 von 120');
    const loads = loadRequests(mock);
    expect(loads.length).toBeLessThanOrEqual(7);
    expect(loads.sort()).toEqual(
      [
        'GET /api/v1/accounts',
        'GET /api/v1/accounts/invites',
        'GET /api/v1/departments',
        'GET /api/v1/groups',
        'GET /api/v1/members?status=all&include=departments&limit=500&offset=0',
        'GET /api/v1/roles?holders=1',
      ].sort(),
    );
  });

  it('without core.accounts.read: no access chips, no access filter, no request for accounts (AC 5)', async () => {
    const { mock } = stubPeople({ rights: rightsOnly('core.members.read', 'core.roles.read', 'core.groups.read') });
    const app = await renderMembersApp({ path: '/verwaltung/personen?zugang=gesperrt&funktion=kassenwart' });
    await flush();
    expect(rowNames(app.container)).toHaveLength(4);
    expect(app.container.querySelector('[data-person-access]')).toBeNull();
    expect(app.container.querySelector('[data-person-function]')).toBeNull();
    expect(app.container.querySelector('select[name="access"]')).toBeNull();
    expect(app.container.querySelector('select[name="role"]')).toBeNull();
    expect(requests(mock).some((r) => r.includes('/api/v1/accounts'))).toBe(false);
    expect(requests(mock).some((r) => r.includes('/api/v1/roles'))).toBe(false);
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('without core.roles.read: access chips, but no function chips and no request ?holders=1 (AC 5)', async () => {
    const { mock } = stubPeople({ rights: rightsOnly('core.members.read', 'core.accounts.read') });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(accessChip(row(app.container, 'Müller, Anna'))).toBe('Zugang: Ja');
    expect(app.container.querySelector('[data-person-function]')).toBeNull();
    expect(app.container.querySelector('select[name="role"]')).toBeNull();
    expect(app.container.querySelector('select[name="group"]')).toBeNull();
    expect(requests(mock).some((r) => r.includes('holders=1'))).toBe(false);
    expect(requests(mock).some((r) => r.includes('/api/v1/groups'))).toBe(false);
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('stays without errors when the optional parts fail', async () => {
    stubPeople({ override: (_, url) => (/^\/api\/v1\/(accounts|roles|groups|departments)/.test(url) ? jsonResponse({ error: 'internal' }, 500) : undefined) });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(rowNames(app.container)).toHaveLength(4);
    expect(app.container.querySelector('[data-person-access], [data-person-function]')).toBeNull();
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('finds people by name without case and accents, never in the URL (AC 7)', async () => {
    const { mock } = stubPeople();
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const before = requests(mock).length;
    const search = app.container.querySelector<HTMLInputElement>('input[name="search"]');
    for (const text of ['muller', 'MÜLLER', 'anna m']) {
      await type(search, text);
      expect(rowNames(app.container)).toEqual(['Müller, Anna']);
    }
    await type(search, 'xyz');
    expect(rowNames(app.container)).toEqual([]);
    expect(app.text()).toContain('Keine Person passt zu Suche und Filter.');
    await click(byText(app.container, 'button', 'Filter zurücksetzen'));
    expect(rowNames(app.container)).toHaveLength(4);
    expect(search?.value).toBe('');
    for (const l of app.locations) expect(`${l.pathname}${l.search}${l.hash}`).not.toMatch(/mul|anna|xyz/i);
    expect(requests(mock).slice(before).filter((r) => r.includes('/api/v1/members'))).toEqual([]);
  });

  it('combines department (with sub-departments), group, function and access, and keeps them in the URL (AC 8)', async () => {
    stubPeople();
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const select = (name: string) => app.container.querySelector<HTMLSelectElement>(`select[name="${name}"]`)!;
    const choose = async (name: string, value: string) => {
      const s = select(name);
      await act(async () => {
        s.value = value;
        s.dispatchEvent(new Event('change', { bubbles: true }));
      });
      await flush();
    };

    await choose('department', FB);
    // Fußball with Jugend: Anna and Carla.
    expect(rowNames(app.container)).toEqual(['Clausen, Carla', 'Müller, Anna']);
    expect(app.current().search).toBe(`?abteilung=${FB}`);
    await click(app.container.querySelector('input[type="checkbox"]'));
    expect(rowNames(app.container)).toEqual(['Müller, Anna']);
    expect(app.current().search).toBe(`?abteilung=${FB}&unter=0`);
    await click(app.container.querySelector('input[type="checkbox"]'));

    await choose('access', 'locked');
    expect(rowNames(app.container)).toEqual(['Clausen, Carla']);
    expect(app.current().search).toBe(`?abteilung=${FB}&zugang=gesperrt`);

    await choose('access', '');
    await choose('role', 'leitung');
    expect(rowNames(app.container)).toEqual(['Müller, Anna']);
    await choose('group', GROUP);
    await flush();
    expect(rowNames(app.container)).toEqual(['Müller, Anna']);
    expect(app.current().search).toBe(`?abteilung=${FB}&funktion=leitung&gruppe=${GROUP}`);
  });

  it('opens with the filters from the URL, as a link of a department or group page does (AC 8)', async () => {
    stubPeople();
    const app = await renderMembersApp({ path: `/verwaltung/personen?abteilung=${JUGEND}&zugang=gesperrt` });
    await flush();
    expect(rowNames(app.container)).toEqual(['Clausen, Carla']);
    expect(app.container.querySelector<HTMLSelectElement>('select[name="access"]')?.value).toBe('locked');

    const byGroup = await renderMembersApp({ path: `/verwaltung/personen?gruppe=${GROUP}` });
    await flush();
    await flush();
    expect(rowNames(byGroup.container)).toEqual(['Müller, Anna']);
  });

  it('hides the filters behind "Filter" on a phone, the search stays', async () => {
    stubPeople();
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const toggle = app.container.querySelector<HTMLButtonElement>('[data-filter-toggle]')!;
    const filters = app.container.querySelector<HTMLElement>('[data-filters]')!;
    expect(toggle.textContent).toBe('Filter');
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(toggle.getAttribute('aria-controls')).toBe(filters.id);
    expect(filters.className).toMatch(/(?:^|\s)hidden(?:\s|$)/);
    expect(filters.className).toContain('medium:flex');
    await click(toggle);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(filters.className).not.toMatch(/(?:^|\s)hidden(?:\s|$)/);
    expect(toggle.className).toContain('medium:hidden');
  });

  it('starts with the filters open on a phone when a link set one', async () => {
    stubPeople();
    const app = await renderMembersApp({ path: '/verwaltung/personen?zugang=ja' });
    await flush();
    const toggle = app.container.querySelector<HTMLButtonElement>('[data-filter-toggle]')!;
    expect(toggle.textContent).toBe('Filter (1)');
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(app.container.querySelector<HTMLElement>('[data-filters]')!.className).not.toMatch(/(?:^|\s)hidden(?:\s|$)/);
  });

  it('shows the administration of former members too, as the notice on the start page links it', async () => {
    const left = apiMember('Lea', 'Alt', { left_on: '2025-06-30' });
    stubPeople({
      members: [left, DORA],
      override: (_, url) => (url === '/api/v1/accounts' ? jsonResponse({ accounts: [account('acc-1', left.id)] }) : undefined),
    });
    const app = await renderMembersApp({ path: '/verwaltung/personen?funktion=admin&status=all' });
    await flush();
    expect(rowNames(app.container)).toEqual(['Alt, Lea']);
    expect(functions(row(app.container, 'Alt, Lea'))).toEqual(['Administration']);
  });

  it('marks the chosen status with a check mark on a phone too, not only by colour', async () => {
    stubPeople();
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const svg = radio(app.container, 'active')!.closest('label')!.querySelector('svg')!;
    expect(svg.getAttribute('class')).not.toMatch(/(?:^|\s)hidden(?:\s|$)/);
    expect(radio(app.container, 'all')!.closest('label')!.querySelector('svg')).toBeNull();
  });

  it('switches the status filter without a new request and keeps it in the URL', async () => {
    const { mock } = stubPeople({
      members: [
        apiMember('Anna', 'Aktiv'),
        apiMember('Bert', 'Aktiv'),
        apiMember('Carl', 'Weg', { left_on: '2025-06-30' }),
        apiMember('Dora', 'Bald', { left_on: '2027-01-31' }),
      ],
    });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const before = memberRequests(mock).length;
    expect(before).toBe(1);
    expect(radio(app.container, 'active')?.checked).toBe(true);
    expect(countText(app.container)).toBe('3 Personen');
    expect(app.text()).toContain(`Austritt zum 31.01.2027`);

    await click(radio(app.container, 'left'));
    expect(app.current().search).toBe('?status=left');
    expect(rowNames(app.container)).toEqual(['Weg, Carl']);
    expect(countText(app.container)).toBe('1 Person');
    expect(app.text()).toContain('Ausgetreten am 30.06.2025');

    await click(radio(app.container, 'all'));
    expect(countText(app.container)).toBe('4 Personen');
    await click(radio(app.container, 'active'));
    expect(app.current().search).toBe('');
    expect(memberRequests(mock)).toHaveLength(before);
  });

  it('shows 50 rows, then 50 more, and moves the focus to the first new row', async () => {
    const members = Array.from({ length: 120 }, (_, i) => apiMember('Vorname', `Name ${i + 1}`));
    members.push(apiMember('Alt', 'Ausgetreten', { left_on: '2024-01-01' }));
    stubPeople({ members });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const rows = () => app.container.querySelectorAll('main ul > li[data-person] > a');
    expect(rows()).toHaveLength(50);
    expect(countText(app.container)).toBe('50 von 120');
    await click(byText(app.container, 'button', 'Weitere anzeigen'));
    expect(rows()).toHaveLength(100);
    expect(document.activeElement).toBe(rows()[50]);
    expect(rows()[50]?.textContent).toContain('Name 51, Vorname');
    await click(byText(app.container, 'button', 'Weitere anzeigen'));
    expect(rows()).toHaveLength(120);
    expect(countText(app.container)).toBe('120 Personen');
    expect(() => byText(app.container, 'button', 'Weitere anzeigen')).toThrow();
  });

  it('opens the person page from a row, with only id and filter in URL and state (AC 9)', async () => {
    stubPeople();
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const link = row(app.container, 'Müller, Anna').querySelector<HTMLAnchorElement>('a')!;
    expect(link.getAttribute('href')).toBe(`/verwaltung/personen/${ANNA.id}`);
    await click(link);
    await flush();
    expect(app.current()).toMatchObject({ pathname: `/verwaltung/personen/${ANNA.id}`, state: { status: 'active' } });
    expect(app.container.querySelector('h1')?.textContent).toBe('Anna Müller');
    expect(app.container.querySelector('nav [aria-current="page"]')?.textContent).toContain('Personen');
  });

  it('offers "Person einrichten" only with core.members.write (AC 9)', async () => {
    stubPeople();
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(byText(app.container, 'main a', 'Person einrichten').getAttribute('href')).toBe('/verwaltung/personen/neu');

    stubPeople({ rights: rightsOnly('core.members.read') });
    const reader = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(() => byText(reader.container, 'main a', 'Person einrichten')).toThrow();
  });

  it('shows the tabs "Personen" and "Weitere Zugänge" and the help', async () => {
    stubPeople();
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const tabs = [...app.container.querySelectorAll<HTMLAnchorElement>('[data-people-tabs] a')];
    expect(tabs.map((a) => [a.textContent, a.getAttribute('href'), a.getAttribute('aria-current')])).toEqual([
      ['Personen', '/verwaltung/personen', 'page'],
      ['Weitere Zugänge', '/verwaltung/konten', null],
    ]);
    expect(byText(app.container, 'main a', 'Mehr zur Liste der Personen').getAttribute('href')).toBe('/hilfe/personen');
  });
});

describe('list states', () => {
  it('loading: role="status", and the live region of the count is there already, empty', async () => {
    stubMembersApi({ override: (_, url) => (url.startsWith('/api/v1/members') ? new Promise<Response>(() => {}) : undefined) });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(byText(app.container, '[role="status"]', 'Personen werden geladen').tagName).toBe('P');
    const count = app.container.querySelector('main [data-people-count]');
    expect(count?.getAttribute('role')).toBe('status');
    expect(count?.textContent).toBe('');
    expect(document.activeElement).toBe(app.container.querySelector('h1'));
    expect(document.title).toBe('Personen – VereinOS');
  });

  it('empty register: explains and offers the first person', async () => {
    stubMembersApi();
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(app.text()).toContain('Für eine Person brauchst du nur Vorname, Nachname und Eintrittsdatum');
    expect(byText(app.container, 'a', 'Erste Person einrichten').getAttribute('href')).toBe('/verwaltung/personen/neu');
    expect(app.container.querySelector('main li[data-person]')).toBeNull();
  });

  it('empty filter: says so and offers to reset', async () => {
    stubMembersApi({ members: [apiMember('Anna', 'Aktiv')] });
    const app = await renderMembersApp({ path: '/verwaltung/personen?status=left' });
    await flush();
    expect(countText(app.container)).toBe('0 Personen');
    expect(app.text()).toContain('Keine Person passt zu Suche und Filter.');
    await click(byText(app.container, 'button', 'Filter zurücksetzen'));
    expect(app.current().search).toBe('');
    expect(rowNames(app.container)).toEqual(['Aktiv, Anna']);
  });

  it('error: alert, and "try again" loads again', async () => {
    let fail = true;
    const { mock } = stubMembersApi({
      members: [apiMember('Anna', 'Aktiv')],
      override: (_, url) => (fail && url.startsWith('/api/v1/members?') ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('Die Liste der Personen konnte nicht geladen werden');
    fail = false;
    await click(byText(app.container, 'button', 'Erneut versuchen'));
    await flush();
    expect(rowNames(app.container)).toEqual(['Aktiv, Anna']);
    expect(memberRequests(mock)).toHaveLength(2);
  });

  it('403: no permission to see members', async () => {
    stubMembersApi({ override: (_, url) => (url.startsWith('/api/v1/members') ? jsonResponse({ error: 'forbidden' }, 403) : undefined) });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expectForbidden(app.container);
  });

  it('401: reads the session again and shows the sign-in page', async () => {
    let session: unknown = SIGNED_IN;
    const { mock } = stubMembersApi({
      override: (_, url) => {
        if (url === '/api/v1/auth/status') return jsonResponse(session);
        if (url.startsWith('/api/v1/members')) {
          session = SIGNED_OUT;
          return jsonResponse({ error: 'unauthenticated' }, 401);
        }
        return undefined;
      },
    });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    await flush();
    expect(requests(mock).filter((r) => r === 'GET /api/v1/auth/status')).toHaveLength(2);
    expect(app.current().pathname).toBe('/anmelden');
  });

  it('truncated: says the list is incomplete', async () => {
    stubMembersApi({
      override: (_, url) =>
        url.startsWith('/api/v1/members?') ? jsonResponse({ members: Array.from({ length: 500 }, (_, i) => apiMember('A', `N${i}`)) }) : undefined,
    });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(app.container.querySelector('[role="note"]')?.textContent).toBe('Liste unvollständig: Es werden nur die ersten 10.000 Personen angezeigt.');
  });
});

describe('list layout', () => {
  // 48px touch targets: min-h-12 (48px) or more, or the shared Button (min-h-12).
  const TALL = /(?:^|\s)(?:min-h-(?:1[2-9]|[2-9]\d)|size-1[2-9])(?:\s|$)/;

  it('rows, filter segments and buttons are at least 48px high', async () => {
    stubPeople({ members: Array.from({ length: 60 }, (_, i) => apiMember('A', `N${i}`)) });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const targets = [
      ...app.container.querySelectorAll('main li[data-person] > a, main [role="radiogroup"] label, main button, main [data-people-tabs] a, main header a'),
    ];
    // 50 rows, 3 filter segments, "Filter", "show more", two tabs, "Wer darf was?" and "Person einrichten"
    expect(targets).toHaveLength(59);
    for (const el of targets) expect(el.className, el.outerHTML.slice(0, 80)).toMatch(TALL);
  });

  it('nothing is wider than a 360px screen: no fixed widths, long names and chips wrap', async () => {
    stubPeople({ members: [apiMember('A', 'X'.repeat(100), { departments: [FB] })] });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const html = app.container.querySelector('main')!.innerHTML;
    expect(html).not.toMatch(/\b(?:min-)?w-(?:\[|\d{2,})/);
    expect(app.container.querySelector('main [data-person-name]')?.className).toContain('wrap-anywhere');
    expect(app.container.querySelector('main [data-person-second]')?.className).toContain('wrap-anywhere');
    expect(app.container.querySelector('[role="radiogroup"]')?.className).toMatch(/(?:^|\s)w-full(?:\s|$)/);
    // Side by side from 600px, below each other on a phone.
    expect(app.container.querySelector('main li[data-person] > a')?.className).toMatch(/(?:^|\s)flex-col(?:\s|$)/);
    expect(app.container.querySelector('main li[data-person] > a')?.className).toContain('medium:flex-row');
  });
});

describe('people pages in both languages', () => {
  for (const language of ['de', 'en'] as const) {
    it(`render in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const left = apiMember('Carl', 'Weg', { left_on: '2025-06-30' });
      stubPeople({ members: [ANNA, BERT, CARLA, DORA, apiMember('Dora', 'Bald', { left_on: '2027-01-31' }), left] });
      const list = await renderMembersApp({ path: '/verwaltung/personen?status=all', language, i18nOptions });
      await flush();
      await type(list.container.querySelector('input[name="search"]'), 'zzz');
      const edit = await renderMembersApp({ path: `/verwaltung/personen/${left.id}`, language, i18nOptions });
      await flush();
      const create = await renderMembersApp({ path: '/verwaltung/personen/neu', language, i18nOptions });
      await flush();
      await type(create.container.querySelector('input[name="joined_on"]'), '');
      await click(create.container.querySelector('button[type="submit"]'));

      expect(missing).toEqual([]);
      const en = language === 'en';
      expect(list.container.querySelector('nav [aria-current="page"]')?.textContent).toContain(en ? 'People' : 'Personen');
      expect(list.text()).toContain(en ? 'No person matches the search and filters.' : 'Keine Person passt zu Suche und Filter.');
      expect(edit.text()).toContain(en ? 'Kept until Dec 31, 2035 inclusive' : 'Gespeichert bis einschließlich 31.12.2035');
      expect(create.text()).toContain(en ? 'Please fill in this field.' : 'Bitte fülle dieses Feld aus.');
    });

    it(`names every access state and the filters in ${language}`, async () => {
      stubPeople();
      const app = await renderMembersApp({ path: '/verwaltung/personen', language });
      await flush();
      const en = language === 'en';
      const chips = [...app.container.querySelectorAll('[data-person-access]')].map((e) => e.textContent);
      expect(chips).toEqual(en ? ['Account: invited', 'Account: locked', 'No account', 'Account: yes'] : ['Zugang: Eingeladen', 'Zugang: Gesperrt', 'Kein Zugang', 'Zugang: Ja']);
    });
  }
});
