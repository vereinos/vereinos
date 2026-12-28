import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { click, expectForbidden, flush, jsonResponse, rightsOnly, SIGNED_IN } from '@/test/render';
import { apiMember, renderMembersApp, requests, stubMembersApi } from '@/test/members';
import { ADMIN, apiRole, KASSE, LESER, rolesApi } from '@/test/roles';
import { PHONE, setDevice } from '@/test/media';
import { stubWebAuthn } from '@/test/webauthn';

const kasse = apiMember('Klaus', 'Kasse');
const schrift = apiMember('Sabine', 'Schrift');
const GUEST = { id: 'acc-9', display_name: 'Gert', created_at: '2026-10-21T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [], kind: 'guest', host_count: 1 };
const ACCOUNTS = [
  { id: 'acc-1', display_name: 'Vorstand', created_at: '2026-10-01T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] },
  { id: 'acc-2', display_name: 'Kassenwart', created_at: '2026-10-20T08:00:00Z', member_id: kasse.id, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] },
  GUEST,
];

function stub({ accounts = 200 }: { accounts?: number } = {}) {
  return stubMembersApi({
    members: [kasse, schrift],
    override: (method, url) => {
      if (!url.startsWith('/api/v1/accounts')) return undefined;
      if (accounts !== 200) return jsonResponse({ error: 'forbidden' }, accounts);
      if (method === 'GET' && url === '/api/v1/accounts') return jsonResponse({ accounts: ACCOUNTS });
      if (method === 'GET' && url === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
      return jsonResponse({ error: 'not_found' }, 404);
    },
  }).mock;
}

function section(root: Element, title: string): HTMLElement {
  const s = [...root.querySelectorAll<HTMLElement>('section')].find((e) => e.querySelector('h2')?.textContent === title);
  if (!s) throw new Error(`no section "${title}"`);
  return s;
}

describe('other accounts', () => {
  it.each([
    ['de', 'Gäste lädt ein Mitglied unter Profil und Einstellungen → Meine Helfer ein.'],
    ['en', 'A member invites guests under Profile and settings → My helpers.'],
  ] as const)('says where guests come from (%s)', async (language, text) => {
    stub();
    const app = await renderMembersApp({ path: '/verwaltung/konten', language });
    await flush();
    expect(app.container.querySelector('main')?.textContent).toContain(text);
  });

  it('is a tab of "Personen" and lists only guests and accounts without a person, without invitations', async () => {
    const mock = stub();
    const app = await renderMembersApp({ path: '/verwaltung' });
    await flush();
    const nav = [...app.container.querySelectorAll('nav a')].find((a) => a.textContent === 'Personen');
    expect(nav?.getAttribute('href')).toBe('/verwaltung/personen');
    await click(nav!);
    await flush();
    const tab = [...app.container.querySelectorAll<HTMLAnchorElement>('[data-people-tabs] a')].find((a) => a.textContent === 'Weitere Zugänge');
    expect(tab?.getAttribute('href')).toBe('/verwaltung/konten');
    await click(tab!);
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Weitere Zugänge');
    expect(document.title).toBe('Weitere Zugänge – VereinOS');
    expect(app.container.querySelector('[data-people-tabs] [aria-current="page"]')?.textContent).toBe('Weitere Zugänge');

    const accounts = section(app.container, 'Zugänge ohne Person');
    const rows = [...accounts.querySelectorAll(':scope > ul > li')].map((li) => li.textContent);
    expect(rows).toHaveLength(2);
    expect(rows[0]).toContain('Vorstand');
    expect(rows[0]).toContain('Mit keiner Person verknüpft');
    expect(rows[1]).toContain('Gert');
    expect(rows[1]).toContain('Gast');
    expect(app.text()).not.toContain('Kassenwart');
    expect(app.text()).not.toContain('Offene Einladungen');
    const toPeople = app.container.querySelector('[data-to-people] a');
    expect(app.container.querySelector('[data-to-people]')?.textContent).toContain('Funktionen von Personen vergibst du auf der Seite der Person.');
    // No open invitations: no line about them.
    expect(app.container.querySelector('[data-open-invites]')).toBeNull();
    expect(toPeople?.getAttribute('href')).toBe('/verwaltung/personen');
    // The list of people before it read the invitations once, this page reads only their number.
    expect(requests(mock).filter((r) => r.includes('/api/v1/accounts/invites') && r.startsWith('GET')).length).toBeLessThanOrEqual(2);
  });

  it.each([
    ['with', ['core.accounts.read', 'core.members.read'], '2 Einladungen sind noch offen.', '/verwaltung/personen?zugang=eingeladen'],
    ['without', ['core.accounts.read'], '2 Einladungen sind noch offen. Ansehen und widerrufen kann sie nur, wer das Recht „Mitglieder lesen“ hat.', null],
  ])('names the number of open invitations, without names, %s core.members.read', async (_, rights, text, href) => {
    stubMembersApi({
      rights: rightsOnly(...rights),
      override: (method, url) => {
        if (method === 'GET' && url === '/api/v1/accounts') return jsonResponse({ accounts: ACCOUNTS });
        if (method === 'GET' && url === '/api/v1/accounts/invites') {
          const invite = (id: string, memberId: string) => ({ id, member_id: memberId, created_at: '2026-10-21T08:00:00Z', expires_at: '2026-10-28T08:00:00Z' });
          return jsonResponse({ invites: [invite('i1', kasse.id), invite('i2', schrift.id)] });
        }
        return undefined;
      },
    });
    const app = await renderMembersApp({ path: '/verwaltung/konten' });
    await flush();
    const line = app.container.querySelector('[data-open-invites]');
    expect(line?.textContent).toContain(text);
    expect(line?.textContent).not.toContain('Klaus');
    expect(line?.querySelector('a')?.getAttribute('href') ?? null).toBe(href);
  });

  it('says so without the right to read accounts', async () => {
    stub({ accounts: 403 });
    const app = await renderMembersApp({ path: '/verwaltung/konten' });
    await flush();
    expectForbidden(app.container);
    expect(app.container.querySelectorAll('main section')).toHaveLength(0);
  });
});

describe('locking, unlocking and deleting accounts', () => {
  const ME = 'acc-1';
  const KONTEN = apiRole('kontenwart', 'Kontenwart', [
    'core.roles.read',
    'core.roles.write',
    'core.accounts.read',
    'core.accounts.manage',
    'core.members.read',
  ]);
  const base = {
    created_at: '2026-10-01T08:00:00Z',
    member_id: null as string | null,
    status: 'active',
    disabled_at: null as string | null,
    disabled_reason: null as string | null,
    locked_roles: [] as string[],
  };
  const LIST = () => [
    { ...base, id: ME, display_name: 'Vorstand' },
    // Without a person: only those are on this page. The buttons are the
    // same as on the person page (account-actions).
    { ...base, id: 'acc-2', display_name: 'Klaus' },
    {
      ...base,
      id: 'acc-3',
      display_name: 'Sabine',
      status: 'disabled',
      disabled_at: '2026-10-22T09:00:00Z',
      disabled_reason: 'admin',
      locked_roles: ['leser', 'kassenwart', 'admin', 'geloescht'],
    },
    { ...base, id: 'acc-4', display_name: 'Udo', status: 'disabled', disabled_at: '2026-10-21T09:00:00Z', disabled_reason: 'member_left' },
    { ...base, id: 'acc-5', display_name: 'Tom', status: 'disabled', disabled_at: '2026-11-10T09:00:00Z', disabled_reason: 'member_left', kind: 'guest', host_count: 0 },
  ];

  type Kind = 'lock' | 'unlock' | 'delete';

  function manage({
    held = { admin: [ME] },
    answer,
    status,
    list,
    rights,
  }: {
    held?: Record<string, string[]>;
    /** Answer of GET /api/v1/me/rights; admin by default. */
    rights?: unknown;
    /** Status of GET /api/v1/roles instead of the list, e.g. 403. */
    list?: number;
    answer?: (kind: Kind, id: string) => Response | Promise<Response> | undefined;
    status?: unknown;
  } = {}) {
    const api = rolesApi({ roles: [ADMIN, KASSE, LESER, KONTEN], held, list });
    let accounts = LIST();
    const bodies: unknown[] = [];
    let fresh = false;
    const { mock } = stubMembersApi({
      members: [kasse],
      status,
      rights,
      override: (method, url, init) => {
        if (method === 'POST' && url === '/api/v1/auth/reauth/begin') return jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } });
        if (method === 'POST' && url === '/api/v1/auth/reauth/finish') {
          fresh = true;
          return jsonResponse({});
        }
        if (url === '/api/v1/accounts' && method === 'GET') return jsonResponse({ accounts });
        if (url === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
        const m = /^\/api\/v1\/accounts\/([^/]+)(?:\/(lock|unlock))?$/.exec(url);
        if (m) {
          const id = m[1]!;
          const kind: Kind = (m[2] as Kind | undefined) ?? 'delete';
          if (kind === 'unlock') bodies.push(JSON.parse(String(init?.body)));
          if (status && !fresh) return jsonResponse({ error: 'reauth_required' }, 403);
          const special = answer?.(kind, id);
          if (special) return special;
          const acc = accounts.find((a) => a.id === id);
          if (!acc) return jsonResponse({ error: 'not_found' }, 404);
          if (kind === 'delete') {
            accounts = accounts.filter((a) => a.id !== id);
            for (const set of api.holders.values()) set.delete(id);
            return new Response(null, { status: 204 });
          }
          let next;
          if (kind === 'lock') {
            const roles = [...api.holders].filter(([, set]) => set.has(id)).map(([role]) => role);
            for (const set of api.holders.values()) set.delete(id);
            next = { ...acc, status: 'disabled', disabled_at: '2026-10-23T10:00:00Z', disabled_reason: 'admin', locked_roles: roles };
          } else {
            const restore = (bodies[bodies.length - 1] as { restore_roles: string[] }).restore_roles;
            for (const role of restore) api.holders.get(role)?.add(id);
            next = { ...acc, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] };
          }
          accounts = accounts.map((a) => (a.id === id ? next : a));
          return jsonResponse(next);
        }
        return api.handle(method, url);
      },
    });
    return { mock, bodies, holders: api.holders };
  }

  async function open(options: Parameters<typeof manage>[0] = {}) {
    const s = manage(options);
    const app = await renderMembersApp({ path: '/verwaltung/konten' });
    await flush();
    return { ...s, app };
  }

  function row(name: string): HTMLLIElement {
    const li = [...document.querySelectorAll<HTMLLIElement>('main section li')].find(
      (e) => e.querySelector('p')?.firstChild?.textContent === name,
    );
    if (!li) throw new Error(`no account "${name}"`);
    return li;
  }

  function button(root: ParentNode, text: string): HTMLButtonElement {
    const b = [...root.querySelectorAll('button')].find(
      (e) => e.textContent?.trim() === text || e.getAttribute('aria-label') === text,
    );
    if (!b) throw new Error(`no button "${text}"`);
    return b;
  }

  const actionTexts = (root: ParentNode) =>
    [...root.querySelectorAll('button')]
      .map((b) => b.textContent?.trim() ?? '')
      .filter((t) => ['Sperren', 'Entsperren', 'Löschen'].includes(t));

  function openDialog(): HTMLDialogElement {
    const d = [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
    if (!d) throw new Error('no open dialog');
    return d;
  }

  const reason = (el: Element) => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent ?? '';
  const alertText = () => document.querySelector('main [aria-live="assertive"]:not(:empty)')?.textContent ?? '';
  const politeText = () => [...document.querySelectorAll('main [aria-live="polite"]')].map((e) => e.textContent).join('|');
  type Mock = ReturnType<typeof manage>['mock'];
  const manageRequests = (mock: Mock) => requests(mock).filter((r) => /\/api\/v1\/accounts\/acc/.test(r));
  const count = (mock: Mock, request: string) => requests(mock).filter((r) => r === request).length;

  async function escape(dialog: HTMLDialogElement) {
    await act(async () => {
      dialog.dispatchEvent(new Event('cancel', { cancelable: true }));
    });
  }

  it('shows locked accounts with date and reason, and when unlocking is not possible', async () => {
    await open();
    expect(row('Sabine').textContent).toContain('Gesperrt seit 22.10.2026');
    expect(row('Sabine').textContent).toContain('(von der Administration)');
    expect(row('Udo').textContent).toContain('(Mitglied ausgetreten)');
    expect(row('Klaus').textContent).not.toContain('Gesperrt');
    expect(document.querySelector('main')?.textContent).not.toMatch(/disabled|locked/i);

    expect(actionTexts(row('Klaus'))).toEqual(['Sperren', 'Löschen']);
    expect(actionTexts(row('Sabine'))).toEqual(['Entsperren', 'Löschen']);
    expect(button(row('Sabine'), 'Zugang von Sabine entsperren').getAttribute('aria-disabled')).toBeNull();
    const udo = button(row('Udo'), 'Zugang von Udo entsperren');
    expect(udo.getAttribute('aria-disabled')).toBe('true');
    expect(reason(udo)).toContain('Das Mitglied ist ausgetreten');
    await click(udo);
    expect(document.querySelector('dialog[open]')).toBeNull();
  });

  it('keeps the accounts and their roles on a phone, without buttons but the report', async () => {
    setDevice(PHONE);
    await open();
    const notices = document.querySelectorAll('main [data-desktop-only="accounts"]');
    expect(notices).toHaveLength(1);
    expect(notices[0]?.textContent).toContain('Bitte am Computer erledigen');
    expect(row('Klaus').textContent).toContain('Mit keiner Person verknüpft');
    expect(row('Vorstand').textContent).toContain('Administration');
    for (const name of ['Vorstand', 'Klaus', 'Sabine', 'Udo']) {
      expect(actionTexts(row(name))).toEqual([]);
      // Only the disclosure of where the roles come from, which reads.
      expect([...row(name).querySelectorAll('button')].filter((b) => !b.closest('[data-role-origins]'))).toHaveLength(0);
    }
    expect([...row('Klaus').querySelectorAll('a')].map((a) => a.textContent)).toContain('Auskunft');
  });

  it.each([
    ['without core.accounts.manage', { held: { leser: [ME] } }],
    ['without core.roles.read', { list: 403 }],
  ])('offers no buttons %s', async (_, options) => {
    await open(options);
    for (const name of ['Vorstand', 'Klaus', 'Sabine', 'Udo']) expect(actionTexts(row(name))).toEqual([]);
  });

  it('disables the buttons of the own account with a reason', async () => {
    const { mock } = await open();
    for (const label of ['Zugang von Vorstand sperren', 'Zugang von Vorstand löschen']) {
      const b = button(row('Vorstand'), label);
      expect(b.getAttribute('aria-disabled')).toBe('true');
      expect(reason(b)).toContain('Deinen eigenen Zugang');
      await click(b);
    }
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(manageRequests(mock)).toEqual([]);
  });

  it.each([
    ['the only active administration', { kontenwart: [ME], admin: ['acc-2'] }, 'Gib zuerst einer weiteren Person die Administration'],
    ['a role out of reach', { kontenwart: [ME], kassenwart: ['acc-2'] }, 'eine Funktion, die du nicht entziehen darfst'],
  ])('explains before locking or deleting %s', async (_, held, text) => {
    await open({ held });
    for (const label of ['Zugang von Klaus sperren', 'Zugang von Klaus löschen']) {
      const b = button(row('Klaus'), label);
      expect(b.getAttribute('aria-disabled')).toBe('true');
      expect(reason(b)).toContain(text);
    }
    expect(button(row('Sabine'), 'Zugang von Sabine löschen').getAttribute('aria-disabled')).toBeNull();
  });

  it.each([
    [
      'Klaus',
      'Zugang von Klaus sperren',
      'Zugang sperren?',
      ['entzogen und gemerkt', 'Alle Anmeldungen enden', 'niemand mehr anmelden', 'später wieder entsperren'],
    ],
    ['Sabine', 'Zugang von Sabine entsperren', 'Zugang entsperren?', ['wieder anmelden', 'Leser']],
    [
      'Klaus',
      'Zugang von Klaus löschen',
      'Zugang endgültig löschen?',
      ['endgültig', 'Passkeys', 'Authenticator-App', 'Anmeldungen', 'gemerkten'],
    ],
  ])('asks before acting on %s (%s); Cancel has the focus, Escape sends nothing', async (name, label, title, texts) => {
    const { mock } = await open();
    await click(button(row(name), label));
    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe(title);
    for (const text of texts) expect(dialog.textContent).toContain(text);
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    const confirm = [...dialog.querySelectorAll('button')].pop()!;
    expect(confirm.className).toContain('bg-destructive');
    await escape(dialog);
    await flush();
    expect(dialog.open).toBe(false);
    expect(manageRequests(mock)).toEqual([]);
  });

  it('says once that the account can sign in again, then asks for the roles', async () => {
    await open();
    await click(button(row('Sabine'), 'Zugang von Sabine entsperren'));
    const dialog = openDialog();
    expect(dialog.textContent?.split('kann sich danach wieder anmelden').length).toBe(2);
    expect(dialog.querySelector('legend')?.textContent).toBe('Diese Funktionen hatte die Person vor dem Sperren. Welche soll sie wieder bekommen?');
  });

  it('offers the access report of every account with core.privacy.manage only', async () => {
    await open();
    const link = [...row('Tom').querySelectorAll('a')].find((a) => a.textContent === 'Auskunft');
    expect(link?.getAttribute('href')).toBe('/verwaltung/konten/acc-5/auskunft');
    expect(link?.getAttribute('aria-label')).toBe('Auskunft für Tom');
    expect(row('Klaus').querySelector('a[href="/verwaltung/konten/acc-2/auskunft"]')).not.toBeNull();
  });

  it('hands the report name and kind as router state, not in the URL', async () => {
    await open();
    const link = [...row('Tom').querySelectorAll('a')].find((a) => a.textContent === 'Auskunft')!;
    await click(link);
    await flush();
    const main = document.querySelector('main')!;
    expect(main.querySelector('h1')?.textContent).toBe('Auskunft für Tom');
    expect(main.textContent).toContain('Gast');
    expect(link.getAttribute('href')).not.toContain('Tom');
  });

  it('offers no access report without core.privacy.manage', async () => {
    await open({ rights: rightsOnly('core.accounts.read', 'core.accounts.manage', 'core.roles.read', 'core.roles.write', 'core.members.read') });
    expect(actionTexts(row('Klaus'))).toEqual(['Sperren', 'Löschen']);
    expect(document.querySelector('main a[href$="/auskunft"]')).toBeNull();
    await click(button(row('Tom'), 'Zugang von Tom löschen'));
    expect(openDialog().textContent).not.toContain('Auskunft');
  });

  it('tells what deleting a guest ends, and offers the report first', async () => {
    await open();
    await click(button(row('Tom'), 'Zugang von Tom löschen'));
    const dialog = openDialog();
    const text = dialog.textContent ?? '';
    expect(dialog.querySelector('h2')?.textContent).toBe('Zugang endgültig löschen?');
    for (const want of ['Geräte-Anmeldungen und Passkeys', 'allen Gastgebern', 'sehen den Helfer nicht mehr', 'in den Modulen', 'Brauchst du vorher eine Auskunft?'])
      expect(text).toContain(want);
    for (const not of ['Mitglied', 'Funktionen', 'Authenticator-App', 'eingeladen']) expect(text).not.toContain(not);
    expect(dialog.querySelector('a')?.getAttribute('href')).toBe('/verwaltung/konten/acc-5/auskunft');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
  });

  it('keeps the questions for a regular account', async () => {
    await open();
    await click(button(row('Klaus'), 'Zugang von Klaus löschen'));
    const text = openDialog().textContent ?? '';
    for (const want of ['alle Passkeys', 'die Authenticator-App', 'alle Anmeldungen', 'alle Funktionen, auch die gemerkten']) expect(text).toContain(want);
    // Without a person there is nobody to invite again (person page: person-access.test).
    expect(text).not.toContain('neu eingeladen');
    expect(text).not.toContain('Gastgeber');
    expect(text).not.toContain('Auskunft');
  });

  it('dims all buttons while a call runs', async () => {
    let finish: (r: Response) => void = () => {};
    await open({ answer: (k) => (k === 'lock' ? new Promise<Response>((resolve) => (finish = resolve)) : undefined) });
    await click(button(row('Klaus'), 'Zugang von Klaus sperren'));
    await click(button(openDialog(), 'Sperren'));
    await flush();
    for (const b of [button(row('Sabine'), 'Zugang von Sabine entsperren'), button(row('Klaus'), 'Zugang von Klaus löschen')]) {
      expect(b.getAttribute('aria-disabled')).toBe('true');
      expect(b.className.split(' ')).toContain('opacity-38');
    }
    finish(jsonResponse({ error: 'self' }, 409));
    await flush();
    const sabine = button(row('Sabine'), 'Zugang von Sabine entsperren');
    expect(sabine.getAttribute('aria-disabled')).toBeNull();
    expect(sabine.className.split(' ')).not.toContain('opacity-38');
  });

  it('preselects the remembered roles that can be given back and sends exactly the choice', async () => {
    const { mock, bodies } = await open({ held: { kontenwart: [ME] } });
    const rolesBefore = count(mock, 'GET /api/v1/roles');
    await click(button(row('Sabine'), 'Zugang von Sabine entsperren'));
    const dialog = openDialog();
    const boxes = [...dialog.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')];
    // A remembered role that no longer exists is not shown.
    expect(boxes.map((b) => b.closest('label')?.textContent)).toEqual(['Leser', 'Kassenwart', 'Administration']);
    const [leser, kassenwart, admin] = boxes as [HTMLInputElement, HTMLInputElement, HTMLInputElement];
    expect(leser.checked).toBe(true);
    expect(leser.getAttribute('aria-disabled')).toBeNull();
    for (const [box, text] of [
      [kassenwart, 'Rechte, die du selbst nicht hast'],
      [admin, 'nur vergeben oder entziehen, wer sie selbst hat'],
    ] as const) {
      expect(box.checked).toBe(false);
      expect(box.getAttribute('aria-disabled')).toBe('true');
      expect(reason(box)).toContain(text);
    }
    await click(kassenwart);
    expect(kassenwart.checked).toBe(false);

    await click(button(dialog, 'Entsperren'));
    await flush();
    expect(bodies).toEqual([{ restore_roles: ['leser'] }]);
    expect(manageRequests(mock)).toEqual(['POST /api/v1/accounts/acc-3/unlock']);
    expect(row('Sabine').textContent).not.toContain('Gesperrt');
    expect(politeText()).toContain('Der Zugang von Sabine ist entsperrt.');
    expect(document.activeElement).toBe(button(row('Sabine'), 'Zugang von Sabine sperren'));
    expect(count(mock, 'GET /api/v1/roles')).toBe(rolesBefore + 1);
    expect([...row('Sabine').querySelectorAll('[role="group"] li')].map((c) => c.querySelector('span')?.textContent)).toEqual(['Leser']);
  });

  it('sends an empty restore_roles when nothing is chosen', async () => {
    const { bodies } = await open();
    await click(button(row('Sabine'), 'Zugang von Sabine entsperren'));
    const dialog = openDialog();
    const boxes = [...dialog.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')];
    expect(boxes.map((b) => b.checked)).toEqual([true, true, true]);
    for (const box of boxes) await click(box);
    await click(button(dialog, 'Entsperren'));
    await flush();
    expect(bodies).toEqual([{ restore_roles: [] }]);
  });

  it('locks, reloads the roles and moves the focus to Unlock', async () => {
    const { mock } = await open({ held: { admin: [ME], kassenwart: ['acc-2'] } });
    const rolesBefore = count(mock, 'GET /api/v1/roles');
    await click(button(row('Klaus'), 'Zugang von Klaus sperren'));
    await click(button(openDialog(), 'Sperren'));
    await flush();
    expect(manageRequests(mock)).toEqual(['POST /api/v1/accounts/acc-2/lock']);
    expect(row('Klaus').textContent).toContain('Gesperrt seit 23.10.2026');
    expect(politeText()).toContain('Der Zugang von Klaus ist gesperrt.');
    expect(document.activeElement).toBe(button(row('Klaus'), 'Zugang von Klaus entsperren'));
    expect(count(mock, 'GET /api/v1/roles')).toBe(rolesBefore + 1);
  });

  it('deletes, removes the account and moves the focus to the heading', async () => {
    const { mock } = await open();
    await click(button(row('Klaus'), 'Zugang von Klaus löschen'));
    const items = [...openDialog().querySelectorAll('li')].map((li) => li.textContent);
    expect(items.at(-1)).toBe('die Daten des Zugangs in den Modulen, außer was gesetzlich aufbewahrt werden muss');
    await click(button(openDialog(), 'Endgültig löschen'));
    await flush();
    expect(manageRequests(mock)).toEqual(['DELETE /api/v1/accounts/acc-2']);
    expect(() => row('Klaus')).toThrow();
    expect(document.activeElement?.tagName).toBe('H2');
    expect(document.activeElement?.textContent).toBe('Zugänge ohne Person');
    expect(politeText()).toContain('Der Zugang von Klaus ist gelöscht.');
  });

  const targets: Record<Kind, [string, string, string]> = {
    lock: ['Klaus', 'Zugang von Klaus sperren', 'Sperren'],
    unlock: ['Sabine', 'Zugang von Sabine entsperren', 'Entsperren'],
    delete: ['Klaus', 'Zugang von Klaus löschen', 'Endgültig löschen'],
  };

  it.each([
    ['self', 'lock', 409, 'Deinen eigenen Zugang kannst du nicht sperren oder löschen.'],
    ['last_admin', 'delete', 409, 'Gib zuerst einer weiteren Person die Administration.'],
    ['member_left', 'unlock', 409, 'Wende dich an den Vorstand'],
    ['forbidden', 'lock', 403, 'Niemand vergibt oder entzieht mehr, als er selbst hat'],
    ['not_found', 'delete', 404, 'Das gibt es nicht mehr. Die Anzeige ist jetzt aktuell.'],
  ] as const)('explains %s', async (code, kind, httpStatus, text) => {
    const { mock } = await open({ answer: (k) => (k === kind ? jsonResponse({ error: code }, httpStatus) : undefined) });
    const listBefore = count(mock, 'GET /api/v1/accounts');
    const [name, label, confirm] = targets[kind];
    await click(button(row(name), label));
    await click(button(openDialog(), confirm));
    await flush();
    expect(alertText()).toContain(text);
    expect(document.querySelector('main')?.textContent).not.toContain('Erneut versuchen');
    expect(count(mock, 'GET /api/v1/accounts')).toBe(code === 'not_found' ? listBefore + 1 : listBefore);
  });

  it('reloads the list when the remembered roles changed', async () => {
    const { mock } = await open({
      answer: (k) =>
        k === 'unlock' ? jsonResponse({ error: 'invalid', fields: { restore_roles: 'not_locked' } }, 400) : undefined,
    });
    const listBefore = count(mock, 'GET /api/v1/accounts');
    await click(button(row('Sabine'), 'Zugang von Sabine entsperren'));
    await click(button(openDialog(), 'Entsperren'));
    await flush();
    expect(alertText()).toContain('Die gemerkten Funktionen haben sich inzwischen geändert');
    expect(count(mock, 'GET /api/v1/accounts')).toBe(listBefore + 1);
  });

  it('explains that a leaving member gets no roles back', async () => {
    const { mock } = await open({
      answer: (k) =>
        k === 'unlock' ? jsonResponse({ error: 'invalid', fields: { restore_roles: 'member_leaving' } }, 400) : undefined,
    });
    const listBefore = count(mock, 'GET /api/v1/accounts');
    await click(button(row('Sabine'), 'Zugang von Sabine entsperren'));
    await click(button(openDialog(), 'Entsperren'));
    await flush();
    expect(alertText()).toContain('Für diese Person ist ein Austritt eingetragen');
    expect(alertText()).toContain('ohne Funktionen zu entsperren');
    expect(document.querySelector('main')?.textContent).not.toContain('Erneut versuchen');
    expect(count(mock, 'GET /api/v1/accounts')).toBe(listBefore);
    expect(row('Sabine').textContent).toContain('Gesperrt');
  });

  it('offers to try again after other errors', async () => {
    let fail = true;
    const { mock } = await open({
      answer: (k) => (k === 'lock' && fail ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    await click(button(row('Klaus'), 'Zugang von Klaus sperren'));
    await click(button(openDialog(), 'Sperren'));
    await flush();
    expect(alertText()).toContain('Das hat nicht geklappt');
    fail = false;
    await click(button(document.querySelector('main')!, 'Erneut versuchen'));
    await flush();
    expect(manageRequests(mock)).toEqual(['POST /api/v1/accounts/acc-2/lock', 'POST /api/v1/accounts/acc-2/lock']);
    expect(row('Klaus').textContent).toContain('Gesperrt');
    expect(alertText()).toBe('');
  });

  describe('fresh confirmation', () => {
    const status = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } };

    it('asks for it and repeats the call once', async () => {
      stubWebAuthn();
      const { mock } = await open({ status });
      await click(button(row('Klaus'), 'Zugang von Klaus sperren'));
      await click(button(openDialog(), 'Sperren'));
      await flush();
      const dialog = openDialog();
      expect(dialog.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
      await click(button(dialog, 'Mit Passkey bestätigen'));
      await flush();
      expect(dialog.open).toBe(false);
      expect(manageRequests(mock)).toEqual(['POST /api/v1/accounts/acc-2/lock', 'POST /api/v1/accounts/acc-2/lock']);
      expect(row('Klaus').textContent).toContain('Gesperrt');
    });

    it('shows no error when cancelled', async () => {
      stubWebAuthn();
      const { mock } = await open({ status });
      await click(button(row('Klaus'), 'Zugang von Klaus löschen'));
      await click(button(openDialog(), 'Endgültig löschen'));
      await flush();
      await click(button(openDialog(), 'Abbrechen'));
      await flush();
      expect(document.querySelector('dialog[open]')).toBeNull();
      expect(manageRequests(mock)).toEqual(['DELETE /api/v1/accounts/acc-2']);
      expect(row('Klaus').textContent).toContain('Klaus');
      expect(alertText()).toBe('');
    });
  });
});
