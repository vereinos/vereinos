import { describe, expect, it, vi } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { detectLanguage, LANGUAGES } from './i18n';
import { click, flush, renderApp } from './test/render';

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
      vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')));

      // No fallback language: every key must exist in the language itself.
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const home = await renderApp({ settings: { scheme: 'system', language }, i18nOptions });
      await flush();
      await click(home.container.querySelector('button[aria-expanded]'));
      const notFound = await renderApp({
        path: '/gibt-es-nicht',
        settings: { scheme: 'system', language },
        i18nOptions,
      });

      expect(missing).toEqual([]);
      expect(home.text()).toContain(language === 'de' ? 'Willkommen' : 'Welcome');
      expect(home.text()).toContain(language === 'de' ? 'Kern nicht erreichbar' : 'Core not reachable');
      expect(notFound.text()).toContain(language === 'de' ? 'Seite nicht gefunden' : 'Page not found');
    });
  }
});
