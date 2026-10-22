import { compile } from 'tailwindcss';
import tokens from '@vereinos/ui/tokens.css?raw';
import { describe, expect, it } from 'vitest';

// Guards the visible keyboard focus (WCAG 2.4.7). In Tailwind 4, outline-none and
// outline-hidden set --tw-outline-style: none, which focus:outline-3 then reads, so the
// ring silently disappears. This test compiles every class list that draws a focus
// outline with the real Tailwind and checks the outline the focused element would get.
const sources = import.meta.glob(
  ['./**/*.{ts,tsx}', '../../ui/src/**/*.{ts,tsx}', '!./**/*.test.{ts,tsx}', '!../../ui/src/**/*.test.{ts,tsx}'],
  { query: '?raw', import: 'default', eager: true },
) as Record<string, string>;

// A string literal with a focus variant that sets an outline width, e.g. focus-visible:outline-3.
const FOCUS_OUTLINE = /(?:^|\s)(?:[\w-]+:)*[\w-]*focus[\w-]*:-?outline-\d+(?:\s|$)/;
const STRING_LITERAL = /"([^"\n]*)"|'([^'\n]*)'|`([^`]*)`/g;

const focusClassLists = Object.entries(sources).flatMap(([file, content]) =>
  [...content.matchAll(STRING_LITERAL)]
    .map((m) => m[1] ?? m[2] ?? m[3] ?? '')
    .filter((s) => FOCUS_OUTLINE.test(s))
    .map((classes) => ({ file, classes })),
);

type Item = { decl: [string, string] } | { block: Block };
type Block = { header: string; items: Item[] };

function parse(css: string): Block {
  const root: Block = { header: '', items: [] };
  const stack = [root];
  let buf = '';
  for (const ch of css.replace(/\/\*[\s\S]*?\*\//g, '')) {
    const top = stack[stack.length - 1]!;
    if (ch === '{') {
      const block: Block = { header: buf.trim(), items: [] };
      top.items.push({ block });
      stack.push(block);
      buf = '';
    } else if (ch === ';' || ch === '}') {
      const text = buf.trim();
      const colon = text.indexOf(':');
      if (colon > 0) top.items.push({ decl: [text.slice(0, colon).trim(), text.slice(colon + 1).trim()] });
      buf = '';
      if (ch === '}') stack.pop();
    } else {
      buf += ch;
    }
  }
  return root;
}

type Decl = { path: string[]; prop: string; value: string };

function flatten(block: Block, path: string[] = []): Decl[] {
  return block.items.flatMap((item) =>
    'decl' in item
      ? [{ path, prop: item.decl[0], value: item.decl[1] }]
      : flatten(item.block, [...path, item.block.header]),
  );
}

/** Outline style and width of an element with these classes while it has keyboard focus. */
async function focusedOutline(classes: string) {
  const compiler = await compile(`${tokens}\n@tailwind utilities;`);
  const decls = flatten(parse(compiler.build(classes.split(/\s+/).filter(Boolean))));

  const props = new Map<string, string>();
  for (const d of decls) {
    if (d.path[0]?.startsWith('@property') && d.prop === 'initial-value') {
      props.set(d.path[0].replace('@property', '').trim(), d.value);
    }
  }
  // Rules for the element itself; media queries (hover, forced colours, breakpoints) are left out.
  const applies = decls.filter(
    (d) => d.path.some((h) => h.startsWith('.')) && !d.path.some((h) => h.startsWith('@')),
  );
  const nested = (d: Decl) => d.path.filter((h) => h.startsWith('&'));
  const base = applies.filter((d) => nested(d).length === 0);
  // Focus rules are more specific than plain class rules, so they win regardless of order.
  const focus = applies.filter((d) => {
    const n = nested(d);
    return n.length > 0 && n.every((h) => h.includes('focus'));
  });
  for (const d of [...base, ...focus]) props.set(d.prop, d.value);

  const resolve = (value = ''): string =>
    value.replace(/var\((--[\w-]+)(?:,\s*([^)]*))?\)/g, (_, name: string, fallback?: string) =>
      resolve(props.get(name) ?? fallback ?? ''),
    );
  return {
    style: resolve(props.get('outline-style')),
    width: parseFloat(resolve(props.get('outline-width'))) || 0,
  };
}

describe('visible keyboard focus', () => {
  it('finds the focus class lists of buttons, navigation, settings and skip link', () => {
    const files = new Set(focusClassLists.map((c) => c.file));
    expect([...files].some((f) => f.endsWith('/button.tsx'))).toBe(true);
    expect([...files].some((f) => f.endsWith('/nav-styles.ts'))).toBe(true);
    expect(focusClassLists.length).toBeGreaterThanOrEqual(4);
  });

  it('detects a suppressed outline style (the bug this test guards against)', async () => {
    expect(await focusedOutline('outline-none focus-visible:outline-3')).toEqual({
      style: 'none',
      width: 3,
    });
    expect(await focusedOutline('focus:outline-hidden focus-visible:outline-3')).toMatchObject({
      style: 'none',
    });
    expect(await focusedOutline('outline-none focus-visible:outline-3 focus-visible:outline-solid')).toEqual({
      style: 'solid',
      width: 3,
    });
  });

  for (const { file, classes } of focusClassLists) {
    it(`${file}: focus outline is drawn for "${classes.slice(0, 60)}…"`, async () => {
      const { style, width } = await focusedOutline(classes);
      expect(style).not.toMatch(/^(?:none|hidden|)$/);
      expect(width).toBeGreaterThan(0);
    });
  }

  it('no source uses outline-none (it also hides the outline in forced-colours mode)', () => {
    for (const [file, content] of Object.entries(sources)) {
      expect(content, file).not.toMatch(/(?:^|[\s:"'`])outline-none\b/);
    }
  });
});
