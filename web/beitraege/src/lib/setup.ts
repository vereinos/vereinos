// The rules of the setup wizard that the page checks before it sends; the
// server checks them again (store.Settings.Validate, store.Creditor.Validate).

/** The steps of the wizard, from 1; the last is the summary. */
export const SETUP_STEPS = ['settings', 'rates', 'creditor', 'prefix', 'summary'] as const;
export type SetupStep = (typeof SETUP_STEPS)[number];

/** The step of ?step=n; anything else is the first. */
export function stepOf(param: string | null): number {
  const n = Number(param);
  return Number.isInteger(n) && n >= 1 && n <= SETUP_STEPS.length ? n : 1;
}

/** A whole number from min to max as typed, or null. */
export function parseWhole(text: string, min: number, max: number): number | null {
  if (!/^\d{1,3}$/.test(text.trim())) return null;
  const n = Number(text.trim());
  return n >= min && n <= max ? n : null;
}

export const LEAD_DAYS = { min: 1, max: 10 } as const;
export const PRENOTICE_DAYS = { min: 1, max: 60 } as const;
/** Below this many days the pre-notification needs a rule of its own (statutes, fee rules or mandate). */
export const PRENOTICE_USUAL = 14;

/** A prefix of mandate references: A–Z and 0–9, 1 to 10 characters, nothing else. */
export function validPrefix(p: string): boolean {
  return /^[A-Z0-9]{1,10}$/.test(p);
}

export const CREDITOR_NAME_MAX = 70;
export const CREDITOR_ADDRESS_MAX = 140;
export const CREDITOR_ADDRESS_LINES = 3;

/** The IBAN without spaces in capitals. */
export function normalIBAN(iban: string): string {
  return iban.replace(/\s/g, '').toUpperCase();
}

/** Whether iban (normalised) has the form and the check digits of an IBAN (ISO 13616, mod 97). */
export function validIBAN(iban: string): boolean {
  if (!/^[A-Z]{2}\d{2}[A-Z0-9]{11,30}$/.test(iban)) return false;
  const moved = iban.slice(4) + iban.slice(0, 4);
  let rest = 0;
  for (const c of moved) {
    const v = c >= 'A' && c <= 'Z' ? String(c.charCodeAt(0) - 55) : c;
    for (const d of v) rest = (rest * 10 + Number(d)) % 97;
  }
  return rest === 1;
}

/** Which field of the creditor form breaks a rule, as the key of its text; empty when none does. */
export function creditorProblems(c: { name: string; address: string; creditor_id: string; iban: string }): Record<string, string> {
  const out: Record<string, string> = {};
  const name = c.name.trim();
  if (!name || name.length > CREDITOR_NAME_MAX) out.name = 'setup.creditor.nameInvalid';
  const address = c.address.trim();
  if (!address || address.length > CREDITOR_ADDRESS_MAX || address.split('\n').length > CREDITOR_ADDRESS_LINES) out.address = 'setup.creditor.addressInvalid';
  if (!c.creditor_id.trim()) out.creditor_id = 'setup.creditor.idMissing';
  if (!validIBAN(normalIBAN(c.iban))) out.iban = 'setup.creditor.ibanInvalid';
  return out;
}
