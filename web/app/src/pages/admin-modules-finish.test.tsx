import { act } from 'react';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { calls, click, flush, jsonResponse, render, renderApp, rightsOnly, SIGNED_IN, stubApi, unmountAll } from '@/test/render';
import { openDialog, toSummary } from '@/test/wizard';
import { JobBar } from '@/components/module-job-bar';
import { createI18n } from '@/i18n';
import { toJob } from '@/lib/modules';
import de from '@/locales/de.json';
import en from '@/locales/en.json';

const PATH = '/verwaltung/module';
const OVERVIEW = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';
const JOBS = 'GET /api/v1/modules/jobs';
const INSTALL = 'POST /api/v1/modules/kasse/install';
const HINTS = 'POST /api/v1/modules/kasse/role-hints';
const PRINCIPALS = 'GET /api/v1/roles/kasse-lesen/principals';
const GROUPS = 'GET /api/v1/roles/kasse-lesen/groups';
const WIZARD_URL = 'https://kasse-abcdefgh.verein.example/einrichten';
const KASSE_URL = 'https://kasse-abcdefgh.verein.example/';

const HINT = {
  role: 'kasse-lesen',
  name: { de: 'Kasse ansehen', en: 'View till' },
  rights: ['kasse.lesen'],
  right_names: { 'kasse.lesen': { de: 'Buchungen ansehen', en: 'View bookings' } },
  state: 'create',
  missing: ['kasse.lesen'],
  role_name: '',
  role_rights: [],
  holders: 0,
  allowed: true,
  reason: '',
};

const entry = (roleHints: unknown[] = [], over: Record<string, unknown> = {}) => ({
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
  image: 'codeberg.org/oerm/vereinos-kasse',
  ingress_path: '/',
  unsupported: [],
  previous: null,
  role_hints: roleHints,
  ...over,
});

const IMKEREI = {
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.10.0',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: 'https://imkerei-k7m2qx9a.verein.example/',
  disturbed: false,
  resources: { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: null, cpu_percent: null },
};
const kasse = (setupState = 'open') => ({
  ...IMKEREI,
  id: 'kasse',
  name: { de: 'Vereinskasse', en: 'Till' },
  url: KASSE_URL,
  setup: { state: setupState, url: WIZARD_URL, allowed: true },
});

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
const done = () => job({ state: 'succeeded', finished_at: '2026-12-07T10:01:00Z' });

const main = () => document.querySelector('main')!;
const card = (id: string) => main().querySelector<HTMLElement>(`article[data-module="${id}"]`);
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const steps = (root: ParentNode | null | undefined) =>
  [...(root?.querySelectorAll('[data-next-step]') ?? [])].map((li) => `${li.getAttribute('data-next-step')}:${li.getAttribute('data-done')}`);

type Answer = (init?: RequestInit) => Response | Promise<Response>;

/** Routes with a sequence of answers each; the last one repeats. */
function setup(routes: Record<string, Answer[]>, rights?: unknown) {
  const n: Record<string, number> = {};
  const handlers = Object.fromEntries(
    Object.entries(routes).map(([k, answers]) => [
      k,
      (init?: RequestInit) => {
        const i = n[k] ?? 0;
        n[k] = i + 1;
        return answers[Math.min(i, answers.length - 1)]!(init);
      },
    ]),
  );
  return stubApi({ rights, routes: handlers });
}

async function open(path = PATH) {
  const app = await renderApp({ path, settings: { scheme: 'system', language: 'de' } });
  await flush();
  return app;
}

async function tick() {
  await act(async () => {
    vi.advanceTimersByTime(2000);
  });
  await flush();
  await flush();
}

