import type { InitOptions } from 'i18next';
import { act } from 'react';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { calls, click, eventually, jsonResponse, need, renderApp, rightsOnly, stubApi, unmountAll, until, warmUp } from '@/test/render';

const PATH = '/verwaltung/module';
const OVERVIEW = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';
const JOBS = 'GET /api/v1/modules/jobs';
const UPDATE = 'POST /api/v1/modules/imkerei/update';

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
  resources: { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 120 * 1024 * 1024, cpu_percent: 3.2 },
  update: '',
};
const SHA = 'b'.repeat(64);
const IMAGE = 'ghcr.io/vereinos/vereinos-imkerei';

/** The catalog entry of imkerei: 2026.11.0 offered over the installed 2026.10.0. */
const offer = (over: Record<string, unknown> = {}) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.0',
  database: 'sqlite',
  egress: true,
  ingress: true,
  image: `${IMAGE}-neu`,
  ingress_path: '/app',
  resources: { memory_mb: 384, cpu: 1 },
  permissions: ['core.members.read', 'core.mail.send', 'imkerei.unbekannt'],
  installed: true,
  publisher: 'vereinos',
  manifest_sha256: SHA,
  installed_version: '2026.10.0',
  update_available: true,
  consent: ['permissions', 'egress', 'image', 'ingress', 'provides'],
  unsupported: [],
  previous: {
    version: '2026.10.0',
    image: IMAGE,
    egress: false,
    ingress_path: '/',
    permissions: ['core.members.read', 'core.ai.use'],
  },
  ...over,
});
const plain = (over: Record<string, unknown> = {}) =>
  offer({ image: IMAGE, ingress_path: '/', egress: false, permissions: ['core.members.read', 'core.ai.use'], consent: [], ...over });

const job = (over: Record<string, unknown> = {}) => ({
  id: '0123456789abcdef0123456789abcdef',
  action: 'update',
  module: 'imkerei',
  purge: false,
  state: 'running',
  code: '',
  started_at: '2026-11-12T09:00:00Z',
  finished_at: null,
  ...over,
});

const main = () => document.querySelector('main')!;
const card = () => main().querySelector<HTMLElement>('article[data-module="imkerei"]')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const openDialog = () => [...document.querySelectorAll('dialog')].filter((d) => d.open).at(-1);
const button = (root: ParentNode, text: string) => [...root.querySelectorAll('button')].find((b) => norm(b.textContent) === text);
const updateButton = () => card().querySelector<HTMLButtonElement>('[data-update]');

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

function routes(over: Record<string, Answer[]> = {}, modules: unknown[] = [IMKEREI]) {
  return {
    [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules })],
    [JOBS]: [() => jsonResponse({ jobs: [] })],
    [CATALOG]: [() => jsonResponse({ modules: [offer()] })],
    ...over,
  };
}

/** Only once the catalog is read may a test say an offer is missing. */
const catalogRead = () => !!main()?.querySelector('[data-catalog-state="ready"]');

/**
 * Renders the page and waits for the card of imkerei and, unless catalog
 * is false (no right to manage), for the catalog: how many rounds that
 * takes varies under load.
 */
async function open({ language = 'de', catalog = true, i18nOptions }: { language?: 'de' | 'en'; catalog?: boolean; i18nOptions?: InitOptions } = {}) {
  const app = await renderApp({ path: PATH, settings: { scheme: 'system', language }, i18nOptions });
  await until(() => !!card() && (!catalog || catalogRead()));
  return app;
}

/** Opens the update dialog from the card, once its button is there. */
async function openUpdate() {
  const b = await eventually(() => need(updateButton(), 'update button'));
  // A click focuses the button in a browser, not in jsdom.
  b.focus();
  await click(b);
  return eventually(() => need(openDialog(), 'open dialog'));
}

/** Waits until no dialog is open any more. */
const closed = () => until(() => openDialog() === undefined);

/** One round of the job poll (every 2 s). */
async function tick() {
  await act(async () => {
    vi.advanceTimersByTime(2000);
  });
}

beforeAll(() => warmUp(PATH));
beforeEach(() => window.localStorage.clear());
afterEach(() => {
  vi.useRealTimers();
  window.localStorage.clear();
});

