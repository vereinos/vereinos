import { describe, expect, it, vi } from 'vitest';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { reloadPage } from '@/lib/reload';
import { click, flush, jsonResponse, SIGNED_IN } from '@/test/render';
import { renderMembersApp, requests, stubMembersApi } from '@/test/members';
import { dept, deptId } from '@/test/departments';
import { ADMIN, KASSE, LEITUNG, LESER, rolesApi } from '@/test/roles';
import { stubWebAuthn } from '@/test/webauthn';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn() }));

// Roles for one department on the accounts page (part 4-ii, AC 3–5).

const ME = 'acc-1';
const account = (id: string, name: string) => ({
  id,
  display_name: name,
  created_at: '2026-10-01T08:00:00Z',
  member_id: null,
  status: 'active',
  disabled_at: null,
  disabled_reason: null,
  locked_roles: [],
});
const ACCOUNTS = [account(ME, 'Vorstand'), account('acc-2', 'Klaus')];
const FB = deptId(1);
const JUGEND = deptId(2);
const DEPARTMENTS = [dept(1, 'Fußball'), dept(2, 'Jugend', 1), dept(3, 'Tennis')];
/** The one explanation of roles.scopeRule, with the short names of the rights as the role editor shows them. */
const RULE = de.roles.scopeRule.replace('{{read}}', de.roles.rightShort.core_members_read).replace('{{write}}', de.roles.rightShort.core_members_write);
const WRITER = { ...LEITUNG, id: 'trainer', name: 'Trainer', rights: ['core.members.read', 'core.members.write'] };
const MAILER = { ...LEITUNG, id: 'post', name: 'Vereinspost', rights: ['core.mail.broadcast'] };

type Options = Parameters<typeof rolesApi>[0] & {
  status?: unknown;
  departments?: number;
  extra?: (method: string, url: string) => Response | undefined;
};

async function open(options: Options = {}) {
  const api = rolesApi({ roles: [ADMIN, KASSE, LESER, LEITUNG], ...options });
  const { mock } = stubMembersApi({
    status: options.status,
    override: (method, url) => {
      const extra = options.extra?.(method, url);
      if (extra) return extra;
      if (url === '/api/v1/accounts') return jsonResponse({ accounts: ACCOUNTS });
      if (url === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
      if (url === '/api/v1/departments') {
        return options.departments ? jsonResponse({ error: 'forbidden' }, options.departments) : jsonResponse({ departments: DEPARTMENTS });
      }
      return api.handle(method, url);
    },
  });
  await renderMembersApp({ path: '/verwaltung/konten' });
  await flush();
  return { mock, given: api.given };
}

function row(name: string): HTMLLIElement {
  const li = [...document.querySelectorAll<HTMLLIElement>('main section li')].find((e) => e.querySelector('p')?.textContent === name);
  if (!li) throw new Error(`no account "${name}"`);
  return li;
}

const clubChips = (li: Element) =>
  [...li.querySelectorAll('[role="group"] ul:not([data-scoped-roles]) > li')].map((c) => c.querySelector('span')?.textContent);
const scopedChips = (li: Element) => [...li.querySelectorAll('[data-scoped-roles] > li')].map((c) => c.querySelector('span')?.textContent);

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
  if (!label) throw new Error(`no option "${name}"`);
  await click(label.querySelector('input'));
}

async function chooseDepartment(dialog: HTMLDialogElement, id: string) {
  const select = dialog.querySelector('select')!;
  select.value = id;
  select.dispatchEvent(new Event('change', { bubbles: true }));
  await flush();
}

const writes = (mock: Awaited<ReturnType<typeof open>>['mock']) =>
  requests(mock).filter((r) => r.includes('/api/v1/roles') && !r.startsWith('GET'));
const alertText = () => document.querySelector('main [aria-live="assertive"]:not(:empty)')?.textContent ?? '';

async function giveLeitungForFB(dialog: HTMLDialogElement) {
  await choose(dialog, 'Abteilungsleitung');
  await choose(dialog, 'Nur für eine Abteilung (mit Unterabteilungen)');
  await chooseDepartment(dialog, FB);
  await click(button(dialog, 'Vergeben'));
  await flush();
}

