// Harvests after Stockkarte (fork of Hive-Pal, MIT, see
// modules/imkerei/NOTICE): packages/shared-schemas/src/harvests, as
// TypeScript types, with what the module adds (honey type, water content
// with its rating, withdrawal conflicts). The Go server is the source of
// truth (modules/imkerei/internal/api/harvests.go, README "Ernten").

export const HARVEST_STATUSES = ['DRAFT', 'IN_PROGRESS', 'COMPLETED'] as const;
export type HarvestStatus = (typeof HARVEST_STATUSES)[number];

export const WEIGHT_UNITS = ['kg', 'g'] as const;
export type WeightUnit = (typeof WEIGHT_UNITS)[number];

export const WATER_RATINGS = ['ok', 'aboveQualityMark', 'aboveLimit'] as const;
export type WaterRating = (typeof WATER_RATINGS)[number];

/** A hive of a harvest; hiveId is null once the hive was deleted for good, hiveName stays. */
export interface HarvestHive {
  id: string;
  hiveId: string | null;
  hiveName: string;
  framesTaken: number;
  honeyAmount?: number;
  honeyAmountUnit: string;
  honeyPercentage?: number;
}

/** A treatment whose withdrawal period covers the day of the harvest; until is the start of the first free day. */
export interface WithdrawalConflict {
  hiveId: string;
  hiveName: string;
  product: string;
  treatmentDate: string;
  until: string;
  harvestDate: string;
}

interface HarvestBase {
  id: string;
  apiaryId: string;
  date: string;
  status: HarvestStatus;
  totalWeight?: number;
  totalWeightUnit: string;
  honeyType: string | null;
  waterContent: number | null;
  /** Computed by the server, honey type "heide" included; null without water content. */
  waterContentRating: WaterRating | null;
  /** ID and number of the lot only for the keeper (role OWNER); null for helpers. */
  honeyLotId: string | null;
  honeyLotNumber: string | null;
  /** Whether the harvest went into a lot, for everyone who reads it. */
  inLot: boolean;
  withdrawalConflicts: WithdrawalConflict[];
  createdAt: string;
}

/** GET /api/harvests/{id} and the answer of every write. */
export interface Harvest extends HarvestBase {
  notes?: string;
  harvestHives: HarvestHive[];
  updatedAt: string;
}

/** An entry of GET /api/harvests: counts instead of the hives, no notes. */
export interface HarvestListItem extends HarvestBase {
  hiveCount: number;
  totalFrames: number;
}

export interface HarvestHiveInput {
  hiveId: string;
  framesTaken: number;
}

/** POST /api/harvests. */
export interface HarvestCreate {
  apiaryId: string;
  date: string;
  harvestHives: HarvestHiveInput[];
  honeyType?: string;
  notes?: string;
}

/** PUT /api/harvests/{id}: only what is sent changes; null empties. */
export interface HarvestUpdate {
  harvestHives?: HarvestHiveInput[];
  honeyType?: string | null;
  notes?: string | null;
  waterContent?: number | null;
}

/** PUT /api/harvests/{id}/weight. */
export interface HarvestWeight {
  totalWeight: number;
  totalWeightUnit: WeightUnit;
}

/** Filters of GET /api/harvests; startDate and endDate are ISO 8601, both inclusive. */
export interface HarvestFilter {
  apiaryId?: string;
  startDate?: string;
  endDate?: string;
}

/** Limits of the server (internal/api/harvests.go). */
export const MAX_HARVEST_FRAMES = 100;
export const MAX_HARVEST_WEIGHT = 100_000;
export const MAX_HONEY_TYPE = 60;
export const MAX_HARVEST_NOTES = 2000;
export const MIN_WATER_CONTENT = 10;
export const MAX_WATER_CONTENT = 30;
