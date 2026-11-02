import { Footprints } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { formatDateTime } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import type { ApiaryRole } from '@/types';

/** "Ohne Netz – Stand vom <Zeit>": what follows comes from the snapshot on this device. */
export function SnapshotHint({ at }: { at: string }) {
  const { t, i18n } = useTranslation();
  return <p className="text-body-medium text-on-surface-variant">{t('offline.snapshot', { time: formatDateTime(at, i18n.language) })}</p>;
}

/**
 * "Runde starten" for an apiary of the snapshot: only with a role that may
 * inspect and when its round is on the device.
 */
export function OfflineRoundButton({ apiary }: { apiary: { id: string; name: string; role: ApiaryRole; round: boolean } }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { editHives } = usePermissions();
  if (!editHives(apiary.role)) return null;
  if (!apiary.round) return <p className="text-body-medium text-on-surface-variant">{t('offline.noRound')}</p>;
  return (
    <Button type="button" className="self-start" onClick={() => navigate(`/apiaries/${apiary.id}/round`)}>
      <Footprints aria-hidden="true" />
      {t('round.start')}
    </Button>
  );
}

/** The apiary list from the snapshot: names, and the round where it can start. */
export function OfflineApiaryList({ at, apiaries }: { at: string; apiaries: { id: string; name: string; role: ApiaryRole; round: boolean }[] }) {
  const { t } = useTranslation();
  return (
    <>
      <SnapshotHint at={at} />
      {apiaries.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('apiary.emptyTitle')}</p>
      ) : (
        <ul className="flex flex-col gap-3" aria-label={t('apiary.listTitle')}>
          {apiaries.map((a) => (
            <li key={a.id} className="bg-surface-container-low flex flex-col gap-2 rounded-large p-4">
              <Link
                to={`/apiaries/${a.id}`}
                className="text-title-large text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline"
              >
                {a.name}
              </Link>
              <OfflineRoundButton apiary={a} />
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
