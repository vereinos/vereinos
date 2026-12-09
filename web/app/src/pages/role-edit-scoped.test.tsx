import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse } from '@/test/render';
import { renderMembersApp, requests, stubMembersApi } from '@/test/members';
import { dept, deptId } from '@/test/departments';
import { ADMIN, KASSE, LEITUNG, rolesApi } from '@/test/roles';

const RULE =
  'Für eine Abteilung lassen sich nur Funktionen vergeben, die nichts als „Mitglieder lesen“ und „Mitglieder ändern“ enthalten; alle anderen Rechte gelten immer für den ganzen Verein.';

// "Given for departments" in the role editor (part 4-ii, AC 6).

const ME = 'acc-1';
const ACCOUNTS = [
  { id: 'acc-2', display_name: 'Klaus', created_at: '2026-10-20T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] },
];

type Options = Parameters<typeof rolesApi>[0] & { path?: string; accounts?: number };

async function open(options: Options = {}) {
  const api = rolesApi({ roles: [ADMIN, KASSE, LEITUNG], held: { admin: [ME] }, ...options });
  const { mock } = stubMembersApi({
    override: (method, url, init) => {
      if (url === '/api/v1/accounts') return options.accounts ? jsonResponse({ error: 'forbidden' }, options.accounts) : jsonResponse({ accounts: ACCOUNTS });
      if (url === '/api/v1/departments') return jsonResponse({ departments: [dept(1, 'Fußball'), dept(2, 'Jugend', 1)] });
      return api.handle(method, url, init);
    },
  });
  await renderMembersApp({ path: options.path ?? '/verwaltung/rollen/leitung' });
  await flush();
  return { mock };
}

const main = () => document.querySelector('main')!;
const section = () => main().querySelector<HTMLElement>('[data-role-scoped]');

async function toRights() {
  const next = [...main().querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Weiter')!;
  await click(next);
  await flush();
}

async function unfold() {
  const header = section()!.querySelector('button')!;
  if (header.getAttribute('aria-expanded') === 'false') await click(header);
}

describe('roles given for departments in the editor', () => {
  it('lists who holds the role for which department, read only, with a link to the accounts', async () => {
    const { mock } = await open({ scoped: { leitung: [{ principal: 'acc-2', department: deptId(2) }] } });
    await toRights();
    expect(section()!.textContent).toContain('1-mal für eine Abteilung vergeben');
    await unfold();
    const entries = [...section()!.querySelectorAll('[data-role-scoped-entry]')].map((e) => e.textContent);
    expect(entries).toEqual(['KlausFußball / Jugend']);
    expect(section()!.querySelector('a[href="/verwaltung/personen"]')?.textContent).toBe('Zu den Personen');
    expect(section()!.querySelector('a[href="/hilfe/rollen#abteilung"]')).not.toBeNull();
    expect(section()!.querySelectorAll('[data-role-scoped-entry] button')).toHaveLength(0);
    expect(requests(mock)).toContain('GET /api/v1/roles/leitung/scoped');
  });

  it('names no account it may not read', async () => {
    await open({ accounts: 403, scoped: { leitung: [{ principal: 'acc-2', department: deptId(1) }] } });
    await toRights();
    await unfold();
    expect(section()!.querySelector('[data-role-scoped-entry]')?.textContent).toBe('Zugang (nicht sichtbar)Fußball');
    expect(section()!.querySelector('[role="alert"]')).toBeNull();
  });

  it('says that the role is not given for any department yet', async () => {
    const { mock } = await open();
    await toRights();
    await unfold();
    expect(section()!.textContent).toContain('Diese Funktion ist noch für keine Abteilung vergeben.');
    expect(requests(mock)).not.toContain('GET /api/v1/accounts');
  });

  it('explains why a role acts club-wide only, without asking the core', async () => {
    const { mock } = await open({ path: '/verwaltung/rollen/kassenwart' });
    await toRights();
    expect(section()!.textContent).toContain('Nur für den ganzen Verein');
    await unfold();
    // The rule in the words of the accounts dialog, with the names of the rights as the editor shows them.
    expect(section()!.querySelector('[data-role-scoped-club-only]')?.textContent).toBe(`Diese Funktion gilt nur für den ganzen Verein. ${RULE}`);
    expect(requests(mock)).not.toContain('GET /api/v1/roles/kassenwart/scoped');
  });

  it('explains not_scopable when saving, never the code', async () => {
    await open({
      scoped: { leitung: [{ principal: 'acc-2', department: deptId(1) }] },
      change: () => jsonResponse({ error: 'invalid', fields: { rights: 'not_scopable' } }, 400),
    });
    await toRights();
    const core = main().querySelector<HTMLElement>('[data-right-group="core"]')!;
    await click(core.querySelector('button'));
    await click(main().querySelector('input[type="checkbox"][value="core.calendar.manage"]'));
    await flush();
    await toRights();
    const save = [...main().querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Speichern')!;
    await click(save);
    await flush();
    const error = main().querySelector('form [aria-live="assertive"]')?.textContent ?? '';
    expect(error).toContain('Nicht gespeichert: Diese Funktion ist für eine Abteilung vergeben.');
    expect(error).toContain(RULE);
    expect(main().textContent).not.toContain('not_scopable');
  });
});
