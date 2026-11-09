import { describe, expect, it } from 'vitest';
import { detectLanguage, isLanguage, isOffered, LANGUAGES, type Language } from './languages';

const OFFERED: readonly Language[] = ['de', 'en'];

describe('LANGUAGES', () => {
  it('has the 24 EU languages and Simplified Chinese', () => {
    expect(LANGUAGES).toHaveLength(25);
    expect(new Set(LANGUAGES).size).toBe(25);
    expect(LANGUAGES).toContain('zh-Hans');
  });

  it.each([
    ['de', true],
    ['zh-Hans', true],
    ['zh', false],
    ['DE', false],
    [undefined, false],
  ])('isLanguage(%j) → %s', (value, want) => {
    expect(isLanguage(value)).toBe(want);
  });

  it('isOffered only knows the offered languages', () => {
    expect(isOffered('de', OFFERED)).toBe(true);
    expect(isOffered('fr', OFFERED)).toBe(false);
    expect(isOffered('fr', [...OFFERED, 'fr'])).toBe(true);
  });
});

describe('detectLanguage', () => {
  it.each([
    [['fr', 'pl'], 'en'],
    [['de-AT'], 'de'],
    [['fr-FR', 'de-AT'], 'de'],
    [['en-GB', 'de'], 'en'],
    [['EN'], 'en'],
    [[], 'en'],
    [['zh-CN'], 'en'], // not offered
  ])('%j → %s', (preferred, want) => {
    expect(detectLanguage(preferred, OFFERED)).toBe(want);
  });

  it.each([
    [['zh'], 'zh-Hans'],
    [['zh-CN'], 'zh-Hans'],
    [['zh-SG', 'de'], 'zh-Hans'],
    [['zh-Hans-CN'], 'zh-Hans'],
    [['zh-TW'], 'en'],
    [['zh-HK', 'de'], 'de'],
    [['zh-Hant'], 'en'],
  ])('%j → %s with zh-Hans offered', (preferred, want) => {
    expect(detectLanguage(preferred, [...OFFERED, 'zh-Hans'])).toBe(want);
  });
});
