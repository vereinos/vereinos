import { act } from 'react';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { App } from './app';
import { SettingsProvider } from './lib/settings-context';
import de from './locales/de.json';
import en from './locales/en.json';
import { createI18n, detectLanguage, LANGUAGES, loadLanguage, OFFERED, SOURCE_LANGUAGES } from './i18n';
import { click, flush, jsonResponse, NO_ACCOUNT, render, renderApp, settingsButton, SIGNED_IN, SIGNED_OUT, stubApi, unmountAll } from './test/render';
import { setupDesk } from './test/desk';
import { stubWebAuthn } from './test/webauthn';

// Polish arrives only when the test lets it, to see the texts in between.
const polish = vi.hoisted(() => {
  let release = () => {};
  const arrived = new Promise<void>((resolve) => (release = resolve));
  return { arrived, release: () => release() };
});
vi.mock('./locales/pl.json', async () => {
  await polish.arrived;
  return { default: {} };
});

function keys(obj: object, prefix = ''): string[] {
  return Object.entries(obj).flatMap(([k, v]) =>
    typeof v === 'object' && v !== null ? keys(v, `${prefix}${k}.`) : [`${prefix}${k}`],
  );
}

describe('locales', () => {
  it('de and en have the same keys', () => {
    expect(keys(de).sort()).toEqual(keys(en).sort());
  });

  it('have no empty texts', () => {
    for (const [name, locale] of Object.entries({ de, en })) {
      const empty = keys(locale).filter(
        (k) => !k.split('.').reduce<unknown>((o, p) => (o as Record<string, unknown>)[p], locale),
      );
      expect(empty, name).toEqual([]);
    }
  });

  it('has a file for every language and a name for each', () => {
    const files = Object.keys(import.meta.glob('./locales/*.json')).map((f) => f.slice('./locales/'.length, -'.json'.length));
    expect(files.sort()).toEqual([...LANGUAGES].sort());
    for (const lng of LANGUAGES) {
      expect(de.language[lng], lng).toBeTruthy();
      expect(en.language[lng], lng).toBe(de.language[lng]);
    }
  });
});

describe('detectLanguage', () => {
  it.each([
    [['en-GB', 'de'], 'en'],
    [['fr-FR', 'de-AT'], 'de'],
    [['de-AT'], 'de'],
    [['fr', 'pl'], 'en'],
    [[], 'en'],
    [['EN'], 'en'],
    [['zh-CN'], 'en'], // not offered yet
  ])('%j → %s', (preferred, want) => {
    expect(detectLanguage(preferred)).toBe(want);
  });

  it.each([
    [['zh'], 'zh-Hans'],
    [['zh-CN'], 'zh-Hans'],
    [['zh-SG', 'de'], 'zh-Hans'],
    [['zh-Hans'], 'zh-Hans'],
    [['zh-Hans-CN'], 'zh-Hans'],
    [['zh-TW'], 'en'],
    [['zh-HK', 'de'], 'de'],
    [['zh-Hant'], 'en'],
  ])('%j → %s once zh-Hans is offered', (preferred, want) => {
    expect(detectLanguage(preferred, [...OFFERED, 'zh-Hans'])).toBe(want);
  });
});

