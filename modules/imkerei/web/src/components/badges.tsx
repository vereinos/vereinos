import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import type { ApiaryRole, HiveStatus, InspectionStatus } from '@/types';

export function RoleBadge({ role }: { role: ApiaryRole }) {
  const { t } = useTranslation();
  return <Badge variant={role === 'OWNER' ? 'default' : 'secondary'}>{t(`role.${role}`)}</Badge>;
}

export function HiveStatusBadge({ status }: { status: HiveStatus }) {
  const { t } = useTranslation();
  const variant = status === 'ACTIVE' ? 'default' : status === 'DEAD' ? 'destructive' : 'outline';
  return <Badge variant={variant}>{t(`hiveStatus.${status}`)}</Badge>;
}

export function InspectionStatusBadge({ status }: { status: InspectionStatus }) {
  const { t } = useTranslation();
  const variant = status === 'COMPLETED' ? 'default' : status === 'OVERDUE' ? 'destructive' : 'outline';
  return <Badge variant={variant}>{t(`inspectionStatus.${status}`)}</Badge>;
}

/**
 * An inspection on the device: "wartet" while its edit waits, "wird
 * gelöscht" while its delete waits, "Konflikt" links to the queue. Text,
 * not only colour.
 */
export function EditMark({ pending = false, conflict = false, deleting = false }: { pending?: boolean; conflict?: boolean; deleting?: boolean }) {
  const { t } = useTranslation();
  if (conflict) {
    return (
      <Link to="/queue" className="text-body-large text-error inline-flex min-h-12 items-center font-medium underline underline-offset-4">
        {t('inspection.offline.conflict')}
      </Link>
    );
  }
  if (deleting) return <Badge variant="outline">{t('inspection.offline.deleting')}</Badge>;
  if (pending) return <Badge variant="outline">{t('inspection.offline.pending')}</Badge>;
  return null;
}
