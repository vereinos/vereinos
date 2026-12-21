import { act } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { buildTheme, DEFAULT_SEED, SEED_SUGGESTIONS } from '@vereinos/ui/theme';
import { OFFERED } from '@/i18n';
import { CLUB_STORAGE_KEY, CLUB_WIZARD_PATH, type Club, type Wizard } from '@/lib/club';
import { BACKUP_PATH, keyTail, reminderDismissed } from '@/lib/backup';
import { MEMBERS_PATH } from '@/lib/members';
import { CLUB_PATH } from '@/lib/admin';
import { SECURITY_PATH } from '@/pages/security';
import { calls, click, expectForbidden, flush, jsonResponse, NO_ACCOUNT, renderApp, rightsOnly, SIGNED_IN, stubApi, settingsButton } from '@/test/render';
import { SETUP_CARD, setupDesk } from '@/test/desk';
import { PHONE, setDevice } from '@/test/media';
import { stubWebAuthn } from '@/test/webauthn';

const WIZARD = '/api/v1/club/wizard';
const CLUB = '/api/v1/club';
const BACKUP_API = '/api/v1/system/backup';
const BACKUP_OFF = { level: 'off', key: 'missing', supervisor: 'ok', grace: false, parts: [] };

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
    // The source core.setup of the desk reads the same wizard state.
    'GET /api/v1/desk': () => jsonResponse(setupDesk(forbidden ? null : state.wizard)),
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

