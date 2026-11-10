import { describe, expect, it, vi } from 'vitest';
import { debounce, fitSize, MAX_SIZE, SCROLLBAR_WIDTH } from './size';

describe('fitSize', () => {
  it.each([
    ['a desktop box', 800 + SCROLLBAR_WIDTH, 400, 8, 17, { rows: 23, cols: 100 }],
    ['a phone', 320, 300, 8.4, 17, { rows: 17, cols: 36 }],
    ['at least one row and column', 10, 5, 8, 17, { rows: 1, cols: 1 }],
    ['at most the limit of the core', 100_000, 100_000, 1, 1, { rows: MAX_SIZE, cols: MAX_SIZE }],
    ['nothing laid out', 0, 0, 8, 17, null],
    ['no cell measured', 800, 400, 0, 0, null],
  ])('%s', (_, w, h, cw, ch, want) => {
    expect(fitSize(w, h, cw, ch)).toEqual(want);
  });
});

describe('debounce', () => {
  it('calls once with the last arguments, and not after cancel', () => {
    vi.useFakeTimers();
    try {
      const f = vi.fn();
      const d = debounce(f, 100);
      d(1);
      d(2);
      vi.advanceTimersByTime(99);
      expect(f).not.toHaveBeenCalled();
      vi.advanceTimersByTime(1);
      expect(f).toHaveBeenCalledExactlyOnceWith(2);
      d(3);
      d.cancel();
      vi.advanceTimersByTime(200);
      expect(f).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });
});
