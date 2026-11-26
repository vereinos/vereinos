import type { Address } from '@/types';

// The bounds the server checks (modules/spenden/README.md and
// internal/store), so a field can say them and refuse before sending.

export interface DayBounds {
  min: string;
  max: string;
}

const DAY = /^(\d{4})-(\d{2})-(\d{2})$/;

/** Whether s is a real calendar day YYYY-MM-DD. */
export function isDay(s: string): boolean {
  const m = DAY.exec(s);
  if (!m) return false;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const date = new Date(Date.UTC(y, mo - 1, d));
  return date.getUTCFullYear() === y && date.getUTCMonth() === mo - 1 && date.getUTCDate() === d;
}

export function inDays(day: string, b: DayBounds): boolean {
  return isDay(day) && day >= b.min && day <= b.max;
}

/** The day a donation came in: not in the future, its year at least today's year minus 8. */
export function receivedBounds(today: string): DayBounds {
  return { min: `${Number(today.slice(0, 4)) - 8}-01-01`, max: today };
}

/** The day of a notice of the tax office: from 1900 to today. */
export function issuedBounds(today: string): DayBounds {
  return { min: '1900-01-01', max: today };
}

/** The last assessment period of a notice: a year from 1900 to the year of the notice. */
export function validPeriodTo(year: number, issuedOn: string): boolean {
  return Number.isInteger(year) && year >= 1900 && year <= Number(issuedOn.slice(0, 4));
}

/** How many purposes a notice has. */
export const PURPOSES = { min: 1, max: 20 } as const;

/** The largest import file in bytes (1 MiB). */
export const MAX_IMPORT_BYTES = 1 << 20;

/** A text the server takes: trimmed 1 to max characters (min 0: may be empty), no control or format characters. */
export function validText(s: string, max: number, min = 1): boolean {
  const t = s.trim();
  const n = [...t].length;
  return n >= min && n <= max && !/[\p{Cc}\p{Cf}]/u.test(s);
}

/** A country as ISO 3166-1 alpha-2 in capitals. */
export function validCountry(c: string): boolean {
  return /^[A-Z]{2}$/.test(c);
}

export const LIMITS = {
  clubName: 200,
  addressPart: 100,
  postcode: 10,
  taxOffice: 100,
  taxNumber: 30,
  signer: 100,
  role: 100,
  office: 100,
  purpose: 200,
  donorName: 100,
  earmark: 100,
  inKindDescription: 300,
  inKindAge: 50,
  inKindCondition: 100,
  valuationNote: 200,
} as const;

/** The fields of an address form; all empty means no address. */
export interface AddressFields {
  street: string;
  postcode: string;
  city: string;
  country: string;
}

export const EMPTY_ADDRESS: AddressFields = { street: '', postcode: '', city: '', country: 'DE' };

/**
 * The address to send and the fields that break a rule (as keys of their
 * texts): street, postcode and city all or none; the country two capitals.
 */
export function addressOf(f: AddressFields): { address: Address | null; problems: Partial<Record<keyof AddressFields, string>> } {
  const problems: Partial<Record<keyof AddressFields, string>> = {};
  const parts = [f.street, f.postcode, f.city].map((s) => s.trim());
  if (parts.every((p) => p === '')) return { address: null, problems };
  if (!validText(f.street, LIMITS.addressPart)) problems.street = 'donors.form.streetInvalid';
  if (!validText(f.postcode, LIMITS.postcode)) problems.postcode = 'donors.form.postcodeInvalid';
  if (!validText(f.city, LIMITS.addressPart)) problems.city = 'donors.form.cityInvalid';
  const country = f.country.trim().toUpperCase();
  if (country !== '' && !validCountry(country)) problems.country = 'donors.form.countryInvalid';
  if (Object.keys(problems).length > 0) return { address: null, problems };
  return {
    address: { street: f.street.trim(), postcode: f.postcode.trim(), city: f.city.trim(), country: country === '' || country === 'DE' ? null : country },
    problems,
  };
}
