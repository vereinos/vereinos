import { describe, expect, it } from 'vitest';
import { isEndReason, parseConfirm, parseConfirmClosed, parseEnd, resizeMessage, terminalSocketURL } from './terminal';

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
  const transport = (over: Record<string, unknown> = {}) => confirm({ action: 'transport', module: '', plan_id: PLAN, steps, roles: [], ...over });
  const roleCreate = { kind: 'role_create', role: 'kasse', name: 'Kasse\u202e', add: ['core.members.read'], remove: [] };
  const roleUpdate = { kind: 'role_update', role: 'imker', name: '', add: [], remove: ['imkerei.staende.schreiben'], holders: 2 };

  it('reads a transport with its role steps', () => {
    expect(parseConfirm(transport({ steps: [], roles: [roleCreate, roleUpdate] }))?.roles).toEqual([
      { ...roleCreate, holders: null },
      roleUpdate,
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
      steps,
      roles: [],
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
