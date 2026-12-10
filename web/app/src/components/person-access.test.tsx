import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { click, flush, jsonResponse, rightsOnly, SIGNED_IN } from '@/test/render';
import { apiMember, renderMembersApp, requests, stubMembersApi } from '@/test/members';
import { dept, deptId } from '@/test/departments';
import { PHONE, setDevice } from '@/test/media';
import { ADMIN, apiRole, KASSE, LEITUNG, LESER, rolesApi, type ApiRole } from '@/test/roles';
import { stubWebAuthn } from '@/test/webauthn';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn() }));

// The person page (spec personen-personenseite): "Role and account" and
// "What may <name> do?" for the account of a member.

const ME = 'acc-1';
const klaus = apiMember('Klaus', 'Kasse');
const sabine = apiMember('Sabine', 'Sauer');
type ApiAccount = Record<string, unknown> & { id: string };
const account = (id: string, name: string, memberId: string | null, more: Record<string, unknown> = {}): ApiAccount => ({
  id,
  display_name: name,
  created_at: '2026-10-01T08:00:00Z',
  member_id: memberId,
  status: 'active',
  disabled_at: null,
  disabled_reason: null,
  locked_roles: [],
  ...more,
});
const FB = deptId(1);
const DEPARTMENTS = [dept(1, 'Fußball'), dept(2, 'Tennis')];
const GROUPS = [{ id: 'g1', key: 'uebungsleiter', name: 'Übungsleiter', kind: 'manual', rule: null, count: 1 }];
const ROLLEN: ApiRole = apiRole('rollenwart', 'Rollenwart', ['core.roles.read', 'core.roles.write', 'core.members.read']);
const IMKER: ApiRole = apiRole('imker', 'Imker', ['core.members.read', 'imkerei.staende.lesen', 'imkerei.staende.schreiben']);

type Options = Parameters<typeof rolesApi>[0] & {
  accounts?: ApiAccount[];
  rights?: unknown;
  status?: unknown;
  extra?: (method: string, url: string, init?: RequestInit) => Response | undefined;
};

/** Klaus holds Kassenwart directly, Leser through the group of trainers and Abteilungsleitung for football. */
const KLAUS = {
  held: { admin: [ME], kassenwart: ['acc-2'] },
  viaGroups: { 'acc-2': { leser: ['g1'] } },
  scoped: { leitung: [{ principal: 'acc-2', department: FB }] },
};

function stub(options: Options = {}) {
  const api = rolesApi({ roles: [ADMIN, KASSE, LESER, LEITUNG, ROLLEN, IMKER], ...options });
  let accounts = options.accounts ?? [account(ME, 'Erika', null), account('acc-2', 'Klaus', klaus.id), account('acc-3', 'Sabine', sabine.id)];
  const { mock } = stubMembersApi({
    members: [klaus, sabine],
    rights: options.rights,
    status: options.status ?? { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } },
    override: (method, url, init) => {
      const extra = options.extra?.(method, url, init);
      if (extra) return extra;
      if (method === 'POST' && url === '/api/v1/auth/reauth/begin') return jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } });
      if (method === 'POST' && url === '/api/v1/auth/reauth/finish') return jsonResponse({});
      if (url === '/api/v1/accounts' && method === 'GET') return jsonResponse({ accounts });
      if (url === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
      const m = /^\/api\/v1\/accounts\/([^/]+)(?:\/(lock|unlock))?$/.exec(url);
      if (m) {
        const acc = accounts.find((a) => a.id === m[1]);
        if (!acc) return jsonResponse({ error: 'not_found' }, 404);
        if (method === 'DELETE') {
          accounts = accounts.filter((a) => a.id !== acc.id);
          return new Response(null, { status: 204 });
        }
        const next: ApiAccount =
          m[2] === 'lock'
            ? { ...acc, status: 'disabled', disabled_at: '2026-10-23T10:00:00Z', disabled_reason: 'admin', locked_roles: [] }
            : { ...acc, status: 'active', disabled_at: null, disabled_reason: null };
        accounts = accounts.map((a) => (a.id === acc.id ? next : a));
        return jsonResponse(next);
      }
      if (url === '/api/v1/groups') return jsonResponse({ groups: GROUPS });
      if (url === '/api/v1/departments') return jsonResponse({ departments: DEPARTMENTS });
      return api.handle(method, url, init);
    },
  });
  return { mock, api };
}

