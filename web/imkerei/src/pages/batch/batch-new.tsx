// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/batch-inspection (create dialog), slimmed down:
// name, the active hives in the order of the round, ↑/↓ instead of
// dragging. "Starten" creates the batch and starts it at once.
import { ArrowDown, ArrowUp } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useApiary, useCreateBatch, useRound } from '@/api/hooks';
import { Field } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading, MutationError } from '@/components/states';
import { formatDate } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import { MAX_BATCH_NAME, type Round } from '@/types';

export function BatchNewPage() {
  const { id = '' } = useParams();
  const apiary = useApiary(id);
  const round = useRound(id);
  const { editHives } = usePermissions();
  for (const q of [apiary, round]) {
    if (q.isPending) return <Loading />;
    if (q.isError) return <ErrorView error={q.error} retry={() => void q.refetch()} />;
  }
  if (!editHives(apiary.data!.role)) return <ForbiddenPage />;
  return <BatchNew key={id} round={round.data!} />;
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
  const offline = useOfflineReason();
  const create = useCreateBatch();
  const { apiary } = round;
  const [name, setName] = useState(() =>
    t('batch.defaultName', {
      date: formatDate(new Date().toISOString(), i18n.language),
    }),
  );
  const [order, setOrder] = useState(() => round.hives.map((h) => ({ id: h.id, name: h.name })));
  const [picked, setPicked] = useState<Set<string>>(() => new Set(round.hives.map((h) => h.id)));
  const [tried, setTried] = useState(false);
  const [draftOnly, setDraftOnly] = useState(false);

  const trimmed = name.trim();
  const nameError = trimmed === '' ? 'validation.required' : trimmed.length > MAX_BATCH_NAME ? 'validation.tooLong' : null;
  const hiveIds = order.filter((h) => picked.has(h.id)).map((h) => h.id);
  const back = `/apiaries/${apiary.id}`;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (nameError || hiveIds.length === 0) return;
    create.mutate(
      { name: trimmed, apiaryId: apiary.id, hiveIds },
      {
        onSuccess: ({ batch, startError }) => {
          if (startError) setDraftOnly(true);
          else
            navigate(`/batch-inspections/${batch.id}/inspect`, {
              replace: true,
            });
        },
      },
    );
  };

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
            <fieldset className="flex flex-col gap-2" aria-describedby="batch-hives-hint">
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
              <Button type="submit" disabled={create.isPending || !offline.online} aria-describedby={offline.describedBy}>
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
