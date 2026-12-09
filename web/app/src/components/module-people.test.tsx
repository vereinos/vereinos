import { describe, expect, it } from 'vitest';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';
import { ADMIN, apiRole, GROUPS as CATALOG, IMKER, KASSE } from '@/test/roles';

// "Wer arbeitet damit?" on the page of an installed module (spec
// personen-uebersichten, part 3a-2).

const PATH = '/verwaltung/module/imkerei';
const HOLDERS_CALL = 'GET /api/v1/roles?holders=1';
const GROUP = '00000000-0000-4000-8000-0000000000b1';

const IMKEREI = {
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.10.0',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: 'https://imkerei.verein.example/',
  disturbed: false,
  resources: { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: null, cpu_percent: null },
};
const hint = { role: 'imker', name: { de: 'Imker' }, rights: ['imkerei.staende.lesen'], right_names: {}, state: 'create', missing: ['imkerei.staende.lesen'], role_name: '', role_rights: [], holders: 0, allowed: true, reason: '' };
const entry = (roleHints: unknown[]) => ({
  id: 'imkerei',
  name: { de: 'Imkerei' },
  version: '2026.10.0',
  database: 'postgres',
  egress: false,
  ingress: true,
  resources: { memory_mb: 384, cpu: 1 },
  permissions: ['core.members.read'],
  installed: true,
  publisher: 'vereinos',
  manifest_sha256: 'b'.repeat(64),
  installed_version: '2026.10.0',
  update_available: false,
  consent: [],
  image: 'codeberg.org/oerm/vereinos-imkerei',
  ingress_path: '/',
  unsupported: [],
  previous: { version: '2026.10.0', image: 'codeberg.org/oerm/vereinos-imkerei', egress: false, ingress_path: '/', permissions: ['core.members.read'] },
  role_hints: roleHints,
});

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
const ACCOUNTS = [account('acc-erika', 'Erika Ebert'), account('acc-anna', 'Anna Abel'), account('acc-bert', 'Bert Berg')];
const VOLK = apiRole('volk', 'Völker zählen', ['imkerei.staende.lesen', 'imkerei.staende.schreiben']);
const HOLDERS = {
  roles: [ADMIN, IMKER, KASSE, VOLK],
  holders: [
    { principal: 'acc-erika', role: 'admin', origins: ['direct'] },
    { principal: 'acc-anna', role: 'imker', origins: ['direct', `group:${GROUP}`] },
    { principal: 'acc-bert', role: 'kassenwart', origins: ['direct'] },
  ],
  scoped: [],
};

function stub({
  rights,
  holders = HOLDERS,
  hints = [hint],
  catalog = CATALOG,
}: { rights?: unknown; holders?: unknown; hints?: unknown[]; catalog?: typeof CATALOG } = {}) {
  return stubApi({
    rights,
    routes: {
      'GET /api/v1/modules': () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] }),
      'GET /api/v1/modules/catalog': () => jsonResponse({ modules: [entry(hints)] }),
      'GET /api/v1/modules/jobs': () => jsonResponse({ jobs: [] }),
      [HOLDERS_CALL]: () => jsonResponse(holders),
      'GET /api/v1/accounts': () => jsonResponse({ accounts: ACCOUNTS }),
      'GET /api/v1/departments': () => jsonResponse({ departments: [] }),
      'GET /api/v1/groups': () => jsonResponse({ groups: [{ id: GROUP, key: 'imker', name: 'Imkergruppe', kind: 'manual', rule: null, count: 1 }] }),
      'GET /api/v1/roles/rights': () => jsonResponse({ rights: catalog.flatMap((g) => g.rights.map((r) => r.id)), groups: catalog }),
    },
  });
}

async function open() {
  const app = await renderApp({ path: PATH });
  await flush();
  await flush();
  await flush();
  return app;
}

const section = () => document.querySelector('main [data-section="people"]');
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const fn = (id: string) => section()?.querySelector(`[data-module-function="${id}"]`);

