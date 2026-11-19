import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, rightsOnly } from '@/test/render';
import { PHONE, setDevice } from '@/test/media';
import { apiMember, byText, renderMembersApp, requests } from '@/test/members';
import { dept, deptId } from '@/test/departments';
import { manualGroup, ruleGroup, stubGroupsApi } from '@/test/groups';
import { apiRole, KASSE } from '@/test/roles';

const PATH = '/verwaltung/gruppen';
const anna = apiMember('Anna', 'Abel');
const TRAINER = apiRole('trainer', 'Übungsleitung', ['core.members.read']);
const trainers = manualGroup(1, 'Übungsleiter');
const board = manualGroup(2, 'Vorstand');
const youth = ruleGroup(3, 'Jugend', [{ department_id: deptId(1), subtree: false, fee_type_id: null }]);
const DESKTOP_VIEW = '/api/v1/auth/desktop-view';

function stub(options: { rights?: unknown; roleIds?: Record<string, string[]> } = {}) {
  return stubGroupsApi({
    groups: [trainers, board, youth],
    entries: { [trainers.id]: [anna.id], [board.id]: [anna.id] },
    departments: [dept(1, 'Fußball')],
    members: [anna],
    rights: options.rights,
    roleIds: options.roleIds ?? { [trainers.id]: ['trainer', 'kassenwart'], [youth.id]: ['trainer'] },
    fail: (method, path) => {
      if (path === '/api/v1/roles' && method === 'GET') return jsonResponse({ roles: [KASSE, TRAINER] });
      if (path === DESKTOP_VIEW && method === 'POST') return new Response(null, { status: 204 });
      return undefined;
    },
  });
}

async function open(id: string) {
  const app = await renderMembersApp({ path: `${PATH}/${id}` });
  await flush();
  await flush();
  return app;
}

const main = (root: HTMLElement) => root.querySelector('main')!;
const rolesSection = (root: HTMLElement) => main(root).querySelector<HTMLElement>('[data-group-roles]');
const notices = (root: HTMLElement) => main(root).querySelectorAll('[data-desktop-only="groups"]');
const buttonTexts = (root: Element) => [...root.querySelectorAll('button')].map((b) => b.textContent?.trim());

async function menuItems(root: HTMLElement, name: string): Promise<string[]> {
  await click(root.querySelector(`button[aria-label="Aktionen für ${name}"]`));
  const items = [...root.querySelectorAll('[role="menuitem"]')].map((i) => i.textContent ?? '');
  await click(root.querySelector(`button[aria-label="Aktionen für ${name}"]`));
  return items;
}

describe('roles of a group', () => {
  it('names the roles with a link to each', async () => {
    stub();
    const app = await open(trainers.id);
    const s = rolesSection(app.container)!;
    expect(s.querySelector('h2')?.textContent).toBe('Rollen dieser Gruppe');
    const links = [...s.querySelectorAll('a[data-group-role]')];
    expect(links.map((a) => a.textContent)).toEqual(['Übungsleitung', 'Kassenwart']);
    expect(links.map((a) => a.getAttribute('href'))).toEqual(['/verwaltung/rollen/trainer', '/verwaltung/rollen/kassenwart']);
    // Read only: binding happens on the page of the role.
    expect(s.querySelectorAll('button')).toHaveLength(0);
  });

  it('only counts them without the right to read roles', async () => {
    const { mock } = stub({ rights: rightsOnly('core.members.read', 'core.groups.read', 'core.groups.write') });
    const app = await open(trainers.id);
    const s = rolesSection(app.container)!;
    expect(s.querySelector('[data-group-roles-count]')?.textContent).toBe('An diese Gruppe sind 2 Rollen gebunden.');
    expect(s.querySelector('a[data-group-role]')).toBeNull();
    expect(s.textContent).not.toContain('Kassenwart');
    expect(requests(mock)).not.toContain('GET /api/v1/roles');
  });

  it('has no such section without a role', async () => {
    const { mock } = stub();
    const app = await open(board.id);
    expect(main(app.container).querySelector('h1')?.textContent).toBe('Vorstand');
    expect(rolesSection(app.container)).toBeNull();
    expect(requests(mock)).not.toContain('GET /api/v1/roles');
  });
});

