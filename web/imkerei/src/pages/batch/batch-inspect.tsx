// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/batch-inspection/batch-inspection-page.tsx,
// slimmed down: head with progress, the full inspection form per hive and
// "Überspringen" (here "Jetzt nicht"); no own detail page, card statistics
// or toasts. A wizard: per hive "Speichern und weiter", "Jetzt nicht" and
// "Volk auslassen", in the head "Später".
import { useQueryClient } from '@tanstack/react-query';
import { Check } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import {
  keys,
  useApiary,
  useBatch,
  useBatchCurrent,
  useCancelBatchHive,
  useHive,
  useInspection,
  useRound,
  useSkipBatchHive,
  useStartBatch,
  useSubmit,
} from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading, MutationError, SaveError, statusOf } from '@/components/states';
import { formatDate } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import { batchInspectCommand, updateInspectionCommand } from '@/lib/save';
import { useTitle } from '@/lib/title';
import { InspectionForm } from '@/pages/inspection-form';
import type { Batch, BatchCurrent, BatchInspected, RoundHive } from '@/types';

export function BatchInspectPage() {
  const { id = '' } = useParams();
  const batch = useBatch(id);
  const apiary = useApiary(batch.data?.apiaryId);
  const { editHives } = usePermissions();
  // A failed reload after a step keeps the page as it is.
  if (batch.isPending) return <Loading />;
  if (batch.isError && batch.data === undefined) return <ErrorView error={batch.error} retry={() => void batch.refetch()} />;
  if (apiary.isPending) return <Loading />;
  if (apiary.isError) return <ErrorView error={apiary.error} retry={() => void apiary.refetch()} />;
  if (!editHives(apiary.data.role)) return <ForbiddenPage />;
  return <BatchRun key={id} batch={batch.data!} apiaryName={apiary.data.name} />;
}

/** Minutes from the start to the end of a batch, at least 1. */
function minutesOf(b: Batch): number {
  if (b.startedAt && b.completedAt) return Math.max(1, Math.round((Date.parse(b.completedAt) - Date.parse(b.startedAt)) / 60_000));
  return Math.max(1, b.progress.elapsedMinutes ?? 1);
}

function Finished({ batch }: { batch: Batch }) {
  const { t } = useTranslation();
  const heading = useRef<HTMLHeadingElement>(null);
  useTitle(t('batch.finished'));
  useEffect(() => heading.current?.focus(), []);
  return (
    <section className="flex flex-col items-start gap-4" aria-labelledby="batch-finished">
      <span className="bg-primary-container text-on-primary-container flex size-16 items-center justify-center rounded-full">
        <Check className="size-8" aria-hidden="true" />
      </span>
      <h1 id="batch-finished" ref={heading} tabIndex={-1} className="text-headline-small focus-visible:outline-none">
        {t('batch.finished')}
      </h1>
      <p className="text-body-large">
        {t('batch.finishedText', {
          done: batch.progress.completed,
          left: batch.progress.cancelled,
          count: minutesOf(batch),
        })}
      </p>
      <Button asChild>
        <Link to={`/apiaries/${batch.apiaryId}`}>{t('batch.back')}</Link>
      </Button>
    </section>
  );
}

