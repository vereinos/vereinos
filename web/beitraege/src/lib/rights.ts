import { useMe } from '@/api/hooks';
import { RIGHT_MANAGE, RIGHT_READ } from '@/types';

// Only the server decides; the UI just hides what it would refuse.

export interface Permissions {
  /** May see the pages (beitraege.lesen). */
  read: boolean;
  /** May change rates, reductions and payers and run the charges (beitraege.verwalten). */
  manage: boolean;
}

export function permissionsOf(rights: readonly string[]): Permissions {
  return { read: rights.includes(RIGHT_READ), manage: rights.includes(RIGHT_READ) && rights.includes(RIGHT_MANAGE) };
}

export function usePermissions(): Permissions {
  return permissionsOf(useMe().data?.rights ?? []);
}
