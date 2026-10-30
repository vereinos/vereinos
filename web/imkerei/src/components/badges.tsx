import { useTranslation } from 'react-i18next';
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
