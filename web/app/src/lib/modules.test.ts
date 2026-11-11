import { afterEach, describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import { backupAllModules, backupModule, getJobs, installModule, JOB_CODES, startModule, stopModule, toJob, toModule } from './modules';

const JOB = {
  id: '0123456789abcdef0123456789abcdef',
  action: 'start',
  module: 'imkerei',
  purge: false,
  state: 'running',
  code: '',
  started_at: '2026-11-11T09:00:00Z',
  finished_at: null,
};

const MODULE = {
  id: 'imkerei',
  name: { de: 'Imkerei' },
  version: '2026.10.0',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  disturbed: false,
  resources: null,
};

afterEach(() => vi.unstubAllGlobals());

describe('module actions', () => {
  it.each([
    ['start', () => startModule('imkerei'), 'POST', '/api/v1/modules/imkerei/start', undefined],
    ['stop', () => stopModule('imkerei'), 'POST', '/api/v1/modules/imkerei/stop', undefined],
    ['backup', () => backupModule('imkerei'), 'POST', '/api/v1/modules/backups', { module: 'imkerei' }],
    ['backup all', () => backupAllModules(), 'POST', '/api/v1/modules/backups', { all: true }],
    [
      'install',
      () => installModule('imkerei', '2026.10.0', 'f'.repeat(64)),
      'POST',
      '/api/v1/modules/imkerei/install',
      { version: '2026.10.0', manifest_sha256: 'f'.repeat(64) },
    ],
  ] as const)('%s sends method, path and body exactly', async (_, call, method, path, body) => {
    const fetchMock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => jsonResponse({ job: JOB }, 202));
    vi.stubGlobal('fetch', fetchMock);
    const job = await call();
    expect(job).toMatchObject({ id: JOB.id, state: 'running' });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [input, init] = fetchMock.mock.calls[0]!;
    expect(String(input)).toBe(path);
    expect(init?.method).toBe(method);
    expect(init?.body === undefined ? undefined : JSON.parse(String(init.body))).toEqual(body);
  });

  it('refuses an answer without a job', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({}, 202)));
    await expect(startModule('imkerei')).rejects.toThrow();
  });
});

describe('toModule', () => {
  it.each([
    ['missing', undefined, ''],
    ['none', '', ''],
    ['interrupted', 'updating', 'updating'],
    ['restore pending', 'restore_pending', 'restore_pending'],
    ['unknown phase', 'migrating', 'updating'],
    ['not a string', 1, 'updating'],
  ])('reads update %s', (_, update, want) => {
    expect(toModule(update === undefined ? MODULE : { ...MODULE, update }).update).toBe(want);
  });
});

describe('toJob', () => {
  it('knows no_recipients', () => {
    expect(JOB_CODES).toContain('no_recipients');
    const failed = { ...JOB, action: 'backup', state: 'failed', code: 'no_recipients', finished_at: '2026-11-11T09:01:00Z' };
    expect(toJob(failed).code).toBe('no_recipients');
  });
});

describe('getJobs', () => {
  it('leaves out a transport and an action of a newer core', async () => {
    const transport = {
      ...JOB,
      id: 'fedcba9876543210fedcba9876543210',
      action: 'transport',
      module: '',
      all: false,
      steps: [{ module: 'imkerei', from: '2026.10.0', to: '2026.11.0', state: 'running', code: '' }],
    };
    const newer = { ...JOB, id: '11111111111111111111111111111111', action: 'migrate' };
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({ jobs: [transport, newer, JOB] })));
    const jobs = await getJobs();
    expect(jobs.map((j) => j.id)).toEqual([JOB.id]);
  });

  it('still refuses an invalid job of a known action', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({ jobs: [{ ...JOB, state: 'done' }] })));
    await expect(getJobs()).rejects.toThrow();
  });
});