/** A tile of the administration: a link whose name (first line) is text. */
function areaLink(container: ParentNode, text: string) {
  const a = [...container.querySelectorAll<HTMLAnchorElement>('main a')].find((e) => e.querySelector('.text-title-medium')?.textContent === text);
  if (!a) throw new Error(`no tile "${text}"`);
  return a;
}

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
    expect(progress(app.container)).toBe('Schritt 1 von 5');
    expect(document.activeElement).toBe(heading(app.container));
    expect(calls(fetchMock)).toContain(`GET ${WIZARD}`);
    // Straight there, the home page never showed (the rail of the administration asks /vos/health itself).
    expect(calls(fetchMock).some((c) => c.startsWith('GET /api/v1/desk'))).toBe(false);
  });

  it('sends the chosen language to the account once, on leaving step 1', async () => {
    const api = clubApi();
    const bodies: unknown[] = [];
    const fetchMock = stubApi({
      routes: {
        ...api.routes,
        'PUT /api/v1/me/language': (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return new Response(null, { status: 204 });
        },
      },
    });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await click(app.container.querySelector<HTMLInputElement>('input[name="vos-wizard-language"][value="en"]'));
    await click(app.container.querySelector<HTMLInputElement>('input[name="vos-wizard-language"][value="de"]'));
    await click(app.container.querySelector<HTMLInputElement>('input[name="vos-wizard-language"][value="en"]'));
    await flush();
    // Choosing alone does not write to the account.
    expect(calls(fetchMock)).not.toContain('PUT /api/v1/me/language');
    await click(button(app.container, 'Next'));
    await flush();
    expect(bodies).toEqual([{ language: 'en' }]);
    // Back and on again with the same language: nothing new.
    await click(button(app.container, 'Back'));
    await click(button(app.container, 'Next'));
    await flush();
    expect(bodies).toEqual([{ language: 'en' }]);
  });

  it.each([
    ['Weiter', null, 'Dein Verein'],
    ['Später', { state: 'later', step: 0 }, 'Willkommen bei VereinOS'],
    ['Jetzt nicht', { state: 'dismissed', step: 0 }, 'Willkommen bei VereinOS'],
  ] as const)('stays in step 1 and says so when the account does not take the language (%s)', async (action, put, next) => {
    const api = clubApi();
    let tries = 0;
    stubApi({
      routes: {
        ...api.routes,
        'PUT /api/v1/me/language': () => {
          tries++;
          return jsonResponse({ error: 'internal' }, 500);
        },
      },
    });
    const app = await renderApp({ path: CLUB_WIZARD_PATH, settings: { scheme: 'light', language: 'de' } });
    await flush();

    // First click: the wizard stays at the language and says why.
    await click(button(app.container, action));
    await flush();
    expect(tries).toBe(1);
    expect(heading(app.container)?.textContent).toBe('Sprache wählen');
    expect(api.state.puts).toEqual([]);
    expect(app.container.textContent).toContain(
      `Die Sprache ließ sich nicht im Zugang speichern und gilt vorerst nur in diesem Browser. Wähle noch einmal „${action}“, um trotzdem weiterzugehen.`,
    );
    expect(document.documentElement.lang).toBe('de');

    // Second click goes on without the account.
    await click(button(app.container, action));
    await flush();
    expect(tries).toBe(1);
    expect(heading(app.container)?.textContent).toBe(next);
    expect(api.state.puts).toEqual(put ? [put] : []);
    expect(app.container.textContent).not.toContain('Die Sprache ließ sich nicht im Zugang speichern');
  });

  it('tries the account again after another choice of language', async () => {
    const api = clubApi();
    const bodies: unknown[] = [];
    let fail = true;
    stubApi({
      routes: {
        ...api.routes,
        'PUT /api/v1/me/language': (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return fail ? jsonResponse({ error: 'internal' }, 500) : new Response(null, { status: 204 });
        },
      },
    });
    const app = await renderApp({ path: CLUB_WIZARD_PATH, settings: { scheme: 'light', language: 'de' } });
    await flush();
    await click(button(app.container, 'Später'));
    await flush();
    expect(app.container.textContent).toContain('Die Sprache ließ sich nicht im Zugang speichern');

    // A new choice clears the hint and is sent on leaving.
    fail = false;
    await click(app.container.querySelector<HTMLInputElement>('input[name="vos-wizard-language"][value="en"]'));
    await flush();
    expect(app.container.textContent).not.toContain('could not be saved');
    await click(button(app.container, 'Later'));
    await flush();
    expect(bodies).toEqual([{ language: 'de' }, { language: 'en' }]);
    expect(api.state.puts).toEqual([{ state: 'later', step: 0 }]);
  });

  it('switches the language at once in step 1', async () => {
    const api = clubApi();
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Sprache wählen');
    const offered = [...app.container.querySelectorAll<HTMLInputElement>('input[name="vos-wizard-language"]')].map((r) => r.value);
    expect(offered).toEqual(OFFERED);
    const en = app.container.querySelector<HTMLInputElement>('input[name="vos-wizard-language"][value="en"]');
    await click(en);
    await flush();
    expect(heading(app.container)?.textContent).toBe('Choose a language');
    expect(progress(app.container)).toBe('Step 1 of 5');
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
    expect(progress(app.container)).toBe('Schritt 2 von 5');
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
    const card = app.container.querySelector(SETUP_CARD);
    expect(card?.textContent).toContain('Verein fertig einrichten');
    const resume = button(card!, 'Weiter');
    expect(resume.getAttribute('href')).toBe(CLUB_WIZARD_PATH);
    await click(resume);
    await flush();
    expect(heading(app.container)?.textContent).toBe('Dein Verein');
    expect(progress(app.container)).toBe('Schritt 2 von 5');
  });

  it('"Not now" sends dismissed; no card, but Verwaltung → Verein starts the wizard at step 1', async () => {
    const api = clubApi({ wizard: { state: 'later', step: 2 } });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    const card = app.container.querySelector(SETUP_CARD)!;
    await click(button(card, 'Jetzt nicht'));
    await flush();
    expect(api.state.puts).toEqual([{ state: 'dismissed', step: 2 }]);
    expect(app.container.querySelector(SETUP_CARD)).toBeNull();

    // A new visit: still no card.
    const again = await renderApp();
    await flush();
    expect(again.container.querySelector(SETUP_CARD)).toBeNull();

    const club = await renderApp({ path: CLUB_PATH });
    await flush();
    const entry = areaLink(club.container, 'Verein einrichten');
    expect(entry.getAttribute('href')).toBe(CLUB_WIZARD_PATH);
    await click(entry);
    await flush();
    expect(heading(club.container)?.textContent).toBe('Sprache wählen');
    expect(progress(club.container)).toBe('Schritt 1 von 5');
  });

  it('"Not now" in the wizard sends dismissed with the step and goes home', async () => {
    const api = clubApi({ wizard: { state: 'open', step: 4 } });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Verein absichern');
    await click(button(app.container, 'Jetzt nicht'));
    await flush();
    expect(api.state.puts).toEqual([{ state: 'dismissed', step: 4 }]);
    expect(heading(app.container)?.textContent).toBe('Willkommen bei VereinOS');
    expect(app.container.querySelector(SETUP_CARD)).toBeNull();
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
    expect(heading(app.container)?.textContent).toBe('Du im Verein');
    expect(primary()).toBe(buildTheme('#aa3355', 'light').primary);
  });

  it('asks before an unsaved colour without a name is dropped on leaving', async () => {
    const api = clubApi();
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH, settings: { scheme: 'light', language: 'de' } });
    await flush();
    await click(button(app.container, 'Weiter'));
    const red = SEED_SUGGESTIONS.find((s) => s.id === 'red')!;
    await click(app.container.querySelector(`input[name="vos-club-color"][value="${red.hex}"]`));
    expect(primary()).toBe(buildTheme(red.hex, 'light').primary);

    // First click: nothing is sent, the wizard says why and stays.
    await click(button(app.container, 'Später'));
    await flush();
    expect(api.state.puts).toEqual([]);
    expect(api.state.clubPuts).toEqual([]);
    expect(heading(app.container)?.textContent).toBe('Dein Verein');
    expect(app.container.textContent).toContain(
      'Name und Farbe sind noch nicht gespeichert. Prüfe die markierten Angaben oder wähle noch einmal „Später“, um ohne Speichern zu gehen.',
    );
    expect(app.container.querySelector('input[name="club_name"]')?.getAttribute('aria-invalid')).toBe('true');
    expect(primary()).toBe(buildTheme(red.hex, 'light').primary);

    // Second click leaves without saving; the preview ends.
    await click(button(app.container, 'Später'));
    await flush();
    expect(api.state.puts).toEqual([{ state: 'later', step: 1 }]);
    expect(api.state.clubPuts).toEqual([]);
    expect(heading(app.container)?.textContent).toBe('Willkommen bei VereinOS');
    expect(primary()).toBe(buildTheme(DEFAULT_SEED, 'light').primary);
  });

  it.each([
    ['Später', 'later'],
    ['Jetzt nicht', 'dismissed'],
  ] as const)('"%s" in step 2 saves a typed name and colour first', async (label, state) => {
    const api = clubApi();
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH, settings: { scheme: 'light', language: 'de' } });
    await flush();
    await click(button(app.container, 'Weiter'));
    const blue = SEED_SUGGESTIONS.find((s) => s.id === 'blue')!;
    await type(app.container.querySelector('input[name="club_name"]'), ' TSV Musterstadt ');
    await click(app.container.querySelector(`input[name="vos-club-color"][value="${blue.hex}"]`));
    await click(button(app.container, label));
    await flush();
    expect(api.state.clubPuts).toEqual([{ name: 'TSV Musterstadt', color: blue.hex }]);
    expect(api.state.puts).toEqual([{ state, step: 1 }]);
    expect(heading(app.container)?.textContent).toBe('Willkommen bei TSV Musterstadt');
    expect(primary()).toBe(buildTheme(blue.hex, 'light').primary);
  });

  it('asks again when saving on "Not now" fails, then leaves without', async () => {
    const api = clubApi({ failClub: () => jsonResponse({ error: 'internal' }, 500) });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH, settings: { scheme: 'light', language: 'en' } });
    await flush();
    await click(button(app.container, 'Next'));
    await type(app.container.querySelector('input[name="club_name"]'), 'TSV');
    await click(button(app.container, 'Not now'));
    await flush();
    expect(api.state.puts).toEqual([]);
    expect(app.container.textContent).toContain(
      'The name and colour could not be saved. Try again or choose “Not now” again to leave without saving.',
    );
    expect(app.container.querySelector<HTMLInputElement>('input[name="club_name"]')?.value).toBe('TSV');

    // Changing the entries asks again instead of dropping them.
    await type(app.container.querySelector('input[name="club_name"]'), 'TSV 1860');
    await click(button(app.container, 'Not now'));
    await flush();
    expect(api.state.puts).toEqual([]);

    await click(button(app.container, 'Not now'));
    await flush();
    expect(api.state.puts).toEqual([{ state: 'dismissed', step: 1 }]);
    expect(heading(app.container)?.textContent).toBe('Welcome to VereinOS');
  });

  it.each([
    ['open', 'Zur Sicherheit', SECURITY_PATH, 'later'],
    ['later', 'Zu den Personen', MEMBERS_PATH, 'later'],
    ['dismissed', 'Zur Sicherheit', SECURITY_PATH, 'later'],
    ['done', 'Zu den Personen', MEMBERS_PATH, 'done'],
  ] as const)('a link in step 5 (from %s) remembers the step: %s', async (from, link, path, state) => {
    const api = clubApi({ club: { name: 'TSV', color: null }, wizard: { state: from, step: 4 } });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Verein absichern');
    const a = button(app.container.querySelector('main')!, link);
    expect(a.getAttribute('href')).toBe(path);
    await click(a);
    await flush();
    expect(api.state.puts).toEqual([{ state, step: 4 }]);
  });

  it('the home card after a link in step 5 continues at step 5', async () => {
    const api = clubApi({ club: { name: 'TSV', color: null }, wizard: { state: 'open', step: 4 } });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await click(button(app.container.querySelector('main')!, 'Zur Sicherheit'));
    await flush();
    const home = await renderApp();
    await flush();
    const card = home.container.querySelector(SETUP_CARD)!;
    expect(card.textContent).toContain('Es fehlen nur noch drei Sicherheitstipps.');
    await click(button(card, 'Weiter'));
    await flush();
    expect(heading(home.container)?.textContent).toBe('Verein absichern');
    expect(progress(home.container)).toBe('Schritt 5 von 5');
  });

  it('lets long button labels wrap', async () => {
    const api = clubApi();
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    for (const label of ['Weiter', 'Später', 'Jetzt nicht']) {
      const b = button(app.container, label);
      expect(b.className).toContain('whitespace-normal');
      expect(b.className).not.toContain('whitespace-nowrap');
      expect(b.className).toContain('max-w-full');
    }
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
    expect(heading(app.container)?.textContent).toBe('Du im Verein');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Domain');
    await click(button(app.container, 'Weiter'));
    await flush();
    const main = app.container.querySelector('main')!;
    const security = main.querySelector(`a[href="${SECURITY_PATH}"]`);
    const accounts = main.querySelector(`a[href="${MEMBERS_PATH}"]`);
    expect(security?.textContent).toBe('Zur Sicherheit');
    expect(accounts?.textContent).toBe('Zu den Personen');
    expect(app.container.textContent).toContain('Zweite Anmeldemöglichkeit einrichten');
    expect(app.container.textContent).toContain('mit einem Code aus einer Authenticator-App');
    expect(app.container.textContent).not.toMatch(/TOTP|Reserve-Faktor/);
    expect(app.container.textContent).toContain('zweite Person ein und gib ihr die Funktion Administration');
    await click(button(app.container, 'Fertig'));
    await flush();
    expect(api.state.puts).toEqual([{ state: 'done', step: 4 }]);
    expect(heading(app.container)?.textContent).toBe('Willkommen bei TSV');
  });

  it.each([
    ['de', 'Backups einrichten', 'nie auf dem Server', 'Hilfe: Backups einrichten und prüfen'],
    ['en', 'Set up backups', 'never on the server', 'Help: Setting up and checking backups'],
  ] as const)('step 5 shows the backup card without a command, with the help (%s)', async (language, title, keep, help) => {
    const api = clubApi({ club: { name: 'TSV', color: null }, wizard: { state: 'open', step: 4 } });
    stubApi({ routes: { ...api.routes, [`GET ${BACKUP_API}`]: () => jsonResponse(BACKUP_OFF) } });
    const app = await renderApp({ path: CLUB_WIZARD_PATH, settings: { scheme: 'light', language } });
    await flush();
    await flush();
    const card = app.container.querySelector('main section[aria-labelledby="wizard-backup-title"]')!;
    expect(card.querySelector('h2')?.textContent).toBe(title);
    expect(card.textContent).toContain(keep);
    // For the leadership of a club: no command anywhere in the step.
    expect(app.container.querySelector('main')?.textContent).not.toMatch(/vos-core|sudo/);
    expect(card.querySelector('pre, code')).toBeNull();
    const link = card.querySelector<HTMLAnchorElement>('a[href="/hilfe/backup"]');
    expect(link?.textContent).toContain(help);
    expect(link?.target).toBe('_blank');
    // Still the last step, with three cards.
    expect(progress(app.container)).toBe(language === 'de' ? 'Schritt 5 von 5' : 'Step 5 of 5');
    expect(app.container.querySelectorAll('main section[aria-labelledby^="wizard-"]')).toHaveLength(3);
    expect(api.state.puts).toEqual([]);
  });

  it.each([
    ['Später', 'later'],
    ['Jetzt nicht', 'dismissed'],
  ] as const)('"%s" in step 5 leaves the wizard as before', async (label, state) => {
    const api = clubApi({ club: { name: 'TSV', color: null }, wizard: { state: 'open', step: 4 } });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(app.container.querySelector('section[aria-labelledby="wizard-backup-title"]')).toBeTruthy();
    await click(button(app.container, label));
    await flush();
    expect(api.state.puts).toEqual([{ state, step: 4 }]);
    expect(heading(app.container)?.textContent).toBe('Willkommen bei TSV');
  });

  it('shows Forbidden when the API refuses the wizard on loading', async () => {
    const api = clubApi({ forbidden: true });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expectForbidden(app.container);
  });

  it('shows Forbidden without core.club.write, and Verwaltung → Verein has no wizard', async () => {
    const api = clubApi();
    stubApi({ routes: api.routes, rights: rightsOnly('core.system.read') });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expectForbidden(app.container);
    expect(app.text()).not.toContain('Sprache wählen');
    const club = await renderApp({ path: CLUB_PATH });
    await flush();
    expect(club.container.querySelector('main a[href="' + CLUB_WIZARD_PATH + '"]')).toBeNull();
    expect(areaLink(club.container, 'Domain und Zertifikate')).toBeTruthy();
  });
});

