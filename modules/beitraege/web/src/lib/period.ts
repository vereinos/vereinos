import type { TFunction } from 'i18next';
import type { PeriodKind } from '@/types';

/** A period of a charge run: 2027, 2027-H1, 2027-Q2 or 2027-03. */
export interface PeriodParts {
  kind: PeriodKind;
  year: number;
  /** Half 1–2, quarter 1–4 or month 1–12; 1 for a year. */
  part: number;
}

/** How many parts a year has of each kind. */
export const PARTS: Record<PeriodKind, number> = { YEAR: 1, HALF: 2, QUARTER: 4, MONTH: 12 };

export function periodString({ kind, year, part }: PeriodParts): string {
  switch (kind) {
    case 'HALF':
      return `${year}-H${part}`;
    case 'QUARTER':
      return `${year}-Q${part}`;
    case 'MONTH':
      return `${year}-${String(part).padStart(2, '0')}`;
    default:
      return String(year);
  }
}

const PATTERN = /^(\d{4})(?:-H([12])|-Q([1-4])|-(0[1-9]|1[0-2]))?$/;

export function parsePeriod(s: string): PeriodParts | null {
  const m = PATTERN.exec(s);
  if (!m) return null;
  const year = Number(m[1]);
  if (m[2]) return { kind: 'HALF', year, part: Number(m[2]) };
  if (m[3]) return { kind: 'QUARTER', year, part: Number(m[3]) };
  if (m[4]) return { kind: 'MONTH', year, part: Number(m[4]) };
  return { kind: 'YEAR', year, part: 1 };
}

/** The name of a month in lang, e.g. "März". */
export function monthName(month: number, lang: string): string {
  return new Intl.DateTimeFormat(lang, { month: 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(2000, month - 1, 1)));
}

/** A period in words: "2027", "1. Halbjahr 2027", "2. Quartal 2027", "März 2027". */
export function periodLabel(s: string, t: TFunction, lang: string): string {
  const p = parsePeriod(s);
  if (!p) return s;
  switch (p.kind) {
    case 'HALF':
      return t('period.half', { n: p.part, year: p.year });
    case 'QUARTER':
      return t('period.quarter', { n: p.part, year: p.year });
    case 'MONTH':
      return `${monthName(p.part, lang)} ${p.year}`;
    default:
      return String(p.year);
  }
}

/** The years a charge run may take: five back, two ahead (the server takes up to two years after today). */
export function runYears(now = new Date()): number[] {
  const y = now.getFullYear();
  return Array.from({ length: 8 }, (_, i) => y - 5 + i);
}
