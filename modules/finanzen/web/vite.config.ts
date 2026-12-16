import { createHash } from 'node:crypto';
import { mkdirSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { join, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import type { Plugin } from 'vite';
import { defineConfig } from 'vitest/config';

// The module embeds this directory (modules/finanzen/internal/webui). Only
// .gitkeep is in Git.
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

/** Every file below dir as a URL path ("/assets/x.js"), sorted. */
function files(dir: string): string[] {
  const out: string[] = [];
  const walk = (d: string) => {
    for (const entry of readdirSync(d)) {
      const p = join(d, entry);
      if (statSync(p).isDirectory()) walk(p);
      else out.push('/' + relative(dir, p).split(sep).join('/'));
    }
  };
  walk(dir);
  return out.sort();
}

// Writes the files of the app shell and a build ID into the copied sw.js
// (public/sw.js): the ID changes with every file, so a new build gets a new
// cache and the worker drops the old one.
function serviceWorker(): Plugin {
  return {
    name: 'vereinos:service-worker',
    apply: 'build',
    closeBundle() {
      const swPath = join(outDir, 'sw.js');
      const shell = files(outDir).filter((f) => f !== '/sw.js' && !f.split('/').some((s) => s.startsWith('.')));
      const hash = createHash('sha256');
      for (const f of shell) hash.update(f).update(readFileSync(join(outDir, f)));
      const build = hash.digest('hex').slice(0, 12);
      let sw = readFileSync(swPath, 'utf8');
      for (const [marker, value] of [
        ["/*BUILD*/ 'dev'", JSON.stringify(build)],
        ['/*FILES*/ []', JSON.stringify(shell)],
      ] as const) {
        if (!sw.includes(marker)) throw new Error(`sw.js: marker ${marker} is missing`);
        sw = sw.replace(marker, value);
      }
      writeFileSync(swPath, sw);
    },
  };
}

// The module for `pnpm dev` (modules/finanzen/README.md, "Entwicklung der Oberfläche").
const finanzen = process.env.VOS_FINANZEN_DEV_SERVER ?? 'http://127.0.0.1:8080';

// The pnpm workspace is web/, not a parent of this folder, so Vite would not
// find it and would refuse the shared packages (@vereinos/ui, @vereinos/topbar).
const workspace = fileURLToPath(new URL('../../../web', import.meta.url));

export default defineConfig({
  plugins: [react(), tailwindcss(), cleanOutDir(), serviceWorker()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: 5178,
    proxy: { '/api': finanzen, '/login': finanzen, '/callback': finanzen, '/logout': finanzen },
    // The workspace and the folder of the module (open source anyway) for its
    // README, whose tables of codes the tests compare with
    // the texts (i18n.test.tsx); a single file is not enough for "?raw".
    // The help pages (public as well), whose sections the links of the pages must hit (reserves.test.tsx).
    fs: { allow: [workspace, '..', fileURLToPath(new URL('../../../docs/hilfe', import.meta.url))] },
  },
  build: {
    outDir,
    emptyOutDir: false,
    // No data: URIs: the ingress CSP is default-src 'self'.
    assetsInlineLimit: 0,
    // One chunk is fine; the budget is the whole build under 1 MB.
    chunkSizeWarningLimit: 1000,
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
    // The tests render whole pages; under load 5 s can be short.
    testTimeout: 15000,
    // The expected times are those of a club in Germany; without this the
    // tests fail on a machine in UTC, such as the CI runner.
    env: { TZ: 'Europe/Berlin' },
  },
});
