// Unit tests of web/e2e/allow.ts and the date helpers (node:test, no
// browser): `pnpm --filter @vereinos/e2e unit`, run by scripts/check.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { allow } from '../allow.ts';
import { allowance } from './findings.ts';
import { day, todayPattern } from './i18n.ts';

const profile =
  'label-content-name-mismatch (serious): Elements must have their visible text as part of their accessible name – vos-topbar,.profile-btn';
const reload =
  'Failed to load resource: the server responded with a status of 404 (Not Found) (/api/inspections/6ea2cd8f-30cb-4a05-80c7-65db0e8928fe:0)';
const hive = '/hives/06785971-34db-4055-a254-1b0a804ecd81';

test('allow.ts holds exactly the two known findings, each with reason and follow-up job', () => {
  // A new entry is a deliberate change: here, in allow.ts and in
  // "Bekannte Befunde" of docs/browserpruefung.md. It goes with the fix.
  assert.deepEqual(
    allow.map((a) => a.kind),
    ['axe', 'console'],
  );
  for (const a of allow) {
    assert.match(a.backlog, /^Backlog: Folgejob \S/);
    assert.ok(a.reason.length > 20, a.reason);
    assert.match(a.detail.source, /^\^.*\$$/, 'detail is anchored');
  }
});

test('the top bar entry matches only the profile button', () => {
  assert.ok(allowance(allow, { kind: 'axe', page: '/apiaries', detail: profile }));
  assert.ok(allowance(allow, { kind: 'axe', page: hive, detail: profile }));
  // Another element, another rule, another kind: still a finding.
  assert.equal(allowance(allow, { kind: 'axe', page: '/', detail: profile.replace('.profile-btn', '.apps-btn') }), undefined);
  assert.equal(
    allowance(allow, { kind: 'axe', page: '/', detail: `${profile}, main > button` }),
    undefined,
    'a second element with the same rule',
  );
  assert.equal(allowance(allow, { kind: 'axe', page: '/', detail: profile.replace('label-content', 'button') }), undefined);
  assert.equal(allowance(allow, { kind: 'console', page: '/', detail: profile }), undefined);
});

test('the reload entry matches only the 404 of an inspection on the page of a hive', () => {
  assert.ok(allowance(allow, { kind: 'console', page: hive, detail: reload }));
  assert.equal(allowance(allow, { kind: 'console', page: '/apiaries', detail: reload }), undefined);
  assert.equal(allowance(allow, { kind: 'console', page: hive, detail: reload.replace('404 (Not Found)', '500 (Internal Server Error)') }), undefined);
  assert.equal(allowance(allow, { kind: 'console', page: hive, detail: reload.replace('/api/inspections/', '/api/hives/') }), undefined);
  assert.equal(allowance(allow, { kind: 'http', page: hive, detail: reload }), undefined);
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
