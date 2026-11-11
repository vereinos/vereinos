import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// AI applications over MCP (docs/mcp.md): the consent page /verbinden and
// "Connected AI applications" on the security page. A real request needs
// the metadata document of a client on the internet, so the request and
// the right core.mcp.use are answered in the browser. Without a request
// ID the page asks nothing (an unknown ID would be a 404 in the console).
// The request carries my_events of the core and tools of a module, one
// of each with personal data.
// The flow changes nothing in the core.
const t = texts('app');

const REQUEST = {
  client: { id: 'https://claude.ai/oauth/mcp-oauth-client-metadata', name: 'Claude', host: 'claude.ai' },
  redirect_uri: 'https://claude.ai/api/mcp/auth_callback',
  tools: ['club_info', 'whoami', 'member_statistics', 'my_events', 'my_unread'],
  personal_tools: ['my_events'],
  module_tools: [
    {
      name: 'imkerei__count_hives',
      module: 'imkerei',
      module_name: { de: 'Imkerei', en: 'Beekeeping' },
      title: { de: 'Völker je Status zählen', en: 'Count hives by status' },
      personal: false,
    },
    {
      name: 'imkerei__list_hives',
      module: 'imkerei',
      module_name: { de: 'Imkerei', en: 'Beekeeping' },
      title: { de: 'Völker mit Stand, Status und Notizen auflisten', en: 'List hives with apiary, status and notes' },
      personal: true,
    },
  ],
  allowed: true,
};

const CONNECTION = {
  id: '0123456789abcdef0123456789abcdef',
  client_id: REQUEST.client.id,
  client_name: 'Claude',
  client_host: 'claude.ai',
  created_at: '2026-11-01T08:00:00Z',
  last_used_at: '2026-11-09T08:00:00Z',
  calls: 12,
};

test('KI-Anwendungen', async ({ page, vos }) => {
  await page.goto('/verbinden');
  await expect(page.getByRole('heading', { level: 1, name: t('mcp.connect.title') })).toBeVisible();
  await expect(page.getByText(t('mcp.connect.missing'))).toBeVisible();
  await vos.check('Ohne Anfrage');

  await page.route('**/api/v1/mcp/requests/demo', (route) => route.fulfill({ json: REQUEST }));
  await page.goto('/verbinden?anfrage=demo');
  await expect(page.getByText(t('mcp.connect.wants', { name: 'Claude' }))).toBeVisible();
  await expect(page.getByText(t('mcp.tools.member_statistics'))).toBeVisible();
  await expect(page.getByRole('heading', { level: 3, name: t('mcp.connect.moduleGroup', { name: 'Imkerei' }) })).toBeVisible();
  await expect(page.getByText(t('mcp.tools.my_events'))).toBeVisible();
  // Under my_events of the core and under the module tool with personal data.
  await expect(page.getByText(t('mcp.connect.personal'))).toHaveCount(2);
  await expect(page.getByText(t('mcp.connect.moreLater'))).toBeVisible();
  await expect(page.getByRole('button', { name: t('mcp.connect.allow') })).toBeVisible();
  await vos.check('Zustimmung');

  await page.route('**/api/v1/mcp/requests/demo', (route) => route.fulfill({ json: { ...REQUEST, allowed: false } }));
  await page.goto('/verbinden?anfrage=demo');
  await expect(page.getByText(t('mcp.connect.notAllowedTitle'))).toBeVisible();
  await expect(page.getByRole('button', { name: t('mcp.connect.allow') })).toHaveCount(0);
  await vos.check('Ohne Recht');

  // The admin of the set-up does not hold core.mcp.use; the answer of the
  // core gets it added in the browser only.
  await page.route('**/api/v1/me/rights', async (route) => {
    const res = await route.fetch();
    const body = (await res.json()) as { admin: boolean; rights: string[] };
    await route.fulfill({ response: res, json: { ...body, rights: [...body.rights, 'core.mcp.use'] } });
  });
  await page.goto('/konto/sicherheit');
  await expect(page.getByRole('heading', { level: 2, name: t('mcp.connections.title') })).toBeVisible();
  await expect(page.getByText(t('mcp.connections.none'))).toBeVisible();
  await vos.check('Sicherheit ohne Verbindung');

  await page.route('**/api/v1/me/mcp/connections', (route) => route.fulfill({ json: { connections: [CONNECTION] } }));
  await page.goto('/konto/sicherheit');
  await page.getByRole('button', { name: t('mcp.connections.disconnectLabel', { name: 'Claude' }) }).click();
  await expect(page.getByRole('heading', { level: 2, name: t('mcp.connections.disconnectTitle') })).toBeVisible();
  await vos.check('Trennen bestätigen');
});
