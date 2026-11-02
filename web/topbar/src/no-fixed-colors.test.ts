import { describe, expect, it } from 'vitest';
import { NAV_STYLES } from './nav-styles';
import { STYLES } from './styles';

// Like web/app: colours only from the M3 tokens. fallback-colors.ts is the
// one exception, checked against the theme in fallback-colors.test.ts.
const sources = import.meta.glob(['./**/*.{ts,css}', '!./**/*.test.ts', '!./fallback-colors.ts'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

const FIXED = [/#[0-9a-fA-F]{3,8}\b/, /\b(?:rgba?|hsla?|oklch|oklab|hwb|lab|lch)\(/, /\b(?:black|white|red|green|blue|gray|grey)\b\s*[;!}]/];

describe('sources of topbar and nav', () => {
  it('found files to check', () => {
    expect(Object.keys(sources).length).toBeGreaterThanOrEqual(9);
  });

  for (const [file, content] of Object.entries(sources)) {
    it(`${file} uses no fixed colours`, () => {
      for (const re of FIXED) expect(content).not.toMatch(re);
    });
  }

  it.each([
    ['topbar', STYLES],
    ['nav', NAV_STYLES],
  ])('every colour of the %s styles is an M3 role with its fallback', (prefix, styles) => {
    const colours = styles.match(/(?:^|[\s;{])(?:color|background|outline|box-shadow):[^;]*/g) ?? [];
    expect(colours.length).toBeGreaterThan(10);
    for (const c of colours) {
      if (/:\s*(?:transparent|inherit|0|none)\s*$/.test(c) || !/var\(|color-mix/.test(c)) {
        expect(c).toMatch(/:\s*(?:transparent|inherit|0|none)\s*$|currentColor/);
        continue;
      }
      for (const v of c.match(/var\(--md-sys-color-[\w-]+/g) ?? []) {
        expect(c).toContain(`${v}, var(--vos-${prefix}-${v.slice('var(--md-sys-color-'.length)})`);
      }
    }
  });
});
