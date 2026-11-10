import { describe, expect, it } from 'vitest';
import { createLeaveHandler, type LeaveDirection } from './keys';

function key(key: string, init: KeyboardEventInit = {}, type = 'keydown') {
  return new KeyboardEvent(type, { key, cancelable: true, ...init });
}

/** Feeds events at the given times; returns what each returned and where the focus went. */
function run(events: [number, KeyboardEvent][]) {
  let clock = 0;
  const left: LeaveDirection[] = [];
  const handler = createLeaveHandler((d) => left.push(d), () => clock);
  const results = events.map(([at, e]) => {
    clock = at;
    return handler(e);
  });
  return { results, left, prevented: events.map(([, e]) => e.defaultPrevented) };
}

describe('createLeaveHandler', () => {
  it.each<[string, [number, KeyboardEvent][], boolean[], LeaveDirection[]]>([
    ['Tab alone goes to the shell', [[0, key('Tab')]], [true], []],
    ['Shift+Tab alone goes to the shell', [[0, key('Tab', { shiftKey: true })]], [true], []],
    ['Esc then Tab leaves forward', [[0, key('Escape')], [500, key('Tab')]], [true, false], ['forward']],
    [
      'Esc, Shift, Shift+Tab leaves backward',
      [[0, key('Escape')], [100, key('Shift', { shiftKey: true })], [200, key('Tab', { shiftKey: true })]],
      [true, true, false],
      ['backward'],
    ],
    ['exactly one second still leaves', [[0, key('Escape')], [1000, key('Tab')]], [true, false], ['forward']],
    ['later than a second goes to the shell', [[0, key('Escape')], [1001, key('Tab')]], [true, true], []],
    ['another key in between goes to the shell', [[0, key('Escape')], [100, key('a')], [200, key('Tab')]], [true, true, true], []],
    ['Ctrl+Tab after Esc goes on', [[0, key('Escape')], [100, key('Tab', { ctrlKey: true })]], [true, true], []],
    ['only once per Esc', [[0, key('Escape')], [100, key('Tab')], [200, key('Tab')]], [true, false, true], ['forward']],
    ['keyup of Esc does not count', [[0, key('Escape', {}, 'keyup')], [100, key('Tab')]], [true, true], []],
  ])('%s', (_, events, results, left) => {
    const got = run(events);
    expect(got.results).toEqual(results);
    expect(got.left).toEqual(left);
    // Only the Tab that leaves loses its default; Esc reaches the shell.
    expect(got.prevented).toEqual(results.map((r) => !r));
  });
});
