import { describe, expect, it } from 'vitest';
import { jsonResponse, stubApi } from '@/test/render';
import { loadCoreVersion, resetCoreVersion } from './core-version';

const healthCalls = (mock: ReturnType<typeof stubApi>) => mock.mock.calls.filter(([input]) => String(input) === '/vos/health').length;

describe('loadCoreVersion', () => {
  it('asks once and keeps the version for the life of the page', async () => {
    const mock = stubApi({ health: { status: 'ok', version: '2026.12.6' } });
    const [a, b] = await Promise.all([loadCoreVersion(), loadCoreVersion()]);
    expect(a).toEqual({ state: 'ok', version: '2026.12.6' });
    expect(b).toEqual(a);
    expect(await loadCoreVersion()).toEqual(a);
    expect(healthCalls(mock)).toBe(1);
  });

  it('does not keep a failure: the next call asks again', async () => {
    let fail = true;
    const mock = stubApi({
      routes: {
        'GET /vos/health': async () => (fail ? jsonResponse({}, 503) : jsonResponse({ status: 'ok', version: 'dev' })),
      },
    });
    expect(await loadCoreVersion()).toEqual({ state: 'error' });
    fail = false;
    expect(await loadCoreVersion()).toEqual({ state: 'ok', version: 'dev' });
    expect(healthCalls(mock)).toBe(2);
  });

  it('asks again after a reload (reset)', async () => {
    const mock = stubApi({ health: { status: 'ok', version: '2026.12.6' } });
    await loadCoreVersion();
    resetCoreVersion();
    stubApi({ health: { status: 'ok', version: '2026.12.7' } });
    expect(await loadCoreVersion()).toEqual({ state: 'ok', version: '2026.12.7' });
    expect(healthCalls(mock)).toBe(1);
  });
});
