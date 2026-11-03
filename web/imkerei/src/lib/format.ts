/** Dates in the language of the page, with Intl (no date library). */

export function formatDate(iso: string, lang: string): string {
  return new Intl.DateTimeFormat(lang, { dateStyle: 'medium' }).format(new Date(iso));
}

export function formatDateTime(iso: string, lang: string, allDay = false): string {
  if (allDay) return formatDate(iso, lang);
  return new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
}

export function formatNumber(n: number, lang: string, digits = 1): string {
  return new Intl.NumberFormat(lang, { maximumFractionDigits: digits }).format(n);
}

/**
 * A number as the text of a field: in the language of the page, unrounded
 * and without grouping (2.5 is "2,5" in German), so a form saved unchanged
 * sends back what it got.
 */
export function numberText(n: number, lang: string): string {
  return new Intl.NumberFormat(lang, { useGrouping: false, maximumFractionDigits: 20 }).format(n);
}

const pad = (n: number) => String(n).padStart(2, '0');

/** The local day of iso as yyyy-mm-dd, for <input type="date">. */
export function localDay(iso: string): string {
  const d = new Date(iso);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** The local time of iso as hh:mm, for <input type="time">. */
export function localTime(iso: string): string {
  const d = new Date(iso);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/**
 * The instant of a local day and time as ISO 8601. Without a time it is
 * noon, so the day stays the same in every time zone of Europe.
 */
export function toInstant(day: string, time: string): string {
  return new Date(`${day}T${time || '12:00'}:00`).toISOString();
}

/** A calendar day (yyyy-mm-dd) as midnight UTC, as Stockkarte stores the installation date. */
export function dayToISO(day: string): string {
  return `${day}T00:00:00.000Z`;
}

/** The UTC day of such an ISO date, for <input type="date">. */
export function isoToDay(iso: string): string {
  return iso.slice(0, 10);
}