describe('the update offer on the card', () => {
  it('shows the installed version, the offer and opens the dialog with old → new', async () => {
    const installed = { ...IMKEREI, version: '2026.12.1' };
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [plain({ version: '2026.12.2', installed_version: '2026.12.1', previous: { ...offer().previous, version: '2026.12.1' } })] })] }, [installed]));
    await open();
    expect(norm(card().querySelector('[data-version]')?.textContent)).toBe('Version 2026.12.1');
    await until(() => !!updateButton());
    expect(norm(card().querySelector('[data-update-offer]')?.textContent)).toContain('Update auf 2026.12.2 verfügbar');
    expect(norm(updateButton()?.textContent)).toBe('Zum Update');
    const dialog = await openUpdate();
    expect(norm(dialog.querySelector('[data-versions]')?.textContent)).toBe('Version 2026.12.1 → 2026.12.2');

    unmountAll();
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [plain({ update_available: false })] })] }, [{ ...IMKEREI, version: '' }]));
    await open();
    expect(card().querySelector('[data-version]')).toBeNull();
    unmountAll();
  });

  it('says the update in English too', async () => {
    setup(routes());
    await open({ language: 'en' });
    await until(() => !!updateButton());
    expect(norm(card().querySelector('[data-version]')?.textContent)).toBe('Version 2026.10.0');
    expect(norm(card().querySelector('[data-update-offer]')?.textContent)).toContain('Update to 2026.11.0 available');
    unmountAll();
  });

  it('shows the version and the button only with update_available and the right', async () => {
    setup(routes());
    await open();
    await until(() => !!updateButton());
    expect(card().querySelector('[data-update-offer]')?.textContent).toContain('Update auf 2026.11.0 verfügbar');
    expect(norm(updateButton()?.textContent)).toBe('Zum Update');
    expect(updateButton()?.hasAttribute('aria-disabled')).toBe(false);
    // After the name of the module, the tooltip: what follows the click.
    const ids = updateButton()!.getAttribute('aria-describedby')!.split(' ');
    expect(document.getElementById(ids[1]!)?.textContent).toBe('Vorher siehst du die Änderungen. Eine Woche lang kannst du zurücksetzen.');

    unmountAll();
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [plain({ update_available: false })] })] }));
    await open();
    expect(updateButton()).toBeNull();
    expect(card().querySelector('[data-update-offer]')).toBeNull();

    unmountAll();
    const mock = setup(routes(), rightsOnly('core.system.read'));
    // Without the right the catalog is never read: the card itself is the loaded state.
    await open({ catalog: false });
    expect(updateButton()).toBeNull();
    expect(calls(mock)).not.toContain(CATALOG);
  });

  it('is locked while a job runs or an update is unfinished', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup(routes({ [JOBS]: [() => jsonResponse({ jobs: [job({ action: 'backup' })] })] }));
    await open();
    await until(() => updateButton()?.getAttribute('aria-disabled') === 'true');
    expect(updateButton()?.getAttribute('aria-describedby')).toBe(
      `${card().getAttribute('aria-labelledby')} ${card().querySelector('[data-locked="job"]')?.id}`,
    );
    expect(updateButton()?.nextElementSibling?.textContent).toBe(card().querySelector('[data-locked="job"]')?.textContent);
    // A locked button opens nothing in its click: the dialog would stand right after it.
    await click(updateButton());
    expect(openDialog()).toBeUndefined();

    for (const update of ['updating', 'restore_pending']) {
      unmountAll();
      setup(routes({}, [{ ...IMKEREI, update }]));
      await open();
      await until(() => updateButton()?.getAttribute('aria-disabled') === 'true');
      expect(card().querySelector('[data-locked]')?.textContent).toContain('Aktualisieren');
      await click(updateButton());
      expect(openDialog()).toBeUndefined();
    }
  });
});

