/**
 * A move of a hive between apiaries of its keeper (GET /api/hives/{id}/moves).
 * An apiary the reader does not reach has neither ID nor name; one deleted
 * since keeps its name without ID.
 */
export interface HiveMove {
  id: string;
  hiveId: string;
  /** Shared by the hives moved together. */
  groupId: string;
  /** The start of the day of the move in the time zone of the club. */
  date: string;
  fromApiaryId: string | null;
  fromApiaryName: string | null;
  toApiaryId: string | null;
  toApiaryName: string | null;
  notes: string | null;
  /** The newest move of the hive, the only one that can be undone. */
  latest: boolean;
  createdAt: string;
}

/** POST /api/hives/moves; date is a day (YYYY-MM-DD). */
export interface HiveMoveInput {
  hiveIds: string[];
  toApiaryId: string;
  date: string;
  notes?: string;
}

/** Limits of the server (internal/api/moves.go). */
export const MAX_MOVE_HIVES = 100;
export const MAX_MOVE_NOTES = 10000;

export type YearBasis = 'calendar' | 'beeyear';

/** The figures of a year report, of a hive or of all. */
export interface YearFigures {
  honeyKg: number;
  feedKg: number;
  /** Feedings whose mass is not known. */
  feedUnweighed: number;
  treatments: number;
  inspections: number;
  wintered: number;
  overwintered: number;
  losses: number;
  /** Active hives on the cutoff day. */
  active: number;
}

export interface YearReportHive extends YearFigures {
  hiveId: string;
  name: string;
  apiaryName: string;
}

export interface ApiaryAmount {
  apiaryId: string | null;
  name: string;
  kg?: number;
  count?: number;
}

/** GET /api/reports/year; days are YYYY-MM-DD in the time zone of the club. */
export interface YearReport {
  basis: YearBasis;
  year: number;
  from: string;
  to: string;
  winterStart: string;
  winterEnd: string;
  cutoff: string;
  total: YearFigures;
  honeyByApiary: ApiaryAmount[];
  activeByApiary: ApiaryAmount[];
  hives: YearReportHive[];
}

export interface YearReportQuery {
  basis: YearBasis;
  year: number;
  /** YYYY-MM-DD; empty is 1 January of the year. */
  cutoff: string;
}
