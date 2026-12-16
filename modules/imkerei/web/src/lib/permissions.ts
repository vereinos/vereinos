import { useMe } from '@/api/hooks';
import { canEditAt } from '@/lib/rights';
import { type ApiaryRole, RIGHT_PRINT, RIGHT_SALES, RIGHT_WRITE } from '@/types';

// Only the server decides; the UI just hides what would be refused.

export interface Permissions {
  /** May create apiaries (the write right of the core). */
  write: boolean;
  /** May change hives and inspections of an apiary with this role (the help right counts at shared apiaries). */
  editHives: (role: ApiaryRole | undefined) => boolean;
  /** May change or delete the apiary itself (owners only). */
  manageApiary: (role: ApiaryRole | undefined) => boolean;
  /** May see the medicine record and edit the keeper data of its head (always one's own). */
  print: boolean;
  /** May sell, keep customers and see the sales of a lot. */
  sales: boolean;
}

export function usePermissions(): Permissions {
  const rights = useMe().data?.rights ?? [];
  const write = rights.includes(RIGHT_WRITE);
  return {
    write,
    print: rights.includes(RIGHT_PRINT),
    sales: rights.includes(RIGHT_SALES),
    editHives: (role) => canEditAt(rights, role),
    manageApiary: (role) => write && role === 'OWNER',
  };
}

/**
 * Which stock the lot of a treatment offers: own (role OWNER) the own
 * stock, keeper (role EDITOR) the open lots of the keeper for the chosen
 * product, none else (also while the role is not known).
 */
export type StockAccess = 'own' | 'keeper' | 'none';

export function stockAccessOf(role: ApiaryRole | undefined): StockAccess {
  return role === 'OWNER' ? 'own' : role === 'EDITOR' ? 'keeper' : 'none';
}
