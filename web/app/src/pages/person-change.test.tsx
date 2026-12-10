import { afterEach, describe, expect, it, vi } from 'vitest';
import { CHANGE_DRAFT_KEY } from '@/lib/person-change';
import { reloadPage } from '@/lib/reload';
import { dept, deptId } from '@/test/departments';
import { PHONE, setDevice } from '@/test/media';
import { apiMember, byText, renderMembersApp, requests, stubMembersApi } from '@/test/members';
import { click, flush, jsonResponse, SIGNED_IN, unmountAll } from '@/test/render';
import { ADMIN, apiRole, KASSE, LEITUNG, LESER, rolesApi } from '@/test/roles';

// The assistant "Funktion und Zugang ändern" (pages/person-change.tsx).
// The confirmation is a stand-in that counts how often it asks.
const h = vi.hoisted(() => ({ confirm: vi.fn(async () => {}) }));
vi.mock('@/components/reauth-dialog', async (importOriginal) => {
  const real = await importOriginal<typeof import('@/components/reauth-dialog')>();
  return {
    ...real,
    useReauth: () => ({ withReauth: <T,>(action: () => Promise<T>) => action(), confirm: h.confirm, dialog: null }),
  };
});
vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn() }));

const ME = 'acc-1';
const FB = deptId(1);
const PRUEFER = apiRole('pruefer', 'Kassenprüfung', ['core.members.read']);
const klaus = apiMember('Klaus', 'Kasse');
const erika = apiMember('Erika', 'Ernst');
type ApiAccount = Record<string, unknown> & { id: string };
const account = (id: string, name: string, memberId: string | null, more: Record<string, unknown> = {}): ApiAccount => ({
  id,
  display_name: name,
  created_at: '2026-10-01T08:00:00Z',
  member_id: memberId,
  status: 'active',
  disabled_at: null,
  disabled_reason: null,
  locked_roles: [],
  ...more,
});
const GROUPS = [
  { id: 'g1', key: 'uebungsleiter', name: 'Übungsleiter', kind: 'manual', rule: null },
  { id: 'g2', key: 'helfer', name: 'Helfer', kind: 'manual', rule: null },
];
/** The roles each group brings. */
const GROUP_ROLES: Record<string, string[]> = { g1: ['leser'], g2: [] };

type Invite = { id: string; member_id: string; created_at: string; expires_at: string; roles: { role: string; department?: string }[] };

interface Options {
  accounts?: ApiAccount[];
  invites?: Invite[];
  /** Group id → member ids. */
  entries?: Record<string, string[]>;
  held?: Record<string, string[]>;
  scoped?: Record<string, { principal: string; department: string }[]>;
  fail?: (method: string, url: string) => Response | undefined;
}

