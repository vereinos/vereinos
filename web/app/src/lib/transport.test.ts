import { afterEach, describe, expect, it, vi } from 'vitest';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { jsonResponse } from '@/test/render';
import { ApiError } from './auth';
import {
  applyTransport,
  configCommands,
  configStepsOf,
  downloadOwnStand,
  forgetStored,
  loadStored,
  planTransport,
  refusalOf,
  roleName,
  reachesOf,
  roleStepsOf,
  sensitiveRightsOf,
  standFile,
  STRUCTURE_KINDS,
  STRUCTURE_NOTE_CODES,
  standFileName,
  storeTransport,
  toPlan,
  structureStepsOf,
  toTransportJobs,
  type PlanStep,
} from './transport';

const PLAN_ID = 'a'.repeat(64);
const step = (kind: string, more: Record<string, unknown> = {}) => ({ kind, module: '', from: '', to: '', role: '', name: '', add: [], remove: [], key: '', ...more });
/** The fields toPlan adds to a step without structure. */
const NO_STRUCTURE = { department: '', feeType: '', group: '', parent: '', groupKind: '', rule: null, reach: null, confirm: '' };
const configSet = (key: string, from: string, to: string) => step('config_set', { key, from, to });
const update = (module: string) => step('module_update', { module, from: '2026.10.0', to: '2026.11.0' });
const PLAN = {
  plan_id: PLAN_ID,
  applicable: true,
  refusal: '',
  steps: [step('backup'), update('imkerei'), step('verify')],
  blockers: [],
  notes: [{ code: 'config', path: 'config.log_level' }],
};
const STAND = { format: 'vereinos-stand/1', core: { version: '2026.11.0', schema: 39 }, config: {}, modules: [], roles: [] };
const JOB = {
  id: '0123456789abcdef0123456789abcdef',
  action: 'transport',
  module: '',
  all: false,
  purge: false,
  state: 'running',
  code: '',
  started_at: '2026-11-11T09:00:00Z',
  finished_at: null,
  steps: [{ module: 'imkerei', from: '2026.10.0', to: '2026.11.0', state: 'running', code: '' }],
};

afterEach(() => {
  vi.unstubAllGlobals();
  window.sessionStorage.clear();
});

