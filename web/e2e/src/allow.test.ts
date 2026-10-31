// Unit tests of web/e2e/allow.ts and the date helpers (node:test, no
// browser): `pnpm --filter @vereinos/e2e unit`, run by scripts/check.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { allow } from '../allow.ts';
import { day, todayPattern } from './i18n.ts';

test('allow.ts is empty', () => {
  // A new entry is a deliberate change: here, in allow.ts and in
  // "Bekannte Befunde" of docs/browserpruefung.md. It goes with the fix.
  assert.equal(allow.length, 0);
});

test('day counts calendar days in Europe/Berlin, across midnight and summer time', () => {
  // 23:30 in Berlin on 27 March 2027 (CET), the night before summer time.
  const late = Date.UTC(2027, 2, 27, 22, 30);
  assert.equal(day(0, late), '2027-03-27');
  assert.equal(day(2, late), '2027-03-29');
  // 00:30 in Berlin is still the evening before in UTC.
  assert.equal(day(0, Date.UTC(2026, 9, 31, 23, 30)), '2026-11-01');
  // End of a month and of a year.
  assert.equal(day(1, Date.UTC(2026, 11, 31, 10)), '2027-01-01');
});

test('todayPattern accepts the day before for a moment after midnight', () => {
  const justAfter = Date.UTC(2026, 9, 31, 23, 1); // 00:01 in Berlin on 1 November
  assert.ok(todayPattern(5 * 60_000, justAfter).test('2026-11-01'));
  assert.ok(todayPattern(5 * 60_000, justAfter).test('2026-10-31'));
  const noon = Date.UTC(2026, 9, 31, 11);
  assert.ok(todayPattern(5 * 60_000, noon).test('2026-10-31'));
  assert.equal(todayPattern(5 * 60_000, noon).test('2026-10-30'), false);
});