/** Klaus (acc-2) holds Kassenwart directly, Abteilungsleitung for Fußball, and is in Übungsleiter, which brings Leser. */
function stub({
  accounts = [account(ME, 'Erika', erika.id), account('acc-2', 'Klaus', klaus.id), account('acc-3', 'Sabine', null)],
  invites: initialInvites = [],
  entries: initialEntries = { g1: [klaus.id] },
  held = { admin: [ME, 'acc-3'], kassenwart: ['acc-2'] },
  scoped = { leitung: [{ principal: 'acc-2', department: FB }] },
  fail,
}: Options = {}) {
  const api = rolesApi({ roles: [ADMIN, KASSE, PRUEFER, LESER, LEITUNG], held, scoped, viaGroups: {} });
  const entries = structuredClone(initialEntries);
  let invites = structuredClone(initialInvites);
  const { mock } = stubMembersApi({
    members: [klaus, erika],
    status: { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } },
    override: (method, url, init) => {
      const failed = fail?.(method, url);
      if (failed) return failed;
      const u = new URL(url, 'http://localhost');
      const path = u.pathname;
      if (path === '/api/v1/accounts' && method === 'GET') return jsonResponse({ accounts });
      if (path === '/api/v1/accounts/invites' && method === 'GET') return jsonResponse({ invites });
      if (path === '/api/v1/accounts/invites/mail') return jsonResponse({ available: false, reason: 'not_configured', address_from_scope: false });
      if (path === '/api/v1/accounts/invites' && method === 'POST') {
        const b = JSON.parse(String(init?.body)) as { member_id: string; roles?: Invite['roles'] };
        const invite: Invite = { id: `inv-${invites.length + 2}`, member_id: b.member_id, created_at: '2026-12-09T10:00:00Z', expires_at: '2026-12-16T10:00:00Z', roles: b.roles ?? [] };
        // The core replaces an open invitation of the member.
        invites = [...invites.filter((i) => i.member_id !== b.member_id), invite];
        return jsonResponse({ ...invite, link: 'https://verein.example.org/einladung#neu', qr: { size: 21, modules: '0'.repeat(441) } }, 201);
      }
      if (path === '/api/v1/departments') return jsonResponse({ departments: [dept(1, 'Fußball'), dept(2, 'Tennis')] });
      const md = /^\/api\/v1\/members\/([^/]+)\/departments$/.exec(path);
      if (md) {
        const memberships = md[1] === klaus.id ? [{ id: 'ms-1', department_id: FB, fee_type_id: null, started_on: '2020-03-01', ended_on: null, status: 'current' }] : [];
        return jsonResponse({ memberships });
      }
      const count = (g: (typeof GROUPS)[number]) => (entries[g.id] ?? []).length;
      if (path === '/api/v1/groups' && method === 'GET') return jsonResponse({ groups: GROUPS.map((g) => ({ ...g, count: count(g) })) });
      const gm = /^\/api\/v1\/groups\/([^/]+)(\/members)?(?:\/([^/]+))?$/.exec(path);
      if (gm) {
        const g = GROUPS.find((x) => x.id === gm[1])!;
        if (!gm[2]) return jsonResponse({ ...g, count: count(g), role_ids: GROUP_ROLES[g.id] });
        const list = (entries[g.id] ??= []);
        if (method === 'POST') list.push(String((JSON.parse(String(init?.body)) as { member_id: string }).member_id));
        if (method === 'DELETE') entries[g.id] = list.filter((x) => x !== gm[3]);
        return new Response(null, { status: 204 });
      }
      const mg = /^\/api\/v1\/members\/([^/]+)\/groups$/.exec(path);
      if (mg) return jsonResponse({ on: '2026-12-09', groups: GROUPS.filter((g) => (entries[g.id] ?? []).includes(mg[1]!)).map(({ id, key, name, kind }) => ({ id, key, name, kind })) });
      return api.handle(method, url, init);
    },
  });
  return { mock, api, entries };
}

async function open(options: Options = {}, member = klaus) {
  h.confirm.mockClear();
  const s = stub(options);
  const app = await renderMembersApp({ path: `/verwaltung/personen/${member.id}/aendern` });
  for (let i = 0; i < 4; i++) await flush();
  return { ...s, app };
}

afterEach(() => {
  window.sessionStorage.clear();
  vi.mocked(reloadPage).mockClear();
});

type App = Awaited<ReturnType<typeof open>>['app'];
const main = (app: App) => app.container.querySelector('main')!;
const heading = (app: App) => main(app).querySelector('h1')?.textContent;
const progress = (app: App) => main(app).querySelector('[data-wizard-progress]')?.textContent;
const input = (app: App, selector: string) => main(app).querySelector<HTMLInputElement>(selector)!;
const nextButton = (app: App) => main(app).querySelector<HTMLButtonElement>('button[data-wizard-next]')!;
const writes = (mock: ReturnType<typeof stub>['mock']) => requests(mock).filter((r) => !r.startsWith('GET'));

async function next(app: App) {
  await click(nextButton(app));
  await flush();
}

/** To step 5, with change applied in step 3. */
async function toCheck(app: App, change?: () => Promise<void>) {
  await next(app);
  await change?.();
  await next(app);
  await next(app);
}