describe('toPlan', () => {
  it('reads a plan', () => {
    const p = toPlan(PLAN);
    expect(p.planId).toBe(PLAN_ID);
    expect(p.steps[1]).toEqual({ ...update('imkerei'), holders: null, ...NO_STRUCTURE });
    expect(p.notes).toEqual([{ code: 'config', path: 'config.log_level' }]);
  });

  it('reads role steps with the number of holders', () => {
    const create = step('role_create', { role: 'kasse', name: 'Kasse', add: ['core.members.read'] });
    const change = step('role_update', { role: 'imker', name: '', add: [], remove: ['imkerei.staende.schreiben'], holders: 3 });
    const p = toPlan({ ...PLAN, steps: [create, change, step('verify')] });
    expect(roleStepsOf(p)).toEqual([
      { ...create, holders: null, ...NO_STRUCTURE },
      { ...change, holders: 3, ...NO_STRUCTURE },
    ]);
  });

  it('reads configuration steps and their commands', () => {
    const p = toPlan({
      ...PLAN,
      steps: [step('backup'), configSet('inbox_quota_mb', '2048', '4096'), configSet('member_retention_years', '3', '0'), step('verify')],
      blockers: [{ code: 'invalid_config_value', module: '', side: 'target', from: '', to: '', key: 'member_retention_years' }],
    });
    expect(configStepsOf(p).map((s) => [s.key, s.from, s.to])).toEqual([
      ['inbox_quota_mb', '2048', '4096'],
      ['member_retention_years', '3', '0'],
    ]);
    const [quota, retention] = configStepsOf(p) as [PlanStep, PlanStep];
    expect(configCommands(retention, false)).toBe('sudo vos-core config set member_retention_years 0 &&\nsudo systemctl restart vos-core');
    // A shorter retention erases at the restart: the core backup comes first.
    expect(configCommands(retention, true)).toBe(
      'sudo -u vereinos vos-core backup create &&\nsudo vos-core config set member_retention_years 0 &&\nsudo systemctl restart vos-core',
    );
    expect(configCommands(quota, true)).toBe('sudo vos-core config set inbox_quota_mb 4096 &&\nsudo systemctl restart vos-core');
    expect(p.blockers[0]!.key).toBe('member_retention_years');
    // A core without configuration steps sends no key.
    const { key: _, ...old } = update('imkerei');
    expect(toPlan({ ...PLAN, steps: [old] }).steps[0]!.key).toBe('');
  });

  it.each([
    ['a short plan ID', { ...PLAN, plan_id: 'abc' }],
    ['a value with shell characters', { ...PLAN, steps: [configSet('member_retention_years', '3', '2; rm -rf /')] }],
    ['a value with a leading zero', { ...PLAN, steps: [configSet('member_retention_years', '03', '2')] }],
    ['a key off the list', { ...PLAN, steps: [configSet('log_level', '1', '2')] }],
    ['a key on another step', { ...PLAN, steps: [step('backup', { key: 'inbox_quota_mb' })] }],
    ['a key that is no string', { ...PLAN, steps: [step('config_set', { key: 1, from: '1', to: '2' })] }],
    ['a blocker with an unknown key', { ...PLAN, blockers: [{ code: 'invalid_config_value', module: '', side: 'target', from: '', to: '', key: 'x; y' }] }],
    ['no applicable', { ...PLAN, applicable: 'yes' }],
    ['no steps', { ...PLAN, steps: null }],
    ['a step without to', { ...PLAN, steps: [{ kind: 'module_update', module: 'imkerei', from: '2026.10.0' }] }],
    ['a step without rights', { ...PLAN, steps: [{ ...step('role_create'), add: undefined }] }],
    ['a right that is no string', { ...PLAN, steps: [step('role_create', { add: [1] })] }],
    ['negative holders', { ...PLAN, steps: [step('role_update', { remove: ['a.b'], holders: -1 })] }],
    ['a blocker with a number', { ...PLAN, blockers: [{ code: 'downgrade', module: 'imkerei', side: '', from: 1, to: '' }] }],
    ['a note without path', { ...PLAN, notes: [{ code: 'config' }] }],
    ['no object', []],
    ['an unknown kind of step', { ...PLAN, steps: [step('group_delete', { group: 'jugend' })] }],
    ['a key with capitals', { ...PLAN, steps: [step('group_create', { group: 'Jugend', group_kind: 'manual' })] }],
    ['a key with shell characters', { ...PLAN, steps: [step('department_create', { department: 'a; rm -rf /' })] }],
    ['a key that is too long', { ...PLAN, steps: [step('fee_type_create', { department: 'fb', fee_type: 'x'.repeat(65) })] }],
    ['a parent that is no string', { ...PLAN, steps: [step('department_create', { department: 'fb', parent: 1 })] }],
    ['an unknown kind of group', { ...PLAN, steps: [step('group_create', { group: 'fb', group_kind: 'auto' })] }],
    ['a rule line with an invalid key', { ...PLAN, steps: [step('group_create', { group: 'fb', group_kind: 'rule', rule: [{ department: 'F B', subtree: false, fee_type: '' }] })] }],
    ['a rule line without subtree', { ...PLAN, steps: [step('group_update', { group: 'fb', rule: [{ department: 'fb', fee_type: '' }] })] }],
    ['a negative reach', { ...PLAN, steps: [step('role_group_bind', { role: 'r', group: 'g', reach: -1, confirm: 'r@g' })] }],
    ['a broken reach', { ...PLAN, steps: [step('role_group_bind', { role: 'r', group: 'g', reach: 1.5, confirm: 'r@g' })] }],
    ['a reach as text', { ...PLAN, steps: [step('role_group_bind', { role: 'r', group: 'g', reach: '3', confirm: 'r@g' })] }],
    ['confirm without reach', { ...PLAN, steps: [step('role_group_bind', { role: 'r', group: 'g', confirm: 'r@g' })] }],
    ['reach without confirm', { ...PLAN, steps: [step('role_group_bind', { role: 'r', group: 'g', reach: 3 })] }],
    ['an invalid confirm key', { ...PLAN, steps: [step('group_update', { group: 'g', reach: 3, confirm: 'group:G G' })] }],
  ])('refuses %s', (_, body) => {
    expect(() => toPlan(body)).toThrow(ApiError);
  });

  it('reads every kind of structure step and every structure note', () => {
    const rule = [{ department: 'fussball', subtree: true, fee_type: '' }, { department: 'tennis', subtree: false, fee_type: 'jugend' }];
    const steps = [
      step('role_update', { role: 'vorstand', add: ['core.roles.write'], reach: 2, confirm: 'role:vorstand' }),
      step('department_create', { department: 'tennis', name: 'Tennis', parent: '' }),
      step('department_update', { department: 'fussball', name: 'Fußball e.V.' }),
      step('fee_type_create', { department: 'tennis', fee_type: 'jugend', name: 'Jugend' }),
      step('fee_type_update', { department: 'fussball', fee_type: 'voll', name: 'Voll' }),
      step('group_create', { group: 'fb-alle', name: 'Fußball alle', group_kind: 'rule', rule }),
      step('group_update', { group: 'aktive', rule: [rule[0]], reach: 0, confirm: 'group:aktive' }),
      step('role_group_bind', { role: 'r', group: 'g', reach: 3, confirm: 'r@g' }),
      step('verify'),
    ];
    const notes = ['department_moved', 'group_kind_differs', 'key_missing', 'binding_only_current', 'binding_admin', 'binding_role_missing'].map((code) => ({
      code,
      path: `groups.x.${code}`,
    }));
    const p = toPlan({ ...PLAN, steps, notes });
    expect(structureStepsOf(p).map((s) => s.kind)).toEqual([
      'department_create',
      'department_update',
      'fee_type_create',
      'fee_type_update',
      'group_create',
      'group_update',
      'role_group_bind',
    ]);
    expect(p.steps[5]).toMatchObject({
      group: 'fb-alle',
      groupKind: 'rule',
      rule: [
        { department: 'fussball', subtree: true, feeType: '' },
        { department: 'tennis', subtree: false, feeType: 'jugend' },
      ],
      reach: null,
      confirm: '',
    });
    expect(p.steps[3]).toMatchObject({ department: 'tennis', feeType: 'jugend', rule: null });
    expect(p.notes.map((n) => n.code)).toEqual(notes.map((n) => n.code));
    // Exactly the numbers of the core, by their keys, the role_update first.
    expect(reachesOf(p)).toEqual({ 'role:vorstand': 2, 'group:aktive': 0, 'r@g': 3 });
  });
});