/** Adds kasse through the assistant; closes it after the start unless keepOpen. */
async function add({ roles, keepOpen }: { roles: boolean; keepOpen: boolean }) {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  const mock = setup({
    [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] }), () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, kasse()] })],
    [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [done()] })],
    [CATALOG]: [() => jsonResponse({ modules: [entry(roles ? [HINT] : [])] })],
    [INSTALL]: [() => jsonResponse({ job: job() }, 202)],
    [HINTS]: [() => new Response(null, { status: 204 })],
    [PRINCIPALS]: [() => jsonResponse({ principals: [] })],
    [GROUPS]: [() => jsonResponse({ groups: [] })],
  });
  await open(`${PATH}?tab=add`);
  await click(main().querySelector('[data-add="kasse"]'));
  await flush();
  await toSummary();
  await click(openDialog()!.querySelector('[data-install]'));
  await flush();
  if (!keepOpen) await click(openDialog()!.querySelector('[data-wizard-close]'));
  await tick();
  await flush();
  return mock;
}

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('the progress of a job', () => {
  const start = Date.parse('2026-12-07T10:00:00Z');
  async function bar(action: string, seconds: number) {
    vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] });
    vi.setSystemTime(start + seconds * 1000);
    const j = toJob({ ...job({ action, started_at: new Date(start).toISOString() }) });
    await render(
      <I18nextProvider i18n={createI18n('de')}>
        <MemoryRouter>
          <JobBar job={j} name="Vereinskasse" />
        </MemoryRouter>
      </I18nextProvider>,
    );
    return document.querySelector('[data-job]')!;
  }

  it.each([
    [5, '· seit 0:05', false],
    [4 * 60 + 59, '· seit 4:59', false],
    [5 * 60, '· seit 5:00', true],
    [61 * 60, '· seit über 1 Stunde', true],
    [125 * 60, '· seit über 2 Stunden', true],
  ])('after %i s says "%s", calm hint %s', async (seconds, since, slow) => {
    const el = await bar('install', seconds);
    expect(norm(el.querySelector('[data-elapsed]')?.textContent)).toBe(since);
    expect(el.textContent).toContain('meist 1–2 Minuten');
    // A bar without a percentage: the module management reports no phases.
    const progress = el.querySelector('[role="progressbar"]')!;
    expect(progress.hasAttribute('aria-valuenow')).toBe(false);
    // Never full: a third of the track, wandering only where motion is fine.
    const fill = progress.querySelector('[data-job-bar-fill]')!;
    const classes = fill.className.split(/\s+/);
    expect(classes).toContain('w-1/3');
    expect(classes).not.toContain('w-full');
    // Without motion the whole track is tinted: busy, not a share done.
    expect(classes).toEqual(expect.arrayContaining(['motion-reduce:w-full', 'motion-reduce:bg-primary/38']));
    expect(fill.className).toContain('motion-safe:animate-indeterminate');
    const hint = el.querySelector('[data-job-slow]');
    expect(hint !== null).toBe(slow);
    if (hint) {
      expect(hint.textContent).toContain('Das dauert länger als üblich. Du musst nichts tun.');
      expect(hint.textContent).toContain('nach etwa einer Viertelstunde');
      expect(hint.querySelector('a')?.getAttribute('href')).toBe('/hilfe/module#installieren');
    }
  });

  it('links the hint of an update to the help on updating', async () => {
    const el = await bar('update', 6 * 60);
    const link = el.querySelector('[data-job-slow] a')!;
    expect(link.getAttribute('href')).toBe('/hilfe/module#aktualisieren');
    expect(norm(link.textContent)).toContain('Hilfe: Wenn es lange dauert');
  });

  it('shows the hint once five minutes have passed, only for adding and updating', async () => {
    const el = await bar('install', 4 * 60 + 59);
    expect(el.querySelector('[data-job-slow]')).toBeNull();
    await act(async () => {
      vi.advanceTimersByTime(1000);
    });
    expect(el.querySelector('[data-job-slow]')).not.toBeNull();
    unmountAll();
    const backup = await bar('backup', 10 * 60);
    expect(backup.querySelector('[data-job-slow]')).toBeNull();
    expect(backup.textContent).not.toContain('meist');
  });
});

