import { describe, expect, it } from 'vitest';
import { loadSettings, resolveMode, saveSettings, STORAGE_KEY } from './settings';

describe('settings', () => {
  it('defaults to system scheme, the browser language and a rail with labels', () => {
    expect(loadSettings(['en-US'])).toEqual({ scheme: 'system', language: 'en', rail: 'labels' });
    expect(loadSettings(['fr'])).toEqual({ scheme: 'system', language: 'en', rail: 'labels' });
  });

  it.each(['labels', 'icons'] as const)('round-trips through localStorage with rail %s', (rail) => {
    saveSettings({ scheme: 'dark', language: 'en', rail });
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!)).toEqual({ scheme: 'dark', language: 'en', rail });
    expect(loadSettings(['de'])).toEqual({ scheme: 'dark', language: 'en', rail });
  });

  it.each([
    ['not json', { scheme: 'system', language: 'de', rail: 'labels' }],
    ['null', { scheme: 'system', language: 'de', rail: 'labels' }],
    ['{"scheme":"neon","language":"fr"}', { scheme: 'system', language: 'de', rail: 'labels' }],
    ['{"scheme":"light"}', { scheme: 'light', language: 'de', rail: 'labels' }],
    // A known language that is not offered yet is detected anew.
    ['{"scheme":"dark","language":"pl"}', { scheme: 'dark', language: 'de', rail: 'labels' }],
    ['{"scheme":"dark","language":"en","rail":"x"}', { scheme: 'dark', language: 'en', rail: 'labels' }],
    ['{"rail":null}', { scheme: 'system', language: 'de', rail: 'labels' }],
    ['{"rail":"ICONS"}', { scheme: 'system', language: 'de', rail: 'labels' }],
    ['{"rail":"icons"}', { scheme: 'system', language: 'de', rail: 'icons' }],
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
