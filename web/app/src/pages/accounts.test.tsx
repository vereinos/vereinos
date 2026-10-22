import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse } from '@/test/render';
import { apiMember, renderMembersApp, requests, stubMembersApi } from '@/test/members';

const kasse = apiMember('Klaus', 'Kasse');
const schrift = apiMember('Sabine', 'Schrift');
const ACCOUNTS = [
  { id: 'acc-1', display_name: 'Vorstand', created_at: '2026-10-01T08:00:00Z', member_id: null },
  { id: 'acc-2', display_name: 'Kassenwart', created_at: '2026-10-20T08:00:00Z', member_id: kasse.id },
];
const INVITES = [{ id: 'inv-1', member_id: schrift.id, created_at: '2026-10-21T08:00:00Z', expires_at: '2026-10-28T08:00:00Z' }];

function stub({ accounts = 200, members = true }: { accounts?: number; members?: boolean } = {}) {
  let invites = [...INVITES];
  return stubMembersApi({
    members: [kasse, schrift],
    override: (method, url) => {
      if (url.startsWith('/api/v1/members') && !members) return jsonResponse({ error: 'forbidden' }, 403);
      if (!url.startsWith('/api/v1/accounts')) return undefined;
      if (accounts !== 200) return jsonResponse({ error: 'forbidden' }, accounts);
      if (method === 'GET' && url === '/api/v1/accounts') return jsonResponse({ accounts: ACCOUNTS });
      if (method === 'GET' && url === '/api/v1/accounts/invites') return jsonResponse({ invites });
      if (method === 'DELETE' && url === '/api/v1/accounts/invites/inv-1') {
        invites = [];
        return new Response(null, { status: 204 });
      }
      return jsonResponse({ error: 'not_found' }, 404);
    },
  }).mock;
}

function section(root: Element, title: string): HTMLElement {
  const s = [...root.querySelectorAll<HTMLElement>('section')].find((e) => e.querySelector('h2')?.textContent === title);
  if (!s) throw new Error(`no section "${title}"`);
  return s;
}

describe('accounts page', () => {
  it('is in the navigation and lists accounts and invitations with member names', async () => {
    stub();
    const app = await renderMembersApp({ path: '/' });
    await flush();
    const nav = [...app.container.querySelectorAll('nav a')].find((a) => a.textContent === 'Konten');
    expect(nav?.getAttribute('href')).toBe('/konten');
    await click(nav!);
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Konten');
    expect(document.title).toBe('Konten – VereinOS');

    const accounts = section(app.container, 'Konten');
    const rows = [...accounts.querySelectorAll('li')].map((li) => li.textContent);
    expect(rows[0]).toContain('Vorstand');
    expect(rows[0]).toContain('Mit keinem Mitglied verknüpft');
    expect(rows[1]).toContain('Kassenwart');
    expect(rows[1]).toContain('Mitglied: Kasse, Klaus');
    expect(accounts.querySelector('a')?.getAttribute('href')).toBe(`/mitglieder/${kasse.id}`);

    const invites = section(app.container, 'Offene Einladungen');
    expect(invites.textContent).toContain('Schrift, Sabine');
    expect(invites.textContent).toContain('Link gültig bis 28.10.2026');
  });

  it('revokes an invitation', async () => {
    const mock = stub();
    const app = await renderMembersApp({ path: '/konten' });
    await flush();
    const invites = section(app.container, 'Offene Einladungen');
    const revoke = invites.querySelector('button')!;
    expect(revoke.getAttribute('aria-label')).toBe('Einladung für Schrift, Sabine widerrufen');
    await click(revoke);
    await flush();
    expect(requests(mock)).toContain('DELETE /api/v1/accounts/invites/inv-1');
    expect(invites.textContent).toContain('Keine offenen Einladungen.');
    expect(app.text()).toContain('Einladung widerrufen.');
  });

  it('shows no names without the right to read members', async () => {
    stub({ members: false });
    const app = await renderMembersApp({ path: '/konten' });
    await flush();
    expect(section(app.container, 'Konten').textContent).toContain('Mit einem Mitglied verknüpft');
    expect(section(app.container, 'Offene Einladungen').textContent).toContain('Eingeladenes Mitglied');
    expect(app.text()).not.toContain('Kasse, Klaus');
  });

  it('says so without the right to read accounts', async () => {
    stub({ accounts: 403 });
    const app = await renderMembersApp({ path: '/konten' });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('Keine Berechtigung, Konten zu sehen');
    expect(app.container.querySelectorAll('main section')).toHaveLength(0);
  });
});
