import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, rightsOnly } from '@/test/render';
import { apiMember, byText, renderMembersApp, rowNames } from '@/test/members';
import { dept, deptId, writes } from '@/test/departments';
import { manualGroup, ruleGroup, stubGroupsApi } from '@/test/groups';

const anna = apiMember('Anna', 'Abel', { joined_on: '2020-01-01' });
const bert = apiMember('Bert', 'Becker');
const TRAINERS = manualGroup(1, 'Übungsleiter');
const BOARD = manualGroup(2, 'Vorstand');
const YOUTH = ruleGroup(3, 'Jugend Fußball', [{ department_id: deptId(1), subtree: true, fee_type_id: null }]);
const GROUPS = [TRAINERS, BOARD, YOUTH];

function section(root: HTMLElement) {
  return root.querySelector<HTMLElement>('[data-groups-section]');
}

async function choose(select: HTMLSelectElement | null, value: string) {
  if (!select) throw new Error('select not found');
  await act(async () => {
    select.value = value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

async function renderMember(more: Parameters<typeof stubGroupsApi>[0] = {}) {
  const stub = stubGroupsApi({
    groups: GROUPS,
    entries: { [TRAINERS.id]: [anna.id] },
    ruleMembers: { [YOUTH.id]: [anna.id] },
    departments: [dept(1, 'Fußball')],
    members: [anna, bert],
    ...more,
  });
  const app = await renderMembersApp({ path: `/verwaltung/personen/${anna.id}` });
  await flush();
  return { ...stub, app };
}

describe('groups of a member', () => {
  it('lists groups by hand and by rule, the latter marked "aus Regel" without a remove button', async () => {
    const { app } = await renderMember();
    const items = [...section(app.container)!.querySelectorAll('[data-member-group]')];
    expect(items.map((li) => li.querySelector('a')?.textContent)).toEqual(['Jugend Fußball', 'Übungsleiter']);
    expect(items[0]!.textContent).toContain('aus Regel');
    expect(items[0]!.querySelector('button')).toBeNull();
    expect(items[1]!.textContent).not.toContain('aus Regel');
    expect(items[1]!.querySelector('button')?.textContent).toBe('Entfernen');
    expect(items[0]!.querySelector('a')?.getAttribute('href')).toBe(`/verwaltung/gruppen/${YOUTH.id}`);
    // Removing happens at once, so the tooltip says what follows, after the name of the group.
    const ids = items[1]!.querySelector('button')!.getAttribute('aria-describedby')!.split(' ');
    expect(ids.map((id) => document.getElementById(id)?.textContent)).toEqual([
      'Übungsleiter',
      'Die Person verliert Funktionen, die nur diese Gruppe gibt. Neu hinzufügen geht.',
    ]);
  });

  it('adds to a group by hand only, and removes from one', async () => {
    const { app, mock } = await renderMember();
    await click(byText(section(app.container)!, 'button', 'Zu Gruppe hinzufügen'));
    await flush();
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    const select = dialog.querySelector<HTMLSelectElement>('select[name="group"]')!;
    // Not the rule group, not the group she is in.
    expect([...select.options].map((o) => o.textContent)).toEqual(['Gruppe wählen', 'Vorstand']);
    await click(dialog.querySelector('button[type="submit"]'));
    expect(dialog.textContent).toContain('Wähle eine Gruppe.');
    await choose(select, BOARD.id);
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(app.text()).toContain('Das Mitglied ist jetzt in Vorstand.');
    let names = () => [...section(app.container)!.querySelectorAll('[data-member-group] a')].map((a) => a.textContent);
    expect(names()).toEqual(['Jugend Fußball', 'Übungsleiter', 'Vorstand']);

    const trainers = section(app.container)!.querySelector(`[data-member-group="${TRAINERS.id}"]`)!;
    await click(byText(trainers, 'button', 'Entfernen'));
    await flush();
    names = () => [...section(app.container)!.querySelectorAll('[data-member-group] a')].map((a) => a.textContent);
    expect(names()).toEqual(['Jugend Fußball', 'Vorstand']);
    expect(writes(mock)).toEqual([
      `POST /api/v1/groups/${BOARD.id}/members {"member_id":"${anna.id}"}`,
      `DELETE /api/v1/groups/${TRAINERS.id}/members/${anna.id}`,
    ]);
  });

  it('reads only with core.groups.read', async () => {
    const { app } = await renderMember({ rights: rightsOnly('core.members.read', 'core.groups.read') });
    expect(section(app.container)!.querySelectorAll('[data-member-group]')).toHaveLength(2);
    expect(section(app.container)!.querySelector('button')).toBeNull();
  });

  it('is missing without core.groups.read, and nothing is asked', async () => {
    const { app, mock } = await renderMember({ rights: rightsOnly('core.members.read', 'core.members.write') });
    expect(app.container.querySelector('h1')?.textContent).toBe('Anna Abel');
    expect(section(app.container)).toBeNull();
    expect(mock.mock.calls.map(([u]) => String(u)).filter((u) => u.includes('/groups'))).toEqual([]);
  });

  it('says before adding which roles the group brings', async () => {
    const roles = { roles: [{ id: 'kassenwart', name: 'Kassenwart', builtin: false, rights: [], created_at: '', updated_at: '' }, { id: 'leser', name: 'Leser', builtin: false, rights: [], created_at: '', updated_at: '' }] };
    const { app } = await renderMember({
      roleIds: { [BOARD.id]: ['kassenwart', 'leser'] },
      fail: (method, path) => (method === 'GET' && path === '/api/v1/roles' ? jsonResponse(roles) : undefined),
    });
    await click(byText(section(app.container)!, 'button', 'Zu Gruppe hinzufügen'));
    await flush();
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    expect(dialog.querySelector('[data-group-brings]')).toBeNull();
    await choose(dialog.querySelector<HTMLSelectElement>('select[name="group"]'), BOARD.id);
    await flush();
    const note = dialog.querySelector('[data-group-brings]')!;
    expect(note.textContent).toBe('Anna Abel bekommt damit die Funktionen Kassenwart, Leser.');
    // Before the button that confirms.
    expect(note.compareDocumentPosition(dialog.querySelector('button[type="submit"]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('says only how many roles a group brings without core.roles.read', async () => {
    const { app, mock } = await renderMember({
      roleIds: { [BOARD.id]: ['kassenwart'] },
      rights: rightsOnly('core.members.read', 'core.members.write', 'core.groups.read', 'core.groups.write'),
    });
    await click(byText(section(app.container)!, 'button', 'Zu Gruppe hinzufügen'));
    await flush();
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    await choose(dialog.querySelector<HTMLSelectElement>('select[name="group"]'), BOARD.id);
    await flush();
    expect(dialog.querySelector('[data-group-brings]')?.textContent).toBe('Die Gruppe bringt 1 Funktion mit; Anna Abel bekommt sie damit.');
    expect(mock.mock.calls.map(([u]) => String(u))).not.toContain('/api/v1/roles');
  });

  it('says the roles take effect only with an account, when the person has none', async () => {
    const { app } = await renderMember({
      roleIds: { [BOARD.id]: ['kassenwart'] },
      rights: rightsOnly('core.members.read', 'core.members.write', 'core.groups.read', 'core.groups.write', 'core.accounts.read'),
      fail: (method, path) => {
        if (method === 'GET' && path === '/api/v1/accounts') return jsonResponse({ accounts: [] });
        if (method === 'GET' && path === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
        return undefined;
      },
    });
    await flush();
    await click(byText(section(app.container)!, 'button', 'Zu Gruppe hinzufügen'));
    await flush();
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    await choose(dialog.querySelector<HTMLSelectElement>('select[name="group"]'), BOARD.id);
    await flush();
    const note = dialog.querySelector('[data-group-brings]')!;
    expect(note.textContent).toBe('Die Gruppe bringt 1 Funktion mit; Anna Abel bekommt sie damit. Die Funktion wirkt erst, wenn Anna Abel einen Zugang hat.');
    expect(note.closest('[role="status"]')).not.toBeNull();
  });

  it('says when the roles of a group could not be loaded, and tries again', async () => {
    let fails = true;
    const { app } = await renderMember({
      roleIds: { [BOARD.id]: ['kassenwart'] },
      rights: rightsOnly('core.members.read', 'core.members.write', 'core.groups.read', 'core.groups.write'),
      fail: (method, path) => (fails && method === 'GET' && path === `/api/v1/groups/${BOARD.id}` ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    await click(byText(section(app.container)!, 'button', 'Zu Gruppe hinzufügen'));
    await flush();
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    await choose(dialog.querySelector<HTMLSelectElement>('select[name="group"]'), BOARD.id);
    await flush();
    expect(dialog.querySelector('[data-group-brings-error]')?.textContent).toBe('Welche Funktionen die Gruppe mitbringt, ließ sich gerade nicht laden.');
    expect(dialog.querySelector('[data-group-brings]')).toBeNull();
    fails = false;
    await click(byText(dialog, 'button', 'Erneut versuchen'));
    await flush();
    expect(dialog.querySelector('[data-group-brings-error]')).toBeNull();
    expect(dialog.querySelector('[data-group-brings]')?.textContent).toBe('Die Gruppe bringt 1 Funktion mit; Anna Abel bekommt sie damit.');
  });

  it('says nothing about roles for a group without any', async () => {
    const { app } = await renderMember();
    await click(byText(section(app.container)!, 'button', 'Zu Gruppe hinzufügen'));
    await flush();
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    await choose(dialog.querySelector<HTMLSelectElement>('select[name="group"]'), BOARD.id);
    await flush();
    expect(dialog.querySelector('[data-group-brings]')).toBeNull();
  });

  it('says when the member is in no group', async () => {
    const { app } = await renderMember({ entries: {}, ruleMembers: {} });
    expect(section(app.container)!.textContent).toContain('Das Mitglied ist in keiner Gruppe.');
  });
});

describe('the list of people', () => {
  const names = (root: HTMLElement) => rowNames(root);

  it('takes ?gruppe= (or the old ?group=) from the address and combines it with a department', async () => {
    const inFootball = apiMember('Carl', 'Cramer', { departments: [deptId(1)] });
    const { mock } = stubGroupsApi({
      groups: GROUPS,
      entries: { [TRAINERS.id]: [bert.id, inFootball.id] },
      departments: [dept(1, 'Fußball')],
      members: [anna, bert, inFootball],
    });
    const app = await renderMembersApp({ path: `/verwaltung/personen?gruppe=${TRAINERS.id}` });
    await flush();
    expect(names(app.container)).toEqual(['Becker, Bert', 'Cramer, Carl']);
    const group = app.container.querySelector<HTMLSelectElement>('main select[name="group"]')!;
    expect(group.value).toBe(TRAINERS.id);
    expect([...group.options].map((o) => o.textContent)).toEqual(['Alle Gruppen', 'Jugend Fußball', 'Übungsleiter', 'Vorstand']);
    expect(mock.mock.calls.map(([u]) => String(u)).filter((u) => u.includes('group='))).toEqual([
      `/api/v1/members?status=all&group=${TRAINERS.id}&limit=500&offset=0`,
    ]);

    // Both filters apply together.
    const department = app.container.querySelector<HTMLSelectElement>('main select[name="department"]')!;
    await choose(department, deptId(1));
    await flush();
    expect(app.current().search).toBe(`?gruppe=${TRAINERS.id}&abteilung=${deptId(1)}`);
    expect(names(app.container)).toEqual(['Cramer, Carl']);
    await choose(app.container.querySelector<HTMLSelectElement>('main select[name="group"]'), BOARD.id);
    await flush();
    expect(app.current().search).toBe(`?gruppe=${BOARD.id}&abteilung=${deptId(1)}`);
    expect(app.text()).toContain('Keine Person passt zu Suche und Filter.');
    await choose(app.container.querySelector<HTMLSelectElement>('main select[name="group"]'), '');
    await choose(app.container.querySelector<HTMLSelectElement>('main select[name="department"]'), '');
    await flush();
    expect(app.current().search).toBe('');
    expect(names(app.container)).toHaveLength(3);

    const old = await renderMembersApp({ path: `/verwaltung/personen?group=${TRAINERS.id}` });
    await flush();
    expect(names(old.container)).toEqual(['Becker, Bert', 'Cramer, Carl']);
  });

  it('has no group filter without core.groups.read and ignores ?gruppe=', async () => {
    const { mock } = stubGroupsApi({ groups: GROUPS, members: [anna, bert], rights: rightsOnly('core.members.read') });
    const app = await renderMembersApp({ path: `/verwaltung/personen?gruppe=${TRAINERS.id}` });
    await flush();
    expect(app.container.querySelector('main select[name="group"]')).toBeNull();
    expect(names(app.container)).toEqual(['Abel, Anna', 'Becker, Bert']);
    expect(mock.mock.calls.map(([u]) => String(u)).filter((u) => u.includes('group'))).toEqual([]);
  });
});
