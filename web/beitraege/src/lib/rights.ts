import { useMe } from '@/api/hooks';
import { RIGHT_COLLECT, RIGHT_MANAGE, RIGHT_READ, RIGHT_SETUP } from '@/types';

// Only the server decides; the UI just hides what it would refuse.

export interface Permissions {
  /** May see the pages (beitraege.lesen). */
  read: boolean;
  /** May change rates, reductions and payers and run the charges (beitraege.verwalten). */
  manage: boolean;
  /** May set the module up: settings, creditor, the wizard (beitraege.einrichten). */
  setup: boolean;
  /** May write mandates, see a full IBAN, print and create collections with their files (beitraege.einziehen). */
  collect: boolean;
}

export function permissionsOf(rights: readonly string[]): Permissions {
  const read = rights.includes(RIGHT_READ);
  return {
    read,
    manage: read && rights.includes(RIGHT_MANAGE),
    setup: read && rights.includes(RIGHT_SETUP),
    collect: read && rights.includes(RIGHT_COLLECT),
  };
}

export function usePermissions(): Permissions {
  return permissionsOf(useMe().data?.rights ?? []);
}
