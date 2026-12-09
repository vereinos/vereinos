import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { calls, click, flush, jsonResponse, renderApp, stubApi } from '@/test/render';
import { toSummary } from '@/test/wizard';
import { preselectedRoleHints, roleHintChoices, toCatalog } from '@/lib/modules';

const PATH = '/verwaltung/module';
const OVERVIEW = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';
const JOBS = 'GET /api/v1/modules/jobs';
const INSTALL = 'POST /api/v1/modules/imkerei/install';
const UPDATE = 'POST /api/v1/modules/imkerei/update';
const HINTS = 'POST /api/v1/modules/imkerei/role-hints';
const SHA = 'b'.repeat(64);

const RIGHT_NAMES = {
  'imkerei.staende.lesen': { de: 'Stände und Völker ansehen', en: 'View apiaries and hives' },
  'imkerei.staende.schreiben': { de: 'Stände pflegen', en: 'Manage apiaries' },
  'imkerei.nachweise.drucken': { de: 'Nachweise drucken', en: 'Print proofs' },
};

const hint = (over: Record<string, unknown> = {}) => ({
  role: 'imkerei-lesen',
  name: { de: 'Imkerei ansehen', en: 'View beekeeping' },
  rights: ['imkerei.staende.lesen'],
  right_names: { 'imkerei.staende.lesen': RIGHT_NAMES['imkerei.staende.lesen'] },
  state: 'create',
  missing: ['imkerei.staende.lesen'],
  role_name: '',
  role_rights: [],
  holders: 0,
  allowed: true,
  reason: '',
  ...over,
});

/** imker exists with one of three rights and two holders. */
const IMKER_EXTEND = hint({
  role: 'imker',
  name: { de: 'Imker', en: 'Beekeeper' },
  rights: ['imkerei.staende.lesen', 'imkerei.staende.schreiben', 'imkerei.nachweise.drucken'],
  right_names: RIGHT_NAMES,
  state: 'extend',
  missing: ['imkerei.staende.schreiben', 'imkerei.nachweise.drucken'],
  role_name: 'Imkerinnen <b>&</b> Imker',
  role_rights: ['imkerei.staende.lesen'],
  holders: 2,
});
const DRUCKEN_FORBIDDEN = hint({
  role: 'imkerei-drucken',
  name: { de: 'Nachweise drucken', en: 'Print proofs' },
  rights: ['imkerei.nachweise.drucken'],
  right_names: {},
  missing: ['imkerei.nachweise.drucken'],
  allowed: false,
  reason: 'escalation',
});
const PRESENT = hint({ role: 'schon-da', state: 'present', missing: [], role_name: 'Schon da', role_rights: ['imkerei.staende.lesen'] });

const entry = (roleHints: unknown[], over: Record<string, unknown> = {}) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.7',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: ['core.members.read'],
  installed: false,
  publisher: 'vereinos',
  manifest_sha256: SHA,
  installed_version: '',
  update_available: false,
  consent: [],
  image: 'codeberg.org/oerm/vereinos-imkerei',
  ingress_path: '/',
  unsupported: [],
  previous: null,
  role_hints: roleHints,
  ...over,
});

