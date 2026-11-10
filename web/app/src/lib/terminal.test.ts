import { describe, expect, it } from 'vitest';
import { isEndReason, parseEnd, resizeMessage, terminalSocketURL } from './terminal';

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
});