function BatchRun({ batch, apiaryName }: { batch: Batch; apiaryName: string }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [finished, setFinished] = useState(false);
  const [announcement, setAnnouncement] = useState('');
  const [steps, setSteps] = useState(0);
  // Unsaved input of the current hive: "Später" asks first.
  const [dirty, setDirty] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const running = batch.status === 'IN_PROGRESS' && !finished;
  const current = useBatchCurrent(batch.id, running);
  const round = useRound(batch.apiaryId);
  const start = useStartBatch();
  const planned = useSubmit();
  // The steps live here, not in the hive: a step that ends the hive (or the
  // batch) unmounts it, and its callbacks must still run.
  const save = useSubmit<BatchInspected>();
  const skip = useSkipBatchHive(batch.id);
  const leaveOut = useCancelBatchHive(batch.id);
  const ops: Ops = { save, skip, leaveOut };
  const startOffline = useOfflineReason();
  const back = `/apiaries/${batch.apiaryId}`;
  const leave = useCallback(() => navigate(back), [navigate, back]);

  if (finished || batch.status === 'COMPLETED' || batch.status === 'CANCELLED') return <Finished batch={batch} />;

  const header = <PageHeader title={batch.name} crumbs={[{ label: apiaryName, to: back }, { label: t('batch.crumb') }]} />;
  if (batch.status === 'DRAFT') {
    return (
      <>
        {header}
        <p className="text-body-large text-on-surface-variant">{t('batch.draftText')}</p>
        <MutationError error={start.error} />
        {startOffline.reason}
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            onClick={() => start.mutate(batch.id)}
            disabled={start.isPending || !startOffline.online}
            aria-describedby={startOffline.describedBy}
          >
            {t('batch.startDraft')}
          </Button>
          <Button asChild variant="outline">
            <Link to={back}>{t('batch.back')}</Link>
          </Button>
        </div>
      </>
    );
  }
  if (current.isPending) return <Loading />;
  if (current.isError && current.data === undefined) return <ErrorView error={current.error} retry={() => void current.refetch()} />;
  const now = current.data!;
  const { progress } = batch;

  /** On to next (null after the last hive), with an announcement. */
  const advance = (next: BatchCurrent | null, said: string) => {
    for (const op of Object.values(ops)) op.reset();
    setAnnouncement(said);
    setSteps((n) => n + 1);
    if (next) qc.setQueryData(keys.batchCurrent(batch.id), next);
    else setFinished(true);
  };

  const onSaved = (r: BatchInspected, name: string, cancelPlanned: string | null) => {
    if (cancelPlanned) {
      const patch = { status: 'CANCELLED' as const };
      planned.send(cancelPlanned, patch, () => updateInspectionCommand(cancelPlanned, patch));
    }
    advance(r.next, t('batch.saved', { name }));
  };

  const times = [
    progress.elapsedMinutes !== null ? t('batch.elapsed', { count: progress.elapsedMinutes }) : null,
    progress.estimatedRemainingMinutes !== null ? t('batch.remaining', { count: progress.estimatedRemainingMinutes }) : null,
  ].filter(Boolean);

  return (
    <>
      <PageHeader
        title={batch.name}
        crumbs={[{ label: apiaryName, to: back }, { label: t('batch.crumb') }]}
        actions={
          <Button type="button" variant="outline" onClick={() => (dirty ? setLeaving(true) : leave())}>
            {t('batch.later')}
          </Button>
        }
      />
      <div className="flex flex-col gap-2">
        <p role="status" className="flex flex-col gap-1">
          <span className="text-title-medium">
            {t('batch.position', {
              position: now.position,
              total: progress.total,
            })}
          </span>
          <span className="text-body-medium text-on-surface-variant">
            {t('batch.progressLabel', {
              completed: progress.completed,
              total: progress.total,
            })}
            {times.length > 0 && ` · ${times.join(', ')}`}
          </span>
          {announcement && <span className="text-body-medium">{announcement}</span>}
        </p>
        <progress
          className="accent-primary h-2 w-full"
          max={Math.max(1, progress.total)}
          value={progress.completed}
          aria-label={t('batch.progressLabel', {
            completed: progress.completed,
            total: progress.total,
          })}
        />
      </div>
      <SaveError error={planned.error} />
      <HiveStep
        key={`${now.batchInspectionHive.id}:${now.batchInspectionHive.skippedCount}:${steps}`}
        batch={batch}
        current={now}
        ops={ops}
        roundHive={round.data?.hives.find((h) => h.id === now.batchInspectionHive.hiveId)}
        focusName={steps > 0}
        onSaved={onSaved}
        onSkipped={(next, name) => advance(next, t('batch.skippedSaid', { name }))}
        onLeftOut={(after, name) => {
          if (after.status === 'COMPLETED') advance(null, t('batch.leftOutSaid', { name }));
          else {
            for (const op of Object.values(ops)) op.reset();
            setAnnouncement(t('batch.leftOutSaid', { name }));
            setSteps((n) => n + 1);
            void current.refetch();
          }
        }}
        onReload={() => void current.refetch()}
        onDirtyChange={setDirty}
      />
      <ConfirmDialog
        open={leaving}
        title={t('batch.discardTitle')}
        text={t('batch.laterText', {
          name: now.batchInspectionHive.hive?.name ?? t('batch.movedHive'),
        })}
        confirm={t('batch.leave')}
        offlineOk
        onCancel={() => setLeaving(false)}
        onConfirm={leave}
      />
    </>
  );
}

