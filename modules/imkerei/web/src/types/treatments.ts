// Treatment products, after Stockkarte (fork of Hive-Pal, MIT, see
// modules/imkerei/NOTICE): packages/shared-schemas/src/treatments
// (treatment-product.schema.ts) and the treatment details of
// actions/treatment.ts, without ingredients. The Go server checks them
// (modules/imkerei/internal/api/treatments.go).

export const TREATMENT_UNITS = ['ml', 'l', 'g', 'pcs'] as const;
export type TreatmentUnit = (typeof TREATMENT_UNITS)[number];

export const PHYSICAL_FORMS = ['LIQUID', 'POWDER', 'GEL', 'STRIP', 'GASEOUS'] as const;
export type PhysicalForm = (typeof PHYSICAL_FORMS)[number];

export const APPLICATION_METHODS = ['TRICKLE', 'SPRAY', 'SUBLIMATE', 'EVAPORATE', 'INSERT', 'OTHER'] as const;
export type ApplicationMethod = (typeof APPLICATION_METHODS)[number];

/** Limits of the server for products and treatments. */
export const MIN_PRODUCT_NAME = 2;
export const MAX_PRODUCT_NAME = 120;
export const MAX_PRODUCT_DENSITY = 10;
export const MAX_WITHDRAWAL_DAYS = 365;
export const MAX_TREATMENT_PRODUCT = 200;
export const MAX_TREATMENT_AMOUNT = 1_000_000;
export const MAX_LOT_NUMBER = 100;
export const MAX_DURATION = 100;

/**
 * A product as GET /api/treatment-products answers (treatmentProductSchema).
 * userId is set only for the reader's own products; those of the keeper of
 * someone else's apiary have null, like the built-in ones.
 */
export interface TreatmentProduct {
  id: string;
  userId: string | null;
  name: string;
  physicalForm: PhysicalForm;
  applicationMethod: ApplicationMethod | null;
  defaultUnit: string | null;
  density: number | null;
  withdrawalPeriodDays: number | null;
  isBuiltIn: boolean;
  ingredients: unknown[];
  createdAt: string;
  updatedAt: string;
}

/** Body of POST and PUT /api/treatment-products: every field, never ingredients. */
export interface TreatmentProductInput {
  name: string;
  physicalForm: PhysicalForm;
  applicationMethod: ApplicationMethod | null;
  defaultUnit: string | null;
  density: number | null;
  withdrawalPeriodDays: number | null;
}

/** The unit a product suggests, when the dialog has it (the server shows litres as L). */
export function treatmentUnitOf(unit: string | null | undefined): TreatmentUnit | undefined {
  const u = unit === 'L' ? 'l' : unit;
  return (TREATMENT_UNITS as readonly string[]).includes(u ?? '') ? (u as TreatmentUnit) : undefined;
}

/**
 * The products a treatment at an apiary may name: the built-in ones and
 * those of its keeper. At one's own apiary the keeper's are the own ones
 * (userId set); at someone else's they have userId null, and the reader's
 * own would be refused by the server.
 */
export function keeperProducts(list: TreatmentProduct[], foreign: boolean) {
  return {
    builtin: list.filter((p) => p.isBuiltIn),
    keeper: list.filter((p) => !p.isBuiltIn && (foreign ? p.userId === null : p.userId !== null)),
  };
}
