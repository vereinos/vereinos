import type { ReactNode } from 'react';
import { I18nextProvider } from 'react-i18next';
import { describe, expect, it } from 'vitest';
import { createI18n } from '@/i18n';
import { flush, idsOutsideDetails, jsonResponse, render as renderNode, renderApp, stubApi } from '@/test/render';
import { PermissionList } from './module-catalog';

const render = (node: ReactNode) => renderNode(<I18nextProvider i18n={createI18n('de')}>{node}</I18nextProvider>);

const COUNTERS = 'Zahlen in der oberen Leiste anzeigen, etwa ungelesene Nachrichten';
const OTHER = 'Ein weiteres Recht (unter „Details“)';
const items = (root: ParentNode) => [...root.querySelectorAll('[data-permissions] > li')].map((li) => li.textContent);

describe('PermissionList', () => {
  it('names every permission in words and keeps the IDs in a closed "Details"', async () => {
    const ids = ['core.members.read', 'core.counters.write', 'core.unknown.thing'];
    const app = await render(<PermissionList permissions={ids} />);
    expect(items(app.container)).toEqual(['Mitglieder lesen', COUNTERS, OTHER]);
    expect(app.container.querySelector('[data-permissions] code')).toBeNull();
    const details = app.container.querySelector<HTMLDetailsElement>('details[data-permission-ids]')!;
    expect(details.open).toBe(false);
    expect(details.querySelector('summary')?.textContent).toBe('Details');
    expect([...details.querySelectorAll('code')].map((c) => c.textContent)).toEqual(ids);
    expect(idsOutsideDetails(app.container, ids)).toEqual([]);
  });

  it('leaves the IDs to the "Details" elsewhere with ids={false}, and drops the one asked for apart', async () => {
    const app = await render(<PermissionList permissions={['core.register.address', 'imkerei.fremd']} without="core.register.address" ids={false} />);
    expect(items(app.container)).toEqual([OTHER]);
    expect(app.container.querySelector('details')).toBeNull();
    expect(idsOutsideDetails(app.container, ['imkerei.fremd', 'core.register.address'])).toEqual([]);
  });
});

const SHA = 'c'.repeat(64);
const CHAT_PERMISSIONS = ['core.members.read', 'core.roles.read', 'core.notifications.send', 'core.counters.write'];

const chat = (over: Record<string, unknown> = {}) => ({
  id: 'chat',
  name: { de: 'Chat', en: 'Chat' },
  version: '2026.11.8',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: CHAT_PERMISSIONS,
  installed: false,
  publisher: 'vereinos',
  manifest_sha256: SHA,
  installed_version: '',
  update_available: false,
  consent: [],
  image: 'codeberg.org/oerm/vereinos-chat',
  ingress_path: '/',
  unsupported: [],
  previous: null,
  role_hints: [],
  guest_rights: [],
  guest_right_names: {},
  ...over,
});

const PREVIOUS = { version: '2026.11.8', image: 'codeberg.org/oerm/vereinos-chat', egress: false, ingress_path: '/', permissions: CHAT_PERMISSIONS };

const INSTALLED = {
  id: 'chat',
  name: { de: 'Chat', en: 'Chat' },
  version: '2026.11.8',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: 'https://chat-k7m2qx9a.verein.example/',
  disturbed: false,
  resources: { memory_limit_mb: 64, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
  update: '',
};

async function open(path: string, installed: boolean) {
  stubApi({
    routes: {
      'GET /api/v1/modules': () => jsonResponse({ supervisor: 'ok', modules: installed ? [INSTALLED] : [] }),
      'GET /api/v1/modules/jobs': () => jsonResponse({ jobs: [] }),
      'GET /api/v1/modules/catalog': () =>
        jsonResponse({ modules: [chat(installed ? { installed: true, installed_version: '2026.11.8', previous: PREVIOUS } : {})] }),
    },
  });
  await renderApp({ path, settings: { scheme: 'system', language: 'de' } });
  await flush();
  await flush();
  return document.querySelector('main')!;
}

describe('the permissions of Chat', () => {
  it('stand in words on the card of the catalog, the IDs only in a closed "Details"', async () => {
    const main = await open('/verwaltung/module?tab=add', false);
    const card = main.querySelector('[data-catalog="chat"]')!;
    expect(items(card)).toEqual(['Mitglieder lesen', 'Funktionen lesen', 'Benachrichtigungen senden', COUNTERS]);
    expect(card.textContent).not.toMatch(/Kennung/);
    expect(idsOutsideDetails(card, CHAT_PERMISSIONS)).toEqual([]);
  });

  it('stand in words on the page of the module, the IDs only in a closed "Details"', async () => {
    const main = await open('/verwaltung/module/chat', true);
    const may = main.querySelector('[data-section="may"]')!;
    expect(items(may)).toEqual(['Mitglieder lesen', 'Funktionen lesen', 'Benachrichtigungen senden', COUNTERS]);
    expect(may.querySelector<HTMLDetailsElement>('details[data-permission-ids]')?.open).toBe(false);
    expect(idsOutsideDetails(may, CHAT_PERMISSIONS)).toEqual([]);
  });
});
