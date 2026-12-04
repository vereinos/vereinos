import { useTranslation } from 'react-i18next';
import { Select } from '@vereinos/ui/components/select';
import { categoryName } from '@/lib/names';
import { AREAS, type Account, type Area, type Category, type CostCenter, type ImportTarget } from '@/types';
import { Field } from './field';

/** The active categories, accounts and cost centres a target may name. */
export interface TargetChoices {
  categories: readonly Category[];
  costCenters: readonly CostCenter[];
  accounts: readonly Account[];
}

function kindOf(t: ImportTarget | null): string {
  if (!t) return '';
  if ('skip' in t) return 'skip';
  if ('transfer' in t) return 'transfer';
  return `cat:${t.category_id}`;
}

/**
 * Where rows go: a category (its area filled in from the category,
 * changeable; a cost centre optional), a transfer (a counter account
 * optional, else paired by day and amount) or "Überspringen". name says
 * for what, already isolated where it comes from the file.
 */
export function TargetPicker({
  name,
  value,
  onChange,
  choices,
  error,
}: {
  name: string;
  value: ImportTarget | null;
  onChange: (t: ImportTarget | null) => void;
  choices: TargetChoices;
  error?: string;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const kind = kindOf(value);
  const set = (k: string) => {
    if (k === '') return onChange(null);
    if (k === 'skip') return onChange({ skip: true });
    if (k === 'transfer') return onChange({ transfer: {} });
    const c = choices.categories.find((x) => `cat:${x.id}` === k);
    if (c) onChange({ category_id: c.id, area: c.default_area });
  };
  const cat = value && 'category_id' in value ? value : null;
  const transfer = value && 'transfer' in value ? value : null;
  const sorted = [...choices.categories].sort((a, b) => categoryName(a, lang).localeCompare(categoryName(b, lang), lang));
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <Field label={t('import.target.label', { name })} error={error}>
        <Select value={kind} onChange={(e) => set(e.target.value)}>
          <option value="">{t('import.target.choose')}</option>
          <optgroup label={t('import.target.categories')}>
            {sorted.map((c) => (
              <option key={c.id} value={`cat:${c.id}`}>
                {t(`import.target.category.${c.direction}`, { name: categoryName(c, lang) })}
              </option>
            ))}
          </optgroup>
          <option value="transfer">{t('import.target.transfer')}</option>
          <option value="skip">{t('import.target.skip')}</option>
        </Select>
      </Field>
      {cat && (
        <div className="flex flex-wrap gap-2">
          <Field label={t('import.target.area', { name })} className="min-w-48 flex-1">
            <Select value={cat.area} onChange={(e) => onChange({ ...cat, area: e.target.value as Area })}>
              {AREAS.map((a) => (
                <option key={a} value={a}>
                  {t(`area.name.${a}`)}
                </option>
              ))}
            </Select>
          </Field>
          {choices.costCenters.length > 0 && (
            <Field label={t('import.target.costCenter', { name })} className="min-w-48 flex-1">
              <Select
                value={cat.cost_center_id ?? ''}
                onChange={(e) =>
                  onChange({ category_id: cat.category_id, area: cat.area, ...(e.target.value ? { cost_center_id: e.target.value } : {}) })
                }
              >
                <option value="">{t('import.target.noCostCenter')}</option>
                {choices.costCenters.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </Select>
            </Field>
          )}
        </div>
      )}
      {transfer && (
        <Field label={t('import.target.counter', { name })} hint={t('import.target.counterHint')}>
          <Select
            value={transfer.transfer.counter_account_id ?? ''}
            onChange={(e) => onChange({ transfer: e.target.value ? { counter_account_id: e.target.value } : {} })}
          >
            <option value="">{t('import.target.noCounter')}</option>
            {choices.accounts.map((a) => (
              <option key={a.id} value={a.id}>
                {t('ledger.accountChip', { code: a.code, name: a.name })}
              </option>
            ))}
          </Select>
        </Field>
      )}
    </div>
  );
}
