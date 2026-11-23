import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { fullName, matches } from '@/lib/members';
import type { Member } from '@/types';
import { Field } from './field';

/**
 * Picks a member: a search by name or number narrows the list of the
 * register. The chosen member stays in the list while the search changes.
 */
export function MemberPicker({
  label,
  members,
  value,
  onChange,
  error,
  exclude,
  none,
}: {
  label: string;
  members: readonly Member[];
  value: string;
  onChange: (member: string) => void;
  error?: string;
  /** Members not offered (the member itself, those chosen already). */
  exclude?: string | readonly string[];
  /** Text of an empty choice ("zahlt selbst"); without it a member must be chosen. */
  none?: string;
}) {
  const { t } = useTranslation();
  const [search, setSearch] = useState('');
  const options = useMemo(() => {
    const out = new Set(typeof exclude === 'string' ? [exclude] : (exclude ?? []));
    return members.filter((m) => !out.has(m.member) && (m.member === value || matches(m, search)));
  }, [members, search, value, exclude]);
  return (
    <div className="flex flex-col gap-2">
      <Field label={t('member.search')}>
        <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} autoComplete="off" />
      </Field>
      <Field label={label} error={error}>
        <Select value={value} onChange={(e) => onChange(e.target.value)}>
          <option value="">{none ?? t('member.choose')}</option>
          {options.map((m) => (
            <option key={m.member} value={m.member}>
              {m.member_number ? t('member.withNumber', { name: fullName(m), number: m.member_number }) : fullName(m)}
            </option>
          ))}
        </Select>
      </Field>
    </div>
  );
}
