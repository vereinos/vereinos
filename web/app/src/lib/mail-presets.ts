/**
 * Pace presets for the mailbox, by kind of provider rather than by brand:
 * the limits of a brand change, the kind stays. Values as of 2026; the
 * page says to check them with the own provider. Only the page uses them,
 * the API stores the numbers as before.
 */
export interface MailPreset {
  /** Key under mail.advanced.preset.* in the locales. */
  id: 'relay' | 'exchange' | 'webhoster' | 'freemail';
  perMinute: number;
  /** 0: no limit per hour. */
  perHour: number;
}

export const MAIL_PRESETS: readonly MailPreset[] = [
  { id: 'relay', perMinute: 60, perHour: 0 },
  { id: 'exchange', perMinute: 30, perHour: 0 },
  { id: 'webhoster', perMinute: 10, perHour: 250 },
  // About 480 a day: 20 per hour around the clock.
  { id: 'freemail', perMinute: 5, perHour: 20 },
];

/** The preset with exactly these values, or undefined for own values. */
export function presetFor(perMinute: string, perHour: string): MailPreset | undefined {
  return MAIL_PRESETS.find((p) => String(p.perMinute) === perMinute.trim() && String(p.perHour) === perHour.trim());
}
