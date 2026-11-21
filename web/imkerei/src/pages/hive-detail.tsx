// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page (page.tsx, hive-header-stats.tsx,
// hive-status.tsx, box-configurator/BoxStack.tsx as a compact stack to
// read) and the charts below the inspections; the queen in her own section
// (components/queen.tsx); without timeline (a later stage).
import { Archive, ArchiveRestore, ClipboardPlus, Layers, Pencil, Split, Trash2, Truck } from 'lucide-react';
import { type ReactNode, useEffect, useId, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useNavigate, useParams } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import {
  useApiary,
  useArchiveHive,
  useDeleteHivePermanently,
  useFormHive,
  useInspections,
  useLocalInspections,
  useRestoreHive,
} from '@/api/hooks';
import { EditMark, HiveStatusBadge, InspectionStatusBadge } from '@/components/badges';
import { BoxStack } from '@/components/box-stack';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { HiveActions } from '@/components/hive-actions';
import { HiveCharts, HiveChartsOffline } from '@/components/hive-charts';
import { MoveDialog } from '@/components/move-dialog';
import { usePositionText } from '@/components/hive-layout';
import { SnapshotHint } from '@/components/offline-apiaries';
import { PageHeader } from '@/components/page';
import { useOfflineReason } from '@/components/offline-reason';
import { PlanNext, type PlanNextState } from '@/components/plan-next';
import { OfflinePlanned, PlannedInspections } from '@/components/planning';
import { QueenSection } from '@/components/queen';
import { QuickCheckButton, QuickChecks } from '@/components/quick-check';
import { ScoreList } from '@/components/score';
import { VarroaSection } from '@/components/varroa-count';
import { ErrorView, Loading, MutationError, statusOf } from '@/components/states';
import { dropSplitDraft, loadSplitDraft, type SplitDraft } from '@/lib/drafts';
import { formatDate, formatDateTime, formatNumber } from '@/lib/format';
import { stockAccessOf, usePermissions } from '@/lib/permissions';
import { useQueue } from '@/lib/queue';
import type { LocalInspection } from '@/lib/insp-local';
import type { Apiary, Hive } from '@/types';
import { HiveHarvests } from './harvest/hive-harvests';
import { broodBoxes } from './split-wizard';

