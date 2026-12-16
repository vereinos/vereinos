// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/batch-inspection (create dialog), slimmed down:
// name, the active hives in the order of the round, ↑/↓ instead of
// dragging. "Starten" creates the batch and starts it at once; without
// network both wait in the offline queue (lib/queue.ts) and the batch
// starts on the device. ?hives=<id>,<id>… preselects those hives of the
// round ("Sammel-Durchsicht starten" at the due inspections).
import { ArrowDown, ArrowUp } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useApiary, useKeepHives, useRound, useSubmit } from '@/api/hooks';
import { Field } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading, MutationError } from '@/components/states';
import { batchOnly, draftBatch } from '@/lib/batch-local';
import { formatDate } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import { batchCreateCommand, batchStartCommand, isQueued, newId, type Saved } from '@/lib/save';
import { type Batch, MAX_BATCH_NAME, type Round } from '@/types';

export function BatchNewPage() {
  const { id = '' } = useParams();
  const apiary = useApiary(id);
  const round = useRound(id);
  const { editHives } = usePermissions();
  useKeepHives(id);
  for (const q of [apiary, round]) {
    if (q.isPending) return <Loading />;
    if (q.isError) return <ErrorView error={q.error} retry={() => void q.refetch()} />;
  }
  if (!editHives(apiary.data!.role)) return <ForbiddenPage />;
  return <BatchNew key={id} round={round.data!} />;
}

/**
 * The hives ticked at first: all of the round without param, else those of
 * the round listed in it (unknown, inactive and repeated IDs drop out).
 */
export function initialPicked(round: Round, param: string | null): Set<string> {
  const all = round.hives.map((h) => h.id);
  if (param === null) return new Set(all);
  const listed = new Set(param.split(','));
  return new Set(all.filter((id) => listed.has(id)));
}

/** Moves the item at index by step (−1 up, +1 down) within list. */
export function move<T>(list: T[], index: number, step: -1 | 1): T[] {
  const to = index + step;
  if (to < 0 || to >= list.length) return list;
  const next = [...list];
  [next[index], next[to]] = [next[to]!, next[index]!];
  return next;
}