const INSTALLED = {
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.6',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: 'https://imkerei-k7m2qx9a.verein.example/',
  disturbed: false,
  resources: { memory_limit_mb: 64, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
  update: '',
};

const job = (over: Record<string, unknown> = {}) => ({
  id: '0123456789abcdef0123456789abcdef',
  action: 'install',
  module: 'imkerei',
  purge: false,
  state: 'running',
  code: '',
  started_at: '2026-11-17T09:00:00Z',
  finished_at: null,
  ...over,
});
const done = (over: Record<string, unknown> = {}) => job({ state: 'succeeded', finished_at: '2026-11-17T09:01:00Z', ...over });

const main = () => document.querySelector('main')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
/** The texts of the innermost elements of el, separated by spaces, as they show on separate lines. */
const leaves = (el: Element | null | undefined) =>
  norm(
    [...(el?.querySelectorAll('*') ?? [])]
      .filter((e) => e.children.length === 0)
      .map((e) => e.textContent)
      .join(' '),
  );
const openDialog = () => [...document.querySelectorAll('dialog')].filter((d) => d.open).at(-1);
const button = (root: ParentNode, text: string) =>
  [...root.querySelectorAll('button')].find((b) => norm(b.textContent) === text);
const box = (role: string) =>
  openDialog()!.querySelector<HTMLInputElement>(`[data-role-hint="${role}"] input[type="checkbox"]`)!;

type Answer = (init?: RequestInit) => Response | Promise<Response>;

/** Routes with a sequence of answers each; the last one repeats. */
function setup(routes: Record<string, Answer[]>) {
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
  return stubApi({ routes: handlers });
}

async function tick() {
  await act(async () => {
    vi.advanceTimersByTime(2000);
  });
  await flush();
  await flush();
}

/** Opens "Add module" with the catalog of hints and installs imkerei with the boxes as toggled by choose. */
async function install(hints: unknown[], hintAnswers: Answer[], choose: () => Promise<void> = async () => {}) {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  const bodies: unknown[] = [];
  const mock = setup({
    [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] }), () => jsonResponse({ supervisor: 'ok', modules: [INSTALLED] })],
    [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [done()] })],
    [CATALOG]: [() => jsonResponse({ modules: [entry(hints)] })],
    [INSTALL]: [() => jsonResponse({ job: job() }, 202)],
    [HINTS]: hintAnswers.map((a) => (init?: RequestInit) => {
      bodies.push(JSON.parse(String(init?.body)));
      return a(init);
    }),
  });
  await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language: 'de' } });
  await flush();
  await click(main().querySelector('[data-add]'));
  await flush();
  // To the step "Roles".
  await click(openDialog()!.querySelector('[data-wizard-next]'));
  await choose();
  await toSummary();
  await click(button(openDialog()!, 'Hinzufügen')!);
  await flush();
  await tick();
  await flush();
  return { mock, bodies };
}

afterEach(() => {
  vi.useRealTimers();
});