function column(app: App, row: string, n: 0 | 1) {
  const items = main(app).querySelectorAll(`[data-compare-row="${row}"] .grid > div`)[n]!.querySelectorAll('li');
  return [...items].map((li) => li.textContent);
}

describe('opening', () => {
  it('starts at step 2 with today\'s groups, then step 3 with direct, scoped and group roles', async () => {
    const { app, mock } = await open();
    expect(progress(app)).toBe('Schritt 2 von 5');
    expect(heading(app)).toBe('Wohin?');
    expect(main(app).querySelector('[data-step-who-done]')?.textContent).toBe('Schritt 1 erledigt: Klaus Kasse');
    expect([...main(app).querySelectorAll('button')].some((b) => b.textContent === 'Zurück')).toBe(false);
    expect(main(app).querySelector('a[href="/hilfe/person-einrichten#aendern"]')).not.toBeNull();
    // The department only to read, with the way to change it.
    const departments = main(app).querySelector('[data-change-departments]')!;
    expect(departments.textContent).toContain('Fußball');
    expect(byText(departments, 'a', 'Abteilung ändern').getAttribute('href')).toBe(`/verwaltung/personen/${klaus.id}`);
    expect(input(app, '[data-group-card="g1"] input').checked).toBe(true);
    expect(input(app, '[data-group-card="g2"] input').checked).toBe(false);
    expect(byText(main(app), '[data-group-card="g1"]', 'Bringt mit: Leser')).toBeTruthy();

    await next(app);
    expect(heading(app)).toBe('Welche Funktion?');
    expect(input(app, '[data-role-card="kassenwart"] input').checked).toBe(true);
    expect(input(app, '[data-role-card="leitung"] input').checked).toBe(true);
    expect(main(app).querySelector<HTMLSelectElement>('select[name="department-leitung"]')?.value).toBe(FB);
    // Through a group: checked, not to be unchecked, and says so.
    const leser = input(app, '[data-role-card="leser"] input');
    expect(leser.checked).toBe(true);
    expect(leser.disabled).toBe(true);
    const viaText = 'über Gruppe Übungsleiter. Abwählen kannst du sie nur über die Gruppe in Schritt 2.';
    expect(main(app).querySelector('[data-role-card="leser"] [data-role-via]')?.textContent).toBe(viaText);
    expect(document.getElementById(leser.getAttribute('aria-describedby')!)?.textContent).toBe(viaText);
    expect(input(app, '[data-role-card="pruefer"] input').checked).toBe(false);
    expect(writes(mock)).toEqual([]);
  });

  it('leaves the group role free once the group is left in step 2', async () => {
    const { app } = await open();
    await click(input(app, '[data-group-card="g1"] input'));
    await next(app);
    expect(input(app, '[data-role-card="leser"] input').checked).toBe(false);
    expect(main(app).querySelector('[data-role-card="leser"] [data-role-via]')).toBeNull();
  });
});

