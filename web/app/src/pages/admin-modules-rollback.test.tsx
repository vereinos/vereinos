import type { InitOptions } from 'i18next';
import { act } from 'react';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { calls, click, eventually, jsonResponse, need, renderApp, rightsOnly, stubApi, unmountAll, until, warmUp } from '@/test/render';

const PATH = '/verwaltung/module';
const OVERVIEW = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';
const JOBS = 'GET /api/v1/modules/jobs';
const ROLLBACK = 'POST /api/v1/modules/imkerei/rollback';

const SINCE = '2026-11-12T09:00:00Z';
const UNTIL = '2026-11-19T09:02:00Z';

const COMPLETED = { kind: 'completed', version: '2026.10.0', with_data: true, since: SINCE, until: UNTIL };
const INTERRUPTED = { kind: 'interrupted', version: '2026.10.0', with_data: true, since: SINCE, until: '' };

const imkerei = (over: Record<string, unknown> = {}) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.0',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: 'https://imkerei-k7m2qx9a.verein.example/',
  disturbed: false,
  resources: null,
  update: '',
  rollback: COMPLETED,
  ...over,
});

const job = (over: Record<string, unknown> = {}) => ({
  id: '0123456789abcdef0123456789abcdef',
  action: 'rollback',
  module: 'imkerei',
  purge: false,
  state: 'running',
  code: '',
  started_at: '2026-11-13T09:00:00Z',
  finished_at: null,
  ...over,
});

type Answer = (init?: RequestInit) => Response | Promise<Response>;

/** Routes with a sequence of answers each; the last one repeats. */
function setup(over: Record<string, Answer[]> = {}, rights?: unknown) {
  const routes: Record<string, Answer[]> = {
    [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [imkerei()] })],
    [JOBS]: [() => jsonResponse({ jobs: [] })],
    [CATALOG]: [() => jsonResponse({ modules: [] })],
    ...over,
  };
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

const main = () => document.querySelector('main')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const openDialog = () => [...document.querySelectorAll('dialog')].filter((d) => d.open).at(-1);
const section = () => main().querySelector<HTMLElement>('[data-section="previous"]');
const rollbackButton = () => main().querySelector<HTMLButtonElement>('[data-rollback]');
/** The texts the button points to with aria-describedby, the tooltip among them. */
const described = (b: Element | null | undefined) =>
  (b?.getAttribute('aria-describedby') ?? '').split(' ').filter(Boolean).map((id) => document.getElementById(id)?.textContent);

async function open({ language = 'de', i18nOptions }: { language?: 'de' | 'en'; i18nOptions?: InitOptions } = {}) {
  const app = await renderApp({ path: `${PATH}/imkerei`, settings: { scheme: 'system', language }, i18nOptions });
  await until(() => !!main()?.querySelector('[data-module-detail="imkerei"]'));
  return app;
}

async function openRollback() {
  const b = await eventually(() => need(rollbackButton(), 'rollback button'));
  b.focus();
  await click(b);
  return eventually(() => need(openDialog(), 'open dialog'));
}

async function tick() {
  await act(async () => {
    vi.advanceTimersByTime(2000);
  });
}

const dateTime = (lang: string, iso: string, time: boolean) =>
  new Intl.DateTimeFormat(lang, time ? { dateStyle: 'long', timeStyle: 'short' } : { dateStyle: 'long' }).format(new Date(iso));

beforeAll(() => warmUp(PATH));
beforeEach(() => window.localStorage.clear());
afterEach(() => vi.useRealTimers());

