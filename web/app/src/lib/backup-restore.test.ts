import { afterEach, describe, expect, it } from 'vitest';
import de from '../locales/de.json';
import en from '../locales/en.json';
import {
  formatBytes,
  markResultSeen,
  RESTORE_CODES,
  RESTORE_OUTCOMES,
  RESTORE_STEPS,
  restoreCodeKey,
  restoreLogFileName,
  restoreStepOf,
  RESULT_CODES,
  resultCodeKey,
  rollbackStep,
  showResult,
  toRestoreStatus,
  type RestoreResult,
} from './backup-restore';

function text(locale: unknown, key: string): unknown {
  return key.split('.').reduce<unknown>((o, k) => (o as Record<string, unknown> | undefined)?.[k], locale);
}

afterEach(() => window.localStorage.clear());

describe('backup restore', () => {
  it('has a text in German and English for every code, outcome and step', () => {
    const keys = [
      ...RESTORE_CODES.map(restoreCodeKey),
      restoreCodeKey('something_new'),
      ...RESULT_CODES.map(resultCodeKey),
      resultCodeKey('rollback_start'),
      resultCodeKey('rollback_other'),
      resultCodeKey('something_new'),
      ...RESTORE_OUTCOMES.flatMap((o) => [`backup.restore.outcome.${o}.title`, `backup.restore.outcome.${o}.text`]),
      ...RESTORE_STEPS.map((s) => `backup.restore.steps.${s}`),
      ...['stop', 'restore', 'start'].map((s) => `backup.restore.rollbackSteps.${s}`),
    ];
    for (const locale of [de, en]) {
      expect(keys.filter((k) => typeof text(locale, k) !== 'string')).toEqual([]);
    }
  });

  it('maps codes, steps and phases', () => {
    expect(restoreCodeKey('corrupt')).toBe('backup.restore.code.corrupt');
    expect(restoreCodeKey('internal')).toBe('backup.restore.code.other');
    expect(resultCodeKey('backup_failed')).toBe('backup.restore.resultCode.backup_failed');
    expect(resultCodeKey('rollback_restore')).toBe('backup.restore.resultCode.rollback');
    expect(rollbackStep('rollback_restore')).toBe('restore');
    expect(rollbackStep('rollback_x')).toBeUndefined();
    expect(restoreStepOf(null)).toBe(-1);
    expect(restoreStepOf({ id: 'x', phase: 'checking' })).toBe(0);
    expect(restoreStepOf({ id: 'x', phase: 'health' })).toBe(4);
    expect(restoreStepOf({ id: 'x', phase: 'rolling_back' })).toBe(4);
    expect(restoreLogFileName('ab12/../x')).toBe('vos-core-restore-ab12.log');
  });

  it('reads the answer of the server and refuses one that does not fit', () => {
    const s = toRestoreStatus({
      available: true,
      upload_max: 10,
      pre_backup: 'ok',
      backups: [{ name: 'core-x.tar.age', created_at: '2026-12-01T00:00:00Z', size: 5, checksum: true }],
      session: { id: 'a', state: 'shiny_new', source: 'local', progress: { done: 1, total: 2 } },
      run: null,
      result: { id: 'a', outcome: 'exploded', code: 'x' },
    });
    expect(s.session?.state).toBe('failed');
    expect(s.session?.progress).toEqual({ done: 1, total: 2 });
    expect(s.result?.outcome).toBe('rollback_failed');
    expect(s.result?.replays).toBe(-1);
    expect(() => toRestoreStatus({ available: true })).toThrow();
    expect(() => toRestoreStatus({ available: true, backups: [{ name: 1 }] })).toThrow();
    expect(() => toRestoreStatus({ available: true, backups: [], session: { id: 'a', state: 'ready', source: 'local', preview: { created_at: 1 } } })).toThrow();
  });

  it('shows a result until "Got it" or for a week', () => {
    const now = Date.parse('2026-12-10T12:00:00Z');
    const r = (finished: string): RestoreResult => ({ id: 'r1', outcome: 'refused', code: 'busy', step: 'request', started_at: '', finished_at: finished, replays: -1, log: '' });
    expect(showResult(null, now)).toBe(false);
    expect(showResult(r('2026-12-09T12:00:00Z'), now)).toBe(true);
    expect(showResult(r('2026-12-01T12:00:00Z'), now)).toBe(false);
    markResultSeen('r1');
    expect(showResult(r('2026-12-09T12:00:00Z'), now)).toBe(false);
  });

  it('formats sizes', () => {
    expect(formatBytes(12_500_000, 'de')).toBe('12,5 MB');
    expect(formatBytes(4_294_967_296, 'en')).toBe('4.3 GB');
    expect(formatBytes(900, 'en')).toBe('0.9 kB');
  });
});
