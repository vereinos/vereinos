// Sales, customers and their summary as the module answers them
// (internal/api/sales.go). Amounts are whole cents, tax rates basis points
// (700 = 7 %). The server computes every total that counts.
import type { StockWarning } from './honey';

/** Sells, keeps customers and sees the sales part of the trace. */
export const RIGHT_SALES = 'imkerei.verkauf';

export const SALE_CHANNELS = ['FARM_GATE', 'MARKET', 'RESELLER', 'ONLINE', 'GIFT', 'OWN_USE', 'OTHER'] as const;
export type SaleChannel = (typeof SALE_CHANNELS)[number];
export const SALE_PAYMENTS = ['CASH', 'CARD', 'TRANSFER', 'NONE'] as const;
export type SalePayment = (typeof SALE_PAYMENTS)[number];
/** The channels without payment (NONE) and without proceeds. */
export const FREE_CHANNELS: readonly SaleChannel[] = ['GIFT', 'OWN_USE'];

/** Limits of the server. */
export const MAX_PRICE_CENTS = 10_000_000;
export const MAX_VAT_RATE_BP = 2700;
export const MAX_CUSTOMER_NAME = 120;
export const MAX_CUSTOMER_STREET = 120;
export const MAX_CUSTOMER_POSTAL = 20;
export const MAX_CUSTOMER_CITY = 80;
export const MAX_CUSTOMER_COUNTRY = 60;
export const MAX_CUSTOMER_EMAIL = 254;
export const MAX_CUSTOMER_PHONE = 40;
export const MAX_CUSTOMER_NOTES = 1000;

/** An item that can be sold (GET /api/sales/products). */
export interface SaleProduct {
  itemId: string;
  name: string;
  category: 'HONEY' | 'OTHER';
  unit: string;
  quantity: number;
  salePriceCents: number | null;
  vatRateBp: number;
  /** The rate is the default of the category: please check. */
  vatRateDefault: boolean;
  lots?: { lotNumber: string; expiryDate: string | null; quantity: number }[];
}

export interface SaleProductInput {
  salePriceCents: number | null;
  vatRateBp: number | null;
}

export interface Buyer {
  name: string;
  street: string | null;
  postalCode: string | null;
  city: string | null;
  country: string | null;
}

export interface SaleLine {
  id: string;
  position: number;
  itemId: string;
  description: string;
  unit: string;
  quantity: number;
  unitPriceCents: number;
  vatRateBp: number;
  lotNumber: string | null;
  grossCents: number;
}

export interface VatTotal {
  rateBp: number;
  grossCents: number;
  vatCents: number;
}

export interface Sale {
  id: string;
  receiptNumber: string;
  date: string;
  channel: SaleChannel;
  payment: SalePayment;
  anonymous: boolean;
  buyer: Buyer | null;
  customerId: string | null;
  note: string | null;
  clientId: string | null;
  reversesSaleId: string | null;
  reversesReceiptNumber: string | null;
  reversedBySaleId: string | null;
  reversedByReceiptNumber: string | null;
  retainUntil: string;
  totalGrossCents: number;
  vat: VatTotal[];
  lines: SaleLine[];
  createdAt: string;
}

/** The answer of POST /api/sales. */
export interface CreatedSale extends Sale {
  stockWarnings: StockWarning[];
}

/** The body of POST /api/sales as the quick sale sends it. */
export interface SaleInput {
  date: string;
  channel: SaleChannel;
  payment: SalePayment;
  customerId?: string;
  clientId: string;
  lines: { itemId: string; quantity: number; unitPriceCents: number }[];
}

/** GET /api/sales with whether the module left older ones out. */
export interface SaleList {
  sales: Sale[];
  truncated: boolean;
}

export interface Customer {
  id: string;
  name: string;
  street: string | null;
  postalCode: string | null;
  city: string | null;
  country: string | null;
  email: string | null;
  phone: string | null;
  notes: string | null;
  lastSaleAt: string | null;
  /** When the module deletes it by itself, 3 years after the last sale. */
  deleteAfter: string;
  createdAt: string;
  updatedAt: string;
}

export type CustomerInput = Pick<Customer, 'name' | 'street' | 'postalCode' | 'city' | 'country' | 'email' | 'phone' | 'notes'>;

/** The answer of DELETE /api/customers/{id}. */
export interface CustomerDeleted {
  salesWithBuyerCopy: number;
  /** The last day a sale keeps the copy (YYYY-MM-DD), null without one. */
  retainedUntil: string | null;
}

export interface SalesSum {
  count: number;
  grossCents: number;
  vatCents: number;
}

/** GET /api/sales/summary?year=: reversals count minus one, with negative amounts. */
export interface SalesSummary {
  year: number;
  reversals: number;
  months: (SalesSum & { month: number })[];
  channels: (SalesSum & { channel: SaleChannel })[];
  payments: (SalesSum & { payment: SalePayment })[];
}

export interface SaleTraceLine {
  saleId: string;
  receiptNumber: string;
  date: string;
  channel: SaleChannel;
  itemId: string;
  item: string;
  unit: string;
  quantity: number;
  anonymous: boolean;
  buyer: Buyer | null;
  reversesReceiptNumber: string | null;
  reversedByReceiptNumber: string | null;
}

export interface SaleTrace {
  lot: string;
  sales: SaleTraceLine[];
}

export const DATEV_CHARTS = ['SKR03', 'SKR04'] as const;
export type DatevChart = (typeof DATEV_CHARTS)[number];
/** The accounts of the DATEV export, 4 digits each. */
export const DATEV_ACCOUNTS = ['cash', 'bank', 'revenue0', 'revenue7', 'revenue19'] as const;
export type DatevAccount = (typeof DATEV_ACCOUNTS)[number];
export type DatevAccounts = Record<DatevAccount, string>;
/** Bounds of advisor and client number in the header of the DATEV file. */
export const DATEV_ADVISOR = { min: 1001, max: 9_999_999 } as const;
export const DATEV_CLIENT = { min: 1, max: 99_999 } as const;

/** GET /api/sales/datev/settings: defaults are those of the chart, updatedAt null without own settings. */
export interface DatevSettings {
  chart: DatevChart;
  accounts: DatevAccounts;
  defaults: DatevAccounts;
  advisorNumber: number | null;
  clientNumber: number | null;
  confirmed: boolean;
  updatedAt: string | null;
}

/** Body of PUT /api/sales/datev/settings; a new chart puts the accounts back to its defaults. */
export interface DatevSettingsInput {
  chart: DatevChart;
  accounts?: DatevAccounts;
  advisorNumber: number | null;
  clientNumber: number | null;
  confirmed: boolean;
}
