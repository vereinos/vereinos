// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/honey/jar-types-dialog.tsx as a page: containers
// (jar types: jars, buckets, hobbocks, bottles) with their kind, fill
// weight and the parts a filling takes from the stock (items of packaging,
// supplies or other). The fill weight stays once honey was filled into
// it; such a container is archived instead of deleted. Only with network.
import { Archive, ArchiveRestore, Pencil, Plus, Trash2 } from 'lucide-react';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useCreateJarType, useDeleteJarType, useJarTypes, useStockItems, useUpdateJarType } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field, selectClass } from '@/components/field';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading } from '@/components/states';
import { formatNumber, numberText } from '@/lib/format';
import { parseDecimal } from '@/lib/harvests';
import { formatFillWeight } from '@/lib/honey';
import { usePermissions } from '@/lib/permissions';
import { quantityTextIn, toBaseQuantity } from '@/lib/stock-units';
import {
  CONTAINER_KINDS,
  type ContainerKind,
  type JarType,
  type JarTypeInput,
  MAX_FILL_WEIGHT_G,
  MAX_JAR_TYPE_NAME,
  MAX_JAR_TYPE_PARTS,
  MAX_PART_QUANTITY,
  MIN_FILL_WEIGHT_G,
  PART_CATEGORIES,
} from '@/types';
import { fieldError, HoneyErrorText, SHEET } from './honey-parts';

interface Part {
  itemId: string;
  quantity: string;
}

type WeightUnit = 'g' | 'kg';

/** A fill weight typed in g or kg as the server takes it: whole grams from 10 g to 40 kg; else null. */
export function fillWeightOf(text: string, unit: WeightUnit = 'g'): number | null {
  const n = toBaseQuantity(text, unit);
  return n !== null && Number.isInteger(n) && n >= MIN_FILL_WEIGHT_G && n <= MAX_FILL_WEIGHT_G ? n : null;
}

/** A quantity of a part per jar: more than 0, at most 1000; else null. */
export function partQuantityOf(text: string): number | null {
  const n = parseDecimal(text);
  return n !== null && n > 0 && !(n > MAX_PART_QUANTITY) ? n : null;
}