describe('the section "Previous version"', () => {
  it('offers going back after an update, until when, and asks first', async () => {
    setup();
    await open();
    const s = await eventually(() => need(section(), 'section'));
    expect(s.querySelector('h2')?.textContent).toBe('Vorige Version');
    expect(norm(rollbackButton()?.textContent)).toBe('Auf 2026.10.0 zurücksetzen');
    expect(s.querySelector('[data-rollback-until]')?.textContent).toBe(`möglich bis ${dateTime('de', UNTIL, true)}`);
    expect(s.querySelector('a[href="/hilfe/module#vorige-version"]')).not.toBeNull();
    expect(s.textContent).not.toMatch(/schnappschuss|digest/i);
    // The tooltip names the loss before the dialog does.
    expect(described(rollbackButton())).toEqual(['Die vorige Version läuft wieder. Änderungen seit dem Update gehen verloren.']);

    const dialog = await openRollback();
    expect(dialog.querySelector('h2')?.textContent).toBe('Imkerei auf Version 2026.10.0 zurücksetzen?');
    expect(dialog.querySelector('[data-rollback-loss]')?.textContent).toContain(
      `Alle Einträge, die seit ${dateTime('de', SINCE, true)} in diesem Modul gemacht oder geändert wurden, gehen verloren. Das lässt sich nicht rückgängig machen.`,
    );
    expect(dialog.querySelector('[data-rollback-loss] [data-rollback-erasures]')?.textContent).toContain('Was seitdem darin gelöscht wurde, ist wieder da.');
    // Indented to the text under the warning sign.
    expect(dialog.querySelector('[data-rollback-erasures]')?.classList.contains('pl-7')).toBe(true);
    expect(norm(dialog.querySelector('[data-rollback-submit]')?.textContent)).toBe('Zurücksetzen');
    await click(dialog.querySelector('[data-not-now]'));
    await until(() => openDialog() === undefined);
  });

  it('says that nothing is lost for a module without a database of its own', async () => {
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [imkerei({ rollback: { ...COMPLETED, with_data: false } })] })] });
    await open();
    expect(described(await eventually(() => need(rollbackButton(), 'rollback button')))).toEqual([
      'Die vorige Version läuft wieder. Das Modul hat keine Daten zu verlieren.',
    ]);
    const dialog = await openRollback();
    expect(dialog.querySelector('[data-rollback-loss]')).toBeNull();
    expect(dialog.querySelector('[data-rollback-no-data]')).not.toBeNull();
  });

  it('takes back an unfinished update', async () => {
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [imkerei({ update: 'updating', rollback: INTERRUPTED })] })] });
    await open();
    await until(() => !!rollbackButton());
    expect(norm(rollbackButton()?.textContent)).toBe('Update zurücknehmen');
    expect(described(rollbackButton())).toEqual(['Die vorige Version läuft wieder, wie vor dem Update.']);
    expect(section()?.querySelector('[data-rollback-until]')).toBeNull();
    expect(section()?.querySelector('[data-maybe-running]')).not.toBeNull();
    const dialog = await openRollback();
    expect(dialog.querySelector('h2')?.textContent).toBe('Update von Imkerei zurücknehmen?');
    // The module could hardly be used during the update: no red loss box.
    expect(dialog.querySelector('[data-rollback-loss]')).toBeNull();
    expect(dialog.querySelector('[data-rollback-data-back]')?.textContent).toContain(
      `Imkerei bekommt seine Daten von vor dem Update am ${dateTime('de', SINCE, true)} zurück.`,
    );
    expect(norm(dialog.querySelector('[data-rollback-submit]')?.textContent)).toBe('Zurücknehmen');
  });

  it('leads from the card of an unfinished update to its page', async () => {
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [imkerei({ update: 'updating', rollback: INTERRUPTED })] })] });
    await renderApp({ path: PATH, settings: { scheme: 'system', language: 'de' } });
    const hint = await eventually(() => need(main()?.querySelector<HTMLElement>('[data-hint="unfinished"]'), 'hint'));
    expect(hint.querySelector('a[href="/hilfe/module#vorige-version"]')).not.toBeNull();
    const takeBack = need(hint.querySelector<HTMLButtonElement>('[data-take-back]'), 'take back');
    expect(norm(takeBack.textContent)).toBe('Update zurücknehmen');
    await click(takeBack);
    await until(() => !!main()?.querySelector('[data-module-detail="imkerei"]'));
    await eventually(() => need(rollbackButton(), 'rollback button'));
  });

  it('keeps the card of a backup waiting to be restored as it was', async () => {
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [imkerei({ update: 'restore_pending', rollback: null })] })] });
    await renderApp({ path: PATH, settings: { scheme: 'system', language: 'de' } });
    const hint = await eventually(() => need(main()?.querySelector<HTMLElement>('[data-hint="unfinished"]'), 'hint'));
    expect(hint.querySelector('[data-take-back]')).toBeNull();
    expect(hint.querySelector('a[href="/hilfe/module#starten-anhalten"]')).not.toBeNull();
  });

  it('only explains a backup waiting to be restored', async () => {
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [imkerei({ update: 'restore_pending', rollback: null })] })] });
    await open();
    const s = await eventually(() => need(section(), 'section'));
    expect(s.querySelector('[data-previous="restore_pending"]')).not.toBeNull();
    expect(rollbackButton()).toBeNull();
    expect(s.querySelector('a[href="/hilfe/module#vorige-version"]')).not.toBeNull();
  });

  it('is not there without a way back or without the right to change modules', async () => {
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [imkerei({ rollback: null })] })] });
    await open();
    await until(() => !!main().querySelector('[data-section="care"]'));
    expect(section()).toBeNull();

    unmountAll();
    setup({}, rightsOnly('core.system.read'));
    await open();
    expect(section()).toBeNull();
  });

  it('waits while a job runs', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({ [JOBS]: [() => jsonResponse({ jobs: [job({ action: 'backup' })] })] });
    await open();
    await until(() => rollbackButton()?.getAttribute('aria-disabled') === 'true');
    const reason = section()?.querySelector('[data-locked="job"]');
    expect(rollbackButton()?.getAttribute('aria-describedby')).toBe(reason?.id);
    // The tooltip shows the same reason, hidden from screen readers.
    const tip = rollbackButton()?.nextElementSibling;
    expect(tip?.getAttribute('role')).toBe('tooltip');
    expect(tip?.textContent).toBe(reason?.textContent);
    expect(tip?.getAttribute('aria-hidden')).toBe('true');
    await click(rollbackButton());
    expect(openDialog()).toBeUndefined();
  });
});

