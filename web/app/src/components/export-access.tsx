import { EXPORT_RIGHTS, wizardAccess } from '@/lib/club-export';
import { useImportAccess } from './import-access';
import { createModuleAccess, RequireModuleAccess } from './module-access';

/** Whether the account may open the export wizard (/verwaltung/export): EXPORT_RIGHTS, or "wizard" of GET /kinds. */
export const [ExportAccessProvider, useExportAccess] = createModuleAccess(EXPORT_RIGHTS, wizardAccess);

/** Guard of the export. */
export function RequireExport() {
  return <RequireModuleAccess access={[useExportAccess()]} />;
}

/** Guard of the overview of the administration: also open for whoever may only export or import. */
export function RequireOverview() {
  return <RequireModuleAccess access={[useExportAccess(), useImportAccess()]} orAdminister />;
}
