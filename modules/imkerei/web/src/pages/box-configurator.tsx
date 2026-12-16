// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page/box-configurator (index.tsx,
// BoxBuilder.tsx, BoxStack.tsx, BoxConfigPanel.tsx), without
// MaintenancePopover, colours and dragging: the boxes stand from top to
// bottom and move with buttons. PUT …/boxes sends the whole list, positions
// 0…n−1 from the bottom; colours of existing boxes go back unchanged.
import { zodResolver } from '@hookform/resolvers/zod';
import { ArrowDown, ArrowUp, Plus, Trash2 } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { type FieldErrors, useFieldArray, useForm, type UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useApiary, useFrameSizes, useHive, useReplaceBoxes } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading, MutationError } from '@/components/states';
import { usePermissions } from '@/lib/permissions';
import {
  BOX_TYPES,
  BOX_VARIANTS,
  type BoxInput,
  type BoxVariant,
  findFrameSizeForVariant,
  type FrameSize,
  getCompatibleVariants,
  type Hive,
  isVariantCompatible,
  MAX_BOX_NUMBER,
  MAX_BOXES,
} from '@/types';

/** Common in Germany, so the first box starts with it. */
const FIRST_VARIANT: BoxVariant = 'DEUTSCH_NORMAL';

const whole = (min: number) =>
  z.string().refine((v) => /^\d+$/.test(v.trim()) && Number(v) >= min && Number(v) <= MAX_BOX_NUMBER, min === 0 ? 'validation.count' : 'validation.countFromOne');

// The rules of the server (internal/api/boxes.go): at most 20 boxes, the
// numbers to 1000, every variant fitting the one at position 0.
const schema = z
  .object({
    boxes: z
      .array(
        z.object({
          id: z.string().optional(),
          color: z.string().optional(),
          type: z.enum(BOX_TYPES),
          variant: z.enum(['', ...BOX_VARIANTS]),
          frameSizeId: z.string(),
          frameCount: whole(0),
          maxFrameCount: whole(1),
          hasExcluder: z.boolean(),
          winterized: z.boolean(),
        }),
      )
      .max(MAX_BOXES, 'validation.tooManyBoxes'),
  })
  .superRefine((v, ctx) => {
    const main = v.boxes[0]?.variant;
    if (!main) return;
    v.boxes.forEach((b, i) => {
      if (i > 0 && b.variant && !isVariantCompatible(main, b.variant)) {
        ctx.addIssue({ code: 'custom', path: ['boxes', i, 'variant'], message: 'validation.variantIncompatible' });
      }
    });
  });

type Values = z.infer<typeof schema>;
type Row = Values['boxes'][number];

function rowsOf(hive: Hive): Row[] {
  return [...(hive.boxes ?? [])]
    .sort((a, b) => a.position - b.position)
    .map((b) => ({
      id: b.id,
      color: b.color,
      type: b.type,
      variant: b.variant ?? '',
      frameSizeId: b.frameSizeId ?? '',
      frameCount: String(b.frameCount),
      maxFrameCount: String(b.maxFrameCount),
      hasExcluder: b.hasExcluder,
      winterized: b.winterized,
    }));
}

/** A new box takes the variant and frame size of the top one. */
function newRow(top: Row | undefined, sizes: FrameSize[]): Row {
  return {
    type: top ? 'HONEY' : 'BROOD',
    variant: top ? top.variant : FIRST_VARIANT,
    frameSizeId: top ? top.frameSizeId : (findFrameSizeForVariant(sizes, FIRST_VARIANT)?.id ?? ''),
    frameCount: top?.maxFrameCount ?? '10',
    maxFrameCount: top?.maxFrameCount ?? '10',
    hasExcluder: false,
    winterized: false,
  };
}

function toInput(v: Values): BoxInput[] {
  return v.boxes.map((b, i) => ({
    ...(b.id ? { id: b.id } : {}),
    position: i,
    frameCount: Number(b.frameCount),
    maxFrameCount: Number(b.maxFrameCount),
    hasExcluder: b.hasExcluder,
    type: b.type,
    ...(b.variant ? { variant: b.variant } : {}),
    ...(b.frameSizeId ? { frameSizeId: b.frameSizeId } : {}),
    ...(b.color ? { color: b.color } : {}),
    winterized: b.winterized,
  }));
}

