// Types of the REST API, copied in part from Stockkarte (fork of Hive-Pal,
// MIT, see modules/imkerei/NOTICE): packages/shared-schemas/src/apiaries,
// hives, inspections and actions, as TypeScript types instead of zod
// schemas. Only what this UI reads or sends; the Go server is the source
// of truth (modules/imkerei/internal/api).
import type { Action, ActionInput } from './actions';
import type { Box } from './boxes';
import type { ActiveQueen } from './queens';

export * from './actions';
export * from './boxes';
export * from './harvests';
export * from './honey';
export * from './inventory';
export * from './moves';
export * from './queens';
export * from './records';
export * from './sales';
export * from './tasks';
export * from './treatments';

export const RIGHT_READ = 'imkerei.staende.lesen';
export const RIGHT_WRITE = 'imkerei.staende.schreiben';
/** Medicine record (print, CSV) and the keeper data of its head. */
export const RIGHT_PRINT = 'imkerei.nachweise.drucken';
/** The guest right: works only at apiaries shared with the account; the role there decides. */
export const RIGHT_HELP = 'imkerei.helfen';

/** The tile server from GET /api/me (IMKEREI_MAP_TILES). */
export interface MapConfig {
  /** URL with {z}, {x} and {y}. */
  tiles: string;
  /** Plain text of a tile host of one's own; null: the credit of OpenStreetMap. */
  attribution: string | null;
}

/** The address search online (IMKEREI_GEOCODER), asked by the browser on a click. */
export interface GeocoderConfig {
  /** Base URL without a trailing "/"; the search goes to <url>/search. */
  url: string;
}

/** A hit of the place search (GET /api/places), from the place index of the module. */
export interface Place {
  name: string;
  /** ISO code of the country, e.g. DE. */
  country: string;
  /** State or canton; may be empty. */
  region: string;
  /** Kreis or Bezirk; may be empty. */
  district: string;
  lat: number;
  lng: number;
  /** The zoom of the map on the place: 11 for a city, 13 for a smaller place. */
  zoom: number;
}

export interface PlaceList {
  places: Place[];
  /** The credit of the data, e.g. "GeoNames (CC BY 4.0)". */
  attribution: string;
}

export interface Me {
  name: string;
  rights: string[];
  /** Public address of the core, where the top bar comes from; empty from the offline store. */
  coreUrl: string;
  /** What the offline queue is bound to (a hash of the account, never its subject). */
  account?: string;
  /** The tile server of the map; null when it is off, missing from the offline store (no map without network). */
  map?: MapConfig | null;
  /** The address search online; null when it is off, missing from the offline store. */
  geocoder?: GeocoderConfig | null;
  /** Set when this comes from the offline store: when it was stored (ISO). */
  offlineAt?: string;
  /**
   * Only in the client, never from the server: entries of another account
   * wait on this device (lib/offline.ts bindAccount); the app shows only
   * their number until the person decides.
   */
  foreignEntries?: number;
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
  /**
   * The display name of the keeper, for helpers (isShared) only; null for
   * the keeper and while the directory does not know it. Never stored on
   * the device: missing in the offline snapshot.
   */
  ownerName?: string | null;
  /** Set when only name and role come from the offline snapshot; the rest is empty then. */
  offline?: { at: string; round: boolean; hives: boolean };
}

/** An apiary as the offline snapshot keeps it: no place, no coordinates. */
export interface OfflineApiary {
  id: string;
  name: string;
  role: ApiaryRole;
  /** Whether the round of the apiary is in the snapshot too. */
  round: boolean;
  /** Whether its active hives are in the snapshot too (a batch inspection without network). */
  hives?: boolean;
}

export interface ApiaryList {
  apiaries: Apiary[];
  pendingMemberships: number;
  /** Set when the list comes from the offline snapshot (apiaries is empty then). */
  offline?: { at: string; apiaries: OfflineApiary[] };
}

/** A share of an apiary (GET …/members): active at once, chosen from the directory. */
export interface ApiaryMember {
  id: string;
  /** The pseudonymous subject of the helper, no UUID. */
  userId: string;
  /** From the member directory; null while it does not know the person. */
  userName: string | null;
  role: Exclude<ApiaryRole, 'OWNER'>;
  status: string;
  joinedAt: string;
}

/** A person of the member directory (GET /api/directory), without the caller. */
export interface DirectoryEntry {
  userId: string;
  name: string;
}

/** One of the caller's own helpers from "Meine Helfer" of the core: a member or a guest. */
export interface HelperEntry extends DirectoryEntry {
  guest: boolean;
}