describe('languages other than de and en', () => {
  it('are loaded on demand and fall back to English per key', async () => {
    const i18n = createI18n('de');
    expect(i18n.hasResourceBundle('fr', 'translation')).toBe(false);
    // Only one of two texts is translated, one more is empty.
    const fr = async () => ({ app: { name: 'VereinOS (fr)' }, help: { title: '' } });
    await loadLanguage(i18n, 'fr', { fr });
    await i18n.changeLanguage('fr');
    expect(i18n.t('app.name')).toBe('VereinOS (fr)');
    expect(i18n.t('help.title')).toBe(en.help.title);
    expect(i18n.t('home.title')).toBe(en.home.title);
  });

  it('load the real placeholder file and show English', async () => {
    const i18n = createI18n('en');
    await loadLanguage(i18n, 'sk');
    expect(i18n.hasResourceBundle('sk', 'translation')).toBe(true);
    await i18n.changeLanguage('sk');
    expect(i18n.t('help.title')).toBe(en.help.title);
  });

  it('keep the old texts while loading', async () => {
    stubApi({ status: SIGNED_OUT });
    document.documentElement.lang = 'de';
    // The app runs in German while the settings ask for Polish.
    const i18n = createI18n('de');
    const app = await render(
      <I18nextProvider i18n={i18n}>
        <MemoryRouter>
          <SettingsProvider initial={{ scheme: 'system', language: 'pl' }}>
            <App />
          </SettingsProvider>
        </MemoryRouter>
      </I18nextProvider>,
    );
    await flush();
    expect(app.text()).toContain('Mit Passkey anmelden');
    expect(document.documentElement.lang).toBe('de');
    await act(async () => polish.release());
    await flush();
    expect(i18n.language).toBe('pl');
    expect(document.documentElement.lang).toBe('pl');
    expect(app.text()).toContain('Sign in with passkey');
  });
});

describe('app shell translations', () => {
  for (const language of SOURCE_LANGUAGES) {
    it(`renders in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      stubApi({ routes: { 'GET /vos/health': () => Promise.reject(new TypeError('offline')) } });

      // No fallback language: every key must exist in the language itself.
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const settings = { scheme: 'system' as const, language };
      // One app at a time: each is checked, then unmounted before the next renders.
      const home = await renderApp({ settings, i18nOptions });
      await flush();
      await click(settingsButton(home.container));
      expect(home.text()).toContain(language === 'de' ? 'Willkommen' : 'Welcome');
      expect(home.text()).toContain(language === 'de' ? 'Kern nicht erreichbar' : 'Core not reachable');
      unmountAll();
      const notFound = await renderApp({ path: '/gibt-es-nicht', settings, i18nOptions });
      await flush();
      expect(notFound.text()).toContain(language === 'de' ? 'Seite nicht gefunden' : 'Page not found');
      unmountAll();

      stubApi({ status: SIGNED_OUT });
      const signIn = await renderApp({ settings, i18nOptions });
      await flush();
      expect(signIn.text()).toContain(language === 'de' ? 'Mit Passkey anmelden' : 'Sign in with passkey');
      expect(signIn.text()).toContain(language === 'de' ? 'unterstützt Passkeys nicht' : 'does not support passkeys');
      unmountAll();
      stubApi({ status: NO_ACCOUNT });
      stubWebAuthn();
      const setup = await renderApp({ settings, i18nOptions });
      await flush();
      await click(setup.container.querySelector('button[type="submit"]'));
      expect(setup.text()).toContain(language === 'de' ? 'Passkey erstellen' : 'Create passkey');
      expect(setup.text()).toContain(language === 'de' ? 'Bitte gib den Einmal-Code ein.' : 'Please enter the one-time code.');

      expect(missing).toEqual([]);
    });
  }
});

describe('security and recovery translations', () => {
  for (const language of SOURCE_LANGUAGES) {
    it(`renders in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const settings = { scheme: 'system' as const, language };
      const status = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: true } } };
      stubApi({
        status,
        routes: {
          'GET /api/v1/auth/passkeys': () =>
            jsonResponse({ passkeys: [{ id: 'a', name: '', created_at: '2026-10-01T08:00:00Z', synced: true }] }),
          'DELETE /api/v1/auth/totp': () => jsonResponse({ error: 'reauth_required' }, 403),
        },
      });
      stubWebAuthn();
      const de = language === 'de';
      const security = await renderApp({ path: '/konto/sicherheit', settings, i18nOptions });
      await flush();
      const card = security.container.querySelector('section[aria-labelledby="totp-title"]')!;
      await click(card.querySelector('button'));
      const confirm = [...document.querySelectorAll('dialog')].find((d) => d.open)!;
      await click(confirm.querySelectorAll('button')[1]!);
      await flush();
      expect(security.text()).toContain(de ? 'Passkey vom' : 'Passkey from');
      expect(security.text()).toContain(de ? 'Den letzten Passkey' : 'You cannot remove the last passkey');
      expect(document.body.textContent).toContain(de ? 'Bitte bestätigen' : 'Please confirm');
      unmountAll();

      stubApi({ status: SIGNED_OUT });
      window.history.replaceState(null, '', '/wiederherstellen#x');
      const recover = await renderApp({ path: '/wiederherstellen', settings, i18nOptions });
      await flush();
      expect(recover.text()).toContain(de ? 'Neuen Passkey erstellen' : 'Create new passkey');
      unmountAll();
      window.history.replaceState(null, '', '/');
      const invalid = await renderApp({ path: '/wiederherstellen', settings, i18nOptions });
      await flush();
      expect(invalid.text()).toContain(de ? 'Dieser Link gilt nicht' : 'This link is not valid');

      expect(missing).toEqual([]);
    });
  }
});

