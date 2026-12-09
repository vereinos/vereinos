import { afterEach, describe, expect, it, vi } from 'vitest';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi, unmountAll } from '@/test/render';
import { dept, deptId } from '@/test/departments';
import { ADMIN, apiRole, GROUPS as CATALOG, KASSE, LEITUNG } from '@/test/roles';

// "Wer darf was?" (spec personen-uebersichten, part 3a): every person with
// a function, one column per function, the origin in words.

const PATH = '/verwaltung/wer-darf-was';
const HOLDERS_CALL = 'GET /api/v1/roles?holders=1';
const SCHRIFT = apiRole('schrift', 'Schriftführung', ['core.members.read', 'imkerei.staende.lesen']);
const GROUP = '00000000-0000-4000-8000-0000000000b1';
const FB = deptId(1);
const JUGEND = deptId(2);
const DEPARTMENTS = [dept(1, 'Fußball'), dept(2, 'Jugend', 1), dept(3, 'Tennis')];

const account = (id: string, name: string, more: Record<string, unknown> = {}) => ({
  id,
  display_name: name,
  created_at: '2026-10-01T08:00:00Z',
  member_id: `m-${id}`,
  status: 'active',
  disabled_at: null,
  disabled_reason: null,
  locked_roles: [],
  ...more,
});
const ACCOUNTS = [
  account('acc-erika', 'Erika Ebert'),
  account('acc-anna', 'Anna Abel'),
  account('acc-bert', 'Bert Berg'),
  account('acc-carl', 'Carl Clausen'),
  account('acc-dora', 'Dora Dietz', { status: 'disabled', disabled_at: '2026-10-20T08:00:00Z', disabled_reason: 'admin' }),
  account('acc-eva', 'Eva Ernst'),
  account('acc-gast', 'Gisela Gast', { member_id: null, kind: 'guest', host_count: 1 }),
];
const HOLDERS = {
  roles: [ADMIN, KASSE, LEITUNG, SCHRIFT],
  holders: [
    { principal: 'acc-erika', role: 'admin', origins: ['direct'] },
    { principal: 'acc-anna', role: 'kassenwart', origins: ['direct'] },
    { principal: 'acc-bert', role: 'schrift', origins: [`group:${GROUP}`] },
    { principal: 'acc-dora', role: 'kassenwart', origins: ['direct'] },
  ],
  scoped: [{ principal: 'acc-carl', role: 'leitung', department: JUGEND }],
};

function stub(rights?: unknown) {
  return stubApi({
    rights,
    routes: {
      [HOLDERS_CALL]: () => jsonResponse(HOLDERS),
      'GET /api/v1/accounts': () => jsonResponse({ accounts: ACCOUNTS }),
      'GET /api/v1/departments': () => jsonResponse({ departments: DEPARTMENTS }),
      'GET /api/v1/groups': () => jsonResponse({ groups: [{ id: GROUP, key: 'sf', name: 'Schriftführer-Team', kind: 'manual', rule: null, count: 1 }] }),
      'GET /api/v1/roles/rights': () => jsonResponse({ rights: CATALOG.flatMap((g) => g.rights.map((r) => r.id)), groups: CATALOG }),
      'GET /api/v1/club': () => jsonResponse({ name: 'SV Beispiel', color: null }),
    },
  });
}

async function open(path = PATH, language: 'de' | 'en' = 'de') {
  const app = await renderApp({ path, settings: { scheme: 'system', language } });
  await flush();
  await flush();
  return app;
}

const main = () => document.querySelector('main')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const table = () => main().querySelector('[data-overview-table] table')!;
const heads = () => [...table().querySelectorAll('thead th')].map((th) => norm(th.querySelector('button')?.textContent ?? th.textContent));
const rowNames = () => [...table().querySelectorAll('tbody th[scope="row"]')].map((th) => th.textContent);
const cell = (name: string, role: string) => {
  const row = [...table().querySelectorAll('tbody tr')].find((tr) => tr.querySelector('th')?.textContent === name);
  return row?.querySelector(`[data-overview-cell="${role}"]`);
};
const count = (mock: ReturnType<typeof stubApi>, call: string) => calls(mock).filter((c) => c === call).length;