describe('the update dialog', () => {
  it('compares old and new in everyday words', async () => {
    setup(routes());
    await open();
    const dialog = await openUpdate();
    expect(dialog.querySelector('h2')?.textContent).toBe('Imkerei aktualisieren');
    await until(() => document.activeElement === dialog.querySelector('h2'));
    expect(dialog.querySelector('[data-versions]')?.textContent).toBe('Version 2026.10.0 → 2026.11.0');
    expect(dialog.textContent).toContain('startet Imkerei kurz neu');
    expect(dialog.textContent).toContain('sichert VereinOS sie vorher');
    const gains = [...dialog.querySelectorAll('[data-permissions="gains"] li')].map((li) => norm(li.textContent));
    expect(gains).toEqual(['E-Mails senden', 'Ein weiteres Recht (unter „Details“)']);
    expect(dialog.querySelector('[data-permissions="gains"] code')).toBeNull();
    const ids = dialog.querySelector<HTMLDetailsElement>('details[data-permission-ids="gains"]')!;
    expect(ids.open).toBe(false);
    expect(ids.textContent).toContain('imkerei.unbekannt');
    const losses = [...dialog.querySelectorAll('[data-permissions="losses"] li')].map((li) => norm(li.textContent));
    expect(losses).toEqual(['KI nutzen (pseudonymisiert)']);
    expect(dialog.querySelector('[data-change="egress"]')?.textContent).toBe('Darf künftig ins Internet und ins eigene Netz.');
    expect(dialog.querySelector('[data-change="egress"] svg')).not.toBeNull();
    expect(norm(dialog.querySelector('[data-change="ingress"]')?.textContent)).toBe('Adresse der eigenen Oberfläche: / → /app');
    expect(dialog.querySelector('[data-change="provides"]')?.textContent).toContain('Kacheln');
    const images = [...dialog.querySelectorAll('[data-change="image"] code')].map((c) => c.textContent);
    expect(images).toEqual([IMAGE, `${IMAGE}-neu`]);
    // Image names are text, never links.
    expect(dialog.querySelector('[data-change="image"] a')).toBeNull();
    expect(dialog.querySelector('a[href="/hilfe/module#aktualisieren"]')).not.toBeNull();
    expect(norm(dialog.querySelector('[data-update-submit]')?.textContent)).toBe('Zustimmen und aktualisieren');
    expect(button(dialog, 'Später')).toBeDefined();
    expect(button(dialog, 'Jetzt nicht')).toBeDefined();
  });

  it('names the publisher, and for one not from VereinOS warns briefly and sends it with the update', async () => {
    let posted: RequestInit | undefined;
    setup(routes());
    await open();
    let dialog = await openUpdate();
    expect(norm(dialog.querySelector('[data-publisher]')?.textContent)).toBe('Herausgeber: VereinOS');
    expect(dialog.querySelector('[data-third-party-warning]')).toBeNull();

    unmountAll();
    setup(
      routes({
        [CATALOG]: [() => jsonResponse({ modules: [offer({ publisher: 'acme' })] })],
        'POST /api/v1/modules/imkerei/update': [
          (init) => {
            posted = init;
            return jsonResponse({ job: job() }, 202);
          },
        ],
      }),
    );
    await open();
    dialog = await openUpdate();
    expect(norm(dialog.querySelector('[data-publisher]')?.textContent)).toBe('Herausgeber: acme Nicht von VereinOS');
    const warning = dialog.querySelector('[data-third-party-warning]');
    expect(norm(warning?.textContent)).toContain(
      'Dieses Modul stammt nicht von VereinOS, sondern von acme. VereinOS hat auch diese Version nicht geprüft.',
    );
    expect(warning?.querySelector('a')?.getAttribute('href')).toBe('/hilfe/module-anbieter#nicht-von-vereinos');
    await click(dialog.querySelector('[data-update-submit]'));
    await until(() => posted !== undefined);
    expect(JSON.parse(String(posted?.body))).toMatchObject({ version: '2026.11.0', manifest_sha256: SHA, publisher: 'acme' });
  });

  it('says when nothing that needs consent changes, and names a lost internet access and an internal change of the surface', async () => {
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [plain()] })] }));
    await open();
    let dialog = await openUpdate();
    expect(dialog.querySelector('[data-changes="none"]')?.textContent).toBe('Rechte und Netzzugang bleiben gleich.');
    expect(norm(dialog.querySelector('[data-update-submit]')?.textContent)).toBe('Jetzt aktualisieren');

    unmountAll();
    const other = plain({
      consent: ['egress', 'ingress'],
      previous: { ...offer().previous, egress: true, permissions: ['core.members.read', 'core.ai.use'] },
    });
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [other] })] }));
    await open();
    dialog = await openUpdate();
    expect(dialog.querySelector('[data-change="egress"]')?.textContent).toBe('Darf nicht mehr ins Internet oder ins eigene Netz.');
    expect(dialog.querySelector('[data-change="ingress"]')?.textContent).toBe('Die interne Verbindung zur eigenen Oberfläche ändert sich.');
  });

  it('names the addresses the surface newly loads from in the browser, and those it drops', async () => {
    const withOrigins = plain({
      consent: ['browser_origins'],
      browser_origins: ['https://nominatim.openstreetmap.org', 'https://tiles.example.org'],
      previous: { ...plain().previous, browser_origins: ['https://tile.openstreetmap.org', 'https://nominatim.openstreetmap.org'] },
    });
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [withOrigins] })] }));
    await open();
    let dialog = await openUpdate();
    let change = dialog.querySelector('[data-change="browser_origins"]')!;
    expect(norm(change.querySelector('[data-origins="added"]')?.previousElementSibling?.textContent)).toBe(
      'Die Oberfläche lädt im Browser künftig auch Inhalte von:',
    );
    const list = (data: string) => [...change.querySelectorAll(`[data-origins="${data}"] code`)].map((c) => c.textContent);
    expect(list('added')).toEqual(['https://tiles.example.org']);
    expect(list('removed')).toEqual(['https://tile.openstreetmap.org']);
    // Addresses are text to agree to, never links, never translated.
    expect(change.querySelector('a')).toBeNull();
    expect([...change.querySelectorAll('code')].every((c) => c.getAttribute('translate') === 'no')).toBe(true);
    // Only new addresses say what they learn.
    expect(change.querySelectorAll('[data-origins-privacy]')).toHaveLength(1);
    expect(norm(change.querySelector('[data-origins-privacy]')?.textContent)).toContain('IP-Adresse oder Suchbegriffe');
    expect(norm(dialog.querySelector('[data-update-submit]')?.textContent)).toBe('Zustimmen und aktualisieren');

    unmountAll();
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [withOrigins] })] }));
    await open({ language: 'en' });
    dialog = await openUpdate();
    change = dialog.querySelector('[data-change="browser_origins"]')!;
    expect(norm(change.textContent)).toContain('From now on the interface also loads content in the browser from:');
    expect(norm(change.textContent)).toContain('From now on the interface no longer loads content from:');
  });

  it('explains an update that is not possible and offers no button to start it', async () => {
    const mock = setup(
      routes({
        [CATALOG]: [() => jsonResponse({ modules: [plain({ consent: ['database', 'ingress'], unsupported: ['database', 'ingress'] })] })],
      }),
    );
    await open();
    const dialog = await openUpdate();
    expect([...dialog.querySelectorAll('[data-unsupported-kind]')].map((li) => li.getAttribute('data-unsupported-kind'))).toEqual([
      'database',
      'ingress',
    ]);
    expect(dialog.textContent).toContain('andere Datenbank');
    expect(dialog.querySelector('[data-update-submit]')).toBeNull();
    expect(button(dialog, 'Später')).toBeUndefined();
    expect(button(dialog, 'Jetzt nicht')).not.toBeUndefined();
    expect(dialog.querySelector('a[href="/hilfe/module#aktualisieren"]')).not.toBeNull();
    await click(button(dialog, 'Schließen')!);
    await closed();
    expect(card().querySelector('[data-update-offer]')).not.toBeNull();
    expect(calls(mock)).not.toContain(UPDATE);
  });

  it('"Not now" also puts aside an update that is not possible', async () => {
    const mock = setup(
      routes({
        [CATALOG]: [() => jsonResponse({ modules: [plain({ consent: ['database'], unsupported: ['database'] })] })],
      }),
    );
    await open();
    const dialog = await openUpdate();
    await click(button(dialog, 'Jetzt nicht')!);
    await closed();
    expect(card().querySelector('[data-update-offer]')).toBeNull();
    expect(window.localStorage.getItem('vos.moduleUpdate.dismissed.imkerei')).toBe('2026.11.0');
    await until(() => document.activeElement === card().querySelector('[data-menu]'));
    expect(calls(mock)).not.toContain(UPDATE);
  });

  it('lets every button of the dialog wrap its label on a narrow screen', async () => {
    setup(routes());
    await open();
    let dialog = await openUpdate();
    for (const b of dialog.querySelectorAll('button[data-later], button[data-not-now], button[data-update-submit]')) {
      expect(b.className).toContain('whitespace-normal');
    }
    await click(button(dialog, 'Später')!);
    await closed();
    unmountAll();
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [plain({ consent: ['database'], unsupported: ['database'] })] })] }));
    await open();
    dialog = await openUpdate();
    const buttons = dialog.querySelectorAll('button[data-not-now], button[data-close]');
    expect(buttons).toHaveLength(2);
    for (const b of buttons) expect(b.className).toContain('whitespace-normal');
  });

  it('"Later" keeps the hint, "Not now" hides it for this version and the menu starts the dialog again', async () => {
    setup(routes());
    await open();
    let dialog = await openUpdate();
    await click(button(dialog, 'Später')!);
    await closed();
    expect(card().querySelector('[data-update-offer]')).not.toBeNull();
    await until(() => document.activeElement === updateButton());
    expect(window.localStorage.getItem('vos.moduleUpdate.dismissed.imkerei')).toBeNull();

    dialog = await openUpdate();
    await click(button(dialog, 'Jetzt nicht')!);
    await closed();
    expect(card().querySelector('[data-update-offer]')).toBeNull();
    expect(window.localStorage.getItem('vos.moduleUpdate.dismissed.imkerei')).toBe('2026.11.0');
    const menu = card().querySelector<HTMLButtonElement>('[data-menu]')!;
    await until(() => document.activeElement === menu);

    await click(menu);
    const item = card().querySelector<HTMLButtonElement>('[data-menu-item="update"]')!;
    expect(norm(item.textContent)).toBe('Auf 2026.11.0 aktualisieren');
    await click(item);
    expect((await eventually(() => need(openDialog(), 'open dialog'))).querySelector('h2')?.textContent).toBe('Imkerei aktualisieren');

    // After a reload of the page the version stays put aside.
    unmountAll();
    setup(routes());
    await open();
    expect(card().querySelector('[data-update-offer]')).toBeNull();
    await click(card().querySelector('[data-menu]'));
    expect(card().querySelector('[data-menu-item="update"]')).not.toBeNull();

    // A newer version shows the hint again.
    unmountAll();
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [offer({ version: '2026.11.1' })] })] }));
    await open();
    expect(card().querySelector('[data-update-offer]')?.textContent).toContain('Update auf 2026.11.1 verfügbar');
  });

  it('moves between the items of the menu with the arrow keys', async () => {
    window.localStorage.setItem('vos.moduleUpdate.dismissed.imkerei', '2026.11.0');
    setup(routes());
    await open();
    await click(card().querySelector('[data-menu]'));
    const items = [...card().querySelectorAll<HTMLElement>('[role="menuitem"]')];
    expect(items.map((i) => i.getAttribute('data-menu-item'))).toEqual(['details', 'backup', 'stop', 'update', 'remove']);
    expect(document.activeElement).toBe(items[0]);
    await act(async () => {
      items[0]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    });
    expect(document.activeElement).toBe(items[1]);
    await act(async () => {
      items[1]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }));
    });
    expect(document.activeElement).toBe(items[0]);
    await act(async () => {
      items[0]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }));
    });
    expect(document.activeElement).toBe(items[4]);
  });

  it('sends exactly the version, hash and consent shown, then shows progress and outcome and reads the catalog again', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const bodies: unknown[] = [];
    const mock = setup(
      routes({
        [OVERVIEW]: [
          () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] }),
          () => jsonResponse({ supervisor: 'ok', modules: [{ ...IMKEREI, version: '2026.11.0' }] }),
        ],
        [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [job({ state: 'succeeded', finished_at: '2026-11-12T09:01:00Z' })] })],
        [CATALOG]: [
          () => jsonResponse({ modules: [offer({ consent: ['permissions', 'egress'] })] }),
          () => jsonResponse({ modules: [plain({ version: '2026.11.0', installed_version: '2026.11.0', update_available: false })] }),
        ],
        [UPDATE]: [
          (init) => {
            bodies.push(JSON.parse(String(init?.body)));
            return jsonResponse({ job: job() }, 202);
          },
        ],
      }),
    );
    await open();
    const dialog = await openUpdate();
    await click(dialog.querySelector('[data-update-submit]'));
    const progress = await eventually(() => need(main().querySelector<HTMLElement>('[data-job="running"]'), 'progress'));
    expect(bodies).toEqual([{ version: '2026.11.0', manifest_sha256: SHA, publisher: 'vereinos', consent: ['permissions', 'egress'] }]);
    expect(openDialog()).toBeUndefined();
    expect(progress.textContent).toContain('Imkerei wird aktualisiert …');
    expect(document.activeElement).toBe(progress);
    expect(updateButton()?.getAttribute('aria-disabled')).toBe('true');

    await tick();
    const outcome = await eventually(() => need(main().querySelector('[data-outcome="succeeded"]'), 'outcome'));
    expect(outcome.textContent).toContain('Imkerei ist aktualisiert.');
    // The catalog is read again; the offer goes once it is in.
    await until(() => calls(mock).filter((c) => c === CATALOG).length === 2 && updateButton() === null);
    expect(calls(mock).filter((c) => c === CATALOG)).toHaveLength(2);
    expect(updateButton()).toBeNull();
  });

  it('keeps the dialog open when the confirmation is cancelled', async () => {
    const mock = setup(routes({ [UPDATE]: [() => jsonResponse({ error: 'reauth_required' }, 403)] }));
    await open();
    await openUpdate();
    await click(openDialog()!.querySelector('[data-update-submit]'));
    const reauth = await eventually(() => need(openDialog()?.querySelector('h2')?.textContent === 'Bitte bestätigen' ? openDialog() : null, 'reauth dialog'));
    await click(button(reauth, 'Abbrechen')!);
    const dialog = await eventually(() => need(openDialog()?.querySelector('h2')?.textContent === 'Imkerei aktualisieren' ? openDialog() : null, 'update dialog'));
    expect(dialog.querySelector('[data-update-error]')?.textContent).toBe('');
    expect(calls(mock).filter((c) => c === UPDATE)).toHaveLength(1);
    expect(main().querySelector('[data-job]')).toBeNull();
  });

  it.each([
    ['not_newer', 'Diese Version ist schon installiert. Lade die Seite neu, um den aktuellen Stand zu sehen.'],
    ['busy', 'Die Modulverwaltung arbeitet gerade an einem anderen Modul. Warte, bis sie fertig ist.'],
    ['not_installed', 'Das Modul ist nicht mehr installiert. Lade die Seite neu.'],
    ['update_unsupported', 'Die neue Version braucht eine andere Datenbank. Das kann ein Update nicht; die installierte Version bleibt, wie sie ist.'],
  ])('shows 409 %s in the dialog below its buttons, with the focus', async (code, text) => {
    const mock = setup(routes({ [UPDATE]: [() => jsonResponse({ error: code }, 409)] }));
    await open();
    const dialog = await openUpdate();
    const submit = dialog.querySelector<HTMLButtonElement>('[data-update-submit]')!;
    await click(submit);
    const error = dialog.querySelector<HTMLElement>('[data-update-error]')!;
    await until(() => error.textContent !== '' && document.activeElement === error);
    expect(error.textContent).toBe(text);
    expect(document.activeElement).toBe(error);
    expect(submit.getAttribute('aria-describedby')).toBe(error.id);
    expect(openDialog()).toBe(dialog);
    expect(calls(mock).filter((c) => c === CATALOG)).toHaveLength(1);
  });

  it('reads the catalog again after catalog_differs and shows the error with the new details', async () => {
    const bodies: unknown[] = [];
    const mock = setup(
      routes({
        [CATALOG]: [
          () => jsonResponse({ modules: [offer()] }),
          () => jsonResponse({ modules: [offer({ version: '2026.11.1', manifest_sha256: 'e'.repeat(64), consent: ['permissions'] })] }),
        ],
        [UPDATE]: [
          (init) => {
            bodies.push(JSON.parse(String(init?.body)));
            return bodies.length === 1 ? jsonResponse({ error: 'catalog_differs' }, 409) : jsonResponse({ job: job() }, 202);
          },
        ],
      }),
    );
    await open();
    const dialog = await openUpdate();
    await click(dialog.querySelector('[data-update-submit]'));
    await until(() => dialog.querySelector('[data-versions]')?.textContent === 'Version 2026.10.0 → 2026.11.1' && dialog.querySelector('[data-update-error]')?.textContent !== '');
    expect(dialog.querySelector('[data-update-error]')?.textContent).toBe(
      'Der Katalog hat sich inzwischen geändert. Die Angaben sind neu geladen. Prüfe sie und versuche es noch einmal.',
    );
    expect(calls(mock).filter((c) => c === CATALOG)).toHaveLength(2);
    expect(dialog.querySelector('[data-versions]')?.textContent).toBe('Version 2026.10.0 → 2026.11.1');
    expect(dialog.querySelector('[data-change="egress"]')).toBeNull();

    await click(dialog.querySelector('[data-update-submit]'));
    await until(() => bodies.length === 2);
    expect(bodies.at(-1)).toEqual({ version: '2026.11.1', manifest_sha256: 'e'.repeat(64), publisher: 'vereinos', consent: ['permissions'] });
  });

  it('says so when the catalog no longer offers the update', async () => {
    setup(
      routes({
        [CATALOG]: [() => jsonResponse({ modules: [offer()] }), () => jsonResponse({ modules: [plain({ update_available: false })] })],
        [UPDATE]: [() => jsonResponse({ error: 'catalog_differs' }, 409)],
      }),
    );
    await open();
    const dialog = await openUpdate();
    await click(dialog.querySelector('[data-update-submit]'));
    await until(() => dialog.querySelector('[data-update-gone]') !== null);
    expect(dialog.querySelector('[data-update-submit]')).toBeNull();
    expect(dialog.querySelector('[data-update-error]')?.textContent).not.toBe('');
    expect(document.activeElement).toBe(dialog.querySelector('[data-update-error]'));
  });
});

