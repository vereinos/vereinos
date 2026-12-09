import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { click, expectForbidden, flush, jsonResponse } from '@/test/render';
import { apiMember, byText, renderMembersApp, requests, type } from '@/test/members';
import { dept, deptId, stubDepartmentsApi, writes, type Answer, type ApiMembership } from '@/test/departments';

// A department leader who writes members within a scope (part 4-iv): reads
// Fußball (with Jugend) and Tennis, writes only Fußball (with Jugend).

const FB = deptId(1);
const JUGEND = deptId(2);
const TENNIS = deptId(3);
const TREE = [dept(1, 'Fußball', null, ['Aktive', 'Passive']), dept(2, 'Jugend', 1, ['Jugend']), dept(3, 'Tennis')];
const LEADER = {
  admin: false,
  rights: [],
  scoped: { 'core.members.read': [FB, JUGEND, TENNIS], 'core.members.write': [FB, JUGEND] },
};
const READER = { admin: false, rights: [], scoped: { 'core.members.read': [FB, JUGEND] } };
const CLUB_READER = { admin: false, rights: ['core.members.read'] };
const FRITZ = apiMember('Fritz', 'Fuß', { email: 'fritz@example.org', editable: true });
const BODO = apiMember('Bodo', 'Ball', { editable: false });
const IN_FB: ApiMembership = { id: deptId(900), department_id: FB, fee_type_id: deptId(101), started_on: '2024-01-01', ended_on: null, status: 'current' };

/** What the core answers only club-wide: the page must not ask for it within a scope. */
function clubWideOnly(method: string, path: string): boolean {
  return (
    /^\/api\/v1\/(groups|accounts|roles|data-export|erasures|inbox|clubexport|export|club\/)/.test(path) ||
    path.endsWith('/erase-preview') ||
    path.endsWith('/leave') ||
    path === '/api/v1/members/next-number' ||
    (method === 'GET' && path === '/api/v1/members/fields/wizard')
  );
}

async function open(path: string, rights: unknown = LEADER, fail?: (method: string, path: string, body: Record<string, unknown>) => Answer) {
  const refused: string[] = [];
  const stub = stubDepartmentsApi({
    departments: TREE,
    members: [FRITZ, BODO],
    memberships: { [FRITZ.id]: [IN_FB], [BODO.id]: [{ ...IN_FB, id: deptId(901) }] },
    rights,
    fail: (method, p, b) => {
      if (clubWideOnly(method, p)) {
        refused.push(`${method} ${p}`);
        return jsonResponse({ error: 'forbidden' }, 403);
      }
      return fail?.(method, p, b);
    },
  });
  const app = await renderMembersApp({ path });
  await flush();
  return { ...stub, app, refused };
}

const main = (c: HTMLElement) => c.querySelector('main')!;
const options = (select: HTMLSelectElement | null) => [...(select?.options ?? [])].map((o) => o.textContent);

