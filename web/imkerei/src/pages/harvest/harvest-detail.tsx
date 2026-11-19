// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/harvest/harvest-detail-page.tsx and
// components/harvest-weight-field.tsx: hives and frames, the total weight
// with its share per hive, finish and reopen. New: withdrawal conflicts
// before the finish (a warning, no lock), honey type and water content
// with the rating of the server, delete a draft, "Als Charge einlagern"
// for the keeper. Without toasts; only with network.
import { zodResolver } from '@hookform/resolvers/zod';
import { Archive, ListTodo, Lock, Plus, RotateCcw, Save, Trash2, TriangleAlert } from 'lucide-react';
import { useEffect, useId, useState } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams } from 'react-router';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import {
  useApiary,
  useDeleteHarvest,
  useFinalizeHarvest,
  useHarvest,
  useHivesWithBoxes,
  useReopenHarvest,
  useSetHarvestWeight,
  useUpdateHarvest,
} from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { HarvestFollowUp, plannableFollowUp } from '@/components/harvest-follow-up';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { formatDate, formatNumber, numberText } from '@/lib/format';
import { offerFollowUp } from '@/lib/follow-up';
import { framesOf, lastLockedDay, waterOf, weightOf } from '@/lib/harvests';
import { usePermissions } from '@/lib/permissions';
import {
  type Harvest,
  type HarvestHive,
  MAX_HARVEST_FRAMES,
  MAX_HARVEST_NOTES,
  MAX_HONEY_TYPE,
  MAX_WATER_CONTENT,
  MIN_WATER_CONTENT,
  WEIGHT_UNITS,
  type WeightUnit,
} from '@/types';
import { LotCreateDialog } from '../honey/lot-create-dialog';
import { HarvestErrorText } from './harvest-error';
import { formatWeight, HarvestStatusBadge, useLeaveGuard, WaterRatingText } from './harvest-parts';

/** What the buttons of the page need to say why they are off. */
interface Offline {
  online: boolean;
  describedBy?: string;
}

/**
 * The withdrawal conflicts, above all else. role="alert" only when they
 * first appear on this page; after a later change of the harvest they stay
 * as a region with a heading, so a screen reader does not say them again.
 */