async function open(options: Options = {}, member = klaus) {
  const s = stub(options);
  const app = await renderMembersApp({ path: `/verwaltung/personen/${member.id}` });
  await flush();
  await flush();
  return { ...s, app };
}

const access = () => document.querySelector<HTMLElement>('main [data-person-access]')!;
const rights = () => document.querySelector<HTMLElement>('main [data-person-rights]');
const chip = (role: string, scoped = false) =>
  document.querySelector<HTMLElement>(`main [data-person-role="${role}"]${scoped ? '[data-scoped]' : ':not([data-scoped])'}`);

function button(root: ParentNode, text: string): HTMLButtonElement {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text || e.getAttribute('aria-label') === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
  if (!d) throw new Error('no open dialog');
  return d;
}

async function choose(dialog: HTMLDialogElement, name: string) {
  const label = [...dialog.querySelectorAll('label')].find((l) => l.textContent === name);
  if (!label) throw new Error(`no role "${name}"`);
  await click(label.querySelector('input'));
}

const writes = (mock: ReturnType<typeof stub>['mock']) => requests(mock).filter((r) => !r.startsWith('GET'));

describe('the person page', () => {
  it('shows the sections in order, under the name of the person', async () => {
    const { app } = await open(KLAUS);
    expect(app.container.querySelector('h1')?.textContent).toBe('Klaus Kasse');
    expect(document.title).not.toContain('Klaus');
    const headings = [...app.container.querySelectorAll('main h2')].map((h) => h.textContent);
    expect(headings.slice(0, 4)).toEqual(['Zugehörigkeit', 'Funktion und Zugang', 'Was darf Klaus Kasse?', 'Angaben']);
  });

  it('names where each role comes from: directly, through a group (link), only for a department', async () => {
    await open(KLAUS);
    expect(access().querySelector('[data-access-state]')?.textContent).toBe('Zugang: ja');
    expect(chip('kassenwart')?.querySelector('[data-origin="direct"]')?.textContent).toBe('direkt');
    const group = chip('leser')!.querySelector('[data-origin="group:g1"]')!;
    expect(group.textContent).toBe('über Gruppe Übungsleiter');
    expect(group.querySelector('a')?.getAttribute('href')).toBe('/verwaltung/gruppen/g1');
    expect(chip('leitung', true)?.querySelector('[data-origin="scoped"]')?.textContent).toBe('nur für Fußball');
    // The name of a role opens it.
    expect(chip('kassenwart')?.querySelector('a')?.getAttribute('href')).toBe('/verwaltung/rollen/kassenwart');
    // A role through a group cannot be taken here, a direct and a scoped one can.
    expect(chip('leser')?.querySelector('button')).toBeNull();
    expect(chip('kassenwart')?.querySelector('button')?.getAttribute('aria-label')).toBe('Funktion Kassenwart von Klaus Kasse entziehen');
    expect(chip('leitung', true)?.querySelector('button')).not.toBeNull();
  });

  it('gives a role with "Can: …" and a passkey, then shows chip and rights without reloading', async () => {
    let fresh = false;
    const webauthn = stubWebAuthn();
    const { mock } = await open({
      ...KLAUS,
      write: () => (fresh ? undefined : ((fresh = true), jsonResponse({ error: 'reauth_required' }, 403))),
    });
    expect(rights()?.querySelector('[data-rights-module="imkerei"]')).toBeNull();
    await click(button(access(), 'Funktion vergeben'));
    const dialog = openDialog();
    await choose(dialog, 'Imker');
    await flush();
    const can = dialog.querySelector('[data-role-can]')!;
    expect(can.textContent).toContain('Kann:');
    expect(can.textContent).toContain('Stände und Völker ansehen');
    expect(can.textContent).not.toContain('imkerei.');
    await click(button(dialog, 'Vergeben'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(webauthn.get).toHaveBeenCalled();
    expect(writes(mock).filter((r) => r.startsWith('PUT /api/v1/roles'))).toEqual([
      'PUT /api/v1/roles/imker/principals/acc-2',
      'PUT /api/v1/roles/imker/principals/acc-2',
    ]);
    expect(chip('imker')?.textContent).toContain('direkt');
    expect(rights()?.querySelector('[data-rights-module="imkerei"]')?.textContent).toContain('Stände pflegen');
  });

  it('says "Can: …" with at most five sentences and how many more', async () => {
    await open({ ...KLAUS, roles: [ADMIN, KASSE, LESER, LEITUNG, apiRole('viel', 'Viel', ['core.members.read', 'core.members.write', 'core.groups.read', 'core.groups.write', 'core.mail.broadcast', 'core.calendar.manage', 'core.roles.read'])] });
    await click(button(access(), 'Funktion vergeben'));
    await choose(openDialog(), 'Viel');
    await flush();
    const items = [...openDialog().querySelectorAll('[data-role-can] li')].map((li) => li.textContent);
    expect(items).toHaveLength(6);
    expect(items[5]).toBe('und 2 weitere');
  });

  it('takes a role given for one department and updates the rights', async () => {
    const { mock } = await open(KLAUS);
    await click(chip('leitung', true)!.querySelector('button'));
    await click(button(openDialog(), 'Entziehen'));
    await flush();
    await flush();
    expect(writes(mock)).toContain(`DELETE /api/v1/roles/leitung/scoped/acc-2/${FB}`);
    expect(chip('leitung', true)).toBeNull();
    expect(rights()?.textContent).not.toContain('Abteilungsleitung · nur Fußball');
  });

  it('greys out a role the person may not give, with the reason', async () => {
    await open({ ...KLAUS, held: { rollenwart: [ME], kassenwart: ['acc-2'] }, rights: rightsOnly('core.roles.read', 'core.roles.write', 'core.members.read', 'core.accounts.read') });
    const x = chip('kassenwart')!.querySelector('button')!;
    expect(x.getAttribute('aria-disabled')).toBe('true');
    expect(document.getElementById(x.getAttribute('aria-describedby')!)?.textContent).toBe(
      'Diese Funktion hat Rechte, die du selbst nicht hast. Niemand vergibt oder entzieht mehr, als er selbst hat.',
    );
  });

  it('says why the last administration cannot be taken', async () => {
    await open({ held: { admin: [ME, 'acc-2'] }, write: () => jsonResponse({ error: 'last_admin' }, 409) });
    await click(chip('admin')!.querySelector('button'));
    await click(button(openDialog(), 'Entziehen'));
    await flush();
    expect(access().querySelector('[aria-live="assertive"]:not(:empty)')?.textContent).toContain('Administration');
  });

  it('locks, unlocks and deletes under "More actions" with the calls of the accounts page', async () => {
    const { mock } = await open({ held: { admin: [ME] } });
    const more = access().querySelector<HTMLDetailsElement>('[data-more-actions]')!;
    expect(more.open).toBe(false);
    await click(button(more, 'Zugang von Klaus sperren'));
    await click(button(openDialog(), 'Sperren'));
    await flush();
    expect(access().querySelector('[data-access-state]')?.textContent).toContain('Zugang: gesperrt seit');
    expect(rights()?.querySelector('[data-rights-locked]')?.textContent).toBe('Mit gesperrtem Zugang darf Klaus Kasse nichts.');
    expect(rights()?.querySelector('[data-right-sentence]')).toBeNull();
    await click(button(access().querySelector('[data-more-actions]')!, 'Zugang von Klaus entsperren'));
    await click(button(openDialog(), 'Entsperren'));
    await flush();
    expect(access().querySelector('[data-access-state]')?.textContent).toBe('Zugang: ja');
    await click(button(access().querySelector('[data-more-actions]')!, 'Zugang von Klaus löschen'));
    await click(button(openDialog(), 'Endgültig löschen'));
    await flush();
    await flush();
    expect(writes(mock)).toEqual(['POST /api/v1/accounts/acc-2/lock', 'POST /api/v1/accounts/acc-2/unlock', 'DELETE /api/v1/accounts/acc-2']);
    expect(access().querySelector('[data-access-state]')?.textContent).toBe('Zugang: keiner');
    expect(rights()).toBeNull();
  });

  it('describes what locking does in a tooltip that keyboard focus opens', async () => {
    await open({ held: { admin: [ME] } });
    const lock = button(access(), 'Zugang von Klaus sperren');
    const described = lock.getAttribute('aria-describedby')!.split(' ').map((id) => document.getElementById(id)?.textContent);
    expect(described).toEqual(['Beendet alle Anmeldungen und nimmt die Funktionen. Beim Entsperren kannst du sie zurückgeben.']);
    const tip = lock.nextElementSibling as HTMLElement;
    expect(tip.getAttribute('role')).toBe('tooltip');
    expect(tip.hidden).toBe(true);
    // As after Tab: like a browser, jsdom shows no focus ring after a click.
    act(() => {
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab' }));
      lock.focus();
    });
    expect(tip.hidden).toBe(false);
    act(() => lock.blur());
    expect(tip.hidden).toBe(true);
  });

  it('shows why a role cannot be taken as the tooltip of its button', async () => {
    await open({ ...KLAUS, held: { rollenwart: [ME], kassenwart: ['acc-2'] }, rights: rightsOnly('core.roles.read', 'core.roles.write', 'core.members.read', 'core.accounts.read') });
    const x = chip('kassenwart')!.querySelector('button')!;
    const tip = x.nextElementSibling!;
    expect(tip.getAttribute('aria-hidden')).toBe('true');
    expect(tip.textContent).toBe('Diese Funktion hat Rechte, die du selbst nicht hast. Niemand vergibt oder entzieht mehr, als er selbst hat.');
    expect(x.getAttribute('aria-describedby')!.split(' ')).toHaveLength(1);
  });

  it('offers a new invitation when deleting the account (moved from the accounts page)', async () => {
    await open({ held: { admin: [ME] } });
    await click(button(access().querySelector('[data-more-actions]')!, 'Zugang von Klaus löschen'));
    expect(openDialog().textContent).toContain('kann neu eingeladen werden');
  });

  it('offers no new invitation when deleting the account of a member who left', async () => {
    await open({
      held: { admin: [ME] },
      accounts: [account(ME, 'Erika', null), account('acc-2', 'Klaus', klaus.id, { status: 'disabled', disabled_at: '2026-10-21T09:00:00Z', disabled_reason: 'member_left' })],
    });
    await click(button(access().querySelector('[data-more-actions]')!, 'Zugang von Klaus löschen'));
    const text = openDialog().textContent ?? '';
    expect(text).toContain('eine neue Einladung gibt es erst nach einer Neuaufnahme');
    expect(text).not.toContain('neu eingeladen');
  });

  it('says without an account that roles need one, and shows no rights', async () => {
    await open({ accounts: [account(ME, 'Erika', null)] }, sabine);
    expect(access().querySelector('[data-access-state]')?.textContent).toBe('Zugang: keiner');
    expect(access().querySelector('[data-roles-need-access]')?.textContent).toBe('Funktionen wirken erst mit Zugang.');
    expect(button(access(), 'Einladen')).toBeDefined();
    expect(rights()).toBeNull();
  });

  describe('an invitation that gives roles', () => {
    const OPEN = {
      id: 'inv-1',
      member_id: sabine.id,
      created_at: '2026-12-09T10:00:00Z',
      expires_at: '2026-12-16T10:00:00Z',
      roles: [{ role: 'kassenwart' }, { role: 'leitung', department: FB }],
    };
    const invites = (method: string, url: string, init?: RequestInit) => {
      if (url === '/api/v1/accounts/invites' && method === 'GET') return jsonResponse({ invites: [OPEN] });
      if (url.startsWith('/api/v1/accounts/invites/mail')) return jsonResponse({ available: false, reason: 'no_address' });
      if (url === '/api/v1/accounts/invites' && method === 'POST') {
        const b = JSON.parse(String(init?.body)) as Record<string, unknown>;
        return jsonResponse({ ...OPEN, id: 'inv-2', roles: b.roles ?? [], link: 'https://v.example.org/einladung#t', qr: { size: 21, modules: '0'.repeat(441) } }, 201);
      }
      return undefined;
    };

    it('says which roles come with the account and keeps them on a new link', async () => {
      const { mock } = await open({ accounts: [account(ME, 'Erika', null)], extra: invites }, sabine);
      expect(access().querySelector('[data-invite-roles]')?.textContent).toBe('Bekommt mit dem Zugang: Kassenwart, Abteilungsleitung (nur Fußball)');
      await click(button(access(), 'Neuen Link erzeugen'));
      await flush();
      const post = mock.mock.calls.find(([u, i]) => String(u) === '/api/v1/accounts/invites' && i?.method === 'POST');
      expect(JSON.parse(String(post?.[1]?.body))).toEqual({ member_id: sabine.id, roles: OPEN.roles });
    });

    it('names only the number without the right to see roles, and says a new link drops them', async () => {
      await open(
        { accounts: [account(ME, 'Erika', null)], extra: invites, rights: rightsOnly('core.members.read', 'core.accounts.read', 'core.accounts.invite') },
        sabine,
      );
      expect(access().querySelector('[data-invite-roles]')?.textContent).toBe('Bekommt mit dem Zugang 2 Funktionen.');
      expect(access().querySelector('[data-new-link-drops-roles]')?.textContent).toContain('Ein neuer Link vergibt keine Funktionen mehr.');
    });
  });

  it('explains what an account is', async () => {
    await open({ accounts: [account(ME, 'Erika', null)] }, sabine);
    expect(access().textContent).toContain('Zugang heißt: Die Person kann sich anmelden.');
  });

  it('marks roles for a department as no longer in effect once the member has left, and does not count them', async () => {
    await open({
      ...KLAUS,
      accounts: [account(ME, 'Erika', null), account('acc-2', 'Klaus', klaus.id, { member_left_on: '2020-01-01' })],
    });
    expect(chip('leitung', true)?.querySelector('[data-origin="left"]')?.textContent).toBe('wirkt nicht mehr (ausgetreten)');
    expect(chip('kassenwart')?.querySelector('[data-origin="left"]')).toBeNull();
    const r = rights()!;
    expect(r.textContent).not.toContain('Abteilungsleitung · nur Fußball');
    expect(r.querySelector('[data-reason="scoped"]')).toBeNull();
  });

  it('reads on a phone, without buttons to give, take, lock or delete', async () => {
    setDevice(PHONE);
    await open(KLAUS);
    expect(chip('kassenwart')?.textContent).toContain('direkt');
    expect(access().querySelectorAll('button[aria-label*="entziehen"]')).toHaveLength(0);
    expect([...access().querySelectorAll('button')].map((b) => b.textContent)).not.toContain('Funktion vergeben');
    expect(access().querySelector('button[aria-label*="sperren"], button[aria-label*="löschen"]')).toBeNull();
    expect(access().querySelector('[data-desktop-only-line]')).not.toBeNull();
    expect(rights()).not.toBeNull();
  });

  it('is gone without the right to read accounts', async () => {
    await open({ ...KLAUS, rights: rightsOnly('core.members.read', 'core.roles.read'), extra: (_m, url) => (url.startsWith('/api/v1/accounts') ? jsonResponse({ error: 'forbidden' }, 403) : undefined) });
    expect(document.querySelector('main [data-person-access]')).toBeNull();
    expect(rights()).toBeNull();
  });
});

describe('"What may <name> do?"', () => {
  it('says in sentences by module with the reasons, and what the person may not do', async () => {
    await open({ ...KLAUS, held: { admin: [ME], imker: ['acc-2'] } });
    const r = rights()!;
    const imkerei = r.querySelector('[data-rights-module="imkerei"]')!;
    expect(imkerei.querySelector('h3 a')?.getAttribute('href')).toBe('/verwaltung/module/imkerei');
    expect(imkerei.textContent).toContain('Stände und Völker ansehen');
    expect(imkerei.textContent).toContain('Funktion Imker');
    const core = r.querySelector('[data-rights-module="core"]')!;
    expect(core.textContent).toContain('Gruppe Übungsleiter');
    expect(core.textContent).toContain('Abteilungsleitung · nur Fußball');
    const not = r.querySelector('[data-rights-not]')!.textContent;
    expect(not).toMatch(/^Nicht: /);
    expect(not).toContain('Funktionen vergeben');
    expect(not).toContain('Mitglieder ändern');
  });

  it('names a module the person cannot use', async () => {
    await open(KLAUS);
    expect(rights()!.querySelector('[data-rights-not]')?.textContent).toContain('Imkerei nicht nutzen');
  });

  it('has no "Not" line for the administration, except explicit rights', async () => {
    await open({ held: { admin: [ME, 'acc-2'] } });
    expect(rights()!.querySelector('[data-rights-not]')).toBeNull();
    expect(rights()!.textContent).toContain('Funktion Administration');
  });

  it('shows IDs of rights only under "Technical rights"', async () => {
    await open({ ...KLAUS, held: { admin: [ME], imker: ['acc-2'] } });
    const main = document.querySelector('main')!.cloneNode(true) as HTMLElement;
    const technical = main.querySelector('[data-technical-rights]')!;
    expect(technical.textContent).toContain('core.members.read');
    expect(technical.textContent).toContain('imkerei.staende.lesen');
    technical.remove();
    expect(main.textContent).not.toMatch(/\bcore\.[a-z]+\.[a-z_]+/);
    expect(main.textContent).not.toContain('imkerei.staende');
  });

  it('lists who else has a role, with links to their pages, without the person', async () => {
    await open({ ...KLAUS, held: { admin: [ME], kassenwart: ['acc-2', 'acc-3'] } });
    const holders = [...rights()!.querySelectorAll<HTMLDetailsElement>('[data-role-holders]')].find((d) => d.dataset.roleHolders === 'kassenwart')!;
    expect(holders.querySelector('summary')?.textContent).toBe('Wer hat noch „Kassenwart“?');
    holders.open = true;
    holders.dispatchEvent(new Event('toggle'));
    await flush();
    await flush();
    const links = [...holders.querySelectorAll('a')].map((a) => [a.textContent, a.getAttribute('href')]);
    expect(links).toEqual([['Sabine', `/verwaltung/personen/${sabine.id}`]]);
  });

  it('is gone without the right to read roles', async () => {
    const { mock } = await open({ ...KLAUS, rights: rightsOnly('core.members.read', 'core.accounts.read') });
    expect(rights()).toBeNull();
    expect(requests(mock).some((r) => r.startsWith('GET /api/v1/roles'))).toBe(false);
  });
});
