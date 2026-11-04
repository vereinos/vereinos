// Stock of veterinary medicines, after Stockkarte (fork of Hive-Pal, MIT,
// see modules/imkerei/NOTICE): packages/shared-schemas/src/inventory
// (inventory.schema.ts) and veterinary-medicines.ts, only what the module
// keeps so far (README "Lager", internal/api/inventory.go, store/catalog.go).

export const STOCK_UNITS = ['g', 'ml', 'pcs'] as const;
export type StockUnit = (typeof STOCK_UNITS)[number];

/** The units a quantity may be typed in: kg and l go to g and ml. */
export type DisplayUnit = 'kg' | 'g' | 'l' | 'ml' | 'pcs';
export const DISPLAY_UNITS: Record<StockUnit, readonly DisplayUnit[]> = {
  g: ['kg', 'g'],
  ml: ['l', 'ml'],
  pcs: ['pcs'],
};

/** Limits of the server for stock items and movements. */
export const MIN_STOCK_NAME = 1;
export const MAX_STOCK_NAME = 100;
export const MAX_STOCK_NOTES = 1000;
export const MAX_SUPPLIER = 200;
export const MAX_STOCK_LOT = 100;
export const MAX_STOCK_QUANTITY = 1_000_000_000;

/** Only veterinary medicines so far; the server refuses other categories. */
export const STOCK_CATEGORY = 'TREATMENT';

/** A stock item as GET /api/inventory/items answers (stockItemResponseSchema). */
export interface StockItem {
  id: string;
  name: string;
  category: string;
  unit: StockUnit;
  feedTypeId: string | null;
  treatmentProductId: string | null;
  catalogId: string | null;
  withdrawalPeriodDays: number | null;
  minQuantity: number | null;
  notes: string | null;
  archived: boolean;
  honeyType: string | null;
  jarTypeId: string | null;
  salePriceGross: number | null;
  vatRate: number | null;
  /** The sum of all movements, as stored. */
  quantity: number;
  lastMovementAt: string | null;
  createdAt: string;
}

/** Body of POST /api/inventory/items: catalogId or treatmentProductId. */
export interface StockItemInput {
  name: string;
  category: typeof STOCK_CATEGORY;
  unit: StockUnit;
  catalogId?: string;
  treatmentProductId?: string;
  /** Only with catalogId: it goes to the product the module makes. */
  withdrawalPeriodDays?: number;
  minQuantity?: number;
  notes?: string;
}

/** Body of PATCH /api/inventory/items/{id}: only what is there changes. */
export interface StockItemChange {
  name?: string;
  minQuantity?: number | null;
  notes?: string | null;
  archived?: boolean;
  /** Only when restoring an item not from the catalog: the product it counts again. */
  treatmentProductId?: string;
}

/** CONSUMPTION comes only from treatments; the UI books PURCHASE and ADJUSTMENT. */
export type StockMovementType = 'PURCHASE' | 'CONSUMPTION' | 'ADJUSTMENT';

/** A movement as GET …/movements answers (stockMovementResponseSchema), newest first. */
export interface StockMovement {
  id: string;
  itemId: string;
  type: StockMovementType;
  quantity: number;
  date: string;
  supplier: string | null;
  lotNumber: string | null;
  expiryDate: string | null;
  totalPrice: number | null;
  note: string | null;
  actionId: string | null;
  fillingId: string | null;
  saleId: string | null;
  hiveId: string | null;
  hiveName: string | null;
  createdAt: string;
}

/** Body of POST …/movements (createStockMovementSchema). */
export interface StockMovementInput {
  type: 'PURCHASE' | 'ADJUSTMENT';
  /** In the unit of the item; an adjustment carries its sign. */
  quantity: number;
  date: string;
  supplier?: string;
  lotNumber?: string;
  expiryDate?: string;
  totalPrice?: number;
  note?: string;
}

/** A lot with stock left (stockLotSchema), the one to expire first first. */
export interface StockLot {
  lotNumber: string;
  expiryDate: string | null;
  quantity: number;
}

/**
 * The open lots of the keeper for one product (GET
 * /api/apiaries/{id}/treatment-lots): unit null without an item of the
 * keeper that counts the product.
 */
export interface KeeperLots {
  unit: StockUnit | null;
  lots: StockLot[];
}

/** An approved varroa treatment of the catalog, without its composition. */
export interface VeterinaryMedicine {
  id: string;
  name: string;
  activeIngredient: string;
  unit: StockUnit;
  physicalForm: string;
  applicationMethod: string;
  dispensing: string;
  marketingHolder: string;
  marketableUntil?: string;
}

/** GET /api/veterinary-medicines. */
export interface VeterinaryMedicineCatalog {
  source: { country: string; title: string; publisher: string; asOf: string };
  medicines: VeterinaryMedicine[];
}
