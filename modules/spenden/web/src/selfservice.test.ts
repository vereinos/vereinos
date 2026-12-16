import { describe, expect, it } from 'vitest';
import manifest from '../../../../modules/spenden/module.json';
import { NAV_ITEMS } from './lib/nav';
import de from './locales/de.json';
import en from './locales/en.json';

describe('"Für mich" (provides.self_service)', () => {
  it('module.json names "Meine Spenden" with the title and the route of the page', () => {
    const self = manifest.provides.self_service;
    expect(self.name.de).toBe(de.mine.title);
    expect(self.name.en).toBe(en.mine.title);
    expect(self.path).toBe(NAV_ITEMS.find((i) => i.labelKey === 'mine.nav')!.to);
    expect(self.path).toBe('/mine');
  });
});