describe('sensitiveRightsOf', () => {
  const text = JSON.stringify({ ...STAND, roles: [{ id: 'r', name: 'R', rights: ['core.members.read', 'core.roles.write', 'core.accounts.lock'] }] });
  it.each([
    ['a binding: the sensitive rights of the role in the file', step('role_group_bind', { role: 'r', group: 'g' }), ['core.roles.write', 'core.accounts.lock']],
    ['a binding of a role the file does not have', step('role_group_bind', { role: 'x', group: 'g' }), []],
    ['a role_update: the sensitive rights it gains', step('role_update', { role: 'r', add: ['core.roles.write', 'core.members.read'] }), ['core.roles.write']],
    ['another step', step('group_create', { group: 'g', group_kind: 'manual' }), []],
  ])('%s', (_, raw, want) => {
    const s = toPlan({ ...PLAN, steps: [raw] }).steps[0]!;
    expect(sensitiveRightsOf(s, text)).toEqual(want);
  });
});

describe('refusalOf', () => {
  it.each([
    ['nothing', PLAN, ''],
    ['the refusal of the core', { ...PLAN, applicable: false, refusal: 'core_update_required' }, 'core_update_required'],
    ['configuration by hand', { ...PLAN, applicable: false, refusal: 'config_by_hand' }, 'config_by_hand'],
    ['not applicable without a refusal', { ...PLAN, applicable: false }, 'blocked'],
    ['33 updates', { ...PLAN, steps: Array.from({ length: 33 }, (_, i) => update(`m${i}`)) }, 'too_many_updates'],
    ['32 updates', { ...PLAN, steps: Array.from({ length: 32 }, (_, i) => update(`m${i}`)) }, ''],
  ])('%s', (_, body, want) => {
    expect(refusalOf(toPlan(body))).toBe(want);
  });
});

