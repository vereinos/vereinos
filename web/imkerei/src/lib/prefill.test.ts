import { describe, expect, it } from 'vitest';
import { EMPTY_OBSERVATIONS, inspection } from '@/test/fake-server';
import { CARRIED, carriedObservations, hasCarried, lastCompleted } from './prefill';

const NOW = new Date('2026-11-03T09:00:00.000Z');
const DAY = 24 * 60 * 60 * 1000;
const ago = (days: number) => new Date(NOW.getTime() - days * DAY).toISOString();

describe('lastCompleted', () => {
  it('takes the newest completed one before now, never the plan itself', () => {
    const list = [
      inspection({ id: 'a', date: ago(10) }),
      inspection({ id: 'b', date: ago(3) }),
      inspection({ id: 'p1', date: ago(1) }),
      inspection({ id: 'c', date: ago(5) }),
    ];
    expect(lastCompleted(list, 'p1', NOW)?.id).toBe('b');
  });

  it('skips planned, overdue and cancelled ones, and those after now', () => {
    const list = [
      inspection({ id: 'a', date: ago(20) }),
      inspection({ id: 's', date: ago(2), status: 'SCHEDULED' }),
      inspection({ id: 'o', date: ago(2), status: 'OVERDUE' }),
      inspection({ id: 'x', date: ago(1), status: 'CANCELLED' }),
      inspection({ id: 'f', date: new Date(NOW.getTime() + 60_000).toISOString() }),
    ];
    expect(lastCompleted(list, 'p1', NOW)?.id).toBe('a');
  });

  it('takes none older than 90 days', () => {
    expect(lastCompleted([inspection({ id: 'a', date: ago(90) })], 'p1', NOW)?.id).toBe('a');
    expect(lastCompleted([inspection({ id: 'a', date: new Date(NOW.getTime() - 90 * DAY - 1).toISOString() })], 'p1', NOW)).toBeUndefined();
    expect(lastCompleted([], 'p1', NOW)).toBeUndefined();
  });
});

describe('carriedObservations', () => {
  it('gives exactly the six fields; what was not recorded stays null', () => {
    const c = carriedObservations(
      inspection({
        observations: { ...EMPTY_OBSERVATIONS, strength: 8, totalFrames: 10, honeyFrames: 0, queenSeen: true, eggsFrames: 3, additionalObservations: ['calm'] },
      }),
    );
    expect(Object.keys(c).sort()).toEqual([...CARRIED].sort());
    expect(c).toEqual({ totalFrames: 10, strength: 8, honeyStores: null, pollenStores: null, honeyFrames: 0, pollenFrames: null });
    expect(hasCarried(c)).toBe(true);
    expect(hasCarried(carriedObservations(inspection()))).toBe(false);
    expect(hasCarried(undefined)).toBe(false);
  });
});