/** Mother and offspring, as far as the server shows them to the reader. */
function Lineage({ hive }: { hive: Hive }) {
  const { t } = useTranslation();
  const parent = hive.parentHive;
  const offspring = hive.offspring ?? [];
  if (!parent && offspring.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-labelledby="lineage-title">
      <h2 id="lineage-title" className="text-title-large">
        {t('hive.lineage.title')}
      </h2>
      {parent && (
        <p className="text-body-large flex flex-wrap items-center gap-2">
          <span>{t('hive.lineage.parent')}</span>
          <Link to={`/hives/${parent.id}`} className="text-primary inline-flex min-h-12 min-w-0 items-center break-words underline-offset-4 hover:underline">
            {parent.name}
          </Link>
          <HiveStatusBadge status={parent.status} />
        </p>
      )}
      {offspring.length > 0 && (
        <>
          <h3 className="text-title-medium">{t('hive.lineage.offspring')}</h3>
          <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
            {offspring.map((c) => (
              <li key={c.id} className="flex flex-wrap items-center justify-between gap-2 px-4">
                <Link to={`/hives/${c.id}`} className="text-body-large text-primary inline-flex min-h-12 min-w-0 items-center break-words underline-offset-4 hover:underline">
                  {c.name}
                </Link>
                <HiveStatusBadge status={c.status} />
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

/** A split begun and kept with "Später": go on, or drop it. */
function SplitReminder({ hiveId, draft, onDrop }: { hiveId: string; draft: SplitDraft; onDrop: () => void }) {
  const { t, i18n } = useTranslation();
  return (
    <Alert role="status" className="flex-col">
      <AlertTitle>{t('split.reminder.title', { date: formatDate(draft.savedAt, i18n.language) })}</AlertTitle>
      <AlertDescription>{t('split.reminder.text')}</AlertDescription>
      <div className="flex flex-wrap gap-2">
        <Button asChild>
          <Link to={`/hives/${hiveId}/split?resume=1`}>{t('split.reminder.resume')}</Link>
        </Button>
        <Button type="button" variant="ghost" onClick={onDrop}>
          {t('split.reminder.drop')}
        </Button>
      </div>
    </Alert>
  );
}

/** Router state of the hive page after the inspection form saved into the offline queue. */
export interface HiveDetailState {
  queuedInspection?: boolean;
  /** A new inspection that waited was deleted: its entry went, nothing was sent. */
  discardedInspection?: boolean;
  /** A planned inspection was recorded (sent or waiting): the card suggests the next one, once. */
  planNext?: PlanNextState;
  /** "Umsetzen" in the form of the hive: the dialog opens, for whoever may edit. */
  move?: boolean;
}

/** The inspections of the hive on the device (insp: and the new ones that wait) with links, each with the state of its waiting edit. */
function LocalList({ list }: { list: LocalInspection[] }) {
  const { i18n } = useTranslation();
  return (
    <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
      {list.map((ins) => (
        <li key={ins.id} className="flex flex-wrap items-center justify-between gap-2 px-4">
          <Link
            to={`/inspections/${ins.id}`}
            className="text-body-large text-primary inline-flex min-h-12 min-w-0 items-center break-words underline-offset-4 hover:underline"
          >
            {formatDateTime(ins.date, i18n.language, ins.isAllDay)}
          </Link>
          <EditMark pending={ins.pending} conflict={ins.conflict} deleting={ins.deleting} />
        </li>
      ))}
    </ul>
  );
}

/** The latest inspections of the hive on the device; nothing without them. */
function RecentInspections({ hiveId }: { hiveId: string }) {
  const { t } = useTranslation();
  const list = useLocalInspections(hiveId);
  if (!list.data?.length) return null;
  return (
    <section className="flex flex-col gap-3" aria-labelledby="recent-title">
      <h2 id="recent-title" className="text-title-large">
        {t('inspection.offline.recent')}
      </h2>
      <LocalList list={list.data} />
    </section>
  );
}

/**
 * The hive page without network, from the snapshot (hives:*): only name,
 * status, the steps that work offline, the plans, the latest inspections
 * on the device and new actions of their own (they wait in the queue).
 * Score, boxes, older inspections, the stored actions, the frequency,
 * lineage, splits, editing and archiving need the network.
 */
function OfflineHiveView({
  hive,
  apiary,
  announcement,
  onQuickCheck,
  planNext,
}: {
  hive: Hive;
  apiary?: Apiary;
  announcement: string;
  onQuickCheck: (queued: boolean) => void;
  planNext: ReactNode;
}) {
  const { t } = useTranslation();
  const { editHives } = usePermissions();
  const { entries } = useQueue();
  const waiting = entries.filter((e) => e.hiveId === hive.id).length;
  const canEdit = editHives(apiary?.role);
  return (
    <>
      <PageHeader
        title={hive.name}
        crumbs={[
          { label: t('nav.apiaries'), to: '/apiaries' },
          { label: apiary?.name ?? t('nav.apiary'), to: `/apiaries/${hive.apiaryId}` },
          { label: hive.name },
        ]}
        subtitle={<HiveStatusBadge status={hive.status} />}
      />
      <SnapshotHint at={hive.offlineAt!} />
      <p role="status" className="text-body-large">
        {announcement}
      </p>
      {canEdit && hive.status !== 'ARCHIVED' && planNext}
      {canEdit && apiary && (
        <div className="flex flex-wrap gap-2">
          <Button asChild>
            <Link to={`/hives/${encodeURIComponent(hive.id)}/inspections/create`}>
              <ClipboardPlus aria-hidden="true" />
              {t('inspection.create')}
            </Link>
          </Button>
          <QuickCheckButton hiveId={hive.id} apiaryId={hive.apiaryId} hiveName={hive.name} apiaryName={apiary.name} onSaved={onQuickCheck} />
        </div>
      )}
      {waiting > 0 && (
        <Link to="/queue" className="text-body-large text-primary inline-flex min-h-12 items-center self-start underline-offset-4 hover:underline">
          {t('hive.offline.waiting', { count: waiting })}
        </Link>
      )}
      {apiary && <OfflinePlanned hive={hive} apiaryName={apiary.name} canEdit={canEdit} />}
      <RecentInspections hiveId={hive.id} />
      <VarroaSection hive={hive} apiaryName={apiary?.name ?? ''} canEdit={canEdit && !!apiary} />
      <HiveChartsOffline />
      <HiveActions
        hive={hive}
        canEdit={canEdit && hive.status !== 'ARCHIVED'}
        foreign={apiary !== undefined && apiary.role !== 'OWNER'}
        apiaryName={apiary?.name}
      />
      <p className="text-body-medium text-on-surface-variant">{t('hive.offline.onlyOnline')}</p>
    </>
  );
}

export function HiveDetailPage() {
  const { t, i18n } = useTranslation();
  const position = usePositionText();
  const { id = '' } = useParams();
  const navigate = useNavigate();
  const location = useLocation();
  // Without network the buttons in the header say why they are off.
  const offline = useOfflineReason();
  const online = offline.online;
  // Offline a minimal hive from the snapshot (offlineAt), never under keys.hive.
  const hive = useFormHive(id);
  const apiary = useApiary(hive.data?.apiaryId);
  const inspections = useInspections(id);
  // The page loaded before the network went: the list of inspections falls back to those on the device.
  const lost = inspections.isError && statusOf(inspections.error) === 0;
  const local = useLocalInspections(id, lost);
  const snapshotAt = local.data?.find((i) => !i.unsent)?.offlineAt;
  const archive = useArchiveHive(id);
  const restore = useRestoreHive(id);
  const purge = useDeleteHivePermanently(id);
  const { editHives, manageApiary } = usePermissions();
  const [confirming, setConfirming] = useState(false);
  const [purging, setPurging] = useState(false);
  // From the link in the form of the hive; the dialog shows only to whoever may edit.
  const [moving, setMoving] = useState(() => online && (location.state as HiveDetailState | null)?.move === true);
  const moveState = (location.state as HiveDetailState | null)?.move !== undefined;
  const noBroodId = useId();
  // The local draft of a split; after dropping it, it is read again.
  const [draftVersion, setDraftVersion] = useState(0);
  const draft = useMemo(() => (draftVersion >= 0 ? loadSplitDraft(id) : null), [id, draftVersion]);
  // What waits in the offline queue since the form or the quick check saved it there.
  const [announcement, setAnnouncement] = useState('');
  const queuedInspection = (location.state as HiveDetailState | null)?.queuedInspection === true;
  const discardedInspection = (location.state as HiveDetailState | null)?.discardedInspection === true;
  // Kept beyond the router state, which goes once said: going back or reloading shows no card.
  const [planNext, setPlanNext] = useState(() => (location.state as HiveDetailState | null)?.planNext ?? null);
  const planNextState = (location.state as HiveDetailState | null)?.planNext !== undefined;
  const hiveName = hive.data?.name;
  useEffect(() => {
    if (!discardedInspection) return;
    setAnnouncement(t('hive.offline.inspectionDiscarded'));
    void navigate(location.pathname, { replace: true, state: null });
  }, [discardedInspection, t, navigate, location.pathname]);
  useEffect(() => {
    if (!queuedInspection || hiveName === undefined) return;
    setAnnouncement(t('hive.offline.inspectionQueued', { name: hiveName }));
    // Said once: going back or reloading later does not say it again.
    void navigate(location.pathname, { replace: true, state: null });
  }, [queuedInspection, hiveName, t, navigate, location.pathname]);
  useEffect(() => {
    // Together with the announcement above, once the hive is there.
    if (!(planNextState || moveState) || hiveName === undefined) return;
    void navigate(location.pathname, { replace: true, state: null });
  }, [planNextState, moveState, hiveName, navigate, location.pathname]);
  const onQuickCheck = (queued: boolean) => setAnnouncement(queued ? t('hive.offline.quickCheckQueued', { name: hiveName }) : '');
  const gone = hive.isError && statusOf(hive.error) === 404;
  const archived = hive.data?.status === 'ARCHIVED';
  useEffect(() => {
    if (gone || archived) {
      dropSplitDraft(id);
      setDraftVersion((v) => v + 1);
    }
  }, [gone, archived, id]);

  if (hive.isPending) return <Loading />;
  if (hive.isError) return <ErrorView error={hive.error} retry={() => void hive.refetch()} />;
  const h = hive.data;
  const a = apiary.data;
  const planNextCard = planNext && a && (
    <PlanNext
      hive={h}
      apiaryName={a.name}
      next={planNext}
      onDone={(text) => {
        setPlanNext(null);
        setAnnouncement(text);
      }}
    />
  );
  if (h.offlineAt) return <OfflineHiveView hive={h} apiary={a} announcement={announcement} onQuickCheck={onQuickCheck} planNext={planNextCard} />;
  const isArchived = h.status === 'ARCHIVED';
  const canEdit = editHives(a?.role) && !isArchived;
  // Deleting for good only after archiving, and only for the keeper.
  const canRestore = editHives(a?.role) && isArchived;
  const canPurge = manageApiary(a?.role) && isArchived;
  const boxes = h.boxes ?? [];
  const frames = boxes.reduce((n, b) => n + b.frameCount, 0);
  const canSplit = broodBoxes(h).length > 0;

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
          canRestore ? (
            <>
              <Button
                variant="outline"
                onClick={() => restore.mutate()}
                disabled={restore.isPending || !online}
                aria-describedby={offline.describedBy}
              >
                <ArchiveRestore aria-hidden="true" />
                {t('hive.restore')}
              </Button>
              {canPurge && (
                <Button
                  variant="outline"
                  onClick={() => setPurging(true)}
                  disabled={!online}
                  aria-describedby={offline.describedBy}
                >
                  <Trash2 aria-hidden="true" />
                  {t('hive.purge')}
                </Button>
              )}
            </>
          ) : (
            canEdit && (
              <>
                <QuickCheckButton hiveId={h.id} apiaryId={h.apiaryId} hiveName={h.name} apiaryName={a?.name ?? ''} onSaved={onQuickCheck} />
                {canSplit ? (
                  <Button asChild variant="outline">
                    <Link to={`/hives/${h.id}/split`}>
                      <Split aria-hidden="true" />
                      {t('split.start')}
                    </Link>
                  </Button>
                ) : (
                  <Button variant="outline" disabled aria-describedby={noBroodId}>
                    <Split aria-hidden="true" />
                    {t('split.start')}
                  </Button>
                )}
                {a && (
                  <Button variant="outline" onClick={() => setMoving(true)} disabled={!online} aria-describedby={offline.describedBy}>
                    <Truck aria-hidden="true" />
                    {t('move.button')}
                  </Button>
                )}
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
          )
        }
      />
      <p role="status" className="text-body-large">
        {announcement}
      </p>
      {canEdit && planNextCard}
      {canEdit && !canSplit && (
        <p id={noBroodId} className="text-body-small text-on-surface-variant">
          {t('split.noBroodReason')}
        </p>
      )}
      {(canEdit || canRestore) && offline.reason}
      {canEdit && draft && (
        <SplitReminder
          hiveId={h.id}
          draft={draft}
          onDrop={() => {
            dropSplitDraft(h.id);
            setDraftVersion((v) => v + 1);
          }}
        />
      )}
      {isArchived && <p className="text-body-medium text-on-surface-variant">{t('hive.archivedNote')}</p>}
      <MutationError error={archive.error ?? restore.error ?? purge.error} />

      <dl className="bg-surface-container-low medium:grid-cols-2 grid gap-3 rounded-large p-4">
        <div>
          <dt className="text-label-medium text-on-surface-variant">{t('hive.field.installationDate')}</dt>
          <dd className="text-body-large">
            {h.installationDate ? formatDate(h.installationDate, i18n.language) : t('hive.notSet')}
          </dd>
        </div>
        {h.positionRow !== undefined && h.positionCol !== undefined && (
          <div>
            <dt className="text-label-medium text-on-surface-variant">{t('hive.field.position')}</dt>
            <dd className="text-body-large">{position(h.positionRow, h.positionCol)}</dd>
          </div>
        )}
        {h.notes && (
          <div className="medium:col-span-2">
            <dt className="text-label-medium text-on-surface-variant">{t('hive.field.notes')}</dt>
            <dd className="text-body-large whitespace-pre-wrap">{h.notes}</dd>
          </div>
        )}
      </dl>

      <ScoreList score={{ ...h.hiveScore, warnings: h.lastInspectionWarnings }} title={t('score.hiveTitle')} />

      <QueenSection hive={h} canEdit={canEdit} />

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

      <PlannedInspections hive={h} apiaryName={a?.name ?? ''} canEdit={canEdit} />

      <section className="flex flex-col gap-3" aria-labelledby="inspections-title">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="inspections-title" className="text-title-large">
            {t('inspection.listTitle')}
          </h2>
          {canEdit && (
            <Button asChild>
              <Link to={`/hives/${encodeURIComponent(h.id)}/inspections/create`}>
                <ClipboardPlus aria-hidden="true" />
                {t('inspection.create')}
              </Link>
            </Button>
          )}
        </div>
        {inspections.isPending ? (
          <Loading />
        ) : lost && local.data?.length ? (
          <>
            {/* The new inspections that wait have no snapshot; their mark says so. */}
            {snapshotAt && <SnapshotHint at={snapshotAt} />}
            <p className="text-body-medium text-on-surface-variant">{t('inspection.offline.recentHint')}</p>
            <LocalList list={local.data} />
          </>
        ) : inspections.isError ? (
          <ErrorView error={inspections.error} retry={() => void inspections.refetch()} />
        ) : inspections.data.length === 0 ? (
          <p className="text-body-large text-on-surface-variant">{t('inspection.empty')}</p>
        ) : (
          <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
            {inspections.data.map((ins) => (
              <li key={ins.id} className="flex flex-wrap items-center">
                <Link
                  to={`/inspections/${ins.id}`}
                  className="hover:bg-surface-container flex min-h-12 grow flex-wrap items-center justify-between gap-2 px-4 py-3 first:rounded-t-large last:rounded-b-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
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
                {/* A waiting delete marks it with network too; the link to the queue stands beside the link of the inspection. */}
                {(ins.deleting || ins.conflict) && (
                  <span className="px-4">
                    <EditMark conflict={ins.conflict} deleting={ins.deleting} />
                  </span>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      {/* Kept from the query cache when the network went; never from the snapshot. */}
      {inspections.data && <HiveCharts inspections={inspections.data} />}
      {!inspections.data && lost && <HiveChartsOffline />}

      <QuickChecks hiveId={h.id} canEdit={editHives(a?.role)} />

      <VarroaSection hive={h} apiaryName={a?.name ?? ''} canEdit={canEdit} />

      <Lineage hive={h} />

      <HiveHarvests hiveId={h.id} />

      <HiveActions
        hive={h}
        canEdit={canEdit}
        canForce={manageApiary(a?.role)}
        foreign={a !== undefined && a.role !== 'OWNER'}
        stockAccess={stockAccessOf(a?.role)}
        apiaryName={a?.name}
      />

      {canEdit && a && moving && <MoveDialog open apiary={a} hives={[h]} onClose={() => setMoving(false)} />}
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
      {canPurge && (
        <ConfirmDialog
          open={purging}
          title={t('hive.purgeTitle', { name: h.name })}
          text={t('hive.purgeText')}
          confirm={t('hive.purge')}
          busy={purge.isPending}
          disabled={!online}
          onCancel={() => setPurging(false)}
          onConfirm={() =>
            purge.mutate(undefined, {
              onSuccess: () => navigate(`/apiaries/${h.apiaryId}`, { replace: true }),
              onSettled: () => setPurging(false),
            })
          }
        />
      )}
    </>
  );
}
