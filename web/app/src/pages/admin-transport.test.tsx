import { act } from 'react';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import de from '@/locales/de.json';
import { ADMIN_PATH } from '@/lib/admin';
import { TRANSPORT_PATH } from '@/lib/transport';
import {
  calls,
  click,
  expectForbidden,
  flush,
  jsonResponse,
  renderApp,
  rightsOnly,
  settingsButton,
  SIGNED_IN,
  SIGNED_OUT,
  stubApi,
  warmUp,
  type Rendered,
} from '@/test/render';
import { PHONE, setDevice } from '@/test/media';
import { stubWebAuthn } from '@/test/webauthn';

const T = de.transport;
const PLAN = 'POST /api/v1/transport/plan';
const APPLY = 'POST /api/v1/transport/apply';
const JOBS = 'GET /api/v1/modules/jobs';
const PLAN_ID = 'a'.repeat(64);
const NEW_PLAN_ID = 'b'.repeat(64);
const JOB_ID = '0123456789abcdef0123456789abcdef';
const STAND = { format: 'vereinos-stand/1', core: { version: '2026.11.0', schema: 39 }, config: {}, modules: [], roles: [] };
const STAND_TEXT = JSON.stringify(STAND, null, 2);
/** The body of a plan of the stand file without departments. */
const PLANNED = { stand: STAND, with_departments: false };

const step = (kind: string, module = '', from = '', to = '') => ({ kind, module, from, to, role: '', name: '', add: [] as string[], remove: [] as string[] });
const update = (module: string, from = '2026.10.0', to = '2026.11.0') => step('module_update', module, from, to);
const plan = (over: Record<string, unknown> = {}) => ({
  plan_id: PLAN_ID,
  applicable: true,
  refusal: '',
  steps: [step('backup'), update('imkerei'), update('kasse', '2026.10.1'), step('verify')],
  blockers: [],
  notes: [],
  ...over,
});
const refused = (refusal: string, over: Record<string, unknown> = {}) => plan({ applicable: false, refusal, steps: [], ...over });
const NOTHING = refused('nothing_to_transport');

type Step = { module: string; from: string; to: string; state: string; code: string };
const jobStep = (module: string, state: string, code = '') => ({ module, from: '2026.10.0', to: '2026.11.0', state, code });
const job = (state: string, steps: Step[], code = '') => ({
  id: JOB_ID,
  action: 'transport',
  module: '',
  all: false,
  purge: false,
  state,
  code,
  started_at: '2026-11-11T09:00:00Z',
  finished_at: state === 'running' ? null : '2026-11-11T09:05:00Z',
  steps,
});
const START = { ...job('running', []), id: '1'.repeat(32), action: 'start', module: 'imkerei', steps: undefined };

type Answer = (init?: RequestInit) => Response;
/** Answers each request with the next answer; the last one stays. */
function sequence(...answers: Answer[]) {
  let i = 0;
  return (init?: RequestInit) => answers[Math.min(i++, answers.length - 1)]!(init);
}
const answer = (body: unknown, status = 200) => () => jsonResponse(body, status);

/** Bodies of the requests to route ("METHOD path"). */
function bodies(mock: ReturnType<typeof stubApi>, route: string): unknown[] {
  return mock.mock.calls
    .filter(([input, init]) => `${init?.method ?? 'GET'} ${String(input)}` === route)
    .map(([, init]) => JSON.parse(String(init?.body)));
}

function stub(routes: Record<string, Answer>, rights: unknown = rightsOnly('core.transport.apply', 'core.system.read', 'core.roles.read', 'core.groups.read')) {
  return stubApi({ rights, routes: { [JOBS]: answer({ jobs: [] }), ...routes } });
}

async function open(): Promise<Rendered> {
  const app = await renderApp({ path: TRANSPORT_PATH });
  await flush();
  return app;
}

