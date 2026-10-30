import { useMe } from '@/api/hooks';
import { type ApiaryRole, RIGHT_WRITE } from '@/types';

// Only the server decides; the UI just hides what would be refused.

export interface Permissions {
  /** May create apiaries (the write right of the core). */
  write: boolean;
  /** May change hives and inspections of an apiary with this role. */
  editHives: (role: ApiaryRole | undefined) => boolean;
  /** May change or delete the apiary itself (owners only). */
  manageApiary: (role: ApiaryRole | undefined) => boolean;
}

export function usePermissions(): Permissions {
  const write = useMe().data?.rights.includes(RIGHT_WRITE) ?? false;
  return {
    write,
    editHives: (role) => write && (role === 'OWNER' || role === 'EDITOR'),
    manageApiary: (role) => write && role === 'OWNER',
  };
}
