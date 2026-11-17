import { afterEach, describe, expect, it, vi } from 'vitest';
import { click, flush, rightsOnly } from '@/test/render';
import { apiMember, byText, renderMembersApp } from '@/test/members';
import { manualGroup, stubGroupsApi } from '@/test/groups';

const PATH = '/verwaltung/gruppen';
const TRAINERS = manualGroup(1, 'Übungsleiter');
// The fake answers in the order of the members, not by name.
const MEMBERS = [apiMember('Carl', 'Zander'), apiMember('Anna', 'Abel'), apiMember('Bert', 'Abel'), apiMember('Dora', 'Özdemir')];

const main = (root: HTMLElement) => root.querySelector('main')!;

afterEach(() => vi.restoreAllMocks());

describe('the print view of a group', () => {
  it('shows name, day and all members by name with an empty column, and prints', async () => {
    stubGroupsApi({ groups: [TRAINERS], members: MEMBERS, entries: { [TRAINERS.id]: MEMBERS.map((m) => m.id) } });
    const print = vi.spyOn(window, 'print').mockImplementation(() => undefined);
    const app = await renderMembersApp({ path: `${PATH}/${TRAINERS.id}/druck` });
    await flush();
    const m = main(app.container);
    expect(m.querySelector('[data-print-group]')).not.toBeNull();
    expect(m.querySelector('h1')?.textContent).toBe('Übungsleiter');
    expect(m.textContent).toContain('Stand 22.10.2026, 4 Mitglieder');
    expect([...m.querySelectorAll('thead th')].map((th) => th.textContent)).toEqual(['Name', 'Vorname', 'Unterschrift/Notiz']);
    const rows = [...m.querySelectorAll('tbody tr')].map((tr) => [...tr.querySelectorAll('td')].map((td) => td.textContent));
    expect(rows).toEqual([
      ['Abel', 'Anna', ''],
      ['Abel', 'Bert', ''],
      ['Özdemir', 'Dora', ''],
      ['Zander', 'Carl', ''],
    ]);
    // The tab title never names the group.
    expect(document.title).toBe('Gruppe – Druckansicht – VereinOS');

    await click(byText(m, 'button', 'Drucken'));
    expect(print).toHaveBeenCalledOnce();
    expect(byText(m, 'a', 'Zurück').getAttribute('href')).toBe(`${PATH}/${TRAINERS.id}`);
  });

  it('is reached through "Drucken" in the menu of the group', async () => {
    stubGroupsApi({ groups: [TRAINERS], rights: rightsOnly('core.members.read', 'core.groups.read') });
    const app = await renderMembersApp({ path: `${PATH}/${TRAINERS.id}` });
    await flush();
    await click(main(app.container).querySelector('button[aria-label="Aktionen für Übungsleiter"]'));
    await click(byText(app.container.querySelector('[role="menu"]')!, '[role="menuitem"]', 'Drucken'));
    await flush();
    expect(app.current().pathname).toBe(`${PATH}/${TRAINERS.id}/druck`);
    expect(main(app.container).textContent).toContain('Noch niemand ist in dieser Gruppe.');
  });

  it('is forbidden without core.groups.read', async () => {
    stubGroupsApi({ groups: [TRAINERS], rights: rightsOnly('core.members.read') });
    const app = await renderMembersApp({ path: `${PATH}/${TRAINERS.id}/druck` });
    await flush();
    expect(main(app.container).querySelector('[data-forbidden]')).not.toBeNull();
    expect(main(app.container).querySelector('[data-print-group]')).toBeNull();
  });

  it('says in English when the group is gone', async () => {
    stubGroupsApi();
    const app = await renderMembersApp({ path: `${PATH}/00000000-0000-4000-a000-000000000999/druck`, language: 'en' });
    await flush();
    expect(main(app.container).querySelector('h1')?.textContent).toBe('Group not found');
    expect(byText(main(app.container), 'a', 'Back').getAttribute('href')).toBe(PATH);
  });
});
