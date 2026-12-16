import { useMe } from '@/api/hooks';
import { RIGHT_CONFIRM, RIGHT_MANAGE, RIGHT_READ, RIGHT_SETUP } from '@/types';

// Only the server decides; the UI just hides what it would refuse.

export interface Permissions {
  /** May see the pages (spenden.lesen). */
  read: boolean;
  /** May enter donors and donations, cancel and import, see the register (spenden.verwalten). */
  manage: boolean;
  /** May see the full address of an external donor, preview, issue, print and revoke receipts, confirm the numbers after a restore (spenden.bestaetigen). */
  confirm: boolean;
  /** May save the club data, enter and delete notices, confirm the backup (spenden.einrichten). */
  setup: boolean;
}

export function permissionsOf(rights: readonly string[]): Permissions {
  const read = rights.includes(RIGHT_READ);
  return {
    read,
    manage: read && rights.includes(RIGHT_MANAGE),
    confirm: read && rights.includes(RIGHT_CONFIRM),
    setup: read && rights.includes(RIGHT_SETUP),
  };
}

export function usePermissions(): Permissions {
  return permissionsOf(useMe().data?.rights ?? []);
}
