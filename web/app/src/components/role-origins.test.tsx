import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, rightsOnly } from '@/test/render';
import { apiMember, renderMembersApp, requests, stubMembersApi } from '@/test/members';
import { rolesApi } from '@/test/roles';

const ME = 'acc-1';
const member = apiMember('Klaus', 'Kasse');
const account = (id: string, name: string, memberId: string | null = null) => ({
  id,
  display_name: name,
  created_at: '2026-10-01T08:00:00Z',
  member_id: memberId,
  status: 'active',
  disabled_at: null,
  disabled_reason: null,
  locked_roles: [],
});
const ACCOUNTS = [account(ME, 'Vorstand'), account('acc-2', 'Klaus', member.id), account('acc-3', 'Sabine')];
// "Weitere Zugänge" shows only accounts without a person: there Klaus has none.
const OTHER = ACCOUNTS.map((a) => ({ ...a, member_id: null }));
const GROUPS = [{ id: 'g1', key: 'uebungsleiter', name: 'Übungsleiter', kind: 'manual', rule: null, count: 1 }];

function stub(options: Parameters<typeof rolesApi>[0] & { rights?: unknown; accounts?: typeof ACCOUNTS } = {}) {
  const api = rolesApi(options);
  return stubMembersApi({
    members: [member],
    rights: options.rights,
    override: (method, url) => {
      if (url === '/api/v1/accounts') return jsonResponse({ accounts: options.accounts ?? ACCOUNTS });
      if (url === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
      if (url === '/api/v1/groups') return jsonResponse({ groups: GROUPS });
      return api.handle(method, url);
    },
  }).mock;
}

/** Klaus has the role of the treasurer directly and through the group of trainers. */
const BOTH = { held: { admin: [ME], kassenwart: ['acc-2'] }, viaGroups: { 'acc-2': { kassenwart: ['g1'], leser: ['g1'] } } };

function row(name: string): HTMLLIElement {
  const li = [...document.querySelectorAll<HTMLLIElement>('main section li')].find((e) => e.querySelector('p')?.textContent === name);
  if (!li) throw new Error(`no account "${name}"`);
  return li;
}

const disclosure = (li: Element) => li.querySelector<HTMLButtonElement>('[data-role-origins] button')!;
const originsOf = (root: Element, role: string) => root.querySelector<HTMLElement>(`[data-origin-role="${role}"]`);
const principalRequests = (mock: ReturnType<typeof stub>) => requests(mock).filter((r) => r.startsWith('GET /api/v1/roles?principal=') && !r.endsWith(ME));

describe('where the roles of an account come from', () => {
  it('loads on the accounts page only when opened and names direct and group', async () => {
    const mock = stub({ ...BOTH, accounts: OTHER });
    await renderMembersApp({ path: '/verwaltung/konten' });
    await flush();
    // One disclosure per account, no request per account before it opens.
    expect(document.querySelectorAll('main [data-role-origins]')).toHaveLength(3);
    expect(principalRequests(mock)).toEqual([]);

    const klaus = row('Klaus');
    expect(disclosure(klaus).textContent).toBe('Warum hat Klaus diese Funktionen?');
    expect(disclosure(klaus).getAttribute('aria-expanded')).toBe('false');
    await click(disclosure(klaus));
    await flush();
    expect(disclosure(klaus).getAttribute('aria-expanded')).toBe('true');
    expect(principalRequests(mock)).toEqual(['GET /api/v1/roles?principal=acc-2']);

    const kasse = originsOf(klaus, 'kassenwart')!;
    expect(kasse.querySelector('[data-origin="direct"]')?.textContent).toBe('direkt');
    expect(kasse.querySelector('[data-origin="group:g1"]')?.textContent).toBe('über Gruppe Übungsleiter');
    expect(kasse.querySelector('a')?.getAttribute('href')).toBe('/verwaltung/gruppen/g1');
    const leser = originsOf(klaus, 'leser')!;
    expect(leser.querySelector('[data-origin="direct"]')).toBeNull();
    expect(leser.textContent).toContain('über Gruppe Übungsleiter');
    // The chips stay the direct roles.
    expect([...klaus.querySelectorAll('[role="group"] li')].map((c) => c.querySelector('span')?.textContent)).toEqual(['Kassenwart']);

    // Closing and opening again asks no more.
    await click(disclosure(klaus));
    await click(disclosure(klaus));
    await flush();
    expect(principalRequests(mock)).toHaveLength(1);
  });

  it('says only "through a group" without the right to read groups', async () => {
    const mock = stub({ ...BOTH, held: { leser: [ME], kassenwart: ['acc-2'] }, accounts: OTHER, rights: rightsOnly('core.roles.read', 'core.accounts.read') });
    await renderMembersApp({ path: '/verwaltung/konten' });
    await flush();
    const klaus = row('Klaus');
    await click(disclosure(klaus));
    await flush();
    const kasse = originsOf(klaus, 'kassenwart')!;
    expect(kasse.textContent).toContain('direkt');
    expect(kasse.querySelector('[data-origin="groups"]')?.textContent).toBe('über eine Gruppe');
    expect(kasse.querySelector('a')).toBeNull();
    expect(klaus.textContent).not.toContain('Übungsleiter');
    expect(requests(mock)).not.toContain('GET /api/v1/groups');
  });

  it('says before taking a role that it stays through the group', async () => {
    stub({ ...BOTH, accounts: OTHER });
    await renderMembersApp({ path: '/verwaltung/konten' });
    await flush();
    const klaus = row('Klaus');
    await click(disclosure(klaus));
    await flush();
    await click(klaus.querySelector('button[aria-label="Funktion Kassenwart von Klaus entziehen"]'));
    const dialog = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    expect(dialog.querySelector('[data-unassign-stays]')?.textContent).toBe(
      'Die Funktion bleibt trotzdem über die Gruppe „Übungsleiter“. Entziehen nimmt nur die direkte Funktion.',
    );
  });

  it('asks without that sentence when the origins were not loaded or the role is only direct', async () => {
    stub({ ...BOTH, viaGroups: {}, accounts: OTHER });
    await renderMembersApp({ path: '/verwaltung/konten' });
    await flush();
    const klaus = row('Klaus');
    await click(klaus.querySelector('button[aria-label="Funktion Kassenwart von Klaus entziehen"]'));
    expect(document.querySelector('dialog[open] [data-unassign-stays]')).toBeNull();
  });

  it.each([
    ['de', 'über Gruppe '],
    ['en', 'through group '],
  ] as const)('renders "through group" with the group as link from one sentence (%s)', async (language, prefix) => {
    stub(BOTH);
    await renderMembersApp({ path: `/verwaltung/personen/${member.id}`, language });
    await flush();
    await flush();
    const origin = document.querySelector<HTMLElement>('main [data-person-role="kassenwart"] [data-origin="group:g1"]')!;
    expect(origin.textContent).toBe(`${prefix}Übungsleiter`);
    const link = origin.querySelector('a')!;
    expect([link.textContent, link.getAttribute('href')]).toEqual(['Übungsleiter', '/verwaltung/gruppen/g1']);
    expect(origin.firstChild?.textContent).toBe(prefix);
  });

  it('shows a group name with markup as text', async () => {
    const odd = { held: { admin: [ME] }, viaGroups: { 'acc-2': { leser: ['g2'] } } };
    const api = rolesApi(odd);
    stubMembersApi({
      members: [member],
      override: (method, url) => {
        if (url === '/api/v1/accounts') return jsonResponse({ accounts: ACCOUNTS });
        if (url === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
        if (url === '/api/v1/groups') return jsonResponse({ groups: [{ ...GROUPS[0], id: 'g2', name: '<b>A & B</b> <link>x</link>' }] });
        return api.handle(method, url);
      },
    });
    await renderMembersApp({ path: `/verwaltung/personen/${member.id}` });
    await flush();
    await flush();
    const origin = document.querySelector<HTMLElement>('main [data-origin="group:g2"]')!;
    expect(origin.querySelector('a')?.textContent).toBe('<b>A & B</b> <link>x</link>');
    expect(origin.querySelector('b')).toBeNull();
  });

  it('shows on the person page as chips, for the account of the member', async () => {
    const mock = stub(BOTH);
    await renderMembersApp({ path: `/verwaltung/personen/${member.id}` });
    await flush();
    await flush();
    const chip = document.querySelector<HTMLElement>('main [data-person-access] [data-person-role="kassenwart"]')!;
    expect(chip.querySelector('[data-origin="direct"]')?.textContent).toBe('direkt');
    expect(chip.textContent).toContain('über Gruppe Übungsleiter');
    expect(document.querySelector('main [data-person-role="leser"]')?.textContent).toContain('über Gruppe Übungsleiter');
    expect(principalRequests(mock)).toEqual(['GET /api/v1/roles?principal=acc-2']);
  });

  it('is not on the member page without the right to read roles', async () => {
    const mock = stub({ ...BOTH, rights: rightsOnly('core.members.read', 'core.accounts.read') });
    await renderMembersApp({ path: `/verwaltung/personen/${member.id}` });
    await flush();
    await flush();
    expect(document.body.textContent).toContain('Zugang: ja');
    expect(document.querySelector('[data-person-role]')).toBeNull();
    expect(document.querySelector('[data-person-rights]')).toBeNull();
    expect(principalRequests(mock)).toEqual([]);
  });
});