function button(root: ParentNode, text: string): HTMLElement {
  const b = [...root.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in: ${(root as HTMLElement).textContent}`);
  return b as HTMLElement;
}
const hasButton = (root: ParentNode, text: string) => [...root.querySelectorAll('button, a')].some((e) => e.textContent?.trim() === text);
const heading = (app: Rendered) => app.container.querySelector('h1')?.textContent;
const intro = (app: Rendered) => app.container.querySelector('header h1 + p')?.textContent;
const counter = (app: Rendered) => app.container.querySelector('header [aria-live="polite"]')?.textContent;
const message = (app: Rendered) => app.container.querySelector('[data-transport-message]')?.textContent;
const fileError = (app: Rendered) => app.container.querySelector('[data-transport-file-error]')?.textContent ?? '';
const items = (app: Rendered, sel: string) => [...app.container.querySelectorAll(`${sel} > li`)].map((li) => li.textContent);
const openDialog = () => document.querySelector('dialog[open]') as HTMLDialogElement;

async function choose(app: Rendered, file: File) {
  const input = app.container.querySelector<HTMLInputElement>('main input[type="file"]')!;
  await act(async () => {
    Object.defineProperty(input, 'files', { value: [file], configurable: true });
    input.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await flush();
}
const standFile = (text = STAND_TEXT, name = 'test.json') => new File([text], name, { type: 'application/json' });

/** Opens the page and goes to the plan with the stand file. */
async function toPlan() {
  const app = await open();
  await choose(app, standFile());
  await click(button(app.container, T.next));
  await flush();
  return app;
}

/** Lets the job poll fire once. */
async function tick() {
  await act(async () => {
    vi.advanceTimersByTime(2000);
  });
  await flush();
  await flush();
}

beforeAll(() => warmUp(TRANSPORT_PATH));

afterEach(() => {
  vi.useRealTimers();
  window.sessionStorage.clear();
});

describe('the right core.transport.apply', () => {
  it('shows Forbidden without it and never asks the core', async () => {
    const mock = stub({}, rightsOnly('core.members.read'));
    const app = await open();
    expectForbidden(app.container);
    expect(calls(mock).filter((c) => c.includes('/transport') || c.includes('/modules/jobs'))).toEqual([]);
  });

  it.each([
    ['without it', rightsOnly('core.modules.manage'), false],
    ['with it', rightsOnly('core.transport.apply'), true],
  ])('the administration has the tile only %s', async (_, rights, shown) => {
    stubApi({ rights });
    const app = await renderApp({ path: ADMIN_PATH });
    await flush();
    await flush();
    const link = app.container.querySelector(`main a[href="${TRANSPORT_PATH}"]`);
    expect(link !== null).toBe(shown);
    if (shown) {
      expect(link?.textContent).toContain(de.nav.transport);
      expect(link?.textContent).toContain(de.admin.home.transport);
    }
  });
});

describe('step 1: the target stand', () => {
  it('explains the step and offers the own stand only with all three reading rights', async () => {
    stub({});
    let app = await open();
    expect(heading(app)).toBe(T.file.title);
    expect(counter(app)).toBe('Schritt 1 von 4');
    expect(document.activeElement?.tagName).toBe('H1');
    expect(app.container.querySelector<HTMLInputElement>('input[type="file"]')?.accept).toBe('.json,application/json');
    for (const label of [T.next, T.later, T.notNow, T.file.download]) expect(button(app.container, label)).toBeTruthy();
    expect(app.container.querySelector('a[href="/hilfe/transport#vorbereiten"]')).not.toBeNull();
    app.root.unmount();

    stub({}, rightsOnly('core.transport.apply', 'core.system.read'));
    app = await open();
    expect(hasButton(app.container, T.file.download)).toBe(false);
    app.root.unmount();

    // The stand shows the club structure: without core.groups.read no download.
    stub({}, rightsOnly('core.transport.apply', 'core.system.read', 'core.roles.read'));
    app = await open();
    expect(hasButton(app.container, T.file.download)).toBe(false);
  });

  it.each([
    ['larger than 1 MiB', standFile('x'.repeat((1 << 20) + 1)), T.file.too_large],
    ['no JSON', standFile('format = vereinos-stand/1'), T.file.invalid_stand],
    ['a JSON list', standFile('[]'), T.file.invalid_stand],
  ])('refuses a file %s at the field without asking the core', async (_, file, text) => {
    const mock = stub({ [PLAN]: answer(plan()) });
    const app = await open();
    await choose(app, file);
    expect(fileError(app)).toBe(text);
    expect(app.container.querySelector('input[type="file"]')?.getAttribute('aria-invalid')).toBe('true');
    await click(button(app.container, T.next));
    await flush();
    expect(heading(app)).toBe(T.file.title);
    expect(calls(mock)).not.toContain(PLAN);
  });

  it('needs a file', async () => {
    const mock = stub({ [PLAN]: answer(plan()) });
    const app = await open();
    await click(button(app.container, T.next));
    expect(fileError(app)).toBe(T.file.required);
    expect(calls(mock)).not.toContain(PLAN);
  });

  it.each([
    ['invalid_stand', 400, T.file.invalid_stand],
    ['too_large', 413, T.file.too_large],
  ])('shows %s of the core at the field', async (code, status, text) => {
    stub({ [PLAN]: answer({ error: code }, status) });
    const app = await toPlan();
    expect(heading(app)).toBe(T.file.title);
    expect(fileError(app)).toBe(text);
  });

  it('says when the supervisor does not answer', async () => {
    stub({ [PLAN]: answer({ error: 'supervisor_unavailable' }, 503) });
    const app = await toPlan();
    expect(heading(app)).toBe(T.file.title);
    expect(message(app)).toBe(T.error.supervisor_unavailable);
  });
});

describe('step 2: the plan', () => {
  it('lists the module updates with the backup before them', async () => {
    const mock = stub({ [PLAN]: answer(plan({ notes: [{ code: 'config', path: 'config.log_level' }] })) });
    const app = await toPlan();
    expect(bodies(mock, PLAN)).toEqual([PLANNED]);
    expect(heading(app)).toBe(T.plan.title);
    expect(counter(app)).toBe('Schritt 2 von 4');
    expect(document.activeElement?.tagName).toBe('H1');
    expect(items(app, '[data-transport-updates]')).toEqual(['imkerei: 2026.10.0 → 2026.11.0', 'kasse: 2026.10.1 → 2026.11.0']);
    const list = app.container.querySelector('ol[data-transport-updates]')!;
    expect(document.getElementById(list.getAttribute('aria-labelledby')!)?.textContent).toBe('2 Modul-Updates');
    expect(app.text()).toContain(T.plan.backup);
    expect(items(app, '[data-transport-notes]')).toEqual([`config.log_level: ${T.note.config}`]);
    expect(app.container.querySelector('[data-transport-refusal]')).toBeNull();
    expect(button(app.container, T.next)).toBeTruthy();
    await click(button(app.container, T.back));
    expect(heading(app)).toBe(T.file.title);
  });

  const blocker = (code: string, module = '', side = '', from = '', to = '') => ({ code, module, side, from, to });
  it.each([
    ['blocked', refused('blocked', { blockers: [blocker('downgrade', 'imkerei', '', '2026.11.0', '2026.10.0')] }), T.refusal.blocked],
    ['core_update_required', refused('core_update_required'), T.refusal.core_update_required],
    ['install_by_hand', refused('install_by_hand'), T.refusal.install_by_hand],
    ['config_by_hand', refused('config_by_hand'), T.refusal.config_by_hand],
    ['too_many_updates', plan({ steps: Array.from({ length: 33 }, (_, i) => update(`m${i}`)) }), T.refusal.too_many_updates.replace('{{max}}', '32')],
    ['an unknown refusal', refused('something_new'), T.refusal.unknown],
  ])('refuses %s with its own text and no way on', async (_, body, text) => {
    stub({ [PLAN]: answer(body) });
    const app = await toPlan();
    expect(app.container.querySelector('[data-transport-refusal]')?.textContent).toContain(text);
    expect(hasButton(app.container, T.next)).toBe(false);
    expect(hasButton(app.container, T.back)).toBe(true);
  });

  it('asks to confirm the reach with its own text and the help', async () => {
    stub({ [PLAN]: answer(refused('confirmation_required')) });
    const app = await toPlan();
    const refusal = app.container.querySelector('[data-transport-refusal="confirmation_required"]')!;
    expect(refusal.textContent).toContain(T.refusal.confirmation_required);
    expect(refusal.textContent).not.toContain(T.refusal.unknown);
    expect(refusal.querySelector('a')?.getAttribute('href')).toBe('/hilfe/transport-struktur#reichweite');
    expect(hasButton(app.container, T.next)).toBe(false);
  });

  it('shows the configuration by hand with its commands and no way on', async () => {
    const configSet = (key: string, from: string, to: string) => ({ ...step('config_set', '', from, to), key });
    stub({
      [PLAN]: answer(
        refused('config_by_hand', {
          steps: [step('backup'), configSet('inbox_quota_mb', '2048', '4096'), configSet('member_retention_years', '3', '2'), update('imkerei'), step('verify')],
          notes: [
            { code: 'config', path: 'config.log_level' },
            { code: 'retention_shorter', path: 'config.member_retention_years' },
          ],
        }),
      ),
    });
    const writeText = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    const app = await toPlan();
    const refusal = app.container.querySelector('[data-transport-refusal="config_by_hand"]')!;
    expect(refusal.textContent).toContain(T.refusal.config_by_hand);
    expect(refusal.querySelector('a')?.getAttribute('href')).toBe('/hilfe/transport#konfiguration');
    expect(hasButton(app.container, T.next)).toBe(false);
    expect(hasButton(app.container, T.release.start)).toBe(false);

    const list = app.container.querySelector('ul[data-transport-config]')!;
    expect(document.getElementById(list.getAttribute('aria-labelledby')!)?.textContent).toBe(T.config.title);
    const [quota, retention] = [...list.querySelectorAll(':scope > li')];
    expect(quota!.textContent).toContain(`${T.config.keys.inbox_quota_mb} (inbox_quota_mb): 2048 → 4096`);
    expect(quota!.querySelector('pre')?.textContent).toBe('sudo vos-core config set inbox_quota_mb 4096 &&\nsudo systemctl restart vos-core');
    expect(quota!.querySelector('[data-transport-shorter]')).toBeNull();
    expect(retention!.querySelector('pre')?.textContent).toBe(
      'sudo -u vereinos vos-core backup create &&\nsudo vos-core config set member_retention_years 2 &&\nsudo systemctl restart vos-core',
    );
    const warning = retention!.querySelector('[data-transport-shorter]')!;
    expect(warning.textContent).toBe(T.config.shorter.replace('{{command}}', 'sudo -u vereinos vos-core backup create'));
    expect(warning.className).toContain('bg-error-container');
    // The warning stands at the step, not once more among the notes.
    expect(items(app, '[data-transport-notes]')).toEqual([`config.log_level: ${T.note.config}`]);

    const copy = retention!.querySelector('button')!;
    expect(copy.getAttribute('aria-label')).toBe(T.config.copyLabel.replace('{{key}}', 'member_retention_years'));
    expect(copy.getAttribute('aria-describedby')).toBe(warning.id);
    await click(copy);
    await flush();
    // The copied text starts with the core backup, as the plan's backup step does not run.
    expect(writeText).toHaveBeenCalledWith(
      'sudo -u vereinos vos-core backup create &&\nsudo vos-core config set member_retention_years 2 &&\nsudo systemctl restart vos-core',
    );
    expect(app.container.querySelector('[data-transport-config] + [role="status"]')?.textContent).toBe(
      T.config.copied.replace('{{key}}', 'member_retention_years'),
    );
  });

  it('keeps the warning of a shorter retention in a blocked plan', async () => {
    stub({
      [PLAN]: answer(
        refused('blocked', {
          blockers: [{ code: 'invalid_config_value', module: '', side: 'target', from: '', to: '', key: 'inbox_quota_mb' }],
          notes: [{ code: 'retention_shorter', path: 'config.member_retention_years' }],
        }),
      ),
    });
    const app = await toPlan();
    expect(app.container.querySelector('[data-transport-config]')).toBeNull();
    expect(items(app, '[data-transport-blockers]')).toEqual([T.blocker.invalid_config_value.replace('{{key}}', 'inbox_quota_mb').replace('{{where}}', T.blocker.inFile)]);
    expect(items(app, '[data-transport-notes]')).toEqual([
      `config.member_retention_years: ${T.note.retention_shorter.replace('{{command}}', 'sudo -u vereinos vos-core backup create')}`,
    ]);
  });

  it('warns that zero years erase all members who have left', async () => {
    const configSet = (key: string, from: string, to: string) => ({ ...step('config_set', '', from, to), key });
    stub({
      [PLAN]: answer(
        refused('config_by_hand', {
          steps: [step('backup'), configSet('member_retention_years', '3', '0'), step('verify')],
          notes: [{ code: 'retention_shorter', path: 'config.member_retention_years' }],
        }),
      ),
    });
    const app = await toPlan();
    const retention = app.container.querySelector('[data-transport-config] > li')!;
    expect(retention.querySelector('[data-transport-shorter]')?.textContent).toBe(
      T.config.shorterZero.replace('{{command}}', 'sudo -u vereinos vos-core backup create'),
    );
    expect(retention.querySelector('pre')?.textContent).toBe(
      'sudo -u vereinos vos-core backup create &&\nsudo vos-core config set member_retention_years 0 &&\nsudo systemctl restart vos-core',
    );
  });

  it('links to the modules for a new module', async () => {
    stub({ [PLAN]: answer(refused('install_by_hand')) });
    const app = await toPlan();
    expect(button(app.container, T.refusal.toModules).getAttribute('href')).toBe('/verwaltung/module');
    expect(app.container.querySelector('[data-transport-updates]')).toBeNull();
  });

  it('has nothing to transport when production has the versions', async () => {
    stub({ [PLAN]: answer(NOTHING) });
    const app = await toPlan();
    expect(app.container.querySelector('[data-transport-nothing]')?.textContent).toBe(T.plan.nothing);
    expect(app.container.querySelector('[data-transport-nothing]')?.getAttribute('role')).toBe('status');
    expect(app.container.querySelector('[data-transport-refusal]')).toBeNull();
    expect(hasButton(app.container, T.next)).toBe(false);
  });

  it.each([
    [blocker('downgrade', 'imkerei', '', '2026.11.0', '2026.10.0'), 'imkerei: Die Datei hat eine ältere Version (2026.10.0) als diese Installation (2026.11.0). Zurückstufen kann der Transport nicht.'],
    [blocker('downgrade', '', '', '2026.11.0', '2026.10.0'), 'Kern: Die Datei hat eine ältere Version (2026.10.0) als diese Installation (2026.11.0). Zurückstufen kann der Transport nicht.'],
    [blocker('digest_differs', 'imkerei', '', '2026.11.0', '2026.11.0'), 'imkerei: gleiche Version 2026.11.0, aber ein anderes Image. Beide Installationen müssen dasselbe Paket haben.'],
    [blocker('schema_differs', '', '', '2026.11.0', '2026.11.0'), 'Kern: gleiche Version, aber eine andere Struktur der Datenbank.'],
    [blocker('not_a_release', '', 'current'), 'Kern: Die Version auf dieser Installation ist keine veröffentlichte, etwa ein Entwicklungsstand.'],
    [blocker('modules_unknown', '', 'target'), 'Die Module sind in der Datei nicht bekannt: Der Kern läuft dort ohne Supervisor.'],
    [blocker('invalid_id'), 'Eine Kennung in einem der beiden Stände ist ungültig.'],
    [blocker('something_new'), T.blocker.unknown],
  ])('explains the blocker %o', async (b, text) => {
    stub({ [PLAN]: answer(refused('blocked', { blockers: [b] })) });
    const app = await toPlan();
    expect(app.container.querySelector('[data-transport-blockers] li')?.textContent).toBe(text);
  });
});

describe('on a phone', () => {
  it('plans and shows the release, but has no button to start it', async () => {
    setDevice(PHONE);
    const mock = stub({ [PLAN]: answer(plan()) });
    const app = await toPlan();
    expect(app.container.querySelectorAll('main [data-desktop-only="transport"]')).toHaveLength(1);
    expect(heading(app)).toBe(T.plan.title);
    await click(button(app.container, T.next));
    expect(heading(app)).toBe(T.release.title);
    expect(items(app, '[data-transport-updates]')).toEqual(['imkerei: 2026.10.0 → 2026.11.0', 'kasse: 2026.10.1 → 2026.11.0']);
    expect(hasButton(app.container, T.release.start)).toBe(false);
    // Enter in the form does not start it either.
    await act(async () => {
      app.container.querySelector<HTMLFormElement>('[data-transport-wizard]')!.requestSubmit();
    });
    await flush();
    expect(calls(mock)).not.toContain(APPLY);
    expect(heading(app)).toBe(T.release.title);
  });
});

describe('step 3: the release', () => {
  it('confirms with a passkey and repeats apply once with the same plan', async () => {
    stubWebAuthn();
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    let confirmed = false;
    const mock = stub({
      [PLAN]: answer(plan()),
      [APPLY]: () => (confirmed ? jsonResponse({ job: job('running', [jobStep('imkerei', 'pending'), jobStep('kasse', 'pending')]) }, 202) : jsonResponse({ error: 'reauth_required' }, 403)),
      'POST /api/v1/auth/reauth/begin': answer({ ceremony: 'r1', options: { challenge: 'r' } }),
      'POST /api/v1/auth/reauth/finish': () => {
        confirmed = true;
        return jsonResponse({});
      },
    });
    const app = await toPlan();
    await click(button(app.container, T.next));
    expect(heading(app)).toBe(T.release.title);
    expect(counter(app)).toBe('Schritt 3 von 4');
    expect(items(app, '[data-transport-updates]')).toEqual(['imkerei: 2026.10.0 → 2026.11.0', 'kasse: 2026.10.1 → 2026.11.0']);
    expect(app.text()).toContain('Freigeben: 2 Modul-Updates');
    expect(app.text()).toContain(T.release.runsOn);

    await click(button(app.container, T.release.start));
    await flush();
    expect(openDialog()).toBeTruthy();
    expect(openDialog().querySelector('[data-reauth-detail]')?.textContent).toBe('Dieser Transport: 2 Modul-Updates.');
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(bodies(mock, APPLY)).toEqual([
      { stand: STAND, plan_id: PLAN_ID, with_departments: false },
      { stand: STAND, plan_id: PLAN_ID, with_departments: false },
    ]);
    expect(heading(app)).toBe(T.progress.title);
    expect(counter(app)).toBe('Schritt 4 von 4');
  });

  it('stays when the confirmation is cancelled', async () => {
    stubWebAuthn();
    const mock = stub({ [PLAN]: answer(plan()), [APPLY]: answer({ error: 'reauth_required' }, 403) });
    const app = await toPlan();
    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    await click(button(openDialog(), 'Abbrechen'));
    await flush();
    expect(heading(app)).toBe(T.release.title);
    expect(message(app)).toBe('');
    expect(bodies(mock, APPLY)).toHaveLength(1);
  });

  it('goes back to the plan with the new plan when production changed', async () => {
    const mock = stub({
      [PLAN]: sequence(answer(plan()), answer(plan({ plan_id: NEW_PLAN_ID, steps: [step('backup'), update('kasse', '2026.10.1'), step('verify')] }))),
      [APPLY]: sequence(answer({ error: 'plan_changed' }, 409), answer({ job: job('running', []) }, 202)),
    });
    const app = await toPlan();
    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    expect(heading(app)).toBe(T.plan.title);
    expect(message(app)).toBe(T.release.planChanged);
    expect(items(app, '[data-transport-updates]')).toEqual(['kasse: 2026.10.1 → 2026.11.0']);
    expect(bodies(mock, PLAN)).toHaveLength(2);

    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    expect(bodies(mock, APPLY)[1]).toEqual({ stand: STAND, plan_id: NEW_PLAN_ID, with_departments: false });
  });

  it.each([
    ['busy', 409, T.error.busy],
    ['supervisor_off', 503, T.error.supervisor_off],
    ['supervisor_unavailable', 503, T.error.supervisor_unavailable],
    ['too_many_updates', 409, T.refusal.too_many_updates.replace('{{max}}', '32')],
    ['internal', 500, T.error.generic],
  ])('shows %s in the step', async (code, status, text) => {
    stub({ [PLAN]: answer(plan()), [APPLY]: answer({ error: code }, status) });
    const app = await toPlan();
    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    expect(heading(app)).toBe(T.release.title);
    expect(message(app)).toBe(text);
  });
});

describe('step 4: the progress', () => {
  const state = (app: Rendered, module: string) => app.container.querySelector(`[data-transport-steps] li[data-module="${module}"]`)?.getAttribute('data-state');
  const announced = (app: Rendered) => app.container.querySelector('[data-transport-announce]')?.textContent;

  async function started(jobs: Answer, planAnswers: Answer = sequence(answer(plan()), answer(NOTHING))) {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const mock = stub({ [PLAN]: planAnswers, [APPLY]: answer({ job: job('running', [jobStep('imkerei', 'pending'), jobStep('kasse', 'pending')]) }, 202), [JOBS]: jobs });
    const app = await toPlan();
    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    return { app, mock };
  }

  it('follows every module and verifies the transport', async () => {
    const { app, mock } = await started(
      sequence(
        answer({ jobs: [] }),
        answer({ jobs: [job('running', [jobStep('imkerei', 'running'), jobStep('kasse', 'pending')]), START] }),
        answer({ jobs: [job('running', [jobStep('imkerei', 'succeeded'), jobStep('kasse', 'running')])] }),
        answer({ jobs: [job('succeeded', [jobStep('imkerei', 'succeeded'), jobStep('kasse', 'succeeded')])] }),
      ),
    );
    expect(heading(app)).toBe(T.progress.title);
    expect(intro(app)).toBe(T.progress.intro);
    expect(app.container.querySelector('[data-transport-result]')?.textContent).toBe(T.progress.running);
    expect(state(app, 'imkerei')).toBe('pending');
    expect(app.text()).toContain(T.progress.keepsRunning);
    expect(button(app.container, T.toAdmin).getAttribute('href')).toBe(ADMIN_PATH);
    expect(hasButton(app.container, T.later)).toBe(false);
    expect(hasButton(app.container, T.notNow)).toBe(false);
    const list = app.container.querySelector('ol[data-transport-steps]')!;
    expect(document.getElementById(list.getAttribute('aria-labelledby')!)?.textContent).toBe(T.progress.listTitle);
    expect(list.closest('[aria-live]')).toBeNull();

    await tick();
    expect(state(app, 'imkerei')).toBe('running');
    expect(announced(app)).toBe('imkerei: wird aktualisiert ….');
    await tick();
    expect(state(app, 'imkerei')).toBe('succeeded');
    expect(state(app, 'kasse')).toBe('running');
    expect(announced(app)).toBe('imkerei: aktualisiert. kasse: wird aktualisiert ….');
    await tick();
    await flush();
    expect(app.container.querySelector('[data-transport-verified]')?.textContent).toBe(T.progress.verified);
    expect(announced(app)).toBe(T.progress.verified);
    expect(bodies(mock, PLAN)).toEqual([PLANNED, PLANNED]);
    // Ended: no more polls.
    const polls = calls(mock).filter((c) => c === JOBS).length;
    await tick();
    expect(calls(mock).filter((c) => c === JOBS)).toHaveLength(polls);
  });

  it('is not verified while the new plan has steps', async () => {
    const { app } = await started(
      sequence(answer({ jobs: [] }), answer({ jobs: [job('succeeded', [jobStep('imkerei', 'succeeded'), jobStep('kasse', 'succeeded')])] })),
      sequence(answer(plan()), answer(plan({ steps: [step('backup'), update('kasse', '2026.10.1'), step('verify')] }))),
    );
    await tick();
    await flush();
    expect(app.container.querySelector('[data-transport-not-verified]')?.textContent).toBe(T.progress.notVerified);
    expect(items(app, '[data-transport-updates]')).toEqual(['kasse: 2026.10.1 → 2026.11.0']);
  });

  it('shows the code of a failed module and help for a module waiting for its restore', async () => {
    const { app } = await started(
      sequence(
        answer({ jobs: [] }),
        answer({ jobs: [job('failed', [jobStep('imkerei', 'failed', 'restore_pending'), jobStep('kasse', 'skipped')], 'restore_pending')] }),
      ),
    );
    await tick();
    const result = app.container.querySelector('[data-transport-result]')!;
    expect(result.getAttribute('data-transport-result')).toBe('failed');
    expect(result.textContent).toContain(T.progress.failed);
    expect(result.querySelector('a')?.getAttribute('href')).toBe('/hilfe/transport#fehler');
    const failed = app.container.querySelector('[data-transport-steps] li[data-module="imkerei"]')!;
    expect(failed.textContent).toContain(`${T.progress.state.failed}${T.codes.restore_pending}`);
    expect(failed.querySelector('a')?.getAttribute('href')).toBe('/hilfe/module#starten-anhalten');
    expect(state(app, 'kasse')).toBe('skipped');
    expect(announced(app)).toBe(T.progress.failed);
  });

  it.each([
    ['catalog_differs', T.codes.catalog_differs],
    ['start_timeout', de.modules.jobCodes.start_timeout],
    ['something_new', de.modules.jobCodes.failed],
  ])('explains the code %s', async (code, text) => {
    const { app } = await started(sequence(answer({ jobs: [] }), answer({ jobs: [job('failed', [jobStep('imkerei', 'failed', code), jobStep('kasse', 'skipped')], code)] })));
    await tick();
    const failed = app.container.querySelector('[data-transport-steps] li[data-module="imkerei"]')!;
    expect(failed.textContent).toContain(text);
    expect(failed.querySelector('a')).toBeNull();
  });

  const RUNNING = answer({ jobs: [job('running', [jobStep('imkerei', 'running'), jobStep('kasse', 'pending')])] });
  const jobCalls = (mock: ReturnType<typeof stubApi>) => mock.mock.calls.filter(([input, init]) => `${init?.method ?? 'GET'} ${String(input)}` === JOBS);

  it('stops polling when the page is left during a running transport', async () => {
    const { app, mock } = await started(sequence(answer({ jobs: [] }), RUNNING));
    await tick();
    expect(state(app, 'imkerei')).toBe('running');
    const polls = jobCalls(mock).length;
    app.root.unmount();
    await act(async () => {
      vi.advanceTimersByTime(10_000);
    });
    expect(jobCalls(mock)).toHaveLength(polls);
  });

  it('cancels a poll still waiting when the page is left', async () => {
    const hanging = () => new Promise<Response>(() => {}) as unknown as Response;
    const { app, mock } = await started(sequence(answer({ jobs: [] }), RUNNING, hanging));
    await tick();
    await tick();
    const signal = jobCalls(mock).at(-1)?.[1]?.signal;
    expect(signal?.aborted).toBe(false);
    app.root.unmount();
    expect(signal?.aborted).toBe(true);
  });

  it('says when the supervisor no longer knows the job', async () => {
    const { app } = await started(sequence(answer({ jobs: [] }), answer({ jobs: [START] })));
    await tick();
    expect(app.container.querySelector('[data-transport-result]')?.textContent).toBe(T.progress.gone);
  });

  it('opens at the progress while a transport runs, without a check at the end', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const mock = stub({
      [JOBS]: sequence(
        answer({ jobs: [job('running', [jobStep('imkerei', 'running')]), START] }),
        answer({ jobs: [job('succeeded', [jobStep('imkerei', 'succeeded')])] }),
      ),
    });
    const app = await open();
    expect(heading(app)).toBe(T.progress.title);
    expect(state(app, 'imkerei')).toBe('running');
    await tick();
    expect(app.container.querySelector('[data-transport-result]')?.textContent).toBe(T.progress.doneNoFile);
    expect(calls(mock)).not.toContain(PLAN);
  });

  it('starts at the file when the supervisor is not reachable', async () => {
    stub({ [JOBS]: answer({ error: 'supervisor_off' }, 503) });
    const app = await open();
    expect(heading(app)).toBe(T.file.title);
    expect(message(app)).toBe('');
  });
});

describe('Later and Not now', () => {
  it('keeps the file for this tab and goes on with a new plan', async () => {
    const mock = stub({ [PLAN]: answer(plan()) });
    let app = await toPlan();
    await click(button(app.container, T.later));
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe(de.admin.home.title);
    expect(JSON.parse(window.sessionStorage.getItem('vos-transport')!)).toEqual({ name: 'test.json', text: STAND_TEXT, step: 1, withDepartments: false });
    app.root.unmount();

    app = await open();
    expect(heading(app)).toBe(T.file.title);
    expect(app.container.querySelector('[data-transport-resume]')?.textContent).toContain('Du hast vorhin die Datei test.json gewählt.');
    expect(app.container.querySelector('[data-transport-resume]')?.textContent).toContain(T.file.resumeReplace);
    await click(button(app.container, T.file.resume));
    await flush();
    expect(heading(app)).toBe(T.plan.title);
    expect(bodies(mock, PLAN)).toEqual([PLANNED, PLANNED]);
    expect(items(app, '[data-transport-updates]')).toHaveLength(2);
  });

  it('forgets the file with Not now', async () => {
    window.sessionStorage.setItem('vos-transport', JSON.stringify({ name: 'test.json', text: STAND_TEXT, step: 1 }));
    stub({ [PLAN]: answer(plan()) });
    const app = await toPlan();
    await click(button(app.container, T.notNow));
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe(de.admin.home.title);
    expect(window.sessionStorage.length).toBe(0);
  });

  it('forgets the file when signing out', async () => {
    window.sessionStorage.setItem('vos-transport', JSON.stringify({ name: 'test.json', text: STAND_TEXT, step: 1 }));
    stub({ 'POST /api/v1/auth/logout': answer({}) });
    const app = await open();
    expect(app.container.querySelector('[data-transport-resume]')).not.toBeNull();
    await click(settingsButton(app.container));
    await click(button(app.container, 'Abmelden'));
    await flush();
    expect(window.sessionStorage.getItem('vos-transport')).toBeNull();
  });

  it('forgets the file of an earlier session on a new sign-in', async () => {
    stubWebAuthn();
    window.sessionStorage.setItem('vos-transport', JSON.stringify({ name: 'test.json', text: STAND_TEXT, step: 1 }));
    let status: unknown = SIGNED_OUT;
    stub({
      'GET /api/v1/auth/status': () => jsonResponse(status),
      'POST /api/v1/auth/login/begin': answer({ ceremony: 'c1', options: { challenge: 'x' } }),
      'POST /api/v1/auth/login/finish': () => {
        status = SIGNED_IN;
        return jsonResponse({ account: { id: 'acc-2', display_name: 'Erika' } });
      },
    });
    const app = await open();
    expect(window.sessionStorage.getItem('vos-transport')).not.toBeNull();
    await click(button(app.container, 'Mit Passkey anmelden'));
    await flush();
    await flush();
    expect(window.sessionStorage.getItem('vos-transport')).toBeNull();
  });

  it('forgets the file when the transport starts', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    window.sessionStorage.setItem('vos-transport', JSON.stringify({ name: 'test.json', text: STAND_TEXT, step: 1 }));
    stub({ [PLAN]: answer(plan()), [APPLY]: answer({ job: job('running', []) }, 202) });
    const app = await open();
    await click(button(app.container, T.file.resume));
    await flush();
    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    expect(heading(app)).toBe(T.progress.title);
    expect(window.sessionStorage.length).toBe(0);
  });
});

describe('role steps', () => {
  const roleCreate = { ...step('role_create'), role: 'kasse', name: 'Kasse‮', add: ['core.members.read'] };
  const roleUpdate = { ...step('role_update'), role: 'imker', name: 'Imkerei', add: ['imkerei.nachweise.drucken'], remove: ['imkerei.staende.schreiben'], holders: 3 };
  const rolesPlan = (over: Record<string, unknown> = {}) =>
    plan({
      steps: [roleCreate, roleUpdate, step('verify')],
      notes: [
        { code: 'role_only_current', path: 'roles.jugend' },
        { code: 'role_builtin', path: 'roles.admin.rights' },
      ],
      ...over,
    });
  const roleItems = (app: Rendered) => [...app.container.querySelectorAll('[data-transport-roles] > li')];

  it('lists new and changed roles, the rights that go apart and how many accounts hold the role', async () => {
    stub({ [PLAN]: answer(rolesPlan()) });
    const app = await toPlan();
    const section = app.container.querySelector('[data-transport-roles]')!;
    expect(document.getElementById(section.getAttribute('aria-labelledby')!)?.textContent).toBe('2 Funktionen');
    const [create, change] = roleItems(app);
    // The name from the file with its hidden character escaped.
    expect(create!.textContent).toContain('Neue Funktion „Kasse\\u202e“ (kasse)');
    expect(create!.textContent).not.toContain('‮');
    expect(create!.querySelector('[data-role-remove]')).toBeNull();
    expect(change!.textContent).toContain('Funktion imker heißt künftig „Imkerei“');
    expect([...change!.querySelectorAll('[data-role-add] > li')].map((li) => li.textContent)).toEqual(['imkerei.nachweise.drucken']);
    const lost = change!.querySelector('[data-role-remove]')!;
    expect(lost.className).toContain('bg-error-container');
    expect(document.getElementById(lost.querySelector('ul')!.getAttribute('aria-labelledby')!)?.textContent).toBe(T.roles.removeTitle);
    expect(lost.textContent).toContain('imkerei.staende.schreiben');
    expect(lost.textContent).toContain('Personen mit dieser Funktion verlieren diese Rechte, wenn keine andere Funktion sie gibt (3 Personen)');
    const notes = app.container.querySelector('[data-transport-notes]')!.textContent;
    expect(notes).toContain(T.note.role_only_current);
    expect(notes).toContain(T.note.role_builtin);
    expect(hasButton(app.container, T.next)).toBe(true);
  });

  it('links to the modules for a right production does not know', async () => {
    stub({ [PLAN]: answer(refused('unknown_right', { steps: [roleCreate, step('verify')] })) });
    const app = await toPlan();
    const box = app.container.querySelector('[data-transport-refusal="unknown_right"]')!;
    expect(box.textContent).toContain(T.refusal.unknown_right);
    expect(box.querySelector('a')?.textContent).toBe(T.refusal.toModules);
    expect(hasButton(app.container, T.next)).toBe(false);
  });

  it('applies a plan of roles only without a job and verifies it', async () => {
    const mock = stub({ [PLAN]: sequence(answer(rolesPlan()), answer(NOTHING)), [APPLY]: answer({ roles_applied: true, verified: true }) });
    const app = await toPlan();
    await click(button(app.container, T.next));
    expect(app.text()).toContain(T.release.rolesAtOnce);
    expect(roleItems(app)).toHaveLength(2);
    await click(button(app.container, T.release.start));
    await flush();
    await flush();
    expect(heading(app)).toBe(T.progress.title);
    expect(intro(app)).toBe(T.progress.introRolesOnly);
    expect(app.container.querySelector('[data-roles-applied]')?.textContent).toBe(T.progress.rolesApplied);
    expect(app.container.querySelector('[data-transport-verified]')?.textContent).toBe(T.progress.verified);
    expect(calls(mock).filter((c) => c === JOBS)).toHaveLength(1);
  });

  it('names the role step in the intro of the progress for a mixed plan', async () => {
    const mixed = rolesPlan({ steps: [step('backup'), update('imkerei'), roleCreate, step('verify')] });
    stub({
      [PLAN]: answer(mixed),
      [APPLY]: answer({ job: job('running', [jobStep('imkerei', 'pending')]), roles_applied: true }, 202),
      [JOBS]: sequence(answer({ jobs: [] }), answer({ jobs: [job('running', [jobStep('imkerei', 'running')])] })),
    });
    const app = await toPlan();
    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    expect(heading(app)).toBe(T.progress.title);
    expect(intro(app)).toBe(T.progress.introRoles);
    expect(app.container.querySelector('[data-roles-applied]')?.textContent).toBe(T.progress.rolesApplied);
  });

  it('shows the new plan when the roles were applied but the job did not start', async () => {
    const mixed = rolesPlan({ steps: [step('backup'), update('imkerei'), roleCreate, step('verify')] });
    const modulesOnly = plan({ plan_id: NEW_PLAN_ID, steps: [step('backup'), update('imkerei'), step('verify')] });
    stub({ [PLAN]: sequence(answer(mixed), answer(modulesOnly)), [APPLY]: answer({ error: 'busy', roles_applied: true }, 409) });
    const app = await toPlan();
    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    expect(heading(app)).toBe(T.plan.title);
    expect(message(app)).toBe(`${T.release.rolesAppliedJobFailed} ${T.error.busy}`);
    expect(roleItems(app)).toHaveLength(0);
  });

  it('explains when the person may not change these rights', async () => {
    stub({ [PLAN]: answer(rolesPlan()), [APPLY]: answer({ error: 'roles_forbidden' }, 403) });
    const app = await toPlan();
    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    expect(heading(app)).toBe(T.release.title);
    expect(message(app)).toBe(T.error.roles_forbidden);
  });

  it('explains confirmation_required without a reach on applying', async () => {
    stub({ [PLAN]: answer(rolesPlan()), [APPLY]: answer({ error: 'confirmation_required' }, 409) });
    const app = await toPlan();
    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    expect(message(app)).toBe(T.error.confirmation_required);
    expect(app.container.textContent).not.toContain('confirmation_required');
  });

  it('explains a role that would lack a prerequisite, never the code', async () => {
    stub({ [PLAN]: answer(rolesPlan()), [APPLY]: answer({ error: 'missing_requirement' }, 409) });
    const app = await toPlan();
    await click(button(app.container, T.next));
    await click(button(app.container, T.release.start));
    await flush();
    expect(message(app)).toBe(T.error.missing_requirement);
    expect(app.container.textContent).not.toContain('missing_requirement');
  });
});

describe('club structure', () => {
  const S = T.structure;
  const ROLE_STAND = { ...STAND, roles: [{ id: 'r', name: 'R', builtin: false, rights: ['core.members.read', 'core.roles.write'] }] };
  const ROLE_TEXT = JSON.stringify(ROLE_STAND);
  const structStep = (kind: string, more: Record<string, unknown>) => ({ ...step(kind), ...more });
  const structurePlan = (over: Record<string, unknown> = {}) =>
    plan({
      steps: [
        structStep('group_update', { group: 'g', name: 'Gruppe‮', reach: 0, confirm: 'group:g' }),
        structStep('role_group_bind', { role: 'r', group: 'g', reach: 3, confirm: 'r@g' }),
        step('verify'),
      ],
      ...over,
    });
  const boxes = (app: Rendered) => [...app.container.querySelectorAll<HTMLInputElement>('[data-transport-structure] input[type="checkbox"]')];
  const labels = (app: Rendered) => boxes(app).map((b) => b.closest('label')!.textContent);
  const startButton = (app: Rendered) => button(app.container, T.release.start);
  const departments = (app: Rendered) => app.container.querySelector<HTMLInputElement>('[data-transport-departments] input')!;

  async function toStructurePlan() {
    const app = await open();
    await choose(app, standFile(ROLE_TEXT));
    await click(button(app.container, T.next));
    await flush();
    return app;
  }

  async function tick(app: Rendered, i: number) {
    await click(boxes(app)[i]!);
  }

  it('confirms every reach before the release and sends exactly the numbers of the plan', async () => {
    const mock = stub({ [PLAN]: sequence(answer(structurePlan()), answer(NOTHING)), [APPLY]: answer({ roles_applied: true, verified: true }) });
    const app = await toStructurePlan();
    const section = app.container.querySelector('[data-transport-structure-section]')!;
    expect(section.querySelector('h2')?.textContent).toBe('Vereinsstruktur: 2 Schritte');
    expect(items(app, '[data-transport-structure]')[0]).toContain('Gruppe g heißt künftig „Gruppe\\u202e“');
    expect(labels(app)).toEqual(['Wirkt noch für niemanden – bestätigt', 'Wirkt für 3 Personen – bestätigt']);
    // The binding hands out a sensitive right: a warning, named as in the role editor.
    const warning = app.container.querySelector('[data-confirm="r@g"] [data-structure-warning]')!;
    expect(warning.textContent).toContain(de.roles.rightShort.core_roles_write);
    expect(boxes(app)[1]!.getAttribute('aria-describedby')).toBe(warning.id);
    expect(section.querySelector('a')?.getAttribute('href')).toBe('/hilfe/transport-struktur');

    await click(button(app.container, T.next));
    expect(startButton(app).getAttribute('aria-disabled')).toBe('true');
    expect(app.container.querySelector('[data-transport-confirm-first]')?.textContent).toBe(S.confirmFirst);
    // Locked: it points to the reason, and its tooltip shows it.
    const describedBy = (el: Element) => (el.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent);
    expect(describedBy(startButton(app))).toEqual([S.confirmFirst]);
    expect(startButton(app).nextElementSibling?.textContent).toBe(S.confirmFirst);
    await click(startButton(app));
    expect(calls(mock)).not.toContain(APPLY);
    await tick(app, 1);
    expect(startButton(app).getAttribute('aria-disabled')).toBe('true');
    await tick(app, 0);
    expect(startButton(app).getAttribute('aria-disabled')).toBeNull();
    expect(describedBy(startButton(app))).toEqual([de.hint.transport.start]);
    await click(startButton(app));
    await flush();
    await flush();
    expect(bodies(mock, APPLY)).toEqual([
      { stand: ROLE_STAND, plan_id: PLAN_ID, with_departments: false, confirm_structure: true, confirm_reach: { 'r@g': 3, 'group:g': 0 } },
    ]);
    expect(heading(app)).toBe(T.progress.title);
  });

  it('names the structure steps in the confirmation of the release', async () => {
    stubWebAuthn();
    stub({ [PLAN]: answer(structurePlan()), [APPLY]: answer({ error: 'reauth_required' }, 403) });
    const app = await toStructurePlan();
    await tick(app, 0);
    await tick(app, 1);
    await click(button(app.container, T.next));
    // The boxes stay ticked from the plan to the release.
    expect(boxes(app).every((b) => b.checked)).toBe(true);
    await click(startButton(app));
    await flush();
    expect(openDialog().querySelector('[data-reauth-detail]')?.textContent).toBe('Dieser Transport: 2 Schritte der Vereinsstruktur.');
  });

  it.each([
    ['plan_changed', { error: 'plan_changed' }],
    ['confirmation_required with the reach', { error: 'confirmation_required', reach: { 'r@g': 4, 'group:g': 0 } }],
  ])('plans again on %s, clears the boxes and never sends an old number', async (_, body) => {
    const changed = structurePlan({
      plan_id: NEW_PLAN_ID,
      steps: [
        structStep('group_update', { group: 'g', name: 'Gruppe', reach: 0, confirm: 'group:g' }),
        structStep('role_group_bind', { role: 'r', group: 'g', reach: 4, confirm: 'r@g' }),
        step('verify'),
      ],
    });
    const mock = stub({
      [PLAN]: sequence(answer(structurePlan()), answer(changed), answer(NOTHING)),
      [APPLY]: sequence(answer(body, 409), answer({ roles_applied: true, verified: true })),
    });
    const app = await toStructurePlan();
    await tick(app, 0);
    await tick(app, 1);
    await click(button(app.container, T.next));
    await click(startButton(app));
    await flush();
    expect(heading(app)).toBe(T.plan.title);
    expect(message(app)).toBe(T.release.planChanged);
    expect(labels(app)).toEqual(['Wirkt noch für niemanden – bestätigt', 'Wirkt für 4 Personen – bestätigt']);
    expect(boxes(app).some((b) => b.checked)).toBe(false);

    await click(button(app.container, T.next));
    await click(startButton(app));
    expect(bodies(mock, APPLY)).toHaveLength(1);
    await tick(app, 0);
    await tick(app, 1);
    await click(startButton(app));
    await flush();
    expect(bodies(mock, APPLY)[1]).toEqual({
      stand: ROLE_STAND,
      plan_id: NEW_PLAN_ID,
      with_departments: false,
      confirm_structure: true,
      confirm_reach: { 'r@g': 4, 'group:g': 0 },
    });
  });

  it('plans again with the switch for departments and applies with it', async () => {
    const withDepts = structurePlan({
      plan_id: NEW_PLAN_ID,
      steps: [structStep('department_create', { department: 'tennis', name: 'Tennis' }), step('verify')],
    });
    const missing = plan({ steps: [], applicable: false, refusal: 'nothing_to_transport', notes: [{ code: 'key_missing', path: 'groups.x.rule.tennis' }] });
    const mock = stub({ [PLAN]: sequence(answer(missing), answer(withDepts)), [APPLY]: answer({ roles_applied: true, verified: false }) });
    const app = await toStructurePlan();
    expect(departments(app).checked).toBe(false);
    expect(departments(app).getAttribute('role')).toBe('switch');
    const note = app.container.querySelector('[data-transport-notes] [data-code="key_missing"]')!;
    expect(note.textContent).toContain(T.note.key_missing);
    expect(note.querySelector('[data-note-advice]')?.textContent).toBe(T.noteAdvice.key_missing);
    expect(T.noteAdvice.key_missing).toContain(S.withDepartments);

    await click(departments(app));
    await flush();
    expect(bodies(mock, PLAN)).toEqual([{ stand: ROLE_STAND, with_departments: false }, { stand: ROLE_STAND, with_departments: true }]);
    expect(departments(app).checked).toBe(true);
    expect(items(app, '[data-transport-structure]')).toEqual(['Neue Abteilung „Tennis“ (tennis), ganz oben']);
    await click(button(app.container, T.next));
    await click(startButton(app));
    await flush();
    expect(bodies(mock, APPLY)).toEqual([{ stand: ROLE_STAND, plan_id: NEW_PLAN_ID, with_departments: true, confirm_structure: true }]);
  });

  it('keeps the switch with Later, never a confirmation', async () => {
    stub({ [PLAN]: answer(structurePlan()) });
    const app = await toStructurePlan();
    await tick(app, 0);
    await click(departments(app));
    await flush();
    await click(button(app.container, T.later));
    const kept = JSON.parse(window.sessionStorage.getItem('vos-transport')!);
    expect(kept).toEqual({ name: 'test.json', text: ROLE_TEXT, step: 1, withDepartments: true });
  });

  it('has a text and an advice for every note of the structure', async () => {
    const codes = ['department_moved', 'group_kind_differs', 'key_missing', 'binding_only_current', 'binding_admin', 'binding_role_missing'] as const;
    stub({ [PLAN]: answer(refused('nothing_to_transport', { notes: codes.map((code) => ({ code, path: `groups.${code}` })) })) });
    const app = await toStructurePlan();
    for (const code of codes) {
      const li = app.container.querySelector(`[data-transport-notes] [data-code="${code}"]`)!;
      expect(li.textContent).toContain(T.note[code]);
      expect(li.querySelector('[data-note-advice]')?.textContent).toBe(T.noteAdvice[code]);
    }
  });

  it('shows its own text when the plan needs core.groups.read, with the name of the right', async () => {
    stub({ [PLAN]: answer({ error: 'forbidden', rights: ['core.groups.read'] }, 403) });
    const app = await open();
    await choose(app, standFile());
    await click(button(app.container, T.next));
    await flush();
    expect(message(app)).toBe(T.error.groupsRead.replace('{{right}}', de.roles.rightShort.core_groups_read));
  });

  it('names the missing write right of a structure step', async () => {
    stub({ [PLAN]: answer(structurePlan()), [APPLY]: answer({ error: 'roles_forbidden', rights: ['core.groups.write'] }, 403) });
    const app = await toStructurePlan();
    await tick(app, 0);
    await tick(app, 1);
    await click(button(app.container, T.next));
    await click(startButton(app));
    await flush();
    expect(message(app)).toBe(T.error.rolesForbiddenRights_one.replace('{{rights}}', de.roles.rightShort.core_groups_write));
  });

  it.each(['structure_conflict', 'structure_invalid'] as const)('explains %s without a command for the shell', async (code) => {
    stub({ [PLAN]: answer(structurePlan()), [APPLY]: answer({ error: code }, 409) });
    const app = await toStructurePlan();
    await tick(app, 0);
    await tick(app, 1);
    await click(button(app.container, T.next));
    await click(startButton(app));
    await flush();
    expect(message(app)).toBe(T.error[code]);
    expect(message(app)).not.toMatch(/journalctl|sudo/);
  });
});
