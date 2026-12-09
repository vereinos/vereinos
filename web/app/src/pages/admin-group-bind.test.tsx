import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, rightsOnly, unmountAll } from '@/test/render';
import { PHONE, setDevice } from '@/test/media';
import { apiMember, byText, renderMembersApp, requests } from '@/test/members';
import { dept, deptId, writes } from '@/test/departments';
import { manualGroup, ruleGroup, stubGroupsApi } from '@/test/groups';
import { ADMIN, apiRole, KASSE } from '@/test/roles';

// "Funktion verbinden" and "Trennen" on the page of a group (part 3b-2).
const PATH = '/verwaltung/gruppen';
const anna = apiMember('Anna', 'Abel');
const bert = apiMember('Bert', 'Brandt');
const TRAINER = apiRole('trainer', 'Übungsleitung', ['core.members.read']);
const SCHRIFT = apiRole('schriftfuehrung', 'Schriftführung', ['core.members.read', 'core.mail.broadcast']);
const trainers = manualGroup(1, 'Übungsleiter');
const youth = ruleGroup(2, 'Jugend', [{ department_id: deptId(1), subtree: false, fee_type_id: null }]);

type Bind = (method: string, role: string, group: string, body: Record<string, unknown>) => Response | undefined;

function stub({ rights, bind }: { rights?: unknown; bind?: Bind } = {}) {
  const roleIds: Record<string, string[]> = { [trainers.id]: ['trainer'], [youth.id]: [] };
  const stubbed = stubGroupsApi({
    groups: [trainers, youth],
    entries: { [trainers.id]: [anna.id, bert.id] },
    ruleMembers: { [youth.id]: [anna.id] },
    departments: [dept(1, 'Fußball')],
    members: [anna, bert],
    rights,
    roleIds,
    fail: (method, path, body) => {
      if (path === '/api/v1/roles' && method === 'GET') return jsonResponse({ roles: [ADMIN, KASSE, SCHRIFT, TRAINER] });
      if (path === '/api/v1/roles/rights') return jsonResponse({ rights: [], groups: [] });
      const m = /^\/api\/v1\/roles\/([^/]+)\/groups\/([^/]+)$/.exec(path);
      if (m && (method === 'PUT' || method === 'DELETE')) {
        const answer = bind?.(method, m[1]!, m[2]!, body);
        if (answer) return answer;
        // The group page reads its roles from GET /api/v1/groups/{id}.
        const db = stubbed.groupsDb.roleIds;
        const list = db[m[2]!] ?? [];
        db[m[2]!] = method === 'PUT' ? [...list, m[1]!] : list.filter((r) => r !== m[1]);
        return new Response(null, { status: 204 });
      }
      return undefined;
    },
  });
  return stubbed;
}

async function open(id: string) {
  const app = await renderMembersApp({ path: `${PATH}/${id}` });
  await flush();
  await flush();
  return app;
}

const main = (root: HTMLElement) => root.querySelector('main')!;
const section = (root: HTMLElement) => main(root).querySelector<HTMLElement>('[data-group-roles]')!;
const openDialog = () => document.querySelector<HTMLDialogElement>('dialog[open]');
const reachDialog = () => document.querySelector<HTMLElement>('dialog[open] [data-reach-confirm]');
const bindWrites = (mock: Parameters<typeof writes>[0]) => writes(mock).filter((w) => w.includes('/groups/'));

async function startBind(root: HTMLElement, role: string) {
  await click(byText(section(root), 'button', 'Funktion verbinden'));
  const dialog = openDialog()!;
  await click(dialog.querySelector(`[data-bind-card="${role}"] input`));
  await click(dialog.querySelector('button[type="submit"]'));
  await flush();
}

