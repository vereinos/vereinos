import { beforeAll, describe, expect, it } from 'vitest';
import { hive } from '@/test/fake-server';
import { addDays, dueBucket, endOfLocalDay, frequencyOf, nextDay, suggestDay } from './schedule';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };

// Between local and UTC midnight the server still counts yesterday.
beforeAll(() => {
  process.env.TZ = 'Europe/Berlin';
});

/** Local 1 November 00:30; in UTC still 31 October. */
const NOW = new Date('2026-10-31T23:30:00Z');

describe('dueBucket', () => {
  it('splits by the local day, not by the status of the server', () => {
    expect(dueBucket('2026-11-01T11:00:00Z', NOW)).toBe('today');
    // The server still has this one as SCHEDULED until midnight UTC.
    expect(dueBucket('2026-10-31T11:00:00Z', NOW)).toBe('overdue');
    expect(dueBucket('2026-11-02T11:00:00Z', NOW)).toBe('upcoming');
  });

  it('counts a time late on the local day to that day', () => {
    expect(dueBucket('2026-11-01T22:59:00Z', NOW)).toBe('today');
    expect(dueBucket('2026-11-01T23:00:00Z', NOW)).toBe('upcoming');
  });
});

describe('endOfLocalDay', () => {
  it('is 23:59:59.999 local time as an instant', () => {
    expect(endOfLocalDay(NOW)).toBe('2026-11-01T22:59:59.999Z');
  });

  it('follows summer time', () => {
    expect(endOfLocalDay(new Date('2026-07-01T10:00:00Z'))).toBe('2026-07-01T21:59:59.999Z');
  });
});

describe('suggestDay', () => {
  const withFrequency = (frequencyDays: number) => ({ inspection: { frequencyDays, calendarEnabled: true } });

  it('is today when the last inspection plus the frequency has passed', () => {
    expect(suggestDay(hive({ lastInspectionDate: '2026-10-20T11:00:00Z', settings: withFrequency(7) }), NOW)).toBe('2026-11-01');
  });

  it('is the last inspection plus the frequency', () => {
    expect(suggestDay(hive({ lastInspectionDate: '2026-10-30T11:00:00Z', settings: withFrequency(7) }), NOW)).toBe('2026-11-06');
    expect(suggestDay(hive({ lastInspectionDate: '2026-10-30T11:00:00Z', settings: withFrequency(14) }), NOW)).toBe('2026-11-13');
  });

  it('takes 7 days without settings, as the server', () => {
    const h = hive({ lastInspectionDate: '2026-10-30T11:00:00Z' });
    expect(frequencyOf(h)).toBe(7);
    expect(suggestDay(h, NOW)).toBe('2026-11-06');
  });

  it('is today without a last inspection', () => {
    expect(suggestDay(hive(), NOW)).toBe('2026-11-01');
  });
});

describe('addDays', () => {
  it('stays on the calendar across the end of summer time', () => {
    expect(addDays('2026-10-24', 7)).toBe('2026-10-31');
    expect(addDays('2026-12-30', 3)).toBe('2027-01-02');
  });
});

describe('nextDay', () => {
  it('is the day plus the frequency, across the end of summer time', () => {
    // Summer time ends on 25 October 2026.
    expect(nextDay('2026-10-22', 7, new Date('2026-10-22T10:00:00Z'))).toBe('2026-10-29');
    // and begins on 29 March 2026.
    expect(nextDay('2026-03-27', 3, new Date('2026-03-27T10:00:00Z'))).toBe('2026-03-30');
  });

  it('is today when the result lies in the past', () => {
    expect(nextDay('2026-10-20', 7, NOW)).toBe('2026-11-01');
    expect(nextDay('2026-10-25', 7, NOW)).toBe('2026-11-01');
    expect(nextDay('2026-10-26', 7, NOW)).toBe('2026-11-02');
  });
});
