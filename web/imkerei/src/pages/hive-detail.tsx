// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page (page.tsx, hive-header-stats.tsx,
// hive-status.tsx, box-configurator/BoxStack.tsx as a compact stack to
// read); without charts, queens and timeline (later stages).
import { Archive, ClipboardPlus, Layers, Pencil } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useApiary, useArchiveHive, useHive, useInspections } from '@/api/hooks';
import { HiveStatusBadge, InspectionStatusBadge } from '@/components/badges';
import { BoxStack } from '@/components/box-stack';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { HiveActions } from '@/components/hive-actions';
import { PageHeader } from '@/components/page';
import { useOfflineReason } from '@/components/offline-reason';
import { ScoreList } from '@/components/score';
import { ErrorView, Loading, MutationError } from '@/components/states';
import { formatDate, formatDateTime, formatNumber } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';

export function HiveDetailPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const navigate = useNavigate();
  // Without network the buttons in the header say why they are off.
  const offline = useOfflineReason();
  const online = offline.online;
  const hive = useHive(id);
  const apiary = useApiary(hive.data?.apiaryId);
  const inspections = useInspections(id);
  const archive = useArchiveHive(id);
  const { editHives } = usePermissions();
  const [confirming, setConfirming] = useState(false);

  if (hive.isPending) return <Loading />;
  if (hive.isError) return <ErrorView error={hive.error} retry={() => void hive.refetch()} />;
  const h = hive.data;
  const a = apiary.data;
  const canEdit = editHives(a?.role) && h.status !== 'ARCHIVED';
  const boxes = h.boxes ?? [];
  const frames = boxes.reduce((n, b) => n + b.frameCount, 0);

  return (
    <>
      <PageHeader
        title={h.name}
        crumbs={[
          { label: t('nav.apiaries'), to: '/apiaries' },
          { label: a?.name ?? t('nav.apiary'), to: `/apiaries/${h.apiaryId}` },
          { label: h.name },
        ]}
        subtitle={<HiveStatusBadge status={h.status} />}
        actions={
          canEdit && (
            <>
              <Button asChild variant="outline">
                <Link to={`/hives/${h.id}/edit`}>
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
                <Archive aria-hidden="true" />
                {t('hive.archive')}
              </Button>
            </>
          )
        }
      />
      {canEdit && offline.reason}
      <MutationError error={archive.error} />

      <dl className="bg-surface-container-low medium:grid-cols-2 grid gap-3 rounded-large p-4">
        <div>
          <dt className="text-label-medium text-on-surface-variant">{t('hive.field.installationDate')}</dt>
          <dd className="text-body-large">
            {h.installationDate ? formatDate(h.installationDate, i18n.language) : t('hive.notSet')}
          </dd>
        </div>
        {h.notes && (
          <div className="medium:col-span-2">
            <dt className="text-label-medium text-on-surface-variant">{t('hive.field.notes')}</dt>
            <dd className="text-body-large whitespace-pre-wrap">{h.notes}</dd>
          </div>
        )}
      </dl>

      <ScoreList score={{ ...h.hiveScore, warnings: h.lastInspectionWarnings }} title={t('score.hiveTitle')} />

      <section className="flex flex-col gap-3" aria-labelledby="boxes-title">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="boxes-title" className="text-title-large">
            {t('hive.boxes')}
          </h2>
          {canEdit && boxes.length > 0 && (
            <Button asChild variant="outline">
              <Link to={`/hives/${h.id}/boxes`}>
                <Layers aria-hidden="true" />
                {t('boxes.edit')}
              </Link>
            </Button>
          )}
        </div>
        {boxes.length === 0 ? (
          <div className="flex flex-wrap items-center gap-3">
            <p className="text-body-large text-on-surface-variant">{t('boxes.empty')}</p>
            {canEdit && (
              <Button asChild variant="outline">
                <Link to={`/hives/${h.id}/boxes`}>
                  <Layers aria-hidden="true" />
                  {t('boxes.setUp')}
                </Link>
              </Button>
            )}
          </div>
        ) : (
          <>
            <p className="text-body-medium text-on-surface-variant">{t('hive.boxesLine', { count: boxes.length, frames })}</p>
            <BoxStack boxes={boxes} />
          </>
        )}
      </section>


      <section className="flex flex-col gap-3" aria-labelledby="inspections-title">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="inspections-title" className="text-title-large">
            {t('inspection.listTitle')}
          </h2>
          {canEdit && (
            <Button asChild>
              <Link to={`/hives/${h.id}/inspections/create`}>
                <ClipboardPlus aria-hidden="true" />
                {t('inspection.create')}
              </Link>
            </Button>
          )}
        </div>
        {inspections.isPending ? (
          <Loading />
        ) : inspections.isError ? (
          <ErrorView error={inspections.error} retry={() => void inspections.refetch()} />
        ) : inspections.data.length === 0 ? (
          <p className="text-body-large text-on-surface-variant">{t('inspection.empty')}</p>
        ) : (
          <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
            {inspections.data.map((ins) => (
              <li key={ins.id}>
                <Link
                  to={`/inspections/${ins.id}`}
                  className="hover:bg-surface-container flex min-h-12 flex-wrap items-center justify-between gap-2 px-4 py-3 first:rounded-t-large last:rounded-b-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
                >
                  <span className="text-body-large">{formatDateTime(ins.date, i18n.language, ins.isAllDay)}</span>
                  <span className="flex flex-wrap items-center gap-2">
                    {ins.score?.overallScore != null && (
                      <span className="text-body-medium text-on-surface-variant">
                        {t('score.overallValue', { value: formatNumber(ins.score.overallScore, i18n.language) })}
                      </span>
                    )}
                    <InspectionStatusBadge status={ins.status} />
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>

      <HiveActions hive={h} canEdit={canEdit} />

      {canEdit && (
        <ConfirmDialog
          open={confirming}
          title={t('hive.archiveTitle', { name: h.name })}
          text={t('hive.archiveText')}
          confirm={t('hive.archive')}
          busy={archive.isPending}
          disabled={!online}
          onCancel={() => setConfirming(false)}
          onConfirm={() =>
            archive.mutate(undefined, {
              onSuccess: () => navigate(`/apiaries/${h.apiaryId}`, { replace: true }),
              onSettled: () => setConfirming(false),
            })
          }
        />
      )}
    </>
  );
}