function Conflicts({ harvest }: { harvest: Harvest }) {
  const { t, i18n } = useTranslation();
  const list = harvest.withdrawalConflicts;
  const headingId = useId();
  const [firstAt, setFirstAt] = useState<string | null>(null);
  useEffect(() => {
    if (list.length > 0 && firstAt === null) setFirstAt(harvest.updatedAt);
  }, [list.length, firstAt, harvest.updatedAt]);
  if (list.length === 0) return null;
  const fresh = firstAt === null || firstAt === harvest.updatedAt;
  return (
    <section
      role={fresh ? 'alert' : 'region'}
      aria-labelledby={headingId}
      className="bg-error-container text-on-error-container flex flex-col gap-3 rounded-large p-4"
    >
      <h2 id={headingId} className="text-title-large flex items-center gap-2">
        <TriangleAlert aria-hidden="true" className="size-6 shrink-0" />
        {t('harvest.conflicts.title')}
      </h2>
      <p className="text-body-medium">{t('harvest.conflicts.text')}</p>
      <ul className="flex flex-col gap-2">
        {list.map((c, i) => (
          <li key={`${c.hiveId}|${c.product}|${c.treatmentDate}|${i}`} className="flex flex-col gap-0.5">
            <span className="text-title-small break-words">{c.hiveName}</span>
            <span className="text-body-medium break-words">{t('harvest.conflicts.product', { product: c.product })}</span>
            <span className="text-body-medium">{t('harvest.conflicts.treated', { date: formatDate(c.treatmentDate, i18n.language) })}</span>
            <span className="text-body-medium">{t('harvest.conflicts.until', { date: formatDate(lastLockedDay(c.until), i18n.language) })}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** A hive of the harvest: its name, linked while it exists. */
function HiveName({ hh }: { hh: Pick<HarvestHive, 'hiveId' | 'hiveName'> }) {
  const { t } = useTranslation();
  if (!hh.hiveId) return <span className="break-words">{t('harvest.deletedHive', { name: hh.hiveName })}</span>;
  return (
    <Link to={`/hives/${hh.hiveId}`} className="text-primary inline-flex min-h-12 items-center break-words underline-offset-4 hover:underline">
      {hh.hiveName}
    </Link>
  );
}

interface Row {
  hiveId: string | null;
  name: string;
  frames: string;
}

/** Hives and frames: changed until the harvest is completed; a set weight is shared anew. */
function HivesSection({ harvest, editable, offline }: { harvest: Harvest; editable: boolean; offline: Offline }) {
  const { t } = useTranslation();
  const update = useUpdateHarvest(harvest.id);
  const active = useHivesWithBoxes(harvest.apiaryId, editable);
  const [rows, setRows] = useState<Row[]>(() =>
    harvest.harvestHives.map((hh) => ({ hiveId: hh.hiveId, name: hh.hiveName, frames: String(hh.framesTaken) })),
  );
  const [adding, setAdding] = useState('');
  const [tried, setTried] = useState(false);
  const addId = useId();
  const original = harvest.harvestHives.map((hh) => `${hh.hiveId}:${hh.framesTaken}`).join();
  const dirty = rows.map((r) => `${r.hiveId}:${r.frames.trim()}`).join() !== original;
  useLeaveGuard(editable && dirty);

  if (!editable) {
    return (
      <section className="flex flex-col gap-3" aria-labelledby="harvest-hives-title">
        <h2 id="harvest-hives-title" className="text-title-large">
          {t('harvest.hives.title')}
        </h2>
        <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
          {harvest.harvestHives.map((hh) => (
            <li key={hh.id} className="text-body-large flex min-h-12 flex-wrap items-center justify-between gap-2 px-4">
              <HiveName hh={hh} />
              <span className="text-on-surface-variant">{t('harvest.hives.frames', { count: hh.framesTaken })}</span>
            </li>
          ))}
        </ul>
      </section>
    );
  }

  const choices = (active.data ?? [])
    .filter((h) => h.status === 'ACTIVE' && !rows.some((r) => r.hiveId === h.id))
    .sort((a, b) => a.name.localeCompare(b.name));
  const sendable = rows.filter((r) => r.hiveId !== null);
  const invalid = sendable.some((r) => framesOf(r.frames) === null);
  const save = () => {
    setTried(true);
    if (invalid || sendable.length === 0) return;
    update.mutate({ harvestHives: sendable.map((r) => ({ hiveId: r.hiveId!, framesTaken: framesOf(r.frames)! })) });
  };
  const add = () => {
    const h = choices.find((x) => x.id === adding);
    if (!h) return;
    setRows([...rows, { hiveId: h.id, name: h.name, frames: '1' }]);
    setAdding('');
  };

  return (
    <section className="flex flex-col gap-3" aria-labelledby="harvest-hives-title">
      <h2 id="harvest-hives-title" className="text-title-large">
        {t('harvest.hives.title')}
      </h2>
      <p className="text-body-medium text-on-surface-variant">{t('harvest.hives.hint', { max: MAX_HARVEST_FRAMES })}</p>
      <ul className="flex flex-col gap-2">
        {rows.map((r, i) => (
          <li key={r.hiveId ?? `gone-${i}`} className="bg-surface-container-low flex flex-wrap items-end gap-2 rounded-medium px-4 py-2">
            {r.hiveId ? (
              <Field
                className="min-w-0 grow"
                label={t('harvest.wizard.step2.frames', { name: r.name })}
                error={tried && framesOf(r.frames) === null ? { type: 'custom', message: 'harvest.validation.frames' } : undefined}
              >
                <Input
                  inputMode="numeric"
                  autoComplete="off"
                  value={r.frames}
                  onChange={(e) => setRows(rows.map((x, j) => (j === i ? { ...x, frames: e.target.value } : x)))}
                />
              </Field>
            ) : (
              <p className="text-body-large min-h-12 grow py-3">
                {t('harvest.deletedHive', { name: r.name })} · {t('harvest.hives.frames', { count: Number(r.frames) })}
              </p>
            )}
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={t('harvest.hives.remove', { name: r.name })}
              onClick={() => setRows(rows.filter((_, j) => j !== i))}
            >
              <Trash2 aria-hidden="true" />
            </Button>
          </li>
        ))}
      </ul>
      {rows.some((r) => r.hiveId === null) && <p className="text-body-small text-on-surface-variant">{t('harvest.hives.deletedHint')}</p>}
      {sendable.length === 0 && (
        <p className="text-body-medium text-error" role="status">
          {t('harvest.hives.none')}
        </p>
      )}
      {choices.length > 0 && (
        <div className="flex flex-wrap items-end gap-2">
          <div className="flex min-w-0 grow flex-col gap-1.5">
            <label htmlFor={addId} className="text-label-large">
              {t('harvest.hives.add')}
            </label>
            <select id={addId} className={selectClass()} value={adding} onChange={(e) => setAdding(e.target.value)}>
              <option value="">{t('harvest.hives.choose')}</option>
              {choices.map((h) => (
                <option key={h.id} value={h.id}>
                  {h.name}
                </option>
              ))}
            </select>
          </div>
          <Button type="button" variant="outline" onClick={add} disabled={!adding}>
            <Plus aria-hidden="true" />
            {t('harvest.hives.addButton')}
          </Button>
        </div>
      )}
      <HarvestErrorText error={update.error} />
      <div>
        <Button
          type="button"
          onClick={save}
          disabled={!dirty || sendable.length === 0 || update.isPending || !offline.online}
          aria-describedby={offline.describedBy}
        >
          <Save aria-hidden="true" />
          {t('harvest.hives.save')}
        </Button>
      </div>
    </section>
  );
}

const weightSchema = z.object({
  weight: z.string().refine((v) => weightOf(v) !== null, 'harvest.validation.weight'),
  unit: z.enum(WEIGHT_UNITS),
});

/** The share of each hive, in its own region: the only part that may scroll sideways on a phone. */
function Distribution({ harvest }: { harvest: Harvest }) {
  const { t, i18n } = useTranslation();
  const hintId = useId();
  if (!harvest.harvestHives.some((hh) => hh.honeyAmount !== undefined)) return null;
  return (
    <>
      <p id={hintId} className="sr-only">
        {t('harvest.weight.scrollHint')}
      </p>
      <div
        role="region"
        aria-label={t('harvest.weight.distribution')}
        aria-describedby={hintId}
        tabIndex={0}
        className="max-w-full overflow-x-auto rounded-medium focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
      >
        <table className="text-body-medium w-full min-w-[22rem] border-collapse">
          <caption className="text-title-small mb-2 text-start">{t('harvest.weight.distribution')}</caption>
          <thead>
            <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
              <th scope="col" className="px-2 py-2 text-start">
                {t('harvest.weight.hive')}
              </th>
              <th scope="col" className="px-2 py-2 text-end">
                {t('harvest.weight.amount')}
              </th>
              <th scope="col" className="px-2 py-2 text-end">
                {t('harvest.weight.share')}
              </th>
              <th scope="col" className="px-2 py-2 text-end">
                {t('harvest.weight.frames')}
              </th>
            </tr>
          </thead>
          <tbody>
            {harvest.harvestHives.map((hh) => (
              <tr key={hh.id} className="border-outline-variant border-b last:border-b-0">
                <th scope="row" className="px-2 py-1 text-start font-normal">
                  <HiveName hh={hh} />
                </th>
                <td className="px-2 py-1 text-end whitespace-nowrap">
                  {hh.honeyAmount !== undefined ? formatWeight(hh.honeyAmount, hh.honeyAmountUnit, i18n.language) : '–'}
                </td>
                <td className="px-2 py-1 text-end whitespace-nowrap">
                  {hh.honeyPercentage !== undefined ? `${formatNumber(hh.honeyPercentage, i18n.language, 1)} %` : '–'}
                </td>
                <td className="px-2 py-1 text-end">{hh.framesTaken}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}

/** The total weight; the server shares it by frames. */
function WeightSection({ harvest, editable, offline }: { harvest: Harvest; editable: boolean; offline: Offline }) {
  const { t, i18n } = useTranslation();
  const set = useSetHarvestWeight(harvest.id);
  const form = useForm<z.infer<typeof weightSchema>>({
    resolver: zodResolver(weightSchema),
    defaultValues: {
      weight: harvest.totalWeight !== undefined ? numberText(harvest.totalWeight, i18n.language) : '',
      unit: harvest.totalWeightUnit === 'g' ? 'g' : 'kg',
    },
  });
  useLeaveGuard(editable && form.formState.isDirty);
  const total =
    harvest.totalWeight !== undefined ? formatWeight(harvest.totalWeight, harvest.totalWeightUnit, i18n.language) : t('harvest.weight.notSet');

  return (
    <section className="flex flex-col gap-3" aria-labelledby="harvest-weight-title">
      <h2 id="harvest-weight-title" className="text-title-large">
        {t('harvest.weight.title')}
      </h2>
      {editable ? (
        <form
          noValidate
          className="flex flex-col gap-3"
          onSubmit={form.handleSubmit((v) => set.mutate({ totalWeight: weightOf(v.weight)!, totalWeightUnit: v.unit as WeightUnit }))}
        >
          <div className="flex flex-wrap items-start gap-2">
            <Field className="min-w-0 grow" label={t('harvest.weight.total')} hint={t('harvest.weight.hint')} error={form.formState.errors.weight}>
              <Input inputMode="decimal" autoComplete="off" {...form.register('weight')} />
            </Field>
            <Field className="w-28" label={t('harvest.weight.unit')}>
              <select className={selectClass()} {...form.register('unit')}>
                {WEIGHT_UNITS.map((u) => (
                  <option key={u} value={u}>
                    {t(`unit.${u}`)}
                  </option>
                ))}
              </select>
            </Field>
          </div>
          <HarvestErrorText error={set.error} />
          <div>
            <Button type="submit" disabled={set.isPending || !offline.online} aria-describedby={offline.describedBy}>
              <Save aria-hidden="true" />
              {t('harvest.weight.save')}
            </Button>
          </div>
        </form>
      ) : (
        <p className="text-body-large">{total}</p>
      )}
      <Distribution harvest={harvest} />
    </section>
  );
}

const detailsSchema = z.object({
  honeyType: z.string().trim().max(MAX_HONEY_TYPE, 'validation.tooLong'),
  water: z.string().refine((v) => waterOf(v) !== undefined, 'harvest.validation.water'),
  notes: z.string().max(MAX_HARVEST_NOTES, 'validation.tooLong'),
});

/** Honey type, water content with the rating of the server, and the note. */
function DetailsSection({ harvest, editable, offline }: { harvest: Harvest; editable: boolean; offline: Offline }) {
  const { t, i18n } = useTranslation();
  const update = useUpdateHarvest(harvest.id);
  const form = useForm<z.infer<typeof detailsSchema>>({
    resolver: zodResolver(detailsSchema),
    defaultValues: {
      honeyType: harvest.honeyType ?? '',
      water: harvest.waterContent !== null ? numberText(harvest.waterContent, i18n.language) : '',
      notes: harvest.notes ?? '',
    },
  });
  useLeaveGuard(editable && form.formState.isDirty);
  const errors = form.formState.errors;

  return (
    <section className="flex flex-col gap-3" aria-labelledby="harvest-details-title">
      <h2 id="harvest-details-title" className="text-title-large">
        {t('harvest.details.title')}
      </h2>
      {editable ? (
        <form
          noValidate
          className="flex flex-col gap-3"
          onSubmit={form.handleSubmit((v) => {
            const notes = v.notes.trim();
            update.mutate({
              honeyType: v.honeyType.trim() || null,
              waterContent: waterOf(v.water) ?? null,
              notes: notes ? v.notes : null,
            });
          })}
        >
          <Field label={t('harvest.field.honeyType')} hint={t('harvest.field.honeyTypeHint')} error={errors.honeyType}>
            <Input autoComplete="off" maxLength={MAX_HONEY_TYPE} {...form.register('honeyType')} />
          </Field>
          <Field label={t('harvest.field.water')} hint={t('harvest.field.waterHint', { min: MIN_WATER_CONTENT, max: MAX_WATER_CONTENT })} error={errors.water}>
            <Input inputMode="decimal" autoComplete="off" {...form.register('water')} />
          </Field>
          <div className="flex flex-col gap-1">
            <p className="text-label-large text-on-surface-variant">{t('harvest.water.rating')}</p>
            <WaterRatingText rating={harvest.waterContentRating} />
          </div>
          <Field label={t('harvest.field.notes')} hint={t('harvest.field.notesHint')} error={errors.notes}>
            <Textarea rows={4} maxLength={MAX_HARVEST_NOTES} {...form.register('notes')} />
          </Field>
          <HarvestErrorText error={update.error} />
          <div>
            <Button type="submit" disabled={update.isPending || !offline.online} aria-describedby={offline.describedBy}>
              <Save aria-hidden="true" />
              {t('harvest.details.save')}
            </Button>
          </div>
        </form>
      ) : (
        <dl className="bg-surface-container-low grid gap-3 rounded-large p-4">
          <div>
            <dt className="text-label-medium text-on-surface-variant">{t('harvest.field.honeyType')}</dt>
            <dd className="text-body-large break-words">{harvest.honeyType ?? t('harvest.details.none')}</dd>
          </div>
          <div>
            <dt className="text-label-medium text-on-surface-variant">{t('harvest.field.water')}</dt>
            <dd className="text-body-large">
              {harvest.waterContent !== null ? `${formatNumber(harvest.waterContent, i18n.language, 1)} %` : t('harvest.details.none')}
            </dd>
          </div>
          <div>
            <dt className="text-label-medium text-on-surface-variant">{t('harvest.water.rating')}</dt>
            <dd>
              <WaterRatingText rating={harvest.waterContentRating} />
            </dd>
          </div>
          {harvest.notes && (
            <div>
              <dt className="text-label-medium text-on-surface-variant">{t('harvest.field.notes')}</dt>
              <dd className="text-body-large break-words whitespace-pre-wrap">{harvest.notes}</dd>
            </div>
          )}
        </dl>
      )}
    </section>
  );
}

/** Finish (asks first when withdrawal periods run), reopen, delete a draft. */
function ActionsSection({ harvest, offline, keeper }: { harvest: Harvest; offline: Offline; keeper: boolean }) {
  const { t } = useTranslation();
  const [storing, setStoring] = useState(false);
  const navigate = useNavigate();
  const finalize = useFinalizeHarvest(harvest.id);
  const reopen = useReopenHarvest(harvest.id);
  const remove = useDeleteHarvest(harvest.id);
  const [asking, setAsking] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const noWeightId = useId();
  const conflicts = harvest.withdrawalConflicts.length;
  const completed = harvest.status === 'COMPLETED';
  const noWeight = harvest.totalWeight === undefined;
  const error = finalize.error ?? reopen.error ?? remove.error;
  // A fresh follow-up wizard each time it is offered: after the finish and by "Folgeschritte planen".
  const [offered, setOffered] = useState(0);
  const [planned, setPlanned] = useState(false);
  const offer = () => {
    offerFollowUp(harvest.id);
    setPlanned(false);
    setOffered((n) => n + 1);
  };
  const doFinalize = () =>
    finalize.mutate(undefined, {
      onSuccess: offer,
      onSettled: () => setAsking(false),
    });

  return (
    <section className="flex flex-col gap-3" aria-labelledby="harvest-actions-title">
      <h2 id="harvest-actions-title" className="text-title-large">
        {t('harvest.actions.title')}
      </h2>
      {!completed && noWeight && (
        <p id={noWeightId} className="text-body-small text-on-surface-variant">
          {t('harvest.actions.noWeight')}
        </p>
      )}
      {completed && harvest.inLot && (
        <p className="text-body-medium text-on-surface-variant">
          {harvest.honeyLotId !== null ? (
            <Link to={`/honey/lots/${harvest.honeyLotId}`} className="text-primary underline-offset-4 hover:underline">
              {t('harvest.actions.inLot', { lot: harvest.honeyLotNumber ?? '' })}
            </Link>
          ) : (
            t('harvest.actions.inSomeLot')
          )}
        </p>
      )}
      <HarvestErrorText error={error} />
      <div className="flex flex-wrap gap-2">
        {!completed && (
          <Button
            type="button"
            disabled={noWeight || finalize.isPending || !offline.online}
            aria-describedby={noWeight ? noWeightId : offline.describedBy}
            onClick={() => (conflicts > 0 ? setAsking(true) : doFinalize())}
          >
            <Lock aria-hidden="true" />
            {t('harvest.actions.finalize')}
          </Button>
        )}
        {completed && !harvest.inLot && keeper && (
          <Button
            type="button"
            disabled={!offline.online}
            aria-describedby={offline.describedBy}
            onClick={() => setStoring(true)}
          >
            <Archive aria-hidden="true" />
            {t('harvest.actions.toLot')}
          </Button>
        )}
        {plannableFollowUp(harvest) && (
          <Button type="button" variant="outline" disabled={!offline.online} aria-describedby={offline.describedBy} onClick={offer}>
            <ListTodo aria-hidden="true" />
            {t('tasks.followUp.plan')}
          </Button>
        )}
        {completed && !harvest.inLot && (
          <Button
            type="button"
            variant="outline"
            disabled={reopen.isPending || !offline.online}
            aria-describedby={offline.describedBy}
            onClick={() => reopen.mutate()}
          >
            <RotateCcw aria-hidden="true" />
            {t('harvest.actions.reopen')}
          </Button>
        )}
        {!completed && (
          <Button
            type="button"
            variant="outline"
            disabled={remove.isPending || !offline.online}
            aria-describedby={offline.describedBy}
            onClick={() => setDeleting(true)}
          >
            <Trash2 aria-hidden="true" />
            {t('harvest.actions.delete')}
          </Button>
        )}
      </div>
      {keeper && <LotCreateDialog open={storing} preselect={harvest.id} onClose={() => setStoring(false)} />}
      <p role="status" className="text-body-medium empty:hidden">
        {planned && completed ? t('tasks.followUp.added') : ''}
      </p>
      <HarvestFollowUp key={offered} harvest={harvest} onAccepted={() => setPlanned(true)} />
      <ConfirmDialog
        open={asking}
        title={t('harvest.actions.confirmTitle')}
        text={t('harvest.actions.confirmText', { count: conflicts })}
        confirm={t('harvest.actions.confirm')}
        tone="default"
        offlineText={t('harvest.offline')}
        busy={finalize.isPending}
        onCancel={() => setAsking(false)}
        onConfirm={doFinalize}
      />
      <ConfirmDialog
        open={deleting}
        title={t('harvest.actions.deleteTitle')}
        text={t('harvest.actions.deleteText')}
        confirm={t('action.delete')}
        offlineText={t('harvest.offline')}
        busy={remove.isPending}
        onCancel={() => setDeleting(false)}
        onConfirm={() =>
          remove.mutate(undefined, {
            onSuccess: () => navigate(`/apiaries/${harvest.apiaryId}`, { replace: true }),
            onSettled: () => setDeleting(false),
          })
        }
      />
    </section>
  );
}

export function HarvestDetailPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const harvest = useHarvest(id);
  const apiary = useApiary(harvest.data?.apiaryId);
  const { editHives, write } = usePermissions();
  const offline = useOfflineReason({ text: t('harvest.offline') });

  if (harvest.isPending) return <Loading />;
  if (harvest.isError) return <ErrorView error={harvest.error} retry={() => void harvest.refetch()} />;
  const h = harvest.data;
  const a = apiary.data;
  const may = !!a && editHives(a.role);
  const canEdit = may && !a.offline;
  const editable = canEdit && h.status !== 'COMPLETED';
  const title = t('harvest.detail.title', { date: formatDate(h.date, i18n.language) });
  // A new form when what it shows changed on the server (after a save, finish or reopen).
  const hivesKey = `${h.status}|${h.harvestHives.map((hh) => `${hh.id}:${hh.hiveId}:${hh.framesTaken}`).join()}`;
  const weightKey = `${h.status}|${h.totalWeight}|${h.totalWeightUnit}`;
  const detailsKey = `${h.status}|${h.honeyType}|${h.waterContent}|${h.notes}`;

  return (
    <>
      <PageHeader
        title={title}
        crumbs={[
          { label: t('nav.harvests'), to: '/harvests' },
          { label: a?.name ?? t('nav.apiary'), to: `/apiaries/${h.apiaryId}` },
          { label: title },
        ]}
        subtitle={
          <span className="flex flex-wrap items-center gap-2">
            <HarvestStatusBadge status={h.status} />
            {a && (
              <Link to={`/apiaries/${a.id}`} className="text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline">
                {t('harvest.detail.apiary', { name: a.name })}
              </Link>
            )}
          </span>
        }
      />
      <Conflicts harvest={h} />
      {canEdit && offline.reason}
      {may && a.offline && <p className="text-body-medium text-on-surface-variant">{t('harvest.offline')}</p>}
      <HivesSection key={hivesKey} harvest={h} editable={editable} offline={offline} />
      <WeightSection key={weightKey} harvest={h} editable={editable} offline={offline} />
      <DetailsSection key={detailsKey} harvest={h} editable={editable} offline={offline} />
      {canEdit && <ActionsSection harvest={h} offline={offline} keeper={a?.role === 'OWNER' && write} />}
    </>
  );
}
