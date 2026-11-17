// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/honey/honey-lot-dialog.tsx and
// water-content-note.tsx: a lot from completed harvests of one's own
// apiaries, the lot number suggested by the server, the quantity the sum
// of the harvests, container and water content with its rating. Only
// with network.
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useApiaries, useCreateHoneyLot, useHarvests, useLotNumberSuggestion } from '@/api/hooks';
import { Field } from '@/components/field';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { ErrorView, Loading } from '@/components/states';
import { formatDate, localDay, numberText, toInstant } from '@/lib/format';
import { parseDecimal, waterOf } from '@/lib/harvests';
import { harvestsKg, lotCandidates, rateWater, validLotNumber } from '@/lib/honey';
import {
  type HoneyLotCreate,
  MAX_CONTAINER,
  MAX_HONEY_TYPE,
  MAX_LOT_HARVESTS,
  MAX_LOT_NOTES,
  MAX_HONEY_LOT_NUMBER,
  MAX_LOT_QUANTITY_KG,
  MAX_WATER_CONTENT,
  MIN_WATER_CONTENT,
} from '@/types';
import { ConflictMark, formatWeight, WaterRatingText } from '../harvest/harvest-parts';
import { fieldError, HoneyErrorText, SHEET } from './honey-parts';

const DAY = /^\d{4}-\d{2}-\d{2}$/;

/** A quantity in kg the server takes: more than 0, at most 100 000; else null. */
export function lotKgOf(text: string): number | null {
  const n = parseDecimal(text);
  return n !== null && n > 0 && !(n > MAX_LOT_QUANTITY_KG) ? n : null;
}

/** A field that follows a default until the person types into it. */
function useFollowing() {
  const [value, setValue] = useState<string | null>(null);
  return { typed: value, set: setValue, of: (fallback: string) => value ?? fallback };
}