describe('suggested roles when adding a module', () => {
  it('shows only suggestions that change something: all it may take over preselected, extensions highlighted', async () => {
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry([hint(), IMKER_EXTEND, DRUCKEN_FORBIDDEN, PRESENT])] })],
    });
    await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language: 'de' } });
    await flush();
    await click(main().querySelector('[data-add]'));
    await flush();
    // With suggestions the assistant has three steps; the roles are the second.
    expect(openDialog()!.querySelector('[data-wizard-step]')?.textContent).toBe('Schritt 1 von 3');
    expect(openDialog()!.querySelector('[data-role-hints]')).toBeNull();
    await click(openDialog()!.querySelector('[data-wizard-next]'));
    expect(openDialog()!.querySelector('[data-wizard-step]')?.textContent).toBe('Schritt 2 von 3');
    expect(document.activeElement).toBe(openDialog()!.querySelector('[data-wizard-heading="roles"]'));
    expect(openDialog()!.textContent).toContain('Damit jemand mit Imkerei arbeiten kann, braucht er eine Funktion.');
    const section = openDialog()!.querySelector('[data-role-hints]')!;
    expect(section.querySelector('legend')?.textContent).toBe('Vorgeschlagene Funktionen');
    // The IDs of roles and rights only under "Details".
    expect(section.querySelector('code')).toBeNull();
    const ids = openDialog()!.querySelector('[data-wizard-ids="roles"]')!;
    expect(ids.closest('details')).not.toBeNull();
    expect(norm(ids.textContent)).toContain('Imkerei ansehen: imkerei-lesen');
    expect([...section.querySelectorAll('[data-role-hint]')].map((r) => r.getAttribute('data-role-hint'))).toEqual([
      'imkerei-lesen',
      'imker',
      'imkerei-drucken',
    ]);

    const create = section.querySelector('[data-role-hint="imkerei-lesen"]')!;
    expect(box('imkerei-lesen').checked).toBe(true);
    expect(leaves(create.querySelector('label'))).toBe('Imkerei ansehen');
    expect(norm(create.querySelector('[data-role-hint-text]')?.textContent)).toBe('Neue Funktion mit 1 Recht:');
    expect(leaves(create.querySelector('[data-role-hint-rights]'))).toBe('Stände und Völker ansehen');

    const extend = section.querySelector('[data-role-hint="imker"]')!;
    // An existing role, e.g. a ready-made one created before the module, is completed unless the person unticks it.
    expect(box('imker').checked).toBe(true);
    expect(extend.className).toContain('bg-tertiary-container');
    expect(norm(extend.querySelector('[data-role-hint-text]')?.textContent)).toBe(
      'Die Funktion „Imkerinnen <b>&</b> Imker“ gibt es schon. Sie bekommt zusätzlich 2 Rechte – wirkt für 2 Personen:',
    );
    // The name is text, never HTML.
    expect(extend.querySelector('b')).toBeNull();
    expect([...extend.querySelectorAll('[data-role-hint-rights] li')].map((li) => leaves(li))).toEqual([
      'Stände pflegen',
      'Nachweise drucken',
    ]);

    const forbidden = section.querySelector('[data-role-hint="imkerei-drucken"]')!;
    expect(box('imkerei-drucken').disabled).toBe(true);
    expect(box('imkerei-drucken').checked).toBe(false);
    expect(forbidden.querySelector('[data-role-hint-reason="escalation"]')?.textContent).toBe(
      'Dafür fehlen dir Rechte: Du kannst nur Funktionen anlegen oder ändern, deren Rechte du alle selbst hast.',
    );
    // In the assistant a right without a name is a phrase; its ID is under "Details" only.
    expect(leaves(forbidden.querySelector('[data-role-hint-rights]'))).toBe('Ein weiteres Recht (unter „Details“)');
    // Every checkbox is described by its details.
    const described = box('imker').getAttribute('aria-describedby')!;
    expect(document.getElementById(described)?.textContent).toContain('wirkt für 2 Personen');
  });

  it('has no section when every suggestion is present or there is none', async () => {
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry([PRESENT]), entry([], { id: 'kasse', name: { en: 'Till' } })] })],
    });
    await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language: 'de' } });
    await flush();
    await click(main().querySelector('[data-add]'));
    await flush();
    expect(main().querySelectorAll('[data-catalog]')).toHaveLength(2);
    expect(openDialog()!.querySelector('[data-role-hints]')).toBeNull();
  });

  it('takes the chosen roles over once, after the install succeeded', async () => {
    const { mock, bodies } = await install([hint(), IMKER_EXTEND, DRUCKEN_FORBIDDEN], [() => new Response(null, { status: 204 })], async () => {
      expect(box('imker').checked).toBe(true);
    });
    expect(calls(mock).filter((c) => c === HINTS)).toHaveLength(1);
    expect(bodies).toEqual([
      {
        lang: 'de',
        apply: [{ role: 'imkerei-lesen', rights: ['imkerei.staende.lesen'] }, { role: 'imker', rights: ['imkerei.staende.lesen', 'imkerei.staende.schreiben', 'imkerei.nachweise.drucken'], from_name: 'Imkerinnen <b>&</b> Imker', from_rights: ['imkerei.staende.lesen'] }],
      },
    ]);
    // The finish in the assistant: which roles came, that nobody has them yet, and the steps.
    const finish = openDialog()!.querySelector('[data-finish]')!;
    expect(finish.querySelector('h3')?.textContent).toBe('Imkerei ist bereit.');
    expect(document.activeElement).toBe(finish.querySelector('h3'));
    expect(norm(finish.querySelector('[data-finish-roles="applied"]')?.textContent)).toBe(
      '1 Funktion ist angelegt – noch hat sie niemand. 1 Funktion hat mehr Rechte bekommen.',
    );
    const roles = finish.querySelector('[data-next-step="roles"]')!;
    expect(roles.querySelector('[data-next-accounts]')?.getAttribute('href')).toBe('/verwaltung/personen');
    expect([...roles.querySelectorAll('[data-next-role]')].map((a) => a.textContent)).toEqual([
      'Zur Funktion „Imkerei ansehen“',
      'Zur Funktion „Imkerinnen <b>&</b> Imker“',
    ]);
    expect(main().querySelector('[data-role-hints-outcome]')).toBeNull();
    await tick();
    expect(calls(mock).filter((c) => c === HINTS)).toHaveLength(1);
  });

  it('takes nothing over without a choice', async () => {
    const { mock } = await install([hint(), IMKER_EXTEND], [() => new Response(null, { status: 204 })], async () => {
      await click(box('imkerei-lesen'));
      await click(box('imker'));
    });
    expect(openDialog()!.querySelector('[data-finish]')).not.toBeNull();
    expect(calls(mock)).not.toContain(HINTS);
    expect(openDialog()!.querySelector('[data-finish-roles]')).toBeNull();
    expect(openDialog()!.querySelector('[data-next-step="roles"]')).toBeNull();
    expect(main().querySelector('[data-role-hints-outcome]')).toBeNull();
  });

  it('takes nothing over when the install failed', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [job({ state: 'failed', code: 'pull_failed', finished_at: '2026-11-17T09:01:00Z' })] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry([hint()])] })],
      [INSTALL]: [() => jsonResponse({ job: job() }, 202)],
    });
    await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language: 'de' } });
    await flush();
    await click(main().querySelector('[data-add]'));
    await flush();
    await toSummary();
    await click(button(openDialog()!, 'Hinzufügen')!);
    await flush();
    await tick();
    expect(main().querySelector('[data-outcome="failed"]')).not.toBeNull();
    expect(calls(mock)).not.toContain(HINTS);
  });

  it('keeps the module when the roles fail, with a link to the roles', async () => {
    await install([hint()], [() => jsonResponse({ error: 'forbidden' }, 403)]);
    const failed = openDialog()!.querySelector('[data-finish-roles="failed"]')!;
    expect(failed.textContent).toContain('Die vorgeschlagenen Funktionen wurden nicht übernommen. Das Modul ist trotzdem installiert');
    expect(failed.querySelector('a[href="/verwaltung/rollen"]')?.textContent).toBe('Zu den Funktionen');
  });

  it('shows the fresh suggestions when a role or the suggestion changed meanwhile', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const bodies: unknown[] = [];
    // Meanwhile the role exists and an update suggests one more right.
    const fresh = hint({
      state: 'extend',
      rights: ['imkerei.staende.lesen', 'imkerei.staende.schreiben'],
      role_name: 'Lesen',
      role_rights: ['imkerei.x'],
      missing: ['imkerei.staende.lesen', 'imkerei.staende.schreiben'],
      holders: 1,
    });
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] }), () => jsonResponse({ supervisor: 'ok', modules: [INSTALLED] })],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [done()] })],
      [CATALOG]: [
        () => jsonResponse({ modules: [entry([hint()])] }),
        () => jsonResponse({ modules: [entry([hint()])] }),
        () => jsonResponse({ modules: [entry([fresh], { installed: true, installed_version: '2026.11.7', previous: { version: '2026.11.7', image: 'codeberg.org/oerm/vereinos-imkerei', egress: false, ingress_path: '/', permissions: [] } })] }),
      ],
      [INSTALL]: [() => jsonResponse({ job: job() }, 202)],
      [HINTS]: [
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ error: 'changed' }, 409);
        },
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return new Response(null, { status: 204 });
        },
      ],
    });
    await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language: 'de' } });
    await flush();
    await click(main().querySelector('[data-add]'));
    await flush();
    await toSummary();
    await click(button(openDialog()!, 'Hinzufügen')!);
    await flush();
    await tick();
    await flush();
    const dialog = openDialog()!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Vorgeschlagene Funktionen für Imkerei');
    expect(dialog.querySelector('[data-role-hints-changed]')).not.toBeNull();
    // Now an extension, preselected as well, and highlighted.
    expect(box('imkerei-lesen').checked).toBe(true);
    expect(button(dialog, 'Funktionen übernehmen')?.getAttribute('aria-disabled')).not.toBe('true');
    await click(button(dialog, 'Funktionen übernehmen')!);
    await flush();
    expect(bodies).toEqual([
      { lang: 'de', apply: [{ role: 'imkerei-lesen', rights: ['imkerei.staende.lesen'] }] },
      {
        lang: 'de',
        apply: [
          {
            role: 'imkerei-lesen',
            rights: ['imkerei.staende.lesen', 'imkerei.staende.schreiben'],
            from_name: 'Lesen',
            from_rights: ['imkerei.x'],
          },
        ],
      },
    ]);
    // Back in the finish of the assistant.
    expect(openDialog()?.querySelector('[data-finish-roles="applied"]')).not.toBeNull();
    expect(calls(mock).filter((c) => c === HINTS)).toHaveLength(2);
  });

  it('continues without roles from the fresh suggestions', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] }), () => jsonResponse({ supervisor: 'ok', modules: [INSTALLED] })],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [done()] })],
      [CATALOG]: [() => jsonResponse({ modules: [entry([hint()])] })],
      [INSTALL]: [() => jsonResponse({ job: job() }, 202)],
      [HINTS]: [() => jsonResponse({ error: 'changed' }, 409)],
    });
    await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language: 'de' } });
    await flush();
    await click(main().querySelector('[data-add]'));
    await flush();
    await toSummary();
    await click(button(openDialog()!, 'Hinzufügen')!);
    await flush();
    await tick();
    await flush();
    await click(button(openDialog()!, 'Ohne Funktionen fortfahren')!);
    await flush();
    expect(openDialog()?.querySelector('[data-role-hints-changed]')).toBeFalsy();
    expect(openDialog()?.querySelector('[data-finish-roles]')).toBeNull();
    expect(calls(mock).filter((c) => c === HINTS)).toHaveLength(1);
  });
});

