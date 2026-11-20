// Action details, copied in part from Stockkarte (fork of Hive-Pal, MIT,
// see modules/imkerei/NOTICE): packages/shared-schemas/src/actions
// (feeding.ts with BUILTIN_FEED_TYPES and FEED_ENTRY_UNITS, the detail
// schemas of the five kinds this UI edits), as TypeScript types. The Go
// server checks them (modules/imkerei/internal/api/actions.go).
import type { HiveStatus } from './index';

export const ACTION_TYPES = [
  'FEEDING',
  'TREATMENT',
  'FRAME',
  'HARVEST',
  'BOX_CONFIGURATION',
  'MAINTENANCE',
  'NOTE',
  'STATUS_CHANGE',
  'SPLIT',
  'OTHER',
] as const;
export type ActionType = (typeof ACTION_TYPES)[number];

/**
 * What this UI creates and changes in the action dialog; BOX_CONFIGURATION
 * and OTHER stay to read. SPLIT comes from the split wizard and changes
 * only its date and notes (split-action.tsx); HARVEST comes from finishing
 * a harvest and changes only with it.
 */
export const EDITABLE_ACTION_TYPES = ['FEEDING', 'TREATMENT', 'FRAME', 'MAINTENANCE', 'NOTE', 'STATUS_CHANGE'] as const;
export type EditableActionType = (typeof EDITABLE_ACTION_TYPES)[number];

export const FEED_ENTRY_UNITS = ['g', 'kg', 'ml', 'l'] as const;
export type FeedEntryUnit = (typeof FEED_ENTRY_UNITS)[number];
export const isVolumeFeedUnit = (u: FeedEntryUnit) => u === 'ml' || u === 'l';

/** A built-in feed type: density in g/ml (null when weighed), sugar in % by weight. */
export interface BuiltinFeedType {
  id: string;
  label: string;
  density: number | null;
  sugarContent: number;
  /** The ratio Stockkarte keeps in the old field concentration. */
  concentration?: string;
}

export const BUILTIN_FEED_TYPES: readonly BuiltinFeedType[] = [
  { id: 'SYRUP_1_1', label: 'Syrup 1:1', density: 1.23, sugarContent: 50, concentration: '1:1' },
  { id: 'SYRUP_3_2', label: 'Syrup 3:2', density: 1.31, sugarContent: 61.5, concentration: '3:2' },
  { id: 'SYRUP_2_1', label: 'Syrup 2:1', density: 1.33, sugarContent: 66.7, concentration: '2:1' },
  { id: 'APIINVERT', label: 'Apiinvert', density: 1.28, sugarContent: 72.7 },
  { id: 'FONDANT', label: 'Fondant', density: null, sugarContent: 88 },
  { id: 'CANDY', label: 'Candy', density: null, sugarContent: 100 },
  { id: 'DRY_SUGAR', label: 'Dry sugar', density: null, sugarContent: 100 },
  { id: 'HONEY', label: 'Honey', density: 1.42, sugarContent: 80 },
  { id: 'POLLEN_PATTY', label: 'Pollen patty', density: null, sugarContent: 0 },
  { id: 'PROTEIN_CANDY', label: 'Protein candy', density: null, sugarContent: 0 },
];

export const getBuiltinFeedType = (id: string | undefined) => BUILTIN_FEED_TYPES.find((f) => f.id === id);

export const FEED_FORMS = ['SYRUP', 'INVERT_SYRUP', 'FONDANT', 'CANDY', 'DRY_SUGAR', 'HONEY', 'PROTEIN', 'OTHER'] as const;
export type FeedForm = (typeof FEED_FORMS)[number];

/** Forms that flow: only these have a density (g/ml). */
export const LIQUID_FEED_FORMS: readonly FeedForm[] = ['SYRUP', 'INVERT_SYRUP', 'HONEY', 'OTHER'];
export const MAX_FEED_LABEL = 80;
export const MAX_FEED_DENSITY = 2;

/** A feed type of one's own (GET /api/users/feed-types). */
export interface UserFeedType {
  id: string;
  label: string;
  form: FeedForm;
  density: number | null;
  sugarContent: number;
  archived: boolean;
}

/** Body of POST /api/users/feed-types and of PUT without archived. */
export interface UserFeedTypeInput {
  label: string;
  form: FeedForm;
  density: number | null;
  sugarContent: number;
}

export interface FeedingDetails {
  type: 'FEEDING';
  feedType: string;
  amount: number;
  unit: string;
  concentration?: string;
  feedTypeId?: string;
  enteredAmount?: number;
  enteredUnit?: FeedEntryUnit;
  amountG?: number;
  density?: number;
  sugarContent?: number;
  sugarG?: number;
  waterAddedMl?: number;
}

export interface FrameDetails {
  type: 'FRAME';
  quantity: number;
}

