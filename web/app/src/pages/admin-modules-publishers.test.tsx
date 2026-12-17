import { act } from 'react';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { allCalls, calls, click, flush, jsonResponse, renderApp, rightsOnly, stubApi, unmountAll, until, warmUp } from '@/test/render';
import { PHONE, setDevice } from '@/test/media';
import { stubWebAuthn } from '@/test/webauthn';

// Verwaltung → Module → Anbieter: the list, the assistant "Anbieter
// hinzufügen" and "Abo beenden" (docs/hilfe/de/module-anbieter.md#abonnieren).
const PATH = '/verwaltung/module?tab=publishers';
const PUBLISHERS = '/api/v1/modules/publishers';
const KEY = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8g';
const GROUPS = 'SHA256: mKqU +0K8 OhKm A8bB Qi9R z0Q5 l7/g 160h IP+r JYST Nj4';
const URL_ = 'https://katalog.imkerbund.example/catalog.json';
const CATALOG = 'GET /api/v1/modules/catalog';
const REFRESH = `POST ${PUBLISHERS}/refresh`;

/** A module of imkerbund that is not installed yet: "Hinzufügen (1)". */
const OFFER = {
  id: 'waben',
  name: { de: 'Waben', en: 'Combs' },
  version: '2026.12.0',
  database: 'postgres',
  egress: false,
  ingress: true,
  resources: { memory_mb: 128, cpu: 1 },
  permissions: [],
  installed: false,
  publisher: 'imkerbund',
  manifest_sha256: 'c'.repeat(64),
  installed_version: '',
  update_available: false,
  consent: [],
  image: 'katalog.imkerbund.example/waben',
  ingress_path: '/',
  unsupported: [],
  previous: null,
  role_hints: [],
};

const STOCK = {
  id: 'stock',
  name: { de: 'Stockkarte', en: 'Hive card' },
  version: '2026.11.0',
  managed: true,
  installed_at: '2026-11-23T10:00:00Z',
  state: 'running',
  sign_in: false,
  url: null,
  disturbed: false,
  resources: { memory_limit_mb: 128, cpu_limit: 1, memory_used_bytes: 0, cpu_percent: 0 },
};

const imkerbund = (over: Record<string, unknown> = {}) => ({
  publisher: 'imkerbund',
  source: 'browser',
  url: URL_,
  fingerprint: 'SHA256:mKqU+0K8OhKmA8bBQi9Rz0Q5l7/g160hIP+rJYSTNj4',
  issued: '2026-12-01T00:00:00Z',
  last_fetch_at: '2026-12-06T03:00:00Z',
  last_fetch_result: 'ok',
  modules: [{ id: 'stock', name: { de: 'Stockkarte', en: 'Hive card' } }],
  ...over,
});
const SERVER = {
  publisher: 'acme',
  source: 'server',
  url: '',
  fingerprint: 'SHA256:abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ',
  issued: null,
  last_fetch_at: null,
  last_fetch_result: '',
  modules: [],
};

type Route = (init?: RequestInit) => Response | Promise<Response>;

function setup(routes: Record<string, Route> = {}, list: unknown[] = [imkerbund(), SERVER], rights?: unknown) {
  return stubApi({
    rights,
    routes: {
      'GET /api/v1/modules': () => jsonResponse({ supervisor: 'ok', modules: [STOCK] }),
      'GET /api/v1/modules/catalog': () => jsonResponse({ modules: [] }),
      'GET /api/v1/modules/jobs': () => jsonResponse({ jobs: [] }),
      [`GET ${PUBLISHERS}`]: () => jsonResponse({ publishers: list }),
      ...routes,
    },
  });
}

const main = () => document.querySelector('main')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].find((e) => e.open);
  if (!d) throw new Error('no open dialog');
  return d;
}
/** The open dialog titled title, above the one that asked for it. */
function titled(title: string): HTMLDialogElement | undefined {
  return [...document.querySelectorAll('dialog')].find((e) => e.open && e.querySelector('h2')?.textContent === title);
}
const noDialog = () => ![...document.querySelectorAll('dialog')].some((e) => e.open);
function button(root: ParentNode, text: string): HTMLElement {
  const b = [...root.querySelectorAll('button, a')].find((e) => norm(e.textContent) === text);
  if (!b) throw new Error(`no button "${text}" in ${root.textContent}`);
  return b as HTMLElement;
}
async function type(field: HTMLInputElement | HTMLTextAreaElement, value: string) {
  await act(async () => {
    const proto = field instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(field, value);
    field.dispatchEvent(new Event('input', { bubbles: true }));
  });
}
const field = (name: string) => openDialog().querySelector<HTMLInputElement | HTMLTextAreaElement>(`[name="${name}"]`)!;
const step = () => openDialog().querySelector('[data-wizard-step]')?.getAttribute('data-wizard-step');

