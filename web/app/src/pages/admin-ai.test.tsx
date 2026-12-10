import { act } from 'react';
import { beforeAll, describe, expect, it } from 'vitest';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, SIGNED_IN, stubApi, warmUp } from '@/test/render';
import { type } from '@/test/members';
import { stubWebAuthn } from '@/test/webauthn';
import { countryOptions } from '@/lib/ai';

const PATH = '/verwaltung/verein/ki';
// The first test takes 4-6 times as long as the next ones (docs/tests-unter-last.md).
beforeAll(() => warmUp(PATH));
const STATUS = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } };
// A test value only; the core never sends a key back.
const KEY = 'test-only-ai-key';

const LISTS = { available_tasks: ['import.mapping'], eea_countries: ['AT', 'DE', 'FR', 'NO'] };

const CONFIGURED = {
  configured: true,
  kind: 'openai',
  base_url: 'https://api.anbieter.example/v1',
  model: 'small-model',
  tasks: ['import.mapping'],
  country: 'FR',
  recipient: 'Anbieter SAS',
  safeguard: '',
  processor_contract: true,
  api_key_set: true,
  key_unreadable: false,
  updated_at: '2026-11-01T10:00:00Z',
  ...LISTS,
};

const LOCAL = { ...CONFIGURED, base_url: 'http://192.168.1.20:8080/v1', country: 'local', recipient: '', processor_contract: false, api_key_set: false };

function setup({
  settings = { configured: false, ...LISTS } as Record<string, unknown>,
  fresh = true,
  put,
  test,
  rights,
}: {
  rights?: unknown;
  settings?: Record<string, unknown>;
  fresh?: boolean;
  put?: (body: Record<string, unknown>) => Response | undefined;
  test?: () => Response;
} = {}) {
  let current = settings;
  let confirmed = fresh;
  const bodies: Record<string, unknown>[] = [];
  const mock = stubApi({
    status: STATUS,
    ...(rights ? { rights } : {}),
    routes: {
      'GET /api/v1/ai': () => jsonResponse(current),
      'PUT /api/v1/ai': (init) => {
        if (!confirmed) return jsonResponse({ error: 'reauth_required' }, 403);
        const body = JSON.parse(String(init?.body)) as Record<string, unknown>;
        bodies.push(body);
        const answer = put?.(body);
        if (answer) return answer;
        const { api_key: key, ...rest } = body;
        const keySet = key === undefined ? current.api_key_set === true : key !== null;
        current = { configured: true, kind: 'openai', ...rest, api_key_set: keySet, key_unreadable: false, updated_at: 'x', ...LISTS };
        return jsonResponse(current);
      },
      'DELETE /api/v1/ai': () => {
        if (!confirmed) return jsonResponse({ error: 'reauth_required' }, 403);
        current = { configured: false, ...LISTS };
        return new Response(null, { status: 204 });
      },
      'POST /api/v1/ai/test': () => {
        if (!confirmed) return jsonResponse({ error: 'reauth_required' }, 403);
        return test ? test() : jsonResponse({ ok: true, model: 'small-model-2411', duration_ms: 1250 });
      },
      'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
      'POST /api/v1/auth/reauth/finish': () => {
        confirmed = true;
        return jsonResponse({});
      },
    },
  });
  return { mock, bodies };
}

async function open() {
  const app = await renderApp({ path: PATH });
  await flush();
  return app;
}

const main = () => document.querySelector('main')!;
const field = (name: string) => main().querySelector<HTMLInputElement>(`input[name="${name}"]`);
const select = (name: string) => main().querySelector<HTMLSelectElement>(`select[name="${name}"]`);

