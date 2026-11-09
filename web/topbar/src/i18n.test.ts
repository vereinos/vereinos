import { afterEach, describe, expect, it } from 'vitest';
import { LANGUAGES } from '@vereinos/ui/lib/languages';
import { languageOf, MESSAGES, plural, translate } from './i18n';

const saved = { ...MESSAGES };

afterEach(() => {
  Object.assign(MESSAGES, saved);
  document.documentElement.removeAttribute('lang');
});

describe('MESSAGES', () => {
  it('has the texts of every language, the placeholders empty', () => {
    expect(Object.keys(MESSAGES).sort()).toEqual([...LANGUAGES].sort());
    for (const lng of LANGUAGES) {
      if (lng !== 'de' && lng !== 'en') expect(MESSAGES[lng], lng).toEqual({});
    }
  });
});

describe('translate', () => {
  it.each([
    ['en', 'Profile of A'],
    ['de', 'Profil von A'],
    ['fr', 'Profile of A'],
  ] as const)('fills in {{name}} (%s)', (lang, want) => {
    expect(translate(lang, 'profileOf', { name: 'A' })).toBe(want);
  });

  it('allows spaces in the placeholder and leaves {x} and unknown names alone', () => {
    MESSAGES.pl = { profileOf: '{{ name }} {name} {{other}}' };
    expect(translate('pl', 'profileOf', { name: 'A' })).toBe('A {name} {{other}}');
  });

  it('shows English for an empty text, then German', () => {
    MESSAGES.pl = { profile: '', security: 'Bezpieczeństwo' };
    expect(translate('pl', 'profile')).toBe('Profile');
    expect(translate('pl', 'security')).toBe('Bezpieczeństwo');
    MESSAGES.en = { ...saved.en, profile: '' };
    expect(translate('pl', 'profile')).toBe('Profil');
  });
});

describe('plural', () => {
  it.each([
    [1, '1 unread chat message'],
    [3, '3 unread chat messages'],
  ])('uses the forms of English (%i)', (count, want) => {
    expect(plural('en', 'chatUnread', count)).toBe(want);
  });

  it('uses every CLDR form and falls back to _other', () => {
    MESSAGES.pl = { chatUnread_one: 'one {{count}}', chatUnread_few: 'few {{count}}', chatUnread_other: 'other {{count}}' };
    expect(plural('pl', 'chatUnread', 1)).toBe('one 1');
    expect(plural('pl', 'chatUnread', 3)).toBe('few 3');
    expect(plural('pl', 'chatUnread', 5)).toBe('other 5'); // _many is missing
    MESSAGES.pl = { chatUnread_other: 'other {{count}}' };
    expect(plural('pl', 'chatUnread', 3)).toBe('other 3');
  });

  it('shows English with its own forms when the language has none', () => {
    MESSAGES.pl = { chatUnread_few: '' };
    expect(plural('pl', 'chatUnread', 1)).toBe('1 unread chat message');
    expect(plural('pl', 'chatUnread', 3)).toBe('3 unread chat messages');
  });
});

describe('languageOf', () => {
  const bar = (lang?: string) => {
    const el = document.createElement('div');
    if (lang !== undefined) el.setAttribute('lang', lang);
    return el;
  };

  it.each([
    ['fr', 'en'],
    ['de-AT', 'de'],
    ['DE', 'de'],
    ['en-GB', 'en'],
    ['zh-CN', 'en'],
  ])('lang="%s" → %s', (lang, want) => {
    expect(languageOf(bar(lang))).toBe(want);
  });

  it('follows <html lang> without its own and falls back to English', () => {
    document.documentElement.lang = 'de';
    expect(languageOf(bar())).toBe('de');
    expect(languageOf(bar(''))).toBe('de');
    document.documentElement.removeAttribute('lang');
    expect(languageOf(bar())).toBe('en');
  });
});
