// Varroa counts and thresholds (W1), as modules/imkerei/internal/api/varroa.go
// answers them. Days are civil days yyyy-mm-dd.

export const VARROA_METHODS = ['NATURAL_FALL', 'SUGAR_ROLL', 'ALCOHOL_WASH'] as const;
export type VarroaMethod = (typeof VARROA_METHODS)[number];

/** The bounds of the module (store/varroa.go). */
export const MAX_VARROA_MITES = 100000;
export const MIN_VARROA_DAYS = 1;
export const MAX_VARROA_DAYS = 30;
export const MIN_VARROA_GRAMS = 1;
export const MAX_VARROA_GRAMS = 500;
export const MAX_VARROA_NOTE = 1000;
export const MAX_VARROA_THRESHOLD = 1000;

export interface VarroaCount {
  id: string;
  hiveId: string;
  apiaryId: string;
  method: VarroaMethod;
  date: string;
  /** Natural fall only: the day the board went in. */
  boardInsertedAt: string | null;
  days: number | null;
  mites: number;
  /** Samples only. */
  beeGrams: number | null;
  /** Mites per day, or per 10 g of bees for a sample. */
  value: number | null;
  note: string | null;
  createdAt: string;
  updatedAt: string;
  createdByUserName: string | null;
  canDelete: boolean;
}

/** What POST /api/varroa-counts takes. */
export interface VarroaCountInput {
  id: string;
  hiveId: string;
  method: VarroaMethod;
  date: string;
  boardInsertedAt?: string;
  mites: number;
  beeGrams?: number;
  note?: string;
}

export interface VarroaStatus {
  hiveId: string;
  apiaryId: string;
  countId: string;
  date: string;
  method: VarroaMethod;
  value: number;
  threshold: number | null;
  treatmentNeeded: boolean;
}

export interface VarroaMonth {
  month: number;
  fallPerDay: number | null;
  per10g: number | null;
  defaultFallPerDay: number | null;
  defaultPer10g: number | null;
  custom: boolean;
}

export interface VarroaThresholds {
  months: VarroaMonth[];
  /** When the keeper saved them; null shows "Vorgabe – bitte prüfen" (always null at an apiary of others). */
  confirmedAt: string | null;
}
