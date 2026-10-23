import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { buildTheme, DEFAULT_SEED, SEED_SUGGESTIONS } from '@vereinos/ui/theme';
import { CLUB_STORAGE_KEY, CLUB_WIZARD_PATH, type Club, type Wizard } from '@/lib/club';
import { ACCOUNTS_PATH } from '@/lib/accounts';
import { SECURITY_PATH } from '@/pages/security';
import { calls, click, flush, jsonResponse, NO_ACCOUNT, renderApp, SIGNED_IN, stubApi } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

const WIZARD = '/api/v1/club/wizard';
const CLUB = '/api/v1/club';

/** An in-memory club API; `forbidden` answers the wizard with 403. */
function clubApi({
  club = { name: '', color: null } as Club,
  wizard = { state: 'open', step: 0 } as Wizard,
  forbidden = false,
  failClub,
}: { club?: Club; wizard?: Wizard; forbidden?: boolean; failClub?: () => Response } = {}) {
  const state = { club: { ...club }, wizard: { ...wizard }, puts: [] as unknown[], clubPuts: [] as unknown[] };
  const deny = () => jsonResponse({ error: 'forbidden' }, 403);
  const routes = {
    [`GET ${CLUB}`]: () => jsonResponse(state.club),
    [`PUT ${CLUB}`]: (init?: RequestInit) => {
      if (forbidden) return deny();
      if (failClub) return failClub();
      const body = JSON.parse(String(init?.body)) as Club;
      state.clubPuts.push(body);
      state.club = { name: body.name.trim(), color: body.color?.toLowerCase() ?? null };
      return jsonResponse(state.club);
    },
    [`GET ${WIZARD}`]: () => (forbidden ? deny() : jsonResponse(state.wizard)),
    [`PUT ${WIZARD}`]: (init?: RequestInit) => {
      if (forbidden) return deny();
      const body = JSON.parse(String(init?.body)) as Wizard;
      state.puts.push(body);
      state.wizard = body;
      return jsonResponse(body);
    },
  };
  return { state, routes };
}

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b as HTMLElement;
}

const findButton = (container: ParentNode, text: string) =>
  [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text) ?? null;

