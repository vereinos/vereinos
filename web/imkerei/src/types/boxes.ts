// Box types and hive systems, copied from Stockkarte (fork of Hive-Pal,
// MIT, see modules/imkerei/NOTICE): packages/shared-schemas/src/hives/box.schema.ts,
// with const arrays instead of TypeScript enums and without the zod
// schemas (the form has its own, after the Go server in
// modules/imkerei/internal/api/boxes.go).

export const BOX_TYPES = ['BROOD', 'HONEY', 'FEEDER'] as const;
export type BoxType = (typeof BOX_TYPES)[number];

export const BOX_VARIANTS = [
  'LANGSTROTH_DEEP',
  'LANGSTROTH_MEDIUM',
  'LANGSTROTH_SHALLOW',
  'B_DEEP',
  'B_SHALLOW',
  'DADANT',
  'NATIONAL_DEEP',
  'NATIONAL_SHALLOW',
  'WARRE',
  'TOP_BAR',
  'DEUTSCH_NORMAL',
  'DEUTSCH_NORMAL_1_5',
  'DEUTSCH_NORMAL_FLAT',
  'DEUTSCH_NORMAL_HALF',
  'ZANDER',
  'ZANDER_1_5',
  'ZANDER_FLAT',
  'ZANDER_HALF',
  'CUSTOM',
] as const;
export type BoxVariant = (typeof BOX_VARIANTS)[number];

// Hive system variant groups - defines which variants are compatible
export const HIVE_SYSTEM_VARIANTS = {
  LANGSTROTH: ['LANGSTROTH_DEEP', 'LANGSTROTH_MEDIUM', 'LANGSTROTH_SHALLOW'],
  NATIONAL: ['NATIONAL_DEEP', 'NATIONAL_SHALLOW'],
  B_HIVE: ['B_DEEP', 'B_SHALLOW'],
  DADANT: ['DADANT'],
  WARRE: ['WARRE'],
  TOP_BAR: ['TOP_BAR'],
  // German systems: full, anderthalb (1.5), flat and half boxes share the
  // frame width, so they combine in one hive.
  DEUTSCH_NORMAL: ['DEUTSCH_NORMAL', 'DEUTSCH_NORMAL_1_5', 'DEUTSCH_NORMAL_FLAT', 'DEUTSCH_NORMAL_HALF'],
  ZANDER: ['ZANDER', 'ZANDER_1_5', 'ZANDER_FLAT', 'ZANDER_HALF'],
  CUSTOM: ['CUSTOM'],
} as const satisfies Record<string, readonly BoxVariant[]>;

export type HiveSystem = keyof typeof HIVE_SYSTEM_VARIANTS;

/** Get the hive system for a given box variant */
export function getHiveSystem(variant: BoxVariant): HiveSystem {
  for (const [system, variants] of Object.entries(HIVE_SYSTEM_VARIANTS)) {
    if ((variants as readonly BoxVariant[]).includes(variant)) return system as HiveSystem;
  }
  return 'CUSTOM';
}

/** Get all compatible variants for a main box variant */
export function getCompatibleVariants(mainBoxVariant: BoxVariant): BoxVariant[] {
  return [...HIVE_SYSTEM_VARIANTS[getHiveSystem(mainBoxVariant)]];
}

/**
 * Check if a variant is compatible with the main box variant.
 * CUSTOM is always compatible with any variant.
 */
export function isVariantCompatible(mainBoxVariant: BoxVariant, boxVariant: BoxVariant): boolean {
  if (mainBoxVariant === 'CUSTOM' || boxVariant === 'CUSTOM') return true;
  return (HIVE_SYSTEM_VARIANTS[getHiveSystem(mainBoxVariant)] as readonly BoxVariant[]).includes(boxVariant);
}

/** A frame size of GET /api/frame-sizes (frameSizeSchema). */
export interface FrameSize {
  id: string;
  name: string;
  width: number;
  height: number;
  depth: number;
  isBuiltIn: boolean;
  status: string;
}

/** Reverse map: variant to primary built-in frame size name */
export const VARIANT_FRAME_SIZE_MAP: Record<BoxVariant, string> = {
  LANGSTROTH_DEEP: 'Langstroth Deep',
  LANGSTROTH_MEDIUM: 'Langstroth Medium',
  LANGSTROTH_SHALLOW: 'Langstroth Shallow',
  B_DEEP: 'B Deep',
  B_SHALLOW: 'B Shallow',
  DADANT: 'Dadant',
  NATIONAL_DEEP: 'National Deep',
  NATIONAL_SHALLOW: 'National Shallow',
  WARRE: 'Warré',
  TOP_BAR: 'Top Bar',
  DEUTSCH_NORMAL: 'Deutsch Normalmaß',
  DEUTSCH_NORMAL_1_5: 'Deutsch Normalmaß 1,5',
  DEUTSCH_NORMAL_FLAT: 'Deutsch Normalmaß flach',
  DEUTSCH_NORMAL_HALF: 'Deutsch Normalmaß halb',
  ZANDER: 'Zander',
  ZANDER_1_5: 'Zander 1,5',
  ZANDER_FLAT: 'Zander flach',
  ZANDER_HALF: 'Zander halb',
  CUSTOM: '',
};

/** Find the built-in frame size matching a variant */
export function findFrameSizeForVariant(frameSizes: FrameSize[], variant: BoxVariant): FrameSize | undefined {
  const name = VARIANT_FRAME_SIZE_MAP[variant];
  if (!name) return undefined;
  return frameSizes.find((fs) => fs.name === name && fs.isBuiltIn);
}

/** A box as GET /api/hives/{id} has it (README "Zargen"). */
export interface Box {
  id: string;
  position: number;
  frameCount: number;
  maxFrameCount: number;
  hasExcluder: boolean;
  color?: string;
  addedAt: string;
  type: BoxType;
  variant?: BoxVariant;
  frameSizeId?: string;
  frameSize?: FrameSize;
  winterized: boolean;
}

/** A box in the body of PUT /api/hives/{id}/boxes; without id a new one. */
export interface BoxInput {
  id?: string;
  position: number;
  frameCount: number;
  maxFrameCount: number;
  hasExcluder: boolean;
  type: BoxType;
  variant?: BoxVariant;
  frameSizeId?: string;
  color?: string;
  winterized: boolean;
}

/** Limits of the server (internal/api/boxes.go). */
export const MAX_BOXES = 20;
export const MAX_BOX_NUMBER = 1000;