function BatchNew({ round }: { round: Round }) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const offline = useOfflineReason({ queue: true });
  const create = useSubmit<Batch | Saved>();
  const start = useSubmit<Batch | Saved>();
  const { apiary } = round;
  const [name, setName] = useState(() =>
    t('batch.defaultName', {
      date: formatDate(new Date().toISOString(), i18n.language),
    }),
  );
  const [order, setOrder] = useState(() => round.hives.map((h) => ({ id: h.id, name: h.name })));
  const [preselected] = useState(() => params.has('hives'));
  const [picked, setPicked] = useState<Set<string>>(() => initialPicked(round, params.get('hives')));
  const [tried, setTried] = useState(false);
  const [draftOnly, setDraftOnly] = useState(false);

  const trimmed = name.trim();
  const nameError = trimmed === '' ? 'validation.required' : trimmed.length > MAX_BATCH_NAME ? 'validation.tooLong' : null;
  const hiveIds = order.filter((h) => picked.has(h.id)).map((h) => h.id);
  const back = `/apiaries/${apiary.id}`;

  const target = { hiveId: '', hiveName: '', apiaryName: apiary.name, batchName: trimmed };

  /** Starts the batch created; a start that fails leaves the draft. */
  const startCreated = (created: Batch | Saved, id: string) =>
    start.send(
      id,
      id,
      () => batchStartCommand(id),
      {
        onSuccess: () => navigate(`/batch-inspections/${id}/inspect`, { replace: true }),
        onError: () => setDraftOnly(true),
      },
      // After a create that went through online, the start needs its base should it wait.
      { ...target, base: isQueued(created) ? undefined : batchOnly(created as Batch) },
    );

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (nameError || hiveIds.length === 0) return;
    const input = { name: trimmed, apiaryId: apiary.id, hiveIds };
    const names = new Map(order.map((h) => [h.id, h.name]));
    // The same input after a failure sends the same id: the module answers a repeat with the stored batch.
    create.send(
      'create',
      input,
      () => batchCreateCommand({ id: newId(), ...input }),
      { onSuccess: (created) => startCreated(created, isQueued(created) ? created.id : (created as Batch).id) },
      {
        ...target,
        // Without network the draft on the device: names from the round, the hive ID as entry ID.
        base: (cmd) =>
          draftBatch(
            { id: String(cmd.body.id), name: trimmed, apiaryId: apiary.id, createdAt: cmd.createdAt },
            hiveIds.map((id) => ({ id, name: names.get(id) ?? '', status: 'ACTIVE' as const })),
          ),
      },
    );
  };
  const busy = create.isPending || start.isPending;

  const toggle = (hiveId: string) =>
    setPicked((prev) => {
      const next = new Set(prev);
      if (next.has(hiveId)) next.delete(hiveId);
      else next.add(hiveId);
      return next;
    });

  return (
    <>
      <PageHeader
        title={t('batch.newTitle')}
        crumbs={[{ label: apiary.name, to: back }, { label: t('batch.crumb') }]}
        subtitle={t('batch.newHint')}
      />
      {round.hives.length === 0 ? (
        <>
          <p className="text-body-large text-on-surface-variant">{t('batch.noHives')}</p>
          <Button asChild variant="outline" className="self-start">
            <Link to={back}>{t('batch.back')}</Link>
          </Button>
        </>
      ) : (
        <form noValidate onSubmit={submit} className="flex flex-col gap-4">
          <Field label={t('batch.name')} error={tried && nameError ? { type: 'manual', message: nameError } : undefined}>
            <Input value={name} maxLength={MAX_BATCH_NAME + 50} required onChange={(e) => setName(e.target.value)} />
          </Field>
          <div className="bg-surface-container-low rounded-large p-4">
            <fieldset
              className="flex flex-col gap-2"
              aria-describedby={preselected ? 'batch-hives-hint batch-preselected' : 'batch-hives-hint'}
            >
              <legend className="text-title-medium mb-1">{t('batch.hives')}</legend>
              <p id="batch-hives-hint" className="text-body-medium text-on-surface-variant">
                {t('batch.hivesHint')}
              </p>
              <ol className="flex flex-col gap-1">
                {order.map((h, i) => (
                  <li key={h.id} className="flex items-center gap-1">
                    <label className="text-body-large flex min-h-12 min-w-0 grow items-center gap-3">
                      <input
                        type="checkbox"
                        className="accent-primary size-5 shrink-0"
                        checked={picked.has(h.id)}
                        onChange={() => toggle(h.id)}
                      />
                      <span className="min-w-0 break-words">{h.name}</span>
                    </label>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={t('batch.up', { name: h.name })}
                      disabled={i === 0}
                      onClick={() => setOrder((l) => move(l, i, -1))}
                    >
                      <ArrowUp aria-hidden="true" />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={t('batch.down', { name: h.name })}
                      disabled={i === order.length - 1}
                      onClick={() => setOrder((l) => move(l, i, 1))}
                    >
                      <ArrowDown aria-hidden="true" />
                    </Button>
                  </li>
                ))}
              </ol>
              {preselected && (
                <p id="batch-preselected" className="text-body-medium text-on-surface-variant">
                  {t('batch.preselectedDue')}
                </p>
              )}
              {tried && hiveIds.length === 0 && <p className="text-body-small text-error">{t('batch.pickOne')}</p>}
            </fieldset>
          </div>

          <MutationError error={create.error} />
          {draftOnly && (
            <Alert role="alert" variant="destructive">
              <AlertDescription>{t('batch.startFailed')}</AlertDescription>
            </Alert>
          )}
          {offline.reason}
          <div className="flex flex-wrap gap-2">
            {draftOnly ? (
              <Button asChild>
                <Link to={back}>{t('batch.back')}</Link>
              </Button>
            ) : (
              <Button type="submit" disabled={busy || !offline.online} aria-describedby={offline.describedBy}>
                {t('batch.create')}
              </Button>
            )}
            {!draftOnly && (
              <Button asChild variant="outline">
                <Link to={back}>{t('action.cancel')}</Link>
              </Button>
            )}
          </div>
        </form>
      )}
    </>
  );
}
