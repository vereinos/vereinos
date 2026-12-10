import { describe, expect, it, vi } from 'vitest';
import { dept, deptId, stubDepartmentsApi, writes, type Answer } from '@/test/departments';
import { PHONE, setDevice } from '@/test/media';
import { apiMember, byText, renderMembersApp, requests } from '@/test/members';
import { click, flush, jsonResponse, rightsOnly } from '@/test/render';
import { ADMIN, apiRole, apiTemplate } from '@/test/roles';

// "Abteilungsleitung ernennen" at a department (part 3b-1). The
// confirmation is a stand-in that counts how often it asks.
const h = vi.hoisted(() => ({ confirm: vi.fn(async () => {}) }));
vi.mock('@/components/reauth-dialog', async (importOriginal) => {
  const real = await importOriginal<typeof import('@/components/reauth-dialog')>();
  return {
    ...real,
    useReauth: () => ({ withReauth: <T,>(action: () => Promise<T>) => action(), confirm: h.confirm, dialog: null }),
  };
});

const PATH = '/verwaltung/abteilungen';
/** Fußball with Jugend below it, and Turnen. */
const TREE = [dept(1, 'Fußball'), dept(2, 'Jugend', 1), dept(3, 'Turnen')];
const anna = apiMember('Anna', 'Abel');
const bert = apiMember('Bert', 'Brandt');
const carl = apiMember('Carl', 'Christ');
const dora = apiMember('Dora', 'Dorn');
const account = (id: string, name: string, memberId: string | null, more: Record<string, unknown> = {}) => ({
  id,
  display_name: name,
  created_at: '2026-10-01T10:00:00Z',
  member_id: memberId,
  status: 'active',
  disabled_at: null,
  disabled_reason: null,
  locked_roles: [],
  kind: 'regular',
  ...more,
});
const eva = apiMember('Eva', 'Eck');
const ACCOUNTS = [
  account('acc-anna', 'Anna A.', anna.id),
  account('acc-bert', 'Bert B.', bert.id),
  account('acc-carl', 'Carl C.', carl.id),
  account('acc-eva', 'Eva E.', eva.id, { status: 'disabled', disabled_at: '2026-11-01T10:00:00Z' }),
];
const LEAD = '/api/v1/roles/abteilungsleitung/scoped';

interface Options {
  rights?: unknown;
  /** The scoped assignments of the role; null when the club has no such role. */
  scoped?: { principal: string; department: string }[] | null;
  fail?: (method: string, path: string, body: Record<string, unknown>) => Answer;
  members?: ReturnType<typeof apiMember>[];
}

async function open({
  rights,
  scoped = [
    { principal: 'acc-anna', department: deptId(1) },
    { principal: 'acc-carl', department: deptId(2) },
  ],
  fail,
  members = [anna, bert, carl, dora, eva],
}: Options = {}) {
  h.confirm.mockClear();
  const db = { scoped: scoped ? [...scoped] : null };
  const stub = stubDepartmentsApi({
    departments: TREE,
    members,
    rights,
    fail: (method, path, body) => {
      const failed = fail?.(method, path, body);
      if (failed) return failed;
      if (path === '/api/v1/accounts' && method === 'GET') return jsonResponse({ accounts: ACCOUNTS });
      if (path === '/api/v1/roles' && method === 'GET') {
        return jsonResponse({ roles: db.scoped ? [ADMIN, apiRole('abteilungsleitung', 'Abteilungsleitung', ['core.members.read'])] : [ADMIN] });
      }
      if (path === LEAD && method === 'GET') return db.scoped ? jsonResponse({ scoped: db.scoped }) : jsonResponse({ error: 'not_found' }, 404);
      if (path === '/api/v1/role-templates' && method === 'GET') {
        return jsonResponse({ templates: [apiTemplate('abteilungsleitung', ['core.members.read', 'core.members.write'], { scoped: true })] });
      }
      if (path === '/api/v1/role-templates/abteilungsleitung' && method === 'POST') {
        db.scoped = [];
        return new Response(null, { status: 204 });
      }
      const m = /^\/api\/v1\/roles\/abteilungsleitung\/scoped\/([^/]+)\/([^/]+)$/.exec(path);
      if (m && db.scoped) {
        const [, principal, department] = m.map(decodeURIComponent);
        const others = db.scoped.filter((a) => a.principal !== principal || a.department !== department);
        db.scoped = method === 'PUT' ? [...others, { principal: principal!, department: department! }] : others;
        return new Response(null, { status: 204 });
      }
      return undefined;
    },
  });
  const app = await renderMembersApp({ path: PATH });
  await flush();
  await flush();
  return { ...stub, app };
}

