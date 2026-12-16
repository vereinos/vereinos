import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { donorMatches, placeOf } from '@/lib/donors';
import type { Donor } from '@/types';
import { Field } from './field';

export interface NamedDonor {
  donor: Donor;
  name: string;
}

/**
 * Picks a donor: a search by name or place narrows the list. The chosen
 * donor stays in the list while the search changes.
 */
export function DonorPicker({
  label,
  donors,
  value,
  onChange,
  error,
  none,
}: {
  label: string;
  donors: readonly NamedDonor[];
  value: string;
  onChange: (id: string) => void;
  error?: string;
  /** Text of an empty choice ("alle Spender"); without it "Spender wählen". */
  none?: string;
}) {
  const { t } = useTranslation();
  const [search, setSearch] = useState('');
  const options = useMemo(
    () => donors.filter((d) => d.donor.id === value || donorMatches(d.name, placeOf(d.donor), search)),
    [donors, search, value],
  );
  return (
    <div className="flex flex-col gap-2">
      <Field label={t('donors.search')}>
        <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} autoComplete="off" />
      </Field>
      <Field label={label} error={error}>
        <Select value={value} onChange={(e) => onChange(e.target.value)}>
          <option value="">{none ?? t('donors.choose')}</option>
          {options.map(({ donor, name }) => (
            <option key={donor.id} value={donor.id}>
              {placeOf(donor) ? t('donors.withPlace', { name, place: placeOf(donor) }) : name}
            </option>
          ))}
        </Select>
      </Field>
    </div>
  );
}
