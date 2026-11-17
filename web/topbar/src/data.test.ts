import { describe, expect, it } from 'vitest';
import { badge, initials, moduleName, parseTopbar, safeUrl } from './data';

describe('parseTopbar', () => {
  it('keeps what fits the contract', () => {
    const d = parseTopbar({
      account: { displayName: 'Erika' },
      coreUrl: 'https://verein.example',
      modules: [
        { id: 'imkerei', name: { de: 'Imkerei', en: 3 }, url: 'https://imkerei-k7m2qx9a.verein.example/' },
        { id: 'boese', name: { de: 'Böse' }, url: 'javascript:alert(1)' },
        { id: 'kaputt' },
      ],
      counters: { chat: { unread: 2.7, url: 'https://verein.example/chat' }, inbox: { unread: '3', url: 'https://x.example' }, desk: { unread: 1, url: 'https://x.example' } },
    });
    expect(d).toEqual({
      displayName: 'Erika',
      coreUrl: 'https://verein.example',
      modules: [{ id: 'imkerei', name: { de: 'Imkerei' }, url: 'https://imkerei-k7m2qx9a.verein.example/' }],
      guest: false,
      counters: { chat: { unread: 2, url: 'https://verein.example/chat' } },
    });
  });

  it('reads account.guest only as true', () => {
    const base = { coreUrl: 'https://verein.example', modules: [], counters: {} };
    expect(parseTopbar({ ...base, account: { displayName: 'Tom', guest: true } })?.guest).toBe(true);
    for (const guest of [undefined, null, false, 'true', 1, {}]) {
      expect(parseTopbar({ ...base, account: { displayName: 'Erika', guest } })?.guest).toBe(false);
    }
  });

  it('reads account.language only as a known code', () => {
    const base = { coreUrl: 'https://verein.example', modules: [], counters: {} };
    expect(parseTopbar({ ...base, account: { displayName: 'Erika', language: 'en' } })?.language).toBe('en');
    expect(parseTopbar({ ...base, account: { displayName: 'Erika', language: 'zh-Hans' } })?.language).toBe('zh-Hans');
    for (const language of [undefined, null, '', 'xx', 'EN', '../en', 3]) {
      expect(parseTopbar({ ...base, account: { displayName: 'Erika', language } })).not.toHaveProperty('language');
    }
  });

  it('reads admin only with a safe URL', () => {
    const base = { account: { displayName: 'Erika' }, coreUrl: 'https://verein.example', modules: [], counters: {} };
    expect(parseTopbar({ ...base, admin: { url: 'https://verein.example/verwaltung' } })?.admin).toEqual({ url: 'https://verein.example/verwaltung' });
    for (const admin of [undefined, null, true, {}, { url: 3 }, { url: 'javascript:alert(1)' }, { url: '/verwaltung' }]) {
      expect(parseTopbar({ ...base, admin })).not.toHaveProperty('admin');
    }
  });

  it.each([null, [], 'x', {}, { account: {} }, { account: { displayName: 1 } }])('refuses %j', (body) => {
    expect(parseTopbar(body)).toBeUndefined();
  });
});

describe('helpers', () => {
  it('safeUrl accepts only http(s)', () => {
    expect(safeUrl('https://a.example/x')).toBe('https://a.example/x');
    for (const bad of ['javascript:alert(1)', 'data:text/html,x', '/relative', '', 7]) expect(safeUrl(bad)).toBeUndefined();
  });

  it('badge caps at 99+', () => {
    expect([1, 99, 100, 120].map(badge)).toEqual(['1', '99', '99+', '99+']);
  });

  it('initials take first and last word', () => {
    expect(initials('Erika Mustermann')).toBe('EM');
    expect(initials('  anna  ')).toBe('A');
    expect(initials('Jean Paul Sartre')).toBe('JS');
    expect(initials('Ölaf über')).toBe('ÖÜ');
    expect(initials('')).toBe('');
  });

  it('moduleName falls back to English, German and the ID', () => {
    expect(moduleName({ id: 'a', name: { de: 'D', en: 'E' }, url: '' }, 'en')).toBe('E');
    expect(moduleName({ id: 'a', name: { en: 'E' }, url: '' }, 'de')).toBe('E');
    expect(moduleName({ id: 'a', name: { de: 'D' }, url: '' }, 'en')).toBe('D');
    expect(moduleName({ id: 'a', name: {}, url: '' }, 'de')).toBe('a');
  });
});
