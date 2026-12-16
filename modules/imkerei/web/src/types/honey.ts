// Honey lots, jar types, fillings and the trace, after Stockkarte (fork
// of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// packages/shared-schemas/src/honey, as TypeScript types, with what the
// module adds (withdrawal conflicts and their confirmation, the jars left
// in the trace). The Go server is the source of truth
// (modules/imkerei/internal/api/honey.go, README "Honig").
import type { WaterRating, WithdrawalConflict } from './harvests';

export interface LotHarvest {
  id: string;
  date: string;
  apiaryId: string;
  apiaryName: string;
  totalWeight: number | null;
  totalWeightUnit: string;
}

/** The confirmation of the withdrawal conflicts; confirmedBySelf instead of a person. */
export interface WithdrawalAck {
  confirmedAt: string;
  note: string;
  confirmedBySelf: boolean;
}

export interface HoneyFilling {
  id: string;
  lotId: string;
  jarTypeId: string;
  jarTypeName: string;
  fillWeightG: number;
  productItemId: string;
  date: string;
  jarCount: number;
  honeyKg: number;
  bestBefore: string;
  note: string | null;
  createdAt: string;
}

export interface HoneyLot {
  id: string;
  lotNumber: string;
  honeyType: string;
  harvestDate: string;
  quantityKg: number;
  filledKg: number;
  remainingKg: number;
  container: string | null;
  waterContent: number | null;
  waterContentRating: WaterRating | null;
  notes: string | null;
  closed: boolean;
  harvests: LotHarvest[];
  hives: { id: string; name: string }[];
  withdrawalConflicts: WithdrawalConflict[];
  withdrawalAck: WithdrawalAck | null;
  /** Jars are filled only after a confirmation. */
  needsWithdrawalAck: boolean;
  fillings: HoneyFilling[];
  createdAt: string;
  updatedAt: string;
}

/** POST /api/honey/lots. */
export interface HoneyLotCreate {
  lotNumber: string;
  honeyType: string;
  harvestDate: string;
  quantityKg: number;
  container?: string;
  waterContent?: number;
  notes?: string;
  harvestIds: string[];
}

/** PATCH /api/honey/lots/{id}: only what is sent changes; null empties. */
export interface HoneyLotChange {
  lotNumber?: string;
  honeyType?: string;
  harvestDate?: string;
  quantityKg?: number;
  container?: string | null;
  waterContent?: number | null;
  notes?: string | null;
  harvestIds?: string[];
  closed?: boolean;
}

/** GET /api/honey/lot-number. */
export interface LotNumberSuggestion {
  lotNumber: string;
  bestBefore: string;
}

export interface FillingLine {
  jarTypeId: string;
  jarCount: number;
}

/** POST /api/honey/lots/{id}/fillings. */
export interface FillingInput {
  date: string;
  bestBefore: string;
  note?: string;
  lines: FillingLine[];
}

/** A part a filling took more of than was in stock. */
export interface StockWarning {
  itemId: string;
  itemName: string;
  unit: string;
  needed: number;
  available: number;
}

export interface FillingResult extends HoneyLot {
  stockWarnings: StockWarning[];
}

export interface JarTypePart {
  itemId: string;
  itemName: string;
  unit: string;
  quantity: number;
  /** An archived item a filling skips. */
  itemArchived: boolean;
}

/** The kinds of container (Gebinde), in the order of the form. */
export const CONTAINER_KINDS = ['jar', 'bucket', 'hobbock', 'bottle', 'other'] as const;
export type ContainerKind = (typeof CONTAINER_KINDS)[number];

/**
 * A container (Gebinde) honey is filled into: jar type = container. The
 * name JarType stays as in Stockkarte, the routes and the JSON.
 */
export interface JarType {
  id: string;
  kind: ContainerKind;
  name: string;
  fillWeightG: number;
  archived: boolean;
  components: JarTypePart[];
  /** Honey was filled into it: the fill weight is fixed (the kind is not), it cannot be deleted. */
  inUse: boolean;
  createdAt: string;
  updatedAt: string;
}

/** POST and PATCH /api/honey/jar-types; archived only for PATCH. */
export interface JarTypeInput {
  /** Without it, POST takes jar. */
  kind?: ContainerKind;
  name?: string;
  fillWeightG?: number;
  components?: { itemId: string; quantity: number }[];
  archived?: boolean;
}

export interface TraceTreatment {
  actionId: string;
  date: string;
  product: string;
  withdrawalPeriodDays: number | null;
  withdrawalUntil: string | null;
  conflict: boolean;
}

export interface TraceHive {
  hiveId: string | null;
  hiveName: string;
  deleted: boolean;
  framesTaken: number;
  honeyAmount: number | null;
  honeyAmountUnit: string;
  treatments: TraceTreatment[];
}

export interface TraceHarvest extends LotHarvest {
  hives: TraceHive[];
}

/** GET /api/honey/lots/{id}/trace. */
export interface LotTrace {
  lot: HoneyLot;
  windowDays: number;
  harvests: TraceHarvest[];
  fillings: (HoneyFilling & { stockLeft: number })[];
}

/** Limits of the server (internal/api/honey.go, store/honey.go). */
export const MAX_HONEY_LOT_NUMBER = 40;
export const MAX_LOT_QUANTITY_KG = 100_000;
export const MAX_CONTAINER = 60;
export const MAX_LOT_NOTES = 2000;
export const MAX_ACK_NOTE = 500;
export const MAX_JAR_TYPE_NAME = 60;
export const MIN_FILL_WEIGHT_G = 10;
export const MAX_FILL_WEIGHT_G = 40000;
export const MAX_PART_QUANTITY = 1000;
export const MAX_JAR_COUNT = 10_000;
export const MAX_FILLING_NOTE = 1000;
export const MAX_FILLING_LINES = 10;
export const MAX_JAR_TYPE_PARTS = 10;
export const MAX_LOT_HARVESTS = 50;
export const MAX_LABELS = 1000;
export const MAX_LABEL_ORIGIN = 60;
export const MAX_LABEL_EXTRA = 80;
/** The default best-before date is this many years after the filling. */
export const BEST_BEFORE_YEARS = 2;

/** Letters or digits first, then also - / . _ and spaces (lotNumberPattern of the module). */
export const LOT_NUMBER_PATTERN = /^[\p{L}\p{N}][\p{L}\p{N}\-/._ ]*$/u;

/** The label sheets of the server (internal/ui/honeylabels.go), the first is the default. */
export const LABEL_FORMATS = [
  { id: '70x37', perSheet: 24 },
  { id: '70x42', perSheet: 21 },
  { id: '63x38', perSheet: 21 },
  { id: '105x74', perSheet: 8 },
] as const;
export type LabelFormat = (typeof LABEL_FORMATS)[number]['id'];

/** The items a jar type may take as parts. */
export const PART_CATEGORIES = ['PACKAGING', 'SUPPLIES', 'OTHER'] as const;
