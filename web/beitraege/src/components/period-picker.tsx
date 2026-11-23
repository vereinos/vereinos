import { useTranslation } from 'react-i18next';
import { Select } from '@vereinos/ui/components/select';
import { monthName, PARTS, type PeriodParts, runYears } from '@/lib/period';
import { PERIOD_KINDS, type PeriodKind } from '@/types';
import { Field } from './field';

/** Chooses a year, half, quarter or month: kind, year and, below a year, which part. */
export function PeriodPicker({ value, onChange }: { value: PeriodParts; onChange: (p: PeriodParts) => void }) {
  const { t, i18n } = useTranslation();
  const years = runYears();
  if (!years.includes(value.year)) years.push(value.year);
  years.sort((a, b) => a - b);
  const partLabel = (n: number) =>
    value.kind === 'MONTH' ? monthName(n, i18n.language) : t(value.kind === 'HALF' ? 'period.halfOnly' : 'period.quarterOnly', { n });
  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
      <Field label={t('period.kind')}>
        <Select value={value.kind} onChange={(e) => onChange({ ...value, kind: e.target.value as PeriodKind, part: 1 })}>
          {PERIOD_KINDS.map((k) => (
            <option key={k} value={k}>
              {t(`period.kindName.${k}`)}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t('period.year')}>
        <Select value={String(value.year)} onChange={(e) => onChange({ ...value, year: Number(e.target.value) })}>
          {years.map((y) => (
            <option key={y} value={y}>
              {y}
            </option>
          ))}
        </Select>
      </Field>
      {value.kind !== 'YEAR' && (
        <Field label={t(`period.partLabel.${value.kind}`)}>
          <Select value={String(value.part)} onChange={(e) => onChange({ ...value, part: Number(e.target.value) })}>
            {Array.from({ length: PARTS[value.kind] }, (_, i) => i + 1).map((n) => (
              <option key={n} value={n}>
                {partLabel(n)}
              </option>
            ))}
          </Select>
        </Field>
      )}
    </div>
  );
}
