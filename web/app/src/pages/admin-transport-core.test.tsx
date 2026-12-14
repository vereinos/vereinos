import { act } from 'react';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import de from '@/locales/de.json';
import { ADMIN_PATH } from '@/lib/admin';
import { CORE_LOST_POLL_MS, CORE_RESTART_MS } from '@/lib/core-update';
import { ERASURES_PATH } from '@/lib/erasures';
import { browserPage, TRANSPORT_PATH } from '@/lib/transport';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, stubApi, warmUp, type Rendered } from '@/test/render';
import { PHONE, setDevice } from '@/test/media';
import { stubWebAuthn } from '@/test/webauthn';

// The core update of a transport plan (docs/stand.md, "Kern-Update"): the
// section in the plan, the release with a fresh confirmation, the
// progress over the restart of the core, the result with the card of a
// rollback, and the card on the start page of the administration.
const T = de.transport;
const C = de.transport.core;
const PLAN = 'POST /api/v1/transport/plan';
const CORE = 'GET /api/v1/transport/core-update';
const REQUEST = 'POST /api/v1/transport/core-update';
const ACK = 'POST /api/v1/transport/core-update/ack';
const JOBS = 'GET /api/v1/modules/jobs';
const PLAN_ID = 'a'.repeat(64);
const ID = '0123456789abcdef';
const FROM = '2026.10.3';
const TO = '2026.11.1';
const SOURCE = 'https://github.com/vereinos/vereinos/releases/download';
const STAND = { format: 'vereinos-stand/1', core: { version: TO, schema: 39 }, config: {}, modules: [], roles: [] };
const LOG = '2026-11-13T09:00:00Z health: systemctl is-active vos-core: exit 3\n2026-11-13T09:00:05Z rollback: apt-get install: exit 0\n';

const step = (kind: string, module = '', from = '', to = '') => ({ kind, module, from, to, role: '', name: '', add: [] as string[], remove: [] as string[] });
const corePlan = (refusal = 'core_update_required') => ({
  plan_id: PLAN_ID,
  applicable: false,
  refusal,
  steps: [step('backup'), step('core_update', '', FROM, TO), step('module_update', 'imkerei', '2026.10.0', '2026.11.0'), step('verify')],
  blockers: [],
  notes: [],
});
const MODULES_PLAN = { ...corePlan(''), applicable: true, steps: [step('backup'), step('module_update', 'imkerei', '2026.10.0', '2026.11.0'), step('verify')] };

const update = (over: Record<string, unknown> = {}) => ({
  id: ID,
  from: FROM,
  to: TO,
  outcome: '',
  code: '',
  step: '',
  replays: -1,
  requested_at: '2026-11-13T08:58:00Z',
  finished_at: '',
  acknowledged_at: '',
  ...over,
});
const status = (phase: string, over: Record<string, unknown> = {}, u: Record<string, unknown> | null = {}) => ({
  phase,
  step: '',
  available: true,
  no_backup_recipients: false,
  source: SOURCE,
  update: u === null ? null : update(u),
  log: '',
  ...over,
});
const IDLE = status('', {}, null);
const finished = (outcome: string, code = '', over: Record<string, unknown> = {}, log = LOG) =>
  status('finished', { log }, { outcome, code, step: outcome === 'updated' ? '' : 'health', finished_at: '2026-11-13T09:01:00Z', ...over });

type Answer = (init?: RequestInit) => Response;
function sequence(...answers: Answer[]) {
  let i = 0;
  return (init?: RequestInit) => answers[Math.min(i++, answers.length - 1)]!(init);
}
const answer = (body: unknown, status = 200) => () => jsonResponse(body, status);
const down: Answer = () => {
  throw new TypeError('Failed to fetch');
};

function bodies(mock: ReturnType<typeof stubApi>, route: string): unknown[] {
  return mock.mock.calls.filter(([input, init]) => `${init?.method ?? 'GET'} ${String(input)}` === route).map(([, init]) => JSON.parse(String(init?.body)));
}

function stub(routes: Record<string, Answer>, rights: unknown = rightsOnly('core.transport.apply', 'core.system.read', 'core.roles.read')) {
  return stubApi({ rights, routes: { [JOBS]: answer({ jobs: [] }), [CORE]: answer(IDLE), ...routes } });
}

