// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/apiaries/apiary-detail-page.tsx and
// components/hives-layout (hive-card.tsx, hive-row.tsx); without tabs,
// map, sharing and the layout grid.
import { Pencil, Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Card, CardContent, CardHeader, CardTitle } from '@vereinos/ui/components/card';
import { useApiary, useDeleteApiary, useHives } from '@/api/hooks';
import { HiveStatusBadge, RoleBadge } from '@/components/badges';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { PageHeader } from '@/components/page';
import { useOfflineReason } from '@/components/offline-reason';
import { ErrorView, Loading, MutationError } from '@/components/states';
import { formatDate, formatNumber } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import type { Hive } from '@/types';

function HiveCard({ hive }: { hive: Hive }) {
  const { t, i18n } = useTranslation();
  const score = hive.hiveScore.overallScore;
  return (
    <Card className="hover:bg-surface-container relative h-full transition-colors">
      <CardHeader>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <CardTitle>
            <Link
              to={`/hives/${hive.id}`}
              className="after:absolute after:inset-0 after:rounded-medium focus-visible:outline-0 focus-visible:after:outline-3 focus-visible:after:outline-solid focus-visible:after:outline-ring"
            >
              {hive.name}
            </Link>
          </CardTitle>
          <HiveStatusBadge status={hive.status} />
        </div>
      </CardHeader>
      <CardContent className="text-body-medium text-on-surface-variant flex flex-col gap-1">
        <span>
          {hive.lastInspectionDate
            ? t('hive.lastInspection', { date: formatDate(hive.lastInspectionDate, i18n.language) })
            : t('hive.noInspection')}
        </span>
        {score !== null && <span>{t('score.overallValue', { value: formatNumber(score, i18n.language) })}</span>}
      </CardContent>
    </Card>
  );
}

export function ApiaryDetailPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const navigate = useNavigate();
  // Without network the buttons in the header say why they are off.
  const offline = useOfflineReason();
  const online = offline.online;
  const apiary = useApiary(id);
  const hives = useHives(id);
  const remove = useDeleteApiary(id);
  const { editHives, manageApiary } = usePermissions();
  const [confirming, setConfirming] = useState(false);

  if (apiary.isPending) return <Loading />;
  if (apiary.isError) return <ErrorView error={apiary.error} retry={() => void apiary.refetch()} />;
  const a = apiary.data;
  const coordinates =
    a.latitude !== null && a.longitude !== null
      ? `${formatNumber(a.latitude, i18n.language, 5)}, ${formatNumber(a.longitude, i18n.language, 5)}`
      : null;

  return (
    <>
      <PageHeader
        title={a.name}
        crumbs={[{ label: t('nav.apiaries'), to: '/apiaries' }, { label: a.name }]}
        subtitle={
          <span className="flex flex-wrap items-center gap-2">
            <RoleBadge role={a.role} />
            {a.location && <span>{a.location}</span>}
          </span>
        }
        actions={
          manageApiary(a.role) && (
            <>
              <Button asChild variant="outline">
                <Link to={`/apiaries/${a.id}/edit`}>
                  <Pencil aria-hidden="true" />
                  {t('action.edit')}
                </Link>
              </Button>
              <Button
                variant="outline"
                onClick={() => setConfirming(true)}
                disabled={!online}
                aria-describedby={offline.describedBy}
              >
                <Trash2 aria-hidden="true" />
                {t('action.delete')}
              </Button>
            </>
          )
        }
      />
      {manageApiary(a.role) && offline.reason}
      <MutationError error={remove.error} />

      <dl className="bg-surface-container-low medium:grid-cols-2 grid gap-3 rounded-large p-4">
        <div>
          <dt className="text-label-medium text-on-surface-variant">{t('apiary.field.inspectionType')}</dt>
          <dd className="text-body-large">{t(`inspectionType.${a.settings.inspectionType}`)}</dd>
        </div>
        <div>
          <dt className="text-label-medium text-on-surface-variant">{t('apiary.field.coordinates')}</dt>
          <dd className="text-body-large">{coordinates ?? t('apiary.noCoordinates')}</dd>
        </div>
      </dl>

      <section className="flex flex-col gap-3" aria-labelledby="hives-title">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="hives-title" className="text-title-large">
            {t('hive.listTitle')}
          </h2>
          {editHives(a.role) && (
            <Button asChild>
              <Link to={`/hives/create?apiaryId=${a.id}`}>
                <Plus aria-hidden="true" />
                {t('hive.create')}
              </Link>
            </Button>
          )}
        </div>
        {hives.isPending ? (
          <Loading />
        ) : hives.isError ? (
          <ErrorView error={hives.error} retry={() => void hives.refetch()} />
        ) : hives.data.length === 0 ? (
          <p className="text-body-large text-on-surface-variant">{t('hive.empty')}</p>
        ) : (
          <ul className="medium:grid-cols-2 grid gap-3">
            {hives.data.map((h) => (
              <li key={h.id}>
                <HiveCard hive={h} />
              </li>
            ))}
          </ul>
        )}
      </section>

      {manageApiary(a.role) && (
        <ConfirmDialog
          open={confirming}
          title={t('apiary.deleteTitle', { name: a.name })}
          text={t('apiary.deleteText')}
          confirm={t('action.delete')}
          busy={remove.isPending}
          disabled={!online}
          onCancel={() => setConfirming(false)}
          onConfirm={() =>
            remove.mutate(undefined, {
              onSuccess: () => navigate('/apiaries', { replace: true }),
              onSettled: () => setConfirming(false),
            })
          }
        />
      )}
    </>
  );
}