describe('binding a role at the group', () => {
  it('offers "Funktion verbinden" only with core.roles.write and core.groups.read', async () => {
    stub();
    let app = await open(trainers.id);
    expect(byText(section(app.container), 'button', 'Funktion verbinden')).not.toBeNull();
    expect(byText(section(app.container), 'button', 'Trennen')).not.toBeNull();
    expect(section(app.container).querySelector('a[data-group-role]')?.getAttribute('href')).toBe('/verwaltung/rollen/trainer');
    unmountAll();

    stub({ rights: rightsOnly('core.members.read', 'core.groups.read', 'core.roles.read') });
    app = await open(trainers.id);
    expect(section(app.container).querySelectorAll('button')).toHaveLength(0);
  });

  it('shows the section with "Funktion verbinden" also for a group without a role', async () => {
    stub();
    const app = await open(youth.id);
    expect(section(app.container).querySelector('[data-group-roles-none]')?.textContent).toBe('Mit dieser Gruppe ist noch keine Funktion verbunden.');
    expect(byText(section(app.container), 'button', 'Funktion verbinden')).not.toBeNull();
  });

  it('offers neither administration nor a role bound already, and names the members', async () => {
    stub();
    const app = await open(trainers.id);
    await click(byText(section(app.container), 'button', 'Funktion verbinden'));
    const dialog = openDialog()!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Funktion verbinden');
    expect(document.activeElement).toBe(dialog.querySelector('h2'));
    const cards = [...dialog.querySelectorAll('[data-bind-card]')].map((c) => c.getAttribute('data-bind-card'));
    expect(cards).toEqual(['kassenwart', 'schriftfuehrung']);
    expect(dialog.textContent).toContain('Kann:');
    expect(dialog.querySelector('[data-bind-reach]')?.textContent).toBe(
      'Alle 2 Mitglieder dieser Gruppe bekommen dann diese Funktion, sobald sie einen Zugang haben.',
    );
  });

  it('adds the future members of a rule group to the notice', async () => {
    stub();
    const app = await open(youth.id);
    await click(byText(section(app.container), 'button', 'Funktion verbinden'));
    expect(openDialog()!.querySelector('[data-bind-reach]')?.textContent).toBe(
      'Das 1 Mitglied dieser Gruppe bekommt dann diese Funktion, sobald es einen Zugang hat. Weil die Gruppe einer Regel folgt, auch alle, die künftig dazukommen.',
    );
  });

  it('binds, reloads the group and says so', async () => {
    const { mock } = stub();
    const app = await open(trainers.id);
    await startBind(app.container, 'schriftfuehrung');
    expect(bindWrites(mock)).toEqual([`PUT /api/v1/roles/schriftfuehrung/groups/${trainers.id}`]);
    expect(openDialog()).toBeNull();
    expect([...section(app.container).querySelectorAll('a[data-group-role]')].map((a) => a.textContent)).toEqual(['Übungsleitung', 'Schriftführung']);
    expect(app.text()).toContain('„Schriftführung“ ist mit der Gruppe verbunden.');
  });

  it('asks for the reach when the core wants it, and writes nothing more on Cancel', async () => {
    const { mock } = stub({
      bind: (method, _r, _g, body) =>
        method === 'PUT' && body.confirm_reach === undefined ? jsonResponse({ error: 'confirmation_required', reach: 5, rights: ['core.mail.broadcast'] }, 409) : undefined,
    });
    const app = await open(youth.id);
    await startBind(app.container, 'schriftfuehrung');
    expect(reachDialog()?.querySelector('[data-reach-count]')?.textContent).toBe('Diese Funktion wirkt dann für 5 Personen.');
    await click(byText(reachDialog()!, 'button', 'Abbrechen'));
    await flush();
    expect(bindWrites(mock)).toEqual([`PUT /api/v1/roles/schriftfuehrung/groups/${youth.id}`]);
    expect(section(app.container).querySelector('a[data-group-role]')).toBeNull();
    // The choice stays open without an error.
    expect(openDialog()?.querySelector('[aria-live="assertive"]')?.textContent).toBe('');
  });

  it('sends the reach the core named once it is confirmed', async () => {
    const { mock } = stub({
      bind: (method, _r, _g, body) => (method === 'PUT' && body.confirm_reach === undefined ? jsonResponse({ error: 'confirmation_required', reach: 5 }, 409) : undefined),
    });
    const app = await open(youth.id);
    await startBind(app.container, 'schriftfuehrung');
    await click(reachDialog()!.querySelector('button[type="submit"]'));
    await flush();
    expect(bindWrites(mock)).toEqual([
      `PUT /api/v1/roles/schriftfuehrung/groups/${youth.id}`,
      `PUT /api/v1/roles/schriftfuehrung/groups/${youth.id} {"confirm_reach":5}`,
    ]);
    expect([...section(app.container).querySelectorAll('a[data-group-role]')].map((a) => a.textContent)).toEqual(['Schriftführung']);
  });

  it('shows the plain text when the core refuses', async () => {
    stub({ bind: (method) => (method === 'PUT' ? jsonResponse({ error: 'forbidden' }, 403) : undefined) });
    const app = await open(trainers.id);
    await startBind(app.container, 'kassenwart');
    expect(openDialog()?.textContent).toContain('Das darfst du nicht: Verbinden und trennen kann nur, wer alle Rechte der Funktion selbst hat.');
    expect([...section(app.container).querySelectorAll('a[data-group-role]')].map((a) => a.textContent)).toEqual(['Übungsleitung']);
  });

  it('turns off a role whose rights the account lacks, with the reason', async () => {
    stub({ rights: rightsOnly('core.members.read', 'core.groups.read', 'core.roles.read', 'core.roles.write') });
    const app = await open(trainers.id);
    await click(byText(section(app.container), 'button', 'Funktion verbinden'));
    const card = openDialog()!.querySelector('[data-bind-card="schriftfuehrung"]')!;
    expect(card.querySelector('input')?.disabled).toBe(true);
    // The reason names the right that is missing, not only that one is.
    expect(card.querySelector('[data-bind-missing]')?.textContent).toContain('Dafür fehlen dir diese Rechte');
    expect([...card.querySelectorAll('[data-bind-missing] [data-right]')].map((li) => li.getAttribute('data-right'))).toEqual(['core.mail.broadcast']);
  });

  it('names the chosen role in the notice of the reach', async () => {
    stub();
    const app = await open(trainers.id);
    await click(byText(section(app.container), 'button', 'Funktion verbinden'));
    await click(openDialog()!.querySelector('[data-bind-card="schriftfuehrung"] input'));
    expect(openDialog()!.querySelector('[data-bind-reach]')?.textContent).toBe(
      'Alle 2 Mitglieder dieser Gruppe bekommen dann „Schriftführung“, sobald sie einen Zugang haben.',
    );
  });

  it('"Trennen" names how many lose the role and asks before it deletes', async () => {
    const { mock } = stub();
    const app = await open(trainers.id);
    await click(byText(section(app.container), 'button', 'Trennen'));
    const dialog = openDialog()!;
    expect(dialog.getAttribute('role')).toBe('alertdialog');
    expect(dialog.textContent).toContain('2 Mitglieder der Gruppe „Übungsleiter“ verlieren die Funktion „Übungsleitung“ sofort, außer sie haben sie noch auf anderem Weg.');
    expect(bindWrites(mock)).toEqual([]);
    await click(dialog.querySelector('button[type="submit"]'));
    await flush();
    expect(bindWrites(mock)).toEqual([`DELETE /api/v1/roles/trainer/groups/${trainers.id}`]);
    expect(section(app.container).querySelector('[data-group-roles-none]')).not.toBeNull();
    expect(app.text()).toContain('„Übungsleitung“ ist von der Gruppe getrennt.');
  });

  it('offers neither on a phone, and a group without a role says why in place', async () => {
    setDevice(PHONE);
    const { mock } = stub();
    const app = await open(trainers.id);
    // The group has a role: the notice at the top says it once.
    expect(main(app.container).querySelectorAll('[data-desktop-only="groups"]')).toHaveLength(1);
    expect(section(app.container).querySelectorAll('button')).toHaveLength(0);
    unmountAll();
    const none = await open(youth.id);
    expect(section(none.container).querySelector('[data-desktop-only="groups"][data-desktop-only-line]')).not.toBeNull();
    expect(section(none.container).querySelector('[data-group-bind]')).toBeNull();
    expect(main(none.container).querySelectorAll('[data-desktop-only="groups"]')).toHaveLength(1);
    expect(requests(mock).filter((r) => r.includes('/groups/') && !r.startsWith('GET'))).toEqual([]);
  });
});
