import { act } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { click, flush, rightsOnly } from '@/test/render';
import { apiMember, byText, renderMembersApp, type } from '@/test/members';
import { dept, writes } from '@/test/departments';
import { groupId, manualGroup, ruleGroup, stubGroupsApi } from '@/test/groups';
import { handedOverGroupName, WIZARD_STORAGE_KEY } from '@/lib/groups';

const PATH = '/verwaltung/gruppen';
const anna = apiMember('Anna', 'Abel');
const bert = apiMember('Bert', 'Becker');
const TRAINERS = manualGroup(1, 'Übungsleiter');
const YOUTH = ruleGroup(2, 'Jugend Fußball', [{ department_id: dept(1, 'Fußball').id, subtree: true, fee_type_id: null }]);

const main = (root: HTMLElement) => root.querySelector('main')!;

function openDialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

async function menuOf(root: HTMLElement, label: string) {
  await click(root.querySelector(`button[aria-label="${label}"]`));
  return root.querySelector('[role="menu"]')!;
}

/** Every router state the app went through, as text: it must never hold a group name. */
const states = (app: { locations: { state: unknown }[] }) => app.locations.map((l) => JSON.stringify(l.state ?? null)).join(' ');

const navLabels = (c: HTMLElement) => [...c.querySelectorAll('nav[aria-label="Navigation der Verwaltung"] > ul > li')].map((li) => li.textContent);

afterEach(() => window.localStorage.clear());

describe('navigation', () => {
  it('puts departments and groups under one destination "Struktur", current on both, with tabs and a tile each', async () => {
    stubGroupsApi({ groups: [TRAINERS] });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    expect(navLabels(app.container)).toEqual(['Übersicht', 'Personen', 'Struktur', 'Postfach', 'Verein', 'Funktionen']);
    expect(app.container.querySelector('nav [aria-current="page"]')?.textContent).toBe('Struktur');
    const tabs = main(app.container).querySelector('nav[aria-label="Abteilungen und Gruppen"]')!;
    expect([...tabs.querySelectorAll('a')].map((a) => [a.textContent, a.getAttribute('href'), a.getAttribute('aria-current')])).toEqual([
      ['Abteilungen', '/verwaltung/abteilungen', null],
      ['Gruppen', '/verwaltung/gruppen', 'page'],
    ]);
    await click(byText(tabs, 'a', 'Abteilungen'));
    await flush();
    expect(main(app.container).querySelector('h1')?.textContent).toBe('Abteilungen');
    expect(app.container.querySelector('nav [aria-current="page"]')?.textContent).toBe('Struktur');

    await click(app.container.querySelector('nav a[href="/verwaltung"]'));
    await flush();
    const tiles = [...main(app.container).querySelectorAll('ul a')].map((a) => a.getAttribute('href'));
    expect(tiles.slice(0, 4)).toEqual(['/verwaltung/personen', '/verwaltung/konten', '/verwaltung/abteilungen', '/verwaltung/gruppen']);
  });

  it('without core.groups.read: no tab, no tile, and the page is forbidden', async () => {
    const { mock } = stubGroupsApi({ groups: [TRAINERS], rights: rightsOnly('core.members.read') });
    const app = await renderMembersApp({ path: '/verwaltung/abteilungen' });
    await flush();
    expect(navLabels(app.container)).toEqual(['Übersicht', 'Personen', 'Struktur']);
    expect(main(app.container).querySelector('[data-structure-tabs]')).toBeNull();
    await click(app.container.querySelector('nav a[href="/verwaltung"]'));
    await flush();
    expect(main(app.container).querySelector('a[href="/verwaltung/gruppen"]')).toBeNull();

    const direct = await renderMembersApp({ path: PATH });
    await flush();
    expect(direct.container.querySelector('[data-forbidden]')).not.toBeNull();
    expect(mock.mock.calls.map(([u]) => String(u)).filter((u) => u.startsWith('/api/v1/groups'))).toEqual([]);
  });

  it('with core.groups.read alone "Struktur" leads to the groups', async () => {
    stubGroupsApi({ groups: [TRAINERS], rights: rightsOnly('core.groups.read') });
    const app = await renderMembersApp({ path: '/verwaltung' });
    await flush();
    expect(app.container.querySelector('nav a[href="/verwaltung/gruppen"]')?.textContent).toBe('Struktur');
  });
});