type Confirm = 'skip' | 'leaveOut' | null;

interface Ops {
  save: ReturnType<typeof useSubmit<BatchInspected>>;
  skip: ReturnType<typeof useSkipBatchHive>;
  leaveOut: ReturnType<typeof useCancelBatchHive>;
}

function HiveStep({
  batch,
  current,
  ops,
  roundHive,
  focusName,
  onSaved,
  onSkipped,
  onLeftOut,
  onReload,
  onDirtyChange,
}: {
  batch: Batch;
  current: BatchCurrent;
  ops: Ops;
  roundHive: RoundHive | undefined;
  focusName: boolean;
  onSaved: (r: BatchInspected, name: string, cancelPlanned: string | null) => void;
  onSkipped: (next: BatchCurrent | null, name: string) => void;
  onLeftOut: (after: Batch, name: string) => void;
  onReload: () => void;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const { t, i18n } = useTranslation();
  const entry = current.batchInspectionHive;
  const offline = useOfflineReason();
  const { save, skip, leaveOut } = ops;
  const hive = useHive(entry.hive ? entry.hiveId : undefined);
  const openId = roundHive?.openInspectionId ?? null;
  const open = useInspection(openId ?? undefined, !!openId);
  const [dirty, setDirtyHere] = useState(false);
  const setDirty = useCallback(
    (d: boolean) => {
      setDirtyHere(d);
      onDirtyChange(d);
    },
    [onDirtyChange],
  );
  const [completePlanned, setCompletePlanned] = useState(true);
  const [confirm, setConfirm] = useState<Confirm>(null);
  const nameRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (focusName) nameRef.current?.focus();
  }, [focusName]);
  // A new hive starts clean, also one without a form (moved away).
  useEffect(() => setDirty(false), [setDirty]);

  const moved = !entry.hive || entry.hive.apiaryId !== batch.apiaryId || (!!hive.data && hive.data.apiaryId !== batch.apiaryId);
  const name = entry.hive?.name ?? t('batch.movedHive');
  const busy = save.isPending || skip.isPending || leaveOut.isPending;

  const doSkip = () => {
    setConfirm(null);
    skip.mutate(entry.hiveId, { onSuccess: (next) => onSkipped(next, name) });
  };
  const doLeaveOut = () =>
    leaveOut.mutate(entry.hiveId, {
      onSuccess: (after) => onLeftOut(after, name),
      onSettled: () => setConfirm(null),
    });

  const stepButtons = (net: { online: boolean; describedBy: string | undefined }) => (
    <>
      <Button
        type="button"
        variant="outline"
        onClick={() => (dirty ? setConfirm('skip') : doSkip())}
        disabled={busy || !net.online}
        aria-describedby={net.describedBy}
      >
        {t('batch.notNow')}
      </Button>
      <Button
        type="button"
        variant="ghost"
        onClick={() => setConfirm('leaveOut')}
        disabled={busy || !net.online}
        aria-describedby={net.describedBy}
      >
        {t('batch.leaveOut')}
      </Button>
    </>
  );

  const saveError = save.error ?? skip.error ?? leaveOut.error;
  const notCurrent = statusOf(saveError) === 400;

  return (
    <>
      <section className="flex flex-col gap-4" aria-labelledby="batch-hive">
        <div className="bg-surface-container-low flex flex-col gap-2 rounded-large p-4">
          <h2 id="batch-hive" ref={nameRef} tabIndex={-1} className="text-title-large break-words focus-visible:outline-none">
            {name}
          </h2>
          {!moved && roundHive?.status === 'warn' && (
            <span className="flex flex-wrap gap-2">
              <Badge variant="destructive">{t('round.due')}</Badge>
            </span>
          )}
          {moved && <p className="text-body-large">{t('batch.moved')}</p>}
          {!moved && roundHive?.doneInspectionId && (
            <p className="text-body-medium flex flex-wrap items-center gap-x-2">
              {t('round.doneEarlier')}
              <Link
                to={`/inspections/${roundHive.doneInspectionId}`}
                className="text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline"
              >
                {t('round.openInspection')}
              </Link>
            </p>
          )}
          {!moved && openId && open.data && (
            <label className="text-body-large flex min-h-12 items-center gap-3">
              <input
                type="checkbox"
                className="accent-primary size-5 shrink-0"
                checked={completePlanned}
                onChange={(e) => setCompletePlanned(e.target.checked)}
              />
              {t('batch.completePlanned', {
                date: formatDate(open.data.date, i18n.language),
              })}
            </label>
          )}
        </div>

        {notCurrent ? (
          <Alert role="alert" variant="destructive" className="flex-col">
            <AlertDescription>{t('batch.notCurrent')}</AlertDescription>
            <Button
              type="button"
              variant="outline"
              onClick={() => {
                save.reset();
                skip.reset();
                leaveOut.reset();
                onReload();
              }}
            >
              {t('batch.reload')}
            </Button>
          </Alert>
        ) : (
          <MutationError error={saveError} saving={!!save.error} />
        )}

        {moved ? (
          <>
            {offline.reason}
            <div className="flex flex-wrap gap-2">
              <Button type="button" disabled>
                {t('batch.saveNext')}
              </Button>
              {stepButtons(offline)}
            </div>
          </>
        ) : hive.isPending ? (
          <Loading />
        ) : hive.isError ? (
          <ErrorView error={hive.error} retry={() => void hive.refetch()} />
        ) : (
          <InspectionForm
            hive={hive.data}
            submitLabel={t('batch.saveNext')}
            busy={busy}
            onDirtyChange={setDirty}
            more={stepButtons}
            onSubmit={(input) => {
              const body = { ...input, hiveId: entry.hiveId };
              const cancel = completePlanned && openId ? openId : null;
              // Trying again after a lost answer sends the same command with the same id.
              save.send(entry.id, body, () => batchInspectCommand(batch.id, body), {
                onSuccess: (r) => onSaved(r, name, cancel),
              });
            }}
          />
        )}
      </section>

      <ConfirmDialog
        open={confirm === 'skip'}
        title={t('batch.discardTitle')}
        text={t('batch.skipText', { name })}
        confirm={t('batch.notNow')}
        busy={skip.isPending}
        onCancel={() => setConfirm(null)}
        onConfirm={doSkip}
      />
      <ConfirmDialog
        open={confirm === 'leaveOut'}
        title={t('batch.leaveOutTitle', { name })}
        text={dirty ? `${t('batch.leaveOutText')} ${t('batch.unsaved', { name })}` : t('batch.leaveOutText')}
        confirm={t('batch.leaveOutConfirm')}
        busy={leaveOut.isPending}
        onCancel={() => setConfirm(null)}
        onConfirm={doLeaveOut}
      />
    </>
  );
}
