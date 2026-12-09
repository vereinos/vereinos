import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, rightsOnly } from '@/test/render';
import { apiMember, byText, renderMembersApp, rowNames, type } from '@/test/members';
import { dept, deptId, stubDepartmentsApi, writes, type ApiMembership } from '@/test/departments';
import { today, type Member } from '@/lib/members';
import { defaultStart } from './member-departments';

const anna = apiMember('Anna', 'Abel', { joined_on: '2020-01-01' });
const TREE = [dept(1, 'Fußball', null, ['Erwachsene', 'Kinder']), dept(2, 'Jugend', 1), dept(3, 'Turnen')];
const FOOTBALL: ApiMembership = {
  id: deptId(900),
  department_id: deptId(1),
  fee_type_id: deptId(101),
  started_on: '2021-04-01',
  ended_on: null,
  status: 'current',
};
const GYM_PAST: ApiMembership = {
  id: deptId(901),
  department_id: deptId(3),
  fee_type_id: null,
  started_on: '2020-01-01',
  ended_on: '2020-12-31',
  status: 'past',
};

function section(root: HTMLElement) {
  const s = root.querySelector<HTMLElement>('[data-departments-section]');
  if (!s) throw new Error('no departments section');
  return s;
}

function openDialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

async function choose(select: HTMLSelectElement | null, value: string) {
  if (!select) throw new Error('select not found');
  await act(async () => {
    select.value = value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

async function render(memberships: ApiMembership[] = [FOOTBALL, GYM_PAST], more: Parameters<typeof stubDepartmentsApi>[0] = {}) {
  const stub = stubDepartmentsApi({ departments: TREE, members: [anna], memberships: { [anna.id]: memberships }, ...more });
  const app = await renderMembersApp({ path: `/verwaltung/personen/${anna.id}` });
  await flush();
  return { ...stub, app };
}

describe('departments of a member', () => {
  it('lists current memberships before past ones, with path, fee type and period', async () => {
    const { app } = await render();
    const items = [...section(app.container).querySelectorAll('li')];
    expect(items.map((li) => li.querySelector('h4')?.textContent)).toEqual(['Fußball', 'Turnen']);
    expect(items[0]!.textContent).toContain('aktuell');
    expect(items[0]!.textContent).toContain('Beitragsart Erwachsene · seit 01.04.2021');
    expect(items[1]!.textContent).toContain('beendet');
    expect(items[1]!.textContent).toContain('Keine Beitragsart · 01.01.2020 bis 31.12.2020');
    // A past membership can be corrected or deleted, not changed or ended.
    expect([...items[1]!.querySelectorAll('button')].map((b) => b.textContent)).toEqual(['Korrigieren', 'Löschen']);
  });

  it('adds a department with the only fee type preselected', async () => {
    const { app, mock } = await render([]);
    expect(section(app.container).textContent).toContain('Das Mitglied ist in keiner Abteilung.');
    await click(byText(section(app.container), 'button', 'Abteilung hinzufügen'));
    const dialog = openDialog();
    await choose(dialog.querySelector('select[name="department_id"]'), deptId(1));
    // Two fee types: nothing preselected.
    expect(dialog.querySelector<HTMLSelectElement>('select[name="fee_type_id"]')?.value).toBe('');
    await choose(dialog.querySelector('select[name="fee_type_id"]'), deptId(102));
    await type(dialog.querySelector('input[name="started_on"]'), '2024-02-01');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(writes(mock)).toEqual([
      `POST /api/v1/members/${anna.id}/departments {"department_id":"${deptId(1)}","fee_type_id":"${deptId(102)}","started_on":"2024-02-01"}`,
    ]);
    expect(section(app.container).textContent).toContain('Die Abteilung ist eingetragen.');
    expect(section(app.container).querySelector('h4')?.textContent).toBe('Fußball');
  });

  it('shows an error code of the core as a sentence', async () => {
    const { app } = await render([], {
      fail: (method) => (method === 'POST' ? jsonResponse({ error: 'invalid', fields: { started_on: 'before_joined' } }, 400) : undefined),
    });
    await click(byText(section(app.container), 'button', 'Abteilung hinzufügen'));
    const dialog = openDialog();
    await choose(dialog.querySelector('select[name="department_id"]'), deptId(3));
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(dialog.open).toBe(true);
    expect(dialog.textContent).toContain('Der Beginn liegt vor dem Eintritt in den Verein.');
  });

  it('changes the fee type from a day on', async () => {
    const { app, mock } = await render();
    const item = section(app.container).querySelector('li')!;
    await click(byText(item, 'button', 'Beitragsart wechseln'));
    const dialog = openDialog();
    // The only other fee type is preselected.
    expect(dialog.querySelector<HTMLSelectElement>('select[name="fee_type_id"]')?.value).toBe(deptId(102));
    await type(dialog.querySelector('input[name="on"]'), '2027-01-01');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(writes(mock)).toEqual([
      `POST /api/v1/members/${anna.id}/departments/${FOOTBALL.id}/fee-change {"fee_type_id":"${deptId(102)}","on":"2027-01-01"}`,
    ]);
    expect(section(app.container).textContent).toContain('Die Beitragsart ist gewechselt.');
  });

  it('ends and corrects a membership', async () => {
    const { app, mock } = await render();
    await click(byText(section(app.container).querySelector('li')!, 'button', 'Beenden'));
    let dialog = openDialog();
    expect(dialog.querySelector<HTMLInputElement>('input[name="ended_on"]')?.value).toBe(today());
    await type(dialog.querySelector('input[name="ended_on"]'), '2026-06-30');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    const turnen = [...section(app.container).querySelectorAll('li')].find((li) => li.textContent?.includes('Turnen'))!;
    await click(byText(turnen, 'button', 'Korrigieren'));
    dialog = openDialog();
    await type(dialog.querySelector('input[name="started_on"]'), '2020-02-01');
    await type(dialog.querySelector('input[name="ended_on"]'), '');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(writes(mock)).toEqual([
      `PATCH /api/v1/members/${anna.id}/departments/${FOOTBALL.id} {"ended_on":"2026-06-30"}`,
      `PATCH /api/v1/members/${anna.id}/departments/${GYM_PAST.id} {"started_on":"2020-02-01","ended_on":null}`,
    ]);
  });

  it('asks before deleting an entry, with Cancel focused', async () => {
    const { app, mock } = await render();
    await click(byText(section(app.container).querySelector('li')!, 'button', 'Löschen'));
    let dialog = openDialog();
    expect(dialog.getAttribute('role')).toBe('alertdialog');
    expect(dialog.textContent).toContain('Nur für einen Eintrag, der nie hätte entstehen sollen.');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(document.activeElement);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(writes(mock)).toEqual([]);

    await click(byText(section(app.container).querySelector('li')!, 'button', 'Löschen'));
    dialog = openDialog();
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(writes(mock)).toEqual([`DELETE /api/v1/members/${anna.id}/departments/${FOOTBALL.id}`]);
    expect(section(app.container).textContent).toContain('Die Zugehörigkeit ist gelöscht.');
  });

  it('only shows them to whoever may read but not write members', async () => {
    const { app } = await render(undefined, { rights: rightsOnly('core.members.read') });
    expect(section(app.container).querySelectorAll('li')).toHaveLength(2);
    expect(section(app.container).querySelector('button')).toBeNull();
  });

  it('stays away while the club has no departments', async () => {
    stubDepartmentsApi({ members: [anna] });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${anna.id}` });
    await flush();
    expect(app.container.querySelector('[data-departments-section]')).toBeNull();
  });
});

describe('defaultStart', () => {
  it('is today, or the joining day while it lies ahead', () => {
    const m = { joinedOn: '2026-05-01' } as Member;
    expect(defaultStart(m, '2026-11-16')).toBe('2026-11-16');
    expect(defaultStart(m, '2026-04-01')).toBe('2026-05-01');
  });
});

describe('member list and new member', () => {
  it('filters the list by department, with sub-departments unless unchecked, in the browser', async () => {
    // Departments come with the list (include=departments): no request per filter.
    const abel = apiMember('Anna', 'Abel', { departments: [deptId(1)] });
    const bert = apiMember('Bert', 'Becker', { departments: [deptId(2)] });
    const carl = apiMember('Carl', 'Cramer');
    const { mock } = stubDepartmentsApi({ departments: TREE, members: [abel, bert, carl] });
    const app = await renderMembersApp({ path: `/verwaltung/personen?abteilung=${deptId(1)}` });
    await flush();
    expect(rowNames(app.container)).toEqual(['Abel, Anna', 'Becker, Bert']);
    const select = app.container.querySelector<HTMLSelectElement>('main select[name="department"]')!;
    expect([...select.options].map((o) => o.textContent)).toEqual(['Alle Abteilungen', 'Fußball', 'Fußball / Jugend', 'Turnen']);
    const subtree = byText(app.container.querySelector('main')!, 'label', 'Mit Unterabteilungen').querySelector('input')!;
    expect(subtree.checked).toBe(true);
    await click(subtree);
    await flush();
    expect(app.current().search).toBe(`?abteilung=${deptId(1)}&unter=0`);
    expect(rowNames(app.container)).toEqual(['Abel, Anna']);
    await choose(select, deptId(3));
    await flush();
    expect(rowNames(app.container)).toEqual([]);
    expect(app.text()).toContain('Keine Person passt zu Suche und Filter.');
    await choose(select, '');
    await flush();
    expect(app.current().search).toBe('');
    expect(rowNames(app.container)).toHaveLength(3);
    const lists = mock.mock.calls.map(([u]) => String(u)).filter((u) => u.startsWith('/api/v1/members?'));
    expect(lists).toEqual(['/api/v1/members?status=all&include=departments&limit=500&offset=0']);
  });

  it('sends the department of a new member with the same request, from the joining day', async () => {
    const { mock } = stubDepartmentsApi({ departments: [dept(3, 'Turnen', null, ['Erwachsene'])] });
    const app = await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    const form = app.container.querySelector('main form')!;
    expect(byText(form, 'label', 'Abteilung (freiwillig)')).toBeTruthy();
    await type(form.querySelector('input[name="given_name"]'), 'Dora');
    await type(form.querySelector('input[name="family_name"]'), 'Dahl');
    await type(form.querySelector('input[name="joined_on"]'), '2026-03-01');
    await choose(form.querySelector('select[name="department_id"]'), deptId(3));
    // The only fee type is preselected.
    expect(form.querySelector<HTMLSelectElement>('select[name="fee_type_id"]')?.value).toBe(deptId(301));
    await click(form.querySelector('button[type="submit"]'));
    await flush();
    expect(writes(mock)).toEqual([
      `POST /api/v1/members {"given_name":"Dora","family_name":"Dahl","joined_on":"2026-03-01","department_id":"${deptId(3)}","fee_type_id":"${deptId(301)}"}`,
    ]);
    expect(app.current().pathname).toMatch(/^\/verwaltung\/personen\/[0-9a-f-]{36}$/);
  });

  it('creates a member without a department club-wide, and shows a refused department at the field', async () => {
    const { mock } = stubDepartmentsApi({
      departments: [dept(3, 'Turnen')],
      fail: (method, path, b) =>
        method === 'POST' && path === '/api/v1/members' && b.department_id
          ? jsonResponse({ error: 'invalid', fields: { department_id: 'unknown' } }, 400)
          : undefined,
    });
    const app = await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    const form = app.container.querySelector('main form')!;
    await type(form.querySelector('input[name="given_name"]'), 'Dora');
    await type(form.querySelector('input[name="family_name"]'), 'Dahl');
    await choose(form.querySelector('select[name="department_id"]'), deptId(3));
    await click(form.querySelector('button[type="submit"]'));
    await flush();
    const select = form.querySelector<HTMLSelectElement>('select[name="department_id"]')!;
    expect(select.getAttribute('aria-invalid')).toBe('true');
    expect(document.getElementById(select.getAttribute('aria-describedby')!)?.textContent).toBe('Das gibt es nicht mehr. Lade die Seite neu.');
    expect(document.activeElement).toBe(select);
    expect(app.current().pathname).toBe('/verwaltung/personen/neu');

    await choose(select, '');
    expect(select.hasAttribute('aria-invalid')).toBe(false);
    await click(form.querySelector('button[type="submit"]'));
    await flush();
    const posts = writes(mock);
    expect(posts).toHaveLength(2);
    expect(posts[1]).not.toContain('department_id');
    expect(posts.some((p) => p.includes('/departments'))).toBe(false);
    expect(app.current().pathname).toMatch(/^\/verwaltung\/personen\/[0-9a-f-]{36}$/);
  });
});