describe('Wer arbeitet damit?', () => {
  it('lists the functions with rights of the module, Administration first, with what they allow and who has them (AC 8)', async () => {
    stub();
    await open();
    expect(section()?.querySelector('h2')?.textContent).toBe('Wer arbeitet damit?');
    expect([...section()!.querySelectorAll('[data-module-function]')].map((li) => li.getAttribute('data-module-function'))).toEqual(['admin', 'imker', 'volk']);
    expect(norm(fn('admin')?.querySelector('[data-module-function-rights]')?.textContent)).toBe('darf alles in diesem Modul');
    expect(norm(fn('admin')?.querySelector('[data-module-function-holders]')?.textContent)).toBe('Erika Ebert (direkt)');
    expect(norm(fn('imker')?.querySelector('[data-module-function-rights]')?.textContent)).toBe('Stände und Völker ansehen');
    expect(norm(fn('imker')?.querySelector('[data-module-function-holders]')?.textContent)).toBe('Anna Abel (direkt, über Gruppe Imkergruppe)');
    expect(norm(fn('volk')?.querySelector('[data-module-function-rights]')?.textContent)).toBe('Stände und Völker ansehen, Stände pflegen');
    expect(norm(fn('volk')?.textContent)).toContain('Hat noch niemand.');
    // Kassenwart has no right of the beekeeping module.
    expect(fn('kassenwart')).toBeNull();
    expect(section()?.textContent).not.toMatch(/imkerei\.|core\./);
  });

  it('without core.accounts.read shows the functions and how many, no names (AC 9)', async () => {
    const mock = stub({ rights: rightsOnly('core.modules.manage', 'core.roles.read') });
    await open();
    expect(norm(fn('imker')?.querySelector('[data-module-function-count]')?.textContent)).toBe('1 Person');
    expect(section()?.textContent).not.toMatch(/Anna|Erika/);
    expect(calls(mock)).not.toContain('GET /api/v1/accounts');
    // GET /departments needs core.members.read or core.departments.write: not asked without them.
    expect(calls(mock)).not.toContain('GET /api/v1/departments');
  });

  it('names the first three rights of a function and counts the rest', async () => {
    const more = ['a', 'b', 'c'].map((x) => ({ id: `imkerei.extra.${x}`, name: { de: `Extra ${x}`, en: `Extra ${x}` }, requires: [] }));
    const catalog = CATALOG.map((g) => (g.module === 'imkerei' ? { ...g, rights: [...g.rights, ...more] } : g));
    const many = apiRole('viel', 'Vieles', ['imkerei.staende.lesen', 'imkerei.staende.schreiben', ...more.map((r) => r.id)]);
    stub({ catalog, holders: { ...HOLDERS, roles: [ADMIN, many] } });
    await open();
    expect(norm(fn('viel')?.querySelector('[data-module-function-rights]')?.textContent)).toBe(
      'Stände und Völker ansehen, Stände pflegen, Extra a und 2 weitere Rechte',
    );
  });

  it('is missing without core.roles.read and does not ask for ?holders=1 (AC 9)', async () => {
    const mock = stub({ rights: rightsOnly('core.modules.manage', 'core.accounts.read') });
    await open();
    expect(document.querySelector('main [data-module-detail="imkerei"]')).not.toBeNull();
    expect(section()).toBeNull();
    expect(calls(mock)).not.toContain(HOLDERS_CALL);
  });

  it('says nobody works with it yet and leads to the suggested functions (AC 10)', async () => {
    stub({ holders: { roles: [ADMIN, KASSE], holders: [], scoped: [] } });
    await open();
    expect(section()?.querySelector('[data-module-people-empty] p')?.textContent).toBe(
      'Noch keine Funktion hat Rechte in diesem Modul. Die Administration darf hier alles.',
    );
    const link = section()!.querySelector<HTMLAnchorElement>('a[data-module-people-hints]')!;
    expect(link.textContent).toBe('Vorgeschlagene Funktionen ansehen');
    const target = document.getElementById(link.getAttribute('href')!.slice(1));
    // The heading of the section is the target: it takes the focus with a visible ring.
    expect(target?.tagName).toBe('H2');
    expect(target?.getAttribute('tabindex')).toBe('-1');
    expect(target?.closest('section')?.getAttribute('data-section')).toBe('roles');
    await click(link);
  });

  it('leads to the functions when the module suggests none (AC 10)', async () => {
    stub({ holders: { roles: [ADMIN], holders: [], scoped: [] }, hints: [] });
    await open();
    expect(section()?.querySelector('a[data-module-people-hints]')?.getAttribute('href')).toBe('/verwaltung/rollen');
  });
});
