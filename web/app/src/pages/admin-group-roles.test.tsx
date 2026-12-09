import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, rightsOnly } from '@/test/render';
import { PHONE, setDevice } from '@/test/media';
import { apiMember, byText, renderMembersApp, requests, type } from '@/test/members';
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
/** Reads groups and roles, gives none. */
const READER = rightsOnly('core.members.read', 'core.groups.read', 'core.roles.read');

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
/** The notice at the top, not the line in place of "Funktion verbinden". */
const notices = (root: HTMLElement) => main(root).querySelectorAll('[data-desktop-only="groups"]:not([data-desktop-only-line])');
const buttonTexts = (root: Element) => [...root.querySelectorAll('button')].map((b) => b.textContent?.trim());

async function menuItems(root: HTMLElement, name: string): Promise<string[]> {
  await click(root.querySelector(`button[aria-label="Aktionen für ${name}"]`));
  const items = [...root.querySelectorAll('[role="menuitem"]')].map((i) => i.textContent ?? '');
  await click(root.querySelector(`button[aria-label="Aktionen für ${name}"]`));
  return items;
}

describe('roles of a group', () => {
  it('names the roles with a link to each', async () => {
    stub({ rights: READER });
    const app = await open(trainers.id);
    const s = rolesSection(app.container)!;
    expect(s.querySelector('h2')?.textContent).toBe('Funktionen dieser Gruppe');
    const links = [...s.querySelectorAll('a[data-group-role]')];
    expect(links.map((a) => a.textContent)).toEqual(['Übungsleitung', 'Kassenwart']);
    // Without core.roles.write the links go to the list of roles.
    expect(links.map((a) => a.getAttribute('href'))).toEqual(['/verwaltung/rollen', '/verwaltung/rollen']);
    // Read only without core.roles.write: binding happens on the page of the role.
    expect(s.querySelectorAll('button')).toHaveLength(0);
    expect(s.textContent).toContain('Verbinden und trennen kannst du sie auf der Seite der Funktion.');
  });

  it('only counts them without the right to read roles', async () => {
    const { mock } = stub({ rights: rightsOnly('core.members.read', 'core.groups.read', 'core.groups.write') });
    const app = await open(trainers.id);
    const s = rolesSection(app.container)!;
    expect(s.querySelector('[data-group-roles-count]')?.textContent).toBe('Mit dieser Gruppe sind 2 Funktionen verbunden.');
    expect(s.querySelector('a[data-group-role]')).toBeNull();
    expect(s.textContent).not.toContain('Kassenwart');
    expect(requests(mock)).not.toContain('GET /api/v1/roles');
  });

  it('names a role it does not know "Unknown role", never by its id, and without a link', async () => {
    stub({ roleIds: { [trainers.id]: ['trainer', 'geheim-123'] } });
    const app = await open(trainers.id);
    const s = rolesSection(app.container)!;
    const unknown = s.querySelector<HTMLElement>('[data-group-role="geheim-123"]')!;
    expect(unknown.textContent).toBe('Unbekannte Funktion');
    expect(unknown.tagName).not.toBe('A');
    expect(s.textContent).not.toContain('geheim-123');
    expect([...s.querySelectorAll('a[data-group-role]')].map((a) => a.textContent)).toEqual(['Übungsleitung']);
  });

  it('offers to load the roles again with a plain button', async () => {
    let fail = true;
    stubGroupsApi({
      groups: [trainers],
      roleIds: { [trainers.id]: ['trainer'] },
      fail: (method, path) => {
        if (path === '/api/v1/roles' && method === 'GET') return fail ? jsonResponse({ error: 'internal' }, 500) : jsonResponse({ roles: [TRAINER] });
        return undefined;
      },
    });
    const app = await open(trainers.id);
    const s = rolesSection(app.container)!;
    expect(s.querySelector('[role="alert"]')?.textContent).toBe('Die Funktionen konnten nicht geladen werden.');
    const retry = byText(s, 'button', 'Erneut versuchen');
    expect(retry.getAttribute('type')).toBe('button');
    fail = false;
    await click(retry);
    await flush();
    expect([...s.querySelectorAll('a[data-group-role]')].map((a) => a.textContent)).toEqual(['Übungsleitung']);
  });

  it('loads no list of groups and shows a key the core finds taken at its field', async () => {
    const { mock } = stubGroupsApi({
      groups: [trainers, board],
      fail: (method, path) =>
        method === 'PATCH' && path === `/api/v1/groups/${trainers.id}` ? jsonResponse({ error: 'exists', fields: { key: 'exists' } }, 409) : undefined,
    });
    const app = await open(trainers.id);
    expect(requests(mock)).not.toContain('GET /api/v1/groups');
    await click(app.container.querySelector('button[aria-label="Aktionen für Übungsleiter"]'));
    await click(byText(app.container, '[role="menuitem"]', 'Umbenennen'));
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    const key = dialog.querySelector<HTMLInputElement>('input[name="key"]')!;
    await type(key, board.key);
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(dialog.querySelector('details')?.open).toBe(true);
    const described = key.getAttribute('aria-describedby') ?? '';
    const texts = described.split(' ').map((id) => document.getElementById(id)?.textContent);
    expect(texts).toContain('Diesen Schlüssel hat schon eine andere Gruppe.');
    expect(key.getAttribute('aria-invalid')).toBe('true');
  });

  it('has no such section without a role and without core.roles.write', async () => {
    const { mock } = stub({ rights: rightsOnly('core.members.read', 'core.groups.read', 'core.groups.write') });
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
    // Only binding a role waits for a computer, said in its place.
    expect(rolesSection(app.container)?.querySelector('[data-desktop-only-line]')).not.toBeNull();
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
    expect(main(app.container).textContent).toContain('An „Übungsleiter“ hängen Funktionen. Löschen geht deshalb nur am Computer.');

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