describe('the finish after adding a module', () => {
  it.each([
    [true, ['confirmed:done', 'adding:current', 'roles:todo', 'done:todo']],
    [false, ['confirmed:done', 'adding:current', 'done:todo']],
  ])('while adding with roles %s, the assistant names the steps it knows', async (roles, expected) => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(72);
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [job()] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry(roles ? [HINT] : [])] })],
      [INSTALL]: [() => jsonResponse({ job: job() }, 202)],
    });
    await open(`${PATH}?tab=add`);
    await click(main().querySelector('[data-add="kasse"]'));
    await flush();
    await toSummary();
    await click(openDialog()!.querySelector('[data-install]'));
    await flush();
    const dialog = openDialog()!;
    expect(dialog.querySelector('[data-wizard-heading="running"]')?.textContent).toBe('Vereinskasse wird hinzugefügt');
    const progress = [...dialog.querySelectorAll('[data-progress-step]')].map(
      (li) => `${li.getAttribute('data-progress-step')}:${li.getAttribute('data-state')}`,
    );
    expect(progress).toEqual(expected);
    expect(dialog.querySelector('[aria-current="step"]')?.textContent).toBe('Hinzufügen');
    expect(dialog.querySelector('[data-wizard-then]')?.textContent).toBe('Danach erscheinen hier die nächsten Schritte.');
    // The fixed buttons keep the focus clear of them: the dialog scrolls no further than their top.
    expect(dialog.querySelector('[data-wizard-footer]')).not.toBeNull();
    expect(dialog.style.scrollPaddingBottom).toBe('72px');
    // The heading says what happens; the progress below does not repeat it.
    expect(dialog.querySelector('[data-job-progress]')?.textContent).not.toContain('wird hinzugefügt');
  });

  it.each([
    [true, true],
    [true, false],
    [false, true],
    [false, false],
  ])('in the assistant %s, with roles %s: ready, the roles nobody has yet, the next steps', async (keepOpen, roles) => {
    const mock = await add({ roles, keepOpen });
    const finish = keepOpen ? openDialog()!.querySelector('[data-finish]')! : main().querySelector('[data-finish-section]')!;
    expect(finish).not.toBeNull();
    const heading = finish.querySelector(keepOpen ? 'h3' : 'h2')!;
    expect(heading.textContent).toBe('Vereinskasse ist bereit.');
    expect(document.activeElement).toBe(heading);
    if (!keepOpen) expect(openDialog()).toBeUndefined();
    const line = finish.querySelector('[data-finish-roles="applied"]');
    expect(norm(line?.textContent) || null).toBe(roles ? '1 Funktion ist angelegt – noch hat sie niemand.' : null);
    expect(calls(mock).filter((c) => c === HINTS)).toHaveLength(roles ? 1 : 0);
    // Settings only with a setup wizard, roles only when taken over.
    expect(steps(finish)).toEqual(roles ? ['setup:false', 'roles:false', 'open:false'] : ['setup:false', 'open:false']);
    expect(finish.querySelector('[data-next-step="setup"] [data-setup-now] a')?.getAttribute('href')).toBe(WIZARD_URL);
    if (roles) {
      expect(finish.querySelector('[data-next-accounts]')?.getAttribute('href')).toBe('/verwaltung/personen');
      expect(finish.querySelector('[data-next-role="kasse-lesen"]')?.getAttribute('href')).toBe('/verwaltung/rollen/kasse-lesen');
      expect(finish.querySelector('[data-next-role]')?.textContent).toBe('Zur Funktion „Kasse ansehen“');
    }
    expect(finish.querySelector('[data-next-open]')?.getAttribute('href')).toBe(KASSE_URL);
    expect(button(finish, 'Später')).toBeDefined();
    expect(button(finish, 'Jetzt nicht')).toBeDefined();
    // No second message beside it.
    expect(main().querySelector('[data-outcome]')).toBeNull();
    expect(main().querySelector('[data-role-hints-outcome]')).toBeNull();
  });

  it('puts the new card on top of "Installed", highlighted, with the focus after "Later"', async () => {
    await add({ roles: false, keepOpen: true });
    await click(button(openDialog()!, 'Später')!);
    await flush();
    expect(openDialog()).toBeUndefined();
    expect(main().querySelector('[role="tab"][aria-selected="true"]')?.getAttribute('data-tab')).toBe('installed');
    const cards = [...main().querySelectorAll('article[data-module]')].map((a) => a.getAttribute('data-module'));
    // Vereinskasse comes after Imkerei by name, but first while it is new.
    expect(cards).toEqual(['kasse', 'imkerei']);
    expect(card('kasse')!.hasAttribute('data-fresh')).toBe(true);
    expect(card('kasse')!.className).toContain('outline-primary');
    expect(card('kasse')!.querySelector('[data-fresh-label]')?.textContent).toBe('neu hinzugefügt');
    expect(card('imkerei')!.querySelector('[data-fresh-label]')).toBeNull();
    expect(card('imkerei')!.hasAttribute('data-fresh')).toBe(false);
    expect(document.activeElement).toBe(card('kasse')!.querySelector('[data-detail-link]'));
  });
});