describe('suggested roles when updating a module', () => {
  it('offers them below the changes and takes them over after the update', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const bodies: unknown[] = [];
    const offer = entry([hint(), PRESENT], {
      installed: true,
      installed_version: '2026.11.6',
      update_available: true,
      previous: { version: '2026.11.6', image: 'codeberg.org/oerm/vereinos-imkerei', egress: false, ingress_path: '/', permissions: ['core.members.read'] },
    });
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [INSTALLED] })],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [done({ action: 'update' })] })],
      [CATALOG]: [() => jsonResponse({ modules: [offer] })],
      [UPDATE]: [() => jsonResponse({ job: job({ action: 'update' }) }, 202)],
      [HINTS]: [
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return new Response(null, { status: 204 });
        },
      ],
    });
    await renderApp({ path: PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    await click(main().querySelector('article[data-module="imkerei"] [data-update]'));
    await flush();
    const dialog = openDialog()!;
    const section = dialog.querySelector('[data-role-hints]')!;
    expect(section.querySelector('legend')?.textContent).toBe('Suggested roles');
    expect(dialog.querySelector('[data-changes]')!.compareDocumentPosition(section) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect([...section.querySelectorAll('[data-role-hint]')].map((r) => r.getAttribute('data-role-hint'))).toEqual(['imkerei-lesen']);
    await click(dialog.querySelector('[data-update-submit]'));
    await flush();
    expect(calls(mock)).not.toContain(HINTS);
    await tick();
    await flush();
    expect(bodies).toEqual([{ lang: 'en', apply: [{ role: 'imkerei-lesen', rights: ['imkerei.staende.lesen'] }] }]);
  });
});