describe('external sign-in translations', () => {
  it('has a text for every error kind and every code after the provider', () => {
    const kinds = [
      'externalFailed',
      'externalUnknown',
      'externalInUse',
      'externalExists',
      'providerUnavailable',
      'providerOff',
      'lastSignIn',
      'lastFactor',
      'secondFactorRequired',
    ];
    const codes = ['externalFailed', 'externalUnknown', 'externalInUse', 'externalExists', 'invalidToken', 'general'];
    for (const locale of [de, en]) {
      const auth = locale.auth as unknown as Record<string, Record<string, unknown>>;
      for (const k of kinds) expect(auth.error?.[k], k).toBeTruthy();
      const errors = (auth.external as { errors: Record<string, string> }).errors;
      for (const c of codes) expect(errors[c], c).toBeTruthy();
    }
  });

  for (const language of SOURCE_LANGUAGES) {
    it(`renders in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const settings = { scheme: 'system' as const, language };
      const providers = () => jsonResponse([{ id: 'google', name: 'Google' }]);
      const factorless = (sf: Record<string, unknown>) => ({
        ...SIGNED_IN,
        account: { ...SIGNED_IN.account, factors: { passkeys: 0, totp: false } },
        second_factor: { required: true, ...sf },
      });

      stubApi({ status: SIGNED_OUT, routes: { 'GET /api/v1/auth/external/providers': providers } });
      stubWebAuthn();
      const isDe = language === 'de';
      const signIn = await renderApp({ path: '/anmelden?fehler=external_unknown', settings, i18nOptions });
      await flush();
      expect(signIn.text()).toContain(isDe ? 'Mit Google anmelden' : 'Sign in with Google');
      expect(signIn.text()).toContain(isDe ? 'Diesen Zugang kennen wir nicht' : 'We do not know this account');
      unmountAll();

      window.history.replaceState(null, '', '/anmelden?schritt=zweiter-faktor#c1');
      stubApi({
        status: SIGNED_OUT,
        routes: {
          'POST /api/v1/auth/external/second/begin': () => jsonResponse({ ceremony: 'c1', options: {}, totp: true }),
        },
      });
      const second = await renderApp({ path: '/anmelden?schritt=zweiter-faktor#c1', settings, i18nOptions });
      await flush();
      await click(second.container.querySelector('button[type="submit"]'));
      window.history.replaceState(null, '', '/');
      expect(second.text()).toContain(isDe ? 'Anmeldung bestätigen' : 'Confirm sign-in');
      expect(second.text()).toContain(isDe ? 'Bitte gib den Code' : 'Please enter the code');
      unmountAll();

      stubApi({
        status: factorless({ enforced: false, logins_left: 3, notice: true }),
        routes: {
          'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [] }),
          'GET /api/v1/auth/external/providers': providers,
          'GET /api/v1/auth/external/identities': () =>
            jsonResponse({ identities: [{ provider: 'google', name: 'Google', created_at: '2026-10-01T08:00:00Z' }] }),
        },
      });
      const security = await renderApp({ path: '/konto/sicherheit?fehler=external_exists', settings, i18nOptions });
      await flush();
      const notice = [...document.querySelectorAll('dialog')].find((d) => d.open)!;
      expect(notice.textContent).toContain(isDe ? 'Noch 3 Anmeldungen' : '3 more sign-ins');
      await click([...notice.querySelectorAll('button')].pop()!); // later
      expect(security.text()).toContain(isDe ? 'Anmelden mit anderen Diensten' : 'Sign in with other services');
      expect(security.text()).toContain(isDe ? 'schon verknüpft' : 'already linked');
      unmountAll();

      stubApi({ status: factorless({ enforced: true, logins_left: 0, notice: true }) });
      const enforced = await renderApp({ path: '/', settings, i18nOptions });
      await flush();
      expect(enforced.text()).toContain(isDe ? 'Zweiten Faktor einrichten' : 'Set up a second factor');

      expect(missing).toEqual([]);
    });
  }
});

describe('accounts and invitation translations', () => {
  for (const language of SOURCE_LANGUAGES) {
    it(`renders in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const settings = { scheme: 'system' as const, language };
      const de = language === 'de';
      const member = {
        id: '00000000-0000-4000-8000-000000000001',
        given_name: 'Klaus',
        family_name: 'Kasse',
        joined_on: '2020-01-01',
        left_on: null,
        status: 'active',
      };
      const invite = { id: 'inv-1', member_id: member.id, created_at: '2026-10-22T08:00:00Z', expires_at: '2026-10-29T08:00:00Z' };
      stubApi({
        routes: {
          'GET /api/v1/members?status=all&limit=500&offset=0': () => jsonResponse({ members: [member], limit: 500, offset: 0 }),
          [`GET /api/v1/members/${member.id}`]: () => jsonResponse(member),
          'GET /api/v1/accounts': () =>
            jsonResponse({ accounts: [{ id: 'acc-1', display_name: 'Vorstand', created_at: '2026-10-01T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] }] }),
          'GET /api/v1/accounts/invites': () => jsonResponse({ invites: [invite] }),
          'POST /api/v1/accounts/invites': () =>
            jsonResponse({ ...invite, link: 'http://localhost:8300/einladung#t', qr: { size: 1, modules: 'AA==' } }, 201),
        },
      });
      const accounts = await renderApp({ path: '/verwaltung/konten', settings, i18nOptions });
      await flush();
      expect(accounts.text()).toContain(de ? 'Zugänge ohne Person' : 'Accounts without a person');
      unmountAll();
      const memberPage = await renderApp({ path: `/verwaltung/personen/${member.id}`, settings, i18nOptions });
      await flush();
      const newLink = [...memberPage.container.querySelectorAll('button')].find(
        (b) => b.textContent === (de ? 'Neuen Link erzeugen' : 'Create new link'),
      );
      await click(newLink!);
      await flush();
      const dialog = [...document.querySelectorAll('dialog')].find((d) => d.open);
      expect(memberPage.text()).toContain(de ? 'Zugang' : 'Account');
      expect(dialog?.textContent).toContain(de ? 'nur jetzt angezeigt' : 'shown only now');
      unmountAll();

      stubApi({ status: SIGNED_OUT });
      stubWebAuthn();
      window.history.replaceState(null, '', '/einladung#x');
      const invitePage = await renderApp({ path: '/einladung', settings, i18nOptions });
      await flush();
      await click(invitePage.container.querySelector('button[type="submit"]'));
      window.history.replaceState(null, '', '/');
      expect(invitePage.text()).toContain(de ? 'Mit Passkey annehmen' : 'Accept with passkey');
      expect(invitePage.text()).toContain(de ? 'Bitte gib einen Anzeigenamen ein.' : 'Please enter a display name.');
      unmountAll();
      const invalid = await renderApp({ path: '/einladung', settings, i18nOptions });
      await flush();
      expect(invalid.text()).toContain(de ? 'Dieser Einladungslink gilt nicht' : 'This invitation link is not valid');
      unmountAll();
      stubApi({ status: SIGNED_IN });
      window.history.replaceState(null, '', '/einladung#x');
      const signedIn = await renderApp({ path: '/einladung', settings, i18nOptions });
      await flush();
      window.history.replaceState(null, '', '/');
      expect(signedIn.text()).toContain(de ? 'Erst abmelden' : 'Sign out first');

      expect(missing).toEqual([]);
    });
  }
});

describe('home notice translations', () => {
  for (const language of SOURCE_LANGUAGES) {
    it(`renders in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const settings = { scheme: 'system' as const, language };
      stubApi({
        routes: {
          'GET /api/v1/accounts/notices': () =>
            jsonResponse({
              notices: [
                { id: 'last_admin_left', account_id: 'a', reason: 'member_left' },
                { id: 'last_admin_left', account_id: 'b', reason: 'member_erased' },
              ],
            }),
        },
      });
      const home = await renderApp({ settings, i18nOptions });
      await flush();
      expect(missing).toEqual([]);
      const de = language === 'de';
      expect(home.text()).toContain(de ? 'Handlungsbedarf' : 'Action needed');
      expect(home.text()).toContain(de ? 'ausgetreten ist oder austreten wird' : 'member who has left or is leaving');
      expect(home.text()).toContain(de ? 'gelöschten Mitglied' : 'member who was deleted');
      expect(home.text()).toContain(de ? 'Zu den Personen' : 'Go to people');
    });
  }
});

describe('club wizard translations', () => {
  it('has every clubWizard key in both languages', () => {
    const wizardKeys = (locale: object) => keys(locale).filter((k) => k.startsWith('clubWizard.'));
    expect(wizardKeys(de).length).toBeGreaterThan(30);
    expect(wizardKeys(de).sort()).toEqual(wizardKeys(en).sort());
  });

  for (const language of SOURCE_LANGUAGES) {
    it(`renders every step and the home card in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const settings = { scheme: 'system' as const, language };
      const de = language === 'de';
      stubApi({
        routes: {
          'GET /api/v1/club': () => jsonResponse({ name: '', color: null }),
          'GET /api/v1/club/wizard': () => jsonResponse({ state: 'open', step: 0 }),
          'GET /api/v1/desk': () => jsonResponse(setupDesk({ state: 'open', step: 0 })),
          'PUT /api/v1/club': () => jsonResponse({ error: 'invalid', fields: { name: 'too_long', color: 'invalid' } }, 400),
        },
      });
      const home = await renderApp({ settings, i18nOptions });
      await flush();
      await click(settingsButton(home.container));
      expect(home.text()).toContain(de ? 'Verein fertig einrichten' : 'Finish setting up the club');
      expect(home.text()).toContain(de ? '0 von 5 Schritten erledigt' : '0 of 5 steps done');
      expect(home.text()).toContain(de ? 'Verwaltung' : 'Administration');
      unmountAll();
      const wizard = await renderApp({ path: '/verwaltung/verein/einrichten', settings, i18nOptions });
      await flush();
      const texts = [wizard.text()];
      const submit = () => wizard.container.querySelector<HTMLButtonElement>('button[type="submit"]');
      await click(submit());
      await click(submit()); // without a name
      texts.push(wizard.text());
      const input = wizard.container.querySelector<HTMLInputElement>('input[name="club_name"]')!;
      await act(async () => {
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, 'TSV');
        input.dispatchEvent(new Event('input', { bubbles: true }));
      });
      await click(submit());
      await flush();
      texts.push(wizard.text());
      unmountAll();
      stubApi({
        routes: {
          'GET /api/v1/club': () => jsonResponse({ name: 'TSV', color: null }),
          'GET /api/v1/club/wizard': () => jsonResponse({ state: 'open', step: 4 }),
        },
      });
      const security = await renderApp({ path: '/verwaltung/verein/einrichten', settings, i18nOptions });
      await flush();
      expect(security.text()).toContain(de ? 'Zweite Person mit Administration einladen' : 'Invite a second person with administration');
      expect(security.text()).toContain(de ? 'Fertig' : 'Finish');
      unmountAll();
      stubApi({ routes: { 'GET /api/v1/club/wizard': () => jsonResponse({ error: 'forbidden' }, 403) } });
      const forbidden = await renderApp({ path: '/verwaltung/verein/einrichten', settings, i18nOptions });
      await flush();
      expect(forbidden.text()).toContain(de ? 'Frag eine Person mit Administration' : 'Ask a person with administration');
      unmountAll();
      stubApi({ routes: { 'GET /api/v1/club/wizard': () => jsonResponse({ state: 'later', step: 1 }) } });
      const admin = await renderApp({ path: '/verwaltung', settings, i18nOptions });
      await flush();
      expect(admin.text()).toContain(de ? 'Der Verein ist noch nicht fertig eingerichtet' : 'The club is not fully set up yet');
      expect(admin.text()).toContain(de ? 'Übersicht' : 'Overview');
      expect(admin.text()).toContain(de ? 'Welche Funktion welche Rechte hat.' : 'Which role holds which rights.');
      unmountAll();
      const club = await renderApp({ path: '/verwaltung/verein', settings, i18nOptions });
      await flush();
      expect(club.text()).toContain(de ? 'Verein einrichten' : 'Set up the club');
      expect(club.text()).toContain(de ? 'Domain und Zertifikate' : 'Domain and certificates');

      expect(missing).toEqual([]);
      expect(texts[0]).toContain(de ? 'Sprache wählen' : 'Choose a language');
      expect(texts[1]).toContain(de ? 'Bitte gib den Namen des Vereins ein.' : 'Please enter the name of the club.');
      expect(texts[1]).toContain('Petrol');
      expect(texts[2]).toContain(de ? 'höchstens 100 Zeichen lang' : 'at most 100 characters long');
      expect(texts[2]).toContain(de ? 'lässt sich nicht speichern' : 'cannot be saved');
    });
  }
});

// K5-ii-d: the texts the UX and UI reviews of K5-ii-c asked for, in both
// source languages.
describe('texts of K5-ii-d', () => {
  it.each([
    ['de', de, ['Eigener Mailserver (Relay)', '– 5 pro Minute', 'Link und QR-Code gelten trotzdem.', 'in Kürze', 'keiner deiner Abteilungen']],
    ['en', en, ['Own mail server (relay)', '– 5 per minute', 'The link and QR code are valid all the same.', 'soon', 'any of your departments']],
  ] as const)('%s', (_, lang, want) => {
    const got = [
      lang.mail.advanced.preset.relay,
      lang.mail.advanced.preset.freemail,
      lang.accounts.inviteDialog.mail.timedOut,
      lang.accounts.inviteDialog.mail.retrying,
      lang.broadcast.objection.admin.notFound,
    ];
    got.forEach((text, i) => expect(text).toContain(want[i]));
    expect(lang.mail.advanced.preset.freemail).not.toMatch(/\)\s*\(/);
    expect(lang.roles.right.core_mail_mandatory).toBeTruthy();
    expect(lang.roles.rightShort.core_mail_mandatory).toBeTruthy();
    expect(lang.modules.remove.mail).toBeTruthy();
  });
});