/** Variants a box may have: all at the bottom, above only those of its system. */
function variantsFor(index: number, main: Row['variant'], current: Row['variant']): readonly BoxVariant[] {
  if (index === 0 || !main) return BOX_VARIANTS;
  const fit = getCompatibleVariants(main);
  if (!fit.includes('CUSTOM')) fit.push('CUSTOM');
  // A variant that no longer fits stays visible, with its error, until changed.
  if (current && !fit.includes(current)) fit.push(current);
  return fit;
}

type T = (key: string, o?: Record<string, unknown>) => string;

/** The name of a box by its place: 1 is the bottom one. */
function positionOf(t: T, index: number, count: number): string {
  const n = index + 1;
  if (count === 1) return t('boxes.only');
  if (index === count - 1) return t('boxes.top', { n });
  if (index === 0) return t('boxes.bottom', { n });
  return t('boxes.middle', { n });
}

function BoxFields({
  form,
  boxKey,
  index,
  count,
  sizes,
  onMove,
  onRemove,
}: {
  form: UseFormReturn<Values>;
  /** Finds the buttons again after a move. */
  boxKey: string;
  index: number;
  count: number;
  sizes: FrameSize[];
  onMove: (to: number) => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  const { register, watch, setValue } = form;
  const errors = (form.formState.errors.boxes?.[index] ?? {}) as FieldErrors<Row>;
  const main = watch('boxes.0.variant');
  const current = watch(`boxes.${index}.variant`);
  const legend = positionOf(t, index, count);
  const variant = register(`boxes.${index}.variant`, {
    onChange: (e: { target: { value: string } }) => {
      const size = e.target.value ? findFrameSizeForVariant(sizes, e.target.value as BoxVariant) : undefined;
      if (size) setValue(`boxes.${index}.frameSizeId`, size.id);
    },
  });
  return (
    <fieldset data-box={boxKey} className="bg-surface-container-low flex min-w-0 flex-col gap-3 rounded-large p-4">
      <legend className="text-title-medium float-left mb-1 w-full break-words">{legend}</legend>
      <div className="medium:grid-cols-3 grid gap-3">
        <Field label={t('boxes.field.type')}>
          <select className={selectClass()} {...register(`boxes.${index}.type`)}>
            {BOX_TYPES.map((b) => (
              <option key={b} value={b}>
                {t(`boxType.${b}`)}
              </option>
            ))}
          </select>
        </Field>
        <Field label={t('boxes.field.variant')} error={errors.variant}>
          <select className={selectClass()} {...variant}>
            <option value="">{t('boxes.noVariant')}</option>
            {variantsFor(index, main, current).map((v) => (
              <option key={v} value={v}>
                {t(`boxVariant.${v}`)}
              </option>
            ))}
          </select>
        </Field>
        <Field label={t('boxes.field.frameSize')}>
          <select className={selectClass()} {...register(`boxes.${index}.frameSizeId`)}>
            <option value="">{t('boxes.noFrameSize')}</option>
            {sizes.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        </Field>
        <Field label={t('boxes.field.frameCount')} error={errors.frameCount}>
          <Input type="number" inputMode="numeric" min={0} max={MAX_BOX_NUMBER} step={1} {...register(`boxes.${index}.frameCount`)} />
        </Field>
        <Field label={t('boxes.field.maxFrameCount')} error={errors.maxFrameCount}>
          <Input type="number" inputMode="numeric" min={1} max={MAX_BOX_NUMBER} step={1} {...register(`boxes.${index}.maxFrameCount`)} />
        </Field>
      </div>
      <div className="flex flex-wrap gap-x-6">
        <label className="text-body-large flex min-h-12 items-center gap-3">
          <input type="checkbox" className="accent-primary size-5" {...register(`boxes.${index}.hasExcluder`)} />
          {t('boxes.field.hasExcluder')}
        </label>
        <label className="text-body-large flex min-h-12 items-center gap-3">
          <input type="checkbox" className="accent-primary size-5" {...register(`boxes.${index}.winterized`)} />
          {t('boxes.field.winterized')}
        </label>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          data-move="up"
          disabled={index === count - 1}
          onClick={() => onMove(index + 1)}
        >
          <ArrowUp aria-hidden="true" />
          {t('boxes.up')}
        </Button>
        <Button type="button" variant="outline" data-move="down" disabled={index === 0} onClick={() => onMove(index - 1)}>
          <ArrowDown aria-hidden="true" />
          {t('boxes.down')}
        </Button>
        <Button type="button" variant="ghost" onClick={onRemove}>
          <Trash2 aria-hidden="true" />
          {t('boxes.remove')}
        </Button>
      </div>
    </fieldset>
  );
}

function BoxForm({ hive, sizes }: { hive: Hive; sizes: FrameSize[] }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const save = useReplaceBoxes(hive.id);
  const offline = useOfflineReason();
  const defaultValues = useMemo(() => ({ boxes: rowsOf(hive) }), [hive]);
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues });
  const { fields, append, move, remove } = useFieldArray({ control: form.control, name: 'boxes', keyName: 'key' });
  const dirty = form.formState.isDirty;
  // After a move the focus stays on the box: on the button pressed, or at the
  // edge, where that one is off, on the other; the new place is announced.
  const [moved, setMoved] = useState<{ key: string; up: boolean; to: number } | null>(null);
  const [announcement, setAnnouncement] = useState('');
  useEffect(() => {
    if (!moved) return;
    const box = document.querySelector(`[data-box="${moved.key}"]`);
    const pressed = box?.querySelector<HTMLButtonElement>(`[data-move="${moved.up ? 'up' : 'down'}"]`);
    const other = box?.querySelector<HTMLButtonElement>(`[data-move="${moved.up ? 'down' : 'up'}"]`);
    (pressed && !pressed.disabled ? pressed : other)?.focus();
    setAnnouncement(t('boxes.moved', { position: positionOf(t, moved.to, fields.length) }));
    setMoved(null);
  }, [moved, fields.length, t]);

  // Leaving the page with unsaved changes asks first; inside the app "Cancel" is the way back.
  useEffect(() => {
    if (!dirty) return;
    const ask = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', ask);
    return () => window.removeEventListener('beforeunload', ask);
  }, [dirty]);

  const full = fields.length >= MAX_BOXES;
  // Top first, as the boxes stand on the hive.
  const order = fields.map((f, i) => ({ f, i })).reverse();

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={form.handleSubmit((v) =>
        save.mutate(toInput(v), { onSuccess: () => navigate(`/hives/${hive.id}`, { replace: true }) }),
      )}
    >
      <p className="text-body-medium text-on-surface-variant">{t('boxes.hint')}</p>
      <div className="flex flex-col gap-1">
        <Button
          type="button"
          variant="outline"
          className="self-start"
          disabled={full}
          aria-describedby={full ? 'boxes-full' : undefined}
          onClick={() => append(newRow(form.getValues('boxes').at(-1), sizes))}
        >
          <Plus aria-hidden="true" />
          {t('boxes.add')}
        </Button>
        {full && (
          <p id="boxes-full" className="text-body-small text-on-surface-variant">
            {t('boxes.full', { max: MAX_BOXES })}
          </p>
        )}
      </div>
      {fields.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('boxes.empty')}</p>
      ) : (
        <div className="flex flex-col gap-3">
          {order.map(({ f, i }) => (
            <BoxFields
              key={f.key}
              form={form}
              boxKey={f.key}
              index={i}
              count={fields.length}
              sizes={sizes}
              onMove={(to) => {
                move(i, to);
                setMoved({ key: f.key, up: to > i, to });
              }}
              onRemove={() => remove(i)}
            />
          ))}
        </div>
      )}
      <p role="status" className="sr-only">
        {announcement}
      </p>
      <MutationError error={save.error} />
      {offline.reason}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={save.isPending || !offline.online} aria-describedby={offline.describedBy}>
          {t('action.save')}
        </Button>
        <Button type="button" variant="outline" onClick={() => navigate(`/hives/${hive.id}`)}>
          {t('action.cancel')}
        </Button>
      </div>
    </form>
  );
}

export function BoxConfiguratorPage() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const hive = useHive(id);
  const apiary = useApiary(hive.data?.apiaryId);
  const sizes = useFrameSizes();
  const { editHives } = usePermissions();

  for (const q of [hive, apiary, sizes]) {
    if (q.isPending) return <Loading />;
    if (q.isError) return <ErrorView error={q.error} retry={() => void q.refetch()} />;
  }
  const h = hive.data!;
  const a = apiary.data!;
  if (!editHives(a.role) || h.status === 'ARCHIVED') return <ForbiddenPage />;
  return (
    <>
      <PageHeader
        title={t('boxes.title')}
        crumbs={[
          { label: a.name, to: `/apiaries/${a.id}` },
          { label: h.name, to: `/hives/${h.id}` },
          { label: t('boxes.title') },
        ]}
      />
      <BoxForm hive={h} sizes={sizes.data!} />
    </>
  );
}
