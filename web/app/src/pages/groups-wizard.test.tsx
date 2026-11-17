import { act } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { click, flush, jsonResponse } from '@/test/render';
import { apiMember, byText, renderMembersApp, type } from '@/test/members';
import { dept, deptId, writes } from '@/test/departments';
import { groupId, stubGroupsApi } from '@/test/groups';
import { PREVIEW_DELAY_MS } from '@/components/group-rule-editor';
import { WIZARD_STORAGE_KEY } from '@/lib/groups';

const PATH = '/verwaltung/gruppen/assistent';
const anna = apiMember('Anna', 'Abel');
const bert = apiMember('Bert', 'Becker');
const TREE = [dept(1, 'Fußball', null, ['Erwachsene', 'Kinder']), dept(2, 'Jugend', 1)];

const main = (root: HTMLElement) => root.querySelector('main')!;
const heading = (root: HTMLElement) => main(root).querySelector('h1')?.textContent;

async function next(root: HTMLElement) {
  await click(main(root).querySelector('button[type="submit"]'));
  await flush();
}

afterEach(() => window.localStorage.clear());

describe('assistant "Set up groups"', () => {
  it('creates a group by hand with members and opens it with a message', async () => {
    const { mock } = stubGroupsApi({ departments: TREE, members: [anna, bert] });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    expect(heading(app.container)).toBe('Wofür braucht ihr Gruppen?');
    expect(app.text()).toContain('Schritt 1 von 4');
    const cards = [...main(app.container).querySelectorAll('[data-kind-card]')];
    expect(cards.map((c) => c.textContent)).toEqual([
      'Von HandDu wählst die Mitglieder selbst aus. Zum Beispiel: Übungsleiter.',
      'Nach RegelDie Mitglieder ergeben sich aus Abteilungen und Beitragsarten. Zum Beispiel: Jugend Fußball.',
    ]);
    for (const label of ['Später', 'Jetzt nicht']) expect(byText(main(app.container), 'button', label)).toBeTruthy();
    await next(app.container);

    expect(heading(app.container)).toBe('Wie heißt die Gruppe?');
    await next(app.container);
    expect(main(app.container).textContent).toContain('Bitte gib einen Namen ein.');
    await type(main(app.container).querySelector('input[name="name"]'), 'Übungsleiter');
    expect(main(app.container).querySelector<HTMLInputElement>('input[name="key"]')!.value).toBe('uebungsleiter');
    await next(app.container);

    expect(heading(app.container)).toBe('Wer gehört dazu?');
    const box = (name: string) => byText(main(app.container), '[data-member-picker] label', name).querySelector('input')!;
    await click(box('Abel, Anna'));
    await click(box('Becker, Bert'));
    expect(app.text()).toContain('2 Mitglieder gewählt');
    await next(app.container);

    expect(heading(app.container)).toBe('Alles richtig?');
    expect(main(app.container).textContent).toContain('Abel, Anna, Becker, Bert');
    await next(app.container);
    const id = groupId(700);
    expect(app.current().pathname).toBe(`/verwaltung/gruppen/${id}`);
    expect(app.text()).toContain('Übungsleiter ist angelegt.');
    expect(main(app.container).querySelector('h1')?.textContent).toBe('Übungsleiter');
    // The router state names the group by its id; the name comes from the API.
    const states = app.locations.map((l) => JSON.stringify(l.state ?? null)).join(' ');
    expect(states).toContain(id);
    expect(states).not.toContain('Übungsleiter');
    expect(writes(mock)).toEqual([
      'POST /api/v1/groups {"name":"Übungsleiter","kind":"manual","key":"uebungsleiter"}',
      `POST /api/v1/groups/${id}/members {"member_id":"${anna.id}"}`,
      `POST /api/v1/groups/${id}/members {"member_id":"${bert.id}"}`,
    ]);
  });

  it('creates a rule group with "Wirkt heute für N"', async () => {
    const { mock } = stubGroupsApi({ departments: TREE, preview: () => 4 });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await click(main(app.container).querySelector('input[value="rule"]'));
    await next(app.container);
    await type(main(app.container).querySelector('input[name="name"]'), 'Jugend Fußball');
    await next(app.container);
    expect(heading(app.container)).toBe('Nach welcher Regel?');
    // Without a department the step does not go on.
    await next(app.container);
    expect(main(app.container).querySelector('[data-rule-line]')!.textContent).toContain('Wähle eine Abteilung.');
    await act(async () => {
      const select = main(app.container).querySelector<HTMLSelectElement>('select[name="rule_1_department"]')!;
      select.value = deptId(1);
      select.dispatchEvent(new Event('change', { bubbles: true }));
    });
    await click(main(app.container).querySelector('input[name="rule_1_subtree"]'));
    await act(async () => new Promise((r) => setTimeout(r, PREVIEW_DELAY_MS + 20)));
    await flush();
    expect(main(app.container).querySelector('[data-rule-preview]')?.textContent).toBe('Wirkt heute für 4 Mitglieder.');
    await next(app.container);
    expect(main(app.container).textContent).toContain('Fußball mit Unterabteilungen');
    await next(app.container);
    expect(writes(mock).filter((w) => !w.includes('/preview'))).toEqual([
      `POST /api/v1/groups {"name":"Jugend Fußball","kind":"rule","key":"jugend-fussball","rule":[{"department_id":"${deptId(1)}","subtree":true,"fee_type_id":null}]}`,
    ]);
    expect(app.text()).toContain('Jugend Fußball ist angelegt.');
  });

  it('disables "Nach Regel" in a club without departments and points to their assistant', async () => {
    stubGroupsApi();
    const app = await renderMembersApp({ path: PATH });
    await flush();
    const rule = main(app.container).querySelector<HTMLInputElement>('input[value="rule"]')!;
    expect(rule.disabled).toBe(true);
    expect(main(app.container).querySelector('[data-kind-card="rule"]')?.textContent).toContain('Geht erst, wenn der Verein Abteilungen hat.');
    expect(byText(main(app.container), 'a', 'Abteilungen einrichten').getAttribute('href')).toBe('/verwaltung/abteilungen/einrichten');
  });

  it('names what exists when adding members stops halfway, and adds only the rest on the next try', async () => {
    let refuse = true;
    const { mock } = stubGroupsApi({
      members: [anna, bert],
      fail: (method, path, body) =>
        refuse && method === 'POST' && path.endsWith('/members') && body.member_id === bert.id ? jsonResponse({ error: 'internal' }, 500) : undefined,
    });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    await next(app.container);
    await type(main(app.container).querySelector('input[name="name"]'), 'Übungsleiter');
    await next(app.container);
    for (const name of ['Abel, Anna', 'Becker, Bert']) await click(byText(main(app.container), '[data-member-picker] label', name).querySelector('input'));
    await next(app.container);
    await next(app.container);
    expect(heading(app.container)).toBe('Alles richtig?');
    expect(app.text()).toContain('Übungsleiter ist angelegt, Abel, Anna sind drin. Bei Becker, Bert hat es nicht geklappt');
    expect(app.text()).toContain('Die Gruppe ist schon angelegt; es fehlen nur noch Mitglieder.');
    refuse = false;
    await next(app.container);
    const id = groupId(700);
    expect(app.current().pathname).toBe(`/verwaltung/gruppen/${id}`);
    expect(writes(mock).filter((w) => w.startsWith('POST /api/v1/groups '))).toHaveLength(1);
    expect(writes(mock).filter((w) => w.includes(anna.id))).toHaveLength(1);
  });

  it('"Später" and "Jetzt nicht" lead back to the groups and are kept in this browser', async () => {
    stubGroupsApi();
    let app = await renderMembersApp({ path: PATH });
    await flush();
    await click(byText(main(app.container), 'button', 'Später'));
    await flush();
    expect(app.current().pathname).toBe('/verwaltung/gruppen');
    expect(window.localStorage.getItem(WIZARD_STORAGE_KEY)).toBe('later');
    // "Later": the hint is there again on the next visit.
    expect(main(app.container).querySelector('[data-groups-wizard-hint]')).not.toBeNull();

    app = await renderMembersApp({ path: PATH });
    await flush();
    await click(byText(main(app.container), 'button', 'Jetzt nicht'));
    await flush();
    expect(window.localStorage.getItem(WIZARD_STORAGE_KEY)).toBe('dismissed');
    expect(main(app.container).querySelector('[data-groups-wizard-hint]')).toBeNull();
  });

  it('is forbidden without core.groups.write', async () => {
    stubGroupsApi({ rights: { admin: false, rights: ['core.members.read', 'core.groups.read'] } });
    const app = await renderMembersApp({ path: PATH });
    await flush();
    expect(app.container.querySelector('[data-forbidden]')).not.toBeNull();
  });
});
