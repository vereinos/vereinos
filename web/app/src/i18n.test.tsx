import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { detectLanguage, LANGUAGES } from './i18n';
import { click, flush, NO_ACCOUNT, renderApp, SIGNED_OUT, stubApi } from './test/render';
import { stubWebAuthn } from './test/webauthn';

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
});

describe('detectLanguage', () => {
  it.each([
    [['en-GB', 'de'], 'en'],
    [['fr-FR', 'de-AT'], 'de'],
    [['fr', 'pl'], 'de'],
    [[], 'de'],
    [['EN'], 'en'],
  ])('%j → %s', (preferred, want) => {
    expect(detectLanguage(preferred)).toBe(want);
  });
});

describe('app shell translations', () => {
  for (const language of LANGUAGES) {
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
      const home = await renderApp({ settings, i18nOptions });
      await flush();
      await click(home.container.querySelector('button[aria-expanded]'));
      const notFound = await renderApp({ path: '/gibt-es-nicht', settings, i18nOptions });
      await flush();

      stubApi({ status: SIGNED_OUT });
      const signIn = await renderApp({ settings, i18nOptions });
      await flush();
      stubApi({ status: NO_ACCOUNT });
      stubWebAuthn();
      const setup = await renderApp({ settings, i18nOptions });
      await flush();
      await click(setup.container.querySelector('button[type="submit"]'));

      expect(missing).toEqual([]);
      expect(home.text()).toContain(language === 'de' ? 'Willkommen' : 'Welcome');
      expect(home.text()).toContain(language === 'de' ? 'Kern nicht erreichbar' : 'Core not reachable');
      expect(notFound.text()).toContain(language === 'de' ? 'Seite nicht gefunden' : 'Page not found');
      expect(signIn.text()).toContain(language === 'de' ? 'Mit Passkey anmelden' : 'Sign in with passkey');
      expect(signIn.text()).toContain(language === 'de' ? 'unterstützt Passkeys nicht' : 'does not support passkeys');
      expect(setup.text()).toContain(language === 'de' ? 'Passkey erstellen' : 'Create passkey');
      expect(setup.text()).toContain(language === 'de' ? 'Bitte gib den Einmal-Code ein.' : 'Please enter the one-time code.');
    });
  }
});