describe('the key file of the backups', () => {
  const overview = (backupKey?: string) => [() => jsonResponse({ supervisor: 'ok', backup_key: backupKey, modules: [IMKEREI] })];

  it.each([
    ['missing', 'sudo vos-core backup keygen'],
    ['unreadable', 'sudo chmod 644 /etc/vereinos/backup-recipients.txt'],
    ['invalid', '/etc/vereinos/backup-recipients.txt'],
  ])('warns before the update when it is %s and keeps the button', async (state, command) => {
    setup(routes({ [OVERVIEW]: overview(state) }));
    await open();
    const dialog = await openUpdate();
    const hint = dialog.querySelector<HTMLElement>(`[data-backup-key="${state}"]`);
    expect(hint?.textContent).toContain(command);
    expect(hint?.querySelector('a')?.getAttribute('href')).toContain('backup');
    const submit = dialog.querySelector('[data-update-submit]');
    expect(submit).not.toBeNull();
    expect(submit?.getAttribute('aria-disabled')).toBeNull();
  });

  it.each([
    ['ok', 'ok', offer()],
    ['unknown', undefined, offer()],
    ['a module without data of its own', 'missing', offer({ database: '' })],
  ])('says nothing with %s', async (_, state, entry) => {
    setup(routes({ [OVERVIEW]: overview(state), [CATALOG]: [() => jsonResponse({ modules: [entry] })] }));
    await open();
    const dialog = await openUpdate();
    expect(dialog.querySelector('[data-backup-key]')).toBeNull();
  });

  it('shows the text of recipients_unreadable for a failed update, not a server error', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup(
      routes({
        [JOBS]: [
          () => jsonResponse({ jobs: [] }),
          () => jsonResponse({ jobs: [job({ state: 'failed', code: 'recipients_unreadable', finished_at: '2026-11-12T09:01:00Z' })] }),
        ],
        [UPDATE]: [() => jsonResponse({ job: job() }, 202)],
      }),
    );
    await open();
    const dialog = await openUpdate();
    await click(dialog.querySelector('[data-update-submit]'));
    await eventually(() => need(main().querySelector('[data-job="running"]'), 'progress'));
    await tick();
    const outcome = await eventually(() => need(main().querySelector<HTMLElement>('[data-outcome="failed"]'), 'outcome'));
    expect(outcome?.textContent).toContain('sudo chmod 644 /etc/vereinos/backup-recipients.txt');
    expect(outcome?.textContent).not.toContain('Fehler auf dem Server');
    expect(outcome?.querySelector('a')?.textContent).toContain('So wird der Schlüssel angelegt');
  });
});