/** GET /api/directory: the caller's helpers first, then the other members; nobody twice. */
export interface Directory {
  helpers: HelperEntry[];
  members: DirectoryEntry[];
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
  /** Place at the apiary, 0–1000 each; the server leaves them out when null. */
  positionRow?: number;
  positionCol?: number;
  /** The current queen (ACTIVE or VIRGIN); missing in the offline snapshot. */
  activeQueen?: ActiveQueen | null;
  /** Only in the answer for one hive; null without a mother the reader may see. */
  parentHive?: HiveRef | null;
  offspring?: HiveRef[];
  /** A PATCH with settings replaces all of them (hiveSettingsInput.settings). */
  settings?: HiveSettings;
  /**
   * Only in the client, never from the server: set when this is the minimal
   * hive of the offline snapshot (lib/offline.ts), when it was stored (ISO).
   */
  offlineAt?: string;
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
  /** Always both: null removes the place. */
  positionRow: number | null;
  positionCol: number | null;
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
  temperature?: number | null;
  weatherConditions?: string | null;
  /** When it was changed last; a PATCH sends it back as ifUpdatedAt. */
  updatedAt?: string;
  /** Set when it comes from the device (lib/insp-local.ts): when the snapshot was stored. */
  offlineAt?: string;
  /** Set by the app, never by the module: an inspection.delete of it waits in the offline queue. */
  deleting?: boolean;
  /** Set by the app, never by the module: the module refused a waiting entry of it (/queue). */
  conflict?: boolean;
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
  /** The round sends only what it observed; the server takes the rest as not observed. */
  observations: Partial<Observations>;
  actions?: ActionInput[];
}

/** The tags of a quick check: the badges and reminders of an inspection. */
export const QUICK_CHECK_TAGS = [...ADDITIONAL_OBSERVATIONS, ...REMINDER_OBSERVATIONS] as const;
export type QuickCheckTag = (typeof QUICK_CHECK_TAGS)[number];
export const MAX_QUICK_CHECK_NOTE = 2000;

export interface QuickCheck {
  id: string;
  hiveId: string | null;
  apiaryId: string;
  date: string;
  note: string | null;
  tags: QuickCheckTag[];
  createdByUserName: string | null;
}

/** Body of POST /api/quick-checks (without the id, which the command adds). */
export interface QuickCheckInput {
  hiveId: string;
  apiaryId: string;
  date: string;
  tags: QuickCheckTag[];
  note?: string;
}

/** What the last completed inspection before today saw (roundObservations). */
export interface RoundLast {
  date: string;
  queenSeen: boolean | null;
  eggs: boolean | null;
  queenCells: boolean | null;
  temperament: 'calm' | 'defensive' | null;
  broodFrames: number | null;
  storesFrames: number | null;
}

/** A hive of GET /api/today/round/{apiaryId}. */
export interface RoundHive {
  id: string;
  name: string;
  /** warn: an open inspection lies before now. */
  status: 'ok' | 'warn' | 'alert';
  alerts: string[];
  last: RoundLast | null;
  lastFeeding: string | null;
  lastTreatment: string | null;
  /** The latest open inspection up to the end of the day in the club time zone. */
  openInspectionId: string | null;
  /** The latest completed inspection of the day in the club time zone. */
  doneInspectionId: string | null;
  /** The queen to look for; missing in rounds stored before W4. */
  activeQueen?: ActiveQueen | null;
}

export interface Round {
  apiary: { id: string; name: string };
  hives: RoundHive[];
  /** Set when the round comes from the offline snapshot: when it was stored (ISO). */
  offlineAt?: string;
}

/** Status of a batch inspection (BatchInspectionStatus of Stockkarte). */
export type BatchStatus = 'DRAFT' | 'IN_PROGRESS' | 'COMPLETED' | 'CANCELLED';

/** An entry of the queue of a batch inspection. */
export interface BatchHive {
  id: string;
  hiveId: string;
  order: number;
  status: 'PENDING' | 'COMPLETED' | 'CANCELLED';
  inspectionId: string | null;
  completedAt: string | null;
  skippedCount: number;
  /** null once the hive stands at another apiary. */
  hive: { id: string; name: string; status: HiveStatus; apiaryId: string } | null;
}

export interface BatchProgress {
  total: number;
  completed: number;
  pending: number;
  cancelled: number;
  elapsedMinutes: number | null;
  averageMinutesPerHive: number | null;
  estimatedRemainingMinutes: number | null;
}

/** A batch inspection (Sammel-Durchsicht) of an apiary. */
export interface Batch {
  id: string;
  name: string;
  apiaryId: string;
  status: BatchStatus;
  startedAt: string | null;
  completedAt: string | null;
  createdAt: string;
  updatedAt: string;
  hives: BatchHive[];
  progress: BatchProgress;
}

/** GET …/current and the answer of skip: the hive to inspect now. */
export interface BatchCurrent {
  batchInspectionHive: BatchHive;
  /** From 1, among all entries. */
  position: number;
  hasNext: boolean;
  hasPrevious: boolean;
}

/** The answer of POST …/inspect. */
export interface BatchInspected {
  inspection: { id: string; hiveId: string; status: InspectionStatus; date: string };
  next: BatchCurrent | null;
}

export const MAX_BATCH_NAME = 200;