describe('going back', () => {
  it('sends the version shown, then shows progress and the outcome and reads the catalog again', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const bodies: unknown[] = [];
    const mock = setup({
      [OVERVIEW]: [
        () => jsonResponse({ supervisor: 'ok', modules: [imkerei()] }),
        () => jsonResponse({ supervisor: 'ok', modules: [imkerei({ version: '2026.10.0', rollback: null })] }),
      ],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [job({ state: 'succeeded', finished_at: '2026-11-13T09:01:00Z' })] })],
      [ROLLBACK]: [
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ job: job() }, 202);
        },
      ],
    });
    await open();
    const dialog = await openRollback();
    await click(dialog.querySelector('[data-rollback-submit]'));
    const progress = await eventually(() => need(main().querySelector<HTMLElement>('[data-job="running"]'), 'progress'));
    expect(bodies).toEqual([{ version: '2026.10.0' }]);
    expect(openDialog()).toBeUndefined();
    expect(progress.textContent).toContain('Imkerei wird zurückgesetzt …');
    expect(rollbackButton()?.getAttribute('aria-disabled')).toBe('true');

    await tick();
    const outcome = await eventually(() => need(main().querySelector('[data-outcome="succeeded"]'), 'outcome'));
    expect(norm(outcome.textContent)).toContain(
      'Imkerei läuft wieder in Version 2026.10.0. Gelöschte Mitglieder und Zugänge werden erneut gelöscht.',
    );
    await until(() => calls(mock).filter((c) => c === CATALOG).length === 2 && section() === null);
  });

  it('shows a failed rollback with the help, without server commands', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({
      [JOBS]: [
        () => jsonResponse({ jobs: [] }),
        () => jsonResponse({ jobs: [job({ state: 'failed', code: 'failed', finished_at: '2026-11-13T09:01:00Z' })] }),
      ],
      [ROLLBACK]: [() => jsonResponse({ job: job() }, 202)],
    });
    await open();
    await click((await openRollback()).querySelector('[data-rollback-submit]'));
    await eventually(() => need(main().querySelector('[data-job="running"]'), 'progress'));
    await tick();
    const outcome = await eventually(() => need(main().querySelector('[data-outcome="failed"]'), 'outcome'));
    expect(outcome.textContent).toContain('Imkerei ließ sich nicht zurücksetzen.');
    expect(outcome.querySelector('[data-server-details]')).toBeNull();
    expect(outcome.querySelector('a[href="/hilfe/module#vorige-version"]')).not.toBeNull();
  });

  it.each([
    ['no_rollback', 'Für dieses Modul gibt es keinen Weg zurück mehr'],
    ['rollback_differs', 'Der Weg zurück führt inzwischen zu einer anderen Version.'],
  ])('shows 409 %s in the dialog and reads the list again', async (code, text) => {
    const mock = setup({ [ROLLBACK]: [() => jsonResponse({ error: code }, 409)] });
    await open();
    const dialog = await openRollback();
    const submit = dialog.querySelector<HTMLButtonElement>('[data-rollback-submit]')!;
    await click(submit);
    const error = dialog.querySelector<HTMLElement>('[data-rollback-error]')!;
    await until(() => error.textContent !== '' && document.activeElement === error);
    expect(error.textContent).toContain(text);
    expect(submit.getAttribute('aria-describedby')).toContain(error.id);
    await until(() => calls(mock).filter((c) => c === OVERVIEW).length >= 2);
    expect(main().querySelector('[data-job]')).toBeNull();
  });

  it('keeps the dialog open when the confirmation is cancelled', async () => {
    const mock = setup({ [ROLLBACK]: [() => jsonResponse({ error: 'reauth_required' }, 403)] });
    await open();
    await click((await openRollback()).querySelector('[data-rollback-submit]'));
    const reauth = await eventually(() => need(openDialog()?.querySelector('h2')?.textContent === 'Bitte bestätigen' ? openDialog() : null, 'reauth dialog'));
    const cancel = [...reauth.querySelectorAll('button')].find((b) => norm(b.textContent) === 'Abbrechen');
    await click(cancel!);
    const dialog = await eventually(() =>
      need(openDialog()?.querySelector('h2')?.textContent === 'Imkerei auf Version 2026.10.0 zurücksetzen?' ? openDialog() : null, 'rollback dialog'),
    );
    expect(dialog.querySelector('[data-rollback-error]')?.textContent).toBe('');
    expect(calls(mock).filter((c) => c === ROLLBACK)).toHaveLength(1);
  });
});