describe('groups page', () => {
  it('lists name, kind and the members today, linked to the member list by id', async () => {
    stubGroupsApi({ groups: [YOUTH, TRAINERS], entries: { [TRAINERS.id]: [anna.id] }, ruleMembers: { [YOUTH.id]: [anna.id, bert.id] }, members: [anna, bert] });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    const items = [...main(app.container).querySelectorAll('[data-group]')];
    expect(items.map((li) => li.querySelector('h2')?.textContent)).toEqual(['Jugend Fußball', 'Übungsleiter']);
    expect(items[0]!.textContent).toContain('nach Regel');
    expect(items[1]!.textContent).toContain('von Hand');
    const link = items[0]!.querySelector<HTMLAnchorElement>('a[aria-label="2 Mitglieder in Jugend Fußball in der Mitgliederliste anzeigen"]')!;
    expect(link.textContent).toBe('2 Mitglieder');
    expect(link.getAttribute('href')).toBe(`/verwaltung/personen?gruppe=${YOUTH.id}`);
    expect(items[1]!.querySelector('h2 a')?.getAttribute('href')).toBe(`${PATH}/${TRAINERS.id}`);
    expect(main(app.container).querySelector('a[href*="Jugend"]')).toBeNull();
  });

  it('reads only without core.groups.write', async () => {
    stubGroupsApi({ groups: [TRAINERS], rights: rightsOnly('core.members.read', 'core.groups.read') });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    expect(main(app.container).querySelector('[aria-label^="Aktionen"]')).toBeNull();
    expect(app.text()).not.toContain('Neue Gruppe');
  });

  it('creates a group by hand, adds and removes members, and the list shows count and kind', async () => {
    const { mock } = stubGroupsApi({ members: [anna, bert] });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await click(byText(main(app.container), 'button', 'Neue Gruppe'));
    let dialog = openDialog();
    expect(document.activeElement).toBe(dialog.querySelector('input[name="name"]'));
    await type(dialog.querySelector('input[name="name"]'), 'Übungsleiter Jugend');
    expect(dialog.querySelector<HTMLInputElement>('input[name="key"]')!.value).toBe('uebungsleiter-jugend');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    const id = groupId(700);
    expect(app.current().pathname).toBe(`${PATH}/${id}`);
    expect(main(app.container).querySelector('h1')?.textContent).toBe('Übungsleiter Jugend');
    expect(app.text()).toContain('Übungsleiter Jugend ist angelegt.');
    expect(document.title).not.toContain('Übungsleiter');
    // The notice takes the name from the API; the router state has the id only.
    expect(states(app)).toContain(id);
    expect(states(app)).not.toContain('Übungsleiter');

    // Add Bert through the search.
    await click(byText(main(app.container), 'button', 'Mitglied hinzufügen'));
    await flush();
    dialog = openDialog();
    await type(dialog.querySelector('input[name="member_search"]'), 'bec');
    const results = [...dialog.querySelectorAll('[data-member-picker] li button')];
    expect(results.map((b) => b.textContent)).toEqual(['Becker, Bert']);
    await click(results[0]!);
    await flush();
    expect(app.text()).toContain('Becker, Bert ist jetzt in der Gruppe.');
    // And Anna.
    await click(byText(main(app.container), 'button', 'Mitglied hinzufügen'));
    await flush();
    dialog = openDialog();
    expect([...dialog.querySelectorAll('[data-member-picker] li button')].map((b) => b.textContent)).toEqual(['Abel, Anna']);
    await click(dialog.querySelector('[data-member-picker] li button'));
    await flush();
    const rows = () => [...main(app.container).querySelectorAll('[data-group-members] li')];
    expect(rows().map((li) => li.querySelector('a')?.textContent)).toEqual(['Abel, Anna', 'Becker, Bert']);
    expect(rows()[0]!.textContent).toContain('von Hand');

    await click(byText(rows()[0]!, 'button', 'Entfernen'));
    await flush();
    expect(rows().map((li) => li.querySelector('a')?.textContent)).toEqual(['Becker, Bert']);

    await click(byText(main(app.container), 'a', 'Alle Gruppen'));
    await flush();
    const item = main(app.container).querySelector('[data-group]')!;
    expect(item.textContent).toContain('von Hand');
    expect(item.textContent).toContain('1 Mitglied');
    expect(writes(mock)).toEqual([
      'POST /api/v1/groups {"name":"Übungsleiter Jugend","kind":"manual","key":"uebungsleiter-jugend"}',
      `POST /api/v1/groups/${id}/members {"member_id":"${bert.id}"}`,
      `POST /api/v1/groups/${id}/members {"member_id":"${anna.id}"}`,
      `DELETE /api/v1/groups/${id}/members/${anna.id}`,
    ]);
  });

  it('names a taken name at the field and keeps the dialog open', async () => {
    stubGroupsApi({ groups: [TRAINERS] });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await click(byText(main(app.container), 'button', 'Neue Gruppe'));
    const dialog = openDialog();
    await type(dialog.querySelector('input[name="name"]'), 'übungsleiter');
    // The key suggestion skips the taken one.
    expect(dialog.querySelector<HTMLInputElement>('input[name="key"]')!.value).toBe('uebungsleiter');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(dialog.open).toBe(true);
    expect(dialog.textContent).toContain('Eine Gruppe mit diesem Namen gibt es schon.');
    expect(dialog.querySelector('input[name="name"]')?.getAttribute('aria-invalid')).toBe('true');
  });

  it('checks the key in the browser before asking the core', async () => {
    const { mock } = stubGroupsApi();
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await click(byText(main(app.container), 'button', 'Neue Gruppe'));
    const dialog = openDialog();
    await type(dialog.querySelector('input[name="name"]'), 'Vorstand');
    await type(dialog.querySelector('input[name="key"]'), 'Vor Stand');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(dialog.textContent).toContain('Der Schlüssel darf nur Kleinbuchstaben a–z, Ziffern und Bindestriche enthalten.');
    expect(dialog.querySelector('details')?.open).toBe(true);
    expect(writes(mock)).toEqual([]);
  });

  it('hands "By rule" to the assistant with the name, which suggests the key again', async () => {
    stubGroupsApi({ departments: [dept(1, 'Fußball')] });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await click(byText(main(app.container), 'button', 'Neue Gruppe'));
    const dialog = openDialog();
    await type(dialog.querySelector('input[name="name"]'), 'Jugend Fußball');
    await click(dialog.querySelector('input[value="rule"]'));
    expect(dialog.querySelector('button[type="submit"]')?.textContent).toBe('Weiter zur Regel');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(app.current().pathname).toBe(`${PATH}/assistent`);
    expect(main(app.container).querySelector('h1')?.textContent).toBe('Nach welcher Regel?');
    // Name and key stay out of the address and the router state; the name is handed over once.
    expect(app.current().search).toBe('');
    expect(states(app)).toContain('"start":{"kind":"rule"}');
    expect(states(app)).not.toContain('key');
    expect(states(app)).not.toMatch(/jugend/i);
    expect(handedOverGroupName()).toBe('');
    await click(byText(main(app.container), 'button', 'Zurück'));
    const field = (name: string) => main(app.container).querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
    expect(field('name').value).toBe('Jugend Fußball');
    expect(field('key').value).toBe('jugend-fussball');
    await type(field('name'), 'Jugend Handball');
    expect(field('key').value).toBe('jugend-handball');
  });

  it('renames with name and key, and deletes after asking with Cancel focused', async () => {
    const { mock } = stubGroupsApi({ groups: [TRAINERS] });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    let menu = await menuOf(app.container, 'Aktionen für Übungsleiter');
    await click(byText(menu, '[role="menuitem"]', 'Umbenennen'));
    let dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Übungsleiter umbenennen');
    expect(dialog.querySelector<HTMLInputElement>('input[name="name"]')!.value).toBe('Übungsleiter');
    await type(dialog.querySelector('input[name="name"]'), 'Trainerteam');
    // The key stays until asked for a new suggestion.
    expect(dialog.querySelector<HTMLInputElement>('input[name="key"]')!.value).toBe('übungsleiter');
    await click(byText(dialog, 'button', 'Schlüssel aus dem Namen vorschlagen'));
    expect(dialog.querySelector<HTMLInputElement>('input[name="key"]')!.value).toBe('trainerteam');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(app.text()).toContain('Gespeichert.');
    expect(main(app.container).querySelector('[data-group] h2')?.textContent).toBe('Trainerteam');

    menu = await menuOf(app.container, 'Aktionen für Trainerteam');
    await click(byText(menu, '[role="menuitem"]', 'Löschen'));
    dialog = openDialog();
    expect(dialog.getAttribute('role')).toBe('alertdialog');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(app.text()).toContain('Gruppe gelöscht.');
    expect(app.text()).not.toContain('Trainerteam');
    expect(main(app.container).querySelector('[data-group]')).toBeNull();
    expect(writes(mock)).toEqual([
      `PATCH /api/v1/groups/${TRAINERS.id} {"name":"Trainerteam","key":"trainerteam"}`,
      `DELETE /api/v1/groups/${TRAINERS.id}`,
    ]);
  });
});

