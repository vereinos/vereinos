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