async function type(input: HTMLInputElement | null, value: string) {
  if (!input) throw new Error('input not found');
  await act(async () => {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
    setter.call(input, value);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

const heading = (c: HTMLElement) => c.querySelector('h1');
const progress = (c: HTMLElement) => c.querySelector('[aria-live="polite"]')?.textContent;
const primary = () => document.documentElement.style.getPropertyValue('--md-sys-color-primary');

describe('club wizard', () => {
  it('follows the first setup at step 1', async () => {
    let status: unknown = NO_ACCOUNT;
    const api = clubApi();
    const fetchMock = stubApi({
      routes: {
        ...api.routes,
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'POST /api/v1/auth/setup/begin': () => jsonResponse({ ceremony: 'c1', options: { challenge: 'a' } }),
        'POST /api/v1/auth/setup/finish': () => {
          status = SIGNED_IN;
          return jsonResponse({ account: { id: 'acc-1', display_name: 'Erika' } });
        },
      },
    });
    stubWebAuthn();
    const app = await renderApp({ path: '/einrichten' });
    await flush();
    await type(app.container.querySelector('input[name="code"]'), 'abcde-fghij-klmno-pqrst');
    await type(app.container.querySelector('input[name="display_name"]'), 'Erika');
    await click(button(app.container, 'Passkey erstellen'));
    await flush();

    expect(heading(app.container)?.textContent).toBe('Sprache wählen');
    expect(progress(app.container)).toBe('Schritt 1 von 3');
    expect(document.activeElement).toBe(heading(app.container));
    expect(calls(fetchMock)).toContain(`GET ${WIZARD}`);
    // Straight there, the home page never showed.
    expect(calls(fetchMock)).not.toContain('GET /vos/health');
  });

  it('switches the language at once in step 1', async () => {
    const api = clubApi();
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Sprache wählen');
    const en = app.container.querySelector<HTMLInputElement>('input[name="vos-wizard-language"][value="en"]');
    await click(en);
    await flush();
    expect(heading(app.container)?.textContent).toBe('Choose a language');
    expect(progress(app.container)).toBe('Step 1 of 3');
    expect(button(app.container, 'Next')).toBeTruthy();
    expect(document.documentElement.lang).toBe('en');
    expect(JSON.parse(window.localStorage.getItem('vereinos.settings')!)).toMatchObject({ language: 'en' });
    await click(app.container.querySelector('input[name="vos-wizard-language"][value="de"]'));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Sprache wählen');
  });

  it('moves the focus to the heading of every step, with Back and Next by keyboard', async () => {
    const api = clubApi({ club: { name: 'TSV', color: null } });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    // Next is the submit button of a form: Enter in a field goes on as well.
    const next = button(app.container, 'Weiter');
    expect(next.getAttribute('type')).toBe('submit');
    expect(next.closest('form')).toBeTruthy();
    await click(next);
    await flush();
    expect(heading(app.container)?.textContent).toBe('Dein Verein');
    expect(progress(app.container)).toBe('Schritt 2 von 3');
    expect(document.activeElement).toBe(heading(app.container));
    await click(button(app.container, 'Zurück'));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Sprache wählen');
    expect(document.activeElement).toBe(heading(app.container));
    for (const b of app.container.querySelectorAll('button, a, input')) {
      expect((b as HTMLElement).tabIndex).toBeGreaterThanOrEqual(0);
    }
  });

  it('"Later" in step 2 sends {state: later, step: 1}; the home card then opens step 2', async () => {
    const api = clubApi();
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await click(button(app.container, 'Weiter'));
    await flush();
    await click(button(app.container, 'Später'));
    await flush();
    expect(api.state.puts).toEqual([{ state: 'later', step: 1 }]);
    expect(api.state.clubPuts).toEqual([]);

    expect(heading(app.container)?.textContent).toBe('Willkommen bei VereinOS');
    const card = app.container.querySelector('section[aria-labelledby="home-wizard-title"]');
    expect(card?.textContent).toContain('Verein fertig einrichten');
    const resume = button(card!, 'Einrichtung fortsetzen');
    expect(resume.getAttribute('href')).toBe(CLUB_WIZARD_PATH);
    await click(resume);
    await flush();
    expect(heading(app.container)?.textContent).toBe('Dein Verein');
    expect(progress(app.container)).toBe('Schritt 2 von 3');
  });

  it('"Not now" sends dismissed; no card, but the menu starts the wizard at step 1', async () => {
    const api = clubApi({ wizard: { state: 'later', step: 2 } });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    const card = app.container.querySelector('section[aria-labelledby="home-wizard-title"]')!;
    await click(button(card, 'Jetzt nicht'));
    await flush();
    expect(api.state.puts).toEqual([{ state: 'dismissed', step: 2 }]);
    expect(app.container.querySelector('section[aria-labelledby="home-wizard-title"]')).toBeNull();

    // A new visit: still no card.
    const again = await renderApp();
    await flush();
    expect(again.container.querySelector('section[aria-labelledby="home-wizard-title"]')).toBeNull();

    await click(again.container.querySelector('button[aria-expanded]'));
    const entry = button(again.container, 'Verein einrichten');
    expect(entry.getAttribute('href')).toBe(CLUB_WIZARD_PATH);
    await click(entry);
    await flush();
    expect(heading(again.container)?.textContent).toBe('Sprache wählen');
    expect(progress(again.container)).toBe('Schritt 1 von 3');
  });

  it('"Not now" in the wizard sends dismissed with the step and goes home', async () => {
    const api = clubApi({ wizard: { state: 'open', step: 2 } });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Zugang absichern');
    await click(button(app.container, 'Jetzt nicht'));
    await flush();
    expect(api.state.puts).toEqual([{ state: 'dismissed', step: 2 }]);
    expect(heading(app.container)?.textContent).toBe('Willkommen bei VereinOS');
    expect(app.container.querySelector('section[aria-labelledby="home-wizard-title"]')).toBeNull();
  });

  it('previews a chosen colour at once, saves it with Next and remembers it', async () => {
    const api = clubApi();
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH, settings: { scheme: 'light', language: 'de' } });
    await flush();
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(primary()).toBe(buildTheme(DEFAULT_SEED, 'light').primary);

    const blue = SEED_SUGGESTIONS.find((s) => s.id === 'blue')!;
    await click(app.container.querySelector(`input[name="vos-club-color"][value="${blue.hex}"]`));
    expect(primary()).toBe(buildTheme(blue.hex, 'light').primary);
    // Only the colour the core answered is remembered, not the preview.
    expect(JSON.parse(window.localStorage.getItem(CLUB_STORAGE_KEY)!)).toEqual({ color: null });

    // Own colour from the colour picker.
    const picker = app.container.querySelector<HTMLInputElement>('input[type="color"]')!;
    await type(picker, '#AA3355');
    expect(primary()).toBe(buildTheme('#aa3355', 'light').primary);

    // The name is required for Next.
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.clubPuts).toEqual([]);
    expect(app.container.textContent).toContain('Bitte gib den Namen des Vereins ein.');
    expect(app.container.querySelector('input[name="club_name"]')?.getAttribute('aria-invalid')).toBe('true');

    await type(app.container.querySelector('input[name="club_name"]'), '  TSV Musterstadt ');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.clubPuts).toEqual([{ name: 'TSV Musterstadt', color: '#aa3355' }]);
    expect(JSON.parse(window.localStorage.getItem(CLUB_STORAGE_KEY)!)).toEqual({ color: '#aa3355' });
    expect(heading(app.container)?.textContent).toBe('Zugang absichern');
    expect(primary()).toBe(buildTheme('#aa3355', 'light').primary);
  });

  it('drops an unsaved colour when the wizard is left', async () => {
    const api = clubApi();
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH, settings: { scheme: 'light', language: 'de' } });
    await flush();
    await click(button(app.container, 'Weiter'));
    const red = SEED_SUGGESTIONS.find((s) => s.id === 'red')!;
    await click(app.container.querySelector(`input[name="vos-club-color"][value="${red.hex}"]`));
    expect(primary()).toBe(buildTheme(red.hex, 'light').primary);
    await click(button(app.container, 'Später'));
    await flush();
    expect(primary()).toBe(buildTheme(DEFAULT_SEED, 'light').primary);
  });

  it('shows the field errors of the core', async () => {
    const api = clubApi({
      failClub: () => jsonResponse({ error: 'invalid', fields: { name: 'invalid_chars', color: 'invalid' } }, 400),
    });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH, settings: { scheme: 'light', language: 'en' } });
    await flush();
    await click(button(app.container, 'Next'));
    await type(app.container.querySelector('input[name="club_name"]'), 'TSV');
    await click(button(app.container, 'Next'));
    await flush();
    expect(app.container.textContent).toContain('The name contains characters that are not allowed');
    expect(app.container.textContent).toContain('This colour cannot be saved');
    expect(heading(app.container)?.textContent).toBe('Your club');
  });

  it('starts with the current values and finishes with done', async () => {
    const api = clubApi({ club: { name: 'TSV', color: '#00687a' }, wizard: { state: 'dismissed', step: 0 } });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await click(button(app.container, 'Weiter'));
    expect(app.container.querySelector<HTMLInputElement>('input[name="club_name"]')?.value).toBe('TSV');
    expect(app.container.querySelector<HTMLInputElement>('input[name="vos-club-color"][value="#00687a"]')?.checked).toBe(true);
    await click(button(app.container, 'Weiter'));
    await flush();
    const main = app.container.querySelector('main')!;
    const security = main.querySelector(`a[href="${SECURITY_PATH}"]`);
    const accounts = main.querySelector(`a[href="${ACCOUNTS_PATH}"]`);
    expect(security?.textContent).toBe('Zur Sicherheit');
    expect(accounts?.textContent).toBe('Zu den Konten');
    expect(app.container.textContent).toContain('zweiten Passkey oder einer Authenticator-App');
    expect(app.container.textContent).toContain('zweite Person ein und gib ihr die Rolle admin');
    await click(button(app.container, 'Fertig'));
    await flush();
    expect(api.state.puts).toEqual([{ state: 'done', step: 2 }]);
    expect(heading(app.container)?.textContent).toBe('Willkommen bei TSV');
  });

  it('says so without the right, and the menu has no entry', async () => {
    const api = clubApi({ forbidden: true });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('Recht „Verein einrichten“');
    await click(app.container.querySelector('button[aria-expanded]'));
    expect(findButton(app.container, 'Verein einrichten')).toBeNull();
  });
});