function LotCreateForm({ preselect, titleId, onClose }: { preselect?: string; titleId: string; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const harvests = useHarvests({});
  const apiaries = useApiaries();
  const create = useCreateHoneyLot();
  const offline = useOfflineReason({ text: t('honey.offline') });
  const [picked, setPicked] = useState<string[]>(preselect ? [preselect] : []);
  const honeyType = useFollowing();
  const day = useFollowing();
  const quantity = useFollowing();
  const lotNumber = useFollowing();
  const [container, setContainer] = useState('');
  const [water, setWater] = useState('');
  const [notes, setNotes] = useState('');
  const [tried, setTried] = useState(false);
  const listId = useId();

  const roleOf = (id: string) => apiaries.data?.apiaries.find((a) => a.id === id)?.role;
  const nameOf = (id: string) => apiaries.data?.apiaries.find((a) => a.id === id)?.name ?? '';
  const candidates = lotCandidates(harvests.data ?? [], roleOf);
  const chosen = candidates.filter((h) => picked.includes(h.id));
  // The newest harvest gives the defaults: the list is newest first.
  const typeValue = honeyType.of(chosen.find((h) => h.honeyType)?.honeyType ?? '');
  const dayValue = day.of(chosen[0] ? localDay(chosen[0].date) : '');
  const sum = harvestsKg(chosen);
  const quantityValue = quantity.of(sum > 0 ? numberText(sum, i18n.language) : '');
  const suggestion = useLotNumberSuggestion(typeValue.trim(), DAY.test(dayValue) ? toInstant(dayValue, '') : null);
  const lotValue = lotNumber.of(suggestion.data?.lotNumber ?? '');
  const waterValue = waterOf(water);

  const errors = {
    harvests: picked.length > MAX_LOT_HARVESTS && 'honey.validation.tooManyHarvests',
    lotNumber: !validLotNumber(lotValue) && 'honey.validation.lotNumber',
    honeyType: (typeValue.trim() === '' && 'validation.required') || ([...typeValue.trim()].length > MAX_HONEY_TYPE && 'validation.tooLong'),
    day: !DAY.test(dayValue) && 'validation.date',
    quantity: lotKgOf(quantityValue) === null && 'honey.validation.quantity',
    container: [...container.trim()].length > MAX_CONTAINER && 'validation.tooLong',
    water: waterValue === undefined && 'harvest.validation.water',
    notes: [...notes.trim()].length > MAX_LOT_NOTES && 'validation.tooLong',
  };
  const invalid = Object.values(errors).some(Boolean);
  const shown = (key: keyof typeof errors) => fieldError(tried && errors[key]);

  const save = () => {
    setTried(true);
    if (invalid) return;
    const input: HoneyLotCreate = {
      lotNumber: lotValue.trim(),
      honeyType: typeValue.trim(),
      harvestDate: toInstant(dayValue, ''),
      quantityKg: lotKgOf(quantityValue)!,
      harvestIds: chosen.map((h) => h.id),
    };
    if (container.trim() !== '') input.container = container.trim();
    if (typeof waterValue === 'number') input.waterContent = waterValue;
    if (notes.trim() !== '') input.notes = notes.trim();
    create.mutate(input, { onSuccess: (l) => void navigate(`/honey/lots/${l.id}`) });
  };

  if (harvests.isPending || apiaries.isPending) return <Loading />;
  if (harvests.isError) return <ErrorView error={harvests.error} retry={() => void harvests.refetch()} />;

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save();
      }}
    >
      <h2 id={titleId} className="text-headline-small">
        {t('honey.create.title')}
      </h2>
      <fieldset className="flex flex-col gap-2" aria-describedby={`${listId}-hint`}>
        <legend className="text-title-small mb-1">{t('honey.create.harvests')}</legend>
        <p id={`${listId}-hint`} className="text-body-small text-on-surface-variant">
          {t('honey.create.harvestsHint')}
        </p>
        {candidates.length === 0 ? (
          <p className="text-body-large text-on-surface-variant">{t('honey.create.noHarvests')}</p>
        ) : (
          <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
            {candidates.map((h) => (
              <li key={h.id}>
                <label className="flex min-h-12 items-center gap-3 px-4 py-2">
                  <input
                    type="checkbox"
                    className="accent-primary size-5 shrink-0"
                    checked={picked.includes(h.id)}
                    onChange={(e) => setPicked(e.target.checked ? [...picked, h.id] : picked.filter((x) => x !== h.id))}
                  />
                  <span className="flex min-w-0 flex-col">
                    <span className="text-body-large flex flex-wrap items-center gap-2">
                      {formatDate(h.date, i18n.language)}
                      <ConflictMark count={h.withdrawalConflicts.length} />
                    </span>
                    <span className="text-body-medium text-on-surface-variant break-words">
                      {[
                        nameOf(h.apiaryId),
                        h.totalWeight !== undefined ? formatWeight(h.totalWeight, h.totalWeightUnit, i18n.language) : '',
                        h.honeyType ?? '',
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    </span>
                  </span>
                </label>
              </li>
            ))}
          </ul>
        )}
        {shown('harvests') && <p className="text-body-small text-error">{t(errors.harvests as string)}</p>}
      </fieldset>
      <Field label={t('honey.field.honeyType')} error={shown('honeyType')}>
        <Input autoComplete="off" maxLength={MAX_HONEY_TYPE} value={typeValue} onChange={(e) => honeyType.set(e.target.value)} />
      </Field>
      <Field label={t('honey.field.harvestDate')} error={shown('day')}>
        <Input type="date" value={dayValue} onChange={(e) => day.set(e.target.value)} />
      </Field>
      <Field label={t('honey.field.lotNumber')} hint={t('honey.field.lotNumberHint')} error={shown('lotNumber')}>
        <Input autoComplete="off" maxLength={MAX_HONEY_LOT_NUMBER} value={lotValue} onChange={(e) => lotNumber.set(e.target.value)} />
      </Field>
      <Field label={t('honey.field.quantity')} hint={t('honey.field.quantityHint')} error={shown('quantity')}>
        <Input inputMode="decimal" autoComplete="off" value={quantityValue} onChange={(e) => quantity.set(e.target.value)} />
      </Field>
      <Field label={t('honey.field.container')} hint={t('honey.field.containerHint')} error={shown('container')}>
        <Input autoComplete="off" maxLength={MAX_CONTAINER} value={container} onChange={(e) => setContainer(e.target.value)} />
      </Field>
      <Field
        label={t('honey.field.water')}
        hint={t('harvest.field.waterHint', { min: MIN_WATER_CONTENT, max: MAX_WATER_CONTENT })}
        error={shown('water')}
      >
        <Input inputMode="decimal" autoComplete="off" value={water} onChange={(e) => setWater(e.target.value)} />
      </Field>
      {typeof waterValue === 'number' && (
        <div className="flex flex-col gap-1" aria-live="polite">
          <p className="text-label-large text-on-surface-variant">{t('harvest.water.rating')}</p>
          <WaterRatingText rating={rateWater(waterValue, typeValue)} />
        </div>
      )}
      <Field label={t('honey.field.notes')} hint={t('honey.field.notesHint')} error={shown('notes')}>
        <Textarea rows={3} maxLength={MAX_LOT_NOTES} value={notes} onChange={(e) => setNotes(e.target.value)} />
      </Field>
      <HoneyErrorText error={create.error} />
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('action.cancel')}
        </Button>
        <Button type="submit" disabled={create.isPending || !offline.online} aria-describedby={offline.describedBy}>
          {t('honey.create.save')}
        </Button>
      </div>
    </form>
  );
}

/** "Neue Charge" and "Als Charge einlagern": preselect is a harvest to start with. */
export function LotCreateDialog({ open, preselect, onClose }: { open: boolean; preselect?: string; onClose: () => void }) {
  const titleId = useId();
  return (
    <Modal open={open} labelledBy={titleId} onClose={onClose} className={SHEET}>
      <LotCreateForm preselect={preselect} titleId={titleId} onClose={onClose} />
    </Modal>
  );
}