function JarTypeForm({ jarType, titleId, onClose }: { jarType: JarType | null; titleId: string; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const items = useStockItems(false);
  const create = useCreateJarType();
  const update = useUpdateJarType();
  const offline = useOfflineReason({ text: t('honey.offline') });
  const [kind, setKind] = useState<ContainerKind>(jarType?.kind ?? 'jar');
  const [name, setName] = useState(jarType?.name ?? '');
  const [unit, setUnit] = useState<WeightUnit>(jarType && jarType.fillWeightG >= 1000 ? 'kg' : 'g');
  const [weight, setWeight] = useState(jarType ? quantityTextIn(jarType.fillWeightG, unit, i18n.language) : '');
  const [parts, setParts] = useState<Part[]>(
    jarType?.components.map((c) => ({ itemId: c.itemId, quantity: numberText(c.quantity, i18n.language) })) ?? [],
  );
  const [tried, setTried] = useState(false);
  const fixed = jarType?.inUse ?? false;
  const mutation = jarType ? update : create;

  if (items.isPending) return <Loading />;
  if (items.isError) return <ErrorView error={items.error} retry={() => void items.refetch()} />;
  const choices = items.data.filter((i) => (PART_CATEGORIES as readonly string[]).includes(i.category));
  // A part whose item is archived stays listed by name, as the server keeps it.
  const nameOf = (id: string) => choices.find((i) => i.id === id)?.name ?? jarType?.components.find((c) => c.itemId === id)?.itemName ?? '';
  const errors = {
    name: (name.trim() === '' && 'validation.required') || ([...name.trim()].length > MAX_JAR_TYPE_NAME && 'validation.tooLong'),
    weight: !fixed && fillWeightOf(weight, unit) === null && 'honey.validation.fillWeight',
  };
  const partErrors = parts.map((p, i) => ({
    item: (p.itemId === '' && 'validation.required') || (parts.findIndex((x) => x.itemId === p.itemId) !== i && 'honey.validation.partTwice'),
    quantity: partQuantityOf(p.quantity) === null && 'honey.validation.partQuantity',
  }));
  const invalid = Object.values(errors).some(Boolean) || partErrors.some((e) => e.item || e.quantity);
  const setPart = (i: number, change: Partial<Part>) => setParts(parts.map((p, j) => (j === i ? { ...p, ...change } : p)));

  const save = () => {
    setTried(true);
    if (invalid) return;
    const input: JarTypeInput = {
      kind,
      name: name.trim(),
      components: parts.map((p) => ({ itemId: p.itemId, quantity: partQuantityOf(p.quantity)! })),
    };
    if (!fixed) input.fillWeightG = fillWeightOf(weight, unit)!;
    if (jarType) update.mutate({ id: jarType.id, input }, { onSuccess: onClose });
    else create.mutate(input, { onSuccess: onClose });
  };

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save();
      }}
    >
      <h2 id={titleId} className="text-headline-small break-words">
        {jarType ? t('honey.jarType.editTitle', { name: jarType.name }) : t('honey.jarType.createTitle')}
      </h2>
      <Field label={t('honey.jarType.kind')}>
        <select className={selectClass()} value={kind} onChange={(e) => setKind(e.target.value as ContainerKind)}>
          {CONTAINER_KINDS.map((k) => (
            <option key={k} value={k}>
              {t(`honey.jarType.kinds.${k}`)}
            </option>
          ))}
        </select>
      </Field>
      <Field label={t('honey.jarType.name')} hint={t('honey.jarType.nameHint')} error={fieldError(tried && errors.name)}>
        <Input autoComplete="off" maxLength={MAX_JAR_TYPE_NAME} value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      <div className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-3">
        <Field
          label={t('honey.jarType.fillWeight')}
          hint={
            fixed
              ? t('honey.jarType.fillWeightFixed')
              : t('honey.jarType.fillWeightHint', {
                  min: formatFillWeight(MIN_FILL_WEIGHT_G, i18n.language),
                  max: formatFillWeight(MAX_FILL_WEIGHT_G, i18n.language),
                })
          }
          error={fieldError(tried && errors.weight)}
        >
          <Input inputMode="decimal" autoComplete="off" value={weight} disabled={fixed} onChange={(e) => setWeight(e.target.value)} />
        </Field>
        <Field label={t('honey.jarType.unit')}>
          <select className={selectClass()} value={unit} disabled={fixed} onChange={(e) => setUnit(e.target.value as WeightUnit)}>
            {(['g', 'kg'] as const).map((u) => (
              <option key={u} value={u}>
                {t(`inventory.unit.${u}`)}
              </option>
            ))}
          </select>
        </Field>
      </div>
      <fieldset className="flex flex-col gap-3">
        <legend className="text-title-small mb-1">{t('honey.jarType.parts')}</legend>
        <p className="text-body-small text-on-surface-variant">{t('honey.jarType.partsHint')}</p>
        {choices.length === 0 && parts.length === 0 && (
          <p className="text-body-medium text-on-surface-variant">{t('honey.jarType.noItems')}</p>
        )}
        {parts.map((p, i) => (
          <div key={i} className="bg-surface-container-low flex flex-wrap items-end gap-2 rounded-medium p-3">
            <Field className="min-w-40 grow" label={t('honey.jarType.part', { n: i + 1 })} error={fieldError(tried && partErrors[i]!.item)}>
              <select className={selectClass()} value={p.itemId} onChange={(e) => setPart(i, { itemId: e.target.value })}>
                <option value="">{t('honey.jarType.choose')}</option>
                {p.itemId !== '' && !choices.some((c) => c.id === p.itemId) && <option value={p.itemId}>{nameOf(p.itemId)}</option>}
                {choices.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </Field>
            <Field className="w-32" label={t('honey.jarType.quantity', { n: i + 1 })} error={fieldError(tried && partErrors[i]!.quantity)}>
              <Input inputMode="decimal" autoComplete="off" value={p.quantity} onChange={(e) => setPart(i, { quantity: e.target.value })} />
            </Field>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={t('honey.jarType.removePart', { n: i + 1 })}
              onClick={() => setParts(parts.filter((_, j) => j !== i))}
            >
              <Trash2 aria-hidden="true" />
            </Button>
          </div>
        ))}
        {parts.length < MAX_JAR_TYPE_PARTS && choices.length > 0 && (
          <div>
            <Button type="button" variant="outline" onClick={() => setParts([...parts, { itemId: '', quantity: '1' }])}>
              <Plus aria-hidden="true" />
              {t('honey.jarType.addPart')}
            </Button>
          </div>
        )}
      </fieldset>
      <HoneyErrorText error={mutation.error} />
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('action.cancel')}
        </Button>
        <Button type="submit" disabled={mutation.isPending || !offline.online} aria-describedby={offline.describedBy}>
          {t('action.save')}
        </Button>
      </div>
    </form>
  );
}

