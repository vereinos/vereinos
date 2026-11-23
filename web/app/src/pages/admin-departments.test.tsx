import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, rightsOnly, unmountAll } from '@/test/render';
import { byText, renderMembersApp, type } from '@/test/members';
import { dept, deptId, stubDepartmentsApi, writes } from '@/test/departments';

const PATH = '/verwaltung/abteilungen';

/** Football (Adults, Children) with Youth below it, and Gym. */
const TREE = [dept(1, 'Fußball', null, ['Erwachsene', 'Kinder'], 12), dept(2, 'Jugend', 1, [], 3), dept(3, 'Turnen', null, [], 0)];

function main(root: HTMLElement) {
  return root.querySelector('main')!;
}

function openDialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

async function menuOf(root: HTMLElement, name: string) {
  await click(root.querySelector(`button[aria-label="Aktionen für ${name}"]`));
  return root.querySelector('[role="menu"]')!;
}

describe('departments page', () => {
  it('shows the tree with a heading per level, fee types as chips and the members linked', async () => {
    stubDepartmentsApi({ departments: TREE });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    const m = main(app.container);
    expect(m.querySelector('h1')?.textContent).toBe('Abteilungen');
    expect([...m.querySelectorAll('h2')].map((h) => h.textContent)).toEqual(['Fußball', 'Turnen']);
    expect([...m.querySelectorAll('h3')].map((h) => h.textContent)).toEqual(['Jugend']);
    expect(m.querySelector('[aria-label="Beitragsarten von Fußball"]')?.textContent).toBe('ErwachseneKinder');
    const link = m.querySelector<HTMLAnchorElement>('a[aria-label="12 Mitglieder in Fußball anzeigen"]')!;
    expect(link.textContent).toBe('12 Mitglieder');
    expect(link.getAttribute('href')).toBe(`/verwaltung/mitglieder?abteilung=${deptId(1)}&unter=0`);
  });

  it('adds a department and a sub-department', async () => {
    const { mock } = stubDepartmentsApi({ departments: TREE });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await click(byText(main(app.container), 'button', 'Abteilung anlegen'));
    let dialog = openDialog();
    expect(document.activeElement).toBe(dialog.querySelector('input'));
    await type(dialog.querySelector('input'), ' Tennis ');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(app.text()).toContain('Tennis ist angelegt.');
    expect(document.querySelector('dialog[open]')).toBeNull();

    const menu = await menuOf(app.container, 'Turnen');
    await click(byText(menu, '[role="menuitem"]', 'Unterabteilung anlegen'));
    dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Unterabteilung von Turnen anlegen');
    await type(dialog.querySelector('input'), 'Kinderturnen');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(writes(mock)).toEqual([
      'POST /api/v1/departments {"name":"Tennis","parent_id":null}',
      `POST /api/v1/departments {"name":"Kinderturnen","parent_id":"${deptId(3)}"}`,
    ]);
    expect([...main(app.container).querySelectorAll('h3')].map((h) => h.textContent)).toContain('Kinderturnen');
  });

  it('names the error of the core at the field and keeps the dialog open', async () => {
    stubDepartmentsApi({
      departments: TREE,
      fail: (method, path) =>
        method === 'POST' && path === '/api/v1/departments' ? jsonResponse({ error: 'exists', fields: { name: 'exists' } }, 409) : undefined,
    });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await click(byText(main(app.container), 'button', 'Abteilung anlegen'));
    const dialog = openDialog();
    await type(dialog.querySelector('input'), 'Turnen');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(dialog.open).toBe(true);
    expect(dialog.textContent).toContain('Diesen Namen gibt es hier schon.');
    expect(dialog.querySelector('input')?.getAttribute('aria-invalid')).toBe('true');
  });

  it('disables delete with the reason while a department is in use, and asks before deleting', async () => {
    const { mock } = stubDepartmentsApi({ departments: TREE });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    let menu = await menuOf(app.container, 'Fußball');
    const blocked = byText(menu, '[role="menuitem"]', 'Löschen');
    expect(blocked.getAttribute('aria-disabled')).toBe('true');
    expect(blocked.textContent).toContain('Geht nicht: Sie hat Unterabteilungen.');
    await click(blocked);
    expect(document.querySelector('dialog[open]')).toBeNull();
    await act(async () => menu.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })));

    menu = await menuOf(app.container, 'Turnen');
    await click(byText(menu, '[role="menuitem"]', 'Löschen'));
    const dialog = openDialog();
    expect(dialog.getAttribute('role')).toBe('alertdialog');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(writes(mock)).toEqual([`DELETE /api/v1/departments/${deptId(3)}`]);
    expect(app.text()).toContain('Turnen ist gelöscht.');
  });

  it('says when a group rule names the department', async () => {
    stubDepartmentsApi({
      departments: TREE,
      fail: (method) => (method === 'DELETE' ? jsonResponse({ error: 'in_use', reason: 'group_rules' }, 409) : undefined),
    });
    for (const [language, menuLabel, del, text] of [
      ['de', 'Aktionen für Turnen', 'Löschen', 'Das geht nicht: Eine Gruppenregel nennt sie. Ändere zuerst die Regel der Gruppe.'],
      ['en', 'Actions for Turnen', 'Delete', 'Not possible: a group rule names it. Change the rule of the group first.'],
    ] as const) {
      const app = await renderMembersApp({ path: PATH, language });
      await flush();
      await click(app.container.querySelector(`button[aria-label="${menuLabel}"]`));
      await click(byText(app.container.querySelector('[role="menu"]')!, '[role="menuitem"]', del));
      await click(openDialog().querySelector('button[type="submit"]'));
      await flush();
      expect(openDialog().textContent).toContain(text);
      unmountAll();
    }
  });

  it('offers only valid places to move to', async () => {
    const { mock } = stubDepartmentsApi({ departments: TREE });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    const menu = await menuOf(app.container, 'Fußball');
    await click(byText(menu, '[role="menuitem"]', 'Verschieben'));
    const dialog = openDialog();
    const radios = [...dialog.querySelectorAll<HTMLInputElement>('input[type="radio"]')];
    // The reason is the description of a blocked radio, not part of its name.
    const name = (r: HTMLInputElement) =>
      r.hasAttribute('aria-labelledby')
        ? document.getElementById(r.getAttribute('aria-labelledby')!)?.textContent
        : [...(r.labels ?? [])].map((l) => l.textContent).join(' ');
    const description = (r: HTMLInputElement) => document.getElementById(r.getAttribute('aria-describedby') ?? '')?.textContent ?? '';
    expect(radios.map((r) => [name(r), description(r), r.disabled])).toEqual([
      ['Oberste Ebene', 'Hier ist sie jetzt.', true],
      ['Fußball', 'Sie selbst oder eine ihrer Unterabteilungen.', true],
      ['Fußball / Jugend', 'Sie selbst oder eine ihrer Unterabteilungen.', true],
      ['Turnen', '', false],
    ]);
    await click(radios[3]!);
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(writes(mock)).toEqual([`PATCH /api/v1/departments/${deptId(1)} {"parent_id":"${deptId(3)}"}`]);
  });

  it('renames and deletes a fee type from its chip', async () => {
    const { mock } = stubDepartmentsApi({ departments: TREE });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await click(main(app.container).querySelector('button[aria-label="Beitragsart Kinder bearbeiten"]'));
    let dialog = openDialog();
    await type(dialog.querySelector('input'), 'Jugendliche');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    await click(main(app.container).querySelector('button[aria-label="Beitragsart Erwachsene bearbeiten"]'));
    await click(byText(openDialog(), 'button', 'Beitragsart löschen'));
    dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Beitragsart Erwachsene löschen?');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(writes(mock)).toEqual([`PATCH /api/v1/fee-types/${deptId(102)} {"name":"Jugendliche"}`, `DELETE /api/v1/fee-types/${deptId(101)}`]);
  });

  it('shows the structure without menus to whoever may only read members', async () => {
    stubDepartmentsApi({ departments: TREE, rights: rightsOnly('core.members.read') });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    expect([...main(app.container).querySelectorAll('h2')].map((h) => h.textContent)).toEqual(['Fußball', 'Turnen']);
    expect(main(app.container).querySelector('[aria-haspopup="menu"]')).toBeNull();
    expect(app.text()).not.toContain('Abteilung anlegen');
  });

  it('offers the assistant on an empty club and from the menu of the page', async () => {
    stubDepartmentsApi();
    const app = await renderMembersApp({ path: PATH });
    await flush();
    expect(app.text()).toContain('Der Verein hat noch keine Abteilungen.');
    await click(main(app.container).querySelector('button[aria-label="Weitere Aktionen zu Abteilungen"]'));
    await click(byText(main(app.container), '[role="menuitem"]', 'Assistent „Abteilungen einrichten“ starten'));
    await flush();
    expect(app.current().pathname).toBe('/verwaltung/abteilungen/einrichten');
  });
});
