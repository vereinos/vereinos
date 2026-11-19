import { afterEach, describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import { confirmRequest, isEndReason, MAX_STRUCTURE_STEPS, parseConfirm, parseConfirmClosed, parseEnd, resizeMessage, terminalSocketURL } from './terminal';

const ID = '0123456789abcdef0123456789abcdef';
const confirm = (over: Record<string, unknown> = {}) =>
  JSON.stringify({ type: 'confirm', id: ID, action: 'stop', module: 'imkerei', all: false, expires_at: '2026-11-10T14:32:00Z', ...over });

describe('terminal', () => {
  it.each([
    [{ protocol: 'https:', host: 'verein.example' }, 'wss://verein.example/api/v1/terminal'],
    [{ protocol: 'http:', host: 'localhost:5173' }, 'ws://localhost:5173/api/v1/terminal'],
  ])('opens the WebSocket on the origin of the page: %j', (location, want) => {
    expect(terminalSocketURL(location)).toBe(want);
  });

  it.each([
    ['{"type":"end","reason":"idle"}', 'idle'],
    ['{"type":"end","reason":"whatever"}', 'whatever'],
    ['{"type":"end"}', null],
    ['{"type":"resize","reason":"idle"}', null],
    ['not json', null],
    ['null', null],
  ])('parseEnd(%s)', (text, want) => {
    expect(parseEnd(text)).toBe(want);
  });

  it('knows the end reasons it explains', () => {
    expect(isEndReason('idle')).toBe(true);
    expect(isEndReason('client_gone')).toBe(false);
    expect(isEndReason(1)).toBe(false);
  });

  it('builds the resize message of the core', () => {
    expect(JSON.parse(resizeMessage(24, 80))).toEqual({ type: 'resize', rows: 24, cols: 80 });
  });

  it('reads a valid confirm message', () => {
    expect(parseConfirm(confirm())).toEqual({ id: ID, action: 'stop', module: 'imkerei', all: false, expiresAt: new Date('2026-11-10T14:32:00Z') });
    expect(parseConfirm(confirm({ action: 'backup', module: '', all: true }))).toMatchObject({ action: 'backup', module: '', all: true });
    expect(parseConfirm(confirm({ action: 'start' }))?.action).toBe('start');
  });

  it.each([
    ['broken JSON', '{"type":"confirm"'],
    ['an array', '[]'],
    ['null', 'null'],
    ['the end message', '{"type":"end","reason":"idle"}'],
    ['another type', confirm({ type: 'confirm_closed' })],
    ['an unknown action', confirm({ action: 'remove' })],
    ['a short ID', confirm({ id: 'abc' })],
    ['an upper case ID', confirm({ id: ID.toUpperCase() })],
    ['an invalid module', confirm({ module: '../etc' })],
    ['the core', confirm({ module: 'core' })],
    ['all for stop', confirm({ all: true, module: '' })],
    ['all with a module', confirm({ action: 'backup', all: true })],
    ['no module without all', confirm({ module: '' })],
    ['all as text', confirm({ all: 'false' })],
    ['a bad time', confirm({ expires_at: 'soon' })],
    ['an extra field', confirm({ command: 'rm -rf /' })],
    ['a missing field', JSON.stringify({ type: 'confirm', id: ID, action: 'stop', module: 'imkerei', all: false })],
  ])('refuses a confirm message with %s', (_, text) => {
    expect(parseConfirm(text)).toBeNull();
  });

  const PLAN = 'ab'.repeat(32);
  const steps = [
    { module: 'imkerei', from: '2026.10.0', to: '2026.11.0' },
    { module: 'kasse', from: '2026.10.1', to: '2026.11.0' },
  ];
  const transport = (over: Record<string, unknown> = {}) =>
    confirm({ action: 'transport', module: '', plan_id: PLAN, with_departments: false, steps, roles: [], structure: [], ...over });
  const structStep = (over: Record<string, unknown> = {}) => ({
    kind: 'role_group_bind',
    department: '',
    fee_type: '',
    group: 'fb',
    parent: '',
    group_kind: '',
    role: 'imker',
    name: '',
    rule: null,
    sensitive: ['core.roles.write'],
    reach: 3,
    confirm: 'imker@fb',
    ...over,
  });
  const groupCreate = structStep({
    kind: 'group_create',
    role: '',
    name: 'Fußball\u202e',
    group_kind: 'rule',
    rule: [{ department: 'fussball', subtree: true, fee_type: '' }],
    sensitive: [],
    reach: undefined,
    confirm: undefined,
  });
  const roleCreate = { kind: 'role_create', role: 'kasse', name: 'Kasse\u202e', add: ['core.members.read'], remove: [] };
  const roleUpdate = { kind: 'role_update', role: 'imker', name: '', add: [], remove: ['imkerei.staende.schreiben'], holders: 2 };

  it('reads a transport with its role steps', () => {
    expect(parseConfirm(transport({ steps: [], roles: [roleCreate, roleUpdate] }))?.roles).toEqual([
      { ...roleCreate, holders: null, reach: null, confirm: '' },
      { ...roleUpdate, reach: null, confirm: '' },
    ]);
  });

  it('reads a transport with its structure steps and their reach', () => {
    const req = parseConfirm(
      transport({
        steps: [],
        with_departments: true,
        roles: [{ ...roleUpdate, remove: [], add: ['core.roles.write'], holders: undefined, reach: 0, confirm: 'role:imker' }],
        structure: [JSON.parse(JSON.stringify(groupCreate)), structStep()],
      }),
    );
    expect(req?.withDepartments).toBe(true);
    expect(req?.roles?.[0]).toMatchObject({ reach: 0, confirm: 'role:imker' });
    expect(req?.structure).toEqual([
      {
        kind: 'group_create',
        department: '',
        feeType: '',
        group: 'fb',
        parent: '',
        groupKind: 'rule',
        role: '',
        name: 'Fußball\u202e',
        rule: [{ department: 'fussball', subtree: true, feeType: '' }],
        sensitive: [],
        reach: null,
        confirm: '',
      },
      {
        kind: 'role_group_bind',
        department: '',
        feeType: '',
        group: 'fb',
        parent: '',
        groupKind: '',
        role: 'imker',
        name: '',
        rule: null,
        sensitive: ['core.roles.write'],
        reach: 3,
        confirm: 'imker@fb',
      },
    ]);
  });

  it('reads a transport with its plan and steps', () => {
    expect(parseConfirm(transport())).toEqual({
      id: ID,
      action: 'transport',
      module: '',
      all: false,
      expiresAt: new Date('2026-11-10T14:32:00Z'),
      planId: PLAN,
      withDepartments: false,
      steps,
      roles: [],
      structure: [],
    });
    // Other actions never carry a plan.
    expect(parseConfirm(confirm())).not.toHaveProperty('steps');
  });

  it.each([
    ['without plan', confirm({ action: 'transport', module: '' })],
    ['a plan for stop', confirm({ plan_id: PLAN, steps })],
    ['a module', transport({ module: 'imkerei' })],
    ['all', transport({ all: true })],
    ['a short plan ID', transport({ plan_id: 'abc' })],
    ['no steps', transport({ steps: [] })],
    ['no roles', transport({ roles: undefined })],
    ['65 roles', transport({ roles: Array.from({ length: 65 }, (_, i) => ({ ...roleCreate, role: `r${i}` })) })],
    ['a role twice', transport({ roles: [roleCreate, roleCreate] })],
    ['an unknown kind of role step', transport({ roles: [{ ...roleCreate, kind: 'role_delete' }] })],
    ['a right with shell characters', transport({ roles: [{ ...roleCreate, add: ['a.b; rm -rf /'] }] })],
    ['negative holders', transport({ roles: [{ ...roleUpdate, holders: -1 }] })],
    ['an extra field of a role step', transport({ roles: [{ ...roleCreate, accounts: ['x'] }] })],
    ['33 steps', transport({ steps: Array.from({ length: 33 }, (_, i) => ({ module: `m${i}x`, from: '2026.10.0', to: '2026.11.0' })) })],
    ['a module twice', transport({ steps: [steps[0], steps[0]] })],
    ['the core', transport({ steps: [{ module: 'core', from: '2026.10.0', to: '2026.11.0' }] })],
    ['a version with shell characters', transport({ steps: [{ module: 'imkerei', from: '2026.10.0', to: '2026.11.0; rm -rf /' }] })],
    ['a development version', transport({ steps: [{ module: 'imkerei', from: 'dev+abc', to: '2026.11.0' }] })],
    ['an extra field of a step', transport({ steps: [{ ...steps[0], image: 'evil' }] })],
    ['steps as text', transport({ steps: 'imkerei' })],
    ['no structure', transport({ structure: undefined })],
    ['no with_departments', transport({ with_departments: undefined })],
    [`${MAX_STRUCTURE_STEPS + 1} structure steps`, transport({ structure: Array.from({ length: MAX_STRUCTURE_STEPS + 1 }, (_, i) => structStep({ confirm: `imker@g${i}`, group: `g${i}` })) })],
    ['an unknown kind of structure step', transport({ structure: [structStep({ kind: 'group_delete' })] })],
    ['a key with shell characters', transport({ structure: [structStep({ group: 'fb; rm -rf /' })] })],
    ['a key with capitals', transport({ structure: [structStep({ department: 'Fussball' })] })],
    ['an invalid role', transport({ structure: [structStep({ role: '../x' })] })],
    ['an unknown kind of group', transport({ structure: [structStep({ group_kind: 'auto' })] })],
    ['a negative reach', transport({ structure: [structStep({ reach: -1 })] })],
    ['a broken reach', transport({ structure: [structStep({ reach: 2.5 })] })],
    ['a reach without confirm key', transport({ structure: [structStep({ confirm: undefined })] })],
    ['a confirm key without reach', transport({ structure: [structStep({ reach: undefined })] })],
    ['an invalid confirm key', transport({ structure: [structStep({ confirm: 'imker@FB' })] })],
    ['a confirm key twice', transport({ structure: [structStep(), structStep()] })],
    ['a rule line with an extra field', transport({ structure: [structStep({ rule: [{ department: 'fb', subtree: false, fee_type: '', member: 'x' }] })] })],
    ['a sensitive right with shell characters', transport({ structure: [structStep({ sensitive: ['a.b; rm'] })] })],
    ['a person in a structure step', transport({ structure: [structStep({ accounts: ['x'] })] })],
    ['a reach on a role step without key', transport({ roles: [{ ...roleUpdate, reach: 2 }] })],
  ])('refuses a transport with %s', (_, text) => {
    expect(parseConfirm(text)).toBeNull();
  });

  it.each([
    [JSON.stringify({ type: 'confirm_closed', id: ID, state: 'confirmed' }), { id: ID, state: 'confirmed' }],
    [JSON.stringify({ type: 'confirm_closed', id: ID, state: 'expired' }), { id: ID, state: 'expired' }],
    [JSON.stringify({ type: 'confirm_closed', id: ID, state: 'pending' }), null],
    [JSON.stringify({ type: 'confirm_closed', id: ID, state: 'confirmed', job: 'x' }), null],
    [JSON.stringify({ type: 'confirm_closed', id: 'x', state: 'confirmed' }), null],
    [JSON.stringify({ type: 'confirm', id: ID, state: 'confirmed' }), null],
    ['not json', null],
  ])('parseConfirmClosed(%s)', (text, want) => {
    expect(parseConfirmClosed(text)).toEqual(want);
  });
});

describe('confirmRequest', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('confirms the structure and gives back exactly the reach of the request', async () => {
    const mock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => jsonResponse({ job: null }, 202));
    vi.stubGlobal('fetch', mock);
    await confirmRequest({
      id: ID,
      action: 'transport',
      module: '',
      all: false,
      expiresAt: new Date(),
      planId: 'ab'.repeat(32),
      withDepartments: true,
      steps: [],
      roles: [{ kind: 'role_update', role: 'imker', name: '', add: ['core.roles.write'], remove: [], holders: null, reach: 0, confirm: 'role:imker' }],
      structure: [
        { kind: 'group_create', department: '', feeType: '', group: 'g', parent: '', groupKind: 'manual', role: '', name: 'G', rule: null, reach: null, confirm: '', sensitive: [] },
        { kind: 'role_group_bind', department: '', feeType: '', group: 'g', parent: '', groupKind: '', role: 'r', name: '', rule: null, reach: 3, confirm: 'r@g', sensitive: [] },
      ],
    });
    const [input, init] = mock.mock.calls[0]!;
    expect(String(input)).toBe(`/api/v1/terminal/confirmations/${ID}`);
    expect(JSON.parse(String(init?.body))).toEqual({
      action: 'transport',
      module: '',
      all: false,
      plan_id: 'ab'.repeat(32),
      confirm_structure: true,
      confirm_reach: { 'role:imker': 0, 'r@g': 3 },
    });
  });
});