describe.each(['de', 'en'] as const)('update translations in %s', (language) => {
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
    ['every change', offer()],
    ['no change', plain()],
    ['an update that is not possible', plain({ consent: ['database', 'ingress'], unsupported: ['database', 'ingress'] })],
  ])('renders the card and the dialog with %s without missing keys', async (_, entry) => {
    setup(
      routes({
        [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', backup_key: 'missing', modules: [IMKEREI] })],
        [CATALOG]: [() => jsonResponse({ modules: [entry] })],
        [UPDATE]: [() => jsonResponse({ error: 'not_newer' }, 409)],
      }),
    );
    await open({ language, i18nOptions });
    const dialog = await openUpdate();
    const submit = dialog.querySelector('[data-update-submit]');
    if (submit) {
      await click(submit);
      await until(() => dialog.querySelector('[data-update-error]')?.textContent !== '');
    }
    window.localStorage.setItem('vos.moduleUpdate.dismissed.imkerei', String(entry.version));
    unmountAll();
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [entry] })] }));
    await open({ language, i18nOptions });
    await click(card().querySelector('[data-menu]'));
    expect(card().querySelector('[data-menu-item="update"]')).not.toBeNull();
    expect(missing).toEqual([]);
  });
});

describe('the tick for postal addresses in the update dialog', () => {
  const ADDRESS = 'core.register.address';
  const withAddress = (over: Record<string, unknown> = {}) =>
    plain({
      permissions: ['core.members.read', 'core.ai.use', 'core.register.read', ADDRESS],
      consent: ['permissions'],
      ...over,
    });

  it('waits for the tick, then sends address_consent', async () => {
    const bodies: unknown[] = [];
    setup(
      routes({
        [CATALOG]: [() => jsonResponse({ modules: [withAddress()] })],
        [UPDATE]: [
          (init) => {
            bodies.push(JSON.parse(String(init?.body)));
            return jsonResponse({ job: job() }, 202);
          },
        ],
      }),
    );
    await open();
    const dialog = await openUpdate();
    const box = dialog.querySelector<HTMLElement>('[data-address-consent]')!;
    expect(norm(box.textContent)).toContain('Anschriften von Mitgliedern lesen: Straße, PLZ, Ort und Land einzelner Mitglieder');
    expect(norm(box.textContent)).toContain('Ich erlaube diesem Modul, Anschriften von Mitgliedern zu lesen.');
    // The box says it; the list of new rights does not repeat it.
    const gains = [...dialog.querySelectorAll('[data-permissions="gains"] li')].map((li) => norm(li.textContent));
    expect(gains).toEqual(['Mitgliederregister lesen: Namen, Ein-/Austritt und Mitgliedsnummer aller Mitglieder']);
    const submit = dialog.querySelector<HTMLButtonElement>('[data-update-submit]')!;
    expect(submit.getAttribute('aria-disabled')).toBe('true');
    const waiting = dialog.querySelector<HTMLElement>('[data-address-consent-waiting]')!;
    expect(waiting.textContent).toBe('Bitte zuerst das Häkchen setzen.');
    expect(submit.getAttribute('aria-describedby')).toBe(waiting.id);
    expect(box.querySelector('p')?.textContent).toBe('Neu in dieser Version:');
    // Refused in the click; the single body below (with address_consent) shows nothing went out here.
    await click(submit);
    expect(bodies).toEqual([]);

    await click(box.querySelector('input[type="checkbox"]'));
    expect(submit.hasAttribute('aria-disabled')).toBe(false);
    await click(submit);
    await until(() => bodies.length === 1);
    expect(bodies).toEqual([
      { version: '2026.11.0', manifest_sha256: SHA, publisher: 'vereinos', consent: ['permissions'], address_consent: true },
    ]);
  });

  it('asks nothing when the module may read addresses already', async () => {
    const bodies: unknown[] = [];
    setup(
      routes({
        [CATALOG]: [() => jsonResponse({ modules: [withAddress({ address_consented: true })] })],
        [UPDATE]: [
          (init) => {
            bodies.push(JSON.parse(String(init?.body)));
            return jsonResponse({ job: job() }, 202);
          },
        ],
      }),
    );
    await open();
    const dialog = await openUpdate();
    expect(dialog.querySelector('[data-address-consent]')).toBeNull();
    await click(dialog.querySelector('[data-update-submit]'));
    await until(() => bodies.length === 1);
    expect(bodies).toEqual([{ version: '2026.11.0', manifest_sha256: SHA, publisher: 'vereinos', consent: ['permissions'] }]);
  });

  it('has the texts in English', async () => {
    setup(routes({ [CATALOG]: [() => jsonResponse({ modules: [withAddress()] })] }));
    await open({ language: 'en' });
    const dialog = await openUpdate();
    const box = dialog.querySelector<HTMLElement>('[data-address-consent]')!;
    expect(norm(box.textContent)).toContain('Read postal addresses of members: street, postal code, city and country');
    expect(norm(box.textContent)).toContain('I allow this module to read postal addresses of members.');
  });
});