describe('a group on a phone', () => {
  it('keeps rule, members and delete of a group with a role behind the notice, renaming stays', async () => {
    setDevice(PHONE);
    stub();
    const app = await open(trainers.id);
    expect(notices(app.container)).toHaveLength(1);
    const members = main(app.container).querySelector('[data-group-members]')!;
    expect(members.textContent).toContain('Abel');
    expect(buttonTexts(members)).toEqual([]);
    expect(await menuItems(app.container, 'Übungsleiter')).toEqual(['Drucken', 'Umbenennen']);
  });

  it('lists the rule of a rule group with a role instead of the editor', async () => {
    setDevice(PHONE);
    stub();
    const app = await open(youth.id);
    expect(notices(app.container)).toHaveLength(1);
    const rule = main(app.container).querySelector('[data-group-rule]')!;
    expect(rule.textContent).toContain('Fußball');
    expect(rule.querySelector('select')).toBeNull();
    expect(buttonTexts(rule)).not.toContain('Regel speichern');
  });

  it('locks nothing of a group without a role', async () => {
    setDevice(PHONE);
    stub();
    const app = await open(board.id);
    expect(notices(app.container)).toHaveLength(0);
    expect(buttonTexts(main(app.container).querySelector('[data-group-members]')!)).toEqual(['Mitglied hinzufügen', 'Entfernen']);
    expect(await menuItems(app.container, 'Vorstand')).toEqual(['Drucken', 'Umbenennen', 'Löschen']);
  });

  it('opens it anyway with the exception', async () => {
    setDevice(PHONE);
    const { mock } = stub();
    const app = await open(trainers.id);
    await click(byText(main(app.container), 'button', 'Trotzdem in der Desktop-Ansicht öffnen'));
    await click(byText(document.querySelector('dialog[open]')!, 'button', 'Öffnen'));
    await flush();
    expect(mock.mock.calls.filter(([u]) => String(u) === DESKTOP_VIEW).map(([, init]) => String(init?.body))).toEqual(['{"area":"groups"}']);
    expect(notices(app.container)).toHaveLength(0);
    expect(buttonTexts(main(app.container).querySelector('[data-group-members]')!)).toEqual(['Mitglied hinzufügen', 'Entfernen']);
    expect(await menuItems(app.container, 'Übungsleiter')).toEqual(['Drucken', 'Umbenennen', 'Löschen']);
  });
});

describe('the list of groups on a phone', () => {
  async function deleteFromList(root: HTMLElement, name: string) {
    await click(root.querySelector(`button[aria-label="Aktionen für ${name}"]`));
    await click(byText(root.querySelector('[role="menu"]')!, '[role="menuitem"]', 'Löschen'));
    await flush();
  }

  it('shows the notice instead of the question for a group with a role', async () => {
    setDevice(PHONE);
    const { mock } = stub();
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await deleteFromList(app.container, 'Übungsleiter');
    expect(requests(mock)).toContain(`GET /api/v1/groups/${trainers.id}`);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(notices(app.container)).toHaveLength(1);
    expect(main(app.container).textContent).toContain('An „Übungsleiter“ hängen Rollen. Löschen geht deshalb nur am Computer.');

    // A group without a role: the question as usual.
    await deleteFromList(app.container, 'Vorstand');
    expect(document.querySelector('dialog[open] h2')?.textContent).toContain('Vorstand');
    expect(notices(app.container)).toHaveLength(0);
  });

  it('asks as usual with the exception, without loading the group first', async () => {
    setDevice(PHONE);
    const { mock } = stub();
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await deleteFromList(app.container, 'Übungsleiter');
    await click(byText(main(app.container), 'button', 'Trotzdem in der Desktop-Ansicht öffnen'));
    await click(byText(document.querySelector('dialog[open]')!, 'button', 'Öffnen'));
    await flush();
    expect(notices(app.container)).toHaveLength(0);
    const before = requests(mock).filter((r) => r === `GET /api/v1/groups/${trainers.id}`).length;
    await deleteFromList(app.container, 'Übungsleiter');
    expect(document.querySelector('dialog[open] h2')?.textContent).toContain('Übungsleiter');
    expect(requests(mock).filter((r) => r === `GET /api/v1/groups/${trainers.id}`)).toHaveLength(before);
  });
});
