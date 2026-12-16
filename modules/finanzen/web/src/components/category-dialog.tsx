import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useChange } from '@/api/hooks';
import { api } from '@/lib/api';
import { categoryName } from '@/lib/names';
import { CATEGORY_KEY, CHART_ACCOUNT, MAX_NAME, optional, validName } from '@/lib/setup';
import { type Area, AREAS, type Category, type CategoryInput, type CategoryPatch, type Direction, DIRECTIONS, isArea } from '@/types';
import { Check } from './check';
import { Choice } from './choice';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { ReadOnly } from './read-only';
import { ChangeError } from './states';
import { HelpLink } from './page';
import { focusFirstError } from './yes-no';

interface Draft {
  key: string;
  nameDe: string;
  nameEn: string;
  direction: Direction | '';
  area: Area | '';
  taxable: boolean;
  sport: boolean;
  chart: string;
}

type Errors = Partial<Record<keyof Draft, string>>;

function draftOf(c: Category | undefined): Draft {
  if (!c) return { key: '', nameDe: '', nameEn: '', direction: '', area: '', taxable: false, sport: false, chart: '' };
  return {
    key: c.key,
    nameDe: c.name_de,
    nameEn: c.name_en ?? '',
    direction: c.direction,
    area: c.default_area,
    taxable: c.taxable_turnover,
    sport: c.sport_event,
    chart: c.chart_account ?? '',
  };
}

/** The problems of the form as i18n keys; key and direction only when the category is new. */
export function categoryErrors(d: Draft, isNew: boolean): Errors {
  const e: Errors = {};
  if (isNew && !CATEGORY_KEY.test(d.key)) e.key = 'categories.form.keyInvalid';
  if (!validName(d.nameDe)) e.nameDe = 'categories.form.nameInvalid';
  if (!validName(d.nameEn, 0)) e.nameEn = 'categories.form.nameEnInvalid';
  if (isNew && !d.direction) e.direction = 'categories.form.directionMissing';
  if (!isArea(d.area)) e.area = 'form.areaMissing';
  if (d.chart.trim() !== '' && !CHART_ACCOUNT.test(d.chart.trim())) e.chart = 'categories.form.chartInvalid';
  return e;
}

/** The body of POST /api/categories: the marks only for income, an empty English name or chart account as null. */
export function categoryInput(d: Draft & { direction: Direction; area: Area }): CategoryInput {
  const income = d.direction === 'IN';
  return {
    key: d.key,
    name_de: d.nameDe.trim(),
    name_en: optional(d.nameEn),
    direction: d.direction,
    default_area: d.area,
    taxable_turnover: income && d.taxable,
    sport_event: income && d.sport,
    chart_account: optional(d.chart),
  };
}

/** The body of PATCH /api/categories/{id}: only what differs from c; key and direction never. */
export function categoryPatch(c: Category, d: Draft): CategoryPatch {
  const p: CategoryPatch = {};
  const nameDe = d.nameDe.trim();
  if (nameDe !== c.name_de) p.name_de = nameDe;
  const nameEn = optional(d.nameEn);
  if (nameEn !== c.name_en) p.name_en = nameEn;
  if (isArea(d.area) && d.area !== c.default_area) p.default_area = d.area;
  if (c.direction === 'IN' && d.taxable !== c.taxable_turnover) p.taxable_turnover = d.taxable;
  if (c.direction === 'IN' && d.sport !== c.sport_event) p.sport_event = d.sport;
  const chart = optional(d.chart);
  if (chart !== c.chart_account) p.chart_account = chart;
  return p;
}

/**
 * Creates a category (without category) or changes one: key and
 * direction only when new; the marks only for income; a change acts on
 * future entries only, which the dialog says. "Deaktivieren" or "Wieder
 * aktivieren" ask first. Each call goes out once; onDone gets the message.
 */
