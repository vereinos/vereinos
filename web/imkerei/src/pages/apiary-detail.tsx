// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/apiaries/apiary-detail-page.tsx and
// components/hives-layout (hive-card.tsx, hive-row.tsx); without tabs;
// the layout grid is components/hive-layout.tsx, sharing the section
// "Helfer" (components/apiary-sharing.tsx).
import { ArchiveRestore, ClipboardList, Footprints, Pencil, Plus, Trash2, Truck, Weight } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Card, CardContent, CardHeader, CardTitle } from '@vereinos/ui/components/card';
import { useApiary, useDeleteApiary, useHives, useKeepHives, useKeepPlans, useMe, useOfflineHives, useRestoreHive } from '@/api/hooks';
import { ApiaryMap } from '@/components/apiary-map';
import { ApiarySharing } from '@/components/apiary-sharing';
import { HiveStatusBadge, RoleBadge } from '@/components/badges';
import { TreatmentBadge } from '@/components/varroa-count';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { HiveLayout, LayoutSwitch, useLayoutView } from '@/components/hive-layout';
import { MoveDialog } from '@/components/move-dialog';
import { OfflineRoundButton, SnapshotHint } from '@/components/offline-apiaries';
import { PageHeader } from '@/components/page';
import { useOfflineReason } from '@/components/offline-reason';
import { DueInspections, OfflineDue } from '@/components/planning';
import { ErrorView, Loading, MutationError } from '@/components/states';
import { formatDate, formatNumber } from '@/lib/format';
import { startView } from '@/lib/map';
import { usePermissions } from '@/lib/permissions';
import { BatchSection } from '@/pages/batch/batch-section';
import { ApiaryHarvests } from '@/pages/harvest/apiary-harvests';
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
          <span className="flex flex-wrap items-center gap-2">
            <HiveStatusBadge status={hive.status} />
            <TreatmentBadge hiveId={hive.id} />
          </span>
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

/**
 * The active hives of the snapshot without network: name, status and the
 * link to the hive page, or their layout. Snapshots from before the layout
 * lack positionRow (new ones keep it, null too), so they get a hint.
 */
