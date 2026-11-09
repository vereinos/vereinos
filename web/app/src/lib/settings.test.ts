import { describe, expect, it } from 'vitest';
import { loadSettings, resolveMode, saveSettings, STORAGE_KEY } from './settings';

describe('settings', () => {
  it('defaults to system scheme and the browser language', () => {
    expect(loadSettings(['en-US'])).toEqual({ scheme: 'system', language: 'en' });
    expect(loadSettings(['fr'])).toEqual({ scheme: 'system', language: 'en' });
  });

  it('round-trips through localStorage', () => {
    saveSettings({ scheme: 'dark', language: 'en' });
    expect(loadSettings(['de'])).toEqual({ scheme: 'dark', language: 'en' });
  });

  it.each([
    ['not json', { scheme: 'system', language: 'de' }],
    ['null', { scheme: 'system', language: 'de' }],
    ['{"scheme":"neon","language":"fr"}', { scheme: 'system', language: 'de' }],
    ['{"scheme":"light"}', { scheme: 'light', language: 'de' }],
    // A known language that is not offered yet is detected anew.
    ['{"scheme":"dark","language":"pl"}', { scheme: 'dark', language: 'de' }],
  ])('ignores invalid stored value %s', (raw, want) => {
    window.localStorage.setItem(STORAGE_KEY, raw);
    expect(loadSettings(['de'])).toEqual(want);
  });

  it('resolves the system scheme', () => {
    expect(resolveMode('system', true)).toBe('dark');
    expect(resolveMode('system', false)).toBe('light');
    expect(resolveMode('light', true)).toBe('light');
    expect(resolveMode('dark', false)).toBe('dark');
  });
});