describe('the hint for the assistant', () => {
  it('shows on the empty page: "Später" comes back next time, "Jetzt nicht" stays away in this browser', async () => {
    stubGroupsApi();
    let app = await renderMembersApp({ path: PATH });
    await flush();
    const hint = () => main(app.container).querySelector('[data-groups-wizard-hint]');
    expect(hint()?.querySelector('a')?.getAttribute('href')).toBe(`${PATH}/assistent`);
    await click(byText(hint()!, 'button', 'Später'));
    expect(hint()).toBeNull();
    expect(window.localStorage.getItem(WIZARD_STORAGE_KEY)).toBe('later');

    app = await renderMembersApp({ path: PATH });
    await flush();
    await click(byText(hint()!, 'button', 'Jetzt nicht'));
    expect(hint()).toBeNull();
    expect(window.localStorage.getItem(WIZARD_STORAGE_KEY)).toBe('dismissed');

    app = await renderMembersApp({ path: PATH });
    await flush();
    expect(hint()).toBeNull();
    // The menu of the page starts it again.
    const menu = await menuOf(app.container, 'Weitere Aktionen zu Gruppen');
    await click(byText(menu, '[role="menuitem"]', 'Gruppen einrichten'));
    await flush();
    expect(main(app.container).querySelector('h1')?.textContent).toBe('Wofür braucht ihr Gruppen?');
  });

  it('stays away without core.groups.write and on a page with groups', async () => {
    stubGroupsApi({ rights: rightsOnly('core.members.read', 'core.groups.read') });
    let app = await renderMembersApp({ path: PATH });
    await flush();
    expect(main(app.container).querySelector('[data-groups-wizard-hint]')).toBeNull();
    expect(app.text()).toContain('Der Verein hat noch keine Gruppen.');
    stubGroupsApi({ groups: [TRAINERS] });
    app = await renderMembersApp({ path: PATH });
    await flush();
    expect(main(app.container).querySelector('[data-groups-wizard-hint]')).toBeNull();
    // With groups the menu says the assistant makes one more.
    const menu = await menuOf(app.container, 'Weitere Aktionen zu Gruppen');
    expect([...menu.querySelectorAll('[role="menuitem"]')].map((i) => i.textContent)).toEqual(['Weitere Gruppe mit Assistent anlegen']);
  });

  it('says it in English', async () => {
    stubGroupsApi({ groups: [TRAINERS] });
    const app = await renderMembersApp({ path: PATH, language: 'en' });
    await flush();
    expect(main(app.container).querySelector('h1')?.textContent).toBe('Groups');
    expect(main(app.container).querySelector('[data-group]')?.textContent).toContain('by hand');
    await act(async () => undefined);
  });
});