type App = Awaited<ReturnType<typeof open>>['app'];
const main = (app: App) => app.container.querySelector('main')!;
const line = (app: App, n: number) => main(app).querySelector(`[data-department-lead-line="${deptId(n)}"]`)?.textContent;
const dialog = () => document.querySelector<HTMLDialogElement>('dialog[open]')!;

async function menuItems(app: App, name: string): Promise<string[]> {
  await click(main(app).querySelector(`button[aria-label="Aktionen für ${name}"]`));
  const items = [...app.container.querySelectorAll('[role="menuitem"]')].map((i) => i.textContent ?? '');
  await click(main(app).querySelector(`button[aria-label="Aktionen für ${name}"]`));
  return items;
}

async function openLead(app: App, name: string) {
  await click(main(app).querySelector(`button[aria-label="Aktionen für ${name}"]`));
  await click(byText(app.container, '[role="menuitem"]', 'Abteilungsleitung ernennen'));
  await flush();
  await flush();
}

const pick = (name: string) => byText(dialog(), '[data-member-picker] button', name);

describe('the lead of a department', () => {
  it('names the lead under each department, one from above "über" it', async () => {
    const { app, mock } = await open();
    expect(line(app, 1)).toBe('Leitung: Anna A.');
    expect(line(app, 2)).toBe('Leitung: Carl C., Anna A. (über Fußball)');
    expect(line(app, 3)).toBe('Leitung: noch niemand');
    expect(requests(mock).filter((r) => r === `GET ${LEAD}`)).toHaveLength(1);
  });

  it('has no line without core.roles.read or core.accounts.read, and no menu entry without core.roles.write', async () => {
    let { app, mock } = await open({ rights: rightsOnly('core.members.read', 'core.departments.write', 'core.accounts.read') });
    expect(line(app, 1)).toBeUndefined();
    expect(requests(mock)).not.toContain(`GET ${LEAD}`);
    ({ app, mock } = await open({ rights: rightsOnly('core.members.read', 'core.departments.write', 'core.roles.read') }));
    expect(line(app, 1)).toBeUndefined();
    expect(requests(mock)).not.toContain(`GET ${LEAD}`);
    ({ app } = await open({ rights: rightsOnly('core.members.read', 'core.departments.write', 'core.roles.read', 'core.accounts.read') }));
    expect(line(app, 1)).toBe('Leitung: Anna A.');
    expect(await menuItems(app, 'Fußball')).not.toContain('Abteilungsleitung ernennen');
  });

  it('offers the entry without core.departments.write when the account may give roles', async () => {
    const { app } = await open({ rights: rightsOnly('core.members.read', 'core.roles.read', 'core.roles.write', 'core.accounts.read') });
    expect(await menuItems(app, 'Turnen')).toEqual(['Abteilungsleitung ernennen']);
  });

  it('appoints with one confirmation and the scoped assignment', async () => {
    const { app, mock } = await open();
    await openLead(app, 'Turnen');
    expect(dialog().querySelector('h2')?.textContent).toBe('Abteilungsleitung von Turnen');
    expect(document.activeElement).toBe(dialog().querySelector('h2'));
    expect(dialog().querySelector('[data-lead-none]')).not.toBeNull();
    await click(pick('Brandt'));
    await flush();
    expect(h.confirm).toHaveBeenCalledTimes(1);
    expect(writes(mock)).toEqual([`PUT /api/v1/roles/abteilungsleitung/scoped/acc-bert/${deptId(3)}`]);
    expect(dialog().querySelector('[data-lead="acc-bert"]')?.textContent).toContain('Bert B.');
    expect(dialog().textContent).toContain('Bert B. leitet jetzt Turnen.');
    expect(line(app, 3)).toBe('Leitung: Bert B.');
  });

  it('creates the role from the template first when the club has none', async () => {
    const { app, mock } = await open({ scoped: null });
    expect(line(app, 1)).toBe('Leitung: noch niemand');
    // The list of roles says the role is missing: no request that ends in 404.
    expect(requests(mock)).toContain('GET /api/v1/roles');
    expect(requests(mock)).not.toContain(`GET ${LEAD}`);
    await openLead(app, 'Fußball');
    expect(dialog().textContent).toContain('VereinOS legt sie beim ersten Ernennen von selbst an.');
    expect(dialog().textContent).not.toContain('Vorlage');
    await click(pick('Abel'));
    await flush();
    expect(h.confirm).toHaveBeenCalledTimes(1);
    expect(writes(mock).map((w) => w.split(' ').slice(0, 2).join(' '))).toEqual([
      'POST /api/v1/role-templates/abteilungsleitung',
      `PUT /api/v1/roles/abteilungsleitung/scoped/acc-anna/${deptId(1)}`,
    ]);
    expect(line(app, 1)).toBe('Leitung: Anna A.');
  });

  it('cannot choose a person without access, says why and links to the person', async () => {
    const { app, mock } = await open();
    await openLead(app, 'Turnen');
    const blocked = dialog().querySelector(`[data-picker-blocked="${dora.id}"]`)!;
    expect(blocked.textContent).toContain('Hat noch keinen Zugang und kann deshalb nicht leiten. Richte zuerst den Zugang ein');
    expect(blocked.querySelector('button')).toBeNull();
    expect(blocked.querySelector('a')?.getAttribute('href')).toBe(`/verwaltung/personen/${dora.id}`);
    expect(blocked.querySelector('a')?.textContent).toBe('Zugang einrichten');
    // A disabled account is access all the same, only not usable now: the text says so.
    const off = dialog().querySelector(`[data-picker-blocked="${eva.id}"]`)!;
    expect(off.textContent).toContain('Der Zugang ist gesperrt');
    expect(off.textContent).not.toContain('noch keinen Zugang');
    expect(off.querySelector('a')?.textContent).toBe('Zugang freigeben');
    // Who leads the department already is not offered again.
    await openLead(app, 'Fußball');
    expect(dialog().querySelector('[data-member-picker]')?.textContent).not.toContain('Abel');
    expect(writes(mock)).toEqual([]);
  });

  it('revokes with a confirmation', async () => {
    const { app, mock } = await open();
    await openLead(app, 'Fußball');
    await click(byText(dialog(), '[data-lead="acc-anna"] button', 'Entziehen'));
    await flush();
    expect(h.confirm).toHaveBeenCalledTimes(1);
    expect(writes(mock)).toEqual([`DELETE /api/v1/roles/abteilungsleitung/scoped/acc-anna/${deptId(1)}`]);
    expect(line(app, 1)).toBe('Leitung: noch niemand');
    expect(line(app, 2)).toBe('Leitung: Carl C.');
    // The button is gone with the lead: the focus stays in the dialog, on the section.
    expect(document.activeElement?.textContent).toBe('Leitung jetzt');
    expect(dialog().contains(document.activeElement)).toBe(true);
  });

  it('names someone who leads a department and the one above only once', async () => {
    const { app } = await open({
      scoped: [
        { principal: 'acc-anna', department: deptId(1) },
        { principal: 'acc-anna', department: deptId(2) },
      ],
    });
    expect(line(app, 2)).toBe('Leitung: Anna A.');
  });

  it('keeps the dialog and the line when reloading fails after a change', async () => {
    let reloads = 0;
    const { app } = await open({
      fail: (method, path) => (method === 'GET' && path === LEAD && ++reloads > 1 ? jsonResponse({ error: 'unavailable' }, 503) : undefined),
    });
    await openLead(app, 'Turnen');
    await click(pick('Brandt'));
    await flush();
    expect(dialog().querySelector('h2')?.textContent).toBe('Abteilungsleitung von Turnen');
    expect(dialog().textContent).toContain('Bert B. leitet jetzt Turnen.');
    expect(line(app, 1)).toBe('Leitung: Anna A.');
  });

  it('writes nothing when the confirmation is cancelled', async () => {
    const { app, mock } = await open();
    await openLead(app, 'Turnen');
    const { ReauthCancelled } = await import('@/components/reauth-dialog');
    h.confirm.mockRejectedValueOnce(new ReauthCancelled());
    await click(pick('Brandt'));
    await flush();
    expect(writes(mock)).toEqual([]);
    expect(line(app, 3)).toBe('Leitung: noch niemand');
  });

  it('shows the plain text when the core refuses and changes nothing on the page', async () => {
    const { app, mock } = await open({
      fail: (method, path) => (method === 'PUT' && path.startsWith('/api/v1/roles/abteilungsleitung/scoped/') ? jsonResponse({ error: 'forbidden' }, 403) : undefined),
    });
    await openLead(app, 'Turnen');
    await click(pick('Brandt'));
    await flush();
    expect(dialog().textContent).toContain('Das darfst du nicht: Niemand vergibt oder entzieht mehr, als er selbst darf. Es hat sich nichts geändert.');
    expect(line(app, 3)).toBe('Leitung: noch niemand');
    expect(requests(mock).filter((r) => r === `GET ${LEAD}`)).toHaveLength(1);
  });

  it('shows "only on a computer" instead of the choice on a phone', async () => {
    setDevice(PHONE);
    const { app } = await open();
    await openLead(app, 'Fußball');
    expect(dialog().querySelector('[data-desktop-only="roles"]')).not.toBeNull();
    expect(dialog().querySelector('[data-member-picker]')).toBeNull();
    expect(dialog().querySelector('[data-lead="acc-anna"]')?.textContent).toBe('Anna A.');
  });

  it('says that everyone leads already, not the text of groups', async () => {
    const { app } = await open({ members: [anna, carl], scoped: [{ principal: 'acc-anna', department: deptId(3) }, { principal: 'acc-carl', department: deptId(3) }] });
    await openLead(app, 'Turnen');
    const picker = dialog().querySelector('[data-member-picker]')!;
    expect(picker.textContent).toContain('Alle aktiven Mitglieder leiten diese Abteilung schon.');
    expect(picker.textContent).not.toContain('Gruppe');
  });

  describe('when the role was created meanwhile', () => {
    const roleRequests = (mock: Parameters<typeof requests>[0]) => requests(mock).filter((r) => r === 'GET /api/v1/roles').length;
    const putLead = (path: string) => path.startsWith('/api/v1/roles/abteilungsleitung/scoped/');

    it('assigns all the same after the 409 of the template, with one confirmation, and reloads', async () => {
      const { app, mock } = await open({
        scoped: null,
        fail: (method, path) => {
          if (method === 'POST' && path === '/api/v1/role-templates/abteilungsleitung') return jsonResponse({ error: 'changed' }, 409);
          if (method === 'PUT' && putLead(path)) return new Response(null, { status: 204 });
          return undefined;
        },
      });
      await openLead(app, 'Fußball');
      const before = roleRequests(mock);
      await click(pick('Abel'));
      await flush();
      expect(h.confirm).toHaveBeenCalledTimes(1);
      expect(writes(mock).map((w) => w.split(' ').slice(0, 2).join(' '))).toEqual([
        'POST /api/v1/role-templates/abteilungsleitung',
        `PUT /api/v1/roles/abteilungsleitung/scoped/acc-anna/${deptId(1)}`,
      ]);
      expect(dialog().textContent).toContain('Anna A. leitet jetzt Fußball.');
      expect(roleRequests(mock)).toBe(before + 1);
    });

    it('says the role changed when the assignment then finds no role, keeps the dialog and reloads', async () => {
      const { app, mock } = await open({
        scoped: null,
        fail: (method, path) => {
          if (method === 'POST' && path === '/api/v1/role-templates/abteilungsleitung') return jsonResponse({ error: 'changed' }, 409);
          if (method === 'PUT' && putLead(path)) return jsonResponse({ error: 'not_found' }, 404);
          return undefined;
        },
      });
      await openLead(app, 'Fußball');
      const before = roleRequests(mock);
      const templates = requests(mock).filter((r) => r === 'GET /api/v1/role-templates').length;
      await click(pick('Abel'));
      await flush();
      await flush();
      expect(h.confirm).toHaveBeenCalledTimes(1);
      expect(dialog().querySelector('h2')?.textContent).toBe('Abteilungsleitung von Fußball');
      expect(dialog().textContent).toContain('Die Funktion „Abteilungsleitung“ hat sich gerade geändert. Die Ansicht ist neu geladen, bitte versuche es noch einmal.');
      expect(dialog().textContent).not.toContain('Diese Abteilung oder Funktion gibt es nicht mehr');
      expect(roleRequests(mock)).toBe(before + 1);
      expect(requests(mock).filter((r) => r === 'GET /api/v1/role-templates').length).toBe(templates + 1);
    });

    it('does not apply a template that would extend the existing role, only assigns', async () => {
      const { app, mock } = await open({
        scoped: null,
        fail: (method, path) => {
          if (method === 'GET' && path === '/api/v1/role-templates') {
            return jsonResponse({
              templates: [
                apiTemplate('abteilungsleitung', ['core.members.read', 'core.members.write'], {
                  scoped: true,
                  state: 'extend',
                  missing: ['core.members.write'],
                  role_name: 'Abteilungsleitung',
                  role_rights: ['core.members.read'],
                }),
              ],
            });
          }
          if (method === 'PUT' && putLead(path)) return new Response(null, { status: 204 });
          return undefined;
        },
      });
      await openLead(app, 'Fußball');
      expect(dialog().textContent).not.toContain('VereinOS legt sie beim ersten Ernennen von selbst an.');
      await click(pick('Abel'));
      await flush();
      expect(h.confirm).toHaveBeenCalledTimes(1);
      expect(writes(mock)).toEqual([`PUT /api/v1/roles/abteilungsleitung/scoped/acc-anna/${deptId(1)}`]);
    });
  });
});
