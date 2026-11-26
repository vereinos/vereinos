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
      groups: [],
      selfService: [],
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

  it('keeps valid menu groups and leaves out pages that do not fit', () => {
    const base = { account: { displayName: 'Erika' }, coreUrl: 'https://verein.example', modules: [], counters: {} };
    const kasse = { module: 'finanzen', label: { de: 'Kassenbuch', en: 'Cash book' }, icon: 'list', url: 'https://finanzen-abcdefgh.verein.example/' };
    const fees = { module: 'beitraege', label: { de: 'Beiträge', en: 'Fees' }, url: 'https://beitraege-abcdefgh.verein.example/' };
    const d = parseTopbar({
      ...base,
      groups: [
        {
          id: 'finanzen',
          name: { de: 'Finanzen', en: 'Finances' },
          url: 'https://finanzen-abcdefgh.verein.example/',
          pages: [
            kasse,
            { ...kasse, url: 'javascript:alert(1)' },
            { ...kasse, icon: 'rocket' },
            { ...kasse, icon: 3 },
            { ...kasse, url: '/relativ' },
            { ...kasse, label: { de: 3 } },
            { ...kasse, module: 'Böse' },
            'x',
            fees,
          ],
        },
        // Without a valid page the group is left out.
        { id: 'leer', name: { de: 'Leer' }, url: 'https://x.verein.example/', pages: [{ ...kasse, url: 'javascript:alert(1)' }] },
        { id: 'ohne-url', name: { de: 'Ohne' }, url: 'javascript:alert(1)', pages: [kasse] },
        { id: 'Groß', name: { de: 'Groß' }, url: 'https://x.verein.example/', pages: [kasse] },
        { id: 'namenlos', name: {}, url: 'https://x.verein.example/', pages: [kasse] },
      ],
    });
    expect(d?.groups).toEqual([
      {
        id: 'finanzen',
        name: { de: 'Finanzen', en: 'Finances' },
        url: 'https://finanzen-abcdefgh.verein.example/',
        pages: [kasse, fees],
      },
    ]);
  });

  it('reads missing or broken groups as none', () => {
    const base = { account: { displayName: 'Erika' }, coreUrl: 'https://verein.example', modules: [], counters: {} };
    for (const groups of [undefined, null, {}, 'x', [null, 3]]) {
      expect(parseTopbar({ ...base, groups })?.groups).toEqual([]);
    }
  });

  it('keeps valid pages for members and leaves out those that do not fit', () => {
    const base = { account: { displayName: 'Ida' }, coreUrl: 'https://verein.example', modules: [], counters: {} };
    const mine = { module: 'spenden', name: { de: 'Meine Spenden', en: 'My donations' }, url: 'https://spenden-abcdefgh.verein.example/mine' };
    const onlyEn = { module: 'beitraege', name: { en: 'Payments' }, url: 'https://beitraege-abcdefgh.verein.example/' };
    const d = parseTopbar({
      ...base,
      selfService: [
        mine,
        { ...mine, url: 'javascript:alert(1)' },
        { ...mine, url: '/mine' },
        { ...mine, name: {} },
        { ...mine, name: { de: ' ', en: '' } },
        { ...mine, name: { fr: 'Mes dons' } },
        { ...mine, module: 'Böse' },
        { url: mine.url, name: mine.name },
        'x',
        onlyEn,
      ],
    });
    expect(d?.selfService).toEqual([mine, onlyEn]);
  });

  it('reads missing or broken pages for members as none', () => {
    const base = { account: { displayName: 'Ida' }, coreUrl: 'https://verein.example', modules: [], counters: {} };
    for (const selfService of [undefined, null, {}, 'x', [null, 3]]) {
      expect(parseTopbar({ ...base, selfService })?.selfService).toEqual([]);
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
