import assert from 'node:assert/strict';
import { test } from 'node:test';
import { restOf } from './retry-after.ts';

test('restOf counts Retry-After from the answer, never below zero', () => {
  const cases: [string | undefined, number, number, number][] = [
    ['5', 1_000, 1_000, 5_000],
    ['5', 1_000, 3_500, 2_500],
    ['5', 1_000, 9_000, 0],
    ['0', 1_000, 1_000, 0],
    [' 1 ', 0, 200, 800],
  ];
  for (const [retryAfter, at, now, want] of cases) assert.equal(restOf({ retryAfter, at }, now), want, `${retryAfter} at ${at}, now ${now}`);
});

test('restOf refuses a 429 without Retry-After in seconds', () => {
  for (const retryAfter of [undefined, '', 'soon', '-1', 'Wed, 21 Oct 2026 07:28:00 GMT']) {
    assert.throws(() => restOf({ retryAfter, at: 0 }, 0), /Retry-After/, String(retryAfter));
  }
});
