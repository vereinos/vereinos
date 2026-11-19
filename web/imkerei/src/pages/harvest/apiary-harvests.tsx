// The section "Ernten" on the page of an apiary: the newest five, a begun
// harvest to continue ("Jetzt nicht" puts the reminder away for this tab,
// the draft stays on the server) and "Ernte starten", which without
// network fills the wizard from the hives on the device.
import { Weight } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { useHarvests } from '@/api/hooks';
import { useOfflineReason } from '@/components/offline-reason';
import { statusOf } from '@/components/states';
import { formatDate } from '@/lib/format';
import { dismissHarvestReminder, useHarvestReminderDismissed } from '@/lib/harvests';
import type { Apiary } from '@/types';
import { HarvestRow } from './harvest-list';

const SHOWN = 5;

export function ApiaryHarvests({ apiary, canEdit }: { apiary: Apiary; canEdit: boolean }) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const offline = useOfflineReason({ queue: true });
  const harvests = useHarvests({ apiaryId: apiary.id });
  const dismissed = useHarvestReminderDismissed();
  const list = harvests.data ?? [];
  // The list is newest first: the reminder names the newest begun harvest
  // and counts the others, so "Jetzt nicht" showing the next is no surprise.
  const open = canEdit ? list.filter((h) => h.status !== 'COMPLETED' && !dismissed(h.id)) : [];
  const begun = open[0];
  const allLink = `/harvests?apiaryId=${encodeURIComponent(apiary.id)}`;

  return (
    <section className="flex flex-col gap-3" aria-labelledby="apiary-harvests-title">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="apiary-harvests-title" className="text-title-large">
          {t('harvest.apiary.title')}
        </h2>
        {canEdit && (
          <Button
            type="button"
            variant="outline"
            onClick={() => navigate(`/apiaries/${apiary.id}/harvests/new`)}
            disabled={!offline.online}
            aria-describedby={offline.describedBy}
          >
            <Weight aria-hidden="true" />
            {t('harvest.apiary.start')}
          </Button>
        )}
      </div>
      {canEdit && offline.reason}
      {begun && (
        <Alert role="status" className="flex-col">
          <AlertTitle>{t('harvest.reminder.title', { date: formatDate(begun.date, i18n.language) })}</AlertTitle>
          <AlertDescription>{t('harvest.reminder.text')}</AlertDescription>
          {open.length > 1 && <AlertDescription>{t('harvest.reminder.more', { count: open.length - 1 })}</AlertDescription>}
          <div className="flex flex-wrap gap-2">
            <Button asChild>
              <Link to={`/harvests/${begun.id}`}>{t('harvest.reminder.resume')}</Link>
            </Button>
            {open.length > 1 && (
              <Button asChild variant="outline">
                <Link to={allLink}>{t('harvest.reminder.all')}</Link>
              </Button>
            )}
            <Button type="button" variant="ghost" onClick={() => dismissHarvestReminder(begun.id)}>
              {t('harvest.reminder.drop')}
            </Button>
          </div>
        </Alert>
      )}
      {harvests.isPending ? (
        <p role="status" className="text-body-medium text-on-surface-variant">
          {t('harvest.apiary.loading')}
        </p>
      ) : harvests.isError ? (
        <Alert role="alert" variant="destructive" className="flex-col">
          <AlertDescription>{t(statusOf(harvests.error) === 0 ? 'harvest.offline' : 'harvest.apiary.loadError')}</AlertDescription>
          <Button variant="outline" onClick={() => void harvests.refetch()}>
            {t('action.retry')}
          </Button>
        </Alert>
      ) : list.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('harvest.apiary.empty')}</p>
      ) : (
        <>
          <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
            {list.slice(0, SHOWN).map((h) => (
              <HarvestRow key={h.id} harvest={h} />
            ))}
          </ul>
          <div>
            <Button asChild variant="ghost">
              <Link to={allLink}>{t('harvest.apiary.all')}</Link>
            </Button>
          </div>
        </>
      )}
    </section>
  );
}
