import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { DRAFT_KEY } from '@/lib/person-wizard';
import { dept, deptId, type Answer } from '@/test/departments';
import { groupId, manualGroup, ruleGroup, stubGroupsApi } from '@/test/groups';
import { PHONE, setDevice } from '@/test/media';
import { apiMember, byText, renderMembersApp, requests, type } from '@/test/members';
import { click, flush, jsonResponse } from '@/test/render';
import { ADMIN, apiRole, apiTemplate, GROUPS } from '@/test/roles';

// "Wie bei einer anderen Person einrichten" in step 3 of the assistant (part 3b-3).
const h = vi.hoisted(() => ({ confirm: vi.fn(async () => {}) }));
vi.mock('@/components/reauth-dialog', async (importOriginal) => {
  const real = await importOriginal<typeof import('@/components/reauth-dialog')>();
  return {
    ...real,
    useReauth: () => ({ withReauth: <T,>(action: () => Promise<T>) => action(), confirm: h.confirm, dialog: null }),
  };
});

const FB = deptId(1);
const TRAINERS = groupId(1);
const ALL_FB = groupId(2);
const ZEUGWART = apiRole('zeugwart', 'Zeugwart', ['core.members.read']);
const TEMPLATES = [
  apiTemplate('kassenwart', ['core.members.read']),
  apiTemplate('abteilungsleitung', ['core.members.read', 'core.members.write'], { scoped: true }),
];
const source = apiMember('Vera', 'Vorbild');
const SOURCE_ACCOUNT = {
  id: 'acc-vera',
  display_name: 'Vera Vorbild',
  created_at: '2026-10-01T10:00:00Z',
  member_id: source.id,
  status: 'active',
  disabled_at: null,
  disabled_reason: null,
  locked_roles: [],
  kind: 'regular',
};
/** What GET /api/v1/roles?principal=acc-vera answers. */
const SOURCE_ROLES = {
  roles: [
    { ...ADMIN, origins: ['direct'] },
    { ...ZEUGWART, origins: ['direct', `group:${TRAINERS}`] },
  ],
  scoped: [{ role: 'abteilungsleitung', department: FB }],
};

async function open({ rights, fail }: { rights?: unknown; fail?: (method: string, path: string) => Answer } = {}) {
  h.confirm.mockClear();
  const stub = stubGroupsApi({
    groups: [manualGroup(1, 'Übungsleiter'), ruleGroup(2, 'Alle Fußballer', [{ department_id: FB, subtree: true, fee_type_id: null }])],
    entries: { [TRAINERS]: [source.id] },
    ruleMembers: { [ALL_FB]: [source.id] },
    roleIds: { [TRAINERS]: ['zeugwart'] },
    departments: [dept(1, 'Fußball'), dept(2, 'Tennis')],
    members: [source],
    rights,
    fail: (method, p) => {
      const failed = fail?.(method, p);
      if (failed) return failed;
      if (p === '/api/v1/members/fields' && method === 'GET') return jsonResponse({ fields: [], birth_date_allowed: true });
      if (p === '/api/v1/roles' && method === 'GET') return jsonResponse({ roles: [ADMIN, ZEUGWART] });
      if (p === '/api/v1/roles/rights') return jsonResponse({ groups: GROUPS });
      if (p === '/api/v1/role-templates' && method === 'GET') return jsonResponse({ templates: TEMPLATES });
      if (p === '/api/v1/accounts' && method === 'GET') return jsonResponse({ accounts: [SOURCE_ACCOUNT] });
      if (p === '/api/v1/accounts/invites/mail') return jsonResponse({ available: true, reason: null, address_from_scope: false });
      return undefined;
    },
  });
  // The roles of one account need the query, which `fail` does not see.
  const inner = stub.mock.getMockImplementation()!;
  stub.mock.mockImplementation(async (input: RequestInfo | URL, init?: RequestInit) =>
    String(input) === '/api/v1/roles?principal=acc-vera' ? jsonResponse(SOURCE_ROLES) : inner(input, init),
  );
  const app = await renderMembersApp({ path: '/verwaltung/personen/neu' });
  await flush();
  await flush();
  return { ...stub, app };
}

type App = Awaited<ReturnType<typeof open>>['app'];
const main = (app: App) => app.container.querySelector('main')!;
const heading = (app: App) => main(app).querySelector('h1')?.textContent;
const field = <T extends Element = HTMLInputElement>(app: App, selector: string) => main(app).querySelector<T & HTMLElement>(selector)!;
const copyLink = (app: App) => main(app).querySelector<HTMLButtonElement>('button[data-copy-open]');
const dialog = () => document.querySelector<HTMLDialogElement>('dialog[open]')!;

