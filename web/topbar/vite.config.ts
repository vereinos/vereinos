import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';

// Served by vos-core as <core>/sdk/topbar.v1.js (core/internal/webui). Built
// after the app, whose build empties static/.
const outDir = fileURLToPath(new URL('../../core/internal/webui/static/sdk', import.meta.url));

export default defineConfig({
  build: {
    outDir,
    emptyOutDir: false,
    // No data: URIs: module pages and the core forbid them by CSP.
    assetsInlineLimit: 0,
    lib: {
      entry: fileURLToPath(new URL('./src/index.ts', import.meta.url)),
      // A classic script, so <script src defer> works on every module page.
      formats: ['iife'],
      name: 'VosTopbar',
      fileName: () => 'topbar.v1.js',
    },
  },
  test: {
    environment: 'jsdom',
    // material-color-utilities 0.4.0 (for the fallback colour check) has an
    // extensionless ESM import that plain Node rejects.
    server: { deps: { inline: ['@material/material-color-utilities'] } },
  },
});
