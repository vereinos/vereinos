import type { TFunction } from 'i18next';
import type { Donor, Member } from '@/types';
import { fullName } from './members';

/**
 * How the lists name a donor: a blocked one (member erased) as "gelöschter
 * Spender", an external by name, a member by the name of the register
 * (only with spenden.verwalten, live from the core) or else as "Mitglied".
 */
export function donorName(d: Donor, members: ReadonlyMap<string, Member>, t: TFunction): string {
  if (d.blocked) return t('donors.blocked');
  if (d.kind === 'external') return d.name ?? '';
  const m = d.member ? members.get(d.member) : undefined;
  return m ? fullName(m) : t('donors.member');
}

/** "12345 Musterstadt", or '' without an address. */
export function placeOf(d: Donor): string {
  return d.address ? `${d.address.postcode} ${d.address.city}` : '';
}

/** Whether a donor matches what was typed: every word in name or place. */
export function donorMatches(name: string, place: string, search: string): boolean {
  const hay = `${name} ${place}`.toLocaleLowerCase();
  return search
    .toLocaleLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => hay.includes(w));
}
