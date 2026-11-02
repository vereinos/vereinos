// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page (page.tsx, hive-header-stats.tsx,
// hive-status.tsx, box-configurator/BoxStack.tsx as a compact stack to
// read); without charts, queens and timeline (later stages).
import { Archive, ArchiveRestore, ClipboardPlus, Layers, Pencil, Split, Trash2 } from 'lucide-react';
import { useEffect, useId, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import {
  useApiary,
  useArchiveHive,
  useDeleteHivePermanently,
  useHive,
  useInspections,
  useRestoreHive,
} from '@/api/hooks';
import { HiveStatusBadge, InspectionStatusBadge } from '@/components/badges';
import { BoxStack } from '@/components/box-stack';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { HiveActions } from '@/components/hive-actions';
import { PageHeader } from '@/components/page';
import { useOfflineReason } from '@/components/offline-reason';
import { PlannedInspections } from '@/components/planning';
import { QuickCheckButton, QuickChecks } from '@/components/quick-check';
import { ScoreList } from '@/components/score';
import { ErrorView, Loading, MutationError, statusOf } from '@/components/states';
import { dropSplitDraft, loadSplitDraft, type SplitDraft } from '@/lib/drafts';
import { formatDate, formatDateTime, formatNumber } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import type { Hive } from '@/types';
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
  const restore = useRestoreHive(id);
  const purge = useDeleteHivePermanently(id);
  const { editHives, manageApiary } = usePermissions();
  const [confirming, setConfirming] = useState(false);
  const [purging, setPurging] = useState(false);
  const noBroodId = useId();
  // The local draft of a split; after dropping it, it is read again.
  const [draftVersion, setDraftVersion] = useState(0);
  const draft = useMemo(() => (draftVersion >= 0 ? loadSplitDraft(id) : null), [id, draftVersion]);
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
                <QuickCheckButton hiveId={h.id} apiaryId={h.apiaryId} hiveName={h.name} />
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

      <PlannedInspections hive={h} canEdit={canEdit} />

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

      <QuickChecks hiveId={h.id} canEdit={editHives(a?.role)} />

      <Lineage hive={h} />

      <HiveActions hive={h} canEdit={canEdit} canForce={manageApiary(a?.role)} />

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
