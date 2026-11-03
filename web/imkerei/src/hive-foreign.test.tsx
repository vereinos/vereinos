import { createElement } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { apiary, FakeServer, hive } from './test/fake-server';
import { flush, renderApp } from './test/helpers';
import type { ApiaryRole } from './types';

// What the hive page hands to its actions: foreign picks the treatment
// products of the keeper instead of the own ones.
const seen = vi.hoisted(() => [] as boolean[]);
vi.mock('@/components/hive-actions', async (importOriginal) => {
  const mod = await importOriginal<typeof import('@/components/hive-actions')>();
  return {
    ...mod,
    HiveActions: (props: Parameters<typeof mod.HiveActions>[0]) => {
      seen.push(props.foreign ?? false);
      return createElement(mod.HiveActions, props);
    },
  };
});

/** The hive page while GET /api/apiaries/a1 waits; release lets it answer. */
async function slowApiary(role: ApiaryRole) {
  seen.length = 0;
  const server = new FakeServer();
  server.apiaries = [apiary({ role, isShared: role !== 'OWNER' })];
  server.hives = [hive()];
  let release = () => {};
  const gate = new Promise<void>((resolve) => (release = resolve));
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
    if (String(input) === '/api/apiaries/a1') await gate;
    return server.fetch(input, init);
  });
  const app = await renderApp({ path: '/hives/h1' });
  return { app, release };
}

describe('the hive page while its apiary loads', () => {
  it('is not foreign for the keeper, before and after', async () => {
    const { app, release } = await slowApiary('OWNER');
    expect(app.text()).toContain('Volk 1');
    expect(seen.length).toBeGreaterThan(0);
    expect(seen).not.toContain(true);
    release();
    await flush();
    expect(app.text()).toContain('Garten am Bach');
    expect(seen.at(-1)).toBe(false);
  });

  it('is foreign at someone else apiary once it is known', async () => {
    const { app, release } = await slowApiary('EDITOR');
    expect(seen).not.toContain(true);
    release();
    await flush();
    expect(app.text()).toContain('Garten am Bach');
    expect(seen.at(-1)).toBe(true);
  });
});
