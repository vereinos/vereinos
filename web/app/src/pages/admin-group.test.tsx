import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, rightsOnly, until } from '@/test/render';
import { apiMember, byText, renderMembersApp } from '@/test/members';
import { dept, deptId, writes } from '@/test/departments';
import { manualGroup, ruleGroup, stubGroupsApi } from '@/test/groups';
import { PREVIEW_DELAY_MS } from '@/components/group-rule-editor';
import { MAX_RULE_LINES } from '@/lib/groups';

const PATH = '/verwaltung/gruppen';
const anna = apiMember('Anna', 'Abel');
const bert = apiMember('Bert', 'Becker');
const carl = apiMember('Carl', 'Cramer');
/** Football (Adults, Children) with Youth below it, and Gym. */
const TREE = [dept(1, 'Fußball', null, ['Erwachsene', 'Kinder']), dept(2, 'Jugend', 1), dept(3, 'Turnen')];
const YOUTH = ruleGroup(2, 'Jugend Fußball', [{ department_id: deptId(2), subtree: false, fee_type_id: null }]);

const main = (root: HTMLElement) => root.querySelector('main')!;

async function choose(select: HTMLSelectElement | null | undefined, value: string) {
  if (!select) throw new Error('select not found');
  await act(async () => {
    select.value = value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

/** Waits until the preview has asked the core. */
async function settle() {
  await act(async () => new Promise((r) => setTimeout(r, PREVIEW_DELAY_MS + 20)));
  await flush();
}

const lines = (root: HTMLElement) => [...root.querySelectorAll<HTMLElement>('[data-rule-line]')];
const preview = (root: HTMLElement) => root.querySelector('[data-rule-preview]')?.textContent;

/**
 * The preview of the fake: football with sub-departments has Anna and
 * Bert, the fee type Children of football Carl; together all three.
 */
function count(rule: unknown[]): number {
  const ids = new Set<string>();
  for (const l of rule as { department_id: string; subtree: boolean; fee_type_id: string | null }[]) {
    if (l.department_id === deptId(1) && l.subtree) ['a', 'b'].forEach((x) => ids.add(x));
    if (l.department_id === deptId(1) && l.fee_type_id === deptId(102)) ids.add('c');
    if (l.department_id === deptId(2)) ids.add('b');
  }
  return ids.size;
}

describe('a rule group', () => {
  it('edits the rule with the tree, the preview and saving, and the count afterwards agrees', async () => {
    const { mock, groupsDb } = stubGroupsApi({
      groups: [YOUTH],
      departments: TREE,
      members: [anna, bert, carl],
      ruleMembers: { [YOUTH.id]: [bert.id] },
      preview: count,
    });
    const app = await renderMembersApp({ path: `${PATH}/${YOUTH.id}` });
    await flush();
    const m = main(app.container);
    expect(m.querySelector('h1')?.textContent).toBe('Jugend Fußball');
    expect(m.textContent).toContain('nach Regel');
    expect(document.title).not.toContain('Jugend Fußball');

    // The tree as an indented list: the path names a sub-department.
    const department = lines(m)[0]!.querySelector<HTMLSelectElement>('select[name="rule_1_department"]')!;
    expect([...department.options].map((o) => o.textContent)).toEqual(['Abteilung wählen', 'Fußball', ' Fußball / Jugend', 'Turnen']);
    expect(department.value).toBe(deptId(2));
    await settle();
    expect(preview(m)).toBe('Wirkt heute für 1 Mitglied.');

    // Line 1: football with sub-departments; the fee type is disabled then.
    await choose(department, deptId(1));
    const fee = () => lines(m)[0]!.querySelector<HTMLSelectElement>('select[name="rule_1_fee_type"]')!;
    expect(fee().disabled).toBe(false);
    expect([...fee().options].map((o) => o.textContent)).toEqual(['Alle Beitragsarten', 'Erwachsene', 'Kinder']);
    await choose(fee(), deptId(101));
    await click(lines(m)[0]!.querySelector('input[name="rule_1_subtree"]'));
    expect(fee().disabled).toBe(true);
    expect(fee().value).toBe('');
    expect(lines(m)[0]!.textContent).toContain('Nur ohne Unterabteilungen wählbar.');

    // Line 2: football with the fee type Children.
    await click(byText(m, 'button', 'Zeile hinzufügen'));
    expect(document.activeElement).toBe(lines(m)[1]!.querySelector('select'));
    expect(preview(m)).toContain('Wähle in jeder Zeile eine Abteilung');
    await choose(lines(m)[1]!.querySelector<HTMLSelectElement>('select[name="rule_2_department"]'), deptId(1));
    await choose(lines(m)[1]!.querySelector<HTMLSelectElement>('select[name="rule_2_fee_type"]'), deptId(102));
    expect(preview(m)).toBe('Wird berechnet …');
    await settle();
    expect(preview(m)).toBe('Wirkt heute für 3 Mitglieder.');
    const previews = mock.mock.calls.filter(([u]) => String(u) === '/api/v1/groups/preview');
    // Debounced: one request per resting state, not one per change.
    expect(previews).toHaveLength(2);

    // Saving: the core then counts what the preview said.
    groupsDb.ruleMembers[YOUTH.id] = [anna.id, bert.id, carl.id];
    await click(byText(m, 'button', 'Regel speichern'));
    await flush();
    expect(app.text()).toContain('Die Regel ist gespeichert.');
    // The previews wrote nothing; the save is the only change.
    expect(writes(mock).filter((w) => !w.startsWith('POST /api/v1/groups/preview '))).toEqual([
      `PATCH /api/v1/groups/${YOUTH.id} {"rule":[{"department_id":"${deptId(1)}","subtree":true,"fee_type_id":null},{"department_id":"${deptId(1)}","subtree":false,"fee_type_id":"${deptId(102)}"}]}`,
    ]);
    expect(m.querySelector('[data-group-members] h2')?.textContent).toBe('3 Mitglieder heute');
    await settle();
    expect(preview(m)).toBe('Wirkt heute für 3 Mitglieder.');
    // Members of a rule group come from the rule: no remove, no add.
    expect(m.querySelector('[data-group-members]')!.textContent).toContain('aus Regel');
    expect(m.querySelector('[data-group-members] button')).toBeNull();
  });

  it(`stops at ${MAX_RULE_LINES} lines and says why`, async () => {
    // One line short of the limit from the start: a single click reaches it (19 clicks drew the whole editor anew each time).
    const many = ruleGroup(4, 'Viele Zeilen', Array.from({ length: MAX_RULE_LINES - 1 }, () => ({ department_id: deptId(3), subtree: false, fee_type_id: null })));
    stubGroupsApi({ groups: [many], departments: TREE });
    const app = await renderMembersApp({ path: `${PATH}/${many.id}` });
    await until(() => lines(main(app.container)).length === MAX_RULE_LINES - 1);
    const add = () => byText<HTMLButtonElement>(main(app.container), 'button', 'Zeile hinzufügen');
    expect(add().disabled).toBe(false);
    await click(add());
    expect(lines(main(app.container))).toHaveLength(MAX_RULE_LINES);
    expect(add().disabled).toBe(true);
    const reason = document.getElementById(add().getAttribute('aria-describedby')!);
    expect(reason?.textContent).toBe('Mehr geht nicht: Eine Regel hat höchstens 20 Zeilen.');
    await click(lines(main(app.container))[3]!.querySelector('button[aria-label="Zeile 4 entfernen"]'));
    expect(add().disabled).toBe(false);
  });

  it('puts an error of the core at its line', async () => {
    stubGroupsApi({
      groups: [YOUTH],
      departments: TREE,
      fail: (method, path) =>
        method === 'PATCH' && path === `/api/v1/groups/${YOUTH.id}`
          ? jsonResponse({ error: 'invalid', fields: { 'rule.0.department_id': 'unknown' } }, 400)
          : undefined,
    });
    const app = await renderMembersApp({ path: `${PATH}/${YOUTH.id}` });
    await flush();
    await choose(lines(main(app.container))[0]!.querySelector('select'), deptId(3));
    await click(byText(main(app.container), 'button', 'Regel speichern'));
    await flush();
    expect(lines(main(app.container))[0]!.textContent).toContain('Zeile 1: Diese Abteilung gibt es nicht mehr. Lade die Seite neu.');
  });

  it('announces a removed line in its live region', async () => {
    stubGroupsApi({ groups: [YOUTH], departments: TREE });
    const app = await renderMembersApp({ path: `${PATH}/${YOUTH.id}` });
    await flush();
    const m = main(app.container);
    const live = m.querySelector('[data-rule-removed]')!;
    expect(live.getAttribute('aria-live')).toBe('polite');
    expect(live.textContent).toBe('');
    await click(byText(m, 'button', 'Zeile hinzufügen'));
    await click(lines(m)[0]!.querySelector('button[aria-label="Zeile 1 entfernen"]'));
    expect(live.textContent).toBe('Zeile 1 entfernt.');
    expect(lines(m)).toHaveLength(1);
    // The next change ends the announcement.
    await click(byText(m, 'button', 'Zeile hinzufügen'));
    expect(live.textContent).toBe('');
  });

  it('only lists the rule without core.groups.write, and asks for no preview', async () => {
    const { mock } = stubGroupsApi({
      groups: [ruleGroup(2, 'Jugend Fußball', [{ department_id: deptId(1), subtree: true, fee_type_id: null }, { department_id: deptId(1), subtree: false, fee_type_id: deptId(102) }])],
      departments: TREE,
      rights: rightsOnly('core.members.read', 'core.groups.read'),
    });
    const app = await renderMembersApp({ path: `${PATH}/${YOUTH.id}` });
    await flush();
    await settle();
    const rule = main(app.container).querySelector('[data-group-rule]')!;
    expect([...rule.querySelectorAll('li')].map((li) => li.textContent)).toEqual(['Fußball mit Unterabteilungen', 'Fußball, Beitragsart Kinder']);
    expect(rule.querySelector('select')).toBeNull();
    expect(mock.mock.calls.map(([u]) => String(u))).not.toContain('/api/v1/groups/preview');
    // Reading only: the menu prints, nothing else.
    await click(main(app.container).querySelector('button[aria-label="Aktionen für Jugend Fußball"]'));
    expect([...app.container.querySelectorAll('[role="menuitem"]')].map((i) => i.textContent)).toEqual(['Drucken']);
  });
});

describe('a group by hand', () => {
  it('cannot add a member twice, and names a refusal of the core', async () => {
    const trainers = manualGroup(1, 'Übungsleiter');
    stubGroupsApi({
      groups: [trainers],
      entries: { [trainers.id]: [anna.id] },
      members: [anna, bert],
      fail: (method, path) =>
        method === 'POST' && path.endsWith('/members') ? jsonResponse({ error: 'invalid', fields: { member_id: 'left' } }, 400) : undefined,
    });
    const app = await renderMembersApp({ path: `${PATH}/${trainers.id}` });
    await flush();
    await click(byText(main(app.container), 'button', 'Mitglied hinzufügen'));
    await flush();
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    expect([...dialog.querySelectorAll('[data-member-picker] li button')].map((b) => b.textContent)).toEqual(['Becker, Bert']);
    await click(dialog.querySelector('[data-member-picker] li button'));
    await flush();
    expect(dialog.open).toBe(true);
    expect(dialog.textContent).toContain('Das Mitglied ist schon ausgetreten und lässt sich nicht mehr hinzufügen.');
  });

  it('deletes from its page and goes back to the list', async () => {
    const trainers = manualGroup(1, 'Übungsleiter');
    stubGroupsApi({ groups: [trainers] });
    const app = await renderMembersApp({ path: `${PATH}/${trainers.id}` });
    await flush();
    await click(app.container.querySelector('button[aria-label="Aktionen für Übungsleiter"]'));
    await click(byText(app.container.querySelector('[role="menu"]')!, '[role="menuitem"]', 'Löschen'));
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(app.current().pathname).toBe(PATH);
    expect(app.text()).toContain('Gruppe gelöscht.');
    // No name in the router state: it ends up in the session history.
    expect(app.locations.map((l) => JSON.stringify(l.state ?? null)).join(' ')).not.toContain('Übungsleiter');
  });

  it('says when the group does not exist', async () => {
    stubGroupsApi();
    const app = await renderMembersApp({ path: `${PATH}/00000000-0000-4000-a000-000000000999` });
    await flush();
    expect(main(app.container).querySelector('h1')?.textContent).toBe('Gruppe nicht gefunden');
  });
});
