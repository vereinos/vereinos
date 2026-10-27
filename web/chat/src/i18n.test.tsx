import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { detectLanguage, LANGUAGES } from './i18n';
import { button, click, conversation, flush, json, message, renderApp, stubApi } from './test/helpers';
import { screen } from './test/setup';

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

describe('screens', () => {
  for (const language of LANGUAGES) {
    it(`render in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      stubApi({
        'GET /api/v1/conversations': () =>
          json({
            conversations: [
              conversation({ id: 1, unread: 2, muted: true, last_message: { id: 3, created_at: '2026-10-26T09:00:00Z' } }),
              conversation({ id: 2, kind: 'group', name: 'Vorstand' }),
            ],
          }),
        'GET /api/v1/conversations/1/messages': () =>
          json({
            messages: [
              message({
                id: 1,
                edited_at: '2026-10-26T09:01:00Z',
                attachments: [
                  { id: 1, name: 'a.jpg', type: 'image/jpeg', size: 2048, image: true, thumbnail: true },
                  { id: 2, name: 'b.pdf', type: 'application/pdf', size: 20, image: false, thumbnail: false },
                ],
              }),
              message({ id: 2, deleted_at: '2026-10-26T09:02:00Z', body: '' }),
              message({ id: 3, author: null }),
            ],
          }),
        'POST /api/v1/conversations/1/messages': () => json({ error: 'rate_limited' }, 429),
        'PUT /api/v1/conversations/1/mute': (init) => json({ conversation_id: 1, muted: JSON.parse(String(init?.body)).muted }),
      });
      screen.width = 375;
      const { container } = await renderApp({ path: '/c/1', language, i18nOptions });
      const field = container.querySelector('textarea');
      expect(field).not.toBeNull();
      await click(button(container, language === 'de' ? 'Optionen zum Gespräch' : 'Conversation options'));
      await click(button(container, language === 'de' ? 'Stummschaltung aufheben' : 'Unmute'));
      await click(button(container, language === 'de' ? 'Optionen zum Gespräch' : 'Conversation options'));
      await click(button(container, language === 'de' ? 'Stummschalten' : 'Mute'));
      await click(button(container, language === 'de' ? 'Zurück zu den Gesprächen' : 'Back to the conversations'));
      await click(button(container, language === 'de' ? 'Weitere Optionen' : 'More options'));
      await click(button(container, language === 'de' ? 'Neues Gespräch' : 'New conversation'));
      await flush();
      expect(missing).toEqual([]);
    });
  }
});
