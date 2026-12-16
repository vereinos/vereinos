import type { Member } from '@/types';

/** "Given Family", the way the lists show a member. */
export function fullName(m: Member): string {
  return `${m.given_name} ${m.family_name}`;
}

/**
 * The name of a pseudonym, or null for one the register does not know
 * (erased in the core, held): the page shows "gelöschtes Mitglied" then.
 */
export function nameOf(members: ReadonlyMap<string, Member>, member: string): string | null {
  const m = members.get(member);
  return m ? fullName(m) : null;
}

/** Whether a member matches what was typed in the search: every word in name or number. */
export function matches(m: Member, search: string): boolean {
  const hay = `${m.given_name} ${m.family_name} ${m.member_number ?? ''}`.toLocaleLowerCase();
  return search
    .toLocaleLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => hay.includes(w));
}