function JarTypeCard({
  jarType,
  offline,
  onEdit,
  onArchive,
  onDelete,
}: {
  jarType: JarType;
  offline: { online: boolean; describedBy?: string };
  onEdit: () => void;
  onArchive: () => void;
  onDelete: () => void;
}) {
  const { t, i18n } = useTranslation();
  const off = { disabled: !offline.online, 'aria-describedby': offline.describedBy };
  const parts = jarType.components.map((c) => `${formatNumber(c.quantity, i18n.language, 3)} × ${c.itemName}`).join(', ');
  return (
    <li className="bg-surface-container-low flex flex-col gap-2 rounded-large p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col">
          <h3 className="text-title-medium break-words">{jarType.name}</h3>
          <p className="text-body-medium text-on-surface-variant">
            {t('honey.jarType.meta', {
              kind: t(`honey.jarType.kinds.${jarType.kind}`),
              weight: formatFillWeight(jarType.fillWeightG, i18n.language),
            })}
          </p>
        </div>
        <span className="flex flex-wrap gap-1">
          {jarType.archived && <Badge variant="outline">{t('honey.jarType.archivedBadge')}</Badge>}
          {jarType.inUse && <Badge variant="secondary">{t('honey.jarType.inUse')}</Badge>}
        </span>
      </div>
      <p className="text-body-medium text-on-surface-variant break-words">{parts || t('honey.jarType.noParts')}</p>
      <div className="flex flex-wrap gap-1">
        {!jarType.archived && (
          <Button type="button" variant="outline" onClick={onEdit} aria-label={t('honey.jarType.edit', { name: jarType.name })} {...off}>
            <Pencil aria-hidden="true" />
            {t('honey.jarType.editShort')}
          </Button>
        )}
        <Button
          type="button"
          variant="ghost"
          onClick={onArchive}
          aria-label={t(jarType.archived ? 'honey.jarType.restore' : 'honey.jarType.archive', { name: jarType.name })}
          {...off}
        >
          {jarType.archived ? <ArchiveRestore aria-hidden="true" /> : <Archive aria-hidden="true" />}
          {t(jarType.archived ? 'honey.jarType.restoreShort' : 'honey.jarType.archiveShort')}
        </Button>
        {!jarType.inUse && (
          <Button type="button" variant="ghost" onClick={onDelete} aria-label={t('honey.jarType.delete', { name: jarType.name })} {...off}>
            <Trash2 aria-hidden="true" />
            {t('action.delete')}
          </Button>
        )}
      </div>
    </li>
  );
}

function JarTypes() {
  const { t } = useTranslation();
  const titleId = useId();
  const query = useJarTypes();
  const archive = useUpdateJarType();
  const remove = useDeleteJarType();
  const offline = useOfflineReason({ text: t('honey.offline') });
  const [editing, setEditing] = useState<JarType | 'new' | null>(null);
  const [deleting, setDeleting] = useState<JarType | null>(null);

  let body;
  if (query.isPending) body = <Loading />;
  else if (query.isError) body = <ErrorView error={query.error} retry={() => void query.refetch()} />;
  else if (query.data.length === 0) body = <p className="text-body-large text-on-surface-variant">{t('honey.jarType.empty')}</p>;
  else {
    const sorted = [...query.data].sort((a, b) => Number(a.archived) - Number(b.archived) || a.name.localeCompare(b.name));
    body = (
      <ul className="flex flex-col gap-3">
        {sorted.map((j) => (
          <JarTypeCard
            key={j.id}
            jarType={j}
            offline={offline}
            onEdit={() => setEditing(j)}
            onArchive={() => archive.mutate({ id: j.id, input: { archived: !j.archived } })}
            onDelete={() => setDeleting(j)}
          />
        ))}
      </ul>
    );
  }

  return (
    <>
      <PageHeader
        title={t('honey.jarType.title')}
        crumbs={[{ label: t('honey.title'), to: '/honey' }, { label: t('honey.jarType.title') }]}
        subtitle={t('honey.jarType.subtitle')}
        actions={
          <Button type="button" onClick={() => setEditing('new')} disabled={!offline.online} aria-describedby={offline.describedBy}>
            <Plus aria-hidden="true" />
            {t('honey.jarType.create')}
          </Button>
        }
      />
      {offline.reason}
      <HoneyErrorText error={archive.error ?? remove.error} />
      {body}
      <Modal open={editing !== null} labelledBy={`${titleId}-dialog`} onClose={() => setEditing(null)} className={SHEET}>
        {editing !== null && (
          <JarTypeForm
            key={editing === 'new' ? 'new' : editing.id}
            jarType={editing === 'new' ? null : editing}
            titleId={`${titleId}-dialog`}
            onClose={() => setEditing(null)}
          />
        )}
      </Modal>
      <ConfirmDialog
        open={deleting !== null}
        title={t('honey.jarType.deleteTitle', { name: deleting?.name ?? '' })}
        text={t('honey.jarType.deleteText')}
        confirm={t('action.delete')}
        offlineText={t('honey.offline')}
        busy={remove.isPending}
        onCancel={() => setDeleting(null)}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSettled: () => setDeleting(null) })}
      />
    </>
  );
}

export function JarTypesPage() {
  if (!usePermissions().write) return <ForbiddenPage />;
  return <JarTypes />;
}
