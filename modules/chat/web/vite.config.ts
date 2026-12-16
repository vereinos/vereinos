import { mkdirSync, readdirSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import type { Plugin } from 'vite';
import { defineConfig } from 'vitest/config';

// vos-chat embeds this directory (modules/chat/internal/webui). Only .gitkeep is in Git.
const outDir = fileURLToPath(new URL('../internal/webui/static', import.meta.url));

// Empties outDir except .gitkeep, so the tracked placeholder survives every build
// (emptyOutDir would delete it) and git status stays clean. Node only, no shell.
function cleanOutDir(): Plugin {
  return {
    name: 'vereinos:clean-out-dir',
    apply: 'build',
    buildStart() {
      mkdirSync(outDir, { recursive: true });
      for (const entry of readdirSync(outDir)) {
        if (entry !== '.gitkeep') {
          rmSync(join(outDir, entry), { recursive: true, force: true });
        }
      }
    },
  };
}

// The chat server for `pnpm dev` (modules/chat/README.md, "Entwicklung").
const chat = process.env.VOS_CHAT_DEV_SERVER ?? 'http://127.0.0.1:8080';

// The pnpm workspace is web/, not a parent of this folder, so Vite would not
// find it and would refuse the shared packages (@vereinos/ui, @vereinos/topbar).
const workspace = fileURLToPath(new URL('../../../web', import.meta.url));

export default defineConfig({
  plugins: [react(), tailwindcss(), cleanOutDir()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: 5174,
    proxy: { '/api': chat, '/login': chat, '/callback': chat, '/logout': chat },
    fs: { allow: [workspace, '.'] },
  },
  build: {
    outDir,
    emptyOutDir: false,
    // No data: URIs: the ingress CSP is default-src 'self'.
    assetsInlineLimit: 0,
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    // pnpm -r test runs up to four packages at once: half the cores each, not
    // all of them, or the machine is overbooked (docs/tests-unter-last.md).
    maxWorkers: '50%',
    // material-color-utilities 0.4.0 has an extensionless ESM import that plain
    // Node rejects; letting Vite transform the package resolves it.
    server: { deps: { inline: ['@material/material-color-utilities'] } },
  },
});
