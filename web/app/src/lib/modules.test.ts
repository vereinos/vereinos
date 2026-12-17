import { afterEach, describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import schema from '../../../../sdk/module.schema.json';
import {
  backupAllModules,
  browserOriginChanges,
  backupModule,
  dismissedUpdate,
  dismissUpdate,
  getJobs,
  installModule,
  JOB_CODES,
  MODULE_PERMISSIONS,
  needsAddressConsent,
  permissionLabelKey,
  rollbackModule,
  startModule,
  stopModule,
  toCatalog,
  toJob,
  toModule,
  toOverview,
  updateModule,
} from './modules';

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

const BINDING = { id: 'imkerei', version: '2026.11.0', manifestSha256: 'f'.repeat(64), publisher: 'vereinos' };

afterEach(() => vi.unstubAllGlobals());

describe('module actions', () => {
  it.each([
    ['start', () => startModule('imkerei'), 'POST', '/api/v1/modules/imkerei/start', undefined],
    ['stop', () => stopModule('imkerei'), 'POST', '/api/v1/modules/imkerei/stop', undefined],
    ['backup', () => backupModule('imkerei'), 'POST', '/api/v1/modules/backups', { module: 'imkerei' }],
    ['backup all', () => backupAllModules(), 'POST', '/api/v1/modules/backups', { all: true }],
    [
      'install',
      () => installModule({ id: 'imkerei', version: '2026.10.0', manifestSha256: 'f'.repeat(64), publisher: 'acme' }),
      'POST',
      '/api/v1/modules/imkerei/install',
      { version: '2026.10.0', manifest_sha256: 'f'.repeat(64), publisher: 'acme' },
    ],
    [
      'update',
      () => updateModule(BINDING, ['permissions', 'egress']),
      'POST',
      '/api/v1/modules/imkerei/update',
      { version: '2026.11.0', manifest_sha256: 'f'.repeat(64), publisher: 'vereinos', consent: ['permissions', 'egress'] },
    ],
    ['rollback', () => rollbackModule('imkerei', '2026.10.0'), 'POST', '/api/v1/modules/imkerei/rollback', { version: '2026.10.0' }],
    [
      'update without consent',
      () => updateModule(BINDING, []),
      'POST',
      '/api/v1/modules/imkerei/update',
      { version: '2026.11.0', manifest_sha256: 'f'.repeat(64), publisher: 'vereinos', consent: [] },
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

describe('toModule rollback', () => {
  const SINCE = '2026-10-23T10:00:00Z';
  const UNTIL = '2026-10-30T10:05:00Z';
  it.each([
    ['missing', undefined, null],
    ['null', null, null],
    [
      'completed',
      { kind: 'completed', version: '2026.9.0', with_data: true, since: SINCE, until: UNTIL },
      { kind: 'completed', version: '2026.9.0', withData: true, since: SINCE, until: UNTIL },
    ],
    [
      'interrupted',
      { kind: 'interrupted', version: '2026.9.0', with_data: false, since: SINCE, until: '' },
      { kind: 'interrupted', version: '2026.9.0', withData: false, since: SINCE, until: null },
    ],
    ['completed without an end', { kind: 'completed', version: '2026.9.0', with_data: true, since: SINCE, until: '' }, null],
    ['a kind of a newer core', { kind: 'partial', version: '2026.9.0', with_data: true, since: SINCE, until: UNTIL }, null],
  ])('reads %s', (_, rollback, want) => {
    expect(toModule(rollback === undefined ? MODULE : { ...MODULE, rollback }).rollback).toEqual(want);
  });

  it.each([
    ['a number', 1],
    ['no version', { kind: 'completed', with_data: true, since: SINCE, until: UNTIL }],
    ['with_data not a boolean', { kind: 'completed', version: '2026.9.0', with_data: 'yes', since: SINCE, until: UNTIL }],
    ['since not a time', { kind: 'completed', version: '2026.9.0', with_data: true, since: 'gestern', until: UNTIL }],
  ])('refuses %s', (_, rollback) => {
    expect(() => toModule({ ...MODULE, rollback })).toThrow();
  });
});

describe('toJob', () => {
  it('knows recipients_unreadable', () => {
    expect(JOB_CODES).toContain('recipients_unreadable');
  });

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

const ENTRY = {
  id: 'imkerei',
  name: { de: 'Imkerei' },
  version: '2026.11.0',
  database: 'sqlite',
  egress: true,
  ingress: true,
  image: 'ghcr.io/vereinos/vereinos-imkerei',
  ingress_path: '/app',
  resources: { memory_mb: 384, cpu: 1 },
  permissions: ['core.members.read'],
  installed: true,
  publisher: 'vereinos',
  manifest_sha256: 'b'.repeat(64),
  installed_version: '2026.10.0',
  update_available: true,
  consent: ['egress', 'ingress'],
  unsupported: [],
  previous: {
    version: '2026.10.0',
    image: 'ghcr.io/vereinos/vereinos-imkerei',
    egress: false,
    ingress_path: '/',
    permissions: ['core.members.read', 'core.ai.use'],
  },
};

describe('toCatalog', () => {
  it('reads the fields of an update', () => {
    expect(toCatalog({ modules: [ENTRY] })[0]).toMatchObject({
      image: 'ghcr.io/vereinos/vereinos-imkerei',
      ingressPath: '/app',
      unsupported: [],
      previous: {
        version: '2026.10.0',
        image: 'ghcr.io/vereinos/vereinos-imkerei',
        egress: false,
        ingressPath: '/',
        permissions: ['core.members.read', 'core.ai.use'],
      },
    });
    const fresh = { ...ENTRY, installed: false, installed_version: '', update_available: false, consent: [], previous: null };
    expect(toCatalog({ modules: [fresh] })[0]?.previous).toBeNull();
    expect(toCatalog({ modules: [{ ...ENTRY, unsupported: ['database', 'ingress'] }] })[0]?.unsupported).toEqual(['database', 'ingress']);
  });

  it('reads browser_origins, none from an older core, and what an update adds and drops', () => {
    expect(toCatalog({ modules: [ENTRY] })[0]).toMatchObject({ browserOrigins: [], previous: { browserOrigins: [] } });
    const [m] = toCatalog({
      modules: [
        {
          ...ENTRY,
          browser_origins: ['https://b.example', 'https://c.example'],
          previous: { ...ENTRY.previous, browser_origins: ['https://a.example', 'https://b.example'] },
        },
      ],
    });
    expect(m!.browserOrigins).toEqual(['https://b.example', 'https://c.example']);
    expect(m!.previous!.browserOrigins).toEqual(['https://a.example', 'https://b.example']);
    expect(browserOriginChanges(m!)).toEqual({ added: ['https://c.example'], removed: ['https://a.example'] });
    expect(browserOriginChanges({ browserOrigins: ['https://a.example'], previous: null })).toEqual({ added: ['https://a.example'], removed: [] });
  });

  it.each([
    ['no image', { image: undefined }],
    ['an empty image', { image: '' }],
    ['no ingress_path', { ingress_path: null }],
    ['an unknown unsupported change', { unsupported: ['egress'] }],
    ['unsupported not a list', { unsupported: 'database' }],
    ['no previous although installed', { previous: null }],
    ['previous although not installed', { installed: false, installed_version: '', update_available: false, consent: [] }],
    ['previous without version', { previous: { ...ENTRY.previous, version: 1 } }],
    ['previous with broken permissions', { previous: { ...ENTRY.previous, permissions: 'core.ai.use' } }],
    ['previous with egress as text', { previous: { ...ENTRY.previous, egress: 'yes' } }],
    ['browser_origins not a list', { browser_origins: 'https://tile.openstreetmap.org' }],
    ['previous with browser_origins not a list', { previous: { ...ENTRY.previous, browser_origins: [1] } }],
    ['no publisher', { publisher: undefined }],
    ['an empty publisher', { publisher: '' }],
    ['a publisher in capitals', { publisher: 'Acme' }],
    ['a publisher that starts like vereinos', { publisher: 'vereinos-x' }],
    ['a path as publisher', { publisher: '../acme' }],
  ])('refuses an entry with %s', (_, over) => {
    expect(() => toCatalog({ modules: [{ ...ENTRY, ...over }] })).toThrow();
  });
});

describe('publisher', () => {
  it('reads vereinos and the name of another publisher', () => {
    expect(toCatalog({ modules: [ENTRY] })[0]?.publisher).toBe('vereinos');
    expect(toCatalog({ modules: [{ ...ENTRY, publisher: 'acme' }] })[0]?.publisher).toBe('acme');
  });

  it('knows publisher_differs as the code of a failed job', () => {
    expect(JOB_CODES).toContain('publisher_differs');
    const failed = { ...JOB, action: 'install', state: 'failed', code: 'publisher_differs', finished_at: '2026-11-11T09:01:00Z' };
    expect(toJob(failed).code).toBe('publisher_differs');
  });
});

describe('data_key_changed', () => {
  it('is read as the code of a failed job', () => {
    expect(JOB_CODES).toContain('data_key_changed');
    expect(toJob({ ...JOB, action: 'update', state: 'failed', code: 'data_key_changed', finished_at: '2026-11-11T09:01:00Z' }).code).toBe(
      'data_key_changed',
    );
  });
});

describe('not_newer', () => {
  it('is read as the code of a failed job', () => {
    expect(JOB_CODES).toContain('not_newer');
    expect(toJob({ ...JOB, action: 'update', state: 'failed', code: 'not_newer', finished_at: '2026-11-11T09:01:00Z' }).code).toBe(
      'not_newer',
    );
  });
});

describe('dismissed updates', () => {
  afterEach(() => window.localStorage.clear());

  it('keeps the version per module in this browser', () => {
    expect(dismissedUpdate('imkerei')).toBeNull();
    dismissUpdate('imkerei', '2026.11.0');
    expect(window.localStorage.getItem('vos.moduleUpdate.dismissed.imkerei')).toBe('2026.11.0');
    expect(dismissedUpdate('imkerei')).toBe('2026.11.0');
    expect(dismissedUpdate('kasse')).toBeNull();
  });

  it('works without storage', () => {
    const spy = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    const set = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    expect(dismissedUpdate('imkerei')).toBeNull();
    expect(() => dismissUpdate('imkerei', '2026.11.0')).not.toThrow();
    spy.mockRestore();
    set.mockRestore();
  });
});

describe('toOverview', () => {
  it.each([
    ['ok', 'ok'],
    ['missing', 'missing'],
    ['unreadable', 'unreadable'],
    ['invalid', 'invalid'],
    ['strange', undefined],
    [undefined, undefined],
  ])('takes backup_key %s as %s', (key, want) => {
    expect(toOverview({ supervisor: 'ok', backup_key: key, modules: [] }).backupKey).toBe(want);
  });
});

describe('permissionLabelKey', () => {
  it('names the structure permissions in de and en, the register with what it reveals', () => {
    expect(permissionLabelKey('core.departments.read')).toBe('modules.permissions.core_departments_read');
    expect(de.modules.permissions.core_departments_read).toBe('Abteilungen und Beitragsarten lesen (keine Personendaten)');
    expect(en.modules.permissions.core_departments_read).toBe('Read departments and fee types (no personal data)');
    expect(permissionLabelKey('core.memberships.read')).toBe('modules.permissions.core_memberships_read');
    expect(permissionLabelKey('core.register.read')).toBe('modules.permissions.core_register_read');
    expect(de.modules.permissions.core_register_read).toContain('Namen, Ein-/Austritt und Mitgliedsnummer aller Mitglieder');
    expect(en.modules.permissions.core_register_read).toContain('names, joining/leaving and membership number of all members');
  });

  it('knows exactly the permissions of the module contract', () => {
    expect([...MODULE_PERMISSIONS].sort()).toEqual([...schema.properties.permissions.items.enum].sort());
  });

  it('has a text for every permission in de and en', () => {
    for (const p of MODULE_PERMISSIONS) {
      const key = p.replaceAll('.', '_') as keyof typeof de.modules.permissions;
      expect(de.modules.permissions[key], p).toBeTruthy();
      expect(en.modules.permissions[key], p).toBeTruthy();
    }
  });
});

describe('booking suggestions for modules', () => {
  it('names the permission to fetch them in de and en', () => {
    expect(permissionLabelKey('core.ledger.read')).toBe('modules.permissions.core_ledger_read');
    expect(de.modules.permissions.core_ledger_read).toContain('Prüfprotokoll');
    expect(en.modules.permissions.core_ledger_read).toContain('audit log');
  });
});

describe('postal addresses for modules', () => {
  it('reads address_consented, false from an older core, and refuses another type', () => {
    expect(toCatalog({ modules: [ENTRY] })[0]?.addressConsented).toBe(false);
    expect(toCatalog({ modules: [{ ...ENTRY, address_consented: true }] })[0]?.addressConsented).toBe(true);
    expect(() => toCatalog({ modules: [{ ...ENTRY, address_consented: 'yes' }] })).toThrow();
  });

  it('needs the tick only for a version with the permission and without consent', () => {
    const perms = ['core.register.read', 'core.register.address'];
    expect(needsAddressConsent({ permissions: perms, addressConsented: false })).toBe(true);
    expect(needsAddressConsent({ permissions: perms, addressConsented: true })).toBe(false);
    expect(needsAddressConsent({ permissions: ['core.register.read'], addressConsented: false })).toBe(false);
  });

  it('names the permission in de and en', () => {
    expect(permissionLabelKey('core.register.address')).toBe('modules.permissions.core_register_address');
    expect(de.modules.permissions.core_register_address).toContain('Jeder Abruf wird mit Anzahl im Prüfprotokoll festgehalten.');
    expect(en.modules.permissions.core_register_address).toContain('Every call is recorded with its count in the audit log.');
  });

  it('sends address_consent only when ticked', async () => {
    const bodies: unknown[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_: string, init?: RequestInit) => {
        bodies.push(JSON.parse(String(init?.body)));
        return jsonResponse({ job: { ...JOB, action: 'install' } }, 202);
      }),
    );
    const entry = { id: 'kasse', version: '2026.10.1', manifestSha256: 'a'.repeat(64), publisher: 'vereinos' };
    await installModule(entry);
    await installModule(entry, true);
    await updateModule(entry, ['permissions'], true);
    expect(bodies).toEqual([
      { version: '2026.10.1', manifest_sha256: 'a'.repeat(64), publisher: 'vereinos' },
      { version: '2026.10.1', manifest_sha256: 'a'.repeat(64), publisher: 'vereinos', address_consent: true },
      { version: '2026.10.1', manifest_sha256: 'a'.repeat(64), publisher: 'vereinos', consent: ['permissions'], address_consent: true },
    ]);
  });
});

describe('rollback jobs', () => {
  it.each(['no_rollback', 'rollback_differs'])('reads %s as the code of a failed rollback', (code) => {
    const job = toJob({ ...JOB, action: 'rollback', state: 'failed', code, finished_at: '2026-11-11T09:01:00Z' });
    expect(job.action).toBe('rollback');
    expect(job.code).toBe(code);
  });

  it.each([
    ['de', de],
    ['en', en],
  ] as const)('have texts in %s', (_, locale) => {
    expect(locale.modules.jobCodes.no_rollback).toBeTruthy();
    expect(locale.modules.jobCodes.rollback_differs).toBeTruthy();
    expect(locale.modules.job.rollback).toBeTruthy();
    expect(locale.modules.job.card.rollback).toBeTruthy();
  });
});