const button = (root: ParentNode, text: string) =>
  [...root.querySelectorAll('button')].find((b) => norm(b.textContent) === text);

describe('next steps kept with "Later" and "Not now"', () => {
  it('shows "Later" on the card, after a reload too, ticks what is done and goes when all is', async () => {
    await add({ roles: true, keepOpen: true });
    await click(button(openDialog()!, 'Später')!);
    await flush();
    expect(JSON.parse(window.localStorage.getItem('vos.modules.next.kasse')!)).toEqual({
      state: 'later',
      roles: ['kasse-lesen'],
      opened: false,
    });
    // Settings still open are the more pressing hint; the next steps come last.
    expect(card('kasse')?.querySelector('[data-hint]')?.getAttribute('data-hint')).toBe('setup');

    // A reload: settings done meanwhile, the role has a group now.
    unmountAll();
    vi.useRealTimers();
    let groups: string[] = [];
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, kasse('done')] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry([{ ...HINT, state: 'present', role_name: 'Kasse ansehen' }], { installed: true })] })],
      [PRINCIPALS]: [() => jsonResponse({ principals: [] })],
      [GROUPS]: [() => jsonResponse({ groups: groups.map((g) => ({ group_id: g, kind: 'manual', reach: 2 })) })],
    });
    await open();
    await flush();
    const hint = () => card('kasse')?.querySelector('[data-hint="nextSteps"]');
    expect(norm(hint()?.textContent)).toBe('Nächste Schritte (1 von 3 erledigt)');
    // Not on the card in the old place, and not twice: one hint line only.
    expect(card('imkerei')?.querySelector('[data-hint="nextSteps"]')).toBeNull();

    await click(hint()!.querySelector('button'));
    await flush();
    const dialog = openDialog()!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Nächste Schritte für Vereinskasse');
    expect(steps(dialog)).toEqual(['setup:true', 'roles:false', 'open:false']);
    // Opening ticks it at once.
    const link = dialog.querySelector<HTMLAnchorElement>('[data-next-open]')!;
    link.addEventListener('click', (e) => e.preventDefault());
    await click(link);
    expect(steps(openDialog())).toEqual(['setup:true', 'roles:false', 'open:true']);
    await click(button(openDialog()!, 'Später')!);
    expect(norm(hint()?.textContent)).toBe('Nächste Schritte (2 von 3 erledigt)');

    // The role gets a group: checked again when the window has the focus back.
    groups = ['vorstand'];
    await act(async () => {
      window.dispatchEvent(new Event('focus'));
    });
    await flush();
    await flush();
    expect(hint()).toBeFalsy();
    expect(window.localStorage.getItem('vos.modules.next.kasse')).toBeNull();
  });

  it('"Not now" takes the hint off the card; the page of the module keeps the steps', async () => {
    await add({ roles: false, keepOpen: true });
    await click(button(openDialog()!, 'Jetzt nicht')!);
    await flush();
    expect(JSON.parse(window.localStorage.getItem('vos.modules.next.kasse')!).state).toBe('dismissed');
    expect(card('kasse')?.querySelector('[data-hint="nextSteps"]')).toBeNull();
    expect(document.activeElement).toBe(card('kasse')!.querySelector('[data-detail-link]'));

    unmountAll();
    vi.useRealTimers();
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, kasse()] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry([], { installed: true })] })],
    });
    await open(`${PATH}/kasse`);
    const section = main().querySelector('[data-section="next-steps"]')!;
    expect(section.querySelector('h2')?.textContent).toBe('Nächste Schritte');
    expect(steps(section)).toEqual(['setup:false', 'open:false']);
  });

  it('gives no tick for the roles without core.roles.read and asks nothing about them', async () => {
    window.localStorage.setItem('vos.modules.next.kasse', JSON.stringify({ state: 'later', roles: ['kasse-lesen'], opened: true }));
    const mock = setup(
      {
        [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [kasse('done')] })],
        [JOBS]: [() => jsonResponse({ jobs: [] })],
        [CATALOG]: [() => jsonResponse({ modules: [] })],
      },
      rightsOnly('core.modules.manage'),
    );
    await open(`${PATH}/kasse`);
    const section = main().querySelector('[data-section="next-steps"]')!;
    expect(steps(section)).toEqual(['setup:true', 'roles:unknown', 'open:true']);
    expect(section.querySelector('[data-next-accounts]')).not.toBeNull();
    expect(calls(mock).some((c) => c.startsWith('GET /api/v1/roles'))).toBe(false);
    // Nothing countable is left: no hint on the card.
    await click(document.querySelector('a[data-back]'));
    expect(card('kasse')?.querySelector('[data-hint="nextSteps"]')).toBeNull();
  });

  it.each([
    ['only "Open" at all', 'imkerei', 'later', null],
    ['the settings done, "Open" left', 'kasse', 'later', null],
    ['"Not now", the page of the module keeps it', 'kasse', 'dismissed', 'dismissed'],
  ])('gives no hint on the card and forgets "Later" when %s', async (_, id, state, kept) => {
    window.localStorage.setItem(`vos.modules.next.${id}`, JSON.stringify({ state, roles: [], opened: false }));
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, kasse('done')] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [] })],
    });
    await open();
    expect(card(id)?.querySelector('[data-hint="nextSteps"]')).toBeNull();
    const left = window.localStorage.getItem(`vos.modules.next.${id}`);
    expect(left && JSON.parse(left).state).toBe(kept);
  });

  it('forgets the steps of a module that is gone', async () => {
    window.localStorage.setItem('vos.modules.next.kasse', JSON.stringify({ state: 'later', roles: [], opened: false }));
    window.localStorage.setItem('vos.modules.next.imkerei', JSON.stringify({ state: 'dismissed', roles: [], opened: false }));
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [] })],
    });
    await open();
    expect(window.localStorage.getItem('vos.modules.next.kasse')).toBeNull();
    expect(window.localStorage.getItem('vos.modules.next.imkerei')).not.toBeNull();
  });
});

