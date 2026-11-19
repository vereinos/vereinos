import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { click, flush, rightsOnly } from '@/test/render';
import { apiMember, byText, renderMembersApp } from '@/test/members';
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
  const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${anna.id}` });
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
    expect(app.container.querySelector('h1')?.textContent).toBe('Mitglied bearbeiten');
    expect(section(app.container)).toBeNull();
    expect(mock.mock.calls.map(([u]) => String(u)).filter((u) => u.includes('/groups'))).toEqual([]);
  });

  it('says when the member is in no group', async () => {
    const { app } = await renderMember({ entries: {}, ruleMembers: {} });
    expect(section(app.container)!.textContent).toContain('Das Mitglied ist in keiner Gruppe.');
  });
});

describe('the member list', () => {
  const names = (root: HTMLElement) => [...root.querySelectorAll('main ul > li > a > span:first-child')].map((e) => e.textContent);

  it('takes ?group= from the address, shows the filter, and one filter drops the other', async () => {
    const { mock } = stubGroupsApi({
      groups: GROUPS,
      entries: { [TRAINERS.id]: [bert.id] },
      departments: [dept(1, 'Fußball')],
      members: [anna, bert],
    });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder?group=${TRAINERS.id}` });
    await flush();
    expect(names(app.container)).toEqual(['Becker, Bert']);
    const group = app.container.querySelector<HTMLSelectElement>('main select[name="group"]')!;
    expect(group.value).toBe(TRAINERS.id);
    expect([...group.options].map((o) => o.textContent)).toEqual(['Alle Gruppen', 'Jugend Fußball', 'Übungsleiter', 'Vorstand']);
    expect(mock.mock.calls.map(([u]) => String(u)).filter((u) => u.includes('group='))).toEqual([
      `/api/v1/members?status=all&group=${TRAINERS.id}&limit=500&offset=0`,
    ]);

    // A department drops the group, and the other way round.
    const department = app.container.querySelector<HTMLSelectElement>('main select[name="department"]')!;
    await choose(department, deptId(1));
    await flush();
    expect(app.current().search).toBe(`?abteilung=${deptId(1)}`);
    expect(app.container.querySelector<HTMLSelectElement>('main select[name="group"]')!.value).toBe('');
    await choose(app.container.querySelector<HTMLSelectElement>('main select[name="group"]'), BOARD.id);
    await flush();
    expect(app.current().search).toBe(`?group=${BOARD.id}`);
    expect(app.container.querySelector<HTMLSelectElement>('main select[name="department"]')!.value).toBe('');
    expect(app.text()).toContain('Keine Mitglieder mit diesem Filter.');
    await choose(app.container.querySelector<HTMLSelectElement>('main select[name="group"]'), '');
    await flush();
    expect(app.current().search).toBe('');
    expect(names(app.container)).toHaveLength(2);
  });

  it('has no group filter without core.groups.read and ignores ?group=', async () => {
    const { mock } = stubGroupsApi({ groups: GROUPS, members: [anna, bert], rights: rightsOnly('core.members.read') });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder?group=${TRAINERS.id}` });
    await flush();
    expect(app.container.querySelector('main select[name="group"]')).toBeNull();
    expect(names(app.container)).toEqual(['Abel, Anna', 'Becker, Bert']);
    expect(mock.mock.calls.map(([u]) => String(u)).filter((u) => u.includes('group'))).toEqual([]);
  });
});