describe('roles for one department on the accounts page', () => {
  it('offers the choice only for a role that can be given for one department', async () => {
    const { mock } = await open({ held: { admin: [ME] } });
    await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
    const dialog = openDialog();
    await choose(dialog, 'Kassenwart');
    expect(dialog.querySelector('[data-scope-choice]')).toBeNull();
    await choose(dialog, 'Abteilungsleitung');
    const choice = dialog.querySelector('[data-scope-choice]')!;
    expect(choice.textContent).toContain('Für den ganzen Verein');
    expect(choice.textContent).toContain('Nur für eine Abteilung (mit Unterabteilungen)');
    // The whole club is the default; the department appears only on request.
    expect(dialog.querySelector('select')).toBeNull();
    expect(choice.querySelector<HTMLAnchorElement>('a')?.getAttribute('href')).toBe('/hilfe/rollen#abteilung');
    await choose(dialog, 'Nur für eine Abteilung (mit Unterabteilungen)');
    const options = [...dialog.querySelectorAll('option')].map((o) => o.textContent);
    expect(options).toEqual(['Abteilung wählen', 'Fußball', 'Fußball / Jugend', 'Tennis']);
    expect(dialog.textContent).toContain('Gilt auch für alle Unterabteilungen');
    // Without a department nothing is sent.
    await click(button(dialog, 'Vergeben'));
    await flush();
    expect(dialog.open).toBe(true);
    expect(dialog.textContent).toContain('Bitte wähle eine Abteilung.');
    expect(writes(mock)).toEqual([]);
    expect(requests(mock)).toContain('GET /api/v1/roles/leitung/scoped');
    expect(requests(mock)).not.toContain('GET /api/v1/roles/kassenwart/scoped');
  });

  it('gives the role for the whole club as before', async () => {
    const { mock } = await open({ held: { admin: [ME] } });
    await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
    const dialog = openDialog();
    await choose(dialog, 'Abteilungsleitung');
    await click(button(dialog, 'Vergeben'));
    await flush();
    expect(writes(mock)).toEqual(['PUT /api/v1/roles/leitung/principals/acc-2']);
    expect(clubChips(row('Klaus'))).toEqual(['Abteilungsleitung']);
    expect(scopedChips(row('Klaus'))).toEqual([]);
  });

  it('gives the role for one department after a fresh confirmation and shows it apart', async () => {
    stubWebAuthn();
    let fresh = false;
    const status = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } };
    const { mock, given } = await open({
      status,
      held: { admin: [ME], leser: ['acc-2'] },
      scopedWrite: () => (fresh ? undefined : jsonResponse({ error: 'reauth_required' }, 403)),
      extra: (method, url) => {
        if (method === 'POST' && url === '/api/v1/auth/reauth/begin') return jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } });
        if (method === 'POST' && url === '/api/v1/auth/reauth/finish') {
          fresh = true;
          return jsonResponse({});
        }
        return undefined;
      },
    });
    await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
    await giveLeitungForFB(openDialog());
    const confirm = openDialog();
    expect(confirm.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(button(confirm, 'Mit Passkey bestätigen'));
    await flush();
    expect(writes(mock)).toEqual([`PUT /api/v1/roles/leitung/scoped/acc-2/${FB}`, `PUT /api/v1/roles/leitung/scoped/acc-2/${FB}`]);
    expect(given.get('leitung')).toEqual([{ principal: 'acc-2', department: FB }]);
    expect(clubChips(row('Klaus'))).toEqual(['Leser']);
    expect(scopedChips(row('Klaus'))).toEqual(['Abteilungsleitung · Fußball']);
    expect(document.querySelector('main')?.textContent).toContain('Klaus hat jetzt die Funktion „Abteilungsleitung“ für „Fußball“.');
  });

  it('shows the path of the department and takes the role after asking', async () => {
    const { mock, given } = await open({ held: { admin: [ME] }, scoped: { leitung: [{ principal: 'acc-2', department: JUGEND }] } });
    expect(scopedChips(row('Klaus'))).toEqual(['Abteilungsleitung · Fußball / Jugend']);
    expect(row('Klaus').textContent).not.toContain('Keine Funktion');
    const take = 'Funktion Abteilungsleitung · Fußball / Jugend von Klaus entziehen';
    await click(button(row('Klaus'), take));
    let dialog = openDialog();
    expect(dialog.textContent).toContain('Klaus verliert die Funktion „Abteilungsleitung · Fußball / Jugend“');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog, 'Abbrechen'));
    expect(writes(mock)).toEqual([]);

    await click(button(row('Klaus'), take));
    dialog = openDialog();
    await click(button(dialog, 'Entziehen'));
    await flush();
    expect(writes(mock)).toEqual([`DELETE /api/v1/roles/leitung/scoped/acc-2/${JUGEND}`]);
    expect(given.get('leitung')).toEqual([]);
    expect(scopedChips(row('Klaus'))).toEqual([]);
    expect(document.activeElement).toBe(row('Klaus').querySelector('[role="group"]'));
    expect(reloadPage).not.toHaveBeenCalled();
  });

  it('says where the members are, and what changing them allows within a department', async () => {
    await open({ held: { admin: [ME] }, roles: [ADMIN, KASSE, LESER, LEITUNG, WRITER, MAILER] });
    await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
    const dialog = openDialog();
    const hints = () => {
      const select = dialog.querySelector('select')!;
      return (select.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent);
    };
    // Without reading members only the short hint, with it also the way.
    await choose(dialog, 'Vereinspost');
    await choose(dialog, 'Nur für eine Abteilung (mit Unterabteilungen)');
    expect(hints()).toEqual(['Gilt auch für alle Unterabteilungen.']);
    expect(dialog.textContent).not.toContain('„Apps“');
    await choose(dialog, 'Abteilungsleitung');
    await choose(dialog, 'Nur für eine Abteilung (mit Unterabteilungen)');
    expect(hints()).toEqual(['Gilt auch für alle Unterabteilungen.', de.roles.assign.departmentWay]);
    expect(dialog.textContent).toContain('„Apps“ → „Verwaltung“ → „Mitglieder“');
    expect(en.roles.assign.departmentHint).toBe('Also applies to all sub-departments.');
    expect(en.roles.assign.departmentWay).toContain('“Apps” → “Administration” → “Members”');
    expect(dialog.querySelector('[data-scope-write]')).toBeNull();
    await choose(dialog, 'Trainer');
    await choose(dialog, 'Nur für eine Abteilung (mit Unterabteilungen)');
    expect(dialog.querySelector('[data-scope-write]')?.textContent).toBe(de.roles.assign.scopeWrite);
    for (const lang of [de, en]) {
      expect(lang.roles.assign).not.toHaveProperty('writeLater');
      expect(lang.roles.assign.scopeWrite).toMatch(/(Zugang|account).*(Abteilung|department)/);
    }
  });

  it('offers no department without the right to read them, and hides their names', async () => {
    const { mock } = await open({ held: { admin: [ME] }, departments: 403, scoped: { leitung: [{ principal: 'acc-2', department: FB }] } });
    expect(scopedChips(row('Klaus'))).toEqual(['Abteilungsleitung · Abteilung (nicht sichtbar)']);
    expect(row('Klaus').textContent).not.toContain('Fußball');
    await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
    const dialog = openDialog();
    await choose(dialog, 'Abteilungsleitung');
    expect(dialog.querySelector('[data-scope-choice]')).toBeNull();
    expect(alertText()).toBe('');
    expect(requests(mock)).toContain('GET /api/v1/departments');
  });

  describe('explains what the core refuses', () => {
    it.each([
      { name: 'not scopable', answer: { error: 'not_scopable' }, status: 400, text: `${de.roles.error.notScopable.replace('{{role}}', 'Abteilungsleitung')} ${RULE}` },
      { name: 'admin', answer: { error: 'admin_not_allowed' }, status: 400, text: de.roles.error.adminNotAllowed },
      { name: 'leaving', answer: { error: 'invalid', fields: { principal: 'member_leaving' } }, status: 400, text: de.roles.error.memberLeaving },
      { name: 'forbidden', answer: { error: 'forbidden' }, status: 403, text: de.roles.error.forbiddenScoped },
      { name: 'unknown department', answer: { error: 'invalid', fields: { department: 'unknown' } }, status: 400, text: de.roles.error.departmentUnknown },
    ])('$name', async ({ answer, status, text }) => {
      const { mock } = await open({ held: { admin: [ME] }, scopedWrite: () => jsonResponse(answer, status) });
      await click(button(row('Klaus'), 'Funktion vergeben an Klaus'));
      await giveLeitungForFB(openDialog());
      expect(alertText()).toBe(text);
      expect(scopedChips(row('Klaus'))).toEqual([]);
      const reloads = answer.fields?.department === 'unknown' ? 2 : 1;
      expect(requests(mock).filter((r) => r === 'GET /api/v1/roles')).toHaveLength(reloads);
    });

    it('has a text of its own for each, in de and en', () => {
      const keys = ['notScopable', 'adminNotAllowed', 'memberLeaving', 'forbiddenScoped', 'departmentUnknown'] as const;
      for (const lang of [de, en]) {
        const texts = keys.map((k) => lang.roles.error[k]);
        expect(new Set(texts).size).toBe(keys.length);
        expect(texts).not.toContain(lang.roles.error.forbidden);
      }
      expect(de.roles.error.forbiddenScoped).toContain('für den ganzen Verein');
      expect(en.roles.error.forbiddenScoped).toContain('for the whole club');
      expect(de.roles.error.notScopable).toContain('{{role}}');
    });
  });
});