export const MAINTENANCE_COMPONENTS = ['BOX', 'BOTTOM_BOARD', 'COVER'] as const;
export const MAINTENANCE_STATUSES = ['CLEANED', 'REPLACED'] as const;

export interface MaintenanceDetails {
  type: 'MAINTENANCE';
  component: (typeof MAINTENANCE_COMPONENTS)[number];
  status: (typeof MAINTENANCE_STATUSES)[number];
}

export interface NoteDetails {
  type: 'NOTE';
  content: string;
}

export interface StatusChangeDetails {
  type: 'STATUS_CHANGE';
  fromStatus?: HiveStatus;
  toStatus: HiveStatus;
}

export const QUEEN_DISPOSITIONS = ['STAYED_WITH_SOURCE', 'MOVED_TO_NEW', 'NEW_IS_QUEENLESS'] as const;
export type QueenDisposition = (typeof QUEEN_DISPOSITIONS)[number];
export const SPLIT_ROLES = ['SOURCE', 'NEW'] as const;
export type SplitRole = (typeof SPLIT_ROLES)[number];

/**
 * A SPLIT action as the server answers it (splitJSON in
 * internal/api/actions.go): framesMoved is the sum; counterpartHiveId is
 * missing when the other hive is gone or out of reach of the reader.
 */
export interface SplitDetails {
  type: 'SPLIT';
  splitId: string;
  role: SplitRole;
  counterpartHiveId?: string;
  framesMoved: number;
  queenDisposition: QueenDisposition;
}

/** Body of POST /api/hives/{id}/split as this UI sends it: never queenId or followUpDays. */
export interface SplitInput {
  date: string;
  newHiveName: string;
  apiaryId?: string;
  framesMoved: { boxId: string; count: number }[];
  queenDisposition: QueenDisposition;
  notes?: string;
}

export interface SplitResult {
  splitId: string;
  sourceHiveId: string;
  newHiveId: string;
}

/** Why the server refuses to undo a split without force (store.Reason* of the module), in its order. */
export const SPLIT_CONFLICT_REASONS = ['inspections', 'actions', 'quickChecks', 'varroaCounts', 'offspring', 'batches', 'queens', 'daughterChanged'] as const;
export type SplitConflictReason = (typeof SPLIT_CONFLICT_REASONS)[number];

/** The reasons of a 409 of an undo; unknown ones are left out, a stamp only with daughterChanged. */
export interface SplitConflict {
  reasons: SplitConflictReason[];
  daughterChangedAt?: string;
}

/** The conflict in the body of a 409 of an undo, empty reasons when the body has none. */
export function splitConflictOf(body: unknown): SplitConflict {
  const b = (body ?? {}) as { reasons?: unknown; daughterChangedAt?: unknown };
  const given = Array.isArray(b.reasons) ? b.reasons : [];
  const reasons = SPLIT_CONFLICT_REASONS.filter((r) => given.includes(r));
  const at = b.daughterChangedAt;
  return reasons.includes('daughterChanged') && typeof at === 'string' && !Number.isNaN(Date.parse(at))
    ? { reasons, daughterChangedAt: at }
    : { reasons };
}

/** Limits of the server (internal/api/split.go, maxNameLen in apiaries.go). */
export const MAX_SPLIT_FRAMES = 1000;
export const MAX_HIVE_NAME = 200;

/** The split details of an action, when they have the shape of the server. */
export function splitDetailsOf(a: { type: string; details?: ActionDetails }): SplitDetails | undefined {
  const d = a.details;
  if (a.type !== 'SPLIT' || !d || typeof d.splitId !== 'string') return undefined;
  if (d.role !== 'SOURCE' && d.role !== 'NEW') return undefined;
  return d as unknown as SplitDetails;
}

/** Details as the server answers; unknown kinds keep their fields. */
export type ActionDetails = Record<string, unknown> & { type: string };

/** An action as GET /api/actions and an inspection have it. */
export interface Action {
  id: string;
  hiveId?: string;
  inspectionId?: string | null;
  /** The harvest that made a HARVEST action; null for one of an older harvest gone since. */
  harvestId?: string | null;
  /** The apiary of that harvest, where its honey comes from; id and name null where the reader does not reach it. */
  harvestApiary?: { id: string | null; name: string | null };
  date: string;
  type: string;
  notes?: string;
  details?: ActionDetails;
  createdByUserName?: string | null;
}

/** An action in the body of an inspection, POST and PUT /api/actions: input fields only. */
export interface ActionInput {
  type: string;
  notes?: string;
  details: ActionDetails;
}

/** Limits of the server (internal/api/actions.go and inspections.go). */
export const MAX_INSPECTION_ACTIONS = 50;
export const MAX_FRAME_DELTA = 1000;
export const MAX_FEED_AMOUNT = 1_000_000;
export const MAX_NOTES = 10_000;