describe('home page and club', () => {
  it.each([
    ['open', true],
    ['later', true],
    ['dismissed', false],
    ['done', false],
  ] as const)('shows the card for %s: %s', async (state, shown) => {
    const api = clubApi({ wizard: { state, step: 1 } });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    expect(!!app.container.querySelector('section[aria-labelledby="home-wizard-title"]')).toBe(shown);
  });

  it('shows no card on 403', async () => {
    const api = clubApi({ forbidden: true });
    const fetchMock = stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    expect(calls(fetchMock)).toContain(`GET ${WIZARD}`);
    expect(app.container.querySelector('section[aria-labelledby="home-wizard-title"]')).toBeNull();
    expect(app.text()).not.toContain('Einrichtung fortsetzen');
  });

  it('names the club in the title and colours the app with its colour', async () => {
    const api = clubApi({ club: { name: 'TSV Musterstadt', color: '#a8322d' }, wizard: { state: 'done', step: 2 } });
    stubApi({ routes: api.routes });
    const app = await renderApp({ settings: { scheme: 'dark', language: 'en' } });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Welcome to TSV Musterstadt');
    expect(primary()).toBe(buildTheme('#a8322d', 'dark').primary);
    expect(JSON.parse(window.localStorage.getItem(CLUB_STORAGE_KEY)!)).toEqual({ color: '#a8322d' });
  });

  it('keeps the last known colour while the core does not answer', async () => {
    window.localStorage.setItem(CLUB_STORAGE_KEY, JSON.stringify({ color: '#6750a4' }));
    stubApi({ routes: { [`GET ${CLUB}`]: () => Promise.reject(new TypeError('offline')) } });
    const app = await renderApp({ settings: { scheme: 'light', language: 'de' } });
    await flush();
    expect(primary()).toBe(buildTheme('#6750a4', 'light').primary);
    expect(heading(app.container)?.textContent).toBe('Willkommen bei VereinOS');
  });
});