async function choose(select: HTMLSelectElement | null, value: string) {
  if (!select) throw new Error('select not found');
  await act(async () => {
    select.value = value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

function openDialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

describe('list and route "new member" within a scope', () => {
  it('offers "Person einrichten" to whoever writes within a scope and opens the page', async () => {
    const { app } = await open('/verwaltung/personen');
    const link = main(app.container).querySelector<HTMLAnchorElement>('a[href="/verwaltung/personen/neu"]');
    expect(link?.textContent).toContain('Person einrichten');
    await click(link);
    await flush();
    expect(main(app.container).querySelector('[data-forbidden]')).toBeNull();
    expect(main(app.container).querySelector('form')).not.toBeNull();
  });

  it.each([
    { who: 'reading within a scope', rights: READER },
    { who: 'reading club-wide', rights: CLUB_READER },
  ])('keeps the button and the page closed for whoever is $who only', async ({ rights }) => {
    const { app } = await open('/verwaltung/personen', rights);
    expect(main(app.container).querySelector('a[href="/verwaltung/personen/neu"]')).toBeNull();
  });

  it.each([
    { who: 'reading within a scope', rights: READER },
    { who: 'reading club-wide', rights: CLUB_READER },
  ])('answers the page "new member" with Forbidden for whoever is $who only', async ({ rights }) => {
    const { app } = await open('/verwaltung/personen/neu', rights);
    expectForbidden(app.container);
  });
});

describe('a member within the write scope', () => {
  it('edits a member it may change and loads nothing club-wide', async () => {
    const { app, mock, refused } = await open(`/verwaltung/personen/${FRITZ.id}`);
    const page = main(app.container);
    const form = page.querySelector('form')!;
    expect(page.querySelector('[data-member-read-only]')).toBeNull();
    await type(form.querySelector('input[name="given_name"]'), 'Fred');
    await click(form.querySelector('button[type="submit"]'));
    await flush();
    expect(writes(mock)).toEqual([`PATCH /api/v1/members/${FRITZ.id} {"given_name":"Fred"}`]);
    expect(page.textContent).toContain('Änderungen gespeichert.');
    // Still the form after saving.
    expect(page.querySelector('form input[name="given_name"]')).not.toBeNull();
    for (const text of ['Austritt eintragen', 'Gruppen', 'Zugang', 'Digitale Zustellung', 'Auskunft', 'Löschen auf Antrag']) {
      expect(page.textContent).not.toContain(text);
    }
    expect(page.querySelector('[data-delivery-section], [data-export-section]')).toBeNull();
    expect(requests(mock).filter((r) => /groups|accounts|roles|inbox|data-export|erase|leave|next-number/.test(r))).toEqual([]);
    expect(refused).toEqual([]);
  });

  it('shows a member it may not change read only, without a reason', async () => {
    const { app, refused } = await open(`/verwaltung/personen/${BODO.id}`);
    const page = main(app.container);
    expect(page.querySelector('input')).toBeNull();
    expect(page.querySelector('[data-member-read-only]')?.textContent).toContain(
      'Ändern kann hier nur jemand mit dem Recht für den ganzen Verein.',
    );
    expect(page.textContent).not.toMatch(/Zugang\b|andere Abteilung/);
    // The note stands at the top of the section, before the list.
    const section = page.querySelector('[data-member-read-only]')!;
    const note = section.querySelector('[role="note"]')!;
    expect(note.textContent).toBe('Ändern kann hier nur jemand mit dem Recht für den ganzen Verein.');
    expect(note.classList.contains('text-body-medium')).toBe(true);
    expect(section.firstElementChild).toBe(note);
    expect(note.compareDocumentPosition(section.querySelector('dl')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(page.querySelector('a[href="/hilfe/abteilungen#abteilungsleitung"]')).not.toBeNull();
    // No buttons to change memberships either.
    expect([...page.querySelectorAll('[data-departments-section] button')]).toEqual([]);
    expect(refused).toEqual([]);
  });

  it.each([
    { body: { error: 'forbidden' }, text: 'Ändern kann hier nur jemand mit dem Recht für den ganzen Verein.' },
    {
      body: { error: 'forbidden', rights: ['core.members.birthdate'] },
      text: 'Ein früheres Eintrittsdatum kann nur eintragen, wer auch Geburtsdaten sehen darf.',
    },
  ])('says who can change it when saving is refused ($body)', async ({ body, text }) => {
    const { app } = await open(`/verwaltung/personen/${FRITZ.id}`, LEADER, (method) =>
      method === 'PATCH' ? jsonResponse(body, 403) : undefined,
    );
    const form = main(app.container).querySelector('form')!;
    await type(form.querySelector('input[name="joined_on"]'), '2019-01-01');
    await click(form.querySelector('button[type="submit"]'));
    await flush();
    expect(form.textContent).toContain(text);
  });

  it('adds, ends and changes the fee type of memberships, offering only departments of the write scope', async () => {
    const { app, mock } = await open(`/verwaltung/personen/${FRITZ.id}`);
    const section = main(app.container).querySelector<HTMLElement>('[data-departments-section]')!;
    await click(byText(section, 'button', 'Abteilung hinzufügen'));
    let dialog = openDialog();
    expect(options(dialog.querySelector('select[name="department_id"]'))).toEqual(['Abteilung wählen', 'Fußball', 'Fußball / Jugend']);
    await choose(dialog.querySelector('select[name="department_id"]'), JUGEND);
    await click(byText(dialog, 'button', 'Hinzufügen'));
    await flush();

    await click(section.querySelector<HTMLElement>(`[data-membership="${IN_FB.id}"]`)!.querySelector('button')!);
    dialog = openDialog();
    expect(dialog.textContent).toContain('Beitragsart wechseln');
    await click(byText(dialog, 'button', 'Wechseln'));
    await flush();

    await click(byText(section.querySelector<HTMLElement>(`[data-membership="${deptId(500)}"]`)!, 'button', 'Beenden'));
    await click(byText(openDialog(), 'button', 'Beenden'));
    await flush();

    const done = writes(mock);
    expect(done[0]).toMatch(new RegExp(`^POST /api/v1/members/${FRITZ.id}/departments \\{"department_id":"${JUGEND}"`));
    expect(done[1]).toMatch(new RegExp(`^POST /api/v1/members/${FRITZ.id}/departments/${IN_FB.id}/fee-change \\{"fee_type_id":"${deptId(102)}"`));
    expect(done[2]).toMatch(new RegExp(`^PATCH /api/v1/members/${FRITZ.id}/departments/${deptId(500)} \\{"ended_on":`));
  });

  it('shows no buttons to change memberships to whoever reads within a scope only', async () => {
    const { app } = await open(`/verwaltung/personen/${FRITZ.id}`, READER);
    const section = main(app.container).querySelector('[data-departments-section]')!;
    expect(section.textContent).toContain('Fußball');
    expect([...section.querySelectorAll('button')]).toEqual([]);
  });
});