describe('a reload while a module is being added', () => {
  it('drops the roles another account chose in this tab', async () => {
    // Account A started adding with roles, then B signed in here: B must not take A's choice over.
    window.sessionStorage.setItem(
      'vos.modules.install',
      JSON.stringify({ account: 'acc-a', jobId: JOB_ID, module: 'kasse', choices: ['kasse-lesen'], fromRights: {} }),
    );
    let posted = 0;
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, kasse()] })],
      [JOBS]: [() => jsonResponse({ jobs: [done()] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry([HINT], { installed: true })] })],
      [HINTS]: [
        () => {
          posted++;
          return new Response(null, { status: 204 });
        },
      ],
    });
    await open();
    await flush();
    await flush();
    expect(posted).toBe(0);
    expect(window.sessionStorage.getItem('vos.modules.install')).toBeNull();
    expect(main().querySelector('[data-finish-section]')).toBeNull();
  });

  it('compares an extended role with the rights it had when chosen', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const extend = { ...HINT, role: 'kassenwart', state: 'extend', role_name: 'Kassenwart', role_rights: ['core.members.read', 'kasse.lesen'] };
    window.sessionStorage.setItem(
      'vos.modules.install',
      JSON.stringify({
        account: SIGNED_IN.account.id,
        jobId: JOB_ID,
        module: 'kasse',
        choices: ['kassenwart'],
        fromRights: { kassenwart: ['core.members.read'] },
      }),
    );
    const bodies: unknown[] = [];
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] }), () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, kasse()] })],
      [JOBS]: [() => jsonResponse({ jobs: [job()] }), () => jsonResponse({ jobs: [done()] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry([extend])] })],
      [HINTS]: [
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return new Response(null, { status: 204 });
        },
      ],
    });
    await open();
    await flush();
    await tick();
    await flush();
    expect(bodies).toEqual([
      {
        lang: 'de',
        apply: [{ role: 'kassenwart', rights: ['kasse.lesen'], from_name: 'Kassenwart', from_rights: ['core.members.read'] }],
      },
    ]);
  });

  it('shows the name from the catalog and the time, takes the roles over and ends with the finish', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    window.sessionStorage.setItem(
      'vos.modules.install',
      JSON.stringify({ account: SIGNED_IN.account.id, jobId: JOB_ID, module: 'kasse', choices: ['kasse-lesen'], fromRights: {} }),
    );
    const bodies: unknown[] = [];
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] }), () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, kasse()] })],
      [JOBS]: [() => jsonResponse({ jobs: [job()] }), () => jsonResponse({ jobs: [done()] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry([HINT])] })],
      [HINTS]: [
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return new Response(null, { status: 204 });
        },
      ],
      [PRINCIPALS]: [() => jsonResponse({ principals: [] })],
      [GROUPS]: [() => jsonResponse({ groups: [] })],
    });
    await open();
    await flush();
    const bar = main().querySelector('[data-job="running"]')!;
    expect(bar.textContent).toContain('Vereinskasse wird hinzugefügt …');
    expect(norm(bar.querySelector('[data-elapsed]')?.textContent)).toMatch(/^· seit 0:4\d$/);
    await tick();
    await flush();
    expect(bodies).toEqual([{ lang: 'de', apply: [{ role: 'kasse-lesen', rights: ['kasse.lesen'] }] }]);
    const finish = main().querySelector('[data-finish-section]')!;
    expect(finish.querySelector('h2')?.textContent).toBe('Vereinskasse ist bereit.');
    expect(norm(finish.querySelector('[data-finish-roles]')?.textContent)).toBe('1 Funktion ist angelegt – noch hat sie niemand.');
    expect(steps(finish)).toEqual(['setup:false', 'roles:false', 'open:false']);
    expect(window.sessionStorage.getItem('vos.modules.install')).toBeNull();
  });

  it('keeps the roles of the install in sessionStorage while it runs, and drops them when it fails', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [job({ state: 'failed', code: 'pull_failed', finished_at: '2026-12-07T10:01:00Z' })] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry([HINT])] })],
      [INSTALL]: [() => jsonResponse({ job: job() }, 202)],
    });
    await open(`${PATH}?tab=add`);
    await click(main().querySelector('[data-add="kasse"]'));
    await flush();
    await toSummary();
    await click(openDialog()!.querySelector('[data-install]'));
    await flush();
    expect(JSON.parse(window.sessionStorage.getItem('vos.modules.install')!)).toEqual({
      account: SIGNED_IN.account.id,
      jobId: JOB_ID,
      module: 'kasse',
      choices: ['kasse-lesen'],
      fromRights: {},
    });
    await tick();
    expect(window.sessionStorage.getItem('vos.modules.install')).toBeNull();
    // The failure in the assistant: everyday words and "Try again", which starts over.
    const failed = openDialog()!.querySelector('[data-outcome="failed"]')!;
    expect(failed.textContent).toContain('Vereinskasse ließ sich nicht hinzufügen.');
    await click(failed.querySelector('[data-retry]'));
    await flush();
    expect(openDialog()!.querySelector('[data-wizard-step]')?.textContent).toBe('Schritt 1 von 3');
    expect(window.localStorage.getItem('vos.modules.next.kasse')).toBeNull();
  });
});

describe('texts of the module page', () => {
  it.each([
    ['de', de],
    ['en', en],
  ])('name no database in "Back up all modules" (%s)', (_, locale) => {
    const text = locale.modules.backupAllDialog.text;
    expect(text).not.toMatch(/SQLite|PostgreSQL/);
  });

  it.each([
    ['de', de],
    ['en', en],
  ])('say nothing of the supervisor in the assistant and the finish (%s)', (_, locale) => {
    const all = JSON.stringify([locale.modules.wizard, locale.modules.finish]);
    expect(all).not.toMatch(/supervisor/i);
  });
});