async function open(path = PATH) {
  const app = await renderApp({ path });
  await until(() => document.querySelector('main [data-publishers="ready"], main [data-publishers="error"]') !== null);
  return app;
}

/** Opens the assistant and fills step 2. */
async function toConfirm(name = 'neu-bund') {
  await click(main().querySelector('[data-add-publisher]'));
  expect(step()).toBe('explain');
  await click(button(openDialog(), 'Weiter'));
  expect(step()).toBe('details');
  await type(field('publisher'), name);
  await type(field('url'), URL_);
  await type(field('key'), `${KEY} imker@example`);
  await until(() => openDialog().querySelector('[data-wizard-fingerprint]') !== null);
  await act(async () => openDialog().querySelector('form')!.requestSubmit());
  expect(step()).toBe('confirm');
}

describe('publishers of modules', () => {
  beforeAll(() => warmUp(PATH));

  it('lists each publisher with address, fingerprint, last fetch and modules; one on the server has no end', async () => {
    setup();
    await open();
    const tab = main().querySelector('[role="tab"][aria-selected="true"]');
    expect(norm(tab?.textContent)).toBe('Anbieter');
    const bund = main().querySelector('[data-publisher-entry="imkerbund"]')!;
    expect(norm(bund.textContent)).toContain(URL_);
    expect(bund.querySelector('[data-fingerprint]')?.textContent).toBe(GROUPS);
    expect(bund.querySelector('[data-last-fetch="ok"]')?.textContent).toContain('Katalog geholt');
    expect(norm(bund.textContent)).toContain('1 Modul');
    expect(bund.querySelector('[data-end-subscription]')).not.toBeNull();
    const endTip = document.getElementById(bund.querySelector('[data-end-subscription]')!.getAttribute('aria-describedby')!);
    expect(endTip?.textContent).toBe('Keine neuen Module und Updates mehr. Installierte laufen weiter, neu abonnieren geht.');

    const acme = main().querySelector('[data-publisher-entry="acme"]')!;
    expect(acme.querySelector('[data-server-managed]')?.textContent).toContain('Auf dem Server eingetragen');
    expect(acme.querySelector('[data-end-subscription]')).toBeNull();
    expect(acme.querySelector('[data-last-fetch]')).toBeNull();
  });

  it('shows the tab only to those who manage modules', async () => {
    setup({}, [], rightsOnly('core.system.read'));
    await renderApp({ path: PATH });
    await until(() => document.querySelector('main [role="tab"]') !== null);
    expect([...main().querySelectorAll('[role="tab"]')].map((t) => t.getAttribute('data-tab'))).not.toContain('publishers');
    expect(main().querySelector('[role="tab"][aria-selected="true"]')?.getAttribute('data-tab')).toBe('installed');
    expect(main().querySelector('[data-publishers]')).toBeNull();
  });

  it('explains, keeps what was typed on "Später" across a reload and forgets it on "Jetzt nicht"', async () => {
    const mock = setup();
    await open();
    await click(main().querySelector('[data-add-publisher]'));
    const explain = openDialog();
    expect(explain.querySelector('h2')?.textContent).toBe('Anbieter hinzufügen');
    const text = norm(explain.textContent);
    expect(text).toContain('fremde Programme');
    expect(text).toContain('prüft den Anbieter und seine Module nicht');
    expect(text).toContain('Rechte, denen du beim Hinzufügen zustimmst');
    expect(text).toContain('sieht die Adresse eures Servers');
    const items = [...(explain.querySelector('[data-wizard-step="explain"]')?.querySelectorAll('li') ?? [])].map((li) => norm(li.textContent));
    const privacy = items.findIndex((item) => item.includes('Für die Daten eurer Mitglieder bleibt euer Verein verantwortlich'));
    expect(privacy).toBeGreaterThan(-1);
    expect(items[privacy]).toContain('Bekommt der Anbieter solche Daten');
    expect(items[privacy]).toContain('Vertrag zur Auftragsverarbeitung (Art. 28 DSGVO)');
    expect(items[privacy]).toContain('Fragt ihn danach.');
    expect(items[privacy - 1]).toContain('Rechte, denen du beim Hinzufügen zustimmst');
    expect(explain.querySelector('[data-wizard-later]')).not.toBeNull();
    expect(explain.querySelector('[data-wizard-not-now]')).not.toBeNull();

    await click(button(openDialog(), 'Weiter'));
    await type(field('publisher'), 'neu-bund');
    await type(field('url'), URL_);
    await click(openDialog().querySelector('[data-wizard-later]'));
    expect(noDialog()).toBe(true);

    // The page is opened again later: the assistant goes on where it was.
    unmountAll();
    await open();
    expect(main().querySelector('[data-add-publisher]')).toBeNull();
    expect(norm(main().querySelector('[data-wizard-resume]')?.textContent)).toContain('den Anbieter „neu-bund“ hinzuzufügen');
    await click(main().querySelector('[data-wizard-continue]'));
    expect(step()).toBe('details');
    expect(field('publisher').value).toBe('neu-bund');
    expect(field('url').value).toBe(URL_);

    await click(openDialog().querySelector('[data-wizard-not-now]'));
    expect(noDialog()).toBe(true);
    expect(main().querySelector('[data-wizard-resume]')).toBeNull();
    unmountAll();
    await open();
    expect(main().querySelector('[data-wizard-resume]')).toBeNull();
    await click(main().querySelector('[data-add-publisher]'));
    expect(step()).toBe('explain');
    await click(button(openDialog(), 'Weiter'));
    expect(field('publisher').value).toBe('');
    expect(calls(mock).filter((c) => c.startsWith('POST'))).toEqual([]);
  });

  it('checks the fields and shows the fingerprint in groups of four with the hint to compare', async () => {
    setup();
    await open();
    await click(main().querySelector('[data-add-publisher]'));
    await click(button(openDialog(), 'Weiter'));
    await type(field('publisher'), 'vereinos-x');
    await type(field('url'), 'http://katalog.example/c.json');
    await type(field('key'), 'ssh-rsa AAAA');
    await act(async () => openDialog().querySelector('form')!.requestSubmit());
    expect(step()).toBe('details');
    const text = norm(openDialog().textContent);
    expect(text).toContain('darf nicht mit „vereinos“ beginnen');
    expect(text).toContain('muss mit https:// beginnen');
    expect(text).toContain('Füge die ganze Zeile ein');
    expect(openDialog().querySelector('[data-wizard-fingerprint]')).toBeNull();

    await type(field('key'), KEY);
    await until(() => openDialog().querySelector('[data-wizard-fingerprint]') !== null);
    const fp = openDialog().querySelector('[data-wizard-fingerprint]')!;
    expect(fp.textContent).toContain(GROUPS);
    expect(fp.textContent).toContain('Wenn der Anbieter dir einen Fingerabdruck genannt hat, vergleiche ihn.');
  });

  it('adds with the passkey, shows the first fetch and leads to "Hinzufügen"', async () => {
    stubWebAuthn();
    let n = 0;
    const bodies: unknown[] = [];
    const mock = setup({
      [`POST ${PUBLISHERS}`]: (init) => {
        bodies.push(JSON.parse(String(init?.body)));
        return n++ === 0
          ? jsonResponse({ error: 'reauth_required' }, 403)
          : jsonResponse({ publisher: imkerbund({ publisher: 'neu-bund', modules: [] }), first_fetch: 'ok' }, 201);
      },
      'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
      'POST /api/v1/auth/reauth/finish': () => jsonResponse({}),
    });
    await open();
    await toConfirm();
    expect(norm(openDialog().textContent)).toContain(GROUPS);
    await click(openDialog().querySelector('[data-wizard-add]'));
    await until(() => titled('Bitte bestätigen') !== undefined);
    await click(button(titled('Bitte bestätigen')!, 'Mit Passkey bestätigen'));
    await until(() => openDialog().querySelector('[data-first-fetch]') !== null);
    expect(openDialog().querySelector('[data-first-fetch="ok"]')?.textContent).toContain('Der Katalog von neu-bund ist da');
    expect(bodies).toHaveLength(2);
    expect(bodies[1]).toEqual({ publisher: 'neu-bund', url: URL_, key: `${KEY} imker@example` });
    expect(calls(mock).filter((c) => c === `GET ${PUBLISHERS}`).length).toBeGreaterThanOrEqual(2);

    await click(openDialog().querySelector('[data-wizard-to-add]'));
    expect(noDialog()).toBe(true);
    expect(main().querySelector('[role="tab"][aria-selected="true"]')?.getAttribute('data-tab')).toBe('add');
  });

  it('stays on the confirmation without a word when the passkey is cancelled', async () => {
    stubWebAuthn();
    setup({ [`POST ${PUBLISHERS}`]: () => jsonResponse({ error: 'reauth_required' }, 403) });
    await open();
    await toConfirm();
    await click(openDialog().querySelector('[data-wizard-add]'));
    await until(() => titled('Bitte bestätigen') !== undefined);
    await click(button(titled('Bitte bestätigen')!, 'Abbrechen'));
    await until(() => step() === 'confirm');
    expect(openDialog().querySelector('[data-wizard-error]')?.textContent).toBe('');
  });

  it.each([
    ['publisher_exists', 409, 'Einen Anbieter mit diesem Kurznamen gibt es schon.'],
    ['too_many_publishers', 409, 'Euer Verein hat schon 20 Anbieter.'],
    ['invalid_key', 400, 'Dieser Schlüssel geht nicht.'],
    ['invalid_url', 400, 'Diese Adresse geht nicht.'],
    ['invalid_publisher', 400, 'Dieser Kurzname geht nicht'],
    ['not_in_terminal', 403, 'Das geht nicht an einem Vereinsterminal.'],
    ['supervisor_unavailable', 503, 'Die Modulverwaltung antwortet gerade nicht.'],
    ['internal', 500, 'Das hat nicht geklappt.'],
  ])('names the error %s', async (code, status, text) => {
    setup({ [`POST ${PUBLISHERS}`]: () => jsonResponse({ error: code }, status) });
    await open();
    await toConfirm();
    await click(openDialog().querySelector('[data-wizard-add]'));
    await until(() => (openDialog().querySelector('[data-wizard-error]')?.textContent ?? '') !== '');
    expect(openDialog().querySelector('[data-wizard-error]')?.textContent).toContain(text);
    expect(step()).toBe('confirm');
  });

  it.each([
    ['pending', 'holt den Katalog von neu-bund gerade'],
    ['unreachable', 'war nicht erreichbar'],
    ['invalid_signature', 'passt nicht zum Schlüssel'],
  ])('tells the first fetch %s', async (first, text) => {
    setup({ [`POST ${PUBLISHERS}`]: () => jsonResponse({ publisher: imkerbund({ publisher: 'neu-bund' }), first_fetch: first }, 201) });
    await open();
    await toConfirm();
    await click(openDialog().querySelector('[data-wizard-add]'));
    await until(() => openDialog().querySelector('[data-first-fetch]') !== null);
    expect(openDialog().querySelector(`[data-first-fetch="${first}"]`)?.textContent).toContain(text);
    await click(openDialog().querySelector('[data-wizard-done]'));
    expect(noDialog()).toBe(true);
  });

  it('corrects the details after a failed first fetch and replaces the subscription', async () => {
    const bodies: unknown[] = [];
    let n = 0;
    const mock = setup({
      [`GET ${PUBLISHERS}`]: () => jsonResponse({ publishers: [imkerbund(), ...(n > 0 ? [imkerbund({ publisher: 'neu-bund' })] : []), SERVER] }),
      [`POST ${PUBLISHERS}`]: (init) => {
        bodies.push(JSON.parse(String(init?.body)));
        return jsonResponse({ publisher: imkerbund({ publisher: 'neu-bund' }), first_fetch: n++ === 0 ? 'unreachable' : 'ok' }, 201);
      },
      [`DELETE ${PUBLISHERS}/neu-bund`]: () => new Response(null, { status: 204 }),
    });
    await open();
    await toConfirm();
    await click(openDialog().querySelector('[data-wizard-add]'));
    await until(() => openDialog().querySelector('[data-first-fetch="unreachable"]') !== null);
    expect(norm(openDialog().textContent)).toContain('wähle „Angaben korrigieren“');
    await click(openDialog().querySelector('[data-wizard-correct]'));
    expect(step()).toBe('details');
    expect(field('url').value).toBe(URL_);
    await type(field('url'), 'https://katalog.imkerbund.example/richtig.json');
    await act(async () => openDialog().querySelector('form')!.requestSubmit());
    expect(openDialog().querySelector('[data-wizard-replaces="neu-bund"]')).not.toBeNull();
    await click(openDialog().querySelector('[data-wizard-add]'));
    await until(() => openDialog().querySelector('[data-first-fetch="ok"]') !== null);
    expect(openDialog().querySelector('[data-wizard-correct]')).toBeNull();
    const changes = calls(mock).filter((c) => !c.startsWith('GET'));
    expect(changes).toEqual([`POST ${PUBLISHERS}`, `DELETE ${PUBLISHERS}/neu-bund`, `POST ${PUBLISHERS}`]);
    expect(bodies[1]).toEqual({ publisher: 'neu-bund', url: 'https://katalog.imkerbund.example/richtig.json', key: `${KEY} imker@example` });
  });

  it('keeps a subscription with that short name that changed since the draft, and says so', async () => {
    window.localStorage.setItem(
      'vos.modulePublishers.draft',
      JSON.stringify({
        account: 'acc-1',
        step: 'confirm',
        name: 'neu-bund',
        url: URL_,
        key: KEY,
        replaces: { publisher: 'neu-bund', fingerprint: 'SHA256:old' },
      }),
    );
    const mock = setup({}, [imkerbund({ publisher: 'neu-bund' })]);
    await open();
    await click(main().querySelector('[data-wizard-continue]'));
    expect(openDialog().querySelector('[data-wizard-replaces="neu-bund"]')).not.toBeNull();
    await click(openDialog().querySelector('[data-wizard-add]'));
    await until(() => (openDialog().querySelector('[data-wizard-error]')?.textContent ?? '') !== '');
    expect(openDialog().querySelector('[data-wizard-error]')?.textContent).toContain('wurde inzwischen geändert');
    expect(openDialog().querySelector('[data-wizard-replaces]')).toBeNull();
    expect(calls(mock).filter((c) => !c.startsWith('GET'))).toEqual([]);
  });

  it('drops the draft of another account and forgets it on signing out', async () => {
    const other = { account: 'acc-2', step: 'details', name: 'fremd', url: URL_, key: KEY };
    window.localStorage.setItem('vos.modulePublishers.draft', JSON.stringify(other));
    setup();
    await open();
    expect(main().querySelector('[data-wizard-resume]')).toBeNull();
    expect(main().querySelector('[data-add-publisher]')).not.toBeNull();
    expect(window.localStorage.getItem('vos.modulePublishers.draft')).toBeNull();

    await click(main().querySelector('[data-add-publisher]'));
    await click(openDialog().querySelector('[data-wizard-later]'));
    expect(JSON.parse(window.localStorage.getItem('vos.modulePublishers.draft') ?? '{}')).toMatchObject({ account: 'acc-1', step: 'explain' });
  });

  it('fetches a failed catalog again with "Jetzt abrufen" and says how to correct it', async () => {
    let fetched = false;
    const mock = setup({
      [`GET ${PUBLISHERS}`]: () => jsonResponse({ publishers: [imkerbund({ last_fetch_result: fetched ? 'ok' : 'unreachable' }), SERVER] }),
      [`POST ${PUBLISHERS}/imkerbund/fetch`]: () => {
        fetched = true;
        return jsonResponse({ result: 'ok' });
      },
    });
    await open();
    const bund = () => main().querySelector('[data-publisher-entry="imkerbund"]')!;
    expect(bund().querySelector('[data-fix-hint]')?.textContent).toContain('beende das Abo und füge den Anbieter mit den richtigen Angaben neu hinzu');
    await click(bund().querySelector('[data-fetch-now="imkerbund"]'));
    await until(() => bund().querySelector('[data-last-fetch="ok"]') !== null);
    expect(bund().querySelector('[data-fetch-now]')).not.toBeNull();
    expect(bund().querySelector('[data-fix-hint]')).toBeNull();
    expect(bund().querySelector('[data-fetch-note]')?.textContent).toBe('Katalog geholt. Neue Module und Updates stehen unter „Hinzufügen“ und „Updates“.');
    expect(calls(mock)).toContain(`POST ${PUBLISHERS}/imkerbund/fetch`);
  });

  it.each(['ok', 'unchanged', '', 'unreachable'])('offers "Jetzt abrufen" after the result "%s", but not for one on the server', async (result) => {
    setup({}, [imkerbund({ last_fetch_result: result, last_fetch_at: result ? '2026-12-06T03:00:00Z' : null }), SERVER]);
    await open();
    expect(norm(main().querySelector('[data-fetch-now="imkerbund"]')?.textContent)).toBe('Jetzt abrufen');
    expect(main().querySelector('[data-publisher-entry="acme"] [data-fetch-now]')).toBeNull();
  });

  it('says "Nichts Neues" after "Jetzt abrufen" and sends a second click while fetching nowhere', async () => {
    let answer: (r: Response) => void = () => undefined;
    const mock = setup({
      [`POST ${PUBLISHERS}/imkerbund/fetch`]: () => new Promise<Response>((resolve) => (answer = resolve)),
    });
    await open();
    const bund = () => main().querySelector('[data-publisher-entry="imkerbund"]')!;
    await click(bund().querySelector('[data-fetch-now="imkerbund"]'));
    expect(norm(bund().querySelector('[data-fetch-now]')?.textContent)).toBe('Wird abgerufen …');
    expect(bund().querySelector('[data-fetch-now]')?.getAttribute('aria-disabled')).toBe('true');
    await click(bund().querySelector('[data-fetch-now="imkerbund"]'));
    await act(async () => answer(jsonResponse({ result: 'unchanged' })));
    await until(() => bund().querySelector('[data-fetch-note]')?.textContent === 'Nichts Neues');
    expect(bund().querySelector('[data-fetch-note]')?.getAttribute('role')).toBe('status');
    expect(calls(mock).filter((c) => c === `POST ${PUBLISHERS}/imkerbund/fetch`)).toHaveLength(1);
  });

  it('reads the catalog again after "Jetzt abrufen", so "Hinzufügen" counts the new module', async () => {
    let fetched = false;
    const mock = setup({
      [CATALOG]: () => jsonResponse({ modules: fetched ? [OFFER] : [] }),
      [`POST ${PUBLISHERS}/imkerbund/fetch`]: () => {
        fetched = true;
        return jsonResponse({ result: 'ok' });
      },
    });
    await open();
    const addTab = () => norm(main().querySelector('[role="tab"][data-tab="add"]')?.textContent);
    await until(() => addTab() === 'Hinzufügen (0)');
    const before = calls(mock).filter((c) => c === CATALOG).length;
    await click(main().querySelector('[data-fetch-now="imkerbund"]'));
    await until(() => addTab() === 'Hinzufügen (1)');
    expect(calls(mock).filter((c) => c === CATALOG).length).toBe(before + 1);
  });

  it('reads the catalog again after adding and once more on "Module ansehen"', async () => {
    let added = false;
    const mock = setup({
      [CATALOG]: () => jsonResponse({ modules: added ? [OFFER] : [] }),
      [`POST ${PUBLISHERS}`]: () => {
        added = true;
        return jsonResponse({ publisher: imkerbund({ publisher: 'neu-bund', modules: [] }), first_fetch: 'ok' }, 201);
      },
    });
    await open();
    await until(() => calls(mock).includes(CATALOG));
    const catalogs = () => calls(mock).filter((c) => c === CATALOG).length;
    const before = catalogs();
    await toConfirm();
    await click(openDialog().querySelector('[data-wizard-add]'));
    await until(() => openDialog().querySelector('[data-first-fetch="ok"]') !== null);
    await until(() => catalogs() === before + 1);
    await click(openDialog().querySelector('[data-wizard-to-add]'));
    await until(() => catalogs() === before + 2);
    expect(main().querySelector('[role="tab"][aria-selected="true"]')?.getAttribute('data-tab')).toBe('add');
    await until(() => norm(main().querySelector('[role="tab"][data-tab="add"]')?.textContent) === 'Hinzufügen (1)');
  });

  describe('a fetch still running', () => {
    afterEach(() => {
      vi.useRealTimers();
    });

    it('asks after it every 20 seconds, three times at most, then reads list and catalog again and says it takes longer', async () => {
      const mock = setup({ [`POST ${PUBLISHERS}/imkerbund/fetch`]: () => jsonResponse({ result: 'pending' }) });
      await open();
      await until(() => calls(mock).includes(CATALOG));
      const count = (call: string) => calls(mock).filter((c) => c === call).length;
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      await click(main().querySelector('[data-fetch-now="imkerbund"]'));
      await until(() => main().querySelector('[data-fetch-note]')?.textContent === 'VereinOS holt den Katalog noch. Das Ergebnis steht gleich hier.');
      await until(() => count(CATALOG) === 2);
      const lists = count(`GET ${PUBLISHERS}`);
      for (let i = 1; i <= 2; i++) {
        await act(async () => vi.advanceTimersByTimeAsync(20_000));
        await until(() => count(`GET ${PUBLISHERS}`) === lists + i);
      }
      // The third look, then the list once more with the catalog.
      await act(async () => vi.advanceTimersByTimeAsync(20_000));
      await until(() => count(CATALOG) === 3);
      await until(() => count(`GET ${PUBLISHERS}`) === lists + 4);
      expect(main().querySelector('[data-fetch-note]')?.textContent).toBe(
        'Der Abruf dauert länger. Das Ergebnis steht beim nächsten Öffnen dieser Seite unter „Letzter Abruf“.',
      );
      await act(async () => vi.advanceTimersByTimeAsync(60_000));
      await flush();
      expect(count(`GET ${PUBLISHERS}`)).toBe(lists + 4);
    });

    it('stops asking once the fetch ended and shows its result', async () => {
      let polls = 0;
      const mock = setup({
        [`GET ${PUBLISHERS}`]: () =>
          jsonResponse({ publishers: [polls++ < 2 ? imkerbund() : imkerbund({ last_fetch_at: '2026-12-08T10:00:00Z', last_fetch_result: 'unchanged' }), SERVER] }),
        [`POST ${PUBLISHERS}/imkerbund/fetch`]: () => jsonResponse({ result: 'pending' }),
      });
      await open();
      await until(() => calls(mock).includes(CATALOG));
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      await click(main().querySelector('[data-fetch-now="imkerbund"]'));
      await until(() => polls === 2);
      await act(async () => vi.advanceTimersByTimeAsync(20_000));
      await until(() => main().querySelector('[data-fetch-note]')?.textContent === 'Nichts Neues');
      await until(() => calls(mock).filter((c) => c === CATALOG).length === 3);
      await act(async () => vi.advanceTimersByTimeAsync(60_000));
      await flush();
      // Three looks: opening, after the click, the one that found it; then the list once more with the catalog.
      expect(polls).toBe(4);
    });

    it('goes on after adding when "Module ansehen" changes the tab, so "Hinzufügen" counts the new module', async () => {
      let imported = false;
      const neu = (over: Record<string, unknown> = {}) => imkerbund({ publisher: 'neu-bund', modules: [], last_fetch_at: null, last_fetch_result: '', ...over });
      const mock = setup({
        [CATALOG]: () => jsonResponse({ modules: imported ? [OFFER] : [] }),
        [`GET ${PUBLISHERS}`]: () =>
          jsonResponse({ publishers: [imkerbund(), imported ? neu({ last_fetch_at: '2026-12-08T10:00:00Z', last_fetch_result: 'ok' }) : neu(), SERVER] }),
        [`POST ${PUBLISHERS}`]: () => jsonResponse({ publisher: neu(), first_fetch: 'pending' }, 201),
      });
      await open();
      await until(() => calls(mock).includes(CATALOG));
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      await toConfirm();
      await click(openDialog().querySelector('[data-wizard-add]'));
      await until(() => openDialog().querySelector('[data-first-fetch="pending"]') !== null);
      await click(openDialog().querySelector('[data-wizard-to-add]'));
      expect(main().querySelector('[role="tab"][aria-selected="true"]')?.getAttribute('data-tab')).toBe('add');
      const addTab = () => norm(main().querySelector('[role="tab"][data-tab="add"]')?.textContent);
      await until(() => addTab() === 'Hinzufügen (0)');
      const catalogs = calls(mock).filter((c) => c === CATALOG).length;
      imported = true;
      await act(async () => vi.advanceTimersByTimeAsync(20_000));
      await until(() => addTab() === 'Hinzufügen (1)');
      expect(calls(mock).filter((c) => c === CATALOG).length).toBe(catalogs + 1);
    });
  });

  describe('opening the page', () => {
    it('asks the core once to fetch what is due, without waiting for it, and reads the catalog again when something came', async () => {
      let answer: (r: Response) => void = () => undefined;
      let fetched = false;
      const mock = setup({
        [REFRESH]: () => new Promise<Response>((resolve) => (answer = resolve)),
        [CATALOG]: () => jsonResponse({ modules: fetched ? [OFFER] : [] }),
      });
      await open();
      const addTab = () => norm(main().querySelector('[role="tab"][data-tab="add"]')?.textContent);
      await until(() => addTab() === 'Hinzufügen (0)');
      expect(allCalls(mock).filter((c) => c === REFRESH)).toHaveLength(1);
      expect(main().querySelector('[data-publisher-entry="imkerbund"]')).not.toBeNull();
      const lists = calls(mock).filter((c) => c === `GET ${PUBLISHERS}`).length;
      fetched = true;
      await act(async () => answer(jsonResponse({ results: { imkerbund: 'ok' } })));
      await until(() => addTab() === 'Hinzufügen (1)');
      await until(() => calls(mock).filter((c) => c === `GET ${PUBLISHERS}`).length === lists + 1);
      expect(allCalls(mock).filter((c) => c === REFRESH)).toHaveLength(1);
    });

    it('asks again after a fetch still running when the page opened', async () => {
      let imported = false;
      const mock = setup({
        [REFRESH]: () => jsonResponse({ results: { imkerbund: 'pending' } }),
        [CATALOG]: () => jsonResponse({ modules: imported ? [OFFER] : [] }),
        [`GET ${PUBLISHERS}`]: () =>
          jsonResponse({ publishers: [imported ? imkerbund({ last_fetch_at: '2026-12-08T10:00:00Z' }) : imkerbund(), SERVER] }),
      });
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        await open();
        const lists = () => calls(mock).filter((c) => c === `GET ${PUBLISHERS}`).length;
        // The tab's list, its second read after the refresh, and the look for lastFetchAt.
        await until(() => lists() === 3);
        imported = true;
        await act(async () => vi.advanceTimersByTimeAsync(20_000));
        const addTab = () => norm(main().querySelector('[role="tab"][data-tab="add"]')?.textContent);
        await until(() => addTab() === 'Hinzufügen (1)');
        // Quiet: no note on the list.
        expect(main().querySelector('[data-fetch-note]')?.textContent).toBe('');
      } finally {
        vi.useRealTimers();
      }
    });

    it.each([
      ['nothing due', () => jsonResponse({ results: {} })],
      ['an error', () => jsonResponse({ error: 'supervisor_unavailable' }, 503)],
    ])('reads nothing again after %s and says nothing', async (_, refresh) => {
      let answered = false;
      const mock = setup({
        [REFRESH]: () => {
          answered = true;
          return refresh();
        },
      });
      await open();
      await until(() => answered && calls(mock).includes(CATALOG));
      for (let i = 0; i < 5; i++) await flush();
      expect(calls(mock).filter((c) => c === CATALOG)).toHaveLength(1);
      expect(calls(mock).filter((c) => c === `GET ${PUBLISHERS}`)).toHaveLength(1);
      expect(allCalls(mock).filter((c) => c === REFRESH)).toHaveLength(1);
      expect(document.querySelector('[role="alert"]')).toBeNull();
    });
  });

  it('ends a subscription after asking, names its modules and leads to "Entfernen"', async () => {
    stubWebAuthn();
    let n = 0;
    const mock = setup({
      [`DELETE ${PUBLISHERS}/imkerbund`]: () => (n++ === 0 ? jsonResponse({ error: 'reauth_required' }, 403) : new Response(null, { status: 204 })),
      'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
      'POST /api/v1/auth/reauth/finish': () => jsonResponse({}),
    });
    await open();
    await click(main().querySelector('[data-end-subscription="imkerbund"]'));
    let dialog = openDialog();
    expect(dialog.getAttribute('role')).toBe('alertdialog');
    expect(dialog.querySelector('h2')?.textContent).toBe('Abo bei imkerbund beenden?');
    expect(norm(dialog.textContent)).toContain('läuft weiter, bekommt aber keine Updates mehr');
    expect(norm(dialog.querySelector('[data-end-modules]')?.textContent)).toContain('Stockkarte');

    // "Entfernen" names its module for screen readers and opens its dialog instead.
    expect(dialog.querySelector('[data-end-remove="stock"]')?.getAttribute('aria-label')).toBe('Stockkarte entfernen');
    await click(dialog.querySelector('[data-end-remove="stock"]'));
    dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toContain('Stockkarte');
    expect(dialog.querySelector('[data-end-modules]')).toBeNull();
    await click(button(dialog, 'Abbrechen'));
    expect(calls(mock).some((c) => c.startsWith('DELETE'))).toBe(false);

    await click(main().querySelector('[data-end-subscription="imkerbund"]'));
    await click(openDialog().querySelector('[data-end-confirm]'));
    await until(() => titled('Bitte bestätigen') !== undefined);
    await click(button(titled('Bitte bestätigen')!, 'Mit Passkey bestätigen'));
    await until(noDialog);
    expect(calls(mock).filter((c) => c === `DELETE ${PUBLISHERS}/imkerbund`)).toHaveLength(2);
  });

  it('names a refusal of ending', async () => {
    setup({ [`DELETE ${PUBLISHERS}/imkerbund`]: () => jsonResponse({ error: 'server_managed' }, 409) });
    await open();
    await click(main().querySelector('[data-end-subscription="imkerbund"]'));
    await click(openDialog().querySelector('[data-end-confirm]'));
    await until(() => (openDialog().querySelector('[data-end-error]')?.textContent ?? '') !== '');
    expect(openDialog().querySelector('[data-end-error]')?.textContent).toContain('lässt sich nur dort entfernen');
  });

  it('offers to try again when the list cannot be loaded, and shows an empty list calmly', async () => {
    setup({ [`GET ${PUBLISHERS}`]: () => jsonResponse({ error: 'supervisor_unavailable' }, 503) });
    await open();
    expect(main().querySelector('[data-publishers-error]')?.textContent).toContain('Die Modulverwaltung antwortet gerade nicht.');
    setup({ [`GET ${PUBLISHERS}`]: () => jsonResponse({ error: 'internal' }, 500) });
    await click(button(main(), 'Erneut versuchen'));
    await until(() => (main().querySelector('[data-publishers-error]')?.textContent ?? '').includes('konnten nicht geladen werden'));
    setup({}, []);
    await click(button(main(), 'Erneut versuchen'));
    await until(() => main().querySelector('[data-publishers-empty]') !== null);
    expect(main().querySelector('[data-publishers-empty]')?.textContent).toContain('noch keinen weiteren Anbieter');
  });

  it('names a missing module management when loading, without trying again', async () => {
    setup({ [`GET ${PUBLISHERS}`]: () => jsonResponse({ error: 'supervisor_off' }, 503) });
    await open();
    const error = main().querySelector('[data-publishers-error]')!;
    expect(error.textContent).toContain('Die Modulverwaltung ist auf diesem Server nicht eingerichtet.');
    expect(error.querySelector('button')).toBeNull();
  });

  it('keeps the list on a phone and says that changing works on a computer', async () => {
    setDevice(PHONE);
    const mock = setup();
    await open();
    expect(main().querySelector('[data-publishers] [data-phone-note]')?.textContent).toBe('Anbieter hinzufügen oder ein Abo beenden geht am Computer.');
    expect(main().querySelector('[data-publisher-entry="imkerbund"]')).not.toBeNull();
    expect(main().querySelector('[data-add-publisher], [data-end-subscription], [data-fetch-now]')).toBeNull();
    expect(calls(mock).filter((c) => !c.startsWith('GET'))).toEqual([]);
  });
});