describe('club wizard: backup key', () => {
  const IDENTITY = 'AGE-SECRET-KEY-PQ-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQX7K2';
  const PAIR = { identity: IDENTITY, recipient: 'age1pq1' + 'q'.repeat(60), created: '2026-11-19T10:00:00Z' };
  const card = () => document.querySelector('main section[aria-labelledby="wizard-backup-title"]')!;
  const openDialog = () => {
    const d = [...document.querySelectorAll('dialog')].find((e) => e.open);
    if (!d) throw new Error('no open dialog');
    return d;
  };
  const stored = () => {
    const out: string[] = [];
    for (const s of [window.localStorage, window.sessionStorage]) {
      for (let i = 0; i < s.length; i++) out.push(`${s.key(i)}=${s.getItem(s.key(i)!)}`);
    }
    return out;
  };

  async function atStep5(routes: Record<string, (init?: RequestInit) => Response | Promise<Response>> = {}, rights?: unknown) {
    const api = clubApi({ club: { name: 'TSV', color: null }, wizard: { state: 'open', step: 4 } });
    const mock = stubApi({ routes: { ...api.routes, ...routes }, ...(rights ? { rights } : {}) });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await flush();
    await flush();
    return { app, api, mock };
  }

  afterEach(() => {
    window.localStorage.clear();
    window.sessionStorage.clear();
  });

  it('opens the assistant in place while the key is missing', async () => {
    const { app } = await atStep5({ [`GET ${BACKUP_API}`]: () => jsonResponse(BACKUP_OFF) });
    expect(card().getAttribute('data-wizard-backup')).toBe('missing');
    expect(card().getAttribute('aria-busy')).toBe('false');
    expect(card().textContent).toContain('Du legst ihn hier einmal an');
    await click(button(card(), 'Backup einrichten'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('Jetzt nicht');
    await click(button(dialog, 'Weiter'));
    expect(openDialog().querySelector('[data-backup-generate]')).not.toBeNull();
    // The wizard stays where it is: no change of page.
    expect(heading(app.container)?.textContent).toBe('Verein absichern');
    expect(progress(app.container)).toBe('Schritt 5 von 5');
    expect(app.container.querySelector('a[href="' + BACKUP_PATH + '"]')).toBeNull();
  });

  it('confirms a key in place, without a button', async () => {
    await atStep5({ [`GET ${BACKUP_API}`]: () => jsonResponse({ ...BACKUP_OFF, level: 'ok', key: 'ok' }) });
    expect(card().querySelector('[data-wizard-backup-done]')?.textContent).toBe('Backups sind eingerichtet. Der Server sichert ab der nächsten Nacht.');
    expect(card().querySelector('button')).toBeNull();
    expect(card().querySelector(`a[href="${BACKUP_PATH}"]`)).toBeNull();
    expect(card().textContent).not.toContain('Du legst ihn hier');
  });

  it('shows only the title while the state loads, marked as busy', async () => {
    await atStep5({ [`GET ${BACKUP_API}`]: () => new Promise<Response>(() => {}) });
    expect(card().getAttribute('data-wizard-backup')).toBe('loading');
    expect(card().getAttribute('aria-busy')).toBe('true');
    expect(card().querySelectorAll('p.text-body-large')).toHaveLength(0);
    expect(card().textContent).not.toContain('Du legst ihn hier');
    expect(card().querySelector('button')).toBeNull();
    expect(card().querySelector(`a[href="${BACKUP_PATH}"]`)).toBeNull();
  });

  it.each([
    ['only reading the state', ['core.club.write', 'core.system.read']],
    ['no right for backups at all', ['core.club.write']],
  ] as const)('names who sets up the key without the right: %s', async (_name, rights) => {
    const { mock } = await atStep5({ [`GET ${BACKUP_API}`]: () => jsonResponse(BACKUP_OFF) }, rightsOnly(...rights));
    expect(card().querySelector('[data-wizard-backup-no-right]')?.textContent).toContain('mit der Funktion Administration unter Verwaltung → Backup');
    // No "you set it up here" next to "someone else sets it up".
    expect(card().textContent).not.toContain('Du legst ihn hier');
    expect(card().querySelector(`a[href="${BACKUP_PATH}"]`)?.textContent).toBe('Zum Backup');
    expect(card().querySelector('button')).toBeNull();
    expect(calls(mock).includes(`GET ${BACKUP_API}`)).toBe(rights.length === 2);
  });

  it('names who sets up the key when the state is refused', async () => {
    await atStep5({ [`GET ${BACKUP_API}`]: () => jsonResponse({ error: 'forbidden' }, 403) });
    expect(card().querySelector('[data-wizard-backup-no-right]')).not.toBeNull();
    expect(card().querySelector('[data-wizard-backup-failed]')).toBeNull();
    expect(card().querySelector(`a[href="${BACKUP_PATH}"]`)).not.toBeNull();
    expect(card().querySelector('button')).toBeNull();
    // No error page: the wizard stays.
    expect(heading(document.body as HTMLElement)?.textContent).toBe('Verein absichern');
  });

  it.each([
    ['a server error', () => jsonResponse({ error: 'internal' }, 500)],
    ['an unreadable key file', () => jsonResponse({ ...BACKUP_OFF, key: 'unreadable' })],
  ] as const)('says the state could not be read on %s', async (_name, route) => {
    await atStep5({ [`GET ${BACKUP_API}`]: route });
    expect(card().getAttribute('data-wizard-backup')).toBe('failed');
    expect(card().querySelector('[data-wizard-backup-failed]')?.textContent).toBe(
      'Der Stand ließ sich nicht lesen. Du findest das Backup später unter Verwaltung → Backup.',
    );
    expect(card().querySelector('[data-wizard-backup-no-right]')).toBeNull();
    expect(card().textContent).not.toContain('Du legst ihn hier');
    expect(card().querySelector(`a[href="${BACKUP_PATH}"]`)?.textContent).toBe('Zum Backup');
    expect(card().querySelector('button')).toBeNull();
    expect(heading(document.body as HTMLElement)?.textContent).toBe('Verein absichern');
  });

  it('"Not now" of the assistant only closes it: the reminder on the start page stays', async () => {
    await atStep5({ [`GET ${BACKUP_API}`]: () => jsonResponse(BACKUP_OFF) });
    await click(button(card(), 'Backup einrichten'));
    await click(button(openDialog(), 'Jetzt nicht'));
    expect([...document.querySelectorAll('dialog')].some((d) => d.open)).toBe(false);
    expect(reminderDismissed()).toBe(false);
    expect(heading(document.body as HTMLElement)?.textContent).toBe('Verein absichern');
  });

  it('sets up the key in the wizard, with a fresh confirmation, and drops the identity', async () => {
    stubWebAuthn();
    let installed = false;
    let entered = 0;
    const { app, api, mock } = await atStep5({
      [`GET ${BACKUP_API}`]: () => jsonResponse(installed ? { ...BACKUP_OFF, level: 'ok', key: 'ok', grace: true } : BACKUP_OFF),
      [`POST ${BACKUP_API}/keygen`]: () => jsonResponse(PAIR),
      [`POST ${BACKUP_API}/recipient`]: () => {
        if (entered++ === 0) return jsonResponse({ error: 'reauth_required' }, 403);
        installed = true;
        return jsonResponse({}, 202);
      },
      'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
      'POST /api/v1/auth/reauth/finish': () => jsonResponse({}),
    });
    await click(button(card(), 'Backup einrichten'));
    await click(button(openDialog(), 'Weiter'));
    await click(openDialog().querySelector('[data-backup-generate]'));
    await flush();
    await flush();
    expect(openDialog().querySelector('[data-backup-identity]')?.textContent).toBe(IDENTITY);
    await click(button(openDialog(), 'Weiter'));
    const dialog = openDialog();
    await type(dialog.querySelector('input'), keyTail(IDENTITY));
    await act(async () => dialog.querySelector('form')!.requestSubmit());
    // The form of the dialog does not reach the form of the wizard.
    expect(api.state.puts).toEqual([]);
    await click(openDialog().querySelector('[data-backup-enter]'));
    await flush();
    await click(button(document.body, 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    await flush();
    expect(entered).toBe(2);
    const body = mock.mock.calls.filter(([url, init]) => String(url) === `${BACKUP_API}/recipient` && init?.method === 'POST').map(([, init]) => JSON.parse(String(init?.body)));
    expect(body).toEqual([{ recipient: PAIR.recipient }, { recipient: PAIR.recipient }]);
    await click(button(openDialog(), 'Fertig'));
    await flush();
    await flush();
    expect(card().querySelector('[data-wizard-backup-done]')).not.toBeNull();
    expect(card().querySelector('button')).toBeNull();
    expect(document.body.innerHTML).not.toContain('AGE-SECRET');
    expect(stored().some((s) => s.includes('AGE-SECRET'))).toBe(false);
    expect(api.state.puts).toEqual([]);
    expect(heading(app.container)?.textContent).toBe('Verein absichern');
  });

  it('"Finish" without a key closes the wizard as before', async () => {
    const { app, api } = await atStep5({ [`GET ${BACKUP_API}`]: () => jsonResponse(BACKUP_OFF) });
    await click(button(app.container, 'Fertig'));
    await flush();
    expect(api.state.puts).toEqual([{ state: 'done', step: 4 }]);
    expect(heading(app.container)?.textContent).toBe('Willkommen bei TSV');
  });

  it('on a phone shows the notice for a computer in place of the button', async () => {
    setDevice(PHONE);
    await atStep5({ [`GET ${BACKUP_API}`]: () => jsonResponse(BACKUP_OFF) });
    expect(card().querySelector('[data-desktop-only="backup"]')?.textContent).toContain('am Computer');
    expect(card().querySelector('[data-wizard-backup-start]')).toBeNull();
  });
});

describe('club wizard: you in the club', () => {
  const SELF = '/api/v1/members/self';
  const status = (member: boolean, name = 'Erika Maria Mustermann') => ({
    ...SIGNED_IN,
    account: { id: 'acc-1', display_name: name, member },
  });
  const memberSwitch = (c: HTMLElement) => c.querySelector<HTMLInputElement>('input[role="switch"][name="self_member"]');

  /** The wizard at the step "Du im Verein"; POST /members/self answers with answer. */
  async function atMemberStep({ member = false, answer = () => jsonResponse({ id: 'm1', given_name: 'Erika Maria', family_name: 'Mustermann', joined_on: '2019-04-01', left_on: null, status: 'active' }, 201), rights }: { member?: boolean; answer?: () => Response; rights?: unknown } = {}) {
    let linked = member;
    const api = clubApi({ club: { name: 'TSV', color: null }, wizard: { state: 'open', step: 2 } });
    const bodies: unknown[] = [];
    const fetchMock = stubApi({
      ...(rights ? { rights } : {}),
      routes: {
        ...api.routes,
        'GET /api/v1/auth/status': () => jsonResponse(status(linked)),
        [`POST ${SELF}`]: (init?: RequestInit) => {
          bodies.push(JSON.parse(String(init?.body)));
          const res = answer();
          if (res.status === 201) linked = true;
          return res;
        },
      },
    });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    return { app, api, bodies, fetchMock };
  }

  it('step 3 of 5 has the switch off; "Weiter" then creates nothing', async () => {
    const { app, bodies, fetchMock } = await atMemberStep();
    expect(heading(app.container)?.textContent).toBe('Du im Verein');
    expect(progress(app.container)).toBe('Schritt 3 von 5');
    expect(memberSwitch(app.container)?.checked).toBe(false);
    expect(app.container.querySelector('input[name="given_name"]')).toBeNull();
    expect(button(app.container, 'Später')).toBeTruthy();
    expect(button(app.container, 'Jetzt nicht')).toBeTruthy();
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(bodies).toEqual([]);
    expect(calls(fetchMock)).not.toContain(`POST ${SELF}`);
    expect(heading(app.container)?.textContent).toBe('Domain');
  });

  it('with the switch on it checks the fields and sends POST /members/self', async () => {
    const { app, bodies } = await atMemberStep();
    await click(memberSwitch(app.container));
    const field = (n: string) => app.container.querySelector<HTMLInputElement>(`input[name="${n}"]`);
    // Split at the last space, and changeable.
    expect(field('given_name')?.value).toBe('Erika Maria');
    expect(field('family_name')?.value).toBe('Mustermann');
    expect(field('joined_on')?.value).toBe('');
    expect(app.text()).toContain('Solange du die einzige Person mit Administration bist');

    await click(button(app.container, 'Weiter'));
    await flush();
    expect(bodies).toEqual([]);
    expect(field('joined_on')?.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(field('joined_on'));
    expect(heading(app.container)?.textContent).toBe('Du im Verein');

    await type(field('given_name'), 'Erika');
    await type(field('joined_on'), '2019-04-01');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(bodies).toEqual([{ given_name: 'Erika', family_name: 'Mustermann', joined_on: '2019-04-01' }]);
    expect(heading(app.container)?.textContent).toBe('Domain');
    // Back: the step now only says that the account belongs to a member.
    await click(button(app.container, 'Zurück'));
    await flush();
    expect(memberSwitch(app.container)).toBeNull();
    expect(app.text()).toContain('Dein Zugang gehört zu einem Mitglied.');
  });

  it('shows the field errors of the core and stays', async () => {
    const { app } = await atMemberStep({ answer: () => jsonResponse({ error: 'invalid', fields: { joined_on: 'invalid_date' } }, 400) });
    await click(memberSwitch(app.container));
    await type(app.container.querySelector('input[name="joined_on"]'), '2019-04-01');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(app.text()).toContain('Bitte gib ein gültiges Datum ein.');
    expect(heading(app.container)?.textContent).toBe('Du im Verein');
  });

  it.each([
    ['Später', 'later'],
    ['Jetzt nicht', 'dismissed'],
  ] as const)('"%s" leaves without creating the member', async (label, state) => {
    const { app, api, bodies } = await atMemberStep();
    await click(memberSwitch(app.container));
    await type(app.container.querySelector('input[name="joined_on"]'), '2019-04-01');
    await click(button(app.container, label));
    await flush();
    expect(bodies).toEqual([]);
    expect(api.state.puts).toEqual([{ state, step: 2 }]);
    expect(heading(app.container)?.textContent).toBe('Willkommen bei TSV');
  });

  it('only says so when the account belongs to a member', async () => {
    const { app, bodies } = await atMemberStep({ member: true });
    expect(heading(app.container)?.textContent).toBe('Du im Verein');
    expect(memberSwitch(app.container)).toBeNull();
    expect(app.text()).toContain('Dein Zugang gehört zu einem Mitglied.');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(bodies).toEqual([]);
    expect(heading(app.container)?.textContent).toBe('Domain');
  });

  it('is skipped without core.members.write, also on the way back', async () => {
    const api = clubApi({ club: { name: 'TSV', color: null }, wizard: { state: 'open', step: 1 } });
    stubApi({ routes: api.routes, rights: rightsOnly('core.club.write') });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Dein Verein');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Domain');
    await click(button(app.container, 'Zurück'));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Dein Verein');
  });

  it('stays at the stored member step with core.members.write', async () => {
    const { app } = await atMemberStep({ rights: rightsOnly('core.club.write', 'core.members.write') });
    expect(heading(app.container)?.textContent).toBe('Du im Verein');
    expect(progress(app.container)).toBe('Schritt 3 von 5');
  });

  it('goes on from the stored member step without core.members.write', async () => {
    const { app } = await atMemberStep({ rights: rightsOnly('core.club.write') });
    expect(heading(app.container)?.textContent).toBe('Domain');
    expect(progress(app.container)).toBe('Schritt 4 von 5');
  });

  it('stays at the stored member step while the rights are unknown and goes on once they lack core.members.write', async () => {
    let rights: () => Response = () => jsonResponse({ error: 'internal' }, 500);
    const api = clubApi({ club: { name: 'TSV', color: null }, wizard: { state: 'open', step: 2 } });
    stubApi({ routes: { ...api.routes, 'GET /api/v1/me/rights': () => rights() } });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Du im Verein');
    // The rights arrive after the wizard state: coming back to the window asks again.
    rights = () => jsonResponse(rightsOnly('core.club.write'));
    await act(async () => document.dispatchEvent(new Event('visibilitychange')));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Domain');
    expect(progress(app.container)).toBe('Schritt 4 von 5');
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
    expect(!!app.container.querySelector(SETUP_CARD)).toBe(shown);
  });

  it.each([
    ['de', 'Jetzt nicht', 'Die Erinnerung ist ausgeblendet. Den Assistenten findest du jederzeit wieder unter „Verwaltung → Verein“.'],
    ['en', 'Not now', 'The reminder is hidden. You can find the wizard again at any time under “Administration → Club”.'],
  ] as const)('"Not now" on the card says where the wizard is (%s)', async (language, label, note) => {
    const api = clubApi({ wizard: { state: 'open', step: 0 } });
    stubApi({ routes: api.routes });
    const app = await renderApp({ settings: { scheme: 'system', language } });
    await flush();
    const card = app.container.querySelector(SETUP_CARD)!;
    await click(button(card, label));
    await flush();
    expect(app.container.querySelector(SETUP_CARD)).toBeNull();
    const status = [...app.container.querySelectorAll('[role="status"]')].find((e) => e.textContent === note);
    expect(status).toBeTruthy();
    expect(document.activeElement).toBe(status);
  });

  it('asks the core once for the wizard, for the desk card and the start page of the administration', async () => {
    const api = clubApi({ wizard: { state: 'later', step: 1 } });
    const fetchMock = stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    expect(app.container.querySelector(SETUP_CARD)).toBeTruthy();
    await click(settingsButton(app.container));
    await click(button(app.container, 'Verwaltung'));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Verwaltung');
    const hint = app.container.querySelector('main section[aria-labelledby="admin-wizard-title"]');
    expect(hint?.textContent).toContain('Der Verein ist noch nicht fertig eingerichtet');
    expect(hint?.querySelector('a')?.getAttribute('href')).toBe(CLUB_WIZARD_PATH);
    expect(calls(fetchMock).filter((c) => c === `GET ${WIZARD}`)).toHaveLength(1);
  });

  it('lets the card buttons wrap', async () => {
    const api = clubApi({ wizard: { state: 'open', step: 0 } });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    const card = app.container.querySelector(SETUP_CARD)!;
    for (const label of ['Weiter', 'Jetzt nicht']) {
      expect(button(card, label).className).toContain('whitespace-normal');
    }
  });

  it('shows no card on 403', async () => {
    const api = clubApi({ forbidden: true });
    const fetchMock = stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    expect(calls(fetchMock)).toContain(`GET ${WIZARD}`);
    expect(app.container.querySelector(SETUP_CARD)).toBeNull();
    expect(app.text()).not.toContain('Verein fertig einrichten');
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
