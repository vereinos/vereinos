import { describe, expect, it } from 'vitest';

// xterm is large and only for the few accounts with core.terminal.use: it
// must stay in the lazy chunk of the terminal page.
const sources = import.meta.glob(['./**/*.{ts,tsx}', '!./**/*.test.{ts,tsx}'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

/** Static imports (not import type) of a module, by specifier. */
function imports(source: string): string[] {
  return [...source.matchAll(/^import\s+(?!type\b)[^'"]*?['"]([^'"]+)['"]/gm)].map((m) => m[1]!);
}

describe('the terminal chunk', () => {
  it('only files under src/terminal/ import @xterm/xterm', () => {
    const importers = Object.entries(sources)
      .filter(([, src]) => imports(src).some((i) => i.startsWith('@xterm/')))
      .map(([file]) => file);
    expect(importers.length).toBeGreaterThan(0);
    for (const file of importers) expect(file, file).toMatch(/^\.\/terminal\//);
  });

  it('only the terminal page imports src/terminal/', () => {
    for (const [file, src] of Object.entries(sources)) {
      if (file.startsWith('./terminal/')) continue;
      const hits = imports(src).filter((i) => i.startsWith('@/terminal/') || i.startsWith('./terminal/'));
      if (hits.length > 0) expect(file, hits.join()).toBe('./pages/admin-terminal.tsx');
    }
  });

  it('the app loads the terminal page with lazy and nobody imports it statically', () => {
    expect(sources['./app.tsx']).toMatch(/lazy\(\(\) => import\('@\/pages\/admin-terminal'\)/);
    for (const [file, src] of Object.entries(sources)) {
      expect(imports(src), file).not.toContain('@/pages/admin-terminal');
    }
  });
});