async function next(app: App) {
  await click(field(app, 'button[data-wizard-next]'));
  await flush();
}

async function toRoles(app: App) {
  await type(field(app, 'input[name="given_name"]'), 'Carl');
  await type(field(app, 'input[name="family_name"]'), 'Neu');
  await next(app);
  await next(app);
}

async function copyFromVera(app: App) {
  await click(copyLink(app));
  await flush();
  await click(byText(dialog(), 'button[data-copy-source]', 'Vera Vorbild'));
  await flush();
}

describe('"Wie bei einer anderen Person einrichten"', () => {
  it('shows the link in step 3 only, opens the choice with the focus on the heading', async () => {
    const { app } = await open();
    expect(copyLink(app)).toBeNull();
    await toRoles(app);
    expect(heading(app)).toBe('Welche Funktion?');
    expect(copyLink(app)?.textContent).toBe('Wie bei einer anderen Person einrichten');
    await click(copyLink(app));
    await flush();
    expect(dialog().querySelector('h2')?.textContent).toBe('Wie bei einer anderen Person einrichten');
    expect(document.activeElement).toBe(dialog().querySelector('h2'));
    expect(byText(dialog(), 'button', 'Abbrechen')).not.toBeNull();
  });

  it('lists what is taken over and what is not, with the reason', async () => {
    const { app, mock } = await open();
    await toRoles(app);
    await copyFromVera(app);
    expect(requests(mock)).toContain('GET /api/v1/roles?principal=acc-vera');
    expect(requests(mock)).toContain(`GET /api/v1/members/${source.id}/groups`);
    const taken = dialog().querySelector('[data-copy-taken]')!;
    expect(taken.querySelector('[data-copy-role="abteilungsleitung"]')?.textContent).toContain('Fußball');
    expect(taken.querySelector('[data-copy-role="zeugwart"]')?.textContent).toBe('Zeugwart');
    expect(taken.querySelector(`[data-copy-group="${TRAINERS}"]`)?.textContent).toBe('Gruppe „Übungsleiter“');
    const skipped = dialog().querySelector('[data-copy-skipped]')!;
    expect(skipped.querySelector('[data-copy-skip="admin"]')?.textContent).toContain('Die Administration wird nur einzeln vergeben');
    expect(skipped.querySelector('[data-copy-skip-group="rule"]')?.textContent).toContain('Alle Fußballer');
    expect(byText(dialog(), 'button', 'Übernehmen')).not.toBeNull();
  });

  it('moves the focus to the heading between choosing and the plan', async () => {
    const { app } = await open();
    await toRoles(app);
    await copyFromVera(app);
    expect(document.activeElement).toBe(dialog().querySelector('h2'));
    await click(byText(dialog(), 'button', 'Andere Person wählen'));
    await flush();
    expect(dialog().querySelector('[data-copy-choose]')).not.toBeNull();
    expect(document.activeElement).toBe(dialog().querySelector('h2'));
  });

  it('"Übernehmen" fills step 3, adds the group of step 2 and step 5 names both; the draft holds nothing of the other person', async () => {
    const { app } = await open();
    await toRoles(app);
    await copyFromVera(app);
    await click(byText(dialog(), 'button', 'Übernehmen'));
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(field(app, '[data-role-card="zeugwart"] input').checked).toBe(true);
    expect(field(app, '[data-role-card="abteilungsleitung"] input').checked).toBe(true);
    expect(field<HTMLSelectElement>(app, '[data-role-department="abteilungsleitung"] select').value).toBe(FB);
    expect(field(app, '[data-role-card="admin"] input').checked).toBe(false);
    expect(main(app).querySelector('[data-copy-applied]')?.textContent).toContain('Funktionen: 2, Gruppen: 1');
    expect(main(app).querySelector('[data-copy-applied]')?.textContent).toBe('Übernommen. Funktionen: 2, Gruppen: 1.');
    // Opened again, the old line goes: it would describe a choice no longer made.
    await click(copyLink(app));
    await flush();
    expect(main(app).querySelector('[data-copy-applied]')?.textContent).toBe('');
    await click(byText(dialog(), 'button', 'Abbrechen'));
    await flush();

    await click(byText(main(app), 'button', 'Zurück'));
    await flush();
    expect(field(app, `[data-group-card="${TRAINERS}"] input`).checked).toBe(true);
    await next(app);
    await next(app);
    await click(field(app, 'input[name="access"][value="link"]'));
    await next(app);
    expect(heading(app)).toBe('Prüfen');
    expect(field(app, '[data-summary-row="roles"]').textContent).toContain('Zeugwart');
    expect(field(app, '[data-summary-row="roles"]').textContent).toContain('Abteilungsleitung');
    expect(field(app, '[data-summary-row="groups"]').textContent).toContain('Übungsleiter');

    await act(async () => byText(main(app), 'button', 'Später').click());
    const raw = window.sessionStorage.getItem(DRAFT_KEY)!;
    expect(raw).toContain('zeugwart');
    for (const word of ['acc-vera', 'Vera', 'Vorbild', source.id]) expect(raw).not.toContain(word);
  });

  it('"Übernahme rückgängig" brings back exactly the choice from before and says so', async () => {
    const { app } = await open();
    await type(field(app, 'input[name="given_name"]'), 'Carl');
    await type(field(app, 'input[name="family_name"]'), 'Neu');
    await next(app);
    await next(app);
    await click(field(app, '[data-role-card="kassenwart"] input'));
    await copyFromVera(app);
    await click(byText(dialog(), 'button', 'Übernehmen'));
    await flush();
    expect(field(app, '[data-role-card="kassenwart"] input').checked).toBe(false);
    expect(field(app, '[data-role-card="zeugwart"] input').checked).toBe(true);

    await click(byText(main(app), 'button[data-copy-undo]', 'Übernahme rückgängig'));
    await flush();
    expect(field(app, '[data-role-card="kassenwart"] input').checked).toBe(true);
    expect(field(app, '[data-role-card="zeugwart"] input').checked).toBe(false);
    expect(field(app, '[data-role-card="abteilungsleitung"] input').checked).toBe(false);
    expect(main(app).querySelector('[data-copy-applied]')?.textContent).toBe('');
    const undone = main(app).querySelector('[data-copy-undone]')!;
    expect(undone.getAttribute('role')).toBe('status');
    expect(undone.textContent).toBe('Zurückgesetzt. Es gilt wieder die Auswahl von vorher.');
    expect(main(app).querySelector('[data-copy-undo]')).toBeNull();
    // The button is gone: the focus is on the line that says what happened, not on the page.
    expect(document.activeElement).toBe(undone);
    // The next change by hand makes the line stale: it goes.
    await click(field(app, '[data-role-card="zeugwart"] input'));
    expect(undone.textContent).toBe('');

    await click(byText(main(app), 'button', 'Zurück'));
    await flush();
    expect(field(app, `[data-group-card="${TRAINERS}"] input`).checked).toBe(false);
  });

  it('drops "Übernahme rückgängig" with the next change in step 3', async () => {
    const { app } = await open();
    await toRoles(app);
    await copyFromVera(app);
    await click(byText(dialog(), 'button', 'Übernehmen'));
    await flush();
    expect(main(app).querySelector('[data-copy-undo]')).not.toBeNull();
    await click(field(app, '[data-role-card="kassenwart"] input'));
    expect(main(app).querySelector('[data-copy-undo]')).toBeNull();
  });

  it('says when no other person has access, and "none found" only for a search', async () => {
    const { app } = await open({ fail: (method, p) => (method === 'GET' && p === '/api/v1/accounts' ? jsonResponse({ accounts: [] }) : undefined) });
    await toRoles(app);
    await click(copyLink(app));
    await flush();
    expect(dialog().textContent).toContain('Noch hat keine andere Person einen Zugang. Wähle die Funktionen in diesem Schritt selbst.');
    await click(byText(dialog(), 'button', 'Abbrechen'));
    await flush();

    const other = await open();
    await toRoles(other.app);
    await click(copyLink(other.app));
    await flush();
    await type(dialog().querySelector<HTMLInputElement>('input[name="copy_search"]')!, 'Xaver');
    expect(dialog().textContent).toContain('Keine Person mit Zugang gefunden.');
    expect(dialog().textContent).not.toContain('Noch hat keine andere Person');
  });

  it('"Abbrechen" changes nothing', async () => {
    const { app } = await open();
    await toRoles(app);
    await copyFromVera(app);
    await click(byText(dialog(), 'button', 'Abbrechen'));
    await flush();
    expect(field(app, '[data-role-card="zeugwart"] input').checked).toBe(false);
    expect(field(app, '[data-role-card=""] input').checked).toBe(true);
  });

  it('has no link without core.roles.write, e.g. for a department lead', async () => {
    const { app } = await open({
      rights: { admin: false, rights: ['core.members.read', 'core.members.write', 'core.accounts.read', 'core.accounts.invite', 'core.roles.read'] },
    });
    await toRoles(app);
    expect(copyLink(app)).toBeNull();
  });

  it('has no link on a phone', async () => {
    setDevice(PHONE);
    const { app } = await open();
    await toRoles(app);
    expect(main(app).querySelector('[data-roles-phone]')).not.toBeNull();
    expect(copyLink(app)).toBeNull();
  });
});