describe('step 3 when roles fail to load', () => {
  it('says that roles may be missing and loads again on "Erneut versuchen", keeping the choice of step 2', async () => {
    let failures = 1;
    const { app } = await open({
      fail: (method, url) => (method === 'GET' && url === '/api/v1/roles' && failures-- > 0 ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    await click(input(app, '[data-group-card="g2"] input'));
    await next(app);
    expect(heading(app)).toBe('Welche Funktion?');
    const note = main(app).querySelector('[data-roles-load-failed]')!;
    expect(note.textContent).toContain('Die Funktionen ließen sich gerade nicht laden. Deshalb fehlen hier vielleicht welche.');
    expect(main(app).querySelector('[data-role-card="pruefer"]')).toBeNull();

    await click(byText(note as HTMLElement, 'button', 'Erneut versuchen'));
    for (let i = 0; i < 4; i++) await flush();
    expect(heading(app)).toBe('Welche Funktion?');
    expect(main(app).querySelector('[data-roles-load-failed]')).toBeNull();
    expect(main(app).querySelector('[data-role-card="pruefer"]')).not.toBeNull();
    await click(byText(main(app), 'button', 'Zurück'));
    await flush();
    expect(input(app, '[data-group-card="g2"] input').checked).toBe(true);
  });
});

describe('on a phone', () => {
  it('"Trotzdem in der Desktop-Ansicht öffnen" in step 3 asks and stays on step 3, not "Weiter" of the form', async () => {
    setDevice(PHONE);
    const { app, mock } = await open();
    await next(app);
    expect(progress(app)).toBe('Schritt 3 von 5');
    const line = main(app).querySelector('[data-desktop-only-line]')!;
    const button = byText(line, 'button', 'Trotzdem in der Desktop-Ansicht öffnen');
    expect(button.getAttribute('type')).toBe('button');
    await click(button);
    await flush();
    expect(progress(app)).toBe('Schritt 3 von 5');
    expect(heading(app)).toBe('Welche Funktion?');
    const dialog = [...document.querySelectorAll('dialog')].find((d) => d.open);
    expect(dialog?.textContent).toContain('Trotzdem öffnen?');
    expect(writes(mock)).toEqual([]);
  });
});

describe('Vorher / Nachher', () => {
  it('keeps the button off without a change and writes nothing', async () => {
    const { app, mock } = await open();
    await toCheck(app);
    expect(heading(app)).toBe('Prüfen');
    expect(nextButton(app).textContent).toBe('Änderungen speichern');
    expect(nextButton(app).getAttribute('aria-disabled')).toBe('true');
    expect(document.getElementById(nextButton(app).getAttribute('aria-describedby')!)?.textContent).toContain('noch nichts geändert');
    await next(app);
    expect(writes(mock)).toEqual([]);
    expect(h.confirm).not.toHaveBeenCalled();
  });

  it('swaps Kassenwart for Kassenprüfung: before and after as text, one confirmation, only the difference', async () => {
    const { app, mock, api } = await open();
    await toCheck(app, async () => {
      await click(input(app, '[data-role-card="kassenwart"] input'));
      await click(input(app, '[data-role-card="pruefer"] input'));
    });
    expect(column(app, 'roles', 0)).toEqual(['Kassenwartentfällt', 'Abteilungsleitung (nur Fußball)', 'Leser (über Gruppe Übungsleiter)']);
    expect(column(app, 'roles', 1)).toEqual(['Abteilungsleitung (nur Fußball)', 'Kassenprüfungneu', 'Leser (über Gruppe Übungsleiter)']);
    // The marks are symbols too, never only colour.
    expect(main(app).querySelector('[data-mark="gone"] svg')).not.toBeNull();
    expect(main(app).querySelector('[data-mark="new"] svg')).not.toBeNull();
    expect(column(app, 'access', 0)).toEqual(['Zugang ja']);
    expect(column(app, 'access', 1)).toEqual(['Zugang ja']);
    expect(main(app).querySelector('[data-person-rights] h2')?.textContent).toBe('Klaus Kasse darf dann:');
    expect(nextButton(app).textContent).toBe('Mit Passkey bestätigen und speichern');
    // The columns are named lists.
    const lists = main(app).querySelectorAll('[data-compare-row="roles"] ul');
    expect([...lists].map((ul) => document.getElementById(ul.getAttribute('aria-labelledby')!)?.textContent)).toEqual(['Vorher', 'Nachher']);

    await next(app);
    expect(h.confirm).toHaveBeenCalledTimes(1);
    // Someone else's role: taken first, so a failure never leaves both.
    expect(writes(mock)).toEqual(['DELETE /api/v1/roles/kassenwart/principals/acc-2', 'PUT /api/v1/roles/pruefer/principals/acc-2']);
    expect(api.holders.get('pruefer')?.has('acc-2')).toBe(true);
    expect(heading(app)).toBe('Funktion und Zugang von Klaus Kasse sind geändert');
    expect(window.sessionStorage.getItem(CHANGE_DRAFT_KEY)).toBeNull();
  });

  it('on a partial failure shows done and failed, and a retry writes only what is missing', async () => {
    let failOnce = true;
    const { app, mock } = await open({
      fail: (method, url) => {
        if (method === 'PUT' && url.endsWith('/roles/pruefer/principals/acc-2') && failOnce) {
          failOnce = false;
          return jsonResponse({ error: 'internal' }, 500);
        }
        return undefined;
      },
    });
    await click(input(app, '[data-group-card="g2"] input'));
    await toCheck(app, async () => {
      await click(input(app, '[data-role-card="kassenwart"] input'));
      await click(input(app, '[data-role-card="pruefer"] input'));
    });
    expect(column(app, 'groups', 1)).toEqual(['Übungsleiter', 'Helferneu']);
    await next(app);
    const failure = main(app).querySelector('[data-wizard-failure]')!;
    expect(failure.querySelector('[data-task="groupAdd:g2"]')?.getAttribute('data-task-state')).toBe('done');
    expect(failure.querySelector('[data-task="assign:pruefer"]')?.getAttribute('data-task-state')).toBe('failed');
    expect(failure.querySelector('[data-task="unassign:kassenwart"]')?.getAttribute('data-task-state')).toBe('done');
    expect(document.activeElement).toBe(failure);

    await next(app);
    expect(h.confirm).toHaveBeenCalledTimes(1);
    expect(writes(mock)).toEqual([
      'POST /api/v1/groups/g2/members',
      'DELETE /api/v1/roles/kassenwart/principals/acc-2',
      'PUT /api/v1/roles/pruefer/principals/acc-2',
      'PUT /api/v1/roles/pruefer/principals/acc-2',
    ]);
    expect(heading(app)).toBe('Funktion und Zugang von Klaus Kasse sind geändert');
  });

  it('changes the department of a scoped role as one taken and one given', async () => {
    const { app, mock } = await open();
    await next(app);
    const select = main(app).querySelector<HTMLSelectElement>('select[name="department-leitung"]')!;
    select.value = deptId(2);
    select.dispatchEvent(new Event('change', { bubbles: true }));
    await flush();
    await next(app);
    await next(app);
    await next(app);
    expect(writes(mock)).toEqual([`DELETE /api/v1/roles/leitung/scoped/acc-2/${FB}`, `PUT /api/v1/roles/leitung/scoped/acc-2/${deptId(2)}`]);
  });
});

describe('a retry after someone else changed the person', () => {
  it('neither gives back a role taken meanwhile nor takes one given meanwhile', async () => {
    let s: Awaited<ReturnType<typeof open>> | null = null;
    let failOnce = true;
    s = await open({
      held: { admin: [ME, 'acc-3'], kassenwart: ['acc-2'], pruefer: ['acc-2'] },
      fail: (method, url) => {
        if (method === 'POST' && url.endsWith('/groups/g2/members') && failOnce) {
          failOnce = false;
          // Meanwhile someone takes Kassenprüfung and gives Leser.
          s!.api.holders.get('pruefer')!.delete('acc-2');
          s!.api.holders.get('leser')!.add('acc-2');
          return jsonResponse({ error: 'internal' }, 500);
        }
        return undefined;
      },
    });
    const { app, mock } = s;
    await click(input(app, '[data-group-card="g2"] input'));
    await toCheck(app, () => click(input(app, '[data-role-card="kassenwart"] input')));
    await next(app);
    expect(main(app).querySelector('[data-task="groupAdd:g2"]')?.getAttribute('data-task-state')).toBe('failed');

    await next(app);
    expect(h.confirm).toHaveBeenCalledTimes(1);
    expect(writes(mock)).toEqual(['POST /api/v1/groups/g2/members', 'POST /api/v1/groups/g2/members', 'DELETE /api/v1/roles/kassenwart/principals/acc-2']);
    expect(s.api.holders.get('pruefer')?.has('acc-2')).toBe(false);
    expect(s.api.holders.get('leser')?.has('acc-2')).toBe(true);
    expect(heading(app)).toBe('Funktion und Zugang von Klaus Kasse sind geändert');
  });

  it('goes back to Vorher / Nachher with a new confirmation when more would be written', async () => {
    const invite: Invite = { id: 'inv-1', member_id: klaus.id, created_at: '2026-12-08T10:00:00Z', expires_at: '2026-12-15T10:00:00Z', roles: [{ role: 'kassenwart' }] };
    const accounts = [account(ME, 'Erika', erika.id)];
    let failOnce = true;
    const { app, mock } = await open({
      accounts,
      invites: [invite],
      held: { admin: [ME], kassenwart: ['acc-2'] },
      fail: (method, url) => {
        if (method === 'POST' && url.endsWith('/accounts/invites') && failOnce) {
          failOnce = false;
          // Meanwhile Klaus redeems the old invitation: now roles of an account would change.
          accounts.push(account('acc-2', 'Klaus', klaus.id));
          return jsonResponse({ error: 'internal' }, 500);
        }
        return undefined;
      },
    });
    await next(app);
    await click(input(app, '[data-role-card="kassenwart"] input'));
    await click(input(app, '[data-role-card="pruefer"] input'));
    await next(app);
    await click(input(app, 'input[name="access"][value="link"]'));
    await next(app);
    await next(app);
    expect(h.confirm).toHaveBeenCalledTimes(1);
    expect(main(app).querySelector('[data-task^="invite:"]')?.getAttribute('data-task-state')).toBe('failed');

    await next(app);
    // Nothing beyond the confirmed plan: the new state is shown for a new confirmation.
    expect(writes(mock)).toEqual(['POST /api/v1/accounts/invites']);
    expect(heading(app)).toBe('Prüfen');
    expect(main(app).querySelector('[role="alert"]')?.textContent).toContain('Nicht gespeichert');
    expect(main(app).querySelector('[data-changed-meanwhile]')).not.toBeNull();
    expect(column(app, 'access', 0)).toEqual(['Zugang ja']);
    expect(nextButton(app).textContent).toBe('Mit Passkey bestätigen und speichern');

    await next(app);
    expect(h.confirm).toHaveBeenCalledTimes(2);
    expect(writes(mock)).toEqual(['POST /api/v1/accounts/invites', 'DELETE /api/v1/roles/kassenwart/principals/acc-2', 'PUT /api/v1/roles/pruefer/principals/acc-2']);
  });
});

describe('protection', () => {
  it('keeps the last administration: the card is off with its reason', async () => {
    const { app } = await open({ held: { admin: ['acc-2'], kassenwart: ['acc-2'] } });
    await next(app);
    const admin = input(app, '[data-role-card="admin"] input');
    expect(admin.checked).toBe(true);
    expect(admin.disabled).toBe(true);
    expect(document.getElementById(admin.getAttribute('aria-describedby')!)?.textContent).toContain('einzige aktive Zugang mit Administration');
    // "Keine besondere Funktion" keeps it too.
    await click(main(app).querySelector('input[name="roles-none"]'));
    expect(admin.checked).toBe(true);
  });

  it('says it understandably when the core answers last_admin', async () => {
    const { app } = await open({
      held: { admin: [ME, 'acc-2'], kassenwart: ['acc-2'] },
      fail: (method, url) => (method === 'DELETE' && url.endsWith('/roles/admin/principals/acc-2') ? jsonResponse({ error: 'last_admin' }, 409) : undefined),
    });
    await toCheck(app, () => click(input(app, '[data-role-card="admin"] input')));
    await next(app);
    expect(main(app).querySelector('[data-task="unassign:admin"]')?.textContent).toContain('Nicht entzogen: Das ist der letzte Zugang mit Administration.');
  });

  it('asks before taking a role from oneself, then starts over', async () => {
    const { app, mock } = await open({ held: { admin: [ME, 'acc-3'], kassenwart: [ME] }, entries: {}, scoped: {} }, erika);
    await toCheck(app, () => click(input(app, '[data-role-card="kassenwart"] input')));
    const own = main(app).querySelector('[data-own-loss]')!;
    expect(own.textContent).toContain('Du nimmst dir selbst: Kassenwart.');
    expect(own.getAttribute('role')).toBe('group');
    expect(document.getElementById(own.querySelector('input')!.getAttribute('aria-describedby')!)?.textContent).toContain('Du nimmst dir selbst');
    expect(nextButton(app).getAttribute('aria-disabled')).toBe('true');
    await next(app);
    expect(writes(mock)).toEqual([]);
    await click(own.querySelector('input'));
    expect(nextButton(app).hasAttribute('aria-disabled')).toBe(false);
    await next(app);
    expect(writes(mock)).toEqual([`DELETE /api/v1/roles/kassenwart/principals/${ME}`]);
    expect(reloadPage).toHaveBeenCalledTimes(1);
  });

  it('gives the own new role before taking the old one', async () => {
    const { app, mock } = await open({ held: { admin: [ME, 'acc-3'], kassenwart: [ME] }, entries: {}, scoped: {} }, erika);
    await toCheck(app, async () => {
      await click(input(app, '[data-role-card="kassenwart"] input'));
      await click(input(app, '[data-role-card="pruefer"] input'));
    });
    await click(main(app).querySelector('[data-own-loss] input'));
    await next(app);
    expect(writes(mock)).toEqual([`PUT /api/v1/roles/pruefer/principals/${ME}`, `DELETE /api/v1/roles/kassenwart/principals/${ME}`]);
  });

  it('changes no role of a locked account and says how to unlock', async () => {
    const { app } = await open({ accounts: [account(ME, 'Erika', null), account('acc-2', 'Klaus', klaus.id, { status: 'disabled', disabled_at: '2026-12-01T10:00:00Z', disabled_reason: 'admin' })] });
    await next(app);
    expect(main(app).querySelector('[data-role-card]')).toBeNull();
    expect(main(app).querySelector('[data-roles-note]')?.textContent).toContain('gesperrt');
    expect(main(app).querySelector('[data-to-person]')?.getAttribute('href')).toBe(`/verwaltung/personen/${klaus.id}`);
    await next(app);
    expect(main(app).querySelector('[data-change-access="locked"]')?.textContent).toContain('Entsperren');
    expect(main(app).querySelector('[data-change-access="locked"] [data-to-person]')).not.toBeNull();
  });
});

describe('an invited person', () => {
  const invite: Invite = { id: 'inv-1', member_id: klaus.id, created_at: '2026-12-08T10:00:00Z', expires_at: '2026-12-15T10:00:00Z', roles: [{ role: 'kassenwart' }] };
  const accounts = [account(ME, 'Erika', erika.id)];

  it('issues the invitation again when a role changes; the new one gives the new roles', async () => {
    const { app, mock } = await open({ accounts, invites: [invite] });
    await next(app);
    expect(input(app, '[data-role-card="kassenwart"] input').checked).toBe(true);
    await click(input(app, '[data-role-card="kassenwart"] input'));
    await click(input(app, '[data-role-card="pruefer"] input'));
    await next(app);
    expect(main(app).querySelector('[data-reissue]')).not.toBeNull();
    // Only mail or link: keeping the old invitation is no choice here.
    expect(main(app).querySelector('input[name="access"][value="none"]')).toBeNull();
    expect(nextButton(app).getAttribute('aria-disabled')).toBe('true');
    await click(input(app, 'input[name="access"][value="link"]'));
    await next(app);
    expect(column(app, 'access', 0)).toEqual(['Eingeladenentfällt']);
    expect(column(app, 'access', 1)).toEqual(['Neue Einladung als Linkneu']);
    expect(main(app).querySelector('[data-compare-reissue]')).not.toBeNull();
    await next(app);
    expect(h.confirm).toHaveBeenCalledTimes(1);
    const posts = writes(mock);
    expect(posts).toHaveLength(1);
    expect(posts[0]).toBe('POST /api/v1/accounts/invites');
    const body = JSON.parse(String(mock.mock.calls.find(([, i]) => i?.method === 'POST')![1]!.body)) as Record<string, unknown>;
    expect(body).toEqual({ member_id: klaus.id, roles: [{ role: 'pruefer' }] });
    expect(main(app).querySelector<HTMLInputElement>('input[readonly]')?.value).toContain('/einladung#neu');
  });

  it('keeps the invitation when only groups change', async () => {
    const { app, mock } = await open({ accounts, invites: [invite] });
    await click(input(app, '[data-group-card="g2"] input'));
    await next(app);
    await next(app);
    expect(main(app).querySelector('[data-change-access="invited"]')?.textContent).toContain('bleibt, wie sie ist');
    await next(app);
    await next(app);
    expect(writes(mock)).toEqual(['POST /api/v1/groups/g2/members']);
    expect(h.confirm).not.toHaveBeenCalled();
  });
});

describe('the draft', () => {
  it('"Später" keeps the choice in this tab and continues there; "Jetzt nicht" drops it', async () => {
    const first = await open();
    await click(input(first.app, '[data-group-card="g2"] input'));
    await next(first.app);
    await click(byText(main(first.app), 'button', 'Später'));
    expect(first.app.current().pathname).toBe(`/verwaltung/personen/${klaus.id}`);
    const stored = JSON.parse(window.sessionStorage.getItem(CHANGE_DRAFT_KEY)!) as Record<string, unknown>;
    expect(Object.keys(stored).sort()).toEqual(['access', 'base', 'groupIds', 'memberId', 'roles', 'step']);
    unmountAll();

    const again = await open();
    expect(heading(again.app)).toBe('Welche Funktion?');
    expect(main(again.app).querySelector('[data-changed-meanwhile]')).toBeNull();
    await click(byText(main(again.app), 'button', 'Jetzt nicht'));
    expect(window.sessionStorage.getItem(CHANGE_DRAFT_KEY)).toBeNull();
  });

  it('continues a kept draft on today\'s state: a role taken meanwhile is not given back', async () => {
    const first = await open();
    await click(input(first.app, '[data-group-card="g2"] input'));
    await next(first.app);
    await click(byText(main(first.app), 'button', 'Später'));
    unmountAll();

    // Meanwhile someone takes Kassenwart.
    const again = await open({ held: { admin: [ME, 'acc-3'] } });
    expect(main(again.app).querySelector('[data-changed-meanwhile]')?.textContent).toContain('hat jemand');
    expect(input(again.app, '[data-role-card="kassenwart"] input').checked).toBe(false);
    await next(again.app);
    await next(again.app);
    expect(column(again.app, 'roles', 1).some((x) => x?.startsWith('Kassenwart'))).toBe(false);
    await next(again.app);
    expect(writes(again.mock)).toEqual(['POST /api/v1/groups/g2/members']);
  });

  it('keeps the draft when leaving for the person page to change the department', async () => {
    const { app } = await open();
    await click(input(app, '[data-group-card="g2"] input'));
    await click(byText(main(app), 'a', 'Abteilung ändern'));
    expect(app.current().pathname).toBe(`/verwaltung/personen/${klaus.id}`);
    expect((JSON.parse(window.sessionStorage.getItem(CHANGE_DRAFT_KEY)!) as { groupIds: string[] }).groupIds).toEqual(['g1', 'g2']);
  });
});

describe('the person page', () => {
  it('opens the assistant from "Funktion und Zugang"', async () => {
    stub();
    const app = await renderMembersApp({ path: `/verwaltung/personen/${klaus.id}` });
    for (let i = 0; i < 4; i++) await flush();
    const link = app.container.querySelector<HTMLAnchorElement>('main [data-person-access] a[data-person-change]');
    expect(link?.textContent).toBe('Funktion und Zugang ändern');
    expect(link?.getAttribute('href')).toBe(`/verwaltung/personen/${klaus.id}/aendern`);
  });
});
