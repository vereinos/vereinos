import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';

// Two classic scripts served by vos-core under <core>/sdk/ (core/internal/webui):
// topbar.v1.js (vite build) and nav.v1.js (vite build --mode nav). Built
// after the app, whose build empties static/.
const outDir = fileURLToPath(new URL('../../core/internal/webui/static/sdk', import.meta.url));

const ENTRIES = {
  topbar: { entry: './src/index.ts', name: 'VosTopbar', file: 'topbar.v1.js' },
  nav: { entry: './src/nav-index.ts', name: 'VosNav', file: 'nav.v1.js' },
} as const;

export default defineConfig(({ mode }) => {
  const lib = mode === 'nav' ? ENTRIES.nav : ENTRIES.topbar;
  return {
    build: {
      outDir,
      emptyOutDir: false,
      // No data: URIs: module pages and the core forbid them by CSP.
      assetsInlineLimit: 0,
      lib: {
        entry: fileURLToPath(new URL(lib.entry, import.meta.url)),
        // A classic script, so <script src defer> works on every module page.
        formats: ['iife'],
        name: lib.name,
        fileName: () => lib.file,
      },
    },
    // The tests read sdk/nav.md (the documented set of symbols) from the repository.
    ...(mode === 'test' ? { server: { fs: { allow: [fileURLToPath(new URL('../..', import.meta.url))] } } } : {}),
    test: {
      environment: 'jsdom',
      // pnpm -r test runs up to four packages at once: half the cores each, not
      // all of them, or the machine is overbooked (docs/tests-unter-last.md).
      maxWorkers: '50%',
      // material-color-utilities 0.4.0 (for the fallback colour check) has an
      // extensionless ESM import that plain Node rejects.
      server: { deps: { inline: ['@material/material-color-utilities'] } },
    },
  };
});