export function CategoryDialog({ category, onClose, onDone }: { category?: Category; onClose: () => void; onDone: (message: string) => void }) {
  const { t, i18n } = useTranslation();
  const isNew = !category;
  const [draft, setDraft] = useState<Draft>(() => draftOf(category));
  const [errors, setErrors] = useState<Errors>({});
  const [asking, setAsking] = useState(false);
  const sent = useRef(false);
  const box = useRef<HTMLDivElement>(null);
  const create = useChange((body: CategoryInput) => api.createCategory(body), [keys.categories, keys.overview]);
  const patch = useChange((p: CategoryPatch) => api.patchCategory(category!.id, p), [keys.categories, keys.overview]);
  const change = isNew ? create : patch;
  const label = category ? categoryName(category, i18n.language) : '';
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    setDraft((d) => ({ ...d, [k]: v }));
    setErrors((e) => ({ ...e, [k]: undefined }));
  };
  const err = (k: keyof Draft) => (errors[k] ? t(errors[k]!, { max: MAX_NAME }) : undefined);
  const once = (run: (reset: () => void) => void) => {
    if (sent.current) return;
    sent.current = true;
    run(() => (sent.current = false));
  };

  const submit = () => {
    const e = categoryErrors(draft, isNew);
    setErrors(e);
    if (Object.keys(e).length > 0) {
      focusFirstError(box.current);
      return;
    }
    if (isNew) {
      if (!isArea(draft.area)) {
        setErrors({ area: 'form.areaMissing' });
        focusFirstError(box.current);
        return;
      }
      const body = categoryInput({ ...draft, direction: draft.direction as Direction, area: draft.area });
      once((reset) => create.mutate(body, { onSuccess: () => onDone(t('categories.created', { name: body.name_de })), onError: reset }));
      return;
    }
    const p = categoryPatch(category, draft);
    if (Object.keys(p).length === 0) {
      onClose();
      return;
    }
    once((reset) => patch.mutate(p, { onSuccess: () => onDone(t('categories.saved', { name: label })), onError: reset }));
  };
  const toggle = () => {
    if (!category) return;
    const active = !category.active;
    once((reset) =>
      patch.mutate({ active }, { onSuccess: () => onDone(t(active ? 'categories.reactivated' : 'categories.deactivated', { name: label })), onError: reset }),
    );
  };

  if (category && asking) {
    const verb = category.active ? 'deactivate' : 'reactivate';
    return (
      <ConfirmDialog
        open
        title={t(`categories.${verb}Title`, { name: label })}
        text={t(`categories.${verb}Text`)}
        confirm={t(category.active ? 'action.deactivate' : 'action.reactivate')}
        tone={category.active ? 'destructive' : 'default'}
        busy={patch.isPending}
        hold
        onCancel={onClose}
        onConfirm={toggle}
      >
        {patch.error !== null && (
          <div className="mb-4">
            <ChangeError error={patch.error} />
          </div>
        )}
      </ConfirmDialog>
    );
  }
  const income = draft.direction === 'IN';
  return (
    <FormDialog
      open
      title={isNew ? t('categories.form.createTitle') : t('categories.form.editTitle', { name: label })}
      submit={isNew ? t('categories.form.create') : t('action.save')}
      busy={change.isPending}
      error={change.error}
      hold
      onSubmit={submit}
      onClose={onClose}
      extra={
        category && (
          <Button
            type="button"
            variant="outline"
            disabled={change.isPending}
            onClick={() => {
              patch.reset();
              setAsking(true);
            }}
          >
            {t(category.active ? 'action.deactivate' : 'action.reactivate')}
          </Button>
        )
      }
    >
      <div ref={box} className="flex flex-col gap-4">
        {!isNew && <p className="text-body-medium text-on-surface-variant">{t('categories.form.future')}</p>}
        <Field label={t('categories.form.nameDe')} error={err('nameDe')}>
          <Input value={draft.nameDe} maxLength={MAX_NAME} autoComplete="off" onChange={(e) => set('nameDe', e.target.value)} />
        </Field>
        <Field label={t('categories.form.nameEn')} error={err('nameEn')}>
          <Input value={draft.nameEn} maxLength={MAX_NAME} autoComplete="off" lang="en" onChange={(e) => set('nameEn', e.target.value)} />
        </Field>
        {isNew ? (
          <Field label={t('categories.form.key')} hint={t('categories.form.keyHint')} error={err('key')}>
            <Input
              value={draft.key}
              maxLength={40}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              onChange={(e) => set('key', e.target.value.toLowerCase())}
            />
          </Field>
        ) : (
          <ReadOnly label={t('categories.form.key')} value={category.key} hint={t('categories.form.fixed')} />
        )}
        {isNew ? (
          <Choice
            legend={t('categories.form.direction')}
            options={DIRECTIONS.map((d) => ({ value: d, label: t(`categories.directionName.${d}`) }))}
            value={draft.direction}
            onChange={(d) => set('direction', d)}
            error={err('direction')}
            inline
          />
        ) : (
          <ReadOnly label={t('categories.form.direction')} value={t(`categories.directionName.${category.direction}`)} hint={t('categories.form.fixed')} />
        )}
        <Field label={t('categories.form.area')} hint={t('categories.form.areaHint')} error={err('area')}>
          <Select value={draft.area} onChange={(e) => set('area', isArea(e.target.value) ? e.target.value : '')}>
            <option value="" disabled>
              {t('area.choose')}
            </option>
            {AREAS.map((a) => (
              <option key={a} value={a}>
                {t(`area.name.${a}`)}
              </option>
            ))}
          </Select>
        </Field>
        <HelpLink href="/hilfe/finanzen#bereich" label={t('area.help')} className="-ms-3 -mt-2 self-start" />
        {income && (
          <fieldset className="flex flex-col gap-1" aria-describedby="category-marks-hint">
            <legend className="text-label-large mb-1">{t('categories.form.marks')}</legend>
            <Check label={t('categories.form.taxable')} checked={draft.taxable} onChange={(v) => set('taxable', v)} />
            <Check label={t('categories.form.sport')} checked={draft.sport} onChange={(v) => set('sport', v)} />
            <p id="category-marks-hint" className="text-body-small text-on-surface-variant">
              {t('categories.form.marksHint')}
            </p>
          </fieldset>
        )}
        <Field label={t('categories.form.chart')} hint={t('categories.form.chartHint')} error={err('chart')}>
          <Input value={draft.chart} inputMode="numeric" maxLength={8} autoComplete="off" className="max-w-40" onChange={(e) => set('chart', e.target.value)} />
        </Field>
      </div>
    </FormDialog>
  );
}
