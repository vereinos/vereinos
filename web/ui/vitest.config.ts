import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: {
    // pnpm -r test runs up to four packages at once: half the cores each, not
    // all of them, or the machine is overbooked (docs/tests-unter-last.md).
    maxWorkers: '50%',
    // material-color-utilities 0.4.0 has an extensionless ESM import that plain
    // Node rejects; letting Vite transform the package resolves it.
    server: { deps: { inline: ['@material/material-color-utilities'] } },
  },
});
