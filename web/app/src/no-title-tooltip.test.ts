import { describe, expect, it } from 'vitest';

// Buttons explain themselves with <Tooltip> or <Hint>, not with title: a
// title shows late, never on keyboard focus or touch, and screen readers
// read it inconsistently (docs/architektur.md §7, "Kurzhilfe").
const sources = import.meta.glob(['./**/*.tsx', '!./**/*.test.tsx'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

/** The opening tags of Button and button, braces counted so that => inside does not end them. */
function buttonTags(source: string): string[] {
  const tags: string[] = [];
  for (const m of source.matchAll(/<(?:Button|button)\b/g)) {
    let depth = 0;
    let i = m.index + m[0].length;
    for (; i < source.length; i++) {
      const c = source[i];
      if (c === '{') depth++;
      else if (c === '}') depth--;
      else if (c === '>' && depth === 0) break;
    }
    tags.push(source.slice(m.index, i + 1));
  }
  return tags;
}

const TITLE = /\stitle=/;

describe('buttons', () => {
  it('finds the tags of a button', () => {
    expect(buttonTags('<Button onClick={() => go()} title="x">a</Button>')).toEqual(['<Button onClick={() => go()} title="x">']);
    expect(buttonTags('<button\n  type="button"\n  aria-label={t("a")}\n>').some((tag) => TITLE.test(tag))).toBe(false);
    expect(buttonTags('<Dialog title="x"><Button>a</Button></Dialog>')).toEqual(['<Button>']);
  });

  it('found files to check', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(5);
  });

  for (const [file, content] of Object.entries(sources)) {
    it(`${file} has no title on a button`, () => {
      expect(buttonTags(content).filter((tag) => TITLE.test(tag))).toEqual([]);
    });
  }
});
