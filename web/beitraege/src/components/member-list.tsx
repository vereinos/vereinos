import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { nameOf } from '@/lib/members';
import type { Member } from '@/types';
import { MemberPicker } from './member-picker';

/**
 * Several members, chosen one by one: the picker with "Hinzufügen" and the
 * list of those chosen, each with "Entfernen". The error stands at the
 * picker, which gets the focus when it is wrong.
 */
export function MemberList({
  label,
  hint,
  members,
  byId,
  chosen,
  error,
  onAdd,
  onRemove,
}: {
  label: string;
  hint: string;
  members: readonly Member[];
  byId: ReadonlyMap<string, Member>;
  chosen: readonly string[];
  error?: string;
  onAdd: (member: string) => void;
  onRemove: (member: string) => void;
}) {
  const { t } = useTranslation();
  const [picked, setPicked] = useState('');
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="text-title-small mb-1">{label}</legend>
      <p className="text-body-small text-on-surface-variant">{hint}</p>
      {chosen.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('memberList.none')}</p>
      ) : (
        <ul className="flex flex-col gap-1">
          {chosen.map((m) => {
            const name = nameOf(byId, m) ?? t('member.deleted');
            return (
              <li key={m} className="text-body-medium flex flex-wrap items-center justify-between gap-2">
                <span className="break-words">{name}</span>
                <Button type="button" variant="ghost" onClick={() => onRemove(m)} aria-label={t('memberList.removeLabel', { name })}>
                  {t('action.remove')}
                </Button>
              </li>
            );
          })}
        </ul>
      )}
      <MemberPicker label={t('memberList.add')} members={members} value={picked} onChange={setPicked} exclude={chosen} error={error} />
      <Button
        type="button"
        variant="outline"
        className="self-start"
        disabled={!picked}
        onClick={() => {
          onAdd(picked);
          setPicked('');
        }}
      >
        {t('memberList.addButton')}
      </Button>
    </fieldset>
  );
}
