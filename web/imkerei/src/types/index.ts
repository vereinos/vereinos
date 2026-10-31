// Types of the REST API, copied in part from Stockkarte (fork of Hive-Pal,
// MIT, see modules/imkerei/NOTICE): packages/shared-schemas/src/apiaries,
// hives, inspections and actions, as TypeScript types instead of zod
// schemas. Only what this UI reads or sends; the Go server is the source
// of truth (modules/imkerei/internal/api).
import type { Action, ActionInput } from './actions';
import type { Box } from './boxes';

export * from './actions';
export * from './boxes';

export const RIGHT_READ = 'imkerei.staende.lesen';
export const RIGHT_WRITE = 'imkerei.staende.schreiben';

export interface Me {
  name: string;
  rights: string[];
  /** Public address of the core, where the top bar comes from. */
  coreUrl: string;
}

export type ApiaryRole = 'OWNER' | 'EDITOR' | 'VIEWER';
export const INSPECTION_TYPES = ['subjective', 'data_driven'] as const;
export type InspectionType = (typeof INSPECTION_TYPES)[number];

export interface Apiary {
  id: string;
  name: string;
  location: string | null;
  latitude: number | null;
  longitude: number | null;
  settings: { inspectionType: InspectionType };
  hiveCount: number;
  role: ApiaryRole;
  isShared: boolean;
}

export interface ApiaryList {
  apiaries: Apiary[];
  pendingMemberships: number;
}

export interface ApiaryInput {
  name: string;
  location: string | null;
  latitude: number | null;
  longitude: number | null;
  settings: { inspectionType: InspectionType };
}

export const HIVE_STATUSES = ['ACTIVE', 'INACTIVE', 'DEAD', 'SOLD', 'UNKNOWN', 'ARCHIVED'] as const;
export type HiveStatus = (typeof HIVE_STATUSES)[number];


export interface Score {
  overallScore: number | null;
  populationScore: number | null;
  storesScore: number | null;
  queenScore: number | null;
  warnings: string[];
  confidence: number;
}

/** A mother or an offspring as the server shows it to the reader (hiveProvenanceRefSchema). */
export interface HiveRef {
  id: string;
  name: string;
  status: HiveStatus;
}

export interface Hive {
  id: string;
  name: string;
  apiaryId: string;
  status: HiveStatus;
  notes?: string;
  installationDate?: string;
  inspectionType: InspectionType;
  boxes?: Box[];
  hiveScore: Score;
  lastInspectionDate?: string;
  lastInspectionWarnings: string[];
  /** Only in the answer for one hive; null without a mother the reader may see. */
  parentHive?: HiveRef | null;
  offspring?: HiveRef[];
  /** A PATCH with settings replaces all of them (hiveSettingsInput.settings). */
  settings?: HiveSettings;
}

/** When and how much is fed in autumn; this UI only sends it back as it came. */
export interface AutumnFeeding {
  startMonth: number;
  endMonth: number;
  amountKg: number;
}

/** How often a hive is inspected. */
export interface InspectionSettings {
  frequencyDays: number;
  calendarEnabled: boolean;
}

export interface HiveSettings {
  autumnFeeding?: AutumnFeeding;
  inspection?: InspectionSettings;
}

/** The server's default without settings (defaultHiveSettings). */
export const DEFAULT_FREQUENCY_DAYS = 7;
export const MAX_FREQUENCY_DAYS = 365;

/** Body of POST /api/hives and PATCH /api/hives/{id}: never settings or boxes. */
export interface HiveInput {
  name: string;
  apiaryId: string;
  status: HiveStatus;
  installationDate: string | null;
  notes: string;
}

export const INSPECTION_STATUSES = ['SCHEDULED', 'OVERDUE', 'COMPLETED', 'CANCELLED'] as const;
export type InspectionStatus = (typeof INSPECTION_STATUSES)[number];

export const BROOD_PATTERNS = ['solid', 'spotty', 'scattered', 'patchy', 'excellent', 'poor'] as const;
export type BroodPattern = (typeof BROOD_PATTERNS)[number];

export const ADDITIONAL_OBSERVATIONS = [
  'calm',
  'defensive',
  'aggressive',
  'nervous',
  'varroa_present',
  'small_hive_beetle',
  'wax_moths',
  'ants_present',
  'healthy',
  'active',
  'sluggish',
  'thriving',
] as const;
export type AdditionalObservation = (typeof ADDITIONAL_OBSERVATIONS)[number];

export const REMINDER_OBSERVATIONS = [
  'honey_bound',
  'overcrowded',
  'needs_super',
  'queen_issues',
  'requires_treatment',
  'low_stores',
  'prepare_for_winter',
] as const;
export type ReminderObservation = (typeof REMINDER_OBSERVATIONS)[number];

/** Ratings from 0 to 10 (subjective mode; strength there too). */
export const RATINGS = ['strength', 'cappedBrood', 'uncappedBrood', 'honeyStores', 'pollenStores'] as const;
/** Frame counts of the brood nest (data-driven mode). */
export const FRAME_COUNTS = [
  'eggsFrames',
  'uncappedBroodFrames',
  'cappedBroodFrames',
  'droneBroodFrames',
  'pollenFrames',
  'nectarFrames',
  'honeyFrames',
  'emptyFrames',
] as const;
export const FLAGS = ['queenSeen', 'swarmCells', 'supersedureCells'] as const;

type Rating = (typeof RATINGS)[number];
type FrameCount = (typeof FRAME_COUNTS)[number];
type Flag = (typeof FLAGS)[number];

export type Observations = { [K in Rating | FrameCount | 'queenCells' | 'totalFrames']: number | null } & {
  [K in Flag]: boolean | null;
} & {
  broodPattern: BroodPattern | null;
  additionalObservations?: AdditionalObservation[];
  reminderObservations?: ReminderObservation[];
};

export interface Inspection {
  id: string;
  hiveId: string;
  date: string;
  isAllDay: boolean;
  notes: string | null;
  observations: Observations;
  status: InspectionStatus;
  score?: Score;
  actions: Action[];
  createdByUserName: string | null;
}

/**
 * Body of POST /api/inspections and PATCH. The PATCH carries actions only
 * when that section changed; then the list replaces all of them.
 */
export interface InspectionInput {
  hiveId: string;
  date: string;
  isAllDay: boolean;
  status: InspectionStatus;
  notes: string;
  observations: Observations;
  actions?: ActionInput[];
}