describe.each(['de', 'en'] as const)('rollback texts in %s', (language) => {
  let missing: string[];
  const i18nOptions = {
    fallbackLng: false as const,
    parseMissingKeyHandler: (key: string) => {
      missing.push(key);
      return key;
    },
  };
  beforeEach(() => {
    missing = [];
  });

  it.each([
    ['completed', imkerei()],
    ['interrupted', imkerei({ update: 'updating', rollback: INTERRUPTED })],
    ['restore pending', imkerei({ update: 'restore_pending', rollback: null })],
  ])('renders the section and dialog for %s without missing keys', async (_, m) => {
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [m] })] });
    await open({ language, i18nOptions });
    await eventually(() => need(section(), 'section'));
    if (rollbackButton()) await openRollback();
    expect(missing).toEqual([]);
  });

  it.each(['succeeded', 'failed'])('renders a %s rollback without missing keys', async (state) => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({
      [JOBS]: [
        () => jsonResponse({ jobs: [] }),
        () => jsonResponse({ jobs: [job({ state, code: state === 'failed' ? 'no_rollback' : '', finished_at: '2026-11-13T09:01:00Z' })] }),
      ],
      [ROLLBACK]: [() => jsonResponse({ job: job() }, 202)],
    });
    await open({ language, i18nOptions });
    await click((await openRollback()).querySelector('[data-rollback-submit]'));
    await eventually(() => need(main().querySelector('[data-job="running"]'), 'progress'));
    await tick();
    await eventually(() => need(main().querySelector(`[data-outcome="${state}"]`), 'outcome'));
    expect(missing).toEqual([]);
  });
});