function OfflineHives({ apiaryId }: { apiaryId: string }) {
  const { t } = useTranslation();
  const [plan, choosePlan] = useLayoutView();
  const list = useOfflineHives(apiaryId, true);
  const hives = list.data?.hives ?? [];
  if (hives.length === 0) return null;
  const old = hives.some((h) => !('positionRow' in h));
  return (
    <section className="flex flex-col gap-3" aria-labelledby="hives-title">
      <h2 id="hives-title" className="text-title-large">
        {t('hive.listTitle')}
      </h2>
      <LayoutSwitch plan={plan} onChange={choosePlan} />
      {plan ? (
        old ? (
          <p className="text-body-large text-on-surface-variant">{t('layout.offlineOld')}</p>
        ) : (
          <HiveLayout hives={hives} />
        )
      ) : (
        <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
          {hives.map((h) => (
            <li key={h.id} className="flex flex-wrap items-center justify-between gap-2 px-4">
              <Link
                to={`/hives/${h.id}`}
                className="text-body-large text-primary inline-flex min-h-12 min-w-0 items-center break-words underline-offset-4 hover:underline"
              >
                {h.name}
              </Link>
              <HiveStatusBadge status={h.status} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** An archived hive: its link and, for those who may, "Restore" (back to ACTIVE). */
function ArchivedHive({ hive, canRestore, online, describedBy }: { hive: Hive; canRestore: boolean; online: boolean; describedBy?: string }) {
  const { t } = useTranslation();
  const restore = useRestoreHive(hive.id);
  return (
    <li className="flex flex-col gap-2 px-4 py-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Link
          to={`/hives/${hive.id}`}
          className="text-body-large text-primary inline-flex min-h-12 min-w-0 items-center break-words underline-offset-4 hover:underline"
        >
          {hive.name}
        </Link>
        {canRestore && (
          <Button
            type="button"
            variant="outline"
            aria-label={t('hive.restoreOne', { name: hive.name })}
            onClick={() => restore.mutate()}
            disabled={restore.isPending || !online}
            aria-describedby={describedBy}
          >
            <ArchiveRestore aria-hidden="true" />
            {t('hive.restore')}
          </Button>
        )}
      </div>
      <MutationError error={restore.error} />
    </li>
  );
}

export function ApiaryDetailPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const navigate = useNavigate();
  // Without network the buttons in the header say why they are off.
  const offline = useOfflineReason();
  const online = offline.online;
  // The archived hives have their own reason: an id may show only once.
  const archivedOffline = useOfflineReason();
  // Moving needs the network; helpers who may write see its reason too.
  const moveOffline = useOfflineReason();
  // Round and batch inspection work offline too (lib/queue.ts): one reason for both.
  const roundOffline = useOfflineReason({ queue: true });
  const apiary = useApiary(id);
  const hives = useHives(id);
  const remove = useDeleteApiary(id);
  const { editHives, manageApiary } = usePermissions();
  // Without network (offline me) or with the map off there is no map.
  const mapConfig = useMe().data?.map ?? null;
  const [confirming, setConfirming] = useState(false);
  const [moving, setMoving] = useState(false);
  const [plan, choosePlan] = useLayoutView();
  // With network: the hives and their plans go on the device for the pages without network.
  useKeepHives(id);
  useKeepPlans(id);

  if (apiary.isPending) return <Loading />;
  if (apiary.isError) return <ErrorView error={apiary.error} retry={() => void apiary.refetch()} />;
  const a = apiary.data;
  if (a.offline) {
    return (
      <>
        <PageHeader title={a.name} crumbs={[{ label: t('nav.apiaries'), to: '/apiaries' }, { label: a.name }]} />
        <SnapshotHint at={a.offline.at} />
        <div className="flex flex-wrap gap-2">
          <OfflineRoundButton apiary={{ ...a, round: a.offline.round }} />
          {editHives(a.role) && a.offline.round && a.offline.hives && (
            <Button type="button" variant="outline" onClick={() => navigate(`/apiaries/${a.id}/batch/new`)}>
              <ClipboardList aria-hidden="true" />
              {t('batch.start')}
            </Button>
          )}
          {editHives(a.role) && a.offline.hives && (
            <Button type="button" variant="outline" onClick={() => navigate(`/apiaries/${a.id}/harvests/new`)}>
              <Weight aria-hidden="true" />
              {t('harvest.apiary.start')}
            </Button>
          )}
        </div>
        {editHives(a.role) && <OfflineDue apiary={a} />}
        {editHives(a.role) && a.offline.hives && <OfflineHives apiaryId={a.id} />}
        {editHives(a.role) && <BatchSection apiaryId={a.id} apiaryName={a.name} />}
      </>
    );
  }
  // Dead, sold or unknown hives stay on top with their badge; archived ones go below.
  const current = hives.data?.filter((h) => h.status !== 'ARCHIVED') ?? [];
  const archived = hives.data?.filter((h) => h.status === 'ARCHIVED') ?? [];
  // Round and batch inspection: write right, EDITOR or more and an active hive.
  const inspectHere = editHives(a.role) && !!hives.data?.some((h) => h.status === 'ACTIVE');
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
            {a.isShared && a.ownerName && <span>{t('apiary.owner', { name: a.ownerName })}</span>}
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
      {mapConfig && online && a.latitude !== null && a.longitude !== null && (
        <ApiaryMap
          config={mapConfig}
          marker={[a.latitude, a.longitude]}
          view={startView([a.latitude, a.longitude])}
          openLabel={t('apiary.map.show')}
        />
      )}

      <DueInspections apiary={a} hives={hives.data} canEdit={editHives(a.role)} />

      <section className="flex flex-col gap-3" aria-labelledby="hives-title">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="hives-title" className="text-title-large">
            {t('hive.listTitle')}
          </h2>
          {editHives(a.role) && (
            <div className="flex flex-wrap gap-2">
              {inspectHere && (
                <>
                  <Button
                    type="button"
                    onClick={() => navigate(`/apiaries/${a.id}/round`)}
                    disabled={!roundOffline.online}
                    aria-describedby={roundOffline.describedBy}
                  >
                    <Footprints aria-hidden="true" />
                    {t('round.start')}
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => navigate(`/apiaries/${a.id}/batch/new`)}
                    disabled={!roundOffline.online}
                    aria-describedby={roundOffline.describedBy}
                  >
                    <ClipboardList aria-hidden="true" />
                    {t('batch.start')}
                  </Button>
                </>
              )}
              <Button asChild variant={inspectHere ? 'outline' : 'default'}>
                <Link to={`/hives/create?apiaryId=${a.id}`}>
                  <Plus aria-hidden="true" />
                  {t('hive.create')}
                </Link>
              </Button>
              {current.length > 0 && (
                <Button type="button" variant="outline" onClick={() => setMoving(true)} disabled={!moveOffline.online} aria-describedby={moveOffline.describedBy}>
                  <Truck aria-hidden="true" />
                  {t('move.buttonMany')}
                </Button>
              )}
            </div>
          )}
        </div>
        {inspectHere && (
          <p className="text-body-medium text-on-surface-variant">{t('batch.roundOrBatch')}</p>
        )}
        {inspectHere && roundOffline.reason}
        {editHives(a.role) && current.length > 0 && moveOffline.reason}
        {inspectHere && <BatchSection apiaryId={a.id} apiaryName={a.name} />}
        {hives.isPending ? (
          <Loading />
        ) : hives.isError ? (
          <ErrorView error={hives.error} retry={() => void hives.refetch()} />
        ) : (
          <>
            {current.length > 0 && <LayoutSwitch plan={plan} onChange={choosePlan} />}
            {current.length === 0 ? (
              <p className="text-body-large text-on-surface-variant">{t('hive.empty')}</p>
            ) : plan ? (
              <HiveLayout hives={current} />
            ) : (
              <ul className="medium:grid-cols-2 grid gap-3">
                {current.map((h) => (
                  <li key={h.id}>
                    <HiveCard hive={h} />
                  </li>
                ))}
              </ul>
            )}
            {archived.length > 0 && (
              <details className="bg-surface-container-low rounded-large">
                <summary className="text-title-medium flex min-h-12 cursor-pointer items-center px-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring">
                  {t('hive.archivedTitle', { count: archived.length })}
                </summary>
                <div className="flex flex-col gap-1 pb-2">
                  {editHives(a.role) && (
                    <>
                      <p className="text-body-medium text-on-surface-variant px-4">{t('hive.archivedHint')}</p>
                      <div className="px-4">{archivedOffline.reason}</div>
                    </>
                  )}
                  <ul className="divide-outline-variant flex flex-col divide-y">
                    {archived.map((h) => (
                      <ArchivedHive
                        key={h.id}
                        hive={h}
                        canRestore={editHives(a.role)}
                        online={archivedOffline.online}
                        describedBy={archivedOffline.describedBy}
                      />
                    ))}
                  </ul>
                </div>
              </details>
            )}
          </>
        )}
      </section>

      <ApiaryHarvests apiary={a} canEdit={editHives(a.role)} />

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
      {editHives(a.role) && moving && <MoveDialog open apiary={a} hives={current} onClose={() => setMoving(false)} />}
      <ApiarySharing apiary={a} />
    </>
  );
}