describe('toTransportJobs', () => {
  it('reads only transport jobs, with their steps', () => {
    const start = { ...JOB, id: '1'.repeat(32), action: 'start', module: 'imkerei', steps: undefined };
    const failed = {
      ...JOB,
      id: '2'.repeat(32),
      state: 'failed',
      code: 'something_new',
      steps: [
        { module: 'imkerei', from: '2026.10.0', to: '2026.11.0', state: 'failed', code: 'catalog_differs' },
        { module: 'kasse', from: '', to: '2026.11.0', state: 'skipped', code: '' },
      ],
    };
    const jobs = toTransportJobs({ jobs: [start, JOB, failed] });
    expect(jobs.map((j) => j.id)).toEqual([JOB.id, failed.id]);
    expect(jobs[0]).toEqual({ id: JOB.id, state: 'running', code: null, steps: [{ module: 'imkerei', from: '2026.10.0', to: '2026.11.0', state: 'running', code: null }] });
    // A code a newer core knows reads as "failed".
    expect(jobs[1]!.code).toBe('failed');
    expect(jobs[1]!.steps.map((s) => [s.state, s.code])).toEqual([
      ['failed', 'catalog_differs'],
      ['skipped', null],
    ]);
  });

  it.each([
    ['no list', {}],
    ['an unknown state of a step', { jobs: [{ ...JOB, steps: [{ ...JOB.steps[0], state: 'paused' }] }] }],
    ['an unknown state of the job', { jobs: [{ ...JOB, state: 'paused' }] }],
    ['steps that are no list', { jobs: [{ ...JOB, steps: {} }] }],
  ])('refuses %s', (_, body) => {
    expect(() => toTransportJobs(body)).toThrow(ApiError);
  });
});

describe('requests', () => {
  it('plans the stand of the file', async () => {
    const mock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => jsonResponse(PLAN));
    vi.stubGlobal('fetch', mock);
    const p = await planTransport(JSON.stringify(STAND, null, 2), { withDepartments: false });
    expect(p.planId).toBe(PLAN_ID);
    const [input, init] = mock.mock.calls[0]!;
    expect(`${init?.method} ${String(input)}`).toBe('POST /api/v1/transport/plan');
    expect(JSON.parse(String(init?.body))).toEqual({ stand: STAND, with_departments: false });
    await planTransport(JSON.stringify(STAND), { withDepartments: true });
    expect(JSON.parse(String(mock.mock.calls[1]![1]?.body))).toEqual({ stand: STAND, with_departments: true });
  });

  it.each([
    ['no JSON', 'format: vereinos-stand/1'],
    ['a list', '[]'],
  ])('sends nothing for %s', async (_, text) => {
    const mock = vi.fn();
    vi.stubGlobal('fetch', mock);
    await expect(planTransport(text, { withDepartments: false })).rejects.toMatchObject({ status: 400, code: 'invalid_stand' });
    expect(mock).not.toHaveBeenCalled();
  });

  it('applies exactly the plan', async () => {
    const mock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => jsonResponse({ job: JOB, roles_applied: true }, 202));
    vi.stubGlobal('fetch', mock);
    const applied = await applyTransport(JSON.stringify(STAND), toPlan(PLAN), { withDepartments: false });
    expect(applied.job?.id).toBe(JOB.id);
    expect(applied.rolesApplied).toBe(true);
    const [input, init] = mock.mock.calls[0]!;
    expect(`${init?.method} ${String(input)}`).toBe('POST /api/v1/transport/apply');
    expect(JSON.parse(String(init?.body))).toEqual({ stand: STAND, plan_id: PLAN_ID, with_departments: false });
  });

  it('confirms the structure and exactly the reach of the plan', async () => {
    const mock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => jsonResponse({ roles_applied: true, verified: true }));
    vi.stubGlobal('fetch', mock);
    const plan = toPlan({
      ...PLAN,
      steps: [
        step('group_create', { group: 'g', group_kind: 'manual', name: 'G' }),
        step('group_update', { group: 'g2', name: 'G2', reach: 0, confirm: 'group:g2' }),
        step('role_group_bind', { role: 'r', group: 'g', reach: 3, confirm: 'r@g' }),
      ],
    });
    await applyTransport(JSON.stringify(STAND), plan, { withDepartments: true });
    expect(JSON.parse(String(mock.mock.calls[0]![1]?.body))).toEqual({
      stand: STAND,
      plan_id: PLAN_ID,
      with_departments: true,
      confirm_structure: true,
      confirm_reach: { 'group:g2': 0, 'r@g': 3 },
    });
  });

  it('applies a plan of roles only', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({ roles_applied: true, verified: true })));
    expect(await applyTransport(JSON.stringify(STAND), toPlan(PLAN), { withDepartments: false })).toEqual({ job: null, rolesApplied: true, verified: true, jobError: '' });
  });

  it('tells when the roles were applied but the job did not start', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({ error: 'busy', roles_applied: true }, 409)));
    expect(await applyTransport(JSON.stringify(STAND), toPlan(PLAN), { withDepartments: false })).toEqual({ job: null, rolesApplied: true, verified: false, jobError: 'busy' });
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({ error: 'busy' }, 409)));
    await expect(applyTransport(JSON.stringify(STAND), toPlan(PLAN), { withDepartments: false })).rejects.toMatchObject({ status: 409, code: 'busy' });
  });

  it('downloads the own stand as a file', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({ ...STAND, roles: [{ id: 'x', name: 'A\u202eB', builtin: false, rights: [] }] })));
    const created: Blob[] = [];
    const createObjectURL = vi.fn((b: Blob) => {
      created.push(b);
      return 'blob:stand';
    });
    const revokeObjectURL = vi.fn();
    // jsdom has neither function.
    const before = { createObjectURL: URL.createObjectURL, revokeObjectURL: URL.revokeObjectURL };
    Object.assign(URL, { createObjectURL, revokeObjectURL });
    let clicked: HTMLAnchorElement | null = null;
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicked = this;
    });
    try {
      await downloadOwnStand();
      await new Promise((resolve) => setTimeout(resolve, 0));
    } finally {
      click.mockRestore();
      Object.assign(URL, before);
    }
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:stand');
    expect(clicked!.download).toBe('stand-localhost.json');
    expect(clicked!.href).toBe('blob:stand');
    const text = await created[0]!.text();
    expect(text).toContain('"name": "A\\u202eB"');
    expect(text.endsWith('}\n')).toBe(true);
    expect(document.querySelector('a[download]')).toBeNull();
  });
});

