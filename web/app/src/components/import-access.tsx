import { listsAccess } from '@/lib/list-import';
import { RIGHT_MEMBERS_WRITE } from '@/lib/roles';
import { createModuleAccess, RequireModuleAccess } from './module-access';

/**
 * Whether the account may open the import (/verwaltung/import): the right
 * to change members, or the right of a list of a module (GET /access).
 */
export const [ImportAccessProvider, useImportAccess] = createModuleAccess([RIGHT_MEMBERS_WRITE], listsAccess);

/** Guard of the import. */
export function RequireImport() {
  return <RequireModuleAccess access={[useImportAccess()]} />;
}
