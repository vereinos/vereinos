import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { calls, click, flush, jsonResponse, renderApp, stubApi } from '@/test/render';
import { openDialog, toSummary } from '@/test/wizard';
import { ADDRESS_POLL_MS } from '@/lib/modules';

const PATH = '/verwaltung/module';
const OVERVIEW = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';
const JOBS = 'GET /api/v1/modules/jobs';
const INSTALL = 'POST /api/v1/modules/kasse/install';
const ADDRESS = 'GET /api/v1/modules/kasse/address';
const KASSE_URL = 'https://kasse-abcdefgh.verein.example/';

const entry = (over: Record<string, unknown> = {}) => ({
  id: 'kasse',
  name: { de: 'Vereinskasse', en: 'Till' },
  version: '2026.10.1',
  database: 'postgres',
  egress: false,
  ingress: true,
  resources: { memory_mb: 256, cpu: 0.5 },
  permissions: ['core.members.read'],
  installed: false,
  publisher: 'vereinos',
  manifest_sha256: 'a'.repeat(64),
  installed_version: '',
  update_available: false,
  consent: [],
  image: 'ghcr.io/vereinos/vereinos-kasse',
  ingress_path: '/',
  unsupported: [],
  previous: null,
  role_hints: [],
  ...over,
});

const KASSE = {
  id: 'kasse',
  name: { de: 'Vereinskasse', en: 'Till' },
  version: '2026.10.1',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: KASSE_URL,
  disturbed: false,
  resources: { memory_limit_mb: 256, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
};

const JOB_ID = '0123456789abcdef0123456789abcdef';
const job = (over: Record<string, unknown> = {}) => ({
  id: JOB_ID,
  action: 'install',
  module: 'kasse',
  purge: false,
  state: 'running',
  code: '',
  started_at: new Date(Date.now() - 42_000).toISOString(),
  finished_at: null,
  ...over,
});

type Answer = () => Response;

/** Routes with a sequence of answers each; the last one repeats. */
function setup(routes: Record<string, Answer[]>) {
  const n: Record<string, number> = {};
  return stubApi({
    routes: Object.fromEntries(
      Object.entries(routes).map(([k, answers]) => [
        k,
        () => {
          const i = n[k] ?? 0;
          n[k] = i + 1;
          return answers[Math.min(i, answers.length - 1)]!();
        },
      ]),
    ),
  });
}

const main = () => document.querySelector('main')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();

async function toAddSummary(catalog: unknown) {
  setup({
    [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
    [JOBS]: [() => jsonResponse({ jobs: [] })],
    [CATALOG]: [() => jsonResponse(catalog)],
  });
  await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language: 'de' } });
  await flush();
  await click(main().querySelector('[data-add="kasse"]'));
  await flush();
  await toSummary();
  return openDialog()!;
}

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('the hint before adding a module whose page waits for its certificate', () => {
  it('stands in the summary with title, "Why does this take a while?" to unfold and the help', async () => {
    const dialog = await toAddSummary({ modules: [entry()], too_new: [], address_wait: true });
    expect(dialog.querySelector('[data-wizard-step]')?.getAttribute('data-wizard-step')).toBe('summary');
    const hint = dialog.querySelector<HTMLElement>('[data-wizard-address-wait]')!;
    expect(hint).not.toBeNull();
    // A container of its own, not a footnote: before "Add".
    expect(hint.getAttribute('data-slot')).toBe('alert');
    expect(hint.compareDocumentPosition(dialog.querySelector('[data-install]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(norm(hint.querySelector('[data-slot="alert-title"]')?.textContent)).toBe('Bitte nach dem Hinzufügen kurz Geduld');
    expect(norm(hint.querySelector('[data-slot="alert-description"]')?.textContent)).toBe(
      'Nach dem Hinzufügen richtet VereinOS die Seite des Moduls ein. Das dauert bis zu 5 Minuten. Öffnest du die Seite früher, zeigt dein Browser eine Fehlermeldung. Das ist normal. Warte einfach und lade die Seite danach neu.',
    );
    const why = hint.querySelector<HTMLButtonElement>('[data-address-wait-why]')!;
    const text = hint.querySelector<HTMLElement>('[data-address-wait-why-text]')!;
    expect(norm(why.textContent)).toBe('Warum dauert das?');
    expect(why.tagName).toBe('BUTTON');
    expect(why.getAttribute('aria-expanded')).toBe('false');
    expect(why.getAttribute('aria-controls')).toBe(text.id);
    expect(text.hidden).toBe(true);
    await click(why);
    expect(why.getAttribute('aria-expanded')).toBe('true');
    expect(text.hidden).toBe(false);
    expect(norm(text.textContent)).toMatch(/^Jedes Modul bekommt eine eigene Internetadresse .* Du musst nichts tun\.$/);
    await click(why);
    expect(text.hidden).toBe(true);
    const help = [...hint.querySelectorAll('a')].find((a) => a.getAttribute('href') === '/hilfe/domain#modulseite');
    expect(norm(help?.textContent)).toContain('Mehr dazu in der Hilfe');
    // No server commands, no tooltip in place of the text.
    expect(hint.textContent).not.toContain('vos-core');
    expect(hint.querySelector('[data-tooltip]')).toBeNull();
    // "Cancel" stays, as before.
    expect([...dialog.querySelectorAll('button')].some((b) => norm(b.textContent) === 'Abbrechen')).toBe(true);
  });

  it.each([
    ['without address_wait', { modules: [entry()], too_new: [], address_wait: false }],
    ['from an older core', { modules: [entry()], too_new: [] }],
    ['for a module without a page', { modules: [entry({ ingress: false })], too_new: [], address_wait: true }],
  ])('is missing %s', async (_, catalog) => {
    const dialog = await toAddSummary(catalog);
    expect(dialog.querySelector('[data-wizard-step]')?.getAttribute('data-wizard-step')).toBe('summary');
    expect(dialog.querySelector('[data-wizard-address-wait]')).toBeNull();
  });
});

describe('the finish of the page while the address waits', () => {
  it('waits in the assistant and frees "Open" once the address is ready', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'setTimeout', 'clearTimeout'] });
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] }), () => jsonResponse({ supervisor: 'ok', modules: [KASSE] })],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [job({ state: 'succeeded', finished_at: '2026-12-18T10:01:00Z' })] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry()], too_new: [], address_wait: true })],
      [INSTALL]: [() => jsonResponse({ job: job() }, 202)],
      [ADDRESS]: [() => jsonResponse({ tls: 'acme', state: 'waiting' }), () => jsonResponse({ tls: 'acme', state: 'ready' })],
    });
    await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language: 'de' } });
    await flush();
    await click(main().querySelector('[data-add="kasse"]'));
    await flush();
    await toSummary();
    await click(openDialog()!.querySelector('[data-install]'));
    await flush();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    await flush();
    const finish = openDialog()!.querySelector<HTMLElement>('[data-finish]')!;
    expect(norm(finish.querySelector('h3')?.textContent)).toBe('Vereinskasse läuft.');
    const blocked = finish.querySelector<HTMLElement>('[data-next-open]')!;
    expect(blocked.tagName).toBe('BUTTON');
    expect(blocked.getAttribute('aria-disabled')).toBe('true');
    expect(calls(mock).filter((c) => c === ADDRESS)).toHaveLength(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADDRESS_POLL_MS);
    });
    await flush();
    expect(norm(finish.querySelector('h3')?.textContent)).toBe('Vereinskasse ist bereit.');
    expect(finish.querySelector('[data-next-open]')?.getAttribute('href')).toBe(KASSE_URL);
    expect(calls(mock).filter((c) => c === ADDRESS)).toHaveLength(2);
  });
});
