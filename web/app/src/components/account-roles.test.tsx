import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { createI18n } from '@/i18n';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { AuthProvider } from '@/lib/auth-context';
import { reloadPage } from '@/lib/reload';
import { click, flush, jsonResponse, render, SIGNED_IN } from '@/test/render';
import { renderMembersApp, requests, stubMembersApi } from '@/test/members';
import { ADMIN, LESER, rolesApi } from '@/test/roles';
import { stubWebAuthn } from '@/test/webauthn';
import { AccountRoles, useRoleAssignments, type RoleAccount } from './account-roles';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn() }));

const ME = 'acc-1';
const ACCOUNTS = [
  { id: ME, display_name: 'Vorstand', created_at: '2026-10-01T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] },
  { id: 'acc-2', display_name: 'Klaus', created_at: '2026-10-20T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] },
  { id: 'acc-3', display_name: 'Sabine', created_at: '2026-10-21T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] },
];

type RolesOptions = Parameters<typeof rolesApi>[0];

function stub(options: RolesOptions & { status?: unknown; extra?: (method: string, url: string) => Response | undefined } = {}) {
  const api = rolesApi(options);
  const { mock } = stubMembersApi({
    status: options.status,
    override: (method, url) => {
      const extra = options.extra?.(method, url);
      if (extra) return extra;
      if (url === '/api/v1/accounts') return jsonResponse({ accounts: ACCOUNTS });
      if (url === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
      return api.handle(method, url);
    },
  });
  return { mock, holders: api.holders };
}

async function open(options: RolesOptions & { status?: unknown; extra?: (method: string, url: string) => Response | undefined } = {}) {
  const s = stub(options);
  const app = await renderMembersApp({ path: '/verwaltung/konten' });
  await flush();
  return { ...s, app };
}

/** The list entry of an account. */
function row(name: string): HTMLLIElement {
  const li = [...document.querySelectorAll<HTMLLIElement>('main section li')].find(
    (e) => e.querySelector('p')?.textContent === name,
  );
  if (!li) throw new Error(`no account "${name}"`);
  return li;
}

/** The buttons of the roles, without the disclosure of their origins, which only reads. */
const ownButtons = (el: Element) => [...el.querySelectorAll('button')].filter((b) => !b.closest('[data-role-origins]'));
const chips = (li: Element) => [...li.querySelectorAll('[role="group"] li')].map((c) => c.querySelector('span')?.textContent);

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

const roleRequests = (mock: ReturnType<typeof stub>['mock']) =>
  requests(mock).filter((r) => r.includes('/api/v1/roles') && !r.startsWith('GET'));

const alertText = () => document.querySelector('main [aria-live="assertive"]:not(:empty)')?.textContent ?? '';
const statusText = () => [...document.querySelectorAll('main [aria-live="polite"]')].map((e) => e.textContent).join('');

async function choose(dialog: HTMLDialogElement, name: string) {
  const label = [...dialog.querySelectorAll('label')].find((l) => l.textContent === name);
  if (!label) throw new Error(`no option "${name}"`);
  await click(label.querySelector('input'));
}

async function submitDialog(dialog: HTMLDialogElement) {
  await click(button(dialog, 'Vergeben'));
  await flush();
}

describe('roles on the accounts page', () => {
  it('shows the roles of every account, or that it has none', async () => {
    const { mock } = await open({ held: { admin: [ME], kassenwart: ['acc-2'], leser: ['acc-2'] } });
    expect(chips(row('Vorstand'))).toEqual(['Administration']);
    expect(chips(row('Klaus'))).toEqual(['Kassenwart', 'Leser']);
    expect(row('Sabine').textContent).toContain('Keine Funktion – kann nichts sehen oder ändern');
    // Roles once, own roles once, holders once per role: independent of the number of accounts.
    const gets = requests(mock).filter((r) => r.startsWith('GET /api/v1/roles'));
    expect(gets).toHaveLength(2 + 5);
    expect(gets).toContain(`GET /api/v1/roles?principal=${ME}`);
  });

  it('shows accounts as before without the right to read roles', async () => {
    const { app } = await open({ list: 403 });
    expect(row('Vorstand').textContent).not.toContain('Funktionen');
    expect(document.querySelectorAll('[role="group"]')).toHaveLength(0);
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
    expect(alertText()).toBe('');
    expect(app.text()).toContain('Zugänge ohne Person');
  });

  it('offers no buttons with read access only', async () => {
    await open({ held: { leser: [ME], kassenwart: ['acc-2'] } });
    expect(chips(row('Klaus'))).toEqual(['Kassenwart']);
    expect(ownButtons(row('Klaus'))).toHaveLength(0);
    expect(ownButtons(row('Vorstand'))).toHaveLength(0);
  });

  it('explains to a non-admin which roles are out of reach', async () => {
    const { mock } = await open({ held: { rollenwart: [ME], kassenwart: ['acc-2'], leser: ['acc-2'], admin: ['acc-3'] } });
    const klaus = row('Klaus');
    const kasse = button(klaus, 'Funktion Kassenwart von Klaus entziehen');
    expect(kasse.getAttribute('aria-disabled')).toBe('true');
    const reason = document.getElementById(kasse.getAttribute('aria-describedby')!);
    expect(reason?.textContent).toContain('Rechte, die du selbst nicht hast');
    expect(button(klaus, 'Funktion Leser von Klaus entziehen').getAttribute('aria-disabled')).toBeNull();
    const admin = button(row('Sabine'), 'Funktion Administration von Sabine entziehen');
    expect(admin.getAttribute('aria-disabled')).toBe('true');
    expect(document.getElementById(admin.getAttribute('aria-describedby')!)?.textContent).toContain('wer sie selbst hat');
    await click(kasse);
    expect(document.querySelector('dialog[open]')).toBeNull();

    await click(button(klaus, 'Funktion vergeben an Klaus'));
    const dialog = openDialog();
    const option = (name: string) =>
      [...dialog.querySelectorAll('label')].find((l) => l.textContent === name)!.querySelector('input')!;
    expect([...dialog.querySelectorAll('label')].map((l) => l.textContent)).toEqual(['Administration', 'Rollenwart', 'Imker']);
    expect(option('Administration').getAttribute('aria-disabled')).toBe('true');
    expect(dialog.querySelector(`#${CSS.escape(option('Administration').getAttribute('aria-describedby')!)}`)?.textContent).toContain(
      'wer sie selbst hat',
    );
    expect(option('Imker').getAttribute('aria-disabled')).toBe('true');
    expect(option('Rollenwart').getAttribute('aria-disabled')).toBeNull();
    // A disabled option cannot be chosen and sent.
    await choose(dialog, 'Imker');
    expect(option('Imker').checked).toBe(false);
    await submitDialog(dialog);
    expect(dialog.open).toBe(true);
    expect(dialog.textContent).toContain('Bitte wähle eine Funktion.');
    expect(roleRequests(mock)).toEqual([]);
  });

  it('assigns a role with PUT and shows the chip at once', async () => {
    const { mock, holders } = await open({ held: { admin: [ME] } });
    await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Funktion vergeben');
    await choose(dialog, 'Kassenwart');
    expect(dialog.textContent).not.toContain('alle Rechte');
    await submitDialog(dialog);
    expect(dialog.open).toBe(false);
    expect(roleRequests(mock)).toEqual(['PUT /api/v1/roles/kassenwart/principals/acc-2']);
    expect(holders.get('kassenwart')?.has('acc-2')).toBe(true);
    expect(chips(row('Klaus'))).toEqual(['Kassenwart']);
    expect(statusText()).toBe('Klaus hat jetzt die Funktion „Kassenwart“.');
    // No new load of the lists.
    expect(requests(mock).filter((r) => r === 'GET /api/v1/roles')).toHaveLength(1);
    expect(requests(mock).filter((r) => r === 'GET /api/v1/accounts')).toHaveLength(1);
  });

  it('warns before giving administration', async () => {
    const { mock } = await open({ held: { admin: [ME] } });
    await click(button(row('Sabine'), 'Funktion vergeben an Sabine'));
    const dialog = openDialog();
    await choose(dialog, 'Administration');
    expect(dialog.querySelector('[role="note"]')?.textContent).toContain('alle Rechte außer „KI-Anwendungen verbinden“, auch die künftig installierter Module');
    await submitDialog(dialog);
    expect(roleRequests(mock)).toEqual(['PUT /api/v1/roles/admin/principals/acc-3']);
    expect(chips(row('Sabine'))).toEqual(['Administration']);
  });

  it('encodes the path parts', async () => {
    const odd = { id: 'acc 4/x', display_name: 'Ute', created_at: '2026-10-21T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] };
    const { mock } = await open({
      held: { admin: [ME] },
      extra: (_, url) => (url === '/api/v1/accounts' ? jsonResponse({ accounts: [...ACCOUNTS, odd] }) : undefined),
    });
    await click(button(row('Ute'), 'Funktion vergeben an Ute'));
    await choose(openDialog(), 'Leser');
    await submitDialog(openDialog());
    expect(roleRequests(mock)).toEqual(['PUT /api/v1/roles/leser/principals/acc%204%2Fx']);
  });

  it('asks before taking a role, then removes the chip', async () => {
    const { mock } = await open({ held: { admin: [ME], kassenwart: ['acc-2'], leser: ['acc-2'] } });
    await click(button(row('Klaus'), 'Funktion Kassenwart von Klaus entziehen'));
    let dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Funktion entziehen?');
    expect(dialog.textContent).toContain('Klaus verliert die Funktion „Kassenwart“');
    expect(dialog.textContent).not.toContain('eigener Zugang');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog, 'Abbrechen'));
    expect(roleRequests(mock)).toEqual([]);
    expect(chips(row('Klaus'))).toEqual(['Kassenwart', 'Leser']);

    await click(button(row('Klaus'), 'Funktion Kassenwart von Klaus entziehen'));
    dialog = openDialog();
    await click(button(dialog, 'Entziehen'));
    await flush();
    expect(roleRequests(mock)).toEqual(['DELETE /api/v1/roles/kassenwart/principals/acc-2']);
    expect(chips(row('Klaus'))).toEqual(['Leser']);
    expect(statusText()).toBe('Klaus hat die Funktion „Kassenwart“ nicht mehr.');
    expect(document.activeElement).toBe(row('Klaus').querySelector('[role="group"]'));
    expect(reloadPage).not.toHaveBeenCalled();
  });

  it('warns before taking a role from oneself and reloads the page afterwards', async () => {
    vi.mocked(reloadPage).mockClear();
    const { mock } = await open({ held: { admin: [ME, 'acc-2'] } });
    await click(button(row('Vorstand'), 'Funktion Administration von Vorstand entziehen'));
    const dialog = openDialog();
    expect(dialog.querySelector('[role="note"]')?.textContent).toContain('Das ist dein eigener Zugang');
    await click(button(dialog, 'Entziehen'));
    await flush();
    expect(roleRequests(mock)).toEqual([`DELETE /api/v1/roles/admin/principals/${ME}`]);
    expect(reloadPage).toHaveBeenCalledTimes(1);
  });

  describe('explains what the core refuses', () => {
    it.each([
      {
        name: 'last admin',
        answer: jsonResponse({ error: 'last_admin' }, 409),
        text: 'Letzter Zugang mit Administration – erst einer zweiten Person',
        reloads: false,
      },
      {
        name: 'forbidden',
        answer: jsonResponse({ error: 'forbidden' }, 403),
        text: 'Niemand vergibt oder entzieht mehr, als er selbst hat',
        reloads: false,
      },
      { name: 'role gone', answer: jsonResponse({ error: 'not_found' }, 404), text: 'Diese Funktion gibt es nicht mehr.', reloads: true },
    ])('$name', async ({ answer, text, reloads }) => {
      const { mock } = await open({ held: { admin: [ME] }, write: () => answer.clone() });
      await click(button(row('Vorstand'), 'Funktion Administration von Vorstand entziehen'));
      await click(button(openDialog(), 'Entziehen'));
      await flush();
      expect(alertText()).toContain(text);
      expect(alertText()).not.toContain(ME);
      expect(document.querySelector('main')?.textContent).not.toContain('Erneut versuchen');
      expect(chips(row('Vorstand'))).toEqual(['Administration']);
      expect(requests(mock).filter((r) => r === 'GET /api/v1/roles')).toHaveLength(reloads ? 2 : 1);
    });

    it('an account that is gone', async () => {
      const { mock } = await open({
        held: { admin: [ME] },
        write: () => jsonResponse({ error: 'invalid', fields: { principal: 'unknown_account' } }, 400),
      });
      await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
      await choose(openDialog(), 'Leser');
      await submitDialog(openDialog());
      expect(alertText()).toContain('Diesen Zugang gibt es nicht mehr.');
      // Accounts and roles are read again.
      expect(requests(mock).filter((r) => r === 'GET /api/v1/accounts')).toHaveLength(2);
      expect(requests(mock).filter((r) => r === 'GET /api/v1/roles')).toHaveLength(2);
    });

    it('an account whose member is leaving', async () => {
      const { mock } = await open({
        held: { admin: [ME] },
        write: () => jsonResponse({ error: 'invalid', fields: { principal: 'member_leaving' } }, 400),
      });
      await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
      await choose(openDialog(), 'Leser');
      await submitDialog(openDialog());
      expect(alertText()).toContain('Für diese Person ist ein Austritt eingetragen.');
      expect(document.querySelector('main')?.textContent).not.toContain('Erneut versuchen');
      expect(chips(row('Klaus'))).toEqual([]);
      expect(requests(mock).filter((r) => r === 'GET /api/v1/roles')).toHaveLength(1);
    });

    it('an expired session', async () => {
      let signedIn = true;
      const { app } = await open({
        held: { admin: [ME], leser: ['acc-2'] },
        write: () => {
          signedIn = false;
          return jsonResponse({ error: 'unauthenticated' }, 401);
        },
        extra: (_, url) =>
          url === '/api/v1/auth/status' && !signedIn ? jsonResponse({ setup_required: false, authenticated: false }) : undefined,
      });
      await click(button(row('Klaus'), 'Funktion Leser von Klaus entziehen'));
      await click(button(openDialog(), 'Entziehen'));
      await flush();
      expect(app.current().pathname).toBe('/anmelden');
    });

    it('anything else, with a retry', async () => {
      let fail = true;
      const { mock } = await open({
        held: { admin: [ME] },
        write: () => (fail ? jsonResponse({ error: 'internal' }, 500) : undefined),
      });
      await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
      await choose(openDialog(), 'Leser');
      await submitDialog(openDialog());
      expect(alertText()).toContain('Das hat nicht geklappt.');
      expect(chips(row('Klaus'))).toEqual([]);
      fail = false;
      await click(button(document.querySelector('main')!, 'Erneut versuchen'));
      await flush();
      expect(alertText()).toBe('');
      expect(chips(row('Klaus'))).toEqual(['Leser']);
      expect(roleRequests(mock)).toEqual([
        'PUT /api/v1/roles/leser/principals/acc-2',
        'PUT /api/v1/roles/leser/principals/acc-2',
      ]);
    });
  });

  describe('fresh confirmation', () => {
    const status = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } };

    function reauth() {
      let fresh = false;
      return {
        write: () => (fresh ? undefined : jsonResponse({ error: 'reauth_required' }, 403)),
        extra: (method: string, url: string) => {
          if (method === 'POST' && url === '/api/v1/auth/reauth/begin') {
            return jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } });
          }
          if (method === 'POST' && url === '/api/v1/auth/reauth/finish') {
            fresh = true;
            return jsonResponse({});
          }
          return undefined;
        },
      };
    }

    it('asks for it and repeats the action once', async () => {
      stubWebAuthn();
      const { mock } = await open({ status, held: { admin: [ME] }, ...reauth() });
      await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
      await choose(openDialog(), 'Leser');
      await submitDialog(openDialog());
      const dialog = openDialog();
      expect(dialog.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
      await click(button(dialog, 'Mit Passkey bestätigen'));
      await flush();
      expect(dialog.open).toBe(false);
      expect(roleRequests(mock)).toEqual([
        'PUT /api/v1/roles/leser/principals/acc-2',
        'PUT /api/v1/roles/leser/principals/acc-2',
      ]);
      expect(chips(row('Klaus'))).toEqual(['Leser']);
    });

    it('changes nothing when cancelled', async () => {
      stubWebAuthn();
      const { mock, holders } = await open({ status, held: { admin: [ME], leser: ['acc-2'] }, ...reauth() });
      await click(button(row('Klaus'), 'Funktion Leser von Klaus entziehen'));
      await click(button(openDialog(), 'Entziehen'));
      await flush();
      await click(button(openDialog(), 'Abbrechen'));
      await flush();
      expect(document.querySelector('dialog[open]')).toBeNull();
      expect(roleRequests(mock)).toEqual(['DELETE /api/v1/roles/leser/principals/acc-2']);
      expect(holders.get('leser')?.has('acc-2')).toBe(true);
      expect(chips(row('Klaus'))).toEqual(['Leser']);
      expect(alertText()).toBe('');
    });
  });

  it('shows the roles of a locked account read only', async () => {
    stub({ held: { admin: [ME], leser: ['acc-2'] } });
    function Harness({ account }: { account: RoleAccount }) {
      const roles = useRoleAssignments();
      return (
        <>
          {roles.output}
          <AccountRoles account={account} roles={roles} />
        </>
      );
    }
    const { container } = await render(
      <I18nextProvider i18n={createI18n('de')}>
        <MemoryRouter>
          <AuthProvider>
            <Harness account={{ id: 'acc-2', displayName: 'Klaus', status: 'disabled' }} />
          </AuthProvider>
        </MemoryRouter>
      </I18nextProvider>,
    );
    await flush();
    await flush();
    expect(chips(container)).toEqual(['Leser']);
    expect(ownButtons(container)).toHaveLength(0);
    expect(container.textContent).toContain('Der Zugang ist gesperrt.');
  });

  it('gives no new role to an active account whose member is leaving, and says why', async () => {
    const leaving = { ...ACCOUNTS[1], member_left_on: '2026-12-31' };
    const { mock } = await open({
      held: { admin: [ME], leser: ['acc-2'] },
      extra: (_, url) => (url === '/api/v1/accounts' ? jsonResponse({ accounts: [ACCOUNTS[0], leaving, ACCOUNTS[2]] }) : undefined),
    });
    const assign = button(row('Klaus'), 'Funktion vergeben an Klaus');
    expect(assign.getAttribute('aria-disabled')).toBe('true');
    const hint = document.getElementById(assign.getAttribute('aria-describedby')!);
    expect(hint?.textContent).toContain('31.12.2026');
    expect(hint?.textContent).toContain('Keine neue Funktion');
    await click(assign);
    expect(document.querySelector('dialog[open]')).toBeNull();
    // Chips and taking a role stay.
    expect(chips(row('Klaus'))).toEqual(['Leser']);
    expect(button(row('Klaus'), 'Funktion Leser von Klaus entziehen').getAttribute('aria-disabled')).toBeNull();
    // Without a leaving date nothing changes.
    const other = button(row('Sabine'), 'Funktion vergeben an Sabine');
    expect(other.getAttribute('aria-disabled')).toBeNull();
    expect(other.getAttribute('aria-describedby')).toBeNull();
    expect(row('Sabine').textContent).not.toContain('Keine neue Funktion');
    expect(roleRequests(mock)).toEqual([]);
  });

  it('shows no leaving hint when there is no role left to give', async () => {
    const leaving = { ...ACCOUNTS[1], member_left_on: '2026-12-31' };
    await open({
      roles: [ADMIN, LESER],
      held: { admin: [ME, 'acc-2'], leser: ['acc-2'] },
      extra: (_, url) => (url === '/api/v1/accounts' ? jsonResponse({ accounts: [ACCOUNTS[0], leaving, ACCOUNTS[2]] }) : undefined),
    });
    expect(chips(row('Klaus'))).toEqual(['Administration', 'Leser']);
    expect(() => button(row('Klaus'), 'Funktion vergeben an Klaus')).toThrow();
    expect(row('Klaus').textContent).not.toContain('Keine neue Funktion');
    expect(row('Klaus').textContent).not.toContain('31.12.2026');
  });

  it('shows only the lock hint for a locked account whose member is leaving', async () => {
    stub({ held: { admin: [ME], leser: ['acc-2'] } });
    function Harness({ account }: { account: RoleAccount }) {
      const roles = useRoleAssignments();
      return (
        <>
          {roles.output}
          <AccountRoles account={account} roles={roles} />
        </>
      );
    }
    const { container } = await render(
      <I18nextProvider i18n={createI18n('de')}>
        <MemoryRouter>
          <AuthProvider>
            <Harness account={{ id: 'acc-2', displayName: 'Klaus', status: 'disabled', memberLeftOn: '2026-12-31' }} />
          </AuthProvider>
        </MemoryRouter>
      </I18nextProvider>,
    );
    await flush();
    await flush();
    expect(container.textContent).toContain('Der Zugang ist gesperrt.');
    expect(container.textContent).not.toContain('Keine neue Funktion');
    expect(container.textContent).not.toContain('31.12.2026');
  });

  it('has the leaving hint in de and en', () => {
    expect(de.roles.account.leaving).toContain('{{date}}');
    expect(en.roles.account.leaving).toContain('{{date}}');
  });

  it('offers to load again when the roles fail', async () => {
    let fail = true;
    await open({
      held: { kassenwart: ['acc-2'] },
      extra: (_, url) => (fail && url === '/api/v1/roles' ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    expect(document.querySelector('main')?.textContent).toContain('Die Funktionen der Zugänge konnten nicht geladen werden.');
    expect(row('Klaus').querySelector('[role="group"]')).toBeNull();
    fail = false;
    await click(button(document.querySelector('main')!, 'Erneut versuchen'));
    await flush();
    expect(chips(row('Klaus'))).toEqual(['Kassenwart']);
  });
});

