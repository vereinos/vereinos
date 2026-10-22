import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: {
    // material-color-utilities 0.4.0 has an extensionless ESM import that plain
    // Node rejects; letting Vite transform the package resolves it.
    server: { deps: { inline: ['@material/material-color-utilities'] } },
  },
});
