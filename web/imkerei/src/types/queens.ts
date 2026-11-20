// Queens (W4): queen.schema.ts of Stockkarte without breeding; the colour
// comes from the year (lib/queens.ts), never stored.

export const QUEEN_STATUSES = ['VIRGIN', 'ACTIVE', 'REPLACED', 'DEAD', 'UNKNOWN'] as const;
export type QueenStatus = (typeof QUEEN_STATUSES)[number];

export const QUEEN_SOURCES = ['OWN_REARING', 'PURCHASED', 'SWARM', 'SUPERSEDURE'] as const;
export type QueenSource = (typeof QUEEN_SOURCES)[number];

export const QUEEN_COLORS = ['WHITE', 'YELLOW', 'RED', 'GREEN', 'BLUE'] as const;
export type QueenColor = (typeof QUEEN_COLORS)[number];

export type QueenEventKind = 'INSTALL' | 'REQUEEN' | 'SPLIT' | 'SPLIT_UNDO' | 'TRANSFER' | 'REMOVED';

export const MAX_QUEEN_LINE = 200;
export const MAX_QUEEN_NOTES = 5000;

/** activeQueen of a hive (list and one hive). */
export interface ActiveQueen {
  id: string;
  hiveId: string;
  year: number | null;
  color: QueenColor | null;
  marked: boolean;
  clipped: boolean;
  status: QueenStatus;
  source: QueenSource | null;
  installedAt: string | null;
}

export interface Queen {
  id: string;
  hiveId: string | null;
  hiveName: string | null;
  apiaryId: string | null;
  apiaryName: string | null;
  year: number | null;
  color: QueenColor | null;
  marked: boolean;
  clipped: boolean;
  source: QueenSource | null;
  status: QueenStatus;
  line: string | null;
  notes: string | null;
  installedAt: string | null;
  replacedAt: string | null;
  statusChangedAt: string;
  createdAt: string;
  updatedAt: string;
}

export interface QueenEvent {
  id: string;
  queenId: string;
  fromHiveId: string | null;
  fromHiveName: string | null;
  toHiveId: string | null;
  toHiveName: string | null;
  movedAt: string;
  kind: QueenEventKind;
  notes: string | null;
}

/** A queen with her events; in the history of a hive only those there. */
export interface QueenDetail extends Queen {
  movements: QueenEvent[];
}

/** Body of POST /api/queens and PATCH /api/queens/{id} as this UI sends it. */
export interface QueenInput {
  hiveId?: string;
  year: number | null;
  marked: boolean;
  clipped: boolean;
  source: QueenSource | null;
  line: string | null;
  notes: string | null;
  installedAt: string;
}

/** Body of POST /api/queens/{id}/transfer for taking a queen out of her hive. */
export interface QueenRemoval {
  toHiveId: null;
  status: 'DEAD' | 'UNKNOWN';
}