afterEach(() => vi.restoreAllMocks());

describe('Wer darf was?', () => {
  it('loads once each and shows every active person with a function, by name, with the origin in words (AC 1, 2)', async () => {
    const mock = stub();
    await open();
    expect(main().querySelector('h1')?.textContent).toBe('Wer darf was?');
    expect(document.title).toBe('Wer darf was? – VereinOS');
    expect(count(mock, HOLDERS_CALL)).toBe(1);
    expect(count(mock, 'GET /api/v1/accounts')).toBe(1);
    expect(count(mock, 'GET /api/v1/departments')).toBeLessThanOrEqual(1);
    expect(count(mock, 'GET /api/v1/groups')).toBeLessThanOrEqual(1);
    // The roles with their rights come with ?holders=1; no second list.
    expect(count(mock, 'GET /api/v1/roles')).toBe(0);

    expect(heads()).toEqual(['Person', 'Administration', 'Abteilungsleitung', 'Kassenwart', 'Schriftführung']);
    expect([...table().querySelectorAll('thead th')].every((th) => th.getAttribute('scope') === 'col')).toBe(true);
    // Locked accounts and guests never get a row.
    expect(rowNames()).toEqual(['Anna Abel', 'Bert Berg', 'Carl Clausen', 'Erika Ebert']);
    expect(norm(cell('Anna Abel', 'kassenwart')?.textContent)).toBe('direkt');
    expect(cell('Anna Abel', 'kassenwart')?.querySelector('svg')?.getAttribute('aria-hidden')).toBe('true');
    expect(norm(cell('Bert Berg', 'schrift')?.textContent)).toBe('über Gruppe Schriftführer-Team');
    expect(norm(cell('Carl Clausen', 'leitung')?.textContent)).toBe('nur Abteilung Jugend');
    expect(norm(cell('Erika Ebert', 'admin')?.textContent)).toBe('direkt');
    expect(norm(cell('Anna Abel', 'admin')?.textContent)).toBe('nein');
    expect(cell('Anna Abel', 'admin')?.querySelector('.sr-only')).not.toBeNull();

    // Counted, never named: Dora (locked) and Eva (no function), one guest.
    const counts = main().querySelector('[data-overview-counts]')!;
    expect([...counts.querySelectorAll('p')].map((p) => p.textContent)).toEqual(['2 weitere Zugänge ohne besondere Funktion', '1 Gast']);
    expect(main().textContent).not.toContain('Dora');
    expect(main().textContent).not.toContain('Gisela');
    expect(main().textContent).not.toContain('Eva');
  });

  it('says "über eine Gruppe" without core.groups.read and does not ask for groups', async () => {
    const mock = stub(rightsOnly('core.roles.read', 'core.accounts.read'));
    await open();
    expect(norm(cell('Bert Berg', 'schrift')?.textContent)).toBe('über eine Gruppe');
    expect(count(mock, 'GET /api/v1/groups')).toBe(0);
  });

  it('does not ask for departments without core.members.read or core.departments.write', async () => {
    const mock = stub(rightsOnly('core.roles.read', 'core.accounts.read', 'core.groups.read'));
    await open();
    expect(rowNames()).toContain('Carl Clausen');
    expect(count(mock, 'GET /api/v1/departments')).toBe(0);
    expect(main().querySelector('select[name="department"]')).toBeNull();
  });

  it('lets the keyboard reach a table wider than the screen', async () => {
    stub();
    await open();
    const wrap = main().querySelector('[data-overview-table]')!;
    expect(wrap.getAttribute('role')).toBe('region');
    expect(wrap.getAttribute('tabindex')).toBe('0');
    expect(wrap.getAttribute('aria-label')).toBe('Funktionen je Person');
  });

  it('without core.accounts.read shows Forbidden with its reason, no names and no ?holders=1 (AC 3)', async () => {
    const mock = stub(rightsOnly('core.roles.read', 'core.members.read'));
    await open();
    const box = main().querySelector('[data-forbidden]')!;
    expect(box).not.toBeNull();
    expect(box.textContent).toContain('Diese Übersicht braucht das Recht, Zugänge zu sehen.');
    expect(document.activeElement).toBe(box.querySelector('h1'));
    expect(main().textContent).not.toContain('Anna');
    expect(count(mock, HOLDERS_CALL)).toBe(0);
    expect(count(mock, 'GET /api/v1/accounts')).toBe(0);
  });

  it('without core.roles.read the guard shows Forbidden (AC 3)', async () => {
    const mock = stub(rightsOnly('core.accounts.read', 'core.members.read'));
    const app = await open();
    expectForbidden(app.container);
    expect(count(mock, HOLDERS_CALL)).toBe(0);
  });

  it('opens what a function can do from its head; IDs only under "Details" (AC 4)', async () => {
    stub();
    await open();
    for (const id of ['admin', 'leitung', 'kassenwart', 'schrift']) {
      const button = table().querySelector<HTMLButtonElement>(`th[data-overview-role="${id}"] button`)!;
      expect(button.getAttribute('aria-expanded')).toBe('false');
      await click(button);
      expect(button.getAttribute('aria-expanded')).toBe('true');
      const panel = main().querySelector(`#${CSS.escape(button.getAttribute('aria-controls')!)}`)!;
      expect(panel.getAttribute('data-overview-panel')).toBe(id);
      // Seen and read out: the panel stands above the table and its heading takes the focus.
      expect(panel.compareDocumentPosition(table()) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      expect(document.activeElement).toBe(panel.querySelector('h2'));
    }
    const panel = main().querySelector('[data-overview-panel="schrift"]')!;
    expect(panel.querySelector('h2')?.textContent).toBe('Schriftführung kann:');
    expect(panel.textContent).toContain('Stände und Völker ansehen');
    expect(panel.querySelector('details')?.textContent).toContain('imkerei.staende.lesen');
    expect(main().querySelector('[data-overview-panel="admin"]')?.textContent).toContain('Alles, auch in Modulen, die später dazukommen.');

    // Outside "Details" no ID of a right, of the core or a module.
    const copy = main().cloneNode(true) as HTMLElement;
    copy.querySelectorAll('details').forEach((d) => d.remove());
    expect(copy.textContent).not.toMatch(/core\.|imkerei\./);

    await click(table().querySelector('th[data-overview-role="schrift"] button'));
    expect(main().querySelector('[data-overview-panel="schrift"]')).toBeNull();

    // "Schließen" folds it up and returns to the head that opened it.
    const kasse = table().querySelector<HTMLButtonElement>('th[data-overview-role="kassenwart"] button')!;
    const close = [...main().querySelectorAll('[data-overview-panel="kassenwart"] button')].find((b) => b.textContent === 'Schließen')!;
    await click(close);
    expect(main().querySelector('[data-overview-panel="kassenwart"]')).toBeNull();
    expect(kasse.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(kasse);
  });

  it('with ?abteilung= shows only the functions for it and above it, and names it in the head (AC 5)', async () => {
    stub();
    await open(`${PATH}?abteilung=${JUGEND}`);
    expect(main().querySelector('h1')?.textContent).toBe('Wer darf was? – Fußball / Jugend');
    // The tab title stays without names.
    expect(document.title).toBe('Wer darf was? – VereinOS');
    expect(heads()).toEqual(['Person', 'Abteilungsleitung']);
    expect(rowNames()).toEqual(['Carl Clausen']);
    expect(main().querySelector<HTMLSelectElement>('select[name="department"]')?.value).toBe(JUGEND);
    expect(main().querySelector('[data-overview-counts]')).toBeNull();
  });

  it('says so when a department has no function of its own', async () => {
    stub();
    await open(`${PATH}?abteilung=${FB}`);
    expect(main().querySelector('[data-overview-empty]')?.textContent).toBe('Für diese Abteilung ist keine Funktion eigens vergeben.');
    expect(main().querySelector('[data-overview-table]')).toBeNull();
  });

  it('shows a list per person on a phone and the table from 600px (AC 6)', async () => {
    stub();
    await open();
    const wrap = main().querySelector('[data-overview-table]')!;
    expect(wrap.className).toMatch(/(?:^|\s)hidden(?:\s|$)/);
    expect(wrap.className).toContain('medium:block');
    const list = main().querySelector('[data-overview-list]')!;
    expect(list.className).toContain('medium:hidden');
    const anna = [...list.querySelectorAll(':scope > li')].find((li) => li.textContent?.startsWith('Anna Abel'))!;
    expect([...anna.querySelectorAll('li')].map((li) => [li.querySelector('button')?.textContent, li.querySelector('span')?.textContent])).toEqual([
      ['Kassenwart', 'direkt'],
    ]);

    // On the phone too a tap on a function opens what it can do.
    const button = anna.querySelector<HTMLButtonElement>('li button')!;
    expect(button.getAttribute('aria-expanded')).toBe('false');
    await click(button);
    expect(button.getAttribute('aria-expanded')).toBe('true');
    const panel = main().querySelector(`#${CSS.escape(button.getAttribute('aria-controls')!)}`)!;
    expect(panel.getAttribute('data-overview-panel')).toBe('kassenwart');
    expect(document.activeElement).toBe(panel.querySelector('h2'));
  });

  it('prints club, day, table and note, and nothing more about a person (AC 7)', async () => {
    stub();
    const print = vi.spyOn(window, 'print').mockImplementation(() => undefined);
    await open();
    const root = main().querySelector('[data-print-overview]')!;
    expect(root).not.toBeNull();
    const head = root.querySelector('[data-print-head]')!;
    expect(head.className).toContain('print:block');
    expect(head.textContent).toMatch(/^SV Beispiel · Stand: \d{2}\.\d{2}\.\d{4}$/);
    expect(root.querySelector('[data-print-note]')?.textContent).toBe('Nur für den internen Gebrauch');
    // The numbers on paper as one line, without names.
    const counts = root.querySelector('[data-print-counts]')!;
    expect(counts.className).toContain('print:block');
    expect(counts.textContent).toBe('2 weitere Zugänge ohne besondere Funktion · 1 Gast');
    // On paper the heads are plain text, the buttons go.
    expect(table().querySelector('th button')?.className).toContain('print:hidden');
    expect(table().querySelector('th span.print\\:inline')?.textContent).toBe('Administration');
    // Only names, functions, origins and departments: no IDs, addresses or states of accounts.
    expect(table().textContent).not.toMatch(/acc-|@|gesperrt|aktiv/i);
    expect(document.title).not.toMatch(/Anna|Bert|Carl|Erika/);

    await click([...main().querySelectorAll('button')].find((b) => b.textContent === 'Drucken')!);
    expect(print).toHaveBeenCalledOnce();
  });

  it('speaks English', async () => {
    stub();
    await open(PATH, 'en');
    expect(main().querySelector('h1')?.textContent).toBe('Who may do what?');
    expect(norm(cell('Bert Berg', 'schrift')?.textContent)).toBe('through group Schriftführer-Team');
    expect(norm(cell('Carl Clausen', 'leitung')?.textContent)).toBe('only department Jugend');
  });
});

describe('the ways to "Wer darf was?"', () => {
  it('stand on the function page and the list of people with both rights (AC 3)', async () => {
    stub();
    await open('/verwaltung/rollen');
    expect(main().querySelector('a[data-who-may-what]')?.getAttribute('href')).toBe(PATH);
    unmountAll();
    stub();
    await open('/verwaltung/personen');
    expect(main().querySelector('header a[data-who-may-what]')?.getAttribute('href')).toBe(PATH);
  });

  it('are missing without core.accounts.read', async () => {
    stub(rightsOnly('core.roles.read', 'core.members.read'));
    await open('/verwaltung/rollen');
    expect(main().querySelector('a[data-who-may-what]')).toBeNull();
    unmountAll();
    stub(rightsOnly('core.roles.read', 'core.members.read'));
    await open('/verwaltung/personen');
    expect(main().querySelector('a[data-who-may-what]')).toBeNull();
  });

  it('are missing on the list of people without core.roles.read', async () => {
    stub(rightsOnly('core.accounts.read', 'core.members.read'));
    await open('/verwaltung/personen');
    expect(main().querySelector('a[data-who-may-what]')).toBeNull();
  });
});
