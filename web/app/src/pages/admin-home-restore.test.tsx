import { afterEach, beforeAll, describe, expect, it } from 'vitest';
import { ADMIN_PATH } from '@/lib/admin';
import { markResultSeen } from '@/lib/backup-restore';
import { calls, click, flush, jsonResponse, renderApp, RIGHTS_ADMIN, rightsOnly, stubApi, until, warmUp } from '@/test/render';

const RESTORE = '/api/v1/system/backup/restore';
const ID = 'a1b2c3d4e5f60718';

const result = (outcome: string) => ({
  id: ID,
  outcome,
  code: outcome === 'restored' ? '' : 'restore_failed',
  step: '',
  started_at: '',
  finished_at: new Date().toISOString(),
  replays: 0,
  log: '',
});
const status = (r: unknown) => ({ available: true, upload_max: 0, pre_backup: 'ok', backups: [], session: null, run: null, result: r });

function server(answer: () => Response, rights: unknown = RIGHTS_ADMIN) {
  return stubApi({
    rights,
    routes: {
      [`GET ${RESTORE}`]: answer,
      'GET /api/v1/system/backup': () => jsonResponse({ level: 'ok', key: 'ok', supervisor: 'ok', grace: false, parts: [] }),
    },
  });
}

async function open() {
  const app = await renderApp({ path: ADMIN_PATH });
  await flush();
  await flush();
  return app;
}
const line = (c: HTMLElement) => c.querySelector<HTMLElement>('main [data-restore-pending]');

beforeAll(async () => {
  server(() => jsonResponse(status(null)));
  await warmUp(ADMIN_PATH);
});

afterEach(() => window.localStorage.clear());

describe('the start page of the administration after a restore', () => {
  it('shows a restore nobody confirmed as a line to the Backup page', async () => {
    server(() => jsonResponse(status(result('restored'))));
    const { container } = await open();
    const l = line(container)!;
    expect(l.getAttribute('data-restore-pending')).toBe('restored');
    expect(l.className).toContain('bg-secondary-container');
    const a = l.querySelector('a')!;
    expect(a.textContent).toBe('Backup wurde wiederhergestellt – Ergebnis ansehen');
    expect(a.getAttribute('href')).toBe('/verwaltung/backup');
    await click(a);
    await until(() => container.querySelector('main [data-restore-result="restored"]') !== null);
  });

  it.each(['rolled_back', 'rollback_failed'])('shows a failed restore (%s) in the colour of an error', async (outcome) => {
    server(() => jsonResponse(status(result(outcome))));
    const { container } = await open();
    const l = line(container)!;
    expect(l.className).toContain('bg-error-container');
    expect(l.textContent).toBe('Wiederherstellung gescheitert – Ergebnis ansehen');
  });

  it('shows nothing for a refusal, after "Got it" and when the core does not answer', async () => {
    server(() => jsonResponse(status(result('refused'))));
    expect(line((await open()).container)).toBeNull();

    markResultSeen(ID);
    server(() => jsonResponse(status(result('restored'))));
    expect(line((await open()).container)).toBeNull();

    window.localStorage.clear();
    for (const code of [403, 404, 500]) {
      server(() => jsonResponse({ error: 'x' }, code));
      const { container } = await open();
      expect(line(container)).toBeNull();
      expect(container.querySelector('main [role="alert"]')).toBeNull();
    }
  });

  it('asks only with both rights', async () => {
    for (const rights of [rightsOnly('core.modules.manage'), rightsOnly('core.accounts.manage')]) {
      const mock = server(() => jsonResponse(status(result('restored'))), rights);
      const { container } = await open();
      expect(line(container)).toBeNull();
      expect(calls(mock)).not.toContain(`GET ${RESTORE}`);
    }
  });
});