function button(root: ParentNode, text: string): HTMLButtonElement {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

async function choose(el: HTMLSelectElement | null, value: string) {
  if (!el) throw new Error('select not found');
  await act(async () => {
    el.value = value;
    el.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

async function submit() {
  const form = field('base_url')?.form;
  if (!form) throw new Error('form not found');
  await act(async () => {
    form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  });
  await flush();
}

function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
  if (!d) throw new Error('no open dialog');
  return d;
}

const thirdCountry = () => main().querySelector('[data-third-country]');
const processorHint = () => main().querySelector('[data-processor-hint]');

describe('admin AI page', () => {
  it('leaves the key field empty even when a key is set', async () => {
    setup({ settings: CONFIGURED });
    await open();
    expect(main().querySelector('h1')?.textContent).toBe('KI-Anbieter');
    expect(field('base_url')?.value).toBe('https://api.anbieter.example/v1');
    expect(field('api_key')?.value).toBe('');
    expect(field('api_key')?.type).toBe('password');
    expect(main().textContent).toContain('Gesetzt – zum Ersetzen neu eingeben');
    expect(field('remove_key')).not.toBeNull();
    // A checkbox, no button: what removing the key means stands below it, also on touch.
    expect(document.getElementById(field('remove_key')!.getAttribute('aria-describedby')!)?.textContent).toBe(
      'Beim Speichern vergisst VereinOS den Schlüssel. Beim Anbieter bleibt er gültig.',
    );
    expect(main().querySelector('[data-key-unreadable]')).toBeNull();
    expect(select('country')?.value).toBe('FR');
    expect(field('recipient')?.value).toBe('Anbieter SAS');
    expect(field('processor_contract')?.checked).toBe(true);
    expect(main().textContent).toContain('Verbindung testen');
  });

  it('warns when the stored key cannot be read', async () => {
    setup({ settings: { ...CONFIGURED, key_unreadable: true } });
    await open();
    expect(main().querySelector('[data-key-unreadable]')?.textContent).toContain('lässt sich nicht mehr lesen');
    expect(field('api_key')?.value).toBe('');
  });

  it('asks for a safeguard with a third-country note for US, not for DE nor local', async () => {
    const { bodies } = setup({ settings: CONFIGURED });
    await open();
    expect(thirdCountry()).toBeNull();
    expect(select('safeguard')).toBeNull();

    await choose(select('country'), 'US');
    expect(thirdCountry()?.textContent).toContain('außerhalb von EU und EWR');
    const safeguard = select('safeguard')!;
    expect(safeguard.required).toBe(true);
    expect([...safeguard.options].map((o) => o.value)).toEqual(['', 'adequacy', 'scc']);

    await choose(select('country'), 'DE');
    expect(thirdCountry()).toBeNull();
    expect(select('safeguard')).toBeNull();

    await choose(select('country'), 'US');
    await choose(select('location'), 'local');
    expect(thirdCountry()).toBeNull();
    expect(select('safeguard')).toBeNull();
    expect(select('country')).toBeNull();

    // The core says which safeguard is missing; the page shows it at the field.
    await choose(select('location'), 'provider');
    await choose(select('country'), 'US');
    setup({ settings: CONFIGURED, put: () => jsonResponse({ error: 'invalid', fields: { safeguard: 'safeguard_required' } }, 400) });
    await submit();
    expect(main().textContent).toContain('Bitte wähle die Garantie für die Übermittlung.');
    expect(select('safeguard')?.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(select('safeguard'));
    expect(bodies).toHaveLength(0);
  });

  it('sends the safeguard only for a third country and local without provider details', async () => {
    const { bodies } = setup({ settings: CONFIGURED });
    await open();
    await choose(select('country'), 'US');
    await choose(select('safeguard'), 'scc');
    await submit();
    expect(bodies[0]).toMatchObject({ country: 'US', safeguard: 'scc', recipient: 'Anbieter SAS', processor_contract: true });
    expect(bodies[0]).not.toHaveProperty('api_key');

    await choose(select('location'), 'local');
    await submit();
    expect(bodies[1]).toMatchObject({ country: 'local', safeguard: '', recipient: '', processor_contract: false });
  });

  it('notes Art. 28 GDPR for a provider without a ticked agreement', async () => {
    setup({ settings: LOCAL });
    await open();
    expect(processorHint()).toBeNull();
    await choose(select('location'), 'provider');
    expect(processorHint()?.textContent).toContain('Art. 28 DSGVO');
    await click(field('processor_contract'));
    expect(processorHint()).toBeNull();
    await click(field('processor_contract'));
    expect(processorHint()).not.toBeNull();
  });

  it('confirms afresh on reauth_required and saves again, with the key only written', async () => {
    stubWebAuthn();
    const { mock, bodies } = setup({ fresh: false });
    await open();
    expect(main().querySelector('[data-empty]')?.textContent).toContain('Die KI ist aus');
    expect(main().querySelector('[data-test-later]')).not.toBeNull();
    expect(field('remove_key')).toBeNull();
    // A new setup offers every task.
    expect(field('tasks')?.checked).toBe(true);
    expect(main().textContent).toContain('Import: Spalten einer Mitgliederliste zuordnen');

    await type(field('base_url'), 'http://192.168.1.20:8080/v1');
    await type(field('model'), 'small-model');
    await type(field('api_key'), KEY);
    await submit();

    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(button(dialog, 'Mit Passkey bestätigen'));
    await flush();

    expect(calls(mock).filter((c) => c.startsWith('PUT'))).toEqual(['PUT /api/v1/ai', 'PUT /api/v1/ai']);
    expect(bodies[0]).toEqual({
      base_url: 'http://192.168.1.20:8080/v1',
      model: 'small-model',
      tasks: ['import.mapping'],
      country: 'local',
      recipient: '',
      safeguard: '',
      processor_contract: false,
      api_key: KEY,
    });
    expect(main().textContent).toContain('Gespeichert. Teste jetzt die Verbindung.');
    expect(field('api_key')?.value).toBe('');
    expect(main().innerHTML).not.toContain(KEY);
    expect(main().textContent).toContain('Gesetzt – zum Ersetzen neu eingeben');
  });

  it('removes the key with null and shows the rehost code at the key', async () => {
    const { bodies } = setup({ settings: CONFIGURED });
    await open();
    await click(field('remove_key'));
    expect(field('api_key')?.disabled).toBe(true);
    await submit();
    expect(bodies[0]).toHaveProperty('api_key', null);

    setup({ settings: CONFIGURED, put: () => jsonResponse({ error: 'invalid', fields: { api_key: 'rehost' } }, 400) });
    await open();
    await type(field('base_url'), 'https://other.example/v1');
    await submit();
    expect(main().textContent).toContain('Die Adresse zeigt auf einen anderen Dienst.');
    expect(field('api_key')?.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(field('api_key'));
  });

  it('shows the address codes of the core at the fields', async () => {
    setup({
      settings: LOCAL,
      put: () => jsonResponse({ error: 'invalid', fields: { base_url: 'plain_http_public', country: 'local_public_host' } }, 400),
    });
    await open();
    await submit();
    expect(main().textContent).toContain('http:// geht nur zu einem Dienst im eigenen Netz.');
    expect(main().textContent).toContain('Diese Adresse liegt nicht im eigenen Netz.');
    expect(select('location')?.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(field('base_url'));
  });

  it('tests the saved setup and shows model and duration', async () => {
    const { mock } = setup({ settings: CONFIGURED });
    await open();
    await click(button(main(), 'Verbindung testen'));
    await flush();
    expect(calls(mock)).toContain('POST /api/v1/ai/test');
    expect(main().querySelector('[data-test-result]')?.textContent).toContain('small-model-2411 hat in 1,3 Sekunden geantwortet');
  });

  it.each([
    ['timeout', 'nicht innerhalb von 60 Sekunden'],
    ['provider_error', 'nicht erreichbar oder hat mit einem Fehler geantwortet'],
    ['invalid', 'nicht wie erwartet'],
    ['busy', 'Gerade laufen schon Anfragen'],
    ['something_new', 'nicht erreichbar oder hat mit einem Fehler geantwortet'],
  ])('shows the text for %s', async (code, text) => {
    setup({ settings: CONFIGURED, test: () => jsonResponse({ error: code }, 502) });
    await open();
    await click(button(main(), 'Verbindung testen'));
    await flush();
    expect(main().querySelector('[data-test-result]')?.textContent).toContain(text);
    expect(main().querySelector('a[href="/hilfe/ki#test"]')).not.toBeNull();
  });

  it.each([
    ['not_configured', 'Speichere zuerst die Einrichtung.'],
    ['key_unreadable', 'Der gespeicherte Schlüssel lässt sich nicht mehr lesen.'],
    ['base_url_invalid', 'in der Form xn--… (Punycode) neu ein'],
  ])('explains a 409 %s of the test', async (code, text) => {
    setup({ settings: CONFIGURED, test: () => jsonResponse({ error: code }, 409) });
    await open();
    await click(button(main(), 'Verbindung testen'));
    await flush();
    expect(main().querySelector('[data-test-result]')?.textContent).toContain(text);
  });

  it('explains a host that is not ASCII at the address', async () => {
    setup({ settings: CONFIGURED, put: () => jsonResponse({ error: 'invalid', fields: { base_url: 'invalid_chars' } }, 400) });
    await open();
    await submit();
    expect(main().textContent).toContain('xn--… (Punycode)');
    expect(document.activeElement).toBe(field('base_url'));
  });

  it('says that the test uses the saved details', async () => {
    setup({ settings: CONFIGURED });
    await open();
    expect(main().querySelector('[data-unsaved]')).toBeNull();
    await type(field('model'), 'other-model');
    expect(main().querySelector('[data-unsaved]')?.textContent).toContain('noch nicht gespeichert');
  });

  it('removes the setup after asking', async () => {
    const { mock } = setup({ settings: CONFIGURED });
    await open();
    const removeTip = document.getElementById(button(main(), 'Einrichtung entfernen')!.getAttribute('aria-describedby')!);
    expect(removeTip?.textContent).toBe('Die KI ist danach aus, bis du sie neu einrichtest.');
    await click(button(main(), 'Einrichtung entfernen'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('der Schlüssel werden sofort gelöscht');
    await click(button(dialog, 'Entfernen'));
    await flush();
    expect(calls(mock)).toContain('DELETE /api/v1/ai');
    expect(main().textContent).toContain('Die Einrichtung ist entfernt.');
    expect(field('base_url')?.value).toBe('');
    expect(main().textContent).not.toContain('Verbindung testen');
  });

  it('is linked from the club page with core.ai.manage only', async () => {
    setup({ rights: rightsOnly('core.ai.manage') });
    await renderApp({ path: '/verwaltung/verein' });
    await flush();
    const links = [...main().querySelectorAll('ul a')].map((a) => a.getAttribute('href'));
    expect(links).toEqual([PATH]);
    expect(main().querySelector(`a[href="${PATH}"]`)?.textContent).toContain('KI');
  });

  it('has no menu entry without core.ai.manage', async () => {
    setup({ rights: rightsOnly('core.club.write', 'core.system.read') });
    await renderApp({ path: '/verwaltung/verein' });
    await flush();
    expect(main().querySelector(`a[href="${PATH}"]`)).toBeNull();
    expect(main().querySelector('a[href="/verwaltung/verein/e-mail"]')).not.toBeNull();
  });

  it('is forbidden without core.ai.manage', async () => {
    setup({ rights: rightsOnly('core.club.write') });
    await renderApp({ path: PATH });
    await flush();
    expect(main().querySelector('input[name="base_url"]')).toBeNull();
  });
});

describe('countryOptions', () => {
  it('names ISO countries in the language, without groups and old codes', () => {
    const de = countryOptions('de');
    const codes = de.map((c) => c.code);
    expect(de.find((c) => c.code === 'DE')?.name).toBe('Deutschland');
    expect(codes).toContain('US');
    for (const code of ['EU', 'UN', 'ZZ', 'UK', 'DD', 'SU', 'XA']) expect(codes).not.toContain(code);
    expect(countryOptions('en').find((c) => c.code === 'DE')?.name).toBe('Germany');
  });
});