function button(root: ParentNode, text: string): HTMLElement {
  const b = [...root.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in: ${(root as HTMLElement).textContent}`);
  return b as HTMLElement;
}
const hasButton = (root: ParentNode, text: string) => [...root.querySelectorAll('button, a')].some((e) => e.textContent?.trim() === text);
const heading = (app: Rendered) => app.container.querySelector('h1')?.textContent;
const message = (app: Rendered) => app.container.querySelector('[data-transport-message]')?.textContent;
const announced = (app: Rendered) => app.container.querySelector('[data-transport-announce]')?.textContent;
const openDialog = () => document.querySelector('dialog[open]') as HTMLDialogElement;
const section = (app: Rendered) => app.container.querySelector('[data-transport-core]');
const stepStates = (app: Rendered) =>
  [...app.container.querySelectorAll('[data-core-steps] > li')].map((li) => `${li.getAttribute('data-step')}:${li.getAttribute('data-state')}`);
const progress = (app: Rendered) => app.container.querySelector('[data-core-progress]')?.getAttribute('data-core-progress');

async function open(path = TRANSPORT_PATH): Promise<Rendered> {
  const app = await renderApp({ path });
  await flush();
  await flush();
  return app;
}

async function toPlan() {
  const app = await open();
  const input = app.container.querySelector<HTMLInputElement>('main input[type="file"]')!;
  await act(async () => {
    Object.defineProperty(input, 'files', { value: [new File([JSON.stringify(STAND)], 'test.json', { type: 'application/json' })], configurable: true });
    input.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await flush();
  await click(button(app.container, T.next));
  await flush();
  return app;
}

/** Lets the poll fire once. */
async function tick(ms = 2000) {
  await act(async () => {
    vi.advanceTimersByTime(ms);
  });
  await flush();
  await flush();
}

const fakeTimers = () => vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] });
const REPLAN = 'vos-transport-replan';
const reload = () => vi.spyOn(browserPage, 'reload').mockImplementation(() => {});

beforeAll(() => warmUp(TRANSPORT_PATH));

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  window.sessionStorage.clear();
});

describe('the section in the plan', () => {
  it('has no button on a phone', async () => {
    setDevice(PHONE);
    stub({ [PLAN]: answer(corePlan()) });
    const app = await toPlan();
    expect(app.container.querySelectorAll('main [data-desktop-only="transport"]')).toHaveLength(1);
    const s = section(app)!;
    expect(s.querySelector('[data-transport-core-versions]')?.textContent).toBe(`Kern: ${FROM} → ${TO}`);
    expect(hasButton(s, C.start)).toBe(false);
  });

  it('shows from → to, the source, the hints and the button', async () => {
    stub({ [PLAN]: answer(corePlan()) });
    const app = await toPlan();
    expect(heading(app)).toBe(T.plan.title);
    const s = section(app)!;
    expect(s.querySelector('h2')?.textContent).toBe(C.title);
    expect(s.querySelector('[data-transport-core-versions]')?.textContent).toBe(`Kern: ${FROM} → ${TO}`);
    expect(s.querySelector('[data-transport-core-source]')?.textContent).toBe(`${C.source} ${SOURCE}/v${TO}/`);
    expect([...s.querySelectorAll('[data-transport-core-hints] li')].map((li) => li.textContent)).toEqual([
      C.downtime,
      C.backup,
      C.rollback.replace('{{from}}', FROM),
      C.modulesAfter,
    ]);
    expect(s.querySelector('[data-transport-core-no-backup]')).toBeNull();
    expect(s.querySelector('a[href="/hilfe/kern-update#ablauf"]')).not.toBeNull();
    expect(button(s, C.start)).toBeTruthy();
    const describedBy = (el: Element | null | undefined) => (el?.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent);
    expect(describedBy(button(s, C.start))).toEqual([de.hint.transport.coreUpdate]);
    expect(app.container.querySelector('[data-transport-refusal]')?.textContent).toContain(T.refusal.core_update_required);
    expect(hasButton(app.container, T.next)).toBe(false);
    for (const label of [T.later, T.notNow]) expect(button(app.container, label)).toBeTruthy();
  });

  it('warns without a key for backups', async () => {
    stub({ [PLAN]: answer(corePlan()), [CORE]: answer(status('', { no_backup_recipients: true }, null)) });
    const app = await toPlan();
    const s = section(app)!;
    expect(s.querySelector('[data-transport-core-no-backup]')?.textContent).toContain(C.noBackup);
    expect(s.querySelector('[data-transport-core-no-backup] a')?.getAttribute('href')).toBe('/hilfe/backup#schluessel');
    expect(s.textContent).not.toContain(C.backup);
  });

  it('has no button without vos-upgrade on the server', async () => {
    stub({ [PLAN]: answer(corePlan()), [CORE]: answer(status('', { available: false, source: '' }, null)) });
    const app = await toPlan();
    const s = section(app)!;
    expect(s.querySelector('[data-transport-core-unavailable]')?.textContent).toBe(C.unavailable);
    expect(s.querySelector('[data-transport-core-source]')).toBeNull();
    expect(hasButton(s, C.start)).toBe(false);
  });

  it('has no button when obstacles hold the plan up', async () => {
    stub({ [PLAN]: answer(corePlan('blocked')) });
    const app = await toPlan();
    expect(section(app)).not.toBeNull();
    expect(hasButton(app.container, C.start)).toBe(false);
  });
});

describe('the release', () => {
  it('confirms with a passkey and requests the update of the plan once more', async () => {
    stubWebAuthn();
    fakeTimers();
    let confirmed = false;
    const mock = stub({
      [PLAN]: answer(corePlan()),
      [REQUEST]: () => (confirmed ? jsonResponse({ id: ID }, 202) : jsonResponse({ error: 'reauth_required' }, 403)),
      'POST /api/v1/auth/reauth/begin': answer({ ceremony: 'r1', options: { challenge: 'r' } }),
      'POST /api/v1/auth/reauth/finish': () => {
        confirmed = true;
        return jsonResponse({});
      },
    });
    const app = await toPlan();
    await click(button(section(app)!, C.start));
    await flush();
    expect(openDialog().querySelector('[data-reauth-detail]')?.textContent).toBe(C.confirmDetail.replace('{{from}}', FROM).replace('{{to}}', TO));
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(bodies(mock, REQUEST)).toEqual([
      { stand: STAND, plan_id: PLAN_ID },
      { stand: STAND, plan_id: PLAN_ID },
    ]);
    expect(heading(app)).toBe(T.progress.title);
    expect(app.container.querySelector('header h1 + p')?.textContent).toBe(C.intro);
    expect(stepStates(app)).toEqual(['download:current', 'check:pending', 'backup:pending', 'install:pending', 'restart:pending', 'health:pending']);
    expect(announced(app)).toBe(C.steps.download);
    expect(app.container.querySelector('a[href="/hilfe/kern-update#ablauf"]')).not.toBeNull();
    // A reload during the update finds the file again.
    expect(window.sessionStorage.getItem('vos-transport')).toContain('test.json');
  });

  it('stays when the confirmation is cancelled', async () => {
    stubWebAuthn();
    const mock = stub({ [PLAN]: answer(corePlan()), [REQUEST]: answer({ error: 'reauth_required' }, 403) });
    const app = await toPlan();
    await click(button(section(app)!, C.start));
    await flush();
    await click(button(openDialog(), 'Abbrechen'));
    await flush();
    expect(heading(app)).toBe(T.plan.title);
    expect(message(app)).toBe('');
    expect(bodies(mock, REQUEST)).toHaveLength(1);
  });

  it.each([
    ['signature_invalid', 422],
    ['release_unavailable', 422],
    ['updater_missing', 503],
    ['no_core_update', 409],
    ['core_update_running', 409],
  ] as const)('shows %s in the step', async (code, status) => {
    stub({ [PLAN]: answer(corePlan()), [REQUEST]: answer({ error: code }, status) });
    const app = await toPlan();
    await click(button(section(app)!, C.start));
    await flush();
    await flush();
    expect(heading(app)).toBe(T.plan.title);
    expect(message(app)).toBe(C.error[code]);
  });

  it('follows an update someone else released meanwhile', async () => {
    fakeTimers();
    stub({ [PLAN]: answer(corePlan()), [REQUEST]: answer({ error: 'core_update_running' }, 409), [CORE]: sequence(answer(IDLE), answer(status('requested'))) });
    const app = await toPlan();
    await click(button(section(app)!, C.start));
    await flush();
    await flush();
    expect(heading(app)).toBe(T.progress.title);
    expect(stepStates(app)[1]).toBe('check:current');
  });

  it('shows the new plan when production changed', async () => {
    const mock = stub({ [PLAN]: sequence(answer(corePlan()), answer({ ...corePlan(), plan_id: 'b'.repeat(64) })), [REQUEST]: answer({ error: 'plan_changed' }, 409) });
    const app = await toPlan();
    await click(button(section(app)!, C.start));
    await flush();
    expect(heading(app)).toBe(T.plan.title);
    expect(message(app)).toBe(T.release.planChanged);
    expect(bodies(mock, PLAN)).toHaveLength(2);
  });
});

describe('the progress', () => {
  async function released(core: Answer, plan: Answer = answer(corePlan())) {
    fakeTimers();
    const mock = stub({ [PLAN]: plan, [REQUEST]: answer({ id: ID }, 202), [CORE]: sequence(answer(IDLE), core) });
    const app = await toPlan();
    await click(button(section(app)!, C.start));
    await flush();
    return { app, mock };
  }

  it('waits over the restart of the core without an error and ends updated', async () => {
    const { app, mock } = await released(
      sequence(
        answer(status('requested')),
        answer(status('running', { step: 'checking' })),
        down,
        down,
        answer(status('running', { step: 'health' })),
        answer(finished('updated', '', { replays: -1 }, '')),
      ),
      sequence(answer(corePlan()), answer(MODULES_PLAN)),
    );
    await tick();
    expect(stepStates(app)[1]).toBe('check:current');
    await tick();
    expect(progress(app)).toBe('running');
    await tick();
    expect(progress(app)).toBe('restarting');
    expect(app.container.querySelector('[data-core-restarting]')?.textContent).toBe(C.restarting);
    expect(announced(app)).toBe(C.restarting);
    expect(stepStates(app)[1]).toBe('check:current');
    await tick();
    expect(progress(app)).toBe('restarting');
    expect(app.container.querySelector('[data-core-lost]')).toBeNull();
    await tick();
    expect(progress(app)).toBe('running');
    expect(stepStates(app)).toEqual(['download:done', 'check:done', 'backup:done', 'install:done', 'restart:done', 'health:current']);
    expect(announced(app)).toBe(C.steps.health);
    await tick();
    const result = app.container.querySelector('[data-core-result="updated"]')!;
    expect(result.textContent).toContain(C.updated.replace('{{to}}', TO));
    expect(result.querySelector('a[href="/hilfe/kern-update#ablauf"]')).not.toBeNull();
    expect(announced(app)).toBe(C.updatedTitle);
    expect(app.container.querySelector('[data-core-steps]')).toBeNull();

    // On to the modules: confirmed, then the page reloads for the new bundle.
    const reloaded = reload();
    await click(button(result, C.continue));
    await flush();
    await flush();
    expect(bodies(mock, ACK)).toEqual([{ id: ID }]);
    expect(reloaded).toHaveBeenCalledTimes(1);
    expect(window.sessionStorage.getItem(REPLAN)).toBe('1');
    expect(window.sessionStorage.getItem('vos-transport')).toContain('test.json');
    expect(announced(app)).toBe(C.reloading);
  });

  it('reloads also when the result was confirmed already', async () => {
    const { app } = await released(answer(finished('updated', '', {}, '')));
    await tick();
    const reloaded = reload();
    stub({ [CORE]: answer(finished('updated', '', {}, '')), [ACK]: answer({ error: 'not_found' }, 404) });
    await click(button(app.container.querySelector('[data-core-result="updated"]')!, C.continue));
    await flush();
    expect(reloaded).toHaveBeenCalledTimes(1);
    expect(window.sessionStorage.getItem(REPLAN)).toBe('1');
  });

  it('does not reload when confirming fails', async () => {
    const { app } = await released(answer(finished('updated', '', {}, '')));
    await tick();
    const reloaded = reload();
    stub({ [CORE]: answer(finished('updated', '', {}, '')), [ACK]: answer({ error: 'internal' }, 500) });
    await click(button(app.container.querySelector('[data-core-result="updated"]')!, C.continue));
    await flush();
    expect(reloaded).not.toHaveBeenCalled();
    expect(window.sessionStorage.getItem(REPLAN)).toBeNull();
    expect(message(app)).toBe(T.error.generic);
    expect(app.container.querySelector('[data-core-result="updated"]')).not.toBeNull();
  });

  it('shows an error only after 10 minutes without an answer, and goes on when the core answers', async () => {
    let up = false;
    const { app } = await released((init) => (up ? jsonResponse(status('running', { step: 'health' })) : down(init)));
    await tick();
    expect(progress(app)).toBe('restarting');
    await tick(CORE_RESTART_MS - 60_000);
    expect(progress(app)).toBe('restarting');
    expect(app.container.querySelector('[data-core-lost]')).toBeNull();
    await tick(60_000);
    await tick();
    expect(progress(app)).toBe('lost');
    expect(app.container.querySelector('[data-core-lost]')?.textContent).toBe(C.lost);
    expect(app.container.querySelector('a[href="/hilfe/kern-update#rueckweg"]')).not.toBeNull();
    up = true;
    await tick(CORE_LOST_POLL_MS);
    expect(progress(app)).toBe('running');
  });

  it('asks every 30 seconds only after 10 minutes without an answer, and at once with Check again', async () => {
    let up = false;
    const { app, mock } = await released((init) => (up ? jsonResponse(status('running', { step: 'health' })) : down(init)));
    const asked = () => calls(mock).filter((c) => c === CORE).length;
    await tick();
    await tick(CORE_RESTART_MS);
    await tick();
    expect(progress(app)).toBe('lost');
    const before = asked();
    await tick(CORE_LOST_POLL_MS - 2000);
    expect(asked()).toBe(before);
    await tick(2000);
    expect(asked()).toBe(before + 1);
    expect(progress(app)).toBe('lost');

    up = true;
    await click(button(app.container, C.retry));
    await flush();
    await flush();
    expect(asked()).toBe(before + 2);
    expect(progress(app)).toBe('running');
    expect(hasButton(app.container, C.retry)).toBe(false);
  });

  it('says when vos-upgrade goes back', async () => {
    const { app } = await released(answer(status('running', { step: 'rolling_back' })));
    await tick();
    expect(app.container.querySelector('[data-core-rolling-back]')?.textContent).toBe(C.rollingBack);
  });

  it('opens at the progress when an update runs', async () => {
    fakeTimers();
    stub({ [CORE]: answer(status('running', { step: 'installing' })) });
    const app = await open();
    expect(heading(app)).toBe(T.progress.title);
    expect(stepStates(app)[3]).toBe('install:current');
    expect(hasButton(app.container, T.toAdmin)).toBe(true);
  });
});

describe('the card of a failed update', () => {
  const card = (app: Rendered) => app.container.querySelector<HTMLElement>('[data-core-result]');
  const stubURL = () => {
    const created: Blob[] = [];
    const before = { createObjectURL: URL.createObjectURL, revokeObjectURL: URL.revokeObjectURL };
    Object.assign(URL, {
      createObjectURL: vi.fn((b: Blob) => {
        created.push(b);
        return 'blob:log';
      }),
      revokeObjectURL: vi.fn(),
    });
    let clicked: HTMLAnchorElement | null = null;
    const spy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicked = this;
    });
    return {
      created,
      clicked: () => clicked,
      restore: () => {
        spy.mockRestore();
        Object.assign(URL, before);
      },
    };
  };

  it('shows a rollback with reason, erasures, the log and Got it', async () => {
    const mock = stub({ [CORE]: answer(finished('rolled_back', 'core_failed', { replays: 2 })) });
    const app = await open();
    expect(heading(app)).toBe(T.progress.title);
    const c = card(app)!;
    expect(c.getAttribute('data-core-result')).toBe('rolled_back');
    expect(c.className).toContain('bg-error-container');
    expect(c.querySelector('h2')?.textContent).toBe(C.outcome.rolled_back.title);
    expect(c.textContent).toContain(C.outcome.rolled_back.text.replace('{{to}}', TO).replace('{{from}}', FROM));
    expect(c.querySelector('[data-core-reason]')?.textContent).toBe(
      `${C.reason.replace('{{reason}}', C.code.core_failed)} ${C.atStep.replace('{{step}}', C.steps.health)}`,
    );
    const erasures = c.querySelector('[data-core-erasures]')!;
    expect(erasures.textContent).toContain(C.replays_other.replace('{{count}}', '2'));
    expect(erasures.querySelector('a')?.getAttribute('href')).toBe(ERASURES_PATH);
    expect(erasures.textContent).toContain(C.documents);
    const details = c.querySelector('details[data-core-log]')!;
    expect(details.hasAttribute('open')).toBe(false);
    expect(details.querySelector('summary')?.textContent).toBe(C.logShow);
    expect(details.querySelector('pre')?.textContent).toBe(LOG);
    expect(c.querySelector('a[href="/hilfe/kern-update#rueckweg"]')).not.toBeNull();

    const url = stubURL();
    try {
      await click(button(c, C.logDownload));
      expect(url.clicked()?.download).toBe(`vos-upgrade-${ID}.log`);
      expect(await url.created[0]?.text()).toBe(LOG);
    } finally {
      url.restore();
    }

    const reloaded = reload();
    await click(button(c, C.ack));
    await flush();
    expect(bodies(mock, ACK)).toEqual([{ id: ID }]);
    expect(card(app)).toBeNull();
    expect(heading(app)).toBe(T.file.title);
    expect(reloaded).not.toHaveBeenCalled();
    expect(window.sessionStorage.getItem(REPLAN)).toBeNull();
  });

  it.each(['refused', 'rollback_failed'])('does not reload after %s', async (outcome) => {
    const mock = stub({ [CORE]: answer(finished(outcome, 'signature_invalid', {}, '')) });
    const app = await open();
    const reloaded = reload();
    await click(button(card(app)!, C.ack));
    await flush();
    expect(bodies(mock, ACK)).toEqual([{ id: ID }]);
    expect(card(app)).toBeNull();
    expect(reloaded).not.toHaveBeenCalled();
    expect(window.sessionStorage.getItem(REPLAN)).toBeNull();
  });

  it.each([
    ['refused', 'signature_invalid', C.code.signature_invalid],
    ['rollback_failed', 'rollback_restore', C.code.rollback.replace('{{step}}', C.rollbackSteps.restore)],
    ['rollback_failed', 'rollback_later', C.code.rollbackOther],
    ['rolled_back', 'something_new', C.code.unknown],
  ])('shows %s with %s', async (outcome, code, text) => {
    stub({ [CORE]: answer(finished(outcome, code, { replays: outcome === 'refused' ? -1 : 0 }, '')) });
    const app = await open();
    const c = card(app)!;
    expect(c.getAttribute('data-core-result')).toBe(outcome);
    expect(c.querySelector('h2')?.textContent).toBe(C.outcome[outcome as 'refused'].title);
    // A refusal changed nothing: a calmer colour than a rollback.
    expect(c.className).toContain(outcome === 'refused' ? 'bg-tertiary-container' : 'bg-error-container');
    expect(c.querySelector('[data-core-reason]')?.textContent).toContain(text);
    expect(c.textContent).toContain(C.noLog);
    expect(hasButton(c, C.logDownload)).toBe(false);
    const erasures = c.querySelector('[data-core-erasures]');
    if (outcome === 'refused') expect(erasures).toBeNull();
    else expect(erasures?.textContent).toContain(C.noReplays);
  });

  it('keeps the card when confirming fails', async () => {
    stub({ [CORE]: answer(finished('rolled_back', 'health_timeout')), [ACK]: answer({ error: 'internal' }, 500) });
    const app = await open();
    await click(button(card(app)!, C.ack));
    await flush();
    expect(card(app)).not.toBeNull();
    expect(message(app)).toBe(T.error.generic);
  });

  it('opens the wizard as usual after a confirmed result', async () => {
    stub({ [CORE]: answer(finished('rolled_back', 'core_failed', { acknowledged_at: '2026-11-13T09:05:00Z' })) });
    const app = await open();
    expect(heading(app)).toBe(T.file.title);
    expect(card(app)).toBeNull();
  });
});

describe('the start after the reload', () => {
  const keep = () => {
    window.sessionStorage.setItem('vos-transport', JSON.stringify({ name: 'test.json', text: JSON.stringify(STAND), step: 0, withDepartments: true }));
    window.sessionStorage.setItem(REPLAN, '1');
  };

  it('plans the kept file at once, with the kept switch, and forgets the mark', async () => {
    keep();
    const mock = stub({ [PLAN]: answer(MODULES_PLAN) });
    const app = await open();
    expect(heading(app)).toBe(T.plan.title);
    expect(bodies(mock, PLAN)).toEqual([{ stand: STAND, with_departments: true }]);
    expect(app.container.querySelector<HTMLInputElement>('[data-transport-departments] input')?.checked).toBe(true);
    expect(button(app.container, T.next)).toBeTruthy();
    expect(window.sessionStorage.getItem(REPLAN)).toBeNull();
    expect(window.sessionStorage.getItem('vos-transport')).toBeNull();
  });

  it('plans also without the supervisor', async () => {
    keep();
    stub({ [PLAN]: answer(MODULES_PLAN), [JOBS]: answer({ error: 'supervisor_off' }, 503) });
    const app = await open();
    expect(heading(app)).toBe(T.plan.title);
  });

  it('shows Continue with the error when the plan fails', async () => {
    keep();
    stub({ [PLAN]: answer({ error: 'busy' }, 409) });
    const app = await open();
    expect(heading(app)).toBe(T.file.title);
    expect(app.container.querySelector('[data-transport-resume]')?.textContent).toContain('test.json');
    expect(message(app)).toBe(T.error.busy);
    expect(window.sessionStorage.getItem(REPLAN)).toBeNull();
  });

  it('follows a running core update as before', async () => {
    fakeTimers();
    keep();
    const mock = stub({ [CORE]: answer(status('running', { step: 'installing' })) });
    const app = await open();
    expect(heading(app)).toBe(T.progress.title);
    expect(calls(mock)).not.toContain(PLAN);
    expect(window.sessionStorage.getItem(REPLAN)).toBeNull();
  });

  it('opens at step 1 without the mark', async () => {
    window.sessionStorage.setItem('vos-transport', JSON.stringify({ name: 'test.json', text: JSON.stringify(STAND), step: 0 }));
    const mock = stub({ [PLAN]: answer(MODULES_PLAN) });
    const app = await open();
    expect(heading(app)).toBe(T.file.title);
    expect(calls(mock)).not.toContain(PLAN);
  });
});

describe('the start page of the administration', () => {
  const notice = (app: Rendered) => app.container.querySelector('main [data-core-update-notice]');

  it('shows a failed update until it is confirmed', async () => {
    stub({ [CORE]: answer(finished('rolled_back', 'core_failed')) });
    const app = await open(ADMIN_PATH);
    const n = notice(app)!;
    expect(n.getAttribute('data-core-update-notice')).toBe('rolled_back');
    expect(n.className).toContain('bg-error-container');
    expect(n.querySelector('h2')?.textContent).toBe(C.outcome.rolled_back.title);
    expect(n.querySelector('h2 svg[aria-hidden="true"]')).not.toBeNull();
    expect(n.textContent).toContain(de.admin.home.coreUpdateText.replace('{{from}}', FROM).replace('{{to}}', TO));
    expect(n.querySelector('a')?.getAttribute('href')).toBe(TRANSPORT_PATH);
    expect(n.querySelector('a')?.textContent).toBe(de.admin.home.coreUpdateShow);
  });

  it('shows a refusal in a calmer colour', async () => {
    stub({ [CORE]: answer(finished('refused', 'release_unavailable')) });
    const app = await open(ADMIN_PATH);
    const n = notice(app)!;
    expect(n.className).toContain('bg-tertiary-container');
    expect(n.className).not.toContain('bg-error-container');
    expect(n.querySelector('h2')?.textContent).toBe(C.outcome.refused.title);
  });

  it.each([
    ['confirmed', finished('rolled_back', 'core_failed', { acknowledged_at: '2026-11-13T09:05:00Z' })],
    ['updated', finished('updated')],
    ['running', status('running', { step: 'health' })],
    ['none', IDLE],
  ])('shows nothing when %s', async (_, body) => {
    stub({ [CORE]: answer(body) });
    const app = await open(ADMIN_PATH);
    expect(notice(app)).toBeNull();
  });

  it('does not ask without the right', async () => {
    const mock = stub({ [CORE]: answer(finished('rolled_back', 'core_failed')) }, rightsOnly('core.members.read'));
    const app = await open(ADMIN_PATH);
    expect(notice(app)).toBeNull();
    expect(calls(mock)).not.toContain(CORE);
  });
});