describe('stand file', () => {
  it('escapes control and format characters from U+007F on, like the core', () => {
    const text = standFile({ name: 'Kassenprüfung\u0085\u200f\u{e0001}\t' });
    expect(text).toBe('{\n  "name": "Kassenprüfung\\u0085\\u200f\\udb40\\udc01\\t"\n}\n');
    expect(JSON.parse(text)).toEqual({ name: 'Kassenprüfung\u0085\u200f\u{e0001}\t' });
  });

  it.each([
    ['test.verein.example', 'stand-test.verein.example.json'],
    ['Verein.Example', 'stand-verein.example.json'],
    ['[::1]', 'stand-1.json'],
    ['', 'stand-verein.json'],
  ])('names the file of %j', (host, want) => {
    expect(standFileName(host)).toBe(want);
  });
});

describe('stored file', () => {
  it('keeps the file for this tab and forgets it', () => {
    expect(loadStored()).toBeNull();
    expect(storeTransport({ name: 'test.json', text: '{}', step: 1, withDepartments: true })).toBe(true);
    expect(loadStored()).toEqual({ name: 'test.json', text: '{}', step: 1, withDepartments: true });
    // A kept file of an older page has no switch: off.
    window.sessionStorage.setItem('vos-transport', '{"name":"a.json","text":"{}","step":1}');
    expect(loadStored()).toEqual({ name: 'a.json', text: '{}', step: 1, withDepartments: false });
    forgetStored();
    expect(loadStored()).toBeNull();
  });

  it('ignores something else under its key', () => {
    window.sessionStorage.setItem('vos-transport', '{"name":1}');
    expect(loadStored()).toBeNull();
    window.sessionStorage.setItem('vos-transport', 'no json');
    expect(loadStored()).toBeNull();
  });
});

describe('roleName', () => {
  it.each([
    ['Kasse', 'Kasse'],
    ['A\u202eB', 'A\\u202eB'],
    ['A\nB', 'A\\u000aB'],
    ['A\u200bB', 'A\\u200bB'],
    ['A\u2028B\u2029C', 'A\\u2028B\\u2029C'],
  ])('%j', (name, want) => {
    expect(roleName(name)).toBe(want);
  });
});

describe('texts of the club structure', () => {
  it.each([
    ['de', de],
    ['en', en],
  ])('%s has a text and an advice for every structure note and a text for every step', (_, locale) => {
    const t = locale.transport as unknown as Record<string, Record<string, string>>;
    for (const code of STRUCTURE_NOTE_CODES) {
      expect(t.note![code], code).toBeTruthy();
      expect(t.noteAdvice![code], code).toBeTruthy();
    }
    for (const key of ['departmentCreate', 'departmentUpdate', 'feeTypeCreate', 'feeTypeUpdate', 'groupCreateRule', 'groupCreateManual', 'groupUpdate', 'bind']) {
      expect(t.structure![key], key).toBeTruthy();
    }
    expect(STRUCTURE_KINDS).toHaveLength(7);
  });

  it('never says "gebunden" for a role and a group in de', () => {
    expect(JSON.stringify(de.transport)).not.toMatch(/gebunden/);
    expect(JSON.stringify(de.admin.terminal.confirm)).not.toMatch(/gebunden/);
    expect(JSON.stringify(en.transport)).not.toMatch(/\bbound\b/);
  });
});