describe('preselectedRoleHints', () => {
  it('preselects completing an existing ready-made role such as kassenwart, never what may not be taken over', () => {
    const kassenwart = hint({ role: 'kassenwart', state: 'extend', role_name: 'Kassenwart', role_rights: ['core.members.read'], holders: 2 });
    const [m] = toCatalog({ modules: [entry([hint(), kassenwart, DRUCKEN_FORBIDDEN, PRESENT])] });
    expect(preselectedRoleHints(m!.roleHints)).toEqual(['imkerei-lesen', 'kassenwart']);
  });
});

describe('roleHintChoices', () => {
  it('sends what the page saw of an extended role and leaves out what may not be taken over', () => {
    const [m] = toCatalog({ modules: [entry([hint(), IMKER_EXTEND, DRUCKEN_FORBIDDEN, PRESENT])] });
    expect(roleHintChoices(m!.roleHints, ['imkerei-lesen', 'imker', 'imkerei-drucken', 'schon-da'])).toEqual([
      { role: 'imkerei-lesen', rights: ['imkerei.staende.lesen'] },
      { role: 'imker', rights: ['imkerei.staende.lesen', 'imkerei.staende.schreiben', 'imkerei.nachweise.drucken'], from_name: 'Imkerinnen <b>&</b> Imker', from_rights: ['imkerei.staende.lesen'] },
    ]);
  });

  it('refuses a malformed suggestion and takes none from an older core', () => {
    expect(() => toCatalog({ modules: [entry([hint({ state: 'replace' })])] })).toThrow();
    expect(() => toCatalog({ modules: [entry([hint({ holders: -1 })])] })).toThrow();
    const older = entry([]) as Record<string, unknown>;
    delete older.role_hints;
    expect(toCatalog({ modules: [older] })[0]!.roleHints).toEqual([]);
  });
});
