import type { ActiveQueen, QueenColor } from '@/types';

/**
 * The international marking colour of a queen of year by its last digit
 * (1/6 white, 2/7 yellow, 3/8 red, 4/9 green, 5/0 blue), as QueenColor in
 * the module (internal/store/queens.go); null without a year.
 */
export function queenColor(year: number | null | undefined): QueenColor | null {
  if (year === null || year === undefined || !Number.isInteger(year)) return null;
  const digit = ((year % 10) + 10) % 10;
  if (digit === 1 || digit === 6) return 'WHITE';
  if (digit === 2 || digit === 7) return 'YELLOW';
  if (digit === 3 || digit === 8) return 'RED';
  if (digit === 4 || digit === 9) return 'GREEN';
  return 'BLUE';
}

/** The CSS token of a colour (web/ui/src/tokens.css); the colour also always stands as text. */
export const queenColorVar = (c: QueenColor) => `var(--vos-queen-${c.toLowerCase()})`;

/** What the hint beside "Königin gesehen" says, null without a queen. */
export function queenHintParts(q: ActiveQueen | null | undefined): { marked: boolean; color: QueenColor | null; year: number | null } | null {
  if (!q) return null;
  return { marked: q.marked, color: q.color ?? queenColor(q.year), year: q.year };
}
