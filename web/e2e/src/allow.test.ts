// Unit tests of web/e2e/allow.ts and the date helpers (node:test, no
// browser): `pnpm --filter @vereinos/e2e unit`, run by scripts/check.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { allow } from '../allow.ts';
import { allowance, type Allowance } from './findings.ts';
import { day, todayPattern } from './i18n.ts';

test('allow.ts holds exactly the known findings', () => {
  // A new entry is a deliberate change: here, in allow.ts and in
  // "Bekannte Befunde" of docs/browserpruefung.md. It goes with the fix.
  assert.deepEqual(
    allow.map((a) => `${a.module ?? '*'} ${a.kind} ${a.backlog}`),
    ['core console Backlog: Folgejob Datenauskunft ohne 404, solange keine Auskunft da ist'],
  );
});

test('the entry for the access report is as narrow as it says', () => {
  const entry = allow[0]!;
  const own = { kind: 'console' as const, page: '/konto/meine-daten', detail: 'Failed to load resource: the server responded with a status of 404 (Not Found) (/api/v1/data-export:0)' };
  const member = {
    kind: 'console' as const,
    page: '/verwaltung/mitglieder/0eccff0e-aac1-4fb8-9bfc-d2588a99486d',
    detail: 'Failed to load resource: the server responded with a status of 404 (Not Found) (/api/v1/data-export/members/0eccff0e-aac1-4fb8-9bfc-d2588a99486d:0)',
  };
  assert.equal(allowance(allow, own, 'core'), entry);
  assert.equal(allowance(allow, member, 'core'), entry);
  assert.equal(allowance(allow, own, 'imkerei'), undefined);
  assert.equal(allowance(allow, { ...own, detail: own.detail.replace('404 (Not Found)', '500 (Internal Server Error)') }, 'core'), undefined);
  assert.equal(allowance(allow, { ...own, page: '/verwaltung/mitglieder' }, 'core'), undefined);
  assert.equal(allowance(allow, { ...own, detail: own.detail.replace('data-export', 'members') }, 'core'), undefined);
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

test('an allowance with module holds only in runs of that module', () => {
  const core: Allowance = { kind: 'axe', detail: /^color-contrast/, module: 'core', reason: 'r', backlog: 'Backlog: Folgejob x' };
  const any: Allowance = { ...core, module: undefined };
  const f = { kind: 'axe' as const, page: '/', detail: 'color-contrast (serious)' };
  assert.equal(allowance([core], f, 'core'), core);
  assert.equal(allowance([core], f, 'imkerei'), undefined);
  assert.equal(allowance([any], f, 'imkerei'), any);
});
